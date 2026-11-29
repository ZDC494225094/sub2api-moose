package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// The loopback capture must finish after the downstream gateway handlers,
// with or without the log archive extension mounted in the same slot.
func TestCustomGatewayCaptureRecordsLoopbackOutcomeAfterHandlers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(customGatewayCapture(nil))
	handlerRan := false
	router.GET("/v1/models", func(c *gin.Context) {
		handlerRan = true
		if c.GetHeader(service.LoopbackTraceHeader) != "" {
			t.Error("trace header reached the gateway handler")
		}
		c.Status(http.StatusTeapot)
	})

	token := service.DefaultLoopbackTraces.Begin()
	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	req.Header.Set(service.LoopbackTraceHeader, token)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	outcome, ok := service.DefaultLoopbackTraces.Await(token, time.Second)
	if !handlerRan || !ok || !outcome.Done || outcome.Status != http.StatusTeapot {
		t.Fatalf("handlerRan=%v ok=%v outcome=%+v", handlerRan, ok, outcome)
	}
	if recorder.Code != http.StatusTeapot {
		t.Fatalf("status = %d", recorder.Code)
	}
}
