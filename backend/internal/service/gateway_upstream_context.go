package service

import (
	"context"
	"net/http"
	"time"

	pkghttputil "github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/gin-gonic/gin"
)

// Both streaming and buffered inference responses carry billable usage. Keep
// their reads alive after the client disconnects; HTTPUpstream bounds the drain
// and refuses new attempts once the original client context is cancelled.
// The release is intentionally a no-op: the transport owns the attempt lifetime.
func detachUpstreamContext(ctx context.Context, drainTimeout ...time.Duration) (context.Context, context.CancelFunc) {
	return pkghttputil.DetachUpstreamContext(ctx, drainTimeout...), func() {}
}

// Detach only the wire request, leaving credential lookup, queueing and retry
// decisions on the original client context.
func detachUpstreamRequest(req *http.Request) *http.Request {
	return req.WithContext(pkghttputil.DetachUpstreamContext(req.Context()))
}

func gatewayClientDisconnected(c *gin.Context) bool {
	return c != nil && c.Request != nil && c.Request.Context().Err() != nil
}
