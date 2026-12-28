package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
)

// LoopbackTraceHeader carries a one-time token on requests this server sends
// to its own gateway (playground runs, channel probes). The gateway capture
// middleware strips it before any handler runs, so it is never forwarded
// upstream, and records what the gateway did with the request under it.
const LoopbackTraceHeader = "X-Sub2API-Loopback-Trace"

const (
	loopbackTraceTokenBytes = 16
	loopbackTraceEntryTTL   = 30 * time.Minute
	loopbackTraceMaxEntries = 20000
)

// LoopbackTraceOutcome is what the gateway observed for one traced request.
// Only coarse, user-safe facts are serialized. The private receipt is filled
// exclusively for a registered chat probe after a successful forward.
type LoopbackTraceOutcome struct {
	Chat *LoopbackChatReceipt `json:"-"`
	// Observed is set when the request passed API key authentication and
	// entered the capture middleware. Rejections before that point (invalid
	// key, disabled user, IP rules) never set it.
	Observed bool
	// Done is set once the gateway handler chain returned.
	Done   bool
	Status int
	// AccountSelected is true once the scheduler picked an upstream account.
	AccountSelected bool
	// UpstreamStatus is the last HTTP status an upstream provider returned
	// while serving this request (0 when none was observed).
	UpstreamStatus int
	// UpstreamErrorEvents counts failed upstream attempts (failover included).
	UpstreamErrorEvents int
	// UpstreamNetworkError is set when an attempt failed without any HTTP
	// response from the provider (dial/TLS/reset/timeout).
	UpstreamNetworkError bool
	// RoutingLimited marks "no available account" / capacity rejections.
	RoutingLimited bool
	// ClientBusinessLimited marks local business rules (quota, balance,
	// group policy, model configuration) that stopped the request.
	ClientBusinessLimited bool
}

type loopbackTraceEntry struct {
	created time.Time
	outcome LoopbackTraceOutcome
	done    chan struct{}
	probe   *LoopbackChatProbe
}

// LoopbackChatProbe is registered in-process. The HTTP header carries only
// the ordinary single-use trace token, never routing parameters or IDs.
type LoopbackChatProbe struct {
	APIKeyID int64
	GroupID  int64
	Exclude  []int64
}

type LoopbackChatReceipt struct {
	GroupID     int64
	AccountID   int64
	AccountName string
}

type chatProbeKey struct{}

func ChatProbeFromContext(ctx context.Context) *LoopbackChatProbe {
	if ctx == nil {
		return nil
	}
	p, _ := ctx.Value(chatProbeKey{}).(*LoopbackChatProbe)
	return p
}

// Drawing targets require actual membership even in a shared simple-mode
// pool. A vision review (group zero) uses its key's normal group selection.
func (p *LoopbackChatProbe) AllowsAccount(account *Account) bool {
	if p == nil {
		return true
	}
	return account != nil && !slices.Contains(p.Exclude, account.ID) &&
		(p.GroupID == 0 || account.matchesSchedulingGroup(&p.GroupID))
}

// Keep permanent exclusions separate from the failover budget and any
// temporary exclusions the gateway may clear on a 503 retry.
func ChatProbeExclusions(ctx context.Context, failed map[int64]struct{}) map[int64]struct{} {
	p := ChatProbeFromContext(ctx)
	if p == nil || len(p.Exclude) == 0 {
		return failed
	}
	excluded := make(map[int64]struct{}, len(failed)+len(p.Exclude))
	maps.Copy(excluded, failed)
	for _, id := range p.Exclude {
		excluded[id] = struct{}{}
	}
	return excluded
}

// LoopbackTraceRegistry correlates loopback requests with the gateway's view
// of them inside one process. Loopback requests always target this process's
// own listener, so no cross-instance state is needed.
type LoopbackTraceRegistry struct {
	mu      sync.Mutex
	entries map[string]*loopbackTraceEntry
	now     func() time.Time
}

// DefaultLoopbackTraces is shared by the gateway middleware (handler package)
// and the services that issue loopback requests.
var DefaultLoopbackTraces = NewLoopbackTraceRegistry()

func NewLoopbackTraceRegistry() *LoopbackTraceRegistry {
	return &LoopbackTraceRegistry{entries: make(map[string]*loopbackTraceEntry), now: time.Now}
}

// Begin registers a new token. The caller must eventually Await or Discard it;
// abandoned entries expire after loopbackTraceEntryTTL.
func (r *LoopbackTraceRegistry) Begin() string {
	return r.begin(nil)
}

func (r *LoopbackTraceRegistry) BeginChatProbe(probe LoopbackChatProbe) string {
	if probe.APIKeyID <= 0 || probe.GroupID < 0 {
		return ""
	}
	probe.Exclude = slices.Clone(probe.Exclude)
	return r.begin(&probe)
}

func (r *LoopbackTraceRegistry) begin(probe *LoopbackChatProbe) string {
	if r == nil {
		return ""
	}
	buf := make([]byte, loopbackTraceTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	token := hex.EncodeToString(buf)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sweepLocked()
	if len(r.entries) >= loopbackTraceMaxEntries {
		return ""
	}
	r.entries[token] = &loopbackTraceEntry{created: r.now(), done: make(chan struct{}), probe: probe}
	return token
}

// BindChatProbe consumes the routing hint before normal group selection.
// Anonymous tokens and ordinary playground traces have no routing authority.
func (r *LoopbackTraceRegistry) BindChatProbe(ctx context.Context, token string, keyID int64) (context.Context, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	entry := r.entries[strings.TrimSpace(token)]
	if entry == nil || entry.probe == nil || entry.outcome.Observed {
		return ctx, nil
	}
	if entry.probe.APIKeyID != keyID {
		return ctx, ErrNoUsableAPIKeyGroup
	}
	probe := entry.probe
	entry.probe = nil
	return context.WithValue(ctx, chatProbeKey{}, probe), nil
}

// Observe marks a registered token as seen by the gateway. Unknown tokens
// (forged by a client, or already consumed) return false and are ignored.
func (r *LoopbackTraceRegistry) Observe(token string) bool {
	token = strings.TrimSpace(token)
	if r == nil || token == "" {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	entry := r.entries[token]
	if entry == nil || entry.outcome.Observed {
		return false
	}
	entry.outcome.Observed = true
	return true
}

// Complete stores the gateway outcome and wakes a waiting consumer.
func (r *LoopbackTraceRegistry) Complete(token string, outcome LoopbackTraceOutcome) {
	token = strings.TrimSpace(token)
	if r == nil || token == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	entry := r.entries[token]
	if entry == nil || entry.outcome.Done {
		return
	}
	outcome.Observed = true
	outcome.Done = true
	entry.outcome = outcome
	close(entry.done)
}

// Await returns the outcome for token and forgets it. When the gateway saw the
// request but its handler chain has not returned yet (the client can read a
// Content-Length body before the server handler unwinds), it waits up to
// timeout. A request the gateway never observed returns immediately.
func (r *LoopbackTraceRegistry) Await(token string, timeout time.Duration) (LoopbackTraceOutcome, bool) {
	token = strings.TrimSpace(token)
	if r == nil || token == "" {
		return LoopbackTraceOutcome{}, false
	}
	r.mu.Lock()
	entry := r.entries[token]
	if entry == nil {
		r.mu.Unlock()
		return LoopbackTraceOutcome{}, false
	}
	observed, done := entry.outcome.Observed, entry.outcome.Done
	waitCh := entry.done
	r.mu.Unlock()

	if observed && !done && timeout > 0 {
		timer := time.NewTimer(timeout)
		select {
		case <-waitCh:
		case <-timer.C:
		}
		timer.Stop()
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	entry = r.entries[token]
	if entry == nil {
		return LoopbackTraceOutcome{}, false
	}
	delete(r.entries, token)
	return entry.outcome, true
}

// Discard forgets a token without reading it.
func (r *LoopbackTraceRegistry) Discard(token string) {
	token = strings.TrimSpace(token)
	if r == nil || token == "" {
		return
	}
	r.mu.Lock()
	delete(r.entries, token)
	r.mu.Unlock()
}

func (r *LoopbackTraceRegistry) sweepLocked() {
	cutoff := r.now().Add(-loopbackTraceEntryTTL)
	for token, entry := range r.entries {
		if entry.created.Before(cutoff) {
			delete(r.entries, token)
		}
	}
}

// Len reports the number of pending entries (tests and diagnostics).
func (r *LoopbackTraceRegistry) Len() int {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.entries)
}

// Upstream state of one request or run, as shown in usage records.
const (
	// UpstreamStatePending: nothing sent yet (run still preparing).
	UpstreamStatePending = "pending"
	// UpstreamStateReached: an upstream provider answered (success or error).
	UpstreamStateReached = "reached"
	// UpstreamStateNotSent: stopped locally (validation, auth, balance,
	// rate limit, no available account) before any upstream call.
	UpstreamStateNotSent = "not_sent"
	// UpstreamStateNetwork: sent to the upstream but no HTTP response came
	// back (connection, TLS or timeout failure).
	UpstreamStateNetwork = "network"
	// UpstreamStateUnknown: the gateway accepted the request but the outcome
	// could not be determined (client gave up while it was in flight).
	UpstreamStateUnknown = "unknown"
)

// ClassifyLoopbackUpstreamState maps one gateway response plus the captured
// outcome to an upstream state. outcome may be nil when nothing was captured.
func ClassifyLoopbackUpstreamState(status int, outcome *LoopbackTraceOutcome) string {
	if outcome == nil || !outcome.Observed {
		// Rejected before API key authentication finished, or never arrived.
		return UpstreamStateNotSent
	}
	if outcome.UpstreamStatus > 0 {
		return UpstreamStateReached
	}
	if status <= 0 {
		status = outcome.Status
	}
	success := status >= 200 && status < 300
	if !outcome.Done {
		// The client stopped waiting while the gateway was still working. A 2xx
		// header means the upstream had already started answering (streams).
		if success {
			return UpstreamStateReached
		}
		return UpstreamStateUnknown
	}
	if success {
		return UpstreamStateReached
	}
	if outcome.UpstreamNetworkError {
		return UpstreamStateNetwork
	}
	if outcome.RoutingLimited || outcome.ClientBusinessLimited || !outcome.AccountSelected {
		return UpstreamStateNotSent
	}
	return UpstreamStateUnknown
}

// MergeUpstreamStates combines attempt states into one run-level state:
// reached > network > unknown > not_sent > pending.
func MergeUpstreamStates(states ...string) string {
	rank := func(state string) int {
		switch state {
		case UpstreamStateReached:
			return 4
		case UpstreamStateNetwork:
			return 3
		case UpstreamStateUnknown:
			return 2
		case UpstreamStateNotSent:
			return 1
		default:
			return 0
		}
	}
	best := UpstreamStatePending
	for _, state := range states {
		if rank(state) > rank(best) {
			best = state
		}
	}
	return best
}
