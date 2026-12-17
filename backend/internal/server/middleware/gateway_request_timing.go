package middleware

import (
	"io"
	"net/http"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/requesttiming"
	"github.com/gin-gonic/gin"
)

// GatewayRequestTiming runs before authentication and the first body read.
// A WebSocket may carry many independent turns over the same connection.
func GatewayRequestTiming(c *gin.Context) {
	if c.IsWebsocket() {
		c.Next()
		return
	}
	ctx, recorder := requesttiming.Start(c.Request.Context())
	c.Request = c.Request.WithContext(ctx)
	if body := c.Request.Body; body != nil && body != http.NoBody {
		c.Request.Body = &timedRequestBody{ReadCloser: body, recorder: recorder}
	}
	w := &timedGatewayWriter{ResponseWriter: c.Writer, recorder: recorder}
	c.Writer = w
	defer func() {
		if c.Writer == w {
			c.Writer = w.ResponseWriter
		}
	}()
	c.Next()
}

type timedRequestBody struct {
	io.ReadCloser
	recorder *requesttiming.Recorder
}

func (b *timedRequestBody) Read(p []byte) (int, error) {
	start := time.Now()
	n, err := b.ReadCloser.Read(p)
	b.recorder.RecordRead(time.Since(start))
	return n, err
}

type timedGatewayWriter struct {
	gin.ResponseWriter
	recorder *requesttiming.Recorder
}

func (w *timedGatewayWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *timedGatewayWriter) Write(data []byte) (int, error) {
	w.recorder.BeginWrite()
	n, err := w.ResponseWriter.Write(data)
	w.recorder.EndWrite(n, err)
	return n, err
}

func (w *timedGatewayWriter) WriteString(data string) (int, error) {
	w.recorder.BeginWrite()
	n, err := w.ResponseWriter.WriteString(data)
	w.recorder.EndWrite(n, err)
	return n, err
}

func (w *timedGatewayWriter) Flush() {
	w.recorder.BeginWrite()
	w.ResponseWriter.Flush()
	w.recorder.EndWrite(0, nil)
}
