package wiring

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/customize/modules/iqmonitor"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestIQMonitorChatProbeCarriesPrivateRoutingAndVisionMessages(t *testing.T) {
	registry := service.DefaultLoopbackTraces
	type capture struct {
		probe *service.LoopbackChatProbe
		body  string
	}
	calls := make(chan capture, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := r.Header.Get(service.LoopbackTraceHeader)
		ctx, err := registry.BindChatProbe(r.Context(), token, 5)
		if err != nil || !registry.Observe(token) || r.URL.Path != "/v1/chat/completions" {
			http.Error(w, "invalid trace", http.StatusForbidden)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		probe := service.ChatProbeFromContext(ctx)
		calls <- capture{probe: probe, body: string(body)}
		if probe != nil && probe.GroupID > 0 {
			defer registry.Complete(token, service.LoopbackTraceOutcome{Status: 503, RoutingLimited: true})
			http.Error(w, "No available accounts", http.StatusServiceUnavailable)
			return
		}
		defer registry.Complete(token, service.LoopbackTraceOutcome{Status: 200,
			Chat: &service.LoopbackChatReceipt{GroupID: 99, AccountID: 701, AccountName: "independent"}})
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer server.Close()
	gateway := &iqmonitor.GatewayCaller{BaseURL: func() string { return server.URL }, Client: server.Client(), Trace: traceIQMonitorChat}
	ctx := context.Background()
	result, err := gateway.Call(ctx, iqmonitor.CallRequest{APIKeyID: 5, APIKey: "test", Exclude: []int64{11},
		Model: "vision", Prompt: "题目", System: "核对结构与关系", ImagePNG: []byte{137, 80, 78, 71}, Timeout: 5 * time.Second})
	require.NoError(t, err)
	require.Equal(t, iqmonitor.CallRoute{GroupID: 99, AccountID: 701, AccountName: "independent"}, result.Route)
	require.False(t, result.Truncated)
	vision := <-calls
	require.Equal(t, &service.LoopbackChatProbe{APIKeyID: 5, Exclude: []int64{11}}, vision.probe)
	require.JSONEq(t, `{"model":"vision","stream":true,"stream_options":{"include_usage":true},"messages":[
		{"role":"system","content":"核对结构与关系"},
		{"role":"user","content":[{"type":"text","text":"题目"},{"type":"image_url","image_url":{"url":"data:image/png;base64,iVBORw=="}}]}]}`, vision.body)
	_, err = gateway.Call(ctx, iqmonitor.CallRequest{APIKeyID: 5, APIKey: "test", GroupID: 20, Exclude: []int64{11, 12},
		Model: "artist", Prompt: "原题", ReasoningEffort: "high", Timeout: 5 * time.Second})
	var failed *iqmonitor.CallError
	require.ErrorAs(t, err, &failed)
	require.True(t, failed.Result.Route.RoutingLimited)
	require.False(t, failed.Retryable)
	redraw := <-calls
	require.Equal(t, &service.LoopbackChatProbe{APIKeyID: 5, GroupID: 20, Exclude: []int64{11, 12}}, redraw.probe)
	require.JSONEq(t, `{"model":"artist","reasoning_effort":"high","stream":true,"stream_options":{"include_usage":true},
		"messages":[{"role":"user","content":"原题"}]}`, redraw.body)
}
