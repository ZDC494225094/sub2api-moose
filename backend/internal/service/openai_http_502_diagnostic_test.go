package service

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOpenAIHTTP502DiagnosticPerAttempt(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	c.Request = c.Request.WithContext(WithRequestedReasoningEffort(c.Request.Context(), "max"))
	const body = "error code: 502"
	response := func(target, ray string) *http.Response {
		req, err := http.NewRequest(http.MethodPost, target, nil)
		require.NoError(t, err)
		return &http.Response{
			StatusCode: http.StatusBadGateway, Request: req,
			Header: http.Header{"Cf-Ray": {ray}, "X-Request-Id": {"rid"}},
			Body:   io.NopCloser(strings.NewReader(body)),
		}
	}
	upstream := &httpUpstreamRecorder{responses: []*http.Response{
		response("https://user:secret@relay.test:8443/secret/v1/responses?key=secret#secret", "0123456789abcdef-HKG"),
		response("https://other.test/secret/responses", "invalid-secret"),
	}}
	svc := &OpenAIGatewayService{httpUpstream: upstream, cfg: &config.Config{Gateway: config.GatewayConfig{LogUpstreamErrorBody: true}}}
	requests := []string{
		`{"model":"alias","input":"hi","reasoning":{"effort":"medium"}}`,
		`{"model":"alias","input":[{"type":"configuration_update","reasoning":{"effort":"high"}}],"reasoning":{"effort":"low"}}`,
	}
	for i, passthrough := range []bool{false, true} {
		account := &Account{
			ID: int64(i + 1), Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
			Credentials: map[string]any{"api_key": "test", "model_mapping": map[string]any{"alias": "mapped"}},
			Extra:       map[string]any{"openai_passthrough": passthrough},
		}
		_, err := svc.Forward(t.Context(), c, account, []byte(requests[i]))
		var failover *UpstreamFailoverError
		require.ErrorAs(t, err, &failover)
		require.Equal(t, body, string(failover.ResponseBody))
		require.False(t, c.Writer.Written())
	}
	ClearOpsUpstreamModel(c)
	compat := &Account{ID: 3, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	resp := response("https://third.test/secret/v1/chat/completions", "fedcba9876543210")
	require.NotNil(t, svc.failoverOpenAIUpstreamHTTPError(t.Context(), c, compat, resp, []byte(body), "", "chat-model"))
	entry := &OpsInsertErrorLogInput{UpstreamErrors: c.MustGet(OpsUpstreamErrorsKey).([]*OpsUpstreamErrorEvent)}
	require.NoError(t, SanitizeOpsUpstreamErrorsForQueue(entry))
	require.NotNil(t, entry.UpstreamErrorsJSON)
	require.NotContains(t, *entry.UpstreamErrorsJSON, "secret")
	events, err := ParseOpsUpstreamErrors(*entry.UpstreamErrorsJSON)
	require.NoError(t, err)
	require.Len(t, events, 3)
	for i, event := range events {
		require.Equal(t, int64(i+1), event.AccountID)
		require.Equal(t, "failover", event.Kind)
		require.Equal(t, body, event.Detail)
		require.Empty(t, event.Message)
		require.Equal(t, "rid", event.UpstreamRequestID)
		require.Equal(t, "max", event.RequestedReasoningEffort)
	}
	require.Equal(t, "medium", *events[0].UpstreamReasoningEffort)
	require.Equal(t, "high", *events[1].UpstreamReasoningEffort)
	require.Nil(t, events[2].UpstreamReasoningEffort)
	require.Equal(t, "https://relay.test:8443/v1/responses", events[0].UpstreamURL)
	require.Equal(t, "mapped", events[0].UpstreamModel)
	require.Equal(t, "0123456789abcdef-HKG", events[0].CFRay)
	require.True(t, events[1].Passthrough)
	require.Equal(t, "https://other.test/responses", events[1].UpstreamURL)
	require.Equal(t, "alias", events[1].UpstreamModel)
	require.Empty(t, events[1].CFRay)
	require.Equal(t, "https://third.test/v1/chat/completions", events[2].UpstreamURL)
	require.Equal(t, "chat-model", events[2].UpstreamModel)
	require.Equal(t, "fedcba9876543210", events[2].CFRay)
}

func TestOpenAIHTTP502DiagnosticBoundaries(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	SetOpsUpstreamModel(c, "outbound")
	resp := &http.Response{
		StatusCode: http.StatusBadGateway,
		Request:    httptest.NewRequest(http.MethodPost, "https://relay.test/secret/custom", nil),
		Header:     http.Header{"Cf-Ray": {"0123456789abcdef-SJC", "0123456789abcdef-HKG"}},
	}
	for _, platform := range []string{PlatformGrok, PlatformOpenAI} {
		appendOpenAIHTTPUpstreamError(c, resp, "", OpsUpstreamErrorEvent{Platform: platform, UpstreamStatusCode: resp.StatusCode})
	}
	resp.StatusCode = http.StatusServiceUnavailable
	appendOpenAIHTTPUpstreamError(c, resp, "", OpsUpstreamErrorEvent{Platform: PlatformOpenAI, UpstreamStatusCode: resp.StatusCode})
	events := c.MustGet(OpsUpstreamErrorsKey).([]*OpsUpstreamErrorEvent)
	require.Len(t, events, 3)
	require.Equal(t, "https://relay.test", events[1].UpstreamURL)
	require.Equal(t, "outbound", events[1].UpstreamModel)
	require.Empty(t, events[1].CFRay)
	for _, event := range []*OpsUpstreamErrorEvent{events[0], events[2]} {
		require.Empty(t, event.UpstreamURL)
		require.Empty(t, event.UpstreamModel)
		require.Empty(t, event.CFRay)
	}
}

func TestOpenAIHTTP502DiagnosticQueueLimits(t *testing.T) {
	unknown := "unknown-private-effort"
	entry := &OpsInsertErrorLogInput{UpstreamErrors: []*OpsUpstreamErrorEvent{
		{UpstreamStatusCode: 502, UpstreamModel: strings.Repeat("m", 500), CFRay: "0123456789abcdef-HKG\n", RequestedReasoningEffort: unknown, UpstreamReasoningEffort: &unknown},
		{UpstreamStatusCode: 502, UpstreamModel: "bad\x00value", CFRay: "0123456789abcdef-HKG-extra"},
	}}
	require.NoError(t, SanitizeOpsUpstreamErrorsForQueue(entry))
	require.NotNil(t, entry.UpstreamErrorsJSON)
	require.NotContains(t, *entry.UpstreamErrorsJSON, "cf_ray")
	require.NotContains(t, *entry.UpstreamErrorsJSON, unknown)
	events, err := ParseOpsUpstreamErrors(*entry.UpstreamErrorsJSON)
	require.NoError(t, err)
	require.Len(t, events, 2)
	require.Len(t, events[0].UpstreamModel, 200)
	require.Empty(t, events[1].UpstreamModel)
}
