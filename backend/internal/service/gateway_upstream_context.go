package service

import (
	"net/http"

	pkghttputil "github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/gin-gonic/gin"
)

// Detach only the wire request, leaving credential lookup, queueing and retry
// decisions on the original client context.
func detachUpstreamRequest(req *http.Request) *http.Request {
	return req.WithContext(pkghttputil.DetachUpstreamContext(req.Context()))
}

func gatewayClientDisconnected(c *gin.Context) bool {
	return c != nil && c.Request != nil && c.Request.Context().Err() != nil
}
