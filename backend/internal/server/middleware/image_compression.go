package middleware

import (
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/pkg/requestmodel"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// Runs after authentication, group admission and the shared request pre-read.
func GatewayImageCompression(settings *service.SettingService) gin.HandlerFunc {
	return func(c *gin.Context) {
		r := c.Request
		preference := r.Header.Get("X-Image-Compression")
		r.Header.Del("X-Image-Compression")
		key, ok := GetAPIKeyFromContext(c)
		if settings == nil || !ok || key == nil || preference == "off" {
			return
		}
		path := c.FullPath()
		req := service.GatewayImageRequest{Settings: settings, UserID: key.UserID, KeyID: key.ID, Endpoint: path, Prepared: preference == "client"}
		if r.Method == http.MethodGet && strings.HasSuffix(path, "/responses") {
			req.Endpoint = path + " (WS)"
			c.Request = r.WithContext(service.WithWSImageRequest(r.Context(), req))
			return
		}
		if r.Method != http.MethodPost {
			return
		}
		preread, ok := r.Body.(*httputil.PrereadBody)
		if !ok {
			return
		}
		body := preread.Bytes()
		next := req.Process(r.Context(), body, r.Header.Get("Content-Type"))
		if len(next) < len(body) {
			requestmodel.ResetRequestBody(r, next)
			r.Header.Del("Content-MD5")
			r.Header.Del("Content-Digest")
			r.Header.Del("Digest")
		}
	}
}
