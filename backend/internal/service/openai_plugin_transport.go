package service

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (s *OpenAIGatewayService) SetPluginManager(manager *PluginManager) {
	s.pluginManager = manager
}

func openAIOutboundEffort(body []byte) *string {
	value := normalizeReasoningEffortMappingSource(explicitRequestedReasoningEffortFromBody(body))
	return &value
}

// An HTTP 200 can fail later in the Responses decoder. Only inspect the
// corresponding attempt's body on failure, before a retry can rewrite it.
func recordOpenAIResponseFailureEffort(c *gin.Context, account *Account, previousEvents int, body []byte) {
	events := opsUpstreamErrorEvents(c)
	if account == nil || account.Platform != PlatformOpenAI || len(events) <= previousEvents {
		return
	}
	for _, event := range events[previousEvents:] {
		if event != nil && event.AccountID == account.ID && event.UpstreamStatusCode >= http.StatusBadRequest && event.Stage != string(GatewayFailureStageAccountAuth) {
			event.UpstreamReasoningEffort = openAIOutboundEffort(body)
		}
	}
}

// Observe only the final outbound fields on HTTP errors. Do not retain the
// payload in Gin or scan large successful requests again for diagnostics.
func (s *OpenAIGatewayService) doOpenAIInference(c *gin.Context, request *http.Request, body []byte, proxyURL string, account *Account) (*http.Response, error) {
	resp, err := s.doOpenAIUpstream(request, proxyURL, account)
	if c != nil && account.Platform == PlatformOpenAI {
		var effort *string
		if err == nil && resp != nil && resp.StatusCode >= http.StatusBadRequest {
			effort = openAIOutboundEffort(body)
		}
		c.Set(opsUpstreamEffortKey, effort)
	}
	return resp, err
}

// doOpenAIUpstream 只在 OpenAI OAuth 能力绑定已启用时把真实请求交给插件。
// 插件返回标准 http.Response，响应解析、错误映射、SSE 和计费仍由现有核心链处理。
func (s *OpenAIGatewayService) doOpenAIUpstream(request *http.Request, proxyURL string, account *Account) (*http.Response, error) {
	if s.pluginManager != nil {
		response, handled, err := s.pluginManager.RoundTripOpenAIOAuth(request.Context(), request, proxyURL, account)
		if handled {
			return response, err
		}
	}
	// Compress only what goes over the wire, after every step that reads or
	// rewrites the body (including plugins) has run.
	if err := applyCodexRequestCompression(request, account); err != nil {
		return nil, err
	}
	return s.httpUpstream.Do(request, proxyURL, account.ID, account.Concurrency)
}

// doOpenAIAccountTestUpstream 让 OpenAI OAuth 账号测试与真实转发使用同一插件路径。
// API Key 和未命中插件的账号保持各自原有的 HTTPUpstream 行为。
func (s *AccountTestService) doOpenAIAccountTestUpstream(
	request *http.Request,
	proxyURL string,
	account *Account,
	useTLSFallback bool,
) (*http.Response, error) {
	if s.pluginManager != nil {
		response, handled, err := s.pluginManager.RoundTripOpenAIOAuth(request.Context(), request, proxyURL, account)
		if handled {
			return response, err
		}
	}
	if useTLSFallback {
		return s.httpUpstream.DoWithTLS(
			request,
			proxyURL,
			account.ID,
			account.Concurrency,
			s.tlsFPProfileService.ResolveTLSProfile(account),
		)
	}
	return s.httpUpstream.Do(request, proxyURL, account.ID, account.Concurrency)
}
