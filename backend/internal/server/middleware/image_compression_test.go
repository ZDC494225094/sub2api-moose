//go:build unit

package middleware

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

type compressionSettingsRepo struct {
	service.SettingRepository
	value string
}

func (r *compressionSettingsRepo) GetValue(context.Context, string) (string, error) {
	if r.value == "" {
		return "", service.ErrSettingNotFound
	}
	return r.value, nil
}

func (r *compressionSettingsRepo) Set(_ context.Context, _ string, value string) error {
	r.value = value
	return nil
}

func TestGatewayImageCompressionAndHistory(t *testing.T) {
	ctx := context.Background()
	db := miniredis.RunT(t)
	cache := redis.NewClient(&redis.Options{Addr: db.Addr()})
	defer cache.Close()
	repo := &compressionSettingsRepo{}
	settings := service.NewSettingService(repo, &config.Config{})
	settings.SetImageCompressionHistory(cache)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set(string(ContextKeyAPIKey), &service.APIKey{ID: 3, UserID: 45}) })
	router.Use(RejectConflictingRequestFields(), GatewayImageCompression(settings))
	router.POST("/v1/chat/completions", func(c *gin.Context) {
		body, err := io.ReadAll(c.Request.Body)
		require.NoError(t, err)
		require.Equal(t, int64(len(body)), c.Request.ContentLength)
		require.Equal(t, strconv.Itoa(len(body)), c.GetHeader("Content-Length"))
		require.Empty(t, c.GetHeader("X-Image-Compression"))
		c.Data(http.StatusOK, "application/json", body)
	})
	img := image.NewGray(image.Rect(0, 0, 320, 240))
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.NoCompression}
	require.NoError(t, enc.Encode(&buf, img))
	original := []byte(`{"messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"data:image/png;base64,` + base64.StdEncoding.EncodeToString(buf.Bytes()) + `"}}]}],"stream":true}`)
	send := func(pref string) []byte {
		req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(original))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Image-Compression", pref)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		require.Equal(t, 200, recorder.Code)
		return recorder.Body.Bytes()
	}
	out := send("")
	require.Less(t, len(out), len(original))
	require.Contains(t, string(out), "data:image/webp;base64,")
	require.True(t, bytes.Equal(original, send("client")))
	require.NoError(t, settings.SaveImageCompression(ctx, service.ImageCompressionConfig{Enabled: true, MinKB: 128}))
	require.True(t, bytes.Equal(original, send("")))
	require.NoError(t, settings.SaveImageCompression(ctx, service.ImageCompressionConfig{Enabled: false, MinKB: 0}))
	require.True(t, bytes.Equal(original, send("")))
	cfg, err := service.NewSettingService(repo, &config.Config{}).GetImageCompression(ctx)
	require.NoError(t, err)
	require.False(t, cfg.Enabled)
	records, err := settings.ImageCompressionRecords(ctx, 45)
	require.NoError(t, err)
	require.Len(t, records, 3)
	require.Equal(t, "small", records[0].Status)
	require.Equal(t, "client", records[1].Status)
	require.Equal(t, "compressed", records[2].Status)
	require.EqualValues(t, 3, records[2].KeyID)
	admin, err := settings.ImageCompressionRecords(ctx, 0)
	require.NoError(t, err)
	require.Equal(t, records, admin)
	other, err := settings.ImageCompressionRecords(ctx, 46)
	require.NoError(t, err)
	require.Empty(t, other)
}
