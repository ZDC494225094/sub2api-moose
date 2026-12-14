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
	healthyID int64
	stream    bool
	attempts  []int64
}

func (u *plain502FailoverUpstream) Do(req *http.Request, _ string, accountID int64, _ int) (*http.Response, error) {
	u.attempts = append(u.attempts, accountID)
	status, contentType, body := http.StatusBadGateway, "text/plain", "error code: 502"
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

func newPlain502FailoverHandler(t *testing.T, healthyID int64) (*OpenAIGatewayHandler, *plain502FailoverUpstream) {
	t.Helper()
	accounts := solToolsTestAccounts(true, true, true)
	accounts[2].Credentials["base_url"] = "https://alternate.example"
	upstream := &plain502FailoverUpstream{healthyID: healthyID}
	h, _ := newSolToolsFailoverHandler(t, accounts[:healthyID], upstream)
	h.maxAccountSwitches = 1
	return h, upstream
}

func TestResponsesPlain502Failover(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name      string
		healthyID int64
	}{
		{"prefer another host within one switch", 3},
		{"retry another account on the only host", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, upstream := newPlain502FailoverHandler(t, tc.healthyID)
			c, rec := newAstraProFailoverContext(t, `{"model":"public-alias","input":"hello","stream":false}`)

			h.Responses(c)

			require.Equal(t, []int64{1, tc.healthyID}, upstream.attempts)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			require.Equal(t, "ok", gjson.GetBytes(rec.Body.Bytes(), "output.0.content.0.text").String())
		})
	}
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

			require.Equal(t, []int64{1, 3}, upstream.attempts)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			require.Equal(t, "ok", gjson.GetBytes(rec.Body.Bytes(), tc.textPath).String())
		})
	}
}
