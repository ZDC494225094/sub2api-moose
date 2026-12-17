//go:build unit

package handler

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const (
	interruptedPreamble  = `data: {"type":"response.created","response":{"id":"resp_failed_attempt"}}` + "\n\n"
	interruptedKeepalive = "event: keepalive\n" + `data: {"type":"keepalive"}` + "\n\n"
	interruptedEvent     = "event: error\n" + `data: {"type":"error","code":"upstream_stream_read_error","message":"Upstream response stream was interrupted","param":null,"sequence_number":0}` + "\n\n"
	recoveredEvent       = `data: {"type":"response.completed","response":{"id":"resp_recovered","status":"completed","model":"gpt-6.1-sol","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":1,"output_tokens":1}}}` + "\n\n"
)

func interruptionSSE(id string, body io.Reader) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": {"text/event-stream"}, "X-Request-Id": {id}},
		Body:       io.NopCloser(body),
	}
}

func TestResponsesStreamInterruptionBeforeOutput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name                           string
		stream, passthrough, readError bool
		cleanEOF                       bool
		effort                         string
		preamble                       string
	}{
		{name: "effort omitted", stream: true},
		{name: "effort high", stream: true, effort: "high"},
		{name: "keepalive only", stream: true, preamble: interruptedKeepalive},
		{name: "passthrough", stream: true, passthrough: true},
		{name: "empty reasoning item", stream: true, preamble: `data: {"type":"response.output_item.done","item":{"type":"reasoning","summary":[]}}` + "\n\n"},
		{name: "buffered"},
		{name: "buffered passthrough", passthrough: true},
		{name: "buffered unexpected EOF", readError: true},
		{name: "buffered passthrough unexpected EOF", passthrough: true, readError: true},
		{name: "buffered preamble only", cleanEOF: true},
		{name: "buffered passthrough preamble only", passthrough: true, cleanEOF: true, effort: "high"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			accounts := solToolsTestAccounts(true, true, true)
			for i := range accounts {
				delete(accounts[i].Credentials, "model_mapping")
			}
			accounts[0].Extra["openai_passthrough"] = tc.passthrough
			accounts[2].Credentials["base_url"] = "https://alternate.example"
			var failure io.Reader = strings.NewReader(interruptedEvent)
			if tc.readError {
				failure = iotest.ErrReader(io.ErrUnexpectedEOF)
			} else if tc.cleanEOF {
				failure = strings.NewReader("")
			}
			failed := interruptionSSE("failed-id", io.MultiReader(strings.NewReader(interruptedPreamble+tc.preamble), failure))
			failed.Header.Set("X-Codex-Turn-State", "failed-state")
			failed.Header.Set("X-Codex-Primary-Used-Percent", "97")
			upstream := newAstraProCapturedUpstream(
				failed,
				interruptionSSE("winning-id", strings.NewReader(recoveredEvent)),
			)
			h, _ := newSolToolsFailoverHandler(t, accounts, upstream)
			h.maxAccountSwitches = 1
			effortField := ""
			if tc.effort != "" {
				effortField = `,"reasoning":{"effort":"` + tc.effort + `"}`
			}
			c, rec := newAstraProFailoverContext(t, fmt.Sprintf(`{"model":"gpt-6.1-sol","input":"hello","stream":%t%s}`, tc.stream, effortField))

			h.Responses(c)

			_, ids, bodies := upstream.snapshot()
			for _, body := range bodies {
				require.Equal(t, "gpt-6.1-sol", gjson.GetBytes(body, "model").String())
				require.Equal(t, tc.effort, gjson.GetBytes(body, "reasoning.effort").String())
			}
			require.Equal(t, []int64{1, 3}, ids, "HTTP %d %s", rec.Code, rec.Body.String())
			require.Equal(t, http.StatusOK, rec.Code)
			require.Contains(t, rec.Body.String(), "resp_recovered")
			require.NotContains(t, rec.Body.String(), "resp_failed_attempt")
			require.NotContains(t, rec.Body.String(), "interrupted")
			header := rec.Result().Header
			require.NotContains(t, header.Values("X-Request-Id"), "failed-id")
			require.Empty(t, header.Get("X-Codex-Turn-State"))
			require.Empty(t, header.Get("X-Codex-Primary-Used-Percent"))
			events := c.MustGet(service.OpsUpstreamErrorsKey).([]*service.OpsUpstreamErrorEvent)
			require.Len(t, events, 1)
			require.Equal(t, "failover", events[0].Kind)
			require.Equal(t, "failed-id", events[0].UpstreamRequestID)
			require.Equal(t, &tc.effort, events[0].UpstreamReasoningEffort)
		})
	}
}

func TestResponsesStreamInterruptionExhausted(t *testing.T) {
	gin.SetMode(gin.TestMode)
	upstream := newAstraProCapturedUpstream(interruptionSSE("failed-id", strings.NewReader(interruptedPreamble+interruptedEvent)))
	h, _ := newSolToolsFailoverHandler(t, solToolsTestAccounts(true), upstream)
	c, rec := newAstraProFailoverContext(t, `{"model":"public-alias","stream":true,"input":"hello"}`)

	h.Responses(c)

	_, ids, _ := upstream.snapshot()
	require.Equal(t, []int64{1}, ids)
	require.Equal(t, http.StatusBadGateway, rec.Code, rec.Body.String())
	require.True(t, gjson.GetBytes(rec.Body.Bytes(), "error.message").Exists())
	require.NotContains(t, rec.Body.String(), "resp_failed_attempt")
}

func TestResponsesStreamInterruptionExhaustedAfterKeepalive(t *testing.T) {
	gin.SetMode(gin.TestMode)
	upstream := newAstraProCapturedUpstream(interruptionSSE("failed-id", strings.NewReader(interruptedPreamble+interruptedKeepalive+interruptedEvent)))
	h, _ := newSolToolsFailoverHandler(t, solToolsTestAccounts(true), upstream)
	c, rec := newAstraProFailoverContext(t, `{"model":"public-alias","stream":true,"input":"hello"}`)

	h.Responses(c)

	_, ids, _ := upstream.snapshot()
	require.Equal(t, []int64{1}, ids)
	body := rec.Body.String()
	require.Equal(t, http.StatusOK, rec.Code, body)
	require.Contains(t, body, interruptedKeepalive)
	require.Equal(t, 1, strings.Count(body, "event: response.failed\n"), body)
	require.NotContains(t, body, "event: error\n")
	require.NotContains(t, body, "resp_failed_attempt")
}

func TestResponsesStreamInterruptionAfterOutput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, output := range []string{
		`data: {"type":"response.output_text.delta","delta":"partial"}`,
		`data: {"type":"response.function_call_arguments.delta","delta":"partial"}`,
		`data: {"type":"response.output_item.done","item":{"type":"reasoning","summary":[{"type":"summary_text","text":"partial"}]}}`,
	} {
		upstream := newAstraProCapturedUpstream(interruptionSSE("failed-id", strings.NewReader(interruptedPreamble+output+"\n\n"+interruptedEvent)))
		h, _ := newSolToolsFailoverHandler(t, solToolsTestAccounts(true, true), upstream)
		c, rec := newAstraProFailoverContext(t, `{"model":"public-alias","input":"hello","stream":true}`)

		h.Responses(c)

		_, ids, _ := upstream.snapshot()
		require.Equal(t, []int64{1}, ids)
		require.Equal(t, 1, strings.Count(rec.Body.String(), "partial"))
		require.Equal(t, 1, strings.Count(rec.Body.String(), "Upstream response stream was interrupted"))
		events := c.MustGet(service.OpsUpstreamErrorsKey).([]*service.OpsUpstreamErrorEvent)
		require.Len(t, events, 1)
		require.Equal(t, "stream_failed_after_output", events[0].Kind)
		require.Equal(t, "failed-id", events[0].UpstreamRequestID)
		require.NotNil(t, events[0].UpstreamReasoningEffort)
		require.Empty(t, *events[0].UpstreamReasoningEffort)
	}
}
