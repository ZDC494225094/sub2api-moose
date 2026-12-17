package requesttiming

import (
	"context"
	"io"
	"net/http"
	"net/http/httptrace"
	"time"
)

// Attempt belongs to one outbound call. A retry gets a fresh instance so
// late callbacks and body reads from a prior call cannot change its timings.
type Attempt struct {
	r                                *Recorder
	start, connected, sent, finished time.Time
	firstBody, lastBody, firstWrite  time.Time
	lastEvent                        time.Time
	maxGap, reads, writes            time.Duration
	reading, writing, readAgain      bool
	reused, websocket                bool
}

func beginAttempt(ctx context.Context, websocket bool) *Attempt {
	r := recorder(ctx)
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	a := &Attempt{r: r, start: time.Now(), websocket: websocket}
	if r.last == nil {
		r.firstAttempt = a.start
	}
	r.last = a
	r.attempts++
	return a
}

func BeginWebSocket(ctx context.Context) *Attempt {
	return beginAttempt(ctx, true)
}

func (a *Attempt) Connected(reused bool) {
	if a == nil {
		return
	}
	a.r.mu.Lock()
	defer a.r.mu.Unlock()
	if a.finished.IsZero() && a.firstBody.IsZero() {
		a.connected = time.Now()
		a.reused = reused
		a.sent = time.Time{}
	}
}

func (a *Attempt) Sent() {
	if a == nil {
		return
	}
	a.r.mu.Lock()
	defer a.r.mu.Unlock()
	if a.finished.IsZero() && a.firstBody.IsZero() {
		a.sent = time.Now()
	}
}

func TraceUpstream(ctx context.Context) (context.Context, *Attempt) {
	a := beginAttempt(ctx, false)
	if a == nil {
		return ctx, nil
	}
	trace := &httptrace.ClientTrace{
		GotConn: func(info httptrace.GotConnInfo) {
			a.Connected(info.Reused)
		},
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err == nil {
				a.Sent()
			}
		},
	}
	return httptrace.WithClientTrace(ctx, trace), a
}

// Response records when the response headers (or transport failure) arrived.
// Wrap the existing reader without consuming any data or changing cancellation.
func (a *Attempt) Response(resp *http.Response, err error) {
	if a == nil {
		return
	}
	a.r.mu.Lock()
	a.finished = time.Now()
	a.r.mu.Unlock()
	if err == nil && resp != nil && resp.Body != nil && resp.Body != http.NoBody {
		resp.Body = &timedBody{ReadCloser: resp.Body, attempt: a}
	}
}

type timedBody struct {
	io.ReadCloser
	attempt *Attempt
}

func (b *timedBody) Read(p []byte) (int, error) {
	b.attempt.BeginRead()
	n, err := b.ReadCloser.Read(p)
	b.attempt.EndRead(n > 0)
	return n, err
}

// Some stream handlers read ahead while writing a previous event to the
// client. Charge simultaneous I/O to the writer so the stages stay disjoint.
// Callers hold the recorder lock. No per-chunk history is retained.
func (a *Attempt) advance(now time.Time) {
	if a.writing {
		a.writes += now.Sub(a.lastEvent)
	} else if a.reading && !a.firstBody.IsZero() {
		a.reads += now.Sub(a.lastEvent)
	}
	a.lastEvent = now
}

func (a *Attempt) BeginRead() {
	if a == nil {
		return
	}
	a.r.mu.Lock()
	defer a.r.mu.Unlock()
	if !a.firstBody.IsZero() {
		a.advance(time.Now())
		a.readAgain = true
	}
	a.reading = true
}

func (a *Attempt) EndRead(received bool) {
	if a == nil {
		return
	}
	a.r.mu.Lock()
	defer a.r.mu.Unlock()
	now := time.Now()
	a.advance(now)
	a.reading = false
	if !received {
		return
	}
	if a.firstBody.IsZero() {
		a.firstBody = now
	} else {
		a.maxGap = max(a.maxGap, now.Sub(a.lastBody))
	}
	a.lastBody = now
}

// Passthrough settles usage on receipt of the terminal frame, before writing it.
func (a *Attempt) TerminalSnapshot() *Breakdown {
	if a == nil {
		return nil
	}
	a.r.mu.Lock()
	defer a.r.mu.Unlock()
	end := a.lastBody
	if end.IsZero() {
		end = time.Now()
	}
	b := a.r.breakdown(end, a.r.writeError)
	b.UntilTerminal = true
	return b
}

func (a *Attempt) BeginWrite() {
	if a != nil {
		a.r.BeginWrite()
	}
}

func (a *Attempt) EndWrite(n int, err error) {
	if a != nil {
		a.r.EndWrite(n, err)
	}
}
