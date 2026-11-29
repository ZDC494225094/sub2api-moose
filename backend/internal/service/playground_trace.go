package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Run ledger ("体验中心记录"): every playground / canvas run leaves one row that
// says how far it got, whether the request reached an upstream provider and
// which gateway calls it made. Rows are written by the instance executing the
// run; reads come from any instance.

const (
	PlaygroundTraceSourcePlayground = "playground"
	PlaygroundTraceSourceCanvas     = "canvas"

	PlaygroundTraceStatusRunning   = "running"
	PlaygroundTraceStatusSucceeded = "succeeded"
	PlaygroundTraceStatusFailed    = "failed"
	PlaygroundTraceStatusCanceled  = "canceled"
)

// User-facing run stages. The run service phases map 1:1 onto these, plus the
// pre-run stages validation / billing / task_persist recorded by Start.
const (
	PlaygroundStageValidation      = "validation"
	PlaygroundStageBilling         = "billing"
	PlaygroundStageTaskPersist     = "task_persist"
	PlaygroundStageQueued          = "queued"
	PlaygroundStageReferenceUpload = "reference_upload"
	PlaygroundStageUpstreamSubmit  = "upstream_submit"
	PlaygroundStageUpstreamPoll    = "upstream_poll"
	PlaygroundStageResultStore     = "result_store"
	PlaygroundStageCompleted       = "completed"
)

// Attempt kinds: one per kind of HTTP call a run makes.
const (
	PlaygroundAttemptChat          = "chat"
	PlaygroundAttemptImage         = "image"
	PlaygroundAttemptVideoSubmit   = "video_submit"
	PlaygroundAttemptVideoPoll     = "video_poll"
	PlaygroundAttemptAudio         = "audio"
	PlaygroundAttemptAssetDownload = "asset_download"
)

// Failure categories shown next to failed runs.
const (
	PlaygroundFailureCanceled       = "canceled"
	PlaygroundFailureTimeout        = "timeout"
	PlaygroundFailureInvalidRequest = "invalid_request"
	PlaygroundFailureAuth           = "auth"
	PlaygroundFailurePermission     = "permission"
	PlaygroundFailureQuota          = "quota"
	PlaygroundFailureRateLimit      = "rate_limit"
	PlaygroundFailureNoAccount      = "no_account"
	PlaygroundFailureGateway        = "gateway"
	PlaygroundFailureUpstream       = "upstream"
	PlaygroundFailureNetwork        = "network"
	PlaygroundFailureResultDownload = "result_download"
	PlaygroundFailureStorage        = "storage"
	PlaygroundFailureInterrupted    = "interrupted"
	PlaygroundFailureInternal       = "internal"
	PlaygroundFailureUnknown        = "unknown"
)

const (
	playgroundTraceMaxAttempts      = 60
	playgroundTraceErrorSnippetSize = 8 << 10
	playgroundTraceWriteTimeout     = 3 * time.Second
	playgroundTracePollFlushEvery   = 30 * time.Second
	playgroundTraceHeartbeatEvery   = 60 * time.Second
	// A running row whose owner stopped updating it is reported as interrupted.
	playgroundTraceStaleAfter = 15 * time.Minute
	// PlaygroundTraceRetention bounds how long rows stay in the ledger.
	PlaygroundTraceRetention     = 30 * 24 * time.Hour
	playgroundTraceCleanupBatch  = 5000
	playgroundTraceLoopbackAwait = 1500 * time.Millisecond
	// PlaygroundRequestLinkRetention keeps call-source links as long as the
	// usage records they label are normally kept.
	PlaygroundRequestLinkRetention = 365 * 24 * time.Hour
	playgroundTraceMaxLinks        = 256
	playgroundLinkUsageIDMaxLen    = 160
)

// PlaygroundRequestLink ties one gateway call of a run to the usage_logs row
// (usage_request_id) and ops_error_logs row (ops ids) it produced, so usage
// records can show and filter the call source.
type PlaygroundRequestLink struct {
	TraceID            int64
	UserID             int64
	Source             string
	UsageRequestID     string
	OpsRequestID       string
	OpsClientRequestID string
	CreatedAt          time.Time
}

// PlaygroundTraceAttempt is one HTTP call made while executing a run.
type PlaygroundTraceAttempt struct {
	Seq      int    `json:"seq"`
	Kind     string `json:"kind"`
	Method   string `json:"method"`
	Target   string `json:"target"` // gateway | remote
	Endpoint string `json:"endpoint"`
	Status   int    `json:"status,omitempty"`
	// UpstreamState is set for gateway calls only.
	UpstreamState   string    `json:"upstream_state,omitempty"`
	UpstreamStatus  int       `json:"upstream_status,omitempty"`
	ErrorType       string    `json:"error_type,omitempty"`
	Error           string    `json:"error,omitempty"`
	RequestID       string    `json:"request_id,omitempty"`
	ClientRequestID string    `json:"client_request_id,omitempty"`
	StartedAt       time.Time `json:"started_at"`
	DurationMs      int64     `json:"duration_ms"`
	// Count > 1 when repeated status polls were folded into one entry.
	Count int `json:"count,omitempty"`
}

// PlaygroundTraceUsage is the usage_logs billing matched to a run.
type PlaygroundTraceUsage struct {
	Records      int     `json:"records"`
	InputTokens  int64   `json:"input_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	ActualCost   float64 `json:"actual_cost"`
	UsageLogIDs  []int64 `json:"usage_log_ids,omitempty"`
}

// PlaygroundRunTrace is one ledger row.
type PlaygroundRunTrace struct {
	ID             int64                    `json:"id"`
	UserID         int64                    `json:"-"`
	RunID          string                   `json:"run_id"`
	Source         string                   `json:"source"`
	Mode           string                   `json:"mode"`
	Model          string                   `json:"model"`
	APIKeyID       *int64                   `json:"api_key_id,omitempty"`
	APIKeyName     string                   `json:"api_key_name,omitempty"`
	APIKeyDeleted  bool                     `json:"api_key_deleted,omitempty"`
	GroupID        *int64                   `json:"group_id,omitempty"`
	GroupName      string                   `json:"group_name,omitempty"`
	Platform       string                   `json:"platform,omitempty"`
	Status         string                   `json:"status"`
	Stage          string                   `json:"stage"`
	FailureStage   string                   `json:"failure_stage,omitempty"`
	UpstreamState  string                   `json:"upstream_state"`
	GatewayStatus  *int                     `json:"gateway_status,omitempty"`
	UpstreamStatus *int                     `json:"upstream_status,omitempty"`
	ErrorCategory  string                   `json:"error_category,omitempty"`
	ErrorMessage   string                   `json:"error_message,omitempty"`
	UpstreamTaskID string                   `json:"upstream_task_id,omitempty"`
	RequestCount   int                      `json:"request_count"`
	OutputCount    int                      `json:"output_count"`
	Attempts       []PlaygroundTraceAttempt `json:"attempts,omitempty"`
	DurationMs     *int64                   `json:"duration_ms,omitempty"`
	CreatedAt      time.Time                `json:"created_at"`
	UpdatedAt      time.Time                `json:"updated_at"`
	CompletedAt    *time.Time               `json:"completed_at,omitempty"`
	Usage          *PlaygroundTraceUsage    `json:"usage,omitempty"`
	// ErrorLogIDs are the user's own "错误请求" rows for this run (detail only).
	ErrorLogIDs []int64 `json:"error_log_ids,omitempty"`
}

// PlaygroundRunTraceSummary rides on PlaygroundRun so the playground can show
// the diagnosis next to a failed message without another request.
type PlaygroundRunTraceSummary struct {
	TraceID        int64  `json:"traceId,omitempty"`
	Stage          string `json:"stage,omitempty"`
	FailureStage   string `json:"failureStage,omitempty"`
	UpstreamState  string `json:"upstreamState,omitempty"`
	GatewayStatus  int    `json:"gatewayStatus,omitempty"`
	UpstreamStatus int    `json:"upstreamStatus,omitempty"`
	ErrorCategory  string `json:"errorCategory,omitempty"`
	RequestCount   int    `json:"requestCount,omitempty"`
}

// PlaygroundTraceMeta identifies a run before it starts. Handlers fill the key
// and group fields only for keys owned by the requesting user.
type PlaygroundTraceMeta struct {
	Source   string
	APIKeyID int64
	GroupID  int64
	Platform string
}

type PlaygroundTraceFilter struct {
	Page          int
	PageSize      int
	Mode          string
	Status        string
	UpstreamState string
	Source        string
	Model         string
	APIKeyID      int64
	StartTime     *time.Time
	EndTime       *time.Time
}

// PlaygroundTraceUsageRow is one usage_logs row matched by request id.
type PlaygroundTraceUsageRow struct {
	ID           int64
	RequestID    string
	InputTokens  int64
	OutputTokens int64
	ActualCost   float64
}

type PlaygroundTraceRepository interface {
	// Upsert writes the row keyed by (user_id, run_id) and returns its id.
	Upsert(ctx context.Context, trace *PlaygroundRunTrace) (int64, error)
	// InsertIfAbsent writes a row only when the run id has none yet.
	InsertIfAbsent(ctx context.Context, trace *PlaygroundRunTrace) error
	List(ctx context.Context, userID int64, filter PlaygroundTraceFilter) ([]PlaygroundRunTrace, int64, error)
	Get(ctx context.Context, userID, id int64) (*PlaygroundRunTrace, error)
	// GetAny reads a row of any user (admin usage records).
	GetAny(ctx context.Context, id int64) (*PlaygroundRunTrace, error)
	// UsageByRequestIDs returns the user's usage rows whose request_id is listed.
	UsageByRequestIDs(ctx context.Context, userID int64, requestIDs []string) ([]PlaygroundTraceUsageRow, error)
	// ErrorLogIDs returns the user's ops error rows for the given request ids.
	ErrorLogIDs(ctx context.Context, userID int64, requestIDs, clientRequestIDs []string, since time.Time) ([]int64, error)
	// MarkStale fails running rows not updated since before.
	MarkStale(ctx context.Context, before time.Time, message string) (int64, error)
	DeleteBefore(ctx context.Context, before time.Time, limit int) (int64, error)
	// InsertLinks stores the call-source links of a run's gateway calls.
	InsertLinks(ctx context.Context, links []PlaygroundRequestLink) error
	DeleteLinksBefore(ctx context.Context, before time.Time, limit int) (int64, error)
}

var ErrPlaygroundTraceNotFound = errors.New("playground run trace not found")

// PlaygroundTraceRecorder keeps the in-flight state of runs executing on this
// instance and persists it. Ledger failures are logged and never fail a run.
type PlaygroundTraceRecorder struct {
	repo     PlaygroundTraceRepository
	now      func() time.Time
	mu       sync.Mutex
	active   map[string]*PlaygroundTraceHandle
	stop     chan struct{}
	stopOnce sync.Once
}

func NewPlaygroundTraceRecorder(repo PlaygroundTraceRepository) *PlaygroundTraceRecorder {
	return &PlaygroundTraceRecorder{repo: repo, now: time.Now, active: make(map[string]*PlaygroundTraceHandle)}
}

// Start launches heartbeat, stale-row and retention maintenance.
func (r *PlaygroundTraceRecorder) Start() {
	if r == nil || r.repo == nil || r.stop != nil {
		return
	}
	r.stop = make(chan struct{})
	go r.maintain()
}

func (r *PlaygroundTraceRecorder) Stop() {
	if r == nil || r.stop == nil {
		return
	}
	r.stopOnce.Do(func() { close(r.stop) })
}

func (r *PlaygroundTraceRecorder) maintain() {
	heartbeat := time.NewTicker(playgroundTraceHeartbeatEvery / 2)
	defer heartbeat.Stop()
	sweep := time.NewTicker(5 * time.Minute)
	defer sweep.Stop()
	cleanup := time.NewTicker(time.Hour)
	defer cleanup.Stop()
	r.sweepStale()
	r.cleanup()
	for {
		select {
		case <-r.stop:
			return
		case <-heartbeat.C:
			r.heartbeat()
		case <-sweep.C:
			r.sweepStale()
		case <-cleanup.C:
			r.cleanup()
		}
	}
}

func (r *PlaygroundTraceRecorder) heartbeat() {
	r.mu.Lock()
	handles := make([]*PlaygroundTraceHandle, 0, len(r.active))
	for _, handle := range r.active {
		handles = append(handles, handle)
	}
	r.mu.Unlock()
	now := r.now()
	for _, handle := range handles {
		handle.mu.Lock()
		due := handle.dirty || now.Sub(handle.lastFlush) >= playgroundTraceHeartbeatEvery
		handle.mu.Unlock()
		if due {
			handle.flush()
		}
	}
}

func (r *PlaygroundTraceRecorder) sweepStale() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := r.repo.MarkStale(ctx, r.now().Add(-playgroundTraceStaleAfter), "任务执行中断：执行实例重启或下线，未能写回最终结果"); err != nil {
		log.Printf("playground trace stale sweep failed: %v", err)
	}
}

func (r *PlaygroundTraceRecorder) cleanup() {
	r.cleanupBatches("playground trace", r.now().Add(-PlaygroundTraceRetention), r.repo.DeleteBefore)
	r.cleanupBatches("playground request link", r.now().Add(-PlaygroundRequestLinkRetention), r.repo.DeleteLinksBefore)
}

func (r *PlaygroundTraceRecorder) cleanupBatches(name string, cutoff time.Time, deleteBefore func(context.Context, time.Time, int) (int64, error)) {
	for i := 0; i < 20; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		deleted, err := deleteBefore(ctx, cutoff, playgroundTraceCleanupBatch)
		cancel()
		if err != nil {
			log.Printf("%s retention cleanup failed: %v", name, err)
			return
		}
		if deleted < playgroundTraceCleanupBatch {
			return
		}
	}
}

// Begin opens the ledger row for a run that is about to execute.
func (r *PlaygroundTraceRecorder) Begin(userID int64, request PlaygroundRunRequest) *PlaygroundTraceHandle {
	if r == nil || r.repo == nil || userID <= 0 {
		return nil
	}
	now := r.now()
	trace := newPlaygroundRunTrace(userID, request, now)
	trace.Status = PlaygroundTraceStatusRunning
	trace.Stage = PlaygroundStageQueued
	trace.UpstreamState = UpstreamStatePending
	handle := &PlaygroundTraceHandle{recorder: r, trace: trace, pollIndex: -1}
	key := playgroundRunKey(userID, request.ID)
	r.mu.Lock()
	r.active[key] = handle
	r.mu.Unlock()
	// Keep the first write off the request path; flushMu orders it before
	// any later write of the same run.
	handle.mu.Lock()
	handle.dirty = true
	handle.mu.Unlock()
	go handle.flush()
	return handle
}

// RecordStartFailure stores a run that was rejected before it could execute.
func (r *PlaygroundTraceRecorder) RecordStartFailure(userID int64, request PlaygroundRunRequest, stage string, cause error) {
	if r == nil || r.repo == nil || userID <= 0 || cause == nil || strings.TrimSpace(request.ID) == "" {
		return
	}
	if len(request.ID) > 128 || !isPlaygroundTraceMode(request.Mode) {
		return
	}
	now := r.now()
	trace := newPlaygroundRunTrace(userID, request, now)
	trace.Status = PlaygroundTraceStatusFailed
	trace.Stage = stage
	trace.FailureStage = stage
	trace.UpstreamState = UpstreamStateNotSent
	trace.ErrorMessage = sanitizeCanvasRunError(cause.Error())
	trace.ErrorCategory = classifyPlaygroundFailure(stage, UpstreamStateNotSent, 0, "", cause, trace.ErrorMessage)
	duration := int64(0)
	trace.DurationMs = &duration
	trace.CompletedAt = &now
	ctx, cancel := context.WithTimeout(context.Background(), playgroundTraceWriteTimeout)
	defer cancel()
	// A rejected retry must not overwrite the ledger of a run that already
	// executed under the same id.
	if err := r.repo.InsertIfAbsent(ctx, &trace); err != nil {
		log.Printf("playground trace start failure write failed run=%s: %v", request.ID, err)
	}
}

// stageFor forwards a run phase change (keyed like the run map) to its ledger.
func (r *PlaygroundTraceRecorder) stageFor(key, stage, upstreamTaskID string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	handle := r.active[key]
	r.mu.Unlock()
	handle.Stage(stage, upstreamTaskID)
}

func (r *PlaygroundTraceRecorder) release(handle *PlaygroundTraceHandle) {
	if r == nil || handle == nil {
		return
	}
	key := playgroundRunKey(handle.trace.UserID, handle.trace.RunID)
	r.mu.Lock()
	if r.active[key] == handle {
		delete(r.active, key)
	}
	r.mu.Unlock()
}

func newPlaygroundRunTrace(userID int64, request PlaygroundRunRequest, now time.Time) PlaygroundRunTrace {
	source := strings.TrimSpace(request.Trace.Source)
	if source == "" {
		source = PlaygroundTraceSourcePlayground
		if request.CanvasKey != nil {
			source = PlaygroundTraceSourceCanvas
		}
	}
	trace := PlaygroundRunTrace{
		UserID:    userID,
		RunID:     strings.TrimSpace(request.ID),
		Source:    source,
		Mode:      strings.TrimSpace(request.Mode),
		Model:     truncatePlaygroundTraceText(strings.TrimSpace(request.Model), 200),
		Platform:  truncatePlaygroundTraceText(strings.TrimSpace(request.Platform), 32),
		CreatedAt: now,
		UpdatedAt: now,
		Attempts:  []PlaygroundTraceAttempt{},
	}
	if request.CanvasKey != nil {
		id := request.CanvasKey.ID
		trace.APIKeyID = &id
		if request.CanvasKey.GroupID != nil {
			groupID := *request.CanvasKey.GroupID
			trace.GroupID = &groupID
		}
		if platform := strings.TrimSpace(request.CanvasKey.Platform); platform != "" {
			trace.Platform = truncatePlaygroundTraceText(platform, 32)
		}
	}
	if request.Trace.APIKeyID > 0 {
		id := request.Trace.APIKeyID
		trace.APIKeyID = &id
	}
	if request.Trace.GroupID > 0 {
		groupID := request.Trace.GroupID
		trace.GroupID = &groupID
	}
	if platform := strings.TrimSpace(request.Trace.Platform); platform != "" {
		trace.Platform = truncatePlaygroundTraceText(platform, 32)
	}
	return trace
}

func isPlaygroundTraceMode(mode string) bool {
	switch strings.TrimSpace(mode) {
	case "chat", "image", "video", "audio":
		return true
	}
	return false
}

// PlaygroundTraceHandle is the in-flight ledger state of one run.
type PlaygroundTraceHandle struct {
	recorder  *PlaygroundTraceRecorder
	mu        sync.Mutex
	flushMu   sync.Mutex
	trace     PlaygroundRunTrace
	dirty     bool
	lastFlush time.Time
	pollIndex int
	finished  bool
	// links are written once the row id is known; linkSeen dedupes them.
	links    []PlaygroundRequestLink
	linkSeen map[string]struct{}
}

type playgroundTraceContextKey struct{}

type playgroundLoopbackOriginKey struct{}

// withPlaygroundLoopbackOrigin records this server's own gateway origin for a
// run so its calls can be told apart from provider-controlled asset hosts.
func withPlaygroundLoopbackOrigin(ctx context.Context, origin string) context.Context {
	origin = strings.TrimRight(strings.TrimSpace(origin), "/")
	if origin == "" {
		return ctx
	}
	return context.WithValue(ctx, playgroundLoopbackOriginKey{}, origin)
}

func playgroundLoopbackOriginFrom(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	origin, _ := ctx.Value(playgroundLoopbackOriginKey{}).(string)
	return origin
}

func withPlaygroundTrace(ctx context.Context, handle *PlaygroundTraceHandle) context.Context {
	if handle == nil {
		return ctx
	}
	return context.WithValue(ctx, playgroundTraceContextKey{}, handle)
}

func playgroundTraceFrom(ctx context.Context) *PlaygroundTraceHandle {
	if ctx == nil {
		return nil
	}
	handle, _ := ctx.Value(playgroundTraceContextKey{}).(*PlaygroundTraceHandle)
	return handle
}

// Stage records the current run stage.
func (h *PlaygroundTraceHandle) Stage(stage, upstreamTaskID string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	if h.finished {
		h.mu.Unlock()
		return
	}
	changed := h.trace.Stage != stage
	h.trace.Stage = stage
	if upstreamTaskID = strings.TrimSpace(upstreamTaskID); upstreamTaskID != "" {
		h.trace.UpstreamTaskID = truncatePlaygroundTraceText(sanitizeCanvasRunError(upstreamTaskID), 512)
		changed = true
		if h.trace.Mode == "video" {
			// Async video tasks bill under their stable task id, not under the
			// id of the poll that completed them.
			h.addLinkLocked(StableGrokVideoBillingRequestID(upstreamTaskID), "", "")
			h.addLinkLocked(upstreamTaskID, "", "")
		}
	}
	h.dirty = h.dirty || changed
	h.mu.Unlock()
	if changed {
		h.flush()
	}
}

// RecordAttempt appends one finished HTTP call. Repeated status polls are
// folded into a single entry so a long video task stays one row.
func (h *PlaygroundTraceHandle) RecordAttempt(attempt PlaygroundTraceAttempt) {
	if h == nil {
		return
	}
	h.mu.Lock()
	if h.finished {
		h.mu.Unlock()
		return
	}
	attempt.Error = truncatePlaygroundTraceText(sanitizeCanvasRunError(attempt.Error), 600)
	attempt.Endpoint = truncatePlaygroundTraceText(attempt.Endpoint, 300)
	h.trace.RequestCount++
	poll := attempt.Kind == PlaygroundAttemptVideoPoll
	// Successful status polls bill nothing and log no error, so only failed
	// polls need a link.
	if attempt.Target == "gateway" && (!poll || attempt.Status >= 400) {
		h.addLinkLocked(playgroundAttemptUsageRequestID(attempt), attempt.RequestID, attempt.ClientRequestID)
	}
	flushNow := true
	if poll && h.pollIndex >= 0 && h.pollIndex < len(h.trace.Attempts) {
		previous := h.trace.Attempts[h.pollIndex]
		sameOutcome := previous.Status == attempt.Status && previous.Error == attempt.Error
		attempt.Seq = previous.Seq
		attempt.Count = previous.Count + 1
		attempt.StartedAt = previous.StartedAt
		attempt.DurationMs = previous.DurationMs + attempt.DurationMs
		h.trace.Attempts[h.pollIndex] = attempt
		flushNow = !sameOutcome || h.recorder.now().Sub(h.lastFlush) >= playgroundTracePollFlushEvery
	} else if len(h.trace.Attempts) < playgroundTraceMaxAttempts {
		attempt.Seq = len(h.trace.Attempts) + 1
		if poll {
			attempt.Count = 1
			h.pollIndex = len(h.trace.Attempts)
		}
		h.trace.Attempts = append(h.trace.Attempts, attempt)
	}
	if attempt.UpstreamState != "" {
		h.trace.UpstreamState = MergeUpstreamStates(h.trace.UpstreamState, attempt.UpstreamState)
	}
	if attempt.UpstreamStatus > 0 {
		status := attempt.UpstreamStatus
		h.trace.UpstreamStatus = &status
	}
	h.dirty = true
	h.mu.Unlock()
	if flushNow {
		h.flush()
	}
}

// Finish closes the row. runErr nil means success; context cancellation
// becomes "canceled".
func (h *PlaygroundTraceHandle) Finish(status PlaygroundRunStatus, runErr error, outputCount int) *PlaygroundRunTraceSummary {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	if h.finished {
		summary := h.summaryLocked()
		h.mu.Unlock()
		return summary
	}
	now := h.recorder.now()
	h.finished = true
	h.trace.OutputCount = outputCount
	h.trace.CompletedAt = &now
	duration := now.Sub(h.trace.CreatedAt).Milliseconds()
	h.trace.DurationMs = &duration
	switch status {
	case PlaygroundRunSucceeded:
		h.trace.Status = PlaygroundTraceStatusSucceeded
		h.trace.Stage = PlaygroundStageCompleted
		h.trace.FailureStage = ""
		h.trace.ErrorCategory = ""
		h.trace.ErrorMessage = ""
		if h.trace.UpstreamState == UpstreamStatePending {
			h.trace.UpstreamState = UpstreamStateReached
		}
	default:
		h.trace.Status = PlaygroundTraceStatusFailed
		if status == PlaygroundRunCanceled {
			h.trace.Status = PlaygroundTraceStatusCanceled
		}
		h.trace.FailureStage = h.trace.Stage
		if h.trace.UpstreamState == UpstreamStatePending {
			h.trace.UpstreamState = UpstreamStateNotSent
		}
		message := ""
		if runErr != nil {
			message = sanitizeCanvasRunError(runErr.Error())
		}
		h.trace.ErrorMessage = truncatePlaygroundTraceText(message, 2000)
		gatewayStatus, errorType := 0, ""
		if last := h.lastGatewayAttemptLocked(); last != nil {
			gatewayStatus, errorType = last.Status, last.ErrorType
			if last.Status >= 400 {
				code := last.Status
				h.trace.GatewayStatus = &code
			}
		}
		if status == PlaygroundRunCanceled {
			h.trace.ErrorCategory = PlaygroundFailureCanceled
		} else {
			h.trace.ErrorCategory = classifyPlaygroundFailure(h.trace.FailureStage, h.trace.UpstreamState, gatewayStatus, errorType, runErr, message)
		}
	}
	h.dirty = true
	summary := h.summaryLocked()
	h.mu.Unlock()
	h.flush()
	h.recorder.release(h)
	return summary
}

// addLinkLocked queues a call-source link; h.mu must be held.
func (h *PlaygroundTraceHandle) addLinkLocked(usageRequestID, opsRequestID, opsClientRequestID string) {
	usageRequestID = strings.TrimSpace(usageRequestID)
	if len(usageRequestID) > playgroundLinkUsageIDMaxLen {
		usageRequestID = ""
	}
	opsRequestID = truncatePlaygroundTraceText(strings.TrimSpace(opsRequestID), 64)
	opsClientRequestID = truncatePlaygroundTraceText(strings.TrimSpace(opsClientRequestID), 64)
	if usageRequestID == "" && opsRequestID == "" && opsClientRequestID == "" {
		return
	}
	key := usageRequestID + "\x00" + opsRequestID + "\x00" + opsClientRequestID
	if _, ok := h.linkSeen[key]; ok || len(h.linkSeen) >= playgroundTraceMaxLinks {
		return
	}
	if h.linkSeen == nil {
		h.linkSeen = make(map[string]struct{})
	}
	h.linkSeen[key] = struct{}{}
	h.links = append(h.links, PlaygroundRequestLink{
		UserID:             h.trace.UserID,
		Source:             h.trace.Source,
		UsageRequestID:     usageRequestID,
		OpsRequestID:       opsRequestID,
		OpsClientRequestID: opsClientRequestID,
		CreatedAt:          h.recorder.now(),
	})
	h.dirty = true
}

// playgroundAttemptUsageRequestID is the usage_logs.request_id a gateway call
// bills under (see resolveUsageBillingRequestID).
func playgroundAttemptUsageRequestID(attempt PlaygroundTraceAttempt) string {
	if id := strings.TrimSpace(attempt.ClientRequestID); id != "" {
		return "client:" + id
	}
	if id := strings.TrimSpace(attempt.RequestID); id != "" {
		return "local:" + id
	}
	return ""
}

func (h *PlaygroundTraceHandle) lastGatewayAttemptLocked() *PlaygroundTraceAttempt {
	for i := len(h.trace.Attempts) - 1; i >= 0; i-- {
		if h.trace.Attempts[i].Target == "gateway" {
			return &h.trace.Attempts[i]
		}
	}
	return nil
}

// Summary returns the current diagnosis for the run payload.
func (h *PlaygroundTraceHandle) Summary() *PlaygroundRunTraceSummary {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.summaryLocked()
}

func (h *PlaygroundTraceHandle) summaryLocked() *PlaygroundRunTraceSummary {
	summary := &PlaygroundRunTraceSummary{
		TraceID:       h.trace.ID,
		Stage:         h.trace.Stage,
		FailureStage:  h.trace.FailureStage,
		UpstreamState: h.trace.UpstreamState,
		ErrorCategory: h.trace.ErrorCategory,
		RequestCount:  h.trace.RequestCount,
	}
	if h.trace.GatewayStatus != nil {
		summary.GatewayStatus = *h.trace.GatewayStatus
	}
	if h.trace.UpstreamStatus != nil {
		summary.UpstreamStatus = *h.trace.UpstreamStatus
	}
	return summary
}

func (h *PlaygroundTraceHandle) flush() {
	if h == nil || h.recorder == nil || h.recorder.repo == nil {
		return
	}
	h.flushMu.Lock()
	defer h.flushMu.Unlock()
	h.mu.Lock()
	snapshot := h.trace
	snapshot.Attempts = append([]PlaygroundTraceAttempt(nil), h.trace.Attempts...)
	snapshot.UpdatedAt = h.recorder.now()
	links := h.links
	h.links = nil
	h.dirty = false
	h.lastFlush = snapshot.UpdatedAt
	h.mu.Unlock()
	requeue := func(pending []PlaygroundRequestLink) {
		h.mu.Lock()
		h.links = append(pending, h.links...)
		h.dirty = true
		h.mu.Unlock()
	}
	ctx, cancel := context.WithTimeout(context.Background(), playgroundTraceWriteTimeout)
	defer cancel()
	id, err := h.recorder.repo.Upsert(ctx, &snapshot)
	if err != nil {
		log.Printf("playground trace write failed run=%s: %v", snapshot.RunID, err)
		requeue(links)
		return
	}
	if id <= 0 {
		id = snapshot.ID
	}
	if id > 0 {
		h.mu.Lock()
		h.trace.ID = id
		h.mu.Unlock()
	}
	if len(links) == 0 {
		return
	}
	if id <= 0 {
		requeue(links)
		return
	}
	for i := range links {
		links[i].TraceID = id
	}
	if err := h.recorder.repo.InsertLinks(ctx, links); err != nil {
		log.Printf("playground request link write failed run=%s: %v", snapshot.RunID, err)
		requeue(links)
	}
}

// classifyPlaygroundFailure picks the user-facing failure category.
func classifyPlaygroundFailure(stage, upstreamState string, gatewayStatus int, errorType string, cause error, message string) string {
	lower := strings.ToLower(message)
	if cause != nil && errors.Is(cause, context.Canceled) {
		return PlaygroundFailureCanceled
	}
	switch stage {
	case PlaygroundStageValidation:
		return PlaygroundFailureInvalidRequest
	case PlaygroundStageBilling:
		return PlaygroundFailureQuota
	case PlaygroundStageReferenceUpload, PlaygroundStageTaskPersist:
		return PlaygroundFailureStorage
	case PlaygroundStageResultStore:
		return PlaygroundFailureResultDownload
	}
	if (cause != nil && errors.Is(cause, context.DeadlineExceeded)) ||
		strings.Contains(lower, "deadline exceeded") || strings.Contains(lower, "timed out") || strings.Contains(lower, "timeout") {
		return PlaygroundFailureTimeout
	}
	switch upstreamState {
	case UpstreamStateReached:
		return PlaygroundFailureUpstream
	case UpstreamStateNetwork:
		return PlaygroundFailureNetwork
	case UpstreamStateUnknown:
		return PlaygroundFailureUnknown
	}
	errorType = strings.ToLower(strings.TrimSpace(errorType))
	switch {
	case gatewayStatus == http.StatusUnauthorized || errorType == "authentication_error":
		return PlaygroundFailureAuth
	case gatewayStatus == http.StatusPaymentRequired || errorType == "billing_error" || errorType == "subscription_error" ||
		strings.Contains(lower, "insufficient balance") || strings.Contains(lower, "余额不足") || strings.Contains(lower, "quota"):
		return PlaygroundFailureQuota
	case gatewayStatus == http.StatusTooManyRequests || errorType == "rate_limit_error":
		return PlaygroundFailureRateLimit
	case gatewayStatus == http.StatusForbidden || errorType == "permission_error" || errorType == "forbidden_error":
		return PlaygroundFailurePermission
	case gatewayStatus == http.StatusServiceUnavailable || strings.Contains(lower, "no available account"):
		return PlaygroundFailureNoAccount
	case gatewayStatus == http.StatusBadRequest || gatewayStatus == http.StatusNotFound ||
		gatewayStatus == http.StatusRequestEntityTooLarge || gatewayStatus == http.StatusUnprocessableEntity ||
		errorType == "invalid_request_error" || errorType == "not_found_error":
		return PlaygroundFailureInvalidRequest
	case gatewayStatus >= 400:
		return PlaygroundFailureGateway
	case gatewayStatus == 0 && stage == PlaygroundStageQueued:
		return PlaygroundFailureInternal
	}
	return PlaygroundFailureInternal
}

func truncatePlaygroundTraceText(value string, limit int) string {
	if limit <= 0 {
		return value
	}
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}

// tracedDo sends one HTTP request of a run and records it as an attempt.
// Requests to this server's own gateway carry a loopback trace token so the
// gateway can report whether the call reached an upstream provider. Calls to
// provider-controlled hosts never receive the token or any credential added
// here.
func (s *PlaygroundRunService) tracedDo(req *http.Request, kind string) (*http.Response, error) {
	gateway := playgroundSameOrigin(playgroundLoopbackOriginFrom(req.Context()), req.URL)
	if gateway && s.loopbackHeaders != nil {
		s.loopbackHeaders(req.Header)
	}
	handle := playgroundTraceFrom(req.Context())
	if handle == nil {
		return s.httpClient.Do(req)
	}
	attempt := PlaygroundTraceAttempt{Kind: kind, Method: req.Method, StartedAt: time.Now()}
	token := ""
	if gateway {
		attempt.Target = "gateway"
		attempt.Endpoint = req.URL.EscapedPath()
		token = DefaultLoopbackTraces.Begin()
		if token != "" {
			req.Header.Set(LoopbackTraceHeader, token)
		}
	} else {
		attempt.Target = "remote"
		attempt.Endpoint = req.URL.Hostname()
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		attempt.DurationMs = time.Since(attempt.StartedAt).Milliseconds()
		attempt.Error = err.Error()
		if gateway {
			outcome, ok := DefaultLoopbackTraces.Await(token, 0)
			var observed *LoopbackTraceOutcome
			if ok {
				observed = &outcome
			}
			attempt.UpstreamState = ClassifyLoopbackUpstreamState(0, observed)
			if observed != nil {
				attempt.UpstreamStatus = observed.UpstreamStatus
			}
		}
		handle.RecordAttempt(attempt)
		return nil, err
	}
	attempt.Status = resp.StatusCode
	attempt.RequestID = truncatePlaygroundTraceText(strings.TrimSpace(resp.Header.Get("X-Request-Id")), 64)
	attempt.ClientRequestID = truncatePlaygroundTraceText(strings.TrimSpace(resp.Header.Get("X-Client-Request-ID")), 64)
	if !gateway {
		attempt.RequestID, attempt.ClientRequestID = "", ""
	}
	resp.Body = &playgroundTracedBody{
		ReadCloser: resp.Body,
		capture:    resp.StatusCode >= 400,
		onClose: func(snippet []byte, readErr error) {
			attempt.DurationMs = time.Since(attempt.StartedAt).Milliseconds()
			if resp.StatusCode >= 400 {
				attempt.ErrorType, attempt.Error = playgroundTraceErrorFromBody(resp.StatusCode, snippet)
			} else if readErr != nil && !errors.Is(readErr, io.EOF) {
				attempt.Error = readErr.Error()
			}
			if gateway {
				outcome, ok := DefaultLoopbackTraces.Await(token, playgroundTraceLoopbackAwait)
				var observed *LoopbackTraceOutcome
				if ok {
					observed = &outcome
				}
				attempt.UpstreamState = ClassifyLoopbackUpstreamState(resp.StatusCode, observed)
				if observed != nil && resp.StatusCode >= 400 {
					attempt.UpstreamStatus = observed.UpstreamStatus
				}
			}
			handle.RecordAttempt(attempt)
		},
	}
	return resp, nil
}

func playgroundVideoAttemptKind(method string) string {
	if strings.EqualFold(method, http.MethodGet) {
		return PlaygroundAttemptVideoPoll
	}
	return PlaygroundAttemptVideoSubmit
}

func playgroundSameOrigin(origin string, target *url.URL) bool {
	if origin == "" || target == nil {
		return false
	}
	parsed, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return strings.EqualFold(parsed.Scheme, target.Scheme) && strings.EqualFold(parsed.Host, target.Host)
}

// SetLoopbackHeaders installs host-required headers (CDN origin secret) for
// requests to this server's own gateway. They are never sent to other hosts.
func (s *PlaygroundRunService) SetLoopbackHeaders(fn func(http.Header)) {
	if s == nil {
		return
	}
	s.loopbackHeaders = fn
}

// playgroundTracedBody reports when the caller finished with a response and
// keeps the first bytes of error bodies for the attempt record.
type playgroundTracedBody struct {
	io.ReadCloser
	capture bool
	snippet []byte
	readErr error
	once    sync.Once
	onClose func([]byte, error)
}

func (b *playgroundTracedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if n > 0 && b.capture && len(b.snippet) < playgroundTraceErrorSnippetSize {
		room := playgroundTraceErrorSnippetSize - len(b.snippet)
		if room > n {
			room = n
		}
		b.snippet = append(b.snippet, p[:room]...)
	}
	if err != nil && b.readErr == nil {
		b.readErr = err
	}
	return n, err
}

func (b *playgroundTracedBody) Close() error {
	err := b.ReadCloser.Close()
	b.once.Do(func() {
		if b.onClose != nil {
			b.onClose(b.snippet, b.readErr)
		}
	})
	return err
}

func playgroundTraceErrorFromBody(status int, body []byte) (string, string) {
	errorType := ""
	message := ""
	var payload map[string]any
	if len(body) > 0 && json.Unmarshal(body, &payload) == nil {
		if record, ok := payload["error"].(map[string]any); ok {
			if value, ok := record["message"].(string); ok {
				message = strings.TrimSpace(value)
			}
			if value, ok := record["type"].(string); ok {
				errorType = strings.TrimSpace(value)
			}
			if value, ok := record["status"].(string); ok && errorType == "" {
				errorType = strings.ToLower(strings.TrimSpace(value))
			}
		}
		if value, ok := payload["message"].(string); ok && message == "" {
			message = strings.TrimSpace(value)
		}
		if value, ok := payload["detail"].(string); ok && message == "" {
			message = strings.TrimSpace(value)
		}
	} else if snippet := playgroundNonJSONErrorSnippet(body); snippet != "" {
		message = snippet
	}
	if message == "" {
		message = http.StatusText(status)
	}
	return truncatePlaygroundTraceText(errorType, 64), sanitizePlaygroundUpstreamErrorMessage(message)
}
