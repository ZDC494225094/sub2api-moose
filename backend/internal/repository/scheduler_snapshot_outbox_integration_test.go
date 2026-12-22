//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/customize"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestSchedulerSnapshotOutboxReplay(t *testing.T) {
	ctx := context.Background()
	rdb := testRedis(t)
	client := testEntClient(t)

	_, _ = integrationDB.ExecContext(ctx, "TRUNCATE scheduler_outbox")

	accountRepo := newAccountRepositoryWithSQL(client, integrationDB, nil)
	outboxRepo := NewSchedulerOutboxRepository(integrationDB)
	cache := NewSchedulerCache(rdb)

	cfg := &config.Config{
		RunMode: config.RunModeStandard,
		Gateway: config.GatewayConfig{
			Scheduling: config.GatewaySchedulingConfig{
				OutboxPollIntervalSeconds:  1,
				FullRebuildIntervalSeconds: 0,
				DbFallbackEnabled:          true,
			},
		},
	}

	account := &service.Account{
		Name:        "outbox-replay-" + time.Now().Format("150405.000000"),
		Platform:    service.PlatformOpenAI,
		Type:        service.AccountTypeAPIKey,
		Status:      service.StatusActive,
		Schedulable: true,
		Concurrency: 3,
		Priority:    1,
		Credentials: map[string]any{},
		Extra:       map[string]any{},
	}
	require.NoError(t, accountRepo.Create(ctx, account))
	require.NoError(t, cache.SetAccount(ctx, account))

	svc := service.NewSchedulerSnapshotService(cache, outboxRepo, accountRepo, nil, cfg)
	svc.Start()
	t.Cleanup(svc.Stop)

	require.NoError(t, accountRepo.UpdateLastUsed(ctx, account.ID))
	updated, err := accountRepo.GetByID(ctx, account.ID)
	require.NoError(t, err)
	require.NotNil(t, updated.LastUsedAt)
	expectedUnix := updated.LastUsedAt.Unix()

	require.Eventually(t, func() bool {
		cached, err := cache.GetAccount(ctx, account.ID)
		if err != nil || cached == nil || cached.LastUsedAt == nil {
			return false
		}
		return cached.LastUsedAt.Unix() == expectedUnix
	}, 5*time.Second, 100*time.Millisecond)
}

type groupManagementSettings struct{ service.SettingRepository }

func (groupManagementSettings) GetMultiple(context.Context, []string) (map[string]string, error) {
	return map[string]string{customize.Key("admin-efficiency"): "true"}, nil
}

// Two gateway instances share only the backing database and Redis. Leave the
// outbox worker stopped and disable the reader's DB fallback: the first request
// after saving must see the new snapshot, even with an old session binding.
func TestOpenAIGroupSelectionAfterAdminCommit(t *testing.T) {
	const model = "gpt-6.2-astra"
	ctx := t.Context()
	rdb, client := testRedis(t), testEntClient(t)
	groups := NewAdminGroupRepository(client, integrationDB)
	stamp := time.Now().Format("150405.000000")
	newGroup := func(name string) int64 {
		return mustCreateGroup(t, client, &service.Group{
			Name: name + stamp, Platform: service.PlatformOpenAI, RateMultiplier: 0.35,
		}).ID
	}
	pro, pro2 := newGroup("pro-"), newGroup("pro2-")
	newMember := func(name, supported string, priority int) int64 {
		a := mustCreateAccount(t, client, &service.Account{
			Name: name + stamp, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey,
			Priority: priority, Credentials: map[string]any{"model_mapping": map[string]any{supported: supported}},
		})
		for _, group := range []int64{pro, pro2} {
			mustBindAccountToGroup(t, client, a.ID, group, priority)
		}
		return a.ID
	}
	first, second := newMember("first-", model, 1), newMember("second-", model, 2)
	other := newMember("other-", "different", 3)
	cfg := &config.Config{RunMode: config.RunModeStandard}
	cfg.Gateway.Scheduling.DbFallbackEnabled = true
	writerCache := NewSchedulerCache(rdb)
	repo := newAccountRepositoryWithSQL(client, integrationDB, writerCache)
	snapshot := service.NewSchedulerSnapshotService(writerCache, nil, repo, groups, cfg)
	gateway := func(cfg *config.Config, snapshot *service.SchedulerSnapshotService) *service.OpenAIGatewayService {
		return service.NewOpenAIGatewayService(repo, nil, nil, nil, nil, nil, NewGatewayCache(rdb), cfg,
			snapshot, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	}
	admin := service.NewAdminService(cfg, nil, groups, repo, nil, nil, nil, nil, nil, nil, nil, nil, nil,
		client, service.NewSettingService(groupManagementSettings{}, cfg), nil, nil, nil, gateway(cfg, snapshot), nil, nil, nil, nil, nil, nil)
	readerConfig := *cfg
	readerConfig.Gateway.Scheduling.DbFallbackEnabled = false
	readerCache := NewSchedulerCache(rdb)
	reader := gateway(&readerConfig, service.NewSchedulerSnapshotService(readerCache, nil, repo, groups, &readerConfig))
	for _, id := range []int64{pro, pro2} {
		accounts, _, err := snapshot.ListSchedulableAccounts(ctx, &id, service.PlatformOpenAI, false)
		require.NoError(t, err)
		require.Len(t, accounts, 3)
	}
	assertSelection := func(groupID, want int64, exclude ...int64) {
		t.Helper()
		excluded := make(map[int64]struct{}, len(exclude))
		for _, id := range exclude {
			excluded[id] = struct{}{}
		}
		selection, _, err := reader.SelectAccountWithSchedulerForCapability(ctx, &groupID, "", "existing-session", model, excluded,
			service.OpenAIUpstreamTransportAny, service.OpenAIEndpointCapabilityResponses, false, false, true)
		require.NoError(t, err)
		require.True(t, selection.Acquired)
		defer selection.ReleaseFunc()
		require.Equal(t, want, selection.Account.ID)
		require.Contains(t, selection.Account.GroupIDs, groupID)
	}
	assertSelection(pro, first)
	assertSelection(pro2, first)
	bucket := service.SchedulerBucket{GroupID: pro, Platform: service.PlatformOpenAI, Mode: service.SchedulerModeSingle}
	old, err := readerCache.CaptureBucketWriteToken(ctx, bucket)
	require.NoError(t, err)
	for _, commit := range []bool{false, true} {
		tx := testEntTx(t)
		_, err = admin.SetAccountSchedulable(dbent.NewTxContext(ctx, tx), first, false)
		require.NoError(t, err)
		assertSelection(pro, first)
		if commit {
			require.NoError(t, tx.Commit())
		} else {
			require.NoError(t, tx.Rollback())
			assertSelection(pro, first)
		}
	}
	require.ErrorIs(t, readerCache.SetSnapshot(ctx, bucket, old, nil), service.ErrSchedulerBucketWriteFenced)
	assertSelection(pro, second)
	assertSelection(pro2, second)

	_, err = admin.SetAccountSchedulable(ctx, first, true)
	require.NoError(t, err)
	assertSelection(pro, first, second)
	assertSelection(pro2, first, second)
	_, err = admin.SetAccountSchedulable(ctx, second, false)
	require.NoError(t, err)
	assertSelection(pro, first)
	enabled := true
	_, err = admin.BulkUpdateAccounts(ctx, &service.BulkUpdateAccountsInput{AccountIDs: []int64{second}, Schedulable: &enabled})
	require.NoError(t, err)
	assertSelection(pro, second, first)
	assertSelection(pro2, second, first)
	require.NoError(t, reader.BindStickySession(ctx, &pro, "existing-session", first))
	_, err = admin.UpdateGroupAccounts(ctx, pro, []int64{second, other})
	require.NoError(t, err)
	assertSelection(pro, second)
	require.NoError(t, reader.BindStickySession(ctx, &pro2, "existing-session", first))
	assertSelection(pro2, first)

	_, err = admin.UpdateAccount(ctx, first, &service.UpdateAccountInput{GroupIDs: &[]int64{}})
	require.NoError(t, err)
	assertSelection(pro2, second)
	_, err = admin.UpdateAccount(ctx, first, &service.UpdateAccountInput{GroupIDs: &[]int64{pro}})
	require.NoError(t, err)
	assertSelection(pro, first, second)
	require.NoError(t, reader.BindStickySession(ctx, &pro, "existing-session", second))
	_, err = admin.UpdateAccount(ctx, second, &service.UpdateAccountInput{Status: service.StatusDisabled})
	require.NoError(t, err)
	assertSelection(pro, first)

	// A restarted instance can inherit an older but nonempty bucket. A stale
	// entry with a different model must not hide the healthy database member.
	unsupported, err := repo.GetByID(ctx, other)
	require.NoError(t, err)
	token, err := writerCache.CaptureBucketWriteToken(ctx, bucket)
	require.NoError(t, err)
	require.NoError(t, writerCache.SetSnapshot(ctx, bucket, token, []service.Account{*unsupported}))
	reader = gateway(cfg, service.NewSchedulerSnapshotService(NewSchedulerCache(rdb), nil, repo, groups, cfg))
	require.NoError(t, reader.BindStickySession(ctx, &pro, "existing-session", second))
	assertSelection(pro, first)
	repaired, hit, err := readerCache.GetSnapshot(ctx, bucket)
	require.NoError(t, err)
	require.True(t, hit)
	require.Len(t, repaired, 2)
}
