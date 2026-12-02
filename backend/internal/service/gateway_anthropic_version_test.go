package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

func TestAnthropicRequests_StripBodyVersion(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx := context.Background()
	svc := &GatewayService{cfg: &config.Config{}}
	nativeSvc := &OpenAIGatewayService{cfg: &config.Config{}}
	model := "claude-sonnet-4-5"
	body := []byte(`{"model":"claude-sonnet-4-5","messages":[{"role":"user","content":"hello"}],"tools":[{"name":"check_version","input_schema":{"type":"object","properties":{"anthropic_version":{"type":"string"}}}}]}`)
	builders := []struct {
		name  string
		build func(*gin.Context, *Account, []byte) (*http.Request, []byte, error)
	}{
		{"messages", func(c *gin.Context, account *Account, body []byte) (*http.Request, []byte, error) {
			return svc.buildUpstreamRequest(ctx, c, account, body, "key", "apikey", model, false, false)
		}},
		{"messages_oauth", func(c *gin.Context, account *Account, body []byte) (*http.Request, []byte, error) {
			account.Type = AccountTypeOAuth
			return svc.buildUpstreamRequest(ctx, c, account, body, "token", "oauth", model, false, true)
		}},
		{"messages_passthrough", func(c *gin.Context, account *Account, body []byte) (*http.Request, []byte, error) {
			return svc.buildUpstreamRequestAnthropicAPIKeyPassthrough(ctx, c, account, body, "key")
		}},
		{"count_tokens", func(c *gin.Context, account *Account, body []byte) (*http.Request, []byte, error) {
			return svc.buildCountTokensRequest(ctx, c, account, body, "key", "apikey", model, false)
		}},
		{"count_tokens_oauth", func(c *gin.Context, account *Account, body []byte) (*http.Request, []byte, error) {
			account.Type = AccountTypeOAuth
			return svc.buildCountTokensRequest(ctx, c, account, body, "token", "oauth", model, true)
		}},
		{"count_tokens_passthrough", func(c *gin.Context, account *Account, body []byte) (*http.Request, []byte, error) {
			req, err := svc.buildCountTokensRequestAnthropicAPIKeyPassthrough(ctx, c, account, body, "key")
			return req, nil, err
		}},
		{"native_messages", func(c *gin.Context, account *Account, body []byte) (*http.Request, []byte, error) {
			return nativeSvc.buildNativeAnthropicUpstreamRequest(ctx, c, account, body, "key", "https://upstream.example/v1/messages")
		}},
	}
	for _, builder := range builders {
		t.Run(builder.name, func(t *testing.T) {
			for _, version := range []string{"missing", "bedrock-2023-05-31", "vertex-2023-10-16", "null"} {
				t.Run(version, func(t *testing.T) {
					input := append([]byte(nil), body...)
					var err error
					if version == "null" {
						input, err = sjson.SetBytes(input, "anthropic_version", nil)
					} else if version != "missing" {
						input, err = sjson.SetBytes(input, "anthropic_version", version)
					}
					require.NoError(t, err)
					original := string(input)
					c, _ := gin.CreateTestContext(httptest.NewRecorder())
					c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
					account := &Account{Platform: PlatformAnthropic, Type: AccountTypeAPIKey}
					req, wireBody, err := builder.build(c, account, input)
					require.NoError(t, err)
					defer req.Body.Close()
					got := readRequestBodyForTest(t, req)
					require.False(t, gjson.GetBytes(got, "anthropic_version").Exists(), "Anthropic Messages uses the version header")
					require.Equal(t, "2023-06-01", getHeaderRaw(req.Header, "anthropic-version"))
					require.Equal(t, "hello", gjson.GetBytes(got, "messages.0.content").String())
					require.Equal(t, "string", gjson.GetBytes(got, "tools.0.input_schema.properties.anthropic_version.type").String())
					require.Equal(t, original, string(input), "request construction must preserve the input for subsequent attempts")
					if wireBody != nil {
						require.Equal(t, got, wireBody)
					}
					if version == "missing" {
						require.Equal(t, body, got, "a standard request should remain byte-for-byte intact")
					}
				})
			}
		})
	}
}

func TestGatewayService_Forward_BedrockCCCompatVersion(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, mode := range []string{"messages", "passthrough", "bedrock"} {
		t.Run(mode, func(t *testing.T) {
			groupID := int64(1)
			channel := &Channel{ID: 1, Status: StatusActive, FeaturesConfig: map[string]any{featureKeyBedrockCCCompat: true}}
			channelService := &ChannelService{}
			channelService.cache.Store(&channelCache{
				channelByGroupID: map[int64]*Channel{groupID: channel},
				byID:             map[int64]*Channel{channel.ID: channel},
				loadedAt:         time.Now(),
			})
			upstream := &anthropicHTTPUpstreamRecorder{
				resp: &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"id":"msg_test","type":"message","role":"assistant","model":"claude-sonnet-4-5","content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`)),
				},
			}
			svc := &GatewayService{
				cfg:              &config.Config{},
				channelService:   channelService,
				httpUpstream:     upstream,
				rateLimitService: &RateLimitService{},
				deferredService:  &DeferredService{},
			}
			account := &Account{
				ID: 226, Platform: PlatformAnthropic, Type: AccountTypeAPIKey,
				Credentials: map[string]any{"api_key": "key", "auth_mode": "apikey", "region": "us-east-1"},
				Extra:       map[string]any{"anthropic_passthrough": mode == "passthrough"},
			}
			if mode == "bedrock" {
				account.Type = AccountTypeBedrock
			}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
			original := []byte(`{"model":"claude-sonnet-4-5","max_tokens":64,"messages":[{"role":"user","content":"hello"}]}`)
			parsed := &ParsedRequest{Body: NewRequestBodyRef(original), Model: "claude-sonnet-4-5", GroupID: &groupID}
			if mode != "bedrock" {
				// Exercise the failed Bedrock attempt before switching to a Messages account.
				bedrockAccount := *account
				bedrockAccount.ID = 225
				bedrockAccount.Type = AccountTypeBedrock
				firstAttempt, err := parsed.CloneForBody(original)
				require.NoError(t, err)
				require.NoError(t, firstAttempt.ReplaceBody(svc.ApplyBedrockCCCompat(c, firstAttempt.Body.Bytes(), firstAttempt.Model, &bedrockAccount, &groupID)))
				upstream.err = io.ErrUnexpectedEOF
				_, err = svc.Forward(context.Background(), c, &bedrockAccount, firstAttempt)
				var failoverErr *UpstreamFailoverError
				require.ErrorAs(t, err, &failoverErr)
				require.False(t, c.Writer.Written())
				require.Equal(t, "bedrock-2023-05-31", gjson.GetBytes(upstream.lastBody, "anthropic_version").String())
				upstream.err = nil
			}
			attempt, err := parsed.CloneForBody(original)
			require.NoError(t, err)
			require.NoError(t, attempt.ReplaceBody(svc.ApplyBedrockCCCompat(c, attempt.Body.Bytes(), attempt.Model, account, &groupID)))
			require.Equal(t, "bedrock-2023-05-31", gjson.GetBytes(attempt.Body.Bytes(), "anthropic_version").String())

			result, err := svc.Forward(context.Background(), c, account, attempt)
			require.NoError(t, err)
			require.NotNil(t, result)
			require.Equal(t, "hello", gjson.GetBytes(upstream.lastBody, "messages.0.content").String())
			if mode == "bedrock" {
				require.Equal(t, "bedrock-2023-05-31", gjson.GetBytes(upstream.lastBody, "anthropic_version").String())
			} else {
				require.False(t, gjson.GetBytes(upstream.lastBody, "anthropic_version").Exists())
				require.Equal(t, "2023-06-01", getHeaderRaw(upstream.lastReq.Header, "anthropic-version"))
				require.Equal(t, upstream.lastBody, attempt.Body.Bytes(), "usage must observe the body sent upstream")
			}
			require.Equal(t, original, parsed.Body.Bytes())
		})
	}
}

func TestAntigravityForwardUpstream_StripsBodyVersion(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	c.Request.Header.Set("Anthropic-Version", "2023-06-01")
	upstream := &anthropicHTTPUpstreamRecorder{
		resp: &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"type":"message","model":"claude-sonnet-4-5","content":[],"usage":{"input_tokens":1,"output_tokens":1}}`)),
		},
	}
	svc := &AntigravityGatewayService{httpUpstream: upstream}
	account := &Account{
		ID: 227, Platform: PlatformAntigravity,
		Credentials: map[string]any{"base_url": "https://upstream.example", "api_key": "key"},
	}
	body := []byte(`{"model":"claude-sonnet-4-5","anthropic_version":"bedrock-2023-05-31","messages":[{"role":"user","content":"hello"}]}`)
	result, err := svc.ForwardUpstream(context.Background(), c, account, body)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.False(t, gjson.GetBytes(upstream.lastBody, "anthropic_version").Exists())
	require.Equal(t, "2023-06-01", upstream.lastReq.Header.Get("anthropic-version"))
	require.Equal(t, "hello", gjson.GetBytes(upstream.lastBody, "messages.0.content").String())
}
