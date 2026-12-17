package service

import (
	"bytes"
	"context"
	"maps"
	"net/http"
	"net/url"
	"strings"

	"github.com/tidwall/gjson"
)

type openAIFailedOriginsKey struct{}

type openAIFailedOrigins map[string]struct{}

// Only use explicit relay failures as routing hints. In particular a generic
// response.failed frame may describe a request-specific rejection.
func isOpenAIRelay502(failure *UpstreamFailoverError) bool {
	if failure.StreamFailedFrame != nil {
		return isOpenAIStreamInterruption(failure.StreamFailedFrame.Payload)
	}
	body := failure.ResponseBody
	if bytes.EqualFold(bytes.TrimSpace(body), []byte("error code: 502")) {
		return true
	}
	if isOpenAIStreamInterruption(body) {
		return true
	}
	if !gjson.ValidBytes(body) {
		return false
	}
	relayError := gjson.GetBytes(body, "error")
	return relayError.Get("type").Str == "upstream_error" &&
		relayError.Get("message").Str == "Upstream access forbidden, please contact administrator" &&
		!relayError.Get("code").Exists() && !relayError.Get("param").Exists()
}

// WithOpenAI502Failover remembers a relay only after the handler has decided
// to switch accounts. Other keys on the relay remain eligible as fallbacks.
func WithOpenAI502Failover(ctx context.Context, account *Account, failure *UpstreamFailoverError) context.Context {
	if ctx == nil || failure == nil || failure.StatusCode != http.StatusBadGateway ||
		failure.IsCredentialFailure() || !isOpenAIRelay502(failure) {
		return ctx
	}
	origin := openAIAccountOrigin(account)
	if origin == "" || openAICompositePoolActive(ctx) {
		return ctx
	}
	previous := openAIFailedOriginsFromContext(ctx)
	if _, seen := previous[origin]; seen {
		return ctx
	}
	failed := make(openAIFailedOrigins, len(previous)+1)
	maps.Copy(failed, previous)
	failed[origin] = struct{}{}
	return context.WithValue(ctx, openAIFailedOriginsKey{}, failed)
}

func openAIFailedOriginsFromContext(ctx context.Context) openAIFailedOrigins {
	if ctx == nil {
		return nil
	}
	origins, _ := ctx.Value(openAIFailedOriginsKey{}).(openAIFailedOrigins)
	return origins
}

func openAIAccountOrigin(account *Account) string {
	if account == nil || !account.IsOpenAIApiKey() || account.IsCredentialShadow() {
		return ""
	}
	u, err := url.Parse(account.GetOpenAIBaseURL())
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	host := strings.ToLower(u.Host)
	if u.Scheme == "https" {
		host = strings.TrimSuffix(host, ":443")
	} else {
		host = strings.TrimSuffix(host, ":80")
	}
	return u.Scheme + "://" + host
}

// Keep the regular order for mixed pools where we cannot establish all
// origins from account metadata. Otherwise move keys on failed gateways to
// the back, preserving both pools' relative order and fallback capacity.
func deferFailedOpenAIOrigins[T any](failed openAIFailedOrigins, candidates []T, accountOf func(T) *Account) int {
	if len(failed) == 0 || len(candidates) < 2 {
		return len(candidates)
	}
	deferred := make([]bool, len(candidates))
	count := 0
	for i, candidate := range candidates {
		origin := openAIAccountOrigin(accountOf(candidate))
		if origin == "" {
			return len(candidates)
		}
		if _, seen := failed[origin]; seen {
			deferred[i] = true
			count++
		}
	}
	if count == 0 || count == len(candidates) {
		return len(candidates)
	}
	fallback := make([]T, 0, count)
	n := 0
	for i, candidate := range candidates {
		if deferred[i] {
			fallback = append(fallback, candidate)
			continue
		}
		candidates[n] = candidate
		n++
	}
	copy(candidates[n:], fallback)
	return n
}
