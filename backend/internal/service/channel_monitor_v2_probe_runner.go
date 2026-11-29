package service

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
)

func logChannelMonitorV2Probe(format string, args ...any) {
	logger.LegacyPrintf("service.channel_monitor_v2_probe", "[ChannelMonitorV2Probe] "+format, args...)
}

// Start launches the scheduler. Every instance runs the loop; a database
// leader lock makes sure only one of them probes per tick.
func (s *ChannelMonitorV2ProbeService) Start() {
	if s == nil || s.repo == nil {
		return
	}
	s.startOnce.Do(func() { go s.loop() })
}

func (s *ChannelMonitorV2ProbeService) Stop() {
	if s == nil {
		return
	}
	s.stopOnce.Do(func() { close(s.stopCh) })
}

func (s *ChannelMonitorV2ProbeService) kick() {
	if s == nil {
		return
	}
	select {
	case s.kickCh <- struct{}{}:
	default:
	}
}

func (s *ChannelMonitorV2ProbeService) loop() {
	timer := time.NewTimer(20 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-timer.C:
		case <-s.kickCh:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
		}
		s.tick()
		timer.Reset(channelMonitorV2ProbeTick)
	}
}

func (s *ChannelMonitorV2ProbeService) tick() {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	go func() {
		select {
		case <-s.stopCh:
			cancel()
		case <-ctx.Done():
		}
	}()
	cfg, err := s.repo.GetConfig(ctx)
	if err != nil {
		logChannelMonitorV2Probe("load config failed: %v", err)
		return
	}
	if s.inactiveReason(ctx, cfg) != "" {
		return
	}
	release, acquired := tryAcquireSingletonLeaderLock(ctx, nil, s.leaderDB, channelMonitorV2ProbeLockKey, s.instanceID, 5*time.Minute)
	if !acquired {
		return
	}
	if release != nil {
		defer release()
	}
	now := s.now()
	s.mu.Lock()
	s.lastTickAt = now
	prune := now.Sub(s.lastPrune) >= time.Hour
	if prune {
		s.lastPrune = now
	}
	s.mu.Unlock()
	if prune {
		if _, err := s.repo.Prune(ctx, now.Add(-channelMonitorV2ProbeRetention)); err != nil {
			logChannelMonitorV2Probe("prune failed: %v", err)
		}
	}

	due := s.dueTargets(ctx, cfg, now)
	if len(due) == 0 {
		return
	}
	sem := make(chan struct{}, channelMonitorV2ProbeConcurrency)
	var wg sync.WaitGroup
	for _, target := range due {
		select {
		case <-ctx.Done():
			wg.Wait()
			return
		case sem <- struct{}{}:
		}
		wg.Add(1)
		go func(target ChannelMonitorV2ProbeTarget) {
			defer wg.Done()
			defer func() { <-sem }()
			s.probeAndStore(ctx, cfg, target, ChannelMonitorV2ProbeTriggerSchedule)
		}(target)
	}
	wg.Wait()
}

// dueTargets keeps targets whose interval elapsed since their last probe and
// that saw no real traffic (from other users) during that interval.
func (s *ChannelMonitorV2ProbeService) dueTargets(ctx context.Context, cfg *ChannelMonitorV2ProbeConfig, now time.Time) []ChannelMonitorV2ProbeTarget {
	interval := time.Duration(cfg.IntervalMinutes) * time.Minute
	latest, err := s.repo.LatestByTarget(ctx, now.Add(-2*interval))
	if err != nil {
		logChannelMonitorV2Probe("load latest results failed: %v", err)
		return nil
	}
	probeUserID := int64(0)
	if cfg.ProbeUserID != nil {
		probeUserID = *cfg.ProbeUserID
	}
	due := make([]ChannelMonitorV2ProbeTarget, 0, len(cfg.Targets))
	for _, target := range cfg.Targets {
		// Allow a little scheduling slack so a 5 minute interval does not
		// drift into skipping every other tick.
		if last, ok := latest[target]; ok && now.Sub(last.CreatedAt) < interval-20*time.Second {
			continue
		}
		s.mu.Lock()
		next, scheduled := s.nextCheck[target]
		s.mu.Unlock()
		if scheduled && now.Before(next) {
			continue
		}
		busy, err := s.repo.HasRealTraffic(ctx, target.GroupID, target.Model, now.Add(-interval), probeUserID)
		if err != nil {
			logChannelMonitorV2Probe("traffic check failed group=%d model=%s: %v", target.GroupID, target.Model, err)
			continue
		}
		if busy {
			// Real requests already describe this interval; look again later.
			s.mu.Lock()
			s.nextCheck[target] = now.Add(interval)
			s.mu.Unlock()
			continue
		}
		due = append(due, target)
	}
	return due
}

// RunNow probes one target immediately (admin "检测一次"). The target must be
// part of the saved configuration so the action cannot spend money on
// arbitrary groups.
func (s *ChannelMonitorV2ProbeService) RunNow(ctx context.Context, target ChannelMonitorV2ProbeTarget) (*ChannelMonitorV2ProbeResult, error) {
	if s == nil || s.repo == nil {
		return nil, ErrChannelMonitorV2ProbeUnavailable
	}
	cfg, err := s.repo.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	target.Model = strings.TrimSpace(target.Model)
	found := false
	for _, configured := range cfg.Targets {
		if configured == target {
			found = true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("%w: save the target before probing it", ErrChannelMonitorV2ProbeInvalidConfig)
	}
	if cfg.ProbeUserID == nil {
		return nil, fmt.Errorf("%w: choose a probe account first", ErrChannelMonitorV2ProbeInvalidConfig)
	}
	result := s.probeAndStore(ctx, cfg, target, ChannelMonitorV2ProbeTriggerManual)
	return &result, nil
}

func (s *ChannelMonitorV2ProbeService) probeAndStore(ctx context.Context, cfg *ChannelMonitorV2ProbeConfig, target ChannelMonitorV2ProbeTarget, trigger string) ChannelMonitorV2ProbeResult {
	result := s.probe(ctx, cfg, target)
	result.Trigger = trigger
	writeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if id, err := s.repo.InsertResult(writeCtx, &result); err != nil {
		logChannelMonitorV2Probe("store result failed group=%d model=%s: %v", target.GroupID, target.Model, err)
	} else {
		result.ID = id
	}
	return result
}

func (s *ChannelMonitorV2ProbeService) probe(ctx context.Context, cfg *ChannelMonitorV2ProbeConfig, target ChannelMonitorV2ProbeTarget) ChannelMonitorV2ProbeResult {
	now := s.now().UTC()
	result := ChannelMonitorV2ProbeResult{
		BucketStart:   now.Truncate(time.Minute),
		CreatedAt:     now,
		GroupID:       target.GroupID,
		Model:         target.Model,
		UpstreamState: UpstreamStateNotSent,
	}
	userID := int64(0)
	if cfg != nil && cfg.ProbeUserID != nil {
		userID = *cfg.ProbeUserID
	}
	key, err := s.probeKey(ctx, userID, target.GroupID)
	if key.platform != "" {
		result.Platform = key.platform
	}
	if err != nil {
		result.Outcome = ChannelMonitorV2ProbeOutcomeSetup
		result.ErrorCategory = "probe_setup"
		result.ErrorMessage = truncatePlaygroundTraceText(sanitizeCanvasRunError("探测账号无法使用该分组："+err.Error()), 500)
		return result
	}
	call := s.call(ctx, key.key, target.Model)
	if call.Status > 0 {
		status := call.Status
		result.HTTPStatus = &status
	}
	result.DurationMs = &call.DurationMs
	result.TTFTMs = call.TTFTMs
	result.InputTokens, result.OutputTokens = call.InputTokens, call.OutputTokens
	outcome, state, category := classifyChannelMonitorV2Probe(call)
	result.Outcome, result.UpstreamState, result.ErrorCategory = outcome, state, category
	if call.UpstreamStatus > 0 {
		status := call.UpstreamStatus
		result.UpstreamStatus = &status
	}
	if call.Error != "" {
		result.ErrorMessage = truncatePlaygroundTraceText(sanitizeCanvasRunError(call.Error), 500)
	}
	if call.Status == http.StatusUnauthorized {
		// The managed key was deleted or disabled: recreate it next time.
		s.forgetProbeKey(userID, target.GroupID)
	}
	return result
}

// probeKey returns (and lazily creates) the probe account's managed key for a
// group. The key belongs to the probe account, so usage records and charges
// land there like any other request of that user.
func (s *ChannelMonitorV2ProbeService) probeKey(ctx context.Context, userID, groupID int64) (channelMonitorV2ProbeKey, error) {
	if userID <= 0 {
		return channelMonitorV2ProbeKey{}, errors.New("未选择探测账号")
	}
	ref := channelMonitorV2ProbeKeyRef{userID: userID, groupID: groupID}
	s.mu.Lock()
	cached, ok := s.keyCache[ref]
	s.mu.Unlock()
	if ok {
		return cached, nil
	}
	groups, err := s.repo.GroupInfo(ctx, []int64{groupID})
	if err != nil {
		return channelMonitorV2ProbeKey{}, err
	}
	info, ok := groups[groupID]
	if !ok {
		return channelMonitorV2ProbeKey{}, errors.New("分组不存在")
	}
	resolved := channelMonitorV2ProbeKey{platform: info.Platform}
	if !info.Active {
		return resolved, errors.New("分组已停用")
	}
	if s.keys == nil {
		return resolved, errors.New("密钥服务不可用")
	}
	name := ChannelMonitorV2ProbeKeyName(groupID)
	keyID, err := s.repo.FindManagedKeyID(ctx, userID, groupID, name)
	if err != nil {
		return resolved, err
	}
	var apiKey *APIKey
	if keyID > 0 {
		apiKey, err = s.keys.GetByID(ctx, keyID)
	} else {
		apiKey, err = s.keys.Create(ctx, userID, CreateAPIKeyRequest{Name: name, Platform: info.Platform, GroupID: &groupID})
	}
	if err != nil {
		return resolved, err
	}
	if apiKey == nil || strings.TrimSpace(apiKey.Key) == "" {
		return resolved, errors.New("探测密钥不可用")
	}
	resolved.key = apiKey.Key
	s.mu.Lock()
	s.keyCache[ref] = resolved
	s.mu.Unlock()
	return resolved, nil
}

func (s *ChannelMonitorV2ProbeService) forgetProbeKey(userID, groupID int64) {
	s.mu.Lock()
	delete(s.keyCache, channelMonitorV2ProbeKeyRef{userID: userID, groupID: groupID})
	s.mu.Unlock()
}

type channelMonitorV2ProbeCall struct {
	Status         int
	UpstreamStatus int
	TTFTMs         *int
	DurationMs     int
	InputTokens    int
	OutputTokens   int
	ErrorType      string
	Error          string
	StreamError    bool
	Transport      bool
	Outcome        *LoopbackTraceOutcome
}

// call sends the minimal streaming chat completion through the local gateway.
func (s *ChannelMonitorV2ProbeService) call(ctx context.Context, apiKey, model string) channelMonitorV2ProbeCall {
	var out channelMonitorV2ProbeCall
	base := ""
	if s.opts.BaseURL != nil {
		base = strings.TrimRight(s.opts.BaseURL(), "/")
	}
	if base == "" {
		out.Error = "本机网关地址不可用"
		out.Transport = true
		return out
	}
	payload, _ := json.Marshal(map[string]any{
		"model":          model,
		"messages":       []map[string]any{{"role": "user", "content": channelMonitorV2ProbePrompt}},
		"max_tokens":     channelMonitorV2ProbeMaxTokens,
		"stream":         true,
		"stream_options": map[string]any{"include_usage": true},
	})
	callCtx, cancel := context.WithTimeout(ctx, channelMonitorV2ProbeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, http.MethodPost, base+"/v1/chat/completions", bytes.NewReader(payload))
	if err != nil {
		out.Error = err.Error()
		out.Transport = true
		return out
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("User-Agent", channelMonitorV2ProbeUserAgent)
	token := DefaultLoopbackTraces.Begin()
	if token != "" {
		req.Header.Set(LoopbackTraceHeader, token)
	}
	if s.opts.LoopbackHeaders != nil {
		s.opts.LoopbackHeaders(req.Header)
	}
	started := s.now()
	elapsed := func() int { return int(s.now().Sub(started).Milliseconds()) }
	await := func(wait time.Duration) {
		if outcome, ok := DefaultLoopbackTraces.Await(token, wait); ok {
			out.Outcome = &outcome
			if outcome.UpstreamStatus > 0 && out.Status != http.StatusOK {
				out.UpstreamStatus = outcome.UpstreamStatus
			}
		}
	}
	resp, err := s.opts.HTTPClient.Do(req)
	if err != nil {
		out.DurationMs = elapsed()
		out.Error = err.Error()
		out.Transport = true
		await(0)
		return out
	}
	defer resp.Body.Close()
	out.Status = resp.StatusCode
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
		out.DurationMs = elapsed()
		out.ErrorType, out.Error = playgroundTraceErrorFromBody(resp.StatusCode, body)
		await(playgroundTraceLoopbackAwait)
		return out
	}
	reader := bufio.NewReaderSize(io.LimitReader(resp.Body, 1<<20), 32<<10)
	sawData := false
	for {
		line, readErr := reader.ReadString('\n')
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "data:") {
			data := strings.TrimSpace(strings.TrimPrefix(trimmed, "data:"))
			if data != "" && data != "[DONE]" {
				if !sawData {
					ttft := elapsed()
					out.TTFTMs = &ttft
					sawData = true
				}
				applyChannelMonitorV2ProbeChunk(data, &out)
			}
		}
		if readErr != nil {
			if !errors.Is(readErr, io.EOF) && out.Error == "" {
				out.Error = readErr.Error()
				out.Transport = true
			}
			break
		}
	}
	out.DurationMs = elapsed()
	if !sawData && out.Error == "" {
		out.Error = "上游未返回任何流式数据"
		out.StreamError = true
	}
	await(playgroundTraceLoopbackAwait)
	return out
}

func applyChannelMonitorV2ProbeChunk(data string, out *channelMonitorV2ProbeCall) {
	var chunk struct {
		Usage *struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
		Error *struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal([]byte(data), &chunk) != nil {
		return
	}
	if chunk.Usage != nil {
		out.InputTokens = chunk.Usage.PromptTokens
		out.OutputTokens = chunk.Usage.CompletionTokens
	}
	if chunk.Error != nil && out.Error == "" {
		out.ErrorType = chunk.Error.Type
		out.Error = strings.TrimSpace(chunk.Error.Message)
		if out.Error == "" {
			out.Error = "上游返回了流式错误"
		}
		out.StreamError = true
	}
}

// classifyChannelMonitorV2Probe decides whether a probe says something about
// the channel. Requests the gateway refused locally for reasons that belong to
// the probe account or target (key, balance, group access, model setup) are
// "setup" and never paint the channel red; "no available account" is a real
// channel outage and counts as a failure.
func classifyChannelMonitorV2Probe(call channelMonitorV2ProbeCall) (outcome, state, category string) {
	if call.Error == "" && call.Status == http.StatusOK {
		return ChannelMonitorV2ProbeOutcomeOK, UpstreamStateReached, ""
	}
	state = ClassifyLoopbackUpstreamState(call.Status, call.Outcome)
	if call.Status == http.StatusOK {
		state = UpstreamStateReached
	}
	if call.Transport && call.Status == 0 && call.Outcome == nil {
		state = UpstreamStateUnknown
	}
	category = ClassifyChannelMonitorV2Error(ChannelMonitorV2ErrorInput{
		ErrorType:          call.ErrorType,
		StatusCode:         call.Status,
		UpstreamStatusCode: call.UpstreamStatus,
		Message:            call.Error,
	})
	if state == UpstreamStateNotSent {
		routing := call.Outcome != nil && call.Outcome.RoutingLimited
		if routing || category == "account_pool_unavailable" {
			return ChannelMonitorV2ProbeOutcomeFail, state, "account_pool_unavailable"
		}
		return ChannelMonitorV2ProbeOutcomeSetup, state, category
	}
	return ChannelMonitorV2ProbeOutcomeFail, state, category
}
