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

// memoryTraceRepo is an in-memory PlaygroundTraceRepository for run tests.
type memoryTraceRepo struct {
	mu     sync.Mutex
	nextID int64
	rows   map[string]PlaygroundRunTrace
	writes int
	usage  []PlaygroundTraceUsageRow
	links  []PlaygroundRequestLink
}

func newMemoryTraceRepo() *memoryTraceRepo {
	return &memoryTraceRepo{rows: map[string]PlaygroundRunTrace{}}
}

func (m *memoryTraceRepo) key(trace *PlaygroundRunTrace) string {
	return playgroundRunKey(trace.UserID, trace.RunID)
}

func (m *memoryTraceRepo) Upsert(_ context.Context, trace *PlaygroundRunTrace) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.writes++
	key := m.key(trace)
	copyTrace := *trace
	copyTrace.Attempts = append([]PlaygroundTraceAttempt(nil), trace.Attempts...)
	if existing, ok := m.rows[key]; ok {
		copyTrace.ID = existing.ID
	} else {
		m.nextID++
		copyTrace.ID = m.nextID
	}
	m.rows[key] = copyTrace
	return copyTrace.ID, nil
}

func (m *memoryTraceRepo) InsertIfAbsent(ctx context.Context, trace *PlaygroundRunTrace) error {
	m.mu.Lock()
	_, exists := m.rows[m.key(trace)]
	m.mu.Unlock()
	if exists {
		return nil
	}
	_, err := m.Upsert(ctx, trace)
	return err
}

func (m *memoryTraceRepo) List(_ context.Context, userID int64, _ PlaygroundTraceFilter) ([]PlaygroundRunTrace, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []PlaygroundRunTrace{}
	for _, row := range m.rows {
		if row.UserID == userID {
			row.Attempts = append([]PlaygroundTraceAttempt(nil), row.Attempts...)
			out = append(out, row)
		}
	}
	return out, int64(len(out)), nil
}

func (m *memoryTraceRepo) Get(_ context.Context, userID, id int64) (*PlaygroundRunTrace, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, row := range m.rows {
		if row.UserID == userID && row.ID == id {
			row.Attempts = append([]PlaygroundTraceAttempt(nil), row.Attempts...)
			return &row, nil
		}
	}
	return nil, ErrPlaygroundTraceNotFound
}

func (m *memoryTraceRepo) GetAny(_ context.Context, id int64) (*PlaygroundRunTrace, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, row := range m.rows {
		if row.ID == id {
			row.Attempts = append([]PlaygroundTraceAttempt(nil), row.Attempts...)
			return &row, nil
		}
	}
	return nil, ErrPlaygroundTraceNotFound
}

func (m *memoryTraceRepo) UsageByRequestIDs(_ context.Context, _ int64, requestIDs []string) ([]PlaygroundTraceUsageRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	wanted := map[string]bool{}
	for _, id := range requestIDs {
		wanted[id] = true
	}
	out := []PlaygroundTraceUsageRow{}
	for _, row := range m.usage {
		if wanted[row.RequestID] {
			out = append(out, row)
		}
	}
	return out, nil
}

func (m *memoryTraceRepo) ErrorLogIDs(context.Context, int64, []string, []string, time.Time) ([]int64, error) {
	return []int64{42}, nil
}

func (m *memoryTraceRepo) MarkStale(context.Context, time.Time, string) (int64, error) { return 0, nil }

func (m *memoryTraceRepo) DeleteBefore(context.Context, time.Time, int) (int64, error) { return 0, nil }

func (m *memoryTraceRepo) InsertLinks(_ context.Context, links []PlaygroundRequestLink) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.links = append(m.links, links...)
	return nil
}

func (m *memoryTraceRepo) DeleteLinksBefore(context.Context, time.Time, int) (int64, error) {
	return 0, nil
}

func (m *memoryTraceRepo) linkRows() []PlaygroundRequestLink {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]PlaygroundRequestLink(nil), m.links...)
}

func (m *memoryTraceRepo) row(userID int64, runID string) (PlaygroundRunTrace, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	row, ok := m.rows[playgroundRunKey(userID, runID)]
	return row, ok
}

func newTracedPlaygroundService(repo PlaygroundTraceRepository) *PlaygroundRunService {
	svc := NewPlaygroundRunService()
	svc.traces = NewPlaygroundTraceRecorder(repo)
	return svc
}

func waitTerminalRun(t *testing.T, svc *PlaygroundRunService, userID int64, id string) *PlaygroundRun {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		run, _ := svc.Get(userID, id)
		if run != nil && isTerminalPlaygroundRunStatus(run.Status) && run.Trace != nil {
			return run
		}
		time.Sleep(5 * time.Millisecond)
	}
	run, _ := svc.Get(userID, id)
	t.Fatalf("run %s did not finish with a trace: %+v", id, run)
	return nil
}

// fakeGatewayCapture mimics the gateway capture middleware: it observes the
// loopback token and completes it with the given outcome after responding.
func fakeGatewayCapture(t *testing.T, outcome LoopbackTraceOutcome, respond func(http.ResponseWriter, *http.Request)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := r.Header.Get(LoopbackTraceHeader)
		if token == "" {
			t.Errorf("gateway call missing loopback trace header: %s", r.URL.Path)
		}
		observed := DefaultLoopbackTraces.Observe(token)
		w.Header().Set("X-Request-Id", "req-"+strings.TrimPrefix(r.URL.Path, "/"))
		w.Header().Set("X-Client-Request-ID", "client-1")
		respond(w, r)
		if observed {
			DefaultLoopbackTraces.Complete(token, outcome)
		}
	}
}

func TestLoopbackTraceRegistryIgnoresForgedAndRepeatedTokens(t *testing.T) {
	registry := NewLoopbackTraceRegistry()
	if registry.Observe("forged") {
		t.Fatal("unregistered token must not be observed")
	}
	token := registry.Begin()
	if token == "" || !registry.Observe(token) {
		t.Fatal("registered token should be observed once")
	}
	if registry.Observe(token) {
		t.Fatal("a token can only be observed once")
	}
	registry.Complete(token, LoopbackTraceOutcome{Status: 502, UpstreamStatus: 429})
	outcome, ok := registry.Await(token, time.Second)
	if !ok || !outcome.Done || outcome.UpstreamStatus != 429 {
		t.Fatalf("outcome = %+v ok=%v", outcome, ok)
	}
	if registry.Len() != 0 {
		t.Fatal("Await must forget the token")
	}
}

func TestLoopbackTraceRegistryAwaitSkipsUnobservedAndWaitsForObserved(t *testing.T) {
	registry := NewLoopbackTraceRegistry()
	unseen := registry.Begin()
	started := time.Now()
	if outcome, ok := registry.Await(unseen, time.Second); !ok || outcome.Observed {
		t.Fatalf("unobserved outcome = %+v ok=%v", outcome, ok)
	}
	if time.Since(started) > 200*time.Millisecond {
		t.Fatal("an unobserved request must not wait for the timeout")
	}

	seen := registry.Begin()
	registry.Observe(seen)
	go func() {
		time.Sleep(30 * time.Millisecond)
		registry.Complete(seen, LoopbackTraceOutcome{Status: 200})
	}()
	outcome, ok := registry.Await(seen, 2*time.Second)
	if !ok || !outcome.Done || outcome.Status != 200 {
		t.Fatalf("observed outcome = %+v ok=%v", outcome, ok)
	}
}

func TestClassifyLoopbackUpstreamState(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		outcome *LoopbackTraceOutcome
		want    string
	}{
		{"auth rejected before capture", 401, nil, UpstreamStateNotSent},
		{"not observed", 401, &LoopbackTraceOutcome{}, UpstreamStateNotSent},
		{"success", 200, &LoopbackTraceOutcome{Observed: true, Done: true, AccountSelected: true}, UpstreamStateReached},
		{"upstream error", 502, &LoopbackTraceOutcome{Observed: true, Done: true, AccountSelected: true, UpstreamStatus: 429}, UpstreamStateReached},
		{"network", 502, &LoopbackTraceOutcome{Observed: true, Done: true, AccountSelected: true, UpstreamNetworkError: true}, UpstreamStateNetwork},
		{"no account", 503, &LoopbackTraceOutcome{Observed: true, Done: true, RoutingLimited: true}, UpstreamStateNotSent},
		{"balance", 402, &LoopbackTraceOutcome{Observed: true, Done: true, ClientBusinessLimited: true}, UpstreamStateNotSent},
		{"rejected before scheduling", 400, &LoopbackTraceOutcome{Observed: true, Done: true}, UpstreamStateNotSent},
		{"in flight when client left", 0, &LoopbackTraceOutcome{Observed: true}, UpstreamStateUnknown},
		{"stream started", 200, &LoopbackTraceOutcome{Observed: true}, UpstreamStateReached},
		{"account picked, no upstream signal", 500, &LoopbackTraceOutcome{Observed: true, Done: true, AccountSelected: true}, UpstreamStateUnknown},
	}
	for _, tc := range cases {
		if got := ClassifyLoopbackUpstreamState(tc.status, tc.outcome); got != tc.want {
			t.Errorf("%s: got %s want %s", tc.name, got, tc.want)
		}
	}
	if got := MergeUpstreamStates(UpstreamStateNotSent, UpstreamStateReached, UpstreamStateNetwork); got != UpstreamStateReached {
		t.Fatalf("merge = %s", got)
	}
	if got := MergeUpstreamStates(UpstreamStatePending); got != UpstreamStatePending {
		t.Fatalf("merge pending = %s", got)
	}
}

func TestPlaygroundTraceRecordsLocalRejectionAsNotSent(t *testing.T) {
	server := httptest.NewServer(fakeGatewayCapture(t, LoopbackTraceOutcome{Status: 429, ClientBusinessLimited: true}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":{"type":"rate_limit_error","message":"API key rate limit exceeded"}}`))
	}))
	defer server.Close()

	repo := newMemoryTraceRepo()
	svc := newTracedPlaygroundService(repo)
	if _, err := svc.Start(3, PlaygroundRunRequest{ID: "chat-limited", Mode: "chat", APIKey: "sk-test", Model: "gpt-4o",
		Messages: []PlaygroundRunChatMessage{{Role: "user", Content: "hi"}}}, server.URL); err != nil {
		t.Fatal(err)
	}
	run := waitTerminalRun(t, svc, 3, "chat-limited")
	if run.Status != PlaygroundRunFailed || run.Trace.UpstreamState != UpstreamStateNotSent || run.Trace.ErrorCategory != PlaygroundFailureRateLimit {
		t.Fatalf("run = %+v trace = %+v", run, run.Trace)
	}
	row, ok := repo.row(3, "chat-limited")
	if !ok || row.Status != PlaygroundTraceStatusFailed || row.FailureStage != PlaygroundStageUpstreamSubmit {
		t.Fatalf("row = %+v", row)
	}
	if row.GatewayStatus == nil || *row.GatewayStatus != 429 || row.RequestCount != 1 || len(row.Attempts) != 1 {
		t.Fatalf("gateway status / attempts = %+v", row)
	}
	attempt := row.Attempts[0]
	if attempt.Target != "gateway" || attempt.Kind != PlaygroundAttemptChat || attempt.ClientRequestID != "client-1" ||
		attempt.ErrorType != "rate_limit_error" || !strings.Contains(attempt.Error, "rate limit") {
		t.Fatalf("attempt = %+v", attempt)
	}
	if DefaultLoopbackTraces.Len() != 0 {
		t.Fatalf("loopback registry leaked %d entries", DefaultLoopbackTraces.Len())
	}
}

func TestPlaygroundTraceRecordsUpstreamFailureAsReached(t *testing.T) {
	server := httptest.NewServer(fakeGatewayCapture(t, LoopbackTraceOutcome{Status: 502, AccountSelected: true, UpstreamStatus: 529}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"error":{"type":"upstream_error","message":"Upstream overloaded"}}`))
	}))
	defer server.Close()

	repo := newMemoryTraceRepo()
	svc := newTracedPlaygroundService(repo)
	if _, err := svc.Start(4, PlaygroundRunRequest{ID: "img-upstream", Mode: "image", APIKey: "sk-test", Model: "gpt-image-1", Prompt: "cat", N: 1}, server.URL); err != nil {
		t.Fatal(err)
	}
	run := waitTerminalRun(t, svc, 4, "img-upstream")
	if run.Trace.UpstreamState != UpstreamStateReached || run.Trace.UpstreamStatus != 529 || run.Trace.ErrorCategory != PlaygroundFailureUpstream {
		t.Fatalf("trace = %+v", run.Trace)
	}
	row, _ := repo.row(4, "img-upstream")
	if row.UpstreamStatus == nil || *row.UpstreamStatus != 529 || row.Mode != "image" {
		t.Fatalf("row = %+v", row)
	}
}

func TestPlaygroundTraceSeparatesRemoteDownloadAndNeverLeaksTraceHeader(t *testing.T) {
	var remote *httptest.Server
	remote = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(LoopbackTraceHeader) != "" || r.Header.Get("Authorization") != "" {
			t.Errorf("remote asset host received internal headers: %v", r.Header)
		}
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`<Error><Code>AccessDenied</Code><Message>expired</Message></Error>`))
	}))
	defer remote.Close()
	gateway := httptest.NewServer(fakeGatewayCapture(t, LoopbackTraceOutcome{Status: 200, AccountSelected: true}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"url":"` + remote.URL + `/out.png"}]}`))
	}))
	defer gateway.Close()

	repo := newMemoryTraceRepo()
	svc := newTracedPlaygroundService(repo)
	if _, err := svc.Start(5, PlaygroundRunRequest{ID: "img-download", Mode: "image", APIKey: "sk-test", Model: "gpt-image-1", Prompt: "cat", N: 1}, gateway.URL); err != nil {
		t.Fatal(err)
	}
	run := waitTerminalRun(t, svc, 5, "img-download")
	if run.Status != PlaygroundRunFailed || run.Trace.FailureStage != PlaygroundStageResultStore ||
		run.Trace.UpstreamState != UpstreamStateReached || run.Trace.ErrorCategory != PlaygroundFailureResultDownload {
		t.Fatalf("trace = %+v error=%s", run.Trace, run.Error)
	}
	row, _ := repo.row(5, "img-download")
	if len(row.Attempts) != 2 || row.Attempts[1].Target != "remote" || row.Attempts[1].Status != http.StatusForbidden ||
		strings.Contains(row.Attempts[1].Endpoint, "/out.png") {
		t.Fatalf("attempts = %+v", row.Attempts)
	}
}

func TestPlaygroundTraceSuccessLinksUsageAndRecordsOutputs(t *testing.T) {
	server := httptest.NewServer(fakeGatewayCapture(t, LoopbackTraceOutcome{Status: 200, AccountSelected: true}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"b64_json":"aW1hZ2U="}]}`))
	}))
	defer server.Close()

	repo := newMemoryTraceRepo()
	repo.usage = []PlaygroundTraceUsageRow{
		{ID: 9, RequestID: "client:client-1", InputTokens: 10, OutputTokens: 20, ActualCost: 0.5},
		{ID: 10, RequestID: "client:someone-else", ActualCost: 9},
	}
	svc := newTracedPlaygroundService(repo)
	if _, err := svc.Start(6, PlaygroundRunRequest{ID: "img-ok", Mode: "image", APIKey: "sk-test", Model: "gpt-image-1", Prompt: "cat", N: 2}, server.URL); err != nil {
		t.Fatal(err)
	}
	run := waitTerminalRun(t, svc, 6, "img-ok")
	if run.Status != PlaygroundRunSucceeded || run.Trace.UpstreamState != UpstreamStateReached || run.Trace.RequestCount != 2 {
		t.Fatalf("trace = %+v", run.Trace)
	}
	items, total, err := svc.ListTraces(context.Background(), 6, PlaygroundTraceFilter{})
	if err != nil || total != 1 || len(items) != 1 {
		t.Fatalf("list = %+v total=%d err=%v", items, total, err)
	}
	item := items[0]
	if item.Status != PlaygroundTraceStatusSucceeded || item.OutputCount != 2 || item.Attempts != nil {
		t.Fatalf("item = %+v", item)
	}
	if item.Usage == nil || item.Usage.Records != 1 || item.Usage.ActualCost != 0.5 || item.Usage.UsageLogIDs != nil {
		t.Fatalf("usage = %+v", item.Usage)
	}
	detail, err := svc.GetTrace(context.Background(), 6, item.ID)
	if err != nil || len(detail.Attempts) != 2 || detail.Usage == nil || len(detail.Usage.UsageLogIDs) != 1 || len(detail.ErrorLogIDs) != 1 {
		t.Fatalf("detail = %+v err=%v", detail, err)
	}
}

func TestPlaygroundTraceRecordsStartValidationFailure(t *testing.T) {
	repo := newMemoryTraceRepo()
	svc := newTracedPlaygroundService(repo)
	_, err := svc.Start(8, PlaygroundRunRequest{ID: "no-key", Mode: "chat", Model: "gpt-4o"}, "http://127.0.0.1:1")
	if err == nil {
		t.Fatal("expected validation error")
	}
	row, ok := repo.row(8, "no-key")
	if !ok || row.Status != PlaygroundTraceStatusFailed || row.FailureStage != PlaygroundStageValidation ||
		row.UpstreamState != UpstreamStateNotSent || row.ErrorCategory != PlaygroundFailureInvalidRequest {
		t.Fatalf("row = %+v ok=%v", row, ok)
	}
	// Unknown modes cannot be categorised and are not ledgered.
	_, _ = svc.Start(8, PlaygroundRunRequest{ID: "bad-mode", Mode: "telepathy", APIKey: "k", Model: "m"}, "http://127.0.0.1:1")
	if _, ok := repo.row(8, "bad-mode"); ok {
		t.Fatal("unsupported mode must not be recorded")
	}
}

func TestPlaygroundTraceStartFailureDoesNotOverwriteExecutedRun(t *testing.T) {
	repo := newMemoryTraceRepo()
	_, _ = repo.Upsert(context.Background(), &PlaygroundRunTrace{UserID: 9, RunID: "dup", Status: PlaygroundTraceStatusSucceeded, Mode: "chat"})
	recorder := NewPlaygroundTraceRecorder(repo)
	recorder.RecordStartFailure(9, PlaygroundRunRequest{ID: "dup", Mode: "chat", Model: "m"}, PlaygroundStageBilling, errors.New("insufficient balance"))
	row, _ := repo.row(9, "dup")
	if row.Status != PlaygroundTraceStatusSucceeded {
		t.Fatalf("existing ledger overwritten: %+v", row)
	}
}

func TestPlaygroundTraceFoldsVideoPolls(t *testing.T) {
	repo := newMemoryTraceRepo()
	recorder := NewPlaygroundTraceRecorder(repo)
	handle := recorder.Begin(2, PlaygroundRunRequest{ID: "video-1", Mode: "video", Model: "grok-video"})
	handle.RecordAttempt(PlaygroundTraceAttempt{Kind: PlaygroundAttemptVideoSubmit, Target: "gateway", Status: 200, UpstreamState: UpstreamStateReached})
	for i := 0; i < 5; i++ {
		handle.RecordAttempt(PlaygroundTraceAttempt{Kind: PlaygroundAttemptVideoPoll, Target: "gateway", Status: 200, DurationMs: 10, UpstreamState: UpstreamStateReached})
	}
	summary := handle.Finish(PlaygroundRunFailed, errors.New("video generation failed: content moderated"), 0)
	row, _ := repo.row(2, "video-1")
	if len(row.Attempts) != 2 || row.Attempts[1].Count != 5 || row.Attempts[1].DurationMs != 50 || row.RequestCount != 6 {
		t.Fatalf("attempts = %+v request_count=%d", row.Attempts, row.RequestCount)
	}
	if summary.UpstreamState != UpstreamStateReached || summary.ErrorCategory != PlaygroundFailureUpstream {
		t.Fatalf("summary = %+v", summary)
	}
}

func TestPlaygroundTraceWritesCallSourceLinks(t *testing.T) {
	repo := newMemoryTraceRepo()
	recorder := NewPlaygroundTraceRecorder(repo)
	handle := recorder.Begin(3, PlaygroundRunRequest{ID: "video-links", Mode: "video", Model: "grok-video", Trace: PlaygroundTraceMeta{Source: PlaygroundTraceSourceCanvas}})
	handle.RecordAttempt(PlaygroundTraceAttempt{Kind: PlaygroundAttemptVideoSubmit, Target: "gateway", Status: 200, RequestID: "r-submit", ClientRequestID: "c-submit"})
	handle.Stage(PlaygroundStageUpstreamPoll, "task-9")
	// Successful polls bill nothing; failed polls left an error row.
	handle.RecordAttempt(PlaygroundTraceAttempt{Kind: PlaygroundAttemptVideoPoll, Target: "gateway", Status: 200, ClientRequestID: "c-poll-ok"})
	handle.RecordAttempt(PlaygroundTraceAttempt{Kind: PlaygroundAttemptVideoPoll, Target: "gateway", Status: 502, RequestID: "r-poll", ClientRequestID: "c-poll-bad"})
	// Provider asset hosts never produce gateway rows.
	handle.RecordAttempt(PlaygroundTraceAttempt{Kind: PlaygroundAttemptAssetDownload, Target: "remote", Status: 200})
	handle.Finish(PlaygroundRunFailed, errors.New("upstream 502"), 0)

	row, _ := repo.row(3, "video-links")
	links := repo.linkRows()
	got := make([]string, 0, len(links))
	for _, link := range links {
		if link.TraceID != row.ID || link.UserID != 3 || link.Source != PlaygroundTraceSourceCanvas {
			t.Fatalf("link = %+v trace id %d", link, row.ID)
		}
		got = append(got, link.UsageRequestID+"|"+link.OpsRequestID+"|"+link.OpsClientRequestID)
	}
	want := []string{"client:c-submit|r-submit|c-submit", "grok-video:task-9||", "task-9||", "client:c-poll-bad|r-poll|c-poll-bad"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("links = %v want %v", got, want)
	}
}

func TestPlaygroundTraceRequeuesLinksWhenWriteFails(t *testing.T) {
	repo := &failingLinkTraceRepo{memoryTraceRepo: newMemoryTraceRepo(), failures: 1}
	recorder := NewPlaygroundTraceRecorder(repo)
	handle := recorder.Begin(4, PlaygroundRunRequest{ID: "chat-links", Mode: "chat", Model: "gpt-4o"})
	// Let the asynchronous first write land so the failing write below is
	// the only one in flight.
	deadline := time.Now().Add(2 * time.Second)
	for _, ok := repo.row(4, "chat-links"); !ok && time.Now().Before(deadline); _, ok = repo.row(4, "chat-links") {
		time.Sleep(time.Millisecond)
	}
	handle.RecordAttempt(PlaygroundTraceAttempt{Kind: PlaygroundAttemptChat, Target: "gateway", Status: 200, ClientRequestID: "c-chat"})
	if len(repo.linkRows()) != 0 {
		t.Fatal("failed link write must not be recorded")
	}
	handle.Finish(PlaygroundRunSucceeded, nil, 1)
	links := repo.linkRows()
	if len(links) != 1 || links[0].UsageRequestID != "client:c-chat" || links[0].Source != PlaygroundTraceSourcePlayground {
		t.Fatalf("links = %+v", links)
	}
}

type failingLinkTraceRepo struct {
	*memoryTraceRepo
	mu       sync.Mutex
	failures int
}

func (f *failingLinkTraceRepo) InsertLinks(ctx context.Context, links []PlaygroundRequestLink) error {
	f.mu.Lock()
	if f.failures > 0 {
		f.failures--
		f.mu.Unlock()
		return errors.New("db down")
	}
	f.mu.Unlock()
	return f.memoryTraceRepo.InsertLinks(ctx, links)
}

func TestPlaygroundTraceUsageRequestIDs(t *testing.T) {
	ids := playgroundTraceUsageRequestIDs(PlaygroundRunTrace{
		Mode:           "video",
		UpstreamTaskID: "task-1",
		Attempts: []PlaygroundTraceAttempt{
			{Target: "gateway", ClientRequestID: "c1", RequestID: "r1"},
			{Target: "remote", ClientRequestID: "ignored"},
			{Target: "gateway", ClientRequestID: "c1"},
		},
	})
	want := []string{"client:c1", "local:r1", "grok-video:task-1", "task-1"}
	if strings.Join(ids, ",") != strings.Join(want, ",") {
		t.Fatalf("ids = %v want %v", ids, want)
	}
}

func TestClassifyPlaygroundFailureByStage(t *testing.T) {
	if got := classifyPlaygroundFailure(PlaygroundStageReferenceUpload, UpstreamStateNotSent, 0, "", errors.New("s3 down"), "s3 down"); got != PlaygroundFailureStorage {
		t.Fatalf("reference upload = %s", got)
	}
	if got := classifyPlaygroundFailure(PlaygroundStageUpstreamSubmit, UpstreamStateNotSent, 503, "api_error", errors.New("x"), "No available accounts"); got != PlaygroundFailureNoAccount {
		t.Fatalf("no account = %s", got)
	}
	if got := classifyPlaygroundFailure(PlaygroundStageUpstreamSubmit, UpstreamStateNotSent, 402, "billing_error", errors.New("x"), "Insufficient balance"); got != PlaygroundFailureQuota {
		t.Fatalf("quota = %s", got)
	}
	if got := classifyPlaygroundFailure(PlaygroundStageUpstreamPoll, UpstreamStateReached, 0, "", context.DeadlineExceeded, "context deadline exceeded"); got != PlaygroundFailureTimeout {
		t.Fatalf("timeout = %s", got)
	}
	if got := classifyPlaygroundFailure(PlaygroundStageUpstreamSubmit, UpstreamStateNetwork, 502, "", errors.New("x"), "dial tcp"); got != PlaygroundFailureNetwork {
		t.Fatalf("network = %s", got)
	}
}
