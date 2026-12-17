package service

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/imagecompress"
	"github.com/redis/go-redis/v9"
)

const gatewayCompressionKey = "gateway_image_compression_v1"

type ImageCompressionConfig struct {
	Enabled bool `json:"enabled"`
	MinKB   int  `json:"min_kb"`
}

func (cfg ImageCompressionConfig) Valid() bool {
	return cfg.MinKB >= 0 && cfg.MinKB <= 16384
}

type imageCompressionState struct {
	mu      sync.Mutex
	config  ImageCompressionConfig
	expires time.Time
	history *redis.Client
}

// Bind the shared history store once, before registering the routes.
func (s *SettingService) SetImageCompressionHistory(client *redis.Client) {
	s.imageCompression.history = client
}

func (s *SettingService) GetImageCompression(ctx context.Context) (ImageCompressionConfig, error) {
	state := &s.imageCompression
	state.mu.Lock()
	defer state.mu.Unlock()
	if time.Now().Before(state.expires) {
		return state.config, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	raw, err := s.settingRepo.GetValue(ctx, gatewayCompressionKey)
	var cfg ImageCompressionConfig
	if errors.Is(err, ErrSettingNotFound) {
		cfg = ImageCompressionConfig{Enabled: true, MinKB: 64}
	} else if err != nil {
		return cfg, err
	} else if json.Unmarshal([]byte(raw), &cfg) != nil || !cfg.Valid() {
		return ImageCompressionConfig{}, errors.New("invalid image compression configuration")
	}
	state.config = cfg
	state.expires = time.Now().Add(10 * time.Second)
	return cfg, nil
}

func (s *SettingService) SaveImageCompression(ctx context.Context, cfg ImageCompressionConfig) error {
	if !cfg.Valid() {
		return errors.New("invalid image compression threshold")
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	state := &s.imageCompression
	state.mu.Lock()
	defer state.mu.Unlock()
	if err = s.settingRepo.Set(ctx, gatewayCompressionKey, string(data)); err != nil {
		return err
	}
	state.config = cfg
	state.expires = time.Now().Add(10 * time.Second)
	return nil
}

type GatewayImageRecord struct {
	imagecompress.Result
	Time     int64  `json:"time"`
	UserID   int64  `json:"user_id"`
	KeyID    int64  `json:"key_id"`
	Endpoint string `json:"endpoint"`
}

func compressionHistoryKey(userID int64) string {
	return "gateway:image-compression:v1:" + strconv.FormatInt(userID, 10)
}

func (s *SettingService) ImageCompressionRecords(ctx context.Context, userID int64) ([]GatewayImageRecord, error) {
	store := s.imageCompression.history
	if store == nil {
		return nil, errors.New("compression history unavailable")
	}
	list, err := store.LRange(ctx, compressionHistoryKey(userID), 0, 99).Result()
	if err != nil {
		return nil, err
	}
	records := make([]GatewayImageRecord, 0, len(list))
	for _, entry := range list {
		var record GatewayImageRecord
		if json.Unmarshal([]byte(entry), &record) == nil && (userID == 0 || record.UserID == userID) {
			records = append(records, record)
		}
	}
	return records, nil
}

func (s *SettingService) recordImageCompression(ctx context.Context, userID, keyID int64, endpoint string, results []imagecompress.Result) {
	store := s.imageCompression.history
	if store == nil || len(results) == 0 || userID <= 0 {
		return
	}
	entries := make([]any, 0, len(results))
	for _, result := range results {
		record := GatewayImageRecord{Result: result, Time: time.Now().UnixMilli(), UserID: userID, KeyID: keyID, Endpoint: endpoint}
		data, err := json.Marshal(record)
		if err == nil {
			entries = append(entries, data)
		}
	}
	if len(entries) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	// A failure to write history must not interrupt the model request.
	_, _ = store.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		for _, id := range []int64{0, userID} {
			key := compressionHistoryKey(id)
			pipe.LPush(ctx, key, entries...)
			pipe.LTrim(ctx, key, 0, 99)
			pipe.Expire(ctx, key, 7*24*time.Hour)
		}
		return nil
	})
}

type GatewayImageRequest struct {
	Settings *SettingService
	UserID   int64
	KeyID    int64
	Endpoint string
	Prepared bool
}

func (req GatewayImageRequest) Process(ctx context.Context, body []byte, contentType string) []byte {
	if req.Settings == nil || req.UserID <= 0 || !imagecompress.Eligible(body, contentType) {
		return body
	}
	cfg, err := req.Settings.GetImageCompression(ctx)
	if err != nil || !cfg.Enabled {
		return body
	}
	next, results := imagecompress.Rewrite(ctx, body, contentType, cfg.MinKB*1024, req.Prepared)
	req.Settings.recordImageCompression(ctx, req.UserID, req.KeyID, req.Endpoint, results)
	return next
}

type wsImageRequestKey struct{}

func WithWSImageRequest(ctx context.Context, req GatewayImageRequest) context.Context {
	return context.WithValue(ctx, wsImageRequestKey{}, req)
}

func CompressWSImages(ctx context.Context, body []byte) []byte {
	req, ok := ctx.Value(wsImageRequestKey{}).(GatewayImageRequest)
	if !ok {
		return body
	}
	return req.Process(ctx, body, "application/json")
}
