package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type probeRepoStub struct {
	mu        sync.Mutex
	cfg       ChannelMonitorV2ProbeConfig
	results   []ChannelMonitorV2ProbeResult
	busy      map[ChannelMonitorV2ProbeTarget]bool
	keyID     int64
	groups    map[int64]ChannelMonitorV2ProbeGroupInfo
	excludes  []int64
	updateErr error
}

func (r *probeRepoStub) GetConfig(context.Context) (*ChannelMonitorV2ProbeConfig, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cfg := r.cfg
	return &cfg, nil
}

func (r *probeRepoStub) UpdateConfig(_ context.Context, cfg ChannelMonitorV2ProbeConfig, expected int) (*ChannelMonitorV2ProbeConfig, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.updateErr != nil {
		return nil, r.updateErr
	}
	if expected != r.cfg.Version {
		return nil, ErrChannelMonitorV2ProbeConfigConflict
	}
	cfg.Version = expected + 1
	r.cfg = cfg
	return &cfg, nil
}

func (r *probeRepoStub) InsertResult(_ context.Context, result *ChannelMonitorV2ProbeResult) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.results = append(r.results, *result)
	return int64(len(r.results)), nil
}

func (r *probeRepoStub) LatestByTarget(_ context.Context, since time.Time) (map[ChannelMonitorV2ProbeTarget]ChannelMonitorV2ProbeResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[ChannelMonitorV2ProbeTarget]ChannelMonitorV2ProbeResult{}
	for _, result := range r.results {
		if result.CreatedAt.Before(since) {
			continue
		}
		key := ChannelMonitorV2ProbeTarget{GroupID: result.GroupID, Model: result.Model}
		if existing, ok := out[key]; !ok || result.CreatedAt.After(existing.CreatedAt) {
			out[key] = result
		}
	}
	return out, nil
}

func (r *probeRepoStub) RecentByTarget(_ context.Context, _ time.Time, _ int) (map[ChannelMonitorV2ProbeTarget][]ChannelMonitorV2ProbeResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[ChannelMonitorV2ProbeTarget][]ChannelMonitorV2ProbeResult{}
	for i := len(r.results) - 1; i >= 0; i-- {
		result := r.results[i]
		key := ChannelMonitorV2ProbeTarget{GroupID: result.GroupID, Model: result.Model}
		out[key] = append(out[key], result)
	}
	return out, nil
}

func (r *probeRepoStub) HasRealTraffic(_ context.Context, groupID int64, model string, _ time.Time, exclude int64) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.excludes = append(r.excludes, exclude)
	return r.busy[ChannelMonitorV2ProbeTarget{GroupID: groupID, Model: model}], nil
}

func (r *probeRepoStub) FindManagedKeyID(context.Context, int64, int64, string) (int64, error) {
	return r.keyID, nil
}

func (r *probeRepoStub) GroupInfo(_ context.Context, ids []int64) (map[int64]ChannelMonitorV2ProbeGroupInfo, error) {
	out := map[int64]ChannelMonitorV2ProbeGroupInfo{}
	for _, id := range ids {
		if info, ok := r.groups[id]; ok {
			out[id] = info
		}
	}
	return out, nil
}

func (r *probeRepoStub) Prune(context.Context, time.Time) (int64, error) { return 0, nil }

func (r *probeRepoStub) OverlayMatrix(context.Context, ChannelMonitorV2Filter, ChannelMonitorV2Config, *ChannelMonitorV2Matrix, bool) error {
	return nil
}

func (r *probeRepoStub) OverlayModels(context.Context, ChannelMonitorV2Filter, ChannelMonitorV2Config, *ChannelMonitorV2List[ChannelMonitorV2ModelRow], bool) error {
	return nil
}

func (r *probeRepoStub) OverlaySnapshot(context.Context, ChannelMonitorV2Filter, ChannelMonitorV2Config, *ChannelMonitorV2Snapshot, bool) error {
	return nil
}

type probeKeyStoreStub struct {
	created []CreateAPIKeyRequest
	key     string
	err     error
}

func (k *probeKeyStoreStub) GetByID(_ context.Context, id int64) (*APIKey, error) {
	return &APIKey{ID: id, Key: k.key}, nil
}

func (k *probeKeyStoreStub) Create(_ context.Context, _ int64, req CreateAPIKeyRequest) (*APIKey, error) {
	if k.err != nil {
		return nil, k.err
	}
	k.created = append(k.created, req)
	return &APIKey{ID: 99, Key: k.key}, nil
}

func newProbeServiceForTest(repo *probeRepoStub, keys *probeKeyStoreStub, base string) *ChannelMonitorV2ProbeService {
	return NewChannelMonitorV2ProbeService(repo, nil, nil, keys, nil, ChannelMonitorV2ProbeOptions{
		BaseURL: func() string { return base },
	})
}

func probeUser(id int64) *int64 { return &id }

func TestNormalizeChannelMonitorV2ProbeConfig(t *testing.T) {
	cfg := ChannelMonitorV2ProbeConfig{Targets: []ChannelMonitorV2ProbeTarget{{GroupID: 2, Model: " b "}, {GroupID: 1, Model: "a"}, {GroupID: 2, Model: "b"}}}
	if err := NormalizeChannelMonitorV2ProbeConfig(&cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.IntervalMinutes != 5 || len(cfg.Targets) != 2 || cfg.Targets[0].GroupID != 1 || cfg.Targets[1].Model != "b" {
		t.Fatalf("cfg = %+v", cfg)
	}
	bad := ChannelMonitorV2ProbeConfig{IntervalMinutes: 7}
	if err := NormalizeChannelMonitorV2ProbeConfig(&bad); !errors.Is(err, ErrChannelMonitorV2ProbeInvalidConfig) {
		t.Fatalf("interval err = %v", err)
	}
	enabledWithoutUser := ChannelMonitorV2ProbeConfig{Enabled: true}
	if err := NormalizeChannelMonitorV2ProbeConfig(&enabledWithoutUser); !errors.Is(err, ErrChannelMonitorV2ProbeInvalidConfig) {
		t.Fatalf("enabling without a probe account must fail: %v", err)
	}
	tooMany := ChannelMonitorV2ProbeConfig{}
	for i := 0; i <= ChannelMonitorV2ProbeMaxTargets; i++ {
		tooMany.Targets = append(tooMany.Targets, ChannelMonitorV2ProbeTarget{GroupID: int64(i + 1), Model: "m"})
	}
	if err := NormalizeChannelMonitorV2ProbeConfig(&tooMany); !errors.Is(err, ErrChannelMonitorV2ProbeInvalidConfig) {
		t.Fatalf("target cap err = %v", err)
	}
}

func TestClassifyChannelMonitorV2Probe(t *testing.T) {
	cases := []struct {
		name     string
		call     channelMonitorV2ProbeCall
		outcome  string
		state    string
		category string
	}{
		{"success", channelMonitorV2ProbeCall{Status: 200}, ChannelMonitorV2ProbeOutcomeOK, UpstreamStateReached, ""},
		{"probe account out of balance", channelMonitorV2ProbeCall{Status: 402, ErrorType: "billing_error", Error: "Insufficient balance",
			Outcome: &LoopbackTraceOutcome{Observed: true, Done: true, ClientBusinessLimited: true}}, ChannelMonitorV2ProbeOutcomeSetup, UpstreamStateNotSent, "quota_or_balance"},
		{"key rejected before capture", channelMonitorV2ProbeCall{Status: 401, Error: "Invalid API key"}, ChannelMonitorV2ProbeOutcomeSetup, UpstreamStateNotSent, "authentication"},
		{"no available account is an outage", channelMonitorV2ProbeCall{Status: 503, ErrorType: "api_error", Error: "No available accounts",
			Outcome: &LoopbackTraceOutcome{Observed: true, Done: true, RoutingLimited: true}}, ChannelMonitorV2ProbeOutcomeFail, UpstreamStateNotSent, "account_pool_unavailable"},
		{"upstream 529", channelMonitorV2ProbeCall{Status: 502, UpstreamStatus: 529, Error: "overloaded",
			Outcome: &LoopbackTraceOutcome{Observed: true, Done: true, AccountSelected: true, UpstreamStatus: 529}}, ChannelMonitorV2ProbeOutcomeFail, UpstreamStateReached, "rate_or_capacity"},
		{"stream error after 200", channelMonitorV2ProbeCall{Status: 200, Error: "upstream stream closed", StreamError: true}, ChannelMonitorV2ProbeOutcomeFail, UpstreamStateReached, "other"},
		{"loopback unreachable", channelMonitorV2ProbeCall{Error: "dial tcp: connection refused", Transport: true}, ChannelMonitorV2ProbeOutcomeFail, UpstreamStateUnknown, "transport_or_stream"},
	}
	for _, tc := range cases {
		outcome, state, category := classifyChannelMonitorV2Probe(tc.call)
		if outcome != tc.outcome || state != tc.state || category != tc.category {
			t.Errorf("%s: got %s/%s/%s want %s/%s/%s", tc.name, outcome, state, category, tc.outcome, tc.state, tc.category)
		}
	}
}

func TestChannelMonitorV2ProbeAccumulatorHidesSetupFromUsers(t *testing.T) {
	acc := &ChannelMonitorV2ProbeAccumulator{}
	at := time.Now()
	ttft := 300
	acc.Add(ChannelMonitorV2ProbeOutcomeOK, &ttft, &ttft, at, "")
	acc.Add(ChannelMonitorV2ProbeOutcomeSetup, nil, nil, at.Add(time.Minute), "quota_or_balance")
	user := acc.Summary(false)
	if user.Count != 1 || user.Setup != 0 || user.Status != "healthy" || user.LastOutcome != "" {
		t.Fatalf("user summary = %+v", user)
	}
	admin := acc.Summary(true)
	if admin.Count != 2 || admin.Setup != 1 || admin.LastOutcome != ChannelMonitorV2ProbeOutcomeSetup || *admin.AvgTTFTMs != 300 {
		t.Fatalf("admin summary = %+v", admin)
	}
	onlySetup := &ChannelMonitorV2ProbeAccumulator{}
	onlySetup.Add(ChannelMonitorV2ProbeOutcomeSetup, nil, nil, at, "authentication")
	if onlySetup.Summary(false) != nil {
		t.Fatal("setup-only cells must not be shown to users")
	}
	mixed := &ChannelMonitorV2ProbeAccumulator{}
	mixed.Add(ChannelMonitorV2ProbeOutcomeOK, nil, nil, at, "")
	mixed.Add(ChannelMonitorV2ProbeOutcomeFail, nil, nil, at, "timeout")
	if mixed.Summary(false).Status != "warning" {
		t.Fatalf("mixed status = %s", mixed.Summary(false).Status)
	}
}

func TestChannelMonitorV2ProbeSkipsBusyAndRecentTargets(t *testing.T) {
	var calls int
	var mu sync.Mutex
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		mu.Unlock()
		if got := r.Header.Get("Authorization"); got != "Bearer sk-probe" {
			t.Errorf("authorization = %q", got)
		}
		if r.Header.Get(LoopbackTraceHeader) == "" || r.Header.Get("User-Agent") != channelMonitorV2ProbeUserAgent {
			t.Errorf("missing probe headers: %v", r.Header)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"H\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[],\"usage\":{\"prompt_tokens\":8,\"completion_tokens\":1}}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer gateway.Close()

	idle := ChannelMonitorV2ProbeTarget{GroupID: 1, Model: "gpt-4o-mini"}
	busy := ChannelMonitorV2ProbeTarget{GroupID: 1, Model: "gpt-4o"}
	recent := ChannelMonitorV2ProbeTarget{GroupID: 2, Model: "claude-haiku"}
	now := time.Now()
	repo := &probeRepoStub{
		cfg: ChannelMonitorV2ProbeConfig{Version: 1, Enabled: true, IntervalMinutes: 5, ProbeUserID: probeUser(42),
			Targets: []ChannelMonitorV2ProbeTarget{idle, busy, recent}},
		busy:    map[ChannelMonitorV2ProbeTarget]bool{busy: true},
		groups:  map[int64]ChannelMonitorV2ProbeGroupInfo{1: {Name: "OpenAI", Platform: "openai", Active: true}, 2: {Name: "Claude", Platform: "anthropic", Active: true}},
		results: []ChannelMonitorV2ProbeResult{{GroupID: recent.GroupID, Model: recent.Model, CreatedAt: now.Add(-time.Minute), Outcome: ChannelMonitorV2ProbeOutcomeOK}},
	}
	keys := &probeKeyStoreStub{key: "sk-probe"}
	svc := newProbeServiceForTest(repo, keys, gateway.URL)

	cfg, _ := repo.GetConfig(context.Background())
	due := svc.dueTargets(context.Background(), cfg, now)
	if len(due) != 1 || due[0] != idle {
		t.Fatalf("due = %+v", due)
	}
	for _, exclude := range repo.excludes {
		if exclude != 42 {
			t.Fatalf("traffic check must exclude the probe account, got %d", exclude)
		}
	}
	result := svc.probeAndStore(context.Background(), cfg, idle, ChannelMonitorV2ProbeTriggerSchedule)
	if result.Outcome != ChannelMonitorV2ProbeOutcomeOK || result.Platform != "openai" || result.InputTokens != 8 || result.OutputTokens != 1 || result.TTFTMs == nil {
		t.Fatalf("result = %+v", result)
	}
	if len(keys.created) != 1 || keys.created[0].Name != ChannelMonitorV2ProbeKeyName(1) || *keys.created[0].GroupID != 1 {
		t.Fatalf("managed key creation = %+v", keys.created)
	}
	// The managed key is cached: a second probe does not create another one.
	_ = svc.probeAndStore(context.Background(), cfg, idle, ChannelMonitorV2ProbeTriggerManual)
	if len(keys.created) != 1 || calls != 2 {
		t.Fatalf("keys=%d calls=%d", len(keys.created), calls)
	}
	// A minute later nothing is due: the idle and recent targets were just
	// probed and the busy target waits for its next check time.
	repo.excludes = nil
	if due := svc.dueTargets(context.Background(), cfg, now.Add(time.Minute)); len(due) != 0 || len(repo.excludes) != 0 {
		t.Fatalf("due=%+v traffic checks=%d", due, len(repo.excludes))
	}
	// After the interval the busy target is checked again; it is now idle.
	repo.mu.Lock()
	repo.busy = map[ChannelMonitorV2ProbeTarget]bool{}
	repo.mu.Unlock()
	due = svc.dueTargets(context.Background(), cfg, now.Add(6*time.Minute))
	foundBusy := false
	for _, target := range due {
		if target == busy {
			foundBusy = true
		}
	}
	if !foundBusy {
		t.Fatalf("busy target not rechecked after its interval: %+v", due)
	}
	if DefaultLoopbackTraces.Len() != 0 {
		t.Fatalf("loopback registry leaked %d entries", DefaultLoopbackTraces.Len())
	}
}

func TestChannelMonitorV2ProbeSetupFailureWhenKeyCannotBeCreated(t *testing.T) {
	repo := &probeRepoStub{
		cfg:    ChannelMonitorV2ProbeConfig{Version: 1, Enabled: true, IntervalMinutes: 5, ProbeUserID: probeUser(7), Targets: []ChannelMonitorV2ProbeTarget{{GroupID: 3, Model: "m"}}},
		groups: map[int64]ChannelMonitorV2ProbeGroupInfo{3: {Name: "VIP", Platform: "openai", Active: true}},
	}
	keys := &probeKeyStoreStub{err: errors.New("group not allowed")}
	svc := newProbeServiceForTest(repo, keys, "http://127.0.0.1:1")
	cfg, _ := repo.GetConfig(context.Background())
	result := svc.probeAndStore(context.Background(), cfg, cfg.Targets[0], ChannelMonitorV2ProbeTriggerSchedule)
	if result.Outcome != ChannelMonitorV2ProbeOutcomeSetup || result.ErrorCategory != "probe_setup" || !strings.Contains(result.ErrorMessage, "group not allowed") {
		t.Fatalf("result = %+v", result)
	}
	if len(repo.results) != 1 {
		t.Fatal("setup failures are stored so admins can see them")
	}
}

func TestChannelMonitorV2ProbeRunNowOnlyForSavedTargets(t *testing.T) {
	repo := &probeRepoStub{cfg: ChannelMonitorV2ProbeConfig{Version: 1, IntervalMinutes: 5, ProbeUserID: probeUser(7), Targets: []ChannelMonitorV2ProbeTarget{{GroupID: 3, Model: "m"}}}}
	svc := newProbeServiceForTest(repo, &probeKeyStoreStub{}, "http://127.0.0.1:1")
	if _, err := svc.RunNow(context.Background(), ChannelMonitorV2ProbeTarget{GroupID: 9, Model: "other"}); !errors.Is(err, ErrChannelMonitorV2ProbeInvalidConfig) {
		t.Fatalf("unsaved target err = %v", err)
	}
}

func TestChannelMonitorV2ProbeExcludesProbeAccountFromRanking(t *testing.T) {
	repo := &probeRepoStub{cfg: ChannelMonitorV2ProbeConfig{ProbeUserID: probeUser(5)}}
	svc := newProbeServiceForTest(repo, &probeKeyStoreStub{}, "")
	one, five := int64(1), int64(5)
	rows := svc.ExcludeProbeUsers(context.Background(), []ChannelMonitorV2UserRow{{UserID: &one}, {UserID: &five}})
	if len(rows) != 1 || *rows[0].UserID != 1 {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestChannelMonitorV2ProbeOverlayStampsMarkedFromConfig(t *testing.T) {
	repo := &probeRepoStub{cfg: ChannelMonitorV2ProbeConfig{Version: 1, IntervalMinutes: 5, MarkResults: true}}
	svc := newProbeServiceForTest(repo, &probeKeyStoreStub{}, "")
	matrix := func() *ChannelMonitorV2Matrix {
		return &ChannelMonitorV2Matrix{Items: []ChannelMonitorV2MatrixRow{{
			Probe:   &ChannelMonitorV2ProbeSummary{Count: 1},
			Buckets: []ChannelMonitorV2TrendPoint{{Probe: &ChannelMonitorV2ProbeSummary{Count: 1}}, {}},
		}}}
	}
	marked := matrix()
	svc.OverlayMatrix(context.Background(), ChannelMonitorV2Filter{}, ChannelMonitorV2Config{}, marked, false)
	if !marked.Items[0].Probe.Marked || !marked.Items[0].Buckets[0].Probe.Marked || marked.Items[0].Buckets[1].Probe != nil {
		t.Fatalf("marked overlay = %+v", marked.Items[0])
	}

	// Saving "show as regular data" applies to the next read at once.
	if _, err := svc.UpdateConfig(context.Background(), ChannelMonitorV2ProbeConfig{Version: 1, IntervalMinutes: 5, MarkResults: false}, 1); err != nil {
		t.Fatal(err)
	}
	plain := matrix()
	svc.OverlayMatrix(context.Background(), ChannelMonitorV2Filter{}, ChannelMonitorV2Config{}, plain, false)
	if plain.Items[0].Probe.Marked || plain.Items[0].Buckets[0].Probe.Marked {
		t.Fatalf("plain overlay = %+v", plain.Items[0])
	}
	snap := &ChannelMonitorV2Snapshot{Probe: &ChannelMonitorV2ProbeSummary{Count: 2}, Trend: []ChannelMonitorV2TrendPoint{{Probe: &ChannelMonitorV2ProbeSummary{Count: 2}}}}
	svc.OverlaySnapshot(context.Background(), ChannelMonitorV2Filter{}, ChannelMonitorV2Config{}, snap, false)
	if snap.Probe.Marked || snap.Trend[0].Probe.Marked {
		t.Fatalf("plain snapshot = %+v", snap)
	}
}

func TestChannelMonitorV2ProbeUpdateConfigResetsCaches(t *testing.T) {
	repo := &probeRepoStub{cfg: ChannelMonitorV2ProbeConfig{Version: 3, IntervalMinutes: 5}}
	svc := newProbeServiceForTest(repo, &probeKeyStoreStub{}, "")
	svc.keyCache[channelMonitorV2ProbeKeyRef{userID: 1, groupID: 1}] = channelMonitorV2ProbeKey{key: "old"}
	updated, err := svc.UpdateConfig(context.Background(), ChannelMonitorV2ProbeConfig{Version: 3, IntervalMinutes: 10, ProbeUserID: probeUser(2), Enabled: true}, 1)
	if err != nil || updated.Version != 4 || updated.IntervalMinutes != 10 {
		t.Fatalf("updated = %+v err=%v", updated, err)
	}
	if len(svc.keyCache) != 0 {
		t.Fatal("changing the config must drop cached probe keys")
	}
	if _, err := svc.UpdateConfig(context.Background(), ChannelMonitorV2ProbeConfig{Version: 3, IntervalMinutes: 5}, 1); !errors.Is(err, ErrChannelMonitorV2ProbeConfigConflict) {
		t.Fatalf("stale version err = %v", err)
	}
}
