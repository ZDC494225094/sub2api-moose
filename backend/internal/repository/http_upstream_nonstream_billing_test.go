package repository

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type nonstreamBillingUpstream struct {
	service.HTTPUpstream
	reading chan struct{}
	target  *url.URL
}

type nonstreamBillingSettings struct{ service.SettingRepository }

func (*nonstreamBillingSettings) GetValue(context.Context, string) (string, error) {
	return "", errors.New("setting not configured")
}

type nonstreamBillingBody struct {
	io.ReadCloser
	reading chan struct{}
	once    sync.Once
}

func (b *nonstreamBillingBody) Read(p []byte) (int, error) {
	b.once.Do(func() { close(b.reading) })
	return b.ReadCloser.Read(p)
}

func (u *nonstreamBillingUpstream) Do(req *http.Request, proxy string, id int64, concurrency int) (*http.Response, error) {
	if u.target != nil {
		req = req.Clone(req.Context())
		req.URL.Scheme, req.URL.Host = u.target.Scheme, u.target.Host
		req.Host = u.target.Host
	}
	r, err := u.HTTPUpstream.Do(req, proxy, id, concurrency)
	if err == nil {
		r.Body = &nonstreamBillingBody{ReadCloser: r.Body, reading: u.reading}
	}
	return r, err
}

func (u *nonstreamBillingUpstream) DoWithTLS(req *http.Request, proxy string, id int64, concurrency int, profile *tlsfingerprint.Profile) (*http.Response, error) {
	if u.target != nil {
		req = req.Clone(req.Context())
		req.URL.Scheme, req.URL.Host = u.target.Scheme, u.target.Host
		req.Host = u.target.Host
	}
	r, err := u.HTTPUpstream.DoWithTLS(req, proxy, id, concurrency, profile)
	if err == nil {
		r.Body = &nonstreamBillingBody{ReadCloser: r.Body, reading: u.reading}
	}
	return r, err
}

// Real forwarding and HTTP transport must retain final usage after disconnect.
func TestHTTPUpstreamNonStreamingDisconnectBillsUsage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	pricingCfg := &config.Config{}
	pricingCfg.Pricing.DataDir = t.TempDir()
	pricingCfg.Pricing.UpdateIntervalHours = 24
	require.NoError(t, os.WriteFile(filepath.Join(pricingCfg.Pricing.DataDir, "model_pricing.json"), []byte(`{
		"gemini-2.5-flash":{"input_cost_per_token":0.000001,"output_cost_per_token":0.000002,"litellm_provider":"gemini","mode":"chat"},
		"k3":{"input_cost_per_token":0.000001,"output_cost_per_token":0.000002,"litellm_provider":"moonshot","mode":"chat"}
	}`), 0600))
	pricing := service.NewPricingService(pricingCfg, nil)
	require.NoError(t, pricing.Initialize())
	t.Cleanup(pricing.Stop)
	for _, route := range []string{
		"claude", "claude_passthrough", "gemini_native", "gemini_messages", "gemini_chat",
		"openai_responses", "openai_passthrough", "openai_chat", "openai_native_anthropic",
		"bedrock", "antigravity_upstream", "antigravity_oauth",
	} {
		for _, phase := range []string{"before_headers", "during_body", "complete_response", "before_send", "write_failure"} {
			t.Run(route+"/"+phase, func(t *testing.T) {
				ctx, disconnect := context.WithCancel(t.Context())
				defer disconnect()
				if strings.HasPrefix(route, "claude") || route == "openai_native_anthropic" {
					var drain *service.NonStreamDisconnectDrain
					ctx, drain = service.WithNonStreamDisconnectDrain(ctx, 5*time.Second)
					defer drain.Stop()
				}
				accepted := make(chan struct{})
				release := make(chan struct{})
				var releaseOnce sync.Once
				finish := func() { releaseOnce.Do(func() { close(release) }) }
				var upstreamCharges atomic.Int32
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					_, _ = io.Copy(io.Discard, r.Body)
					// Model an upstream that has consumed billable work before
					// delivering final usage; cancellation cannot refund this work.
					upstreamCharges.Add(1)
					w.Header().Set("Content-Type", "application/json")
					if route == "openai_chat" || route == "antigravity_oauth" {
						w.Header().Set("Content-Type", "text/event-stream")
					}
					w.Header().Set("X-Request-Id", "audit-"+route+"-"+phase)
					if phase == "during_body" {
						_, _ = io.WriteString(w, " \n")
						_ = http.NewResponseController(w).Flush()
					}
					close(accepted)
					<-release
					switch {
					case route == "antigravity_oauth":
						_, _ = io.WriteString(w, "data: {\"response\":{\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"hello\"}],\"role\":\"model\"},\"finishReason\":\"STOP\"}],\"usageMetadata\":{\"promptTokenCount\":17,\"candidatesTokenCount\":8,\"totalTokenCount\":25}}}\n\n")
					case route == "openai_chat":
						_, _ = io.WriteString(w, "data: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_audit\",\"status\":\"completed\",\"output\":[{\"type\":\"message\",\"role\":\"assistant\",\"content\":[{\"type\":\"output_text\",\"text\":\"hello\"}]}],\"usage\":{\"input_tokens\":17,\"output_tokens\":8,\"total_tokens\":25}}}\n\n")
					case route == "openai_native_anthropic":
						_, _ = io.WriteString(w, `{"id":"msg_audit","type":"message","role":"assistant","model":"k3","content":[{"type":"text","text":"hello"}],"stop_reason":"end_turn","usage":{"input_tokens":17,"output_tokens":8}}`)
					case strings.HasPrefix(route, "claude") || route == "bedrock" || route == "antigravity_upstream":
						_, _ = io.WriteString(w, `{"id":"msg_audit","type":"message","role":"assistant","model":"claude-sonnet-4","content":[{"type":"text","text":"hello"}],"stop_reason":"end_turn","usage":{"input_tokens":17,"output_tokens":8}}`)
					case strings.HasPrefix(route, "gemini"):
						_, _ = io.WriteString(w, `{"candidates":[{"content":{"parts":[{"text":"hello"}],"role":"model"},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":17,"candidatesTokenCount":8,"totalTokenCount":25}}`)
					default:
						_, _ = io.WriteString(w, `{"id":"resp_audit","object":"response","status":"completed","model":"gpt-5.1","output":[{"id":"msg_audit","type":"message","role":"assistant","status":"completed","content":[{"type":"output_text","text":"hello","annotations":[]}]}],"usage":{"input_tokens":17,"output_tokens":8,"total_tokens":25}}`)
					}
				}))
				defer srv.Close()
				defer srv.CloseClientConnections()
				defer finish()
				cfg := &config.Config{}
				cfg.Default.RateMultiplier = 1
				cfg.Security.URLAllowlist.AllowPrivateHosts = true
				cfg.Security.URLAllowlist.AllowInsecureHTTP = true
				upstream := &nonstreamBillingUpstream{HTTPUpstream: NewHTTPUpstream(cfg), reading: make(chan struct{})}
				logs, billing := &lifecycleUsageLogRepo{}, &lifecycleBillingRepo{}
				gateway := service.NewGatewayService(nil, nil, logs, billing, nil, nil, nil, nil, cfg, nil, nil,
					service.NewBillingService(cfg, pricing), &service.RateLimitService{}, nil, nil, upstream,
					&service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
				openai := service.NewOpenAIGatewayService(nil, logs, billing, nil, nil, nil, nil, cfg, nil, nil,
					service.NewBillingService(cfg, pricing), nil, nil, upstream, &service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil)
				gemini := service.NewGeminiMessagesCompatService(nil, nil, nil, nil, nil, nil, upstream, nil, cfg)
				antigravity := service.NewAntigravityGatewayService(nil, nil, nil, service.NewAntigravityTokenProvider(nil, nil, nil), nil, upstream, service.NewSettingService(&nonstreamBillingSettings{}, cfg), nil)
				account := &service.Account{ID: 1, Platform: service.PlatformAnthropic, Type: service.AccountTypeAPIKey,
					Concurrency: 1, Credentials: map[string]any{"base_url": srv.URL, "api_key": "test-key"}, Extra: map[string]any{}}
				body := []byte(`{"model":"claude-sonnet-4","max_tokens":32,"stream":false,"messages":[{"role":"user","content":"hello"}]}`)
				path := "/v1/messages"
				if strings.HasPrefix(route, "gemini") {
					account.Platform = service.PlatformGemini
					body = []byte(`{"model":"gemini-2.5-flash","max_tokens":32,"stream":false,"messages":[{"role":"user","content":"hello"}]}`)
				}
				if strings.HasPrefix(route, "openai") {
					account.Platform = service.PlatformOpenAI
					body = []byte(`{"model":"gpt-5.1","stream":false,"input":"hello"}`)
					path = "/v1/responses"
				}
				if route == "openai_native_anthropic" {
					account.Platform = service.PlatformKimi
					account.Credentials["api_protocol"] = service.APIProtocolAnthropic
					account.Credentials["model_mapping"] = map[string]any{"claude-sonnet-4": "k3"}
					account.Credentials["api_base_urls"] = map[string]any{service.APIProtocolAnthropic: srv.URL}
					body = []byte(`{"model":"claude-sonnet-4","max_tokens":32,"stream":false,"messages":[{"role":"user","content":"hello"}]}`)
					path = "/v1/messages"
				}
				if route == "bedrock" {
					account.Type = service.AccountTypeBedrock
					account.Credentials["auth_mode"] = "apikey"
					account.Credentials["aws_region"] = "us-east-1"
					account.Credentials["model_mapping"] = map[string]any{"claude-sonnet-4": "us.anthropic.claude-sonnet-4-20250514-v1:0"}
					upstream.target, _ = url.Parse(srv.URL)
				}
				if strings.HasPrefix(route, "antigravity") {
					account.Platform = service.PlatformAntigravity
					account.Type = service.AccountTypeUpstream
					if route == "antigravity_oauth" {
						account.Type = service.AccountTypeOAuth
						account.Credentials["access_token"] = "test-token"
						account.Credentials["project_id"] = "test-project"
						account.Credentials["expires_at"] = time.Now().Add(time.Hour).Format(time.RFC3339)
						account.Credentials["model_mapping"] = map[string]any{"claude-sonnet-4": "claude-sonnet-4-5"}
						upstream.target, _ = url.Parse(srv.URL)
					}
				}
				if route == "claude_passthrough" {
					account.Extra["anthropic_passthrough"] = true
				}
				if route == "openai_passthrough" {
					account.Extra["openai_passthrough"] = true
				}
				if route == "gemini_native" {
					path = "/v1beta/models/gemini-2.5-flash:generateContent"
					body = []byte(`{"contents":[{"role":"user","parts":[{"text":"hello"}]}]}`)
				}
				if route == "openai_chat" {
					path = "/v1/chat/completions"
					body = []byte(`{"model":"gpt-5.1","stream":false,"messages":[{"role":"user","content":"hello"}]}`)
				}
				if route == "gemini_chat" {
					path = "/v1/chat/completions"
				}
				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(body))).WithContext(ctx)
				if phase == "write_failure" {
					c.Writer = &lifecycleDisconnectedWriter{ResponseWriter: c.Writer, disconnect: disconnect}
				}
				type outcome struct {
					hasUsage bool
					err      error
				}
				done := make(chan outcome, 1)
				if phase == "before_send" {
					disconnect()
					finish()
				}
				go func() {
					if strings.HasPrefix(route, "openai") {
						var result *service.OpenAIForwardResult
						var err error
						if route == "openai_native_anthropic" {
							result, err = openai.ForwardAsAnthropic(ctx, c, account, body, "", "")
						} else if route == "openai_chat" {
							result, err = openai.ForwardAsChatCompletions(ctx, c, account, body, "", "")
						} else {
							result, err = openai.Forward(ctx, c, account, body)
						}
						if result != nil {
							err = errors.Join(err, openai.RecordUsage(ctx, &service.OpenAIRecordUsageInput{Result: result, APIKey: &service.APIKey{ID: 2}, User: &service.User{ID: 3}, Account: account}))
						}
						done <- outcome{result != nil, err}
						return
					}
					var result *service.ForwardResult
					var err error
					switch route {
					case "antigravity_upstream", "antigravity_oauth":
						result, err = antigravity.Forward(ctx, c, account, body, false)
					case "gemini_native":
						result, err = gemini.ForwardNative(ctx, c, account, "gemini-2.5-flash", "generateContent", false, body)
					case "gemini_messages":
						result, err = gemini.Forward(ctx, c, account, body)
					case "gemini_chat":
						result, err = gemini.ForwardAsChatCompletions(ctx, c, account, body)
					default:
						var parsed *service.ParsedRequest
						parsed, err = service.ParseGatewayRequest(service.NewRequestBodyRef(body), "anthropic")
						if err == nil {
							result, err = gateway.Forward(ctx, c, account, parsed)
						}
					}
					if result != nil {
						err = errors.Join(err, gateway.RecordUsage(ctx, &service.RecordUsageInput{Result: result, APIKey: &service.APIKey{ID: 2}, User: &service.User{ID: 3}, Account: account}))
					}
					done <- outcome{result != nil, err}
				}()
				if phase == "before_send" {
					select {
					case result := <-done:
						require.Error(t, result.err)
						require.False(t, result.hasUsage)
						require.Zero(t, upstreamCharges.Load())
						require.Empty(t, billing.commands)
					case <-time.After(5 * time.Second):
						t.Fatal("pre-cancelled request did not return")
					}
					return
				}
				select {
				case <-accepted:
				case result := <-done:
					t.Fatalf("forward failed before upstream accepted: %v", result.err)
				case <-time.After(10 * time.Second):
					t.Fatal("upstream not reached")
				}
				if phase == "during_body" {
					select {
					case <-upstream.reading:
					case <-time.After(5 * time.Second):
						t.Fatal("body read not reached")
					}
				}
				if phase == "before_headers" || phase == "during_body" {
					disconnect()
					select {
					case result := <-done:
						t.Fatalf("forward returned before final upstream usage after disconnect: %v", result.err)
					case <-time.After(10 * time.Millisecond):
					}
				}
				finish()
				select {
				case result := <-done:
					require.EqualValues(t, 1, upstreamCharges.Load())
					require.NoError(t, result.err)
					require.True(t, result.hasUsage)
					require.Len(t, billing.commands, 1)
					require.Len(t, logs.logs, 1)
					require.Equal(t, 17, logs.logs[0].InputTokens)
					require.Equal(t, 8, logs.logs[0].OutputTokens)
					require.Greater(t, logs.logs[0].ActualCost, 0.0)
					require.Greater(t, billing.commands[0].BalanceCost, 0.0)
					if phase == "write_failure" {
						require.ErrorIs(t, ctx.Err(), context.Canceled)
					}
					if (phase == "before_headers" || phase == "during_body") &&
						route != "openai_responses" && route != "openai_passthrough" && route != "openai_chat" {
						require.False(t, c.Writer.Written(), "skip downstream writes after disconnect while retaining usage")
					}
					t.Logf("upstream_charges=%d local_billing_commands=%d usage_logs=%d result=%v error=%v", upstreamCharges.Load(), len(billing.commands), len(logs.logs), result.hasUsage, result.err)
				case <-time.After(10 * time.Second):
					t.Fatal("forward did not finish")
				}
			})
		}
	}
}
