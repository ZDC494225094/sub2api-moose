package service

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

// One immutable display snapshot per replica. Auth checks use GetPublicSettings
// directly. Per-request decisions (including IP policy) stay in the handler.
type publicViewCache struct {
	mu         sync.Mutex
	generation uint64
	snapshot   *PublicView
	expires    time.Time
	timer      *time.Timer
	flight     singleflight.Group
}

type PublicView struct {
	*PublicSettings
	LogoBytes   []byte
	LogoType    string
	LogoVersion string
}

func (cache *publicViewCache) invalidate() {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	cache.generation++
	cache.snapshot = nil
	if cache.timer != nil {
		cache.timer.Stop()
		cache.timer = nil
	}
}

func (cache *publicViewCache) current() (*PublicView, uint64) {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if time.Now().Before(cache.expires) {
		return cache.snapshot, cache.generation
	}
	return nil, cache.generation
}

func (s *SettingService) GetPublicView(ctx context.Context) (*PublicView, error) {
	cache := &s.publicView
	snapshot, generation := cache.current()
	if snapshot != nil {
		return snapshot, nil
	}
	ready := cache.flight.DoChan(strconv.FormatUint(generation, 10), func() (any, error) {
		if current, _ := cache.current(); current != nil {
			return current, nil
		}
		loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		settings, err := s.GetPublicSettings(loadCtx)
		if err != nil {
			return nil, err
		}
		view := &PublicView{PublicSettings: settings}
		view.prepareLogo()
		// Serve unusually large custom pages without retaining them in the process.
		if data, err := json.Marshal(settings); err != nil || len(data)+len(view.LogoBytes) > 2<<20 {
			return view, nil
		}
		cache.mu.Lock()
		defer cache.mu.Unlock()
		if cache.generation == generation {
			const ttl = 10 * time.Second
			cache.snapshot = view
			cache.expires = time.Now().Add(ttl)
			if cache.timer != nil {
				cache.timer.Stop()
			}
			cache.timer = time.AfterFunc(ttl, func() {
				cache.mu.Lock()
				defer cache.mu.Unlock()
				if cache.snapshot == view {
					cache.snapshot = nil
					cache.timer = nil
				}
			})
		}
		return view, nil
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case result := <-ready:
		if result.Err != nil {
			return nil, result.Err
		}
		return result.Val.(*PublicView), nil
	}
}

func (view *PublicView) prepareLogo() {
	header, encoded, ok := strings.Cut(view.SiteLogo, ",")
	if !ok || !strings.HasPrefix(header, "data:image/") || !strings.HasSuffix(header, ";base64") || len(encoded) > 1<<20 {
		return
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return
	}
	mime := http.DetectContentType(data)
	switch mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "image/x-icon":
	default:
		return
	}
	hash := sha256.Sum256(data)
	view.LogoBytes = data
	view.LogoType = mime
	view.LogoVersion = hex.EncodeToString(hash[:16])
	view.SiteLogo = "/api/v1/settings/logo/" + view.LogoVersion
}

func LoginAgreementIndex(documents []LoginAgreementDocument) []LoginAgreementDocument {
	index := make([]LoginAgreementDocument, len(documents))
	for i, doc := range documents {
		index[i] = LoginAgreementDocument{ID: doc.ID, Title: doc.Title}
	}
	return index
}
