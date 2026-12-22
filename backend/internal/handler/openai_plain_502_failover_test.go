//go:build unit

package handler

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type plain502FailoverUpstream struct {
	service.HTTPUpstream
	healthyID   int64
	forbiddenID int64
	stream      bool
	attempts    []int64
	efforts     []string
}

func (u *plain502FailoverUpstream) Do(req *http.Request, _ string, accountID int64, _ int) (*http.Response, error) {
	u.attempts = append(u.attempts, accountID)
	requestBody, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	u.efforts = append(u.efforts, gjson.GetBytes(requestBody, "reasoning.effort").String())
	status, contentType, body := http.StatusBadGateway, "text/plain", "error code: 502"
	if accountID == u.forbiddenID {
		contentType = "application/json"
		body = `{"error":{"message":"Upstream access forbidden, please contact administrator","type":"upstream_error"}}`
	}
	if accountID == u.healthyID {
		status, contentType = http.StatusOK, "application/json"
		body = `{"id":"resp_recovered","object":"response","model":"gpt-6.1-sol","status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":1,"output_tokens":1}}`
		if u.stream {
			contentType = "text/event-stream"
			body = `data: {"type":"response.completed","response":` + body + "}\n\n"
		}
	}
	return &http.Response{
		Request: req, StatusCode: status, Header: http.Header{"Content-Type": []string{contentType}},
		Body: io.NopCloser(strings.NewReader(body)),
	}, nil
}

func TestResponsesPlainThenForbidden502UsesAccountOrder(t *testing.T) {
	gin.SetMode(gin.TestMode)
	accounts := solToolsTestAccounts(true, true, true, true)
	accounts[1].Credentials["base_url"] = "https://denied.example"
	accounts[2].Credentials["base_url"] = "https://denied.example/v1"
	accounts[3].Credentials["base_url"] = "https://healthy.example"
	upstream := &plain502FailoverUpstream{forbiddenID: 2, healthyID: 3}
	h, _ := newSolToolsFailoverHandler(t, accounts, upstream)
	h.maxAccountSwitches = 2
	c, rec := newAstraProFailoverContext(t, `{"model":"public-alias","input":"hello","reasoning":{"effort":"high"}}`)
	apiKey, _ := middleware.GetAPIKeyFromContext(c)
	apiKey.Group.MaxReasoningEffort = "medium"

	h.Responses(c)

	require.Equal(t, []int64{1, 2, 3}, upstream.attempts)
	require.Equal(t, []string{"medium", "medium", "medium"}, upstream.efforts)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, "ok", gjson.GetBytes(rec.Body.Bytes(), "output.0.content.0.text").String())
}

func TestResponsesFailedRelaysRecordReasoningEfforts(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, payload, requested, sent string
	}{
		{"mapped", `{"model":"public-alias","input":"hello","reasoning":{"effort":"max"}}`, "max", "medium"},
		{"omitted", `{"model":"public-alias","input":"hello"}`, "", ""},
		{"explicit none filtered on relay", `{"model":"public-alias","input":"hello","reasoning":{"effort":"none"}}`, "none", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setupOpsErrorLogTestQueue(t, 2)
			t.Cleanup(func() { resetOpsErrorLoggerStateForTest(t) })
			accounts := solToolsTestAccounts(true, true)
			accounts[1].Credentials["base_url"] = "https://denied.example"
			upstream := &plain502FailoverUpstream{forbiddenID: 2}
			h, _ := newSolToolsFailoverHandler(t, accounts, upstream)
			inbound, rec := newAstraProFailoverContext(t, tc.payload)
			apiKey, _ := middleware.GetAPIKeyFromContext(inbound)
			apiKey.Group.MaxReasoningEffort = "medium"
			repo := &ingressRejectOpsRepo{}
			ops := service.NewOpsService(repo, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
			router := gin.New()
			router.POST("/v1/responses", OpsErrorLoggerMiddleware(ops), func(c *gin.Context) {
				c.Set(string(middleware.ContextKeyAPIKey), apiKey)
				c.Set(string(middleware.ContextKeyUser), inbound.MustGet(string(middleware.ContextKeyUser)))
				h.Responses(c)
			})

			router.ServeHTTP(rec, inbound.Request)

			require.Equal(t, http.StatusBadGateway, rec.Code, rec.Body.String())
			require.Equal(t, []int64{1, 2}, upstream.attempts)
			require.Equal(t, []string{tc.sent, tc.sent}, upstream.efforts)
			require.Len(t, opsErrorLogQueue, 1)
			flushOpsErrorLogBatch([]opsErrorLogJob{<-opsErrorLogQueue})
			require.Len(t, repo.entries, 1)
			entry := repo.entries[0]
			require.Equal(t, http.StatusBadGateway, entry.StatusCode)
			if tc.requested == "" {
				require.Nil(t, entry.RequestedReasoningEffort)
			} else {
				require.Equal(t, &tc.requested, entry.RequestedReasoningEffort)
			}
			require.Equal(t, &tc.sent, entry.ReasoningEffort)
			require.NotNil(t, entry.UpstreamErrorsJSON)
			events, err := service.ParseOpsUpstreamErrors(*entry.UpstreamErrorsJSON)
			require.NoError(t, err)
			require.Len(t, events, 2)
			for i, event := range events {
				require.Equal(t, upstream.attempts[i], event.AccountID)
				require.Equal(t, tc.requested, event.RequestedReasoningEffort)
				require.Equal(t, &upstream.efforts[i], event.UpstreamReasoningEffort)
			}
		})
	}
}

func newPlain502FailoverHandler(t *testing.T, healthyID int64) (*OpenAIGatewayHandler, *plain502FailoverUpstream) {
	t.Helper()
	accounts := solToolsTestAccounts(true, true, true)
	accounts[2].Credentials["base_url"] = "https://alternate.example"
	upstream := &plain502FailoverUpstream{healthyID: healthyID}
	h, _ := newSolToolsFailoverHandler(t, accounts[:healthyID], upstream)
	h.maxAccountSwitches = int(healthyID) - 1
	return h, upstream
}

func TestResponsesPlain502Failover(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name      string
		healthyID int64
	}{
		{"try accounts in order across hosts", 3},
		{"retry another account on the only host", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, upstream := newPlain502FailoverHandler(t, tc.healthyID)
			c, rec := newAstraProFailoverContext(t, `{"model":"public-alias","input":"hello","stream":false}`)

			h.Responses(c)

			require.Equal(t, []int64{1, 2, 3}[:tc.healthyID], upstream.attempts)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			require.Equal(t, "ok", gjson.GetBytes(rec.Body.Bytes(), "output.0.content.0.text").String())
		})
	}
}

func TestResponsesPlain502HonorsSwitchLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler, upstream := newPlain502FailoverHandler(t, 3)
	handler.maxAccountSwitches = 1
	ctx, rec := newAstraProFailoverContext(t, `{"model":"public-alias","input":"hello","stream":false}`)

	handler.Responses(ctx)

	require.Equal(t, []int64{1, 2}, upstream.attempts)
	require.Equal(t, http.StatusBadGateway, rec.Code, rec.Body.String())
}

func TestOpenAICompatPlain502Failover(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		path, textPath string
		serve          func(*OpenAIGatewayHandler, *gin.Context)
	}{
		{"/v1/chat/completions", "choices.0.message.content", (*OpenAIGatewayHandler).ChatCompletions},
		{"/v1/messages", "content.0.text", (*OpenAIGatewayHandler).Messages},
	} {
		t.Run(tc.path, func(t *testing.T) {
			h, upstream := newPlain502FailoverHandler(t, 3)
			upstream.stream = true // Both adapters buffer the upstream Responses stream.
			c, rec := newAstraProFailoverContext(t, `{"model":"public-alias","messages":[{"role":"user","content":"hello"}],"max_tokens":32,"stream":false}`)
			c.Request.URL.Path = tc.path
			apiKey, _ := middleware.GetAPIKeyFromContext(c)
			apiKey.Group.AllowMessagesDispatch = true

			tc.serve(h, c)

			require.Equal(t, []int64{1, 2, 3}, upstream.attempts)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			require.Equal(t, "ok", gjson.GetBytes(rec.Body.Bytes(), tc.textPath).String())
		})
	}
}
