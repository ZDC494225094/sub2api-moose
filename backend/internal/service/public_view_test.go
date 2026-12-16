//go:build unit

package service

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type countedViewRepo struct {
	settingPublicRepoStub
	reads atomic.Int32
	saved string
}

func (r *countedViewRepo) GetMultiple(ctx context.Context, keys []string) (map[string]string, error) {
	r.reads.Add(1)
	return r.settingPublicRepoStub.GetMultiple(ctx, keys)
}

func (r *countedViewRepo) GetValue(context.Context, string) (string, error) {
	if r.saved == "" {
		return "", ErrSettingNotFound
	}
	return r.saved, nil
}

func (r *countedViewRepo) Set(_ context.Context, _ string, value string) error {
	r.saved = value
	return nil
}

func TestPublicViewConcurrentRefreshAndInvalidation(t *testing.T) {
	repo := &countedViewRepo{}
	repo.values = map[string]string{
		SettingKeySiteName: "before",
		SettingKeySiteLogo: "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aO6cAAAAASUVORK5CYII=",
	}
	svc := NewSettingService(repo, &config.Config{})
	defer svc.publicView.invalidate()
	var wg sync.WaitGroup
	views := make([]*PublicView, 24)
	for i := range views {
		wg.Add(1)
		go func() {
			defer wg.Done()
			views[i], _ = svc.GetPublicView(context.Background())
		}()
	}
	wg.Wait()
	require.EqualValues(t, 1, repo.reads.Load())
	for _, v := range views {
		require.NotNil(t, v)
		require.Same(t, views[0], v)
	}
	require.NotEmpty(t, views[0].LogoVersion)
	require.Equal(t, "/api/v1/settings/logo/"+views[0].LogoVersion, views[0].SiteLogo)
	repo.values[SettingKeySiteName] = "after"
	svc.publicView.invalidate()
	next, err := svc.GetPublicView(context.Background())
	require.NoError(t, err)
	require.Equal(t, "after", next.SiteName)
	require.Equal(t, "before", views[0].SiteName)
	require.EqualValues(t, 2, repo.reads.Load())
}

func TestSidebarLayoutsPersistAndRejectOrphanOrDuplicates(t *testing.T) {
	svc := NewSettingService(&countedViewRepo{}, &config.Config{})
	ctx := context.Background()
	blank, err := svc.SidebarLayouts(ctx)
	require.NoError(t, err)
	require.Nil(t, blank.Admin)
	layout := SidebarLayouts{User: &SidebarLayout{Items: []SidebarItem{{Path: "/keys", Group: "a", Hidden: true}}}}
	require.ErrorIs(t, svc.SaveSidebarLayouts(ctx, layout), ErrInvalidSidebarLayout)
	layout.User.Groups = []SidebarGroup{{ID: "a", Title: "Tools"}}
	require.NoError(t, svc.SaveSidebarLayouts(ctx, layout))
	got, err := svc.SidebarLayouts(ctx)
	require.NoError(t, err)
	require.Equal(t, layout, got)
	layout.User.Items = append(layout.User.Items, layout.User.Items[0])
	require.ErrorIs(t, svc.SaveSidebarLayouts(ctx, layout), ErrInvalidSidebarLayout)
}
