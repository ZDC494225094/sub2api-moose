package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func newLoopbackCaptureRouter(registry *service.LoopbackTraceRegistry, handler gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		if finish := beginLoopbackTraceCapture(c, registry); finish != nil {
			defer finish()
		}
		c.Next()
	})
	router.POST("/v1/chat/completions", handler)
	return router
}

func TestLoopbackTraceCaptureRecordsUpstreamFailureAndStripsHeader(t *testing.T) {
	registry := service.NewLoopbackTraceRegistry()
	token := registry.Begin()
	router := newLoopbackCaptureRouter(registry, func(c *gin.Context) {
		if c.GetHeader(service.LoopbackTraceHeader) != "" {
			t.Error("trace header must be removed before handlers run")
		}
		c.Set(opsAccountIDKey, int64(11))
		c.Set(service.OpsUpstreamErrorsKey, []*service.OpsUpstreamErrorEvent{
			{AccountID: 11, Kind: "request_error"},
			{AccountID: 12, Kind: "http_error", UpstreamStatusCode: 529},
		})
		c.JSON(http.StatusBadGateway, gin.H{"error": gin.H{"type": "upstream_error", "message": "overloaded"}})
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	req.Header.Set(service.LoopbackTraceHeader, token)
	router.ServeHTTP(httptest.NewRecorder(), req)

	outcome, ok := registry.Await(token, time.Second)
	if !ok || !outcome.Done || outcome.Status != http.StatusBadGateway {
		t.Fatalf("outcome = %+v ok=%v", outcome, ok)
	}
	if !outcome.AccountSelected || outcome.UpstreamStatus != 529 || !outcome.UpstreamNetworkError || outcome.UpstreamErrorEvents != 2 {
		t.Fatalf("captured signals = %+v", outcome)
	}
	if got := service.ClassifyLoopbackUpstreamState(http.StatusBadGateway, &outcome); got != service.UpstreamStateReached {
		t.Fatalf("state = %s", got)
	}
}

func TestLoopbackTraceCaptureRecordsRoutingRejection(t *testing.T) {
	registry := service.NewLoopbackTraceRegistry()
	token := registry.Begin()
	router := newLoopbackCaptureRouter(registry, func(c *gin.Context) {
		markOpsRoutingCapacityLimited(c)
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"type": "api_error", "message": "No available accounts"}})
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	req.Header.Set(service.LoopbackTraceHeader, token)
	router.ServeHTTP(httptest.NewRecorder(), req)

	outcome, _ := registry.Await(token, time.Second)
	if !outcome.RoutingLimited || outcome.AccountSelected {
		t.Fatalf("outcome = %+v", outcome)
	}
	if got := service.ClassifyLoopbackUpstreamState(http.StatusServiceUnavailable, &outcome); got != service.UpstreamStateNotSent {
		t.Fatalf("state = %s", got)
	}
}

func TestLoopbackTraceCaptureIgnoresForgedToken(t *testing.T) {
	registry := service.NewLoopbackTraceRegistry()
	called := false
	router := newLoopbackCaptureRouter(registry, func(c *gin.Context) {
		called = true
		if c.GetHeader(service.LoopbackTraceHeader) != "" {
			t.Error("forged trace header must still be stripped")
		}
		c.Status(http.StatusNoContent)
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
	req.Header.Set(service.LoopbackTraceHeader, "forged-token")
	router.ServeHTTP(httptest.NewRecorder(), req)
	if !called || registry.Len() != 0 {
		t.Fatalf("called=%v entries=%d", called, registry.Len())
	}
}

func TestChatProbeReceiptIsPrivateAndRequiresSuccessfulForward(t *testing.T) {
	group := int64(20)
	key := &service.APIKey{ID: 5, GroupID: &group}
	final := &service.Account{ID: 73, Name: "private-name", GroupIDs: []int64{20}}
	for _, tc := range []struct {
		name    string
		account *service.Account
		status  int
		want    bool
	}{
		{"selected only", nil, http.StatusOK, false},
		{"failed forward", final, http.StatusBadGateway, false},
		{"other group", &service.Account{ID: 74, GroupIDs: []int64{10}}, http.StatusOK, false},
		{"excluded", &service.Account{ID: 71, GroupIDs: []int64{20}}, http.StatusOK, false},
		{"successful failover", final, http.StatusOK, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registry := service.NewLoopbackTraceRegistry()
			token := registry.BeginChatProbe(service.LoopbackChatProbe{APIKeyID: key.ID, GroupID: group, Exclude: []int64{71}})
			router := newLoopbackCaptureRouter(registry, func(c *gin.Context) {
				c.Set(opsAccountIDKey, int64(72))
				c.Set(service.OpsUpstreamErrorsKey, []*service.OpsUpstreamErrorEvent{{AccountID: 72, UpstreamStatusCode: 503}})
				if tc.account != nil {
					recordChatProbeSuccess(c, key, tc.account)
				}
				c.Status(tc.status)
			})
			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
			ctx, err := registry.BindChatProbe(req.Context(), token, key.ID)
			require.NoError(t, err)
			req.Header.Set(service.LoopbackTraceHeader, token)
			router.ServeHTTP(httptest.NewRecorder(), req.WithContext(ctx))
			out, ok := registry.Await(token, time.Second)
			require.True(t, ok && out.Done && out.AccountSelected)
			if !tc.want {
				require.Nil(t, out.Chat)
				return
			}
			require.Equal(t, &service.LoopbackChatReceipt{GroupID: group, AccountID: final.ID, AccountName: final.Name}, out.Chat)
			encoded, err := json.Marshal(out)
			require.NoError(t, err)
			require.NotContains(t, string(encoded), final.Name)
			require.NotContains(t, string(encoded), "AccountID")
		})
	}
}
