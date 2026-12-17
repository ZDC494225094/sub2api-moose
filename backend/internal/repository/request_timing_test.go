package repository

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requesttiming"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// Exercise both sides of the actual HTTP transport. Gate each upstream chunk on
// the preceding client read, so buffering cannot collapse the two reads.
func TestRequestTimingThroughGatewayAndUpstream(t *testing.T) {
	nextChunk := make(chan struct{}, 2)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/retry" {
			http.Error(w, "retry", http.StatusServiceUnavailable)
			return
		}
		time.Sleep(10 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
			return
		case <-nextChunk:
		}
		_, _ = io.WriteString(w, "first")
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
			return
		case <-nextChunk:
		}
		time.Sleep(12 * time.Millisecond)
		_, _ = io.WriteString(w, "last")
	}))
	defer provider.Close()
	upstream := NewHTTPUpstream(nil)
	var snapshot context.Context
	router := gin.New()
	router.POST("/v1/messages", middleware.GatewayRequestTiming, func(c *gin.Context) {
		ctx := c.Request.Context()
		_, err := io.ReadAll(c.Request.Body)
		require.NoError(t, err)
		requesttiming.MarkRouting(ctx)
		stopWait := requesttiming.TimeQueue(ctx, "user")
		_, _ = c.Writer.WriteString(":ping\n\n")
		c.Writer.Flush()
		time.Sleep(8 * time.Millisecond)
		stopWait()
		require.Nil(t, requesttiming.Snapshot(ctx).FirstWriteMs)

		call := func(path string) *http.Response {
			req, err := http.NewRequestWithContext(httputil.DetachUpstreamContext(ctx), http.MethodPost, provider.URL+path, nil)
			require.NoError(t, err)
			resp, err := upstream.Do(req, "", 1, 1)
			require.NoError(t, err)
			return resp
		}
		failed := call("/retry")
		_, err = io.Copy(io.Discard, failed.Body)
		require.NoError(t, err)
		require.NoError(t, failed.Body.Close())
		time.Sleep(8 * time.Millisecond)
		resp := call("/reply")
		defer resp.Body.Close()
		time.Sleep(8 * time.Millisecond)
		nextChunk <- struct{}{}
		chunk := make([]byte, 5)
		_, err = io.ReadFull(resp.Body, chunk)
		require.NoError(t, err)
		_, _ = c.Writer.Write(chunk)
		c.Writer.Flush()
		nextChunk <- struct{}{}
		_, err = io.Copy(c.Writer, resp.Body)
		require.NoError(t, err)
		snapshot = requesttiming.CopySnapshot(ctx, context.Background())
	})
	out := httptest.NewRecorder()
	router.ServeHTTP(out, httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader("{}")))
	require.Equal(t, ":ping\n\nfirstlast", out.Body.String())
	timing := requesttiming.Snapshot(snapshot)
	require.NotNil(t, timing)
	require.Equal(t, 2, timing.Attempts)
	require.GreaterOrEqual(t, timing.UserQueueMs, int64(7))
	require.GreaterOrEqual(t, timing.PreviousMs, int64(7))
	require.GreaterOrEqual(t, *timing.WaitMs, int64(9))
	require.GreaterOrEqual(t, *timing.BodyWaitMs, int64(7))
	require.GreaterOrEqual(t, timing.MaxReadGapMs, int64(11))
	require.NotNil(t, timing.StreamReadMs)
	require.Less(t, *timing.FirstWriteMs, timing.TotalMs)
	require.False(t, timing.Disconnected)
	require.Equal(t, timing.TotalMs, *timing.ReadMs+*timing.PrepareMs+timing.UserQueueMs+*timing.RouteMs+
		timing.PreviousMs+*timing.ConnectMs+*timing.SendMs+*timing.WaitMs+*timing.BodyWaitMs+*timing.StreamReadMs+*timing.OutputMs+*timing.WriteMs)

	// The single / batched success paths and the error log path share one format.
	usageArgs := prepareUsageLogInsert(&service.UsageLog{RequestTiming: timing}).args
	errorArgs := opsInsertErrorLogArgs(&service.OpsInsertErrorLogInput{RequestTiming: timing})
	require.Equal(t, usageArgs[len(usageArgs)-7], errorArgs[len(errorArgs)-1])
	require.Contains(t, errorArgs[len(errorArgs)-1], `"attempts":2`)
}
