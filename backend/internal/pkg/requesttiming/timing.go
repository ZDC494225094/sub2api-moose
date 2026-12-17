// Package requesttiming measures a single gateway request. Only elapsed times and
// transport flags cross the asynchronous usage logging boundary.
package requesttiming

import (
	"context"
	"sync"
	"time"
)

// Breakdown contains disjoint durations in milliseconds. FirstWriteMs and
// MaxReadGapMs are observations within those stages, not additional durations.
// A missing stage was not observed. A measured stage can take zero whole ms.
type Breakdown struct {
	TotalMs        int64  `json:"total_ms"`
	ReadMs         *int64 `json:"read_ms,omitempty"`
	PrepareMs      *int64 `json:"prepare_ms,omitempty"`
	UserQueueMs    int64  `json:"user_queue_ms,omitempty"`
	AccountQueueMs int64  `json:"account_queue_ms,omitempty"`
	MessageQueueMs int64  `json:"message_queue_ms,omitempty"`
	ImageQueueMs   int64  `json:"image_queue_ms,omitempty"`
	RouteMs        *int64 `json:"route_ms,omitempty"`
	Attempts       int    `json:"attempts"`
	PreviousMs     int64  `json:"previous_ms,omitempty"`
	ConnectMs      *int64 `json:"connect_ms,omitempty"`
	Reused         bool   `json:"reused,omitempty"`
	SendMs         *int64 `json:"send_ms,omitempty"`
	WaitMs         *int64 `json:"wait_ms,omitempty"`
	BodyWaitMs     *int64 `json:"body_wait_ms,omitempty"`
	EmptyWaitMs    *int64 `json:"empty_wait_ms,omitempty"`
	StreamReadMs   *int64 `json:"stream_read_ms,omitempty"`
	OutputMs       *int64 `json:"output_ms,omitempty"`
	WriteMs        *int64 `json:"write_ms,omitempty"`
	FirstWriteMs   *int64 `json:"first_write_ms,omitempty"`
	MaxReadGapMs   int64  `json:"max_read_gap_ms,omitempty"`
	Disconnected   bool   `json:"disconnected,omitempty"`
	WebSocket      bool   `json:"websocket,omitempty"`
	UntilTerminal  bool   `json:"until_terminal,omitempty"`
}

type recorderKey struct{}
type snapshotKey struct{}

type Recorder struct {
	mu                                          sync.Mutex // reads, HTTP trace callbacks and downstream writes may overlap
	start, routing, firstAttempt                time.Time
	read, userQueue, accountQueue, messageQueue time.Duration
	imageQueue                                  time.Duration
	readObserved                                bool
	attempts                                    int
	last                                        *Attempt
	lastWrite                                   time.Time
	writeError                                  bool
}

func Start(ctx context.Context) (context.Context, *Recorder) {
	return StartAt(ctx, time.Now())
}

// FirstTurn keeps the handler's initial admission and any previous account
// attempts. Direct ingress callers may supply only the frame arrival time.
func FirstTurn(ctx context.Context, start time.Time) (context.Context, *Recorder) {
	if r := recorder(ctx); r != nil && r.start.Equal(start) {
		return ctx, r
	}
	return StartAt(ctx, start)
}

// StartAt creates a fresh recorder for each accepted WebSocket turn, excluding
// client think time between messages on a persistent connection.
func StartAt(ctx context.Context, start time.Time) (context.Context, *Recorder) {
	if start.IsZero() {
		start = time.Now()
	}
	r := &Recorder{start: start}
	return context.WithValue(ctx, recorderKey{}, r), r
}

func recorder(ctx context.Context) *Recorder {
	r, _ := ctx.Value(recorderKey{}).(*Recorder)
	return r
}

// CopySnapshot freezes the observations before the billing worker is queued.
// A later copy (from the detached context to the worker) reuses the snapshot.
func CopySnapshot(parent, dest context.Context) context.Context {
	if snapshot := Snapshot(parent); snapshot != nil {
		return context.WithValue(dest, snapshotKey{}, snapshot)
	}
	return dest
}

func Snapshot(ctx context.Context) *Breakdown {
	if ctx == nil {
		return nil
	}
	if frozen, ok := ctx.Value(snapshotKey{}).(*Breakdown); ok {
		return frozen
	}
	r := recorder(ctx)
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.breakdown(time.Now(), ctx.Err() != nil || r.writeError)
}

// MarkRouting marks the first user concurrency check after request validation.
func MarkRouting(ctx context.Context) {
	if r := recorder(ctx); r != nil {
		r.mu.Lock()
		if r.routing.IsZero() && r.last == nil {
			r.routing = time.Now()
		}
		r.mu.Unlock()
	}
}

// TimeQueue records only initial waits. Once forwarding begins, further waits
// are included in the previous calls and rescheduling interval.
func TimeQueue(ctx context.Context, kind string) func() {
	r := recorder(ctx)
	if r == nil {
		return func() {}
	}
	start := time.Now()
	return func() {
		d := time.Since(start)
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.last != nil {
			return
		}
		switch kind {
		case "user":
			r.userQueue += d
		case "account":
			r.accountQueue += d
		case "message":
			r.messageQueue += d
		case "image":
			r.imageQueue += d
		}
	}
}

func (r *Recorder) RecordRead(d time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.routing.IsZero() && r.last == nil {
		r.readObserved = true
		r.read += d
	}
}

// Ignore queue pings and keepalives sent before the upstream body arrived.
func (r *Recorder) BeginWrite() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if a := r.last; a != nil && !a.firstBody.IsZero() {
		a.advance(time.Now())
		a.writing = true
	}
}

func (r *Recorder) EndWrite(n int, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	end := time.Now()
	r.lastWrite = end
	r.writeError = r.writeError || err != nil
	a := r.last
	if a == nil || !a.writing {
		return
	}
	a.advance(end)
	a.writing = false
	if n > 0 && err == nil && a.firstWrite.IsZero() {
		a.firstWrite = end
	}
}

func (r *Recorder) elapsed(t time.Time) int64 {
	return t.Sub(r.start).Milliseconds()
}

func (r *Recorder) breakdown(now time.Time, disconnected bool) *Breakdown {
	a := r.last
	end := r.lastWrite
	// A disconnect can leave a detached reader draining upstream usage. Never
	// represent the drain as a completed write to the user's connection.
	if end.IsZero() || disconnected || (a != nil && end.Before(a.start)) {
		end = now
	} else if a != nil {
		// A heartbeat may be the only write before an upstream timeout.
		if a.firstBody.IsZero() && a.reading {
			end = now
		} else if end.Before(a.lastEvent) {
			end = a.lastEvent
		} else if end.Before(a.finished) {
			end = a.finished
		}
	}
	b := &Breakdown{
		TotalMs: r.elapsed(end), Attempts: r.attempts, Disconnected: disconnected,
		UserQueueMs: r.userQueue.Milliseconds(), AccountQueueMs: r.accountQueue.Milliseconds(),
		MessageQueueMs: r.messageQueue.Milliseconds(), ImageQueueMs: r.imageQueue.Milliseconds(),
	}
	if r.readObserved {
		b.ReadMs = new(r.read.Milliseconds())
	}
	// The image limiter can run before the first user concurrency check.
	prepared := r.read.Milliseconds() + b.ImageQueueMs
	if !r.routing.IsZero() {
		b.PrepareMs = new(max(0, r.elapsed(r.routing)-prepared))
		prepared += *b.PrepareMs
	}
	if a == nil {
		// No transport observation (e.g. local rejection).
		// Leave the remaining duration unattributed.
		return b
	}
	first := r.elapsed(r.firstAttempt)
	b.RouteMs = new(max(0, first-prepared-b.UserQueueMs-b.AccountQueueMs-b.MessageQueueMs))
	b.PreviousMs = r.elapsed(a.start) - first
	cursor := r.elapsed(a.start)
	// Subtract offsets, rather than independently rounding each duration.
	stage := func(t time.Time) *int64 {
		if t.IsZero() || t.After(end) || r.elapsed(t) < cursor {
			return nil
		}
		ms := r.elapsed(t) - cursor
		cursor += ms
		return &ms
	}
	b.ConnectMs = stage(a.connected)
	b.Reused = a.reused
	b.WebSocket = a.websocket
	b.SendMs = stage(a.sent)
	b.WaitMs = stage(a.finished)
	if a.firstBody.IsZero() {
		// Read returned EOF/an error before the first byte, or cancellation
		// ended the request while a reader was still waiting for it.
		if a.reading {
			b.EmptyWaitMs = stage(end)
		} else {
			b.EmptyWaitMs = stage(a.lastEvent)
		}
		return b
	}
	b.BodyWaitMs = stage(a.firstBody)
	// Project any still-active read up to the snapshot endpoint without
	// changing the recorder, which may still be handling a partial response.
	reads := a.reads
	if a.reading && !a.writing && end.After(a.lastEvent) {
		reads += end.Sub(a.lastEvent)
	}
	write := min(a.writes.Milliseconds(), b.TotalMs-cursor)
	read := min(reads.Milliseconds(), b.TotalMs-cursor-write)
	if a.readAgain {
		b.StreamReadMs = &read
	}
	b.OutputMs = new(b.TotalMs - cursor - write - read)
	if !a.firstWrite.IsZero() {
		b.FirstWriteMs = new(r.elapsed(a.firstWrite))
	}
	if !a.firstWrite.IsZero() || write > 0 {
		b.WriteMs = &write
	}
	b.MaxReadGapMs = a.maxGap.Milliseconds()
	return b
}
