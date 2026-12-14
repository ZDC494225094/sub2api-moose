package service

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
)

var (
	opsCFRayPattern       = regexp.MustCompile(`^[0-9a-fA-F]{16}(-[A-Z]{3})?$`)
	openAIHTTPHostPattern = regexp.MustCompile(`^([a-zA-Z0-9._-]+|\[[0-9a-fA-F:.]+\])(:[0-9]{1,5})?$`)
	openAIHTTPPathSuffix  = regexp.MustCompile(`(/v1)?/(responses(/compact)?|chat/completions|messages)$`)
)

// Only real HTTP responses carry these diagnostics. Stream failures can also
// be classified as 502, even though the upstream returned HTTP 200.
func appendOpenAIHTTPUpstreamError(c *gin.Context, resp *http.Response, model string, ev OpsUpstreamErrorEvent) {
	if ev.Platform == PlatformOpenAI && resp != nil && resp.StatusCode == http.StatusBadGateway {
		if resp.Request != nil {
			ev.UpstreamURL = openAIHTTP502Target(resp.Request.URL)
		}
		if strings.TrimSpace(model) == "" && c != nil {
			model = c.GetString(OpsUpstreamModelKey)
		}
		ev.UpstreamModel = opsAttemptModel(model)
		if rays := resp.Header.Values("CF-Ray"); len(rays) == 1 {
			ev.CFRay = validOpsCFRay(rays[0])
		}
	}
	appendOpsUpstreamError(c, ev)
}

// Relay base URLs may include credentials in arbitrary path segments. Build
// the diagnostic target from the authority and an allowlisted endpoint only.
func openAIHTTP502Target(u *url.URL) string {
	// DNS name (253 bytes) and optional port (6 bytes).
	if u == nil || (u.Scheme != "https" && u.Scheme != "http") || len(u.Host) > 253+6 || !openAIHTTPHostPattern.MatchString(u.Host) {
		return ""
	}
	return u.Scheme + "://" + u.Host + openAIHTTPPathSuffix.FindString(strings.TrimRight(u.Path, "/"))
}

func validOpsCFRay(raw string) string {
	ray := strings.Trim(raw, " \t")
	if !opsCFRayPattern.MatchString(ray) {
		return ""
	}
	return ray
}
