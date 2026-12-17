package requesttiming

import (
	"context"
	"io"
	"net/http/httptrace"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRequestTimingOverlappingStreamIO(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, r := Start(t.Context())
		time.Sleep(12 * time.Millisecond)
		r.RecordRead(12 * time.Millisecond)
		imageDone := TimeQueue(ctx, "image")
		time.Sleep(40 * time.Millisecond)
		imageDone()
		time.Sleep(20 * time.Millisecond)
		MarkRouting(ctx)
		userDone := TimeQueue(ctx, "user")
		time.Sleep(50 * time.Millisecond)
		userDone()
		time.Sleep(10 * time.Millisecond)
		a := BeginWebSocket(ctx)
		a.Connected(true)
		a.Sent()
		time.Sleep(100 * time.Millisecond)
		a.EndRead(true)

		// Read [0, 100] and write [20, 60] run concurrently. The final
		// ten milliseconds of processing are followed by a short flush.
		a.BeginRead()
		time.Sleep(20 * time.Millisecond)
		r.BeginWrite()
		time.Sleep(40 * time.Millisecond)
		r.EndWrite(1, nil)
		time.Sleep(40 * time.Millisecond)
		a.EndRead(true)
		time.Sleep(10 * time.Millisecond)
		r.BeginWrite()
		time.Sleep(5 * time.Millisecond)
		r.EndWrite(0, nil)
		time.Sleep(time.Second) // any work after delivery is excluded
		b := Snapshot(ctx)
		require.Equal(t, int64(347), b.TotalMs)
		require.Equal(t, int64(12), *b.ReadMs)
		require.Equal(t, int64(40), b.ImageQueueMs)
		require.Equal(t, int64(20), *b.PrepareMs)
		require.Equal(t, int64(50), b.UserQueueMs)
		require.Equal(t, int64(10), *b.RouteMs)
		require.Equal(t, int64(100), *b.BodyWaitMs)
		require.Equal(t, int64(60), *b.StreamReadMs)
		require.Equal(t, int64(45), *b.WriteMs)
		require.Equal(t, int64(10), *b.OutputMs)
		require.Equal(t, int64(292), *b.FirstWriteMs)
		require.Equal(t, int64(100), b.MaxReadGapMs)
	})
}

func TestRequestTimingRetryAndFrozenSnapshot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, r := Start(t.Context())
		firstCtx, first := TraceUpstream(ctx)
		time.Sleep(5 * time.Millisecond)
		first.Response(nil, io.EOF)
		done := TimeQueue(ctx, "account")
		time.Sleep(10 * time.Millisecond)
		done()
		_, second := TraceUpstream(ctx)
		// A late trace callback and body read from the previous attempt
		// must never give the current call a connection or first write.
		httptrace.ContextClientTrace(firstCtx).GotConn(httptrace.GotConnInfo{Reused: true})
		first.EndRead(true)
		r.BeginWrite()
		r.EndWrite(1, nil)
		time.Sleep(15 * time.Millisecond)
		second.Response(nil, io.ErrUnexpectedEOF)
		frozen := CopySnapshot(ctx, context.Background())
		time.Sleep(time.Second)
		r.BeginWrite()
		r.EndWrite(10, nil)
		b := Snapshot(CopySnapshot(frozen, t.Context()))
		require.Equal(t, int64(30), b.TotalMs)
		require.Equal(t, 2, b.Attempts)
		require.Equal(t, int64(15), b.PreviousMs)
		require.Zero(t, b.AccountQueueMs)
		require.Nil(t, b.ConnectMs)
		require.Nil(t, b.SendMs)
		require.Equal(t, int64(15), *b.WaitMs)
		require.Nil(t, b.BodyWaitMs)
		require.Nil(t, b.FirstWriteMs)
		require.Nil(t, Snapshot(context.Background()))
	})
}

func TestRequestTimingHeadersWithoutBody(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, r := Start(t.Context())
		_, a := TraceUpstream(ctx)
		time.Sleep(10 * time.Millisecond)
		a.Response(nil, nil)
		a.BeginRead()
		time.Sleep(time.Second)
		r.BeginWrite()
		r.EndWrite(5, nil) // keepalive
		time.Sleep(time.Second)
		require.Equal(t, int64(2000), *Snapshot(ctx).EmptyWaitMs)
		a.EndRead(false)
		time.Sleep(time.Second) // logging delay
		b := Snapshot(ctx)
		require.Equal(t, int64(2010), b.TotalMs)
		require.Equal(t, int64(10), *b.WaitMs)
		require.Equal(t, int64(2000), *b.EmptyWaitMs)
		require.Nil(t, b.BodyWaitMs)
		require.Nil(t, b.FirstWriteMs)
	})
}

func TestRequestTimingDisconnectedDrain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, r := Start(t.Context())
		a := BeginWebSocket(ctx)
		a.EndRead(true)
		r.BeginWrite()
		r.EndWrite(0, io.ErrClosedPipe)
		a.BeginRead()
		time.Sleep(time.Second)
		a.EndRead(true)
		b := Snapshot(ctx)
		require.True(t, b.Disconnected)
		require.Nil(t, b.FirstWriteMs)
		require.Equal(t, int64(1000), b.TotalMs)
		require.Equal(t, b.TotalMs, *b.StreamReadMs)
	})
}
