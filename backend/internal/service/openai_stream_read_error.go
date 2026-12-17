package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

const (
	// OpenAIUpstreamHTTP2StreamErrorCode is returned to OpenAI-compatible clients
	// when an upstream HTTP/2 response stream is reset after the request started.
	OpenAIUpstreamHTTP2StreamErrorCode = "upstream_http2_stream_error"
	OpenAIUpstreamStreamReadErrorCode  = "upstream_stream_read_error"
	// OpenAIUpstreamStreamTruncatedCode is returned when an upstream SSE stream
	// closes *cleanly* before delivering any terminal signal. A clean EOF carries
	// no transport error, so without this classification a truncated generation is
	// indistinguishable from a successful one.
	OpenAIUpstreamStreamTruncatedCode = "upstream_stream_truncated"
	openAIStreamReadErrorMessage      = "Upstream response stream was interrupted"
)

// ErrOpenAIUpstreamStreamTruncated marks an upstream SSE stream that ended at
// EOF — without a read error — before any terminal signal arrived.
var ErrOpenAIUpstreamStreamTruncated = errors.New("upstream stream ended before any terminal chunk")

type openAIUpstreamStreamReadError struct {
	cause         error
	clientCode    string
	clientMessage string
}

func (e *openAIUpstreamStreamReadError) Error() string {
	return fmt.Sprintf("stream usage incomplete: %v", e.cause)
}

func (e *openAIUpstreamStreamReadError) Unwrap() error { return e.cause }

func newOpenAIUpstreamStreamReadError(err error) error {
	code, message := classifyOpenAIUpstreamStreamReadError(err)
	return &openAIUpstreamStreamReadError{
		cause:         err,
		clientCode:    code,
		clientMessage: message,
	}
}

// shouldClassifyOpenAIUpstreamStreamReadError excludes cancellation and
// response-size enforcement from upstream retry.
func shouldClassifyOpenAIUpstreamStreamReadError(err error, contexts ...context.Context) bool {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrUpstreamResponseBodyTooLarge) {
		return false
	}
	for _, ctx := range contexts {
		if ctx != nil && ctx.Err() != nil {
			return false
		}
	}
	return true
}

// OpenAIUpstreamStreamReadErrorDetails returns the stable, sanitized client
// classification attached to an upstream stream read failure.
func OpenAIUpstreamStreamReadErrorDetails(err error) (code, message string, ok bool) {
	var streamErr *openAIUpstreamStreamReadError
	if !errors.As(err, &streamErr) || streamErr == nil {
		return "", "", false
	}
	return streamErr.clientCode, streamErr.clientMessage, true
}

func classifyOpenAIUpstreamStreamReadError(err error) (code, message string) {
	if err != nil {
		if errors.Is(err, ErrOpenAIUpstreamStreamTruncated) {
			return OpenAIUpstreamStreamTruncatedCode, "Upstream response stream ended before completion"
		}
		lower := strings.ToLower(err.Error())
		// net/http's HTTP/2 stream error is unexported. Its stable text contains
		// "stream error: stream ID ..."; match only the transport signature and
		// never pass the original text to the client.
		if strings.Contains(lower, "stream error: stream id ") ||
			(strings.Contains(lower, "http2:") && strings.Contains(lower, "stream")) {
			return OpenAIUpstreamHTTP2StreamErrorCode, "Upstream HTTP/2 stream failed"
		}
	}
	return OpenAIUpstreamStreamReadErrorCode, openAIStreamReadErrorMessage
}

// A relay can report a read failure inside a successful HTTP stream. Responses
// emits code at the top level, while compatibility adapters wrap it in error.
// Match the transport envelope only, never a substring of an arbitrary error.
func isOpenAIStreamInterruption(payload []byte) bool {
	if !gjson.ValidBytes(payload) {
		return false
	}
	for _, path := range openAIStreamErrorStatusPaths {
		if status := gjson.GetBytes(payload, path).Int(); status >= 400 && status < 500 {
			return false
		}
	}
	failure := gjson.ParseBytes(payload)
	nested := failure.Get("response.error")
	if !nested.IsObject() {
		nested = failure.Get("error")
	} else if failure.Get("error").IsObject() {
		return false
	}
	if nested.IsObject() {
		// A nested transport error must not override an outer parameter or policy error.
		switch failure.Get("type").String() {
		case "", "error", "response.failed", "upstream_error", "server_error":
		default:
			return false
		}
		code := failure.Get("code").String()
		if failure.Get("param").String() != "" || (code != "" && code != "upstream_error") {
			return false
		}
		failure = nested
	}
	switch failure.Get("type").String() {
	case "", "error", "upstream_error", "server_error":
	default:
		return false
	}
	if failure.Get("param").String() != "" {
		return false
	}
	switch failure.Get("code").String() {
	case OpenAIUpstreamStreamReadErrorCode, OpenAIUpstreamHTTP2StreamErrorCode, OpenAIUpstreamStreamTruncatedCode:
		return true
	case "", "upstream_error":
		// A second gateway can discard the code during SSE-to-JSON conversion.
		return failure.Get("message").Str == openAIStreamReadErrorMessage
	}
	return false
}

// Responses with stream=false can still receive SSE from a relay. A reset
// while reading the buffered body happens before anything is sent downstream.
func (s *OpenAIGatewayService) readOpenAIResponsesBody(ctx context.Context, c *gin.Context, resp *http.Response, account *Account, passthrough bool) ([]byte, error) {
	body, err := ReadUpstreamResponseBody(resp.Body, s.cfg, c, openAITooLargeError)
	if err == nil || !isOpenAIUpstreamConnectionResetError(err) || !canRetryOpenAIBufferedStream(c, resp, account) ||
		!shouldClassifyOpenAIUpstreamStreamReadError(err, ctx) {
		return body, err
	}
	return nil, s.newOpenAIBufferedReadFailoverError(c, account, passthrough, resp.Header, err)
}

func canRetryOpenAIBufferedStream(c *gin.Context, resp *http.Response, account *Account) bool {
	return account != nil && account.Platform == PlatformOpenAI && resp != nil && isEventStreamResponse(resp.Header) &&
		c != nil && c.Request != nil && c.Request.Context().Err() == nil &&
		!isOpenAIResponsesCompactPath(c) && !isOpenAINativeCompactionV2(c) &&
		!IsResponseCommitted(c) && !openAIStreamClientOutputStarted(c, false)
}

// Called only when a buffered SSE response lacks a terminal event. A relay
// can close cleanly after its preamble. Preserve [DONE] and unknown formats.
func isOpenAIBufferedPreambleOnly(body string) bool {
	for line := range strings.Lines(body) {
		if data, ok := extractOpenAISSEDataLine(line); ok && strings.TrimSpace(data) == "[DONE]" {
			return false
		}
	}
	started, metadataOnly := false, true
	forEachOpenAISSEFrame(body, func(eventType string, data []byte) {
		if !openAIStreamEventIsMetadata(eventType) {
			metadataOnly = false
		}
		switch eventType {
		case "response.created", "response.in_progress", "response.queued":
			started = started || gjson.GetBytes(data, "response").IsObject()
		}
	})
	return started && metadataOnly
}

func (s *OpenAIGatewayService) newOpenAIBufferedReadFailoverError(c *gin.Context, account *Account, passthrough bool, headers http.Header, cause error) *UpstreamFailoverError {
	_, message := classifyOpenAIUpstreamStreamReadError(cause)
	payload := openAIRawStreamTruncatedErrorBody(cause)
	failure := s.newOpenAIStreamFailoverError(c, account, passthrough, headers.Get("x-request-id"), payload, message, headers)
	// Preserve the stable transport code for exhausted retries and passthrough rules.
	failure.ResponseBody = payload
	return failure
}
