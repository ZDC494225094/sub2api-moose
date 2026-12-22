package service

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

const recoveryModel = "gpt-6.2-astra"

func recoveryAccount(id int64) Account {
	return Account{
		ID: id, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive,
		Schedulable: true, Concurrency: 2, GroupIDs: []int64{81, 82},
	}
}

func recoveryGateway(t *testing.T, mode string, accounts ...Account) *OpenAIGatewayService {
	t.Helper()
	t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
	cfg := &config.Config{RunMode: config.RunModeStandard}
	cfg.Gateway.Scheduling.LoadBatchEnabled = mode != "priority"
	cfg.Gateway.Scheduling.DbFallbackEnabled = true
	advanced := "false"
	if mode == "advanced" {
		advanced = "true"
	}
	return &OpenAIGatewayService{
		cfg:                cfg,
		accountRepo:        schedulerGroupAwareOpenAIAccountRepo{schedulerTestOpenAIAccountRepo{accounts: accounts}},
		cache:              &schedulerTestGatewayCache{},
		rateLimitService:   newOpenAIAdvancedSchedulerRateLimitService(advanced),
		concurrencyService: NewConcurrencyService(schedulerTestConcurrencyCache{}),
	}
}

func coolRecoveryModel(svc *OpenAIGatewayService, accounts ...Account) {
	for i := range accounts {
		for range 2 {
			svc.recordOpenAIAccountModelTransientFailure(&accounts[i], recoveryModel, time.Now())
		}
	}
}

func selectRecoveryAccount(ctx context.Context, svc *OpenAIGatewayService, groupID int64, session string, excluded map[int64]struct{}) (*AccountSelectionResult, error) {
	selection, _, err := svc.SelectAccountWithSchedulerForCapability(ctx, &groupID, "", session, recoveryModel, excluded,
		OpenAIUpstreamTransportAny, OpenAIEndpointCapabilityResponses, false, false, true)
	return selection, err
}

func TestOpenAIGroupRecoveryOnlyProbesTransientFailuresAfterHealthyCandidates(t *testing.T) {
	for _, mode := range []string{"legacy", "advanced", "priority"} {
		t.Run(mode, func(t *testing.T) {
			first, second := recoveryAccount(1), recoveryAccount(2)
			svc := recoveryGateway(t, mode, first, second)
			ctx := t.Context()
			group := int64(81)
			require.NoError(t, svc.BindStickySession(ctx, &group, "sticky", first.ID))
			coolRecoveryModel(svc, first)
			selection, err := selectRecoveryAccount(ctx, svc, group, "sticky", nil)
			require.NoError(t, err)
			require.Equal(t, second.ID, selection.Account.ID)
			selection.ReleaseFunc()

			coolRecoveryModel(svc, second)
			probe, err := selectRecoveryAccount(ctx, svc, group, "new", nil)
			require.NoError(t, err, "both accounts have only a process-local model cooldown")
			require.True(t, probe.Acquired)
			require.True(t, svc.isOpenAIAccountModelRuntimeBlocked(probe.Account, recoveryModel))
			other := first
			if probe.Account.ID == first.ID {
				other = second
			}
			excluded := map[int64]struct{}{other.ID: {}}
			duplicate, err := selectRecoveryAccount(ctx, svc, 82, "other-group", excluded)
			require.ErrorIs(t, err, ErrNoAvailableAccounts)
			require.ErrorContains(t, err, "model_probe=limited")
			require.Nil(t, duplicate, "changing groups must not multiply probes for an account and model")
			probe.ReleaseFunc()
			svc.ReportOpenAIAccountScheduleResult(probe.Account, recoveryModel, true, nil)
			require.False(t, svc.isOpenAIAccountModelRuntimeBlocked(probe.Account, recoveryModel))
			require.True(t, svc.isOpenAIAccountModelRuntimeBlocked(&other, recoveryModel))
			ordinary, err := selectRecoveryAccount(ctx, svc, group, "new", nil)
			require.NoError(t, err)
			require.Equal(t, probe.Account.ID, ordinary.Account.ID)
			ordinary.ReleaseFunc()
		})
	}
}

func TestOpenAIGroupRecoveryRejectsHardBlocks(t *testing.T) {
	for _, mode := range []string{"legacy", "advanced", "priority"} {
		t.Run(mode, func(t *testing.T) {
			until := time.Now().Add(time.Hour)
			members := make([]Account, 10)
			for i := range members {
				members[i] = recoveryAccount(int64(i + 1))
			}
			members[0].Schedulable = false
			members[1].Status = StatusDisabled
			members[2].GroupIDs = []int64{82}
			members[3].RateLimitResetAt = &until
			members[4].OverloadUntil = &until
			members[5].TempUnschedulableUntil = &until
			members[6].Extra = modelRateLimitExtra(recoveryModel, until.Format(time.RFC3339), upstreamModelNotFoundReason)
			members[7].Credentials = map[string]any{"model_mapping": map[string]any{"other": "other"}}
			members[8].Type = AccountTypeOAuth
			excluded := map[int64]struct{}{members[9].ID: {}}
			svc := recoveryGateway(t, mode, members...)
			coolRecoveryModel(svc, members...)
			selection, err := selectRecoveryAccount(t.Context(), svc, 81, "", excluded)
			require.ErrorIs(t, err, ErrNoAvailableAccounts)
			require.NotContains(t, err.Error(), "model_probe=limited", "no eligible account reached the probe limiter")
			require.Nil(t, selection)
		})
	}
}

func TestOpenAIGroupRecoveryObservesProGroupProfitThreshold(t *testing.T) {
	for _, mode := range []string{"legacy", "advanced", "priority"} {
		t.Run(mode, func(t *testing.T) {
			group := profitControlTestGroup(81, 0.1, 0)
			group.RateMultiplier = 0.35
			ctx := profitControlTestCtx(group)
			first, second := recoveryAccount(1), recoveryAccount(2)
			profitControlTestAccountWithRate(&first, 0.4)
			profitControlTestAccountWithRate(&second, 0.3)
			svc := recoveryGateway(t, mode, first, second)
			coolRecoveryModel(svc, first, second)
			selection, err := selectRecoveryAccount(ctx, svc, group.ID, "", map[int64]struct{}{second.ID: {}})
			require.ErrorIs(t, err, ErrNoAvailableAccounts)
			require.ErrorContains(t, err, "profit_threshold")
			require.Nil(t, selection)
			selection, err = selectRecoveryAccount(ctx, svc, group.ID, "", nil)
			require.NoError(t, err)
			defer selection.ReleaseFunc()
			require.True(t, selection.ProfitGateActive())
			require.Equal(t, second.ID, selection.Account.ID)
		})
	}
}

func TestOpenAIGroupRecoveryHealthyWaitPlanPrecedesProbe(t *testing.T) {
	for _, mode := range []string{"legacy", "advanced", "priority"} {
		t.Run(mode, func(t *testing.T) {
			first, second := recoveryAccount(1), recoveryAccount(2)
			svc := recoveryGateway(t, mode, first, second)
			svc.concurrencyService = NewConcurrencyService(schedulerTestConcurrencyCache{acquireResults: map[int64]bool{second.ID: false}})
			coolRecoveryModel(svc, first)
			wait, err := selectRecoveryAccount(t.Context(), svc, 81, "", nil)
			require.NoError(t, err)
			require.NotNil(t, wait.WaitPlan)
			require.Equal(t, second.ID, wait.WaitPlan.AccountID)
			coolRecoveryModel(svc, second)
			busy, err := selectRecoveryAccount(t.Context(), svc, 81, "", map[int64]struct{}{first.ID: {}})
			require.Nil(t, busy)
			require.ErrorIs(t, err, ErrNoAvailableAccounts)
			require.ErrorContains(t, err, "model_probe=slot_busy")
		})
	}
}

func TestOpenAIGroupRecoverySkipsBusyProbeCandidates(t *testing.T) {
	for _, mode := range []string{"legacy", "advanced", "priority"} {
		t.Run(mode, func(t *testing.T) {
			first, second, third := recoveryAccount(1), recoveryAccount(2), recoveryAccount(3)
			first.Priority, second.Priority, third.Priority = 1, 2, 3
			svc := recoveryGateway(t, mode, first, second, third)
			svc.cfg.Gateway.OpenAIWS.LBTopK = 1
			svc.cfg.Gateway.OpenAIWS.SchedulerScoreWeights.Priority = 1
			svc.concurrencyService = NewConcurrencyService(schedulerTestConcurrencyCache{
				acquireResults: map[int64]bool{first.ID: false, second.ID: false},
			})
			coolRecoveryModel(svc, first, second, third)
			selection, err := selectRecoveryAccount(t.Context(), svc, 81, "", nil)
			require.NoError(t, err)
			require.True(t, selection.Acquired)
			defer selection.ReleaseFunc()
			require.Equal(t, third.ID, selection.Account.ID)
		})
	}
}

func TestOpenAIGroupRecoveryMappedUpstreamFailureAndSuccess(t *testing.T) {
	const upstreamModel = "provider-astra"
	member := recoveryAccount(1)
	member.Credentials = map[string]any{"model_mapping": map[string]any{recoveryModel: upstreamModel, "another": "different"}}
	svc := recoveryGateway(t, "legacy", member)
	svc.rateLimitService = NewRateLimitService(transientCooldownAccountRepo{}, nil, svc.cfg, nil, nil)
	for range 2 {
		disabled := svc.handleOpenAIAccountUpstreamError(t.Context(), &member, http.StatusBadGateway, nil, []byte(`{"error":{"message":"temporary upstream failure"}}`), upstreamModel)
		require.False(t, disabled)
	}
	require.True(t, svc.isOpenAIAccountModelRuntimeBlocked(&member, recoveryModel))
	require.False(t, svc.isOpenAIAccountModelRuntimeBlocked(&member, "another"))
	probe, err := selectRecoveryAccount(t.Context(), svc, 81, "new", nil)
	require.NoError(t, err)
	require.Empty(t, svc.cache.(*schedulerTestGatewayCache).sessionBindings, "a probe should not establish a sticky target before success")
	probe.ReleaseFunc()
	svc.ReportOpenAIAccountScheduleResult(probe.Account, upstreamModel, true, nil)
	require.False(t, svc.isOpenAIAccountModelRuntimeBlocked(&member, recoveryModel))
	ordinary, err := selectRecoveryAccount(t.Context(), svc, 81, "new", nil)
	require.NoError(t, err)
	ordinary.ReleaseFunc()
	require.NotEmpty(t, svc.cache.(*schedulerTestGatewayCache).sessionBindings)
}

func TestOpenAIGroupRecoveryConcurrentClaimsShareCooldownAcrossGroups(t *testing.T) {
	for _, mode := range []string{"legacy", "advanced", "priority"} {
		t.Run(mode, func(t *testing.T) {
			first, second := recoveryAccount(1), recoveryAccount(2)
			svc := recoveryGateway(t, mode, first, second)
			coolRecoveryModel(svc, first, second)
			const requests = 24
			var jobs sync.WaitGroup
			winners := make(chan *AccountSelectionResult, requests)
			for i := range requests {
				jobs.Go(func() {
					selection, err := selectRecoveryAccount(t.Context(), svc, int64(81+i%2), "", nil)
					if err == nil {
						winners <- selection
					} else if !errors.Is(err, ErrNoAvailableAccounts) {
						t.Errorf("unexpected error: %v", err)
					}
				})
			}
			jobs.Wait()
			close(winners)
			var ids []int64
			for winner := range winners {
				ids = append(ids, winner.Account.ID)
				winner.ReleaseFunc()
			}
			require.ElementsMatch(t, []int64{first.ID, second.ID}, ids)
			selection, err := selectRecoveryAccount(t.Context(), svc, 81, "", nil)
			require.ErrorIs(t, err, ErrNoAvailableAccounts)
			require.Nil(t, selection)
		})
	}
}

func TestOpenAIGroupRecoveryDoesNotExtendCooldownOnFailedProbe(t *testing.T) {
	state := newOpenAIAccountModelTransientState(2)
	now := time.Now()
	state.recordFailure(1, recoveryModel, now)
	block := state.recordFailure(1, recoveryModel, now)
	release, allowed := state.tryProbe(1, recoveryModel, now, true)
	require.True(t, allowed)
	require.NotNil(t, release)
	_, allowed = state.tryProbe(1, recoveryModel, now.Add(openAIModelTransientProbeInterval), true)
	require.False(t, allowed, "still in flight")
	failed := state.recordFailure(1, recoveryModel, now.Add(6*time.Second))
	require.Equal(t, block.BlockUntil, failed.BlockUntil)
	release()
	release, allowed = state.tryProbe(1, recoveryModel, now.Add(7*time.Second), true)
	require.True(t, allowed)
	release()
	require.False(t, state.isBlocked(1, recoveryModel, block.BlockUntil))
}

// Redis can retain a nonempty membership list across gateway restarts. Model
// cooldowns, in contrast, belong to the current gateway process.
type recoverySnapshotCache struct {
	openAISnapshotCacheStub
	bucket    SchedulerBucket
	published int
	writeErr  error
}

func (c *recoverySnapshotCache) CaptureBucketWriteToken(_ context.Context, bucket SchedulerBucket) (SchedulerBucketWriteToken, error) {
	return SchedulerBucketWriteToken{Bucket: bucket, Epoch: 1}, nil
}

func (c *recoverySnapshotCache) SetSnapshot(_ context.Context, bucket SchedulerBucket, _ SchedulerBucketWriteToken, accounts []Account) error {
	if c.writeErr != nil {
		return c.writeErr
	}
	c.bucket = bucket
	c.published++
	c.snapshotAccounts = nil
	for i := range accounts {
		account := accounts[i]
		c.snapshotAccounts = append(c.snapshotAccounts, &account)
		c.accountsByID[account.ID] = &account
	}
	return nil
}

type recoveryGroupEditOnAcquire struct {
	schedulerTestConcurrencyCache
	commit func()
}

func (c recoveryGroupEditOnAcquire) AcquireAccountSlot(ctx context.Context, id int64, maxConcurrency int, requestID string) (bool, error) {
	if id == 1 {
		c.commit()
	}
	return c.schedulerTestConcurrencyCache.AcquireAccountSlot(ctx, id, maxConcurrency, requestID)
}

func TestOpenAIGroupRecoveryEditDuringSlotAcquisition(t *testing.T) {
	for _, mode := range []string{"legacy", "priority", "advanced"} {
		for _, change := range []string{"disabled", "removed", "removed_during_probe", "disabled_after_refresh"} {
			t.Run(mode+"/"+change, func(t *testing.T) {
				first, second := recoveryAccount(1), recoveryAccount(2)
				first.Priority, second.Priority = 1, 2
				cache := &recoverySnapshotCache{openAISnapshotCacheStub: openAISnapshotCacheStub{
					snapshotAccounts: []*Account{&first, &second}, accountsByID: map[int64]*Account{1: &first, 2: &second},
				}}
				svc := recoveryGateway(t, mode, first, second)
				svc.cfg.Gateway.OpenAIWS.SchedulerScoreWeights.Priority = 1
				svc.cfg.Gateway.OpenAIWS.LBTopK = 1
				svc.schedulerSnapshot = NewSchedulerSnapshotService(cache, nil, svc.accountRepo, nil, svc.cfg)
				group := int64(81)
				switch change {
				case "removed_during_probe":
					coolRecoveryModel(svc, first, second)
				case "disabled_after_refresh":
					unsupported := recoveryAccount(3)
					unsupported.Credentials = map[string]any{"model_mapping": map[string]any{"other": "other"}}
					cache.snapshotAccounts = []*Account{&unsupported}
				default:
					require.NoError(t, svc.BindStickySession(t.Context(), &group, "existing", first.ID))
				}
				var acquired, released []int64
				svc.concurrencyService = NewConcurrencyService(recoveryGroupEditOnAcquire{
					schedulerTestConcurrencyCache: schedulerTestConcurrencyCache{acquiredIDs: &acquired, releasedIDs: &released},
					commit: func() {
						changed := first
						if change == "removed" || change == "removed_during_probe" {
							changed.GroupIDs = []int64{82}
						} else {
							changed.Schedulable = false
						}
						cache.accountsByID[first.ID] = &changed
						// A real DB read returns a separate value per query.
						svc.accountRepo = schedulerGroupAwareOpenAIAccountRepo{schedulerTestOpenAIAccountRepo{accounts: []Account{changed, second}}}
						svc.schedulerSnapshot.accountRepo = svc.accountRepo
					},
				})
				selection, err := selectRecoveryAccount(t.Context(), svc, group, "existing", nil)
				require.NoError(t, err)
				require.Equal(t, second.ID, selection.Account.ID)
				require.Contains(t, released, first.ID)
				require.NotContains(t, released, second.ID)
				selection.ReleaseFunc()
				require.ElementsMatch(t, acquired, released, "release every rejected slot, including a fresh load retry")
			})
		}
	}
}

func TestOpenAIGroupRecoveryRefreshesNonemptySnapshotBeforeProbing(t *testing.T) {
	for _, mode := range []string{"legacy", "advanced", "priority"} {
		for _, state := range []string{"both_cooling", "disabled", "removed", "re_enabled", "write_failed"} {
			t.Run(mode+"/"+state, func(t *testing.T) {
				group := int64(81)
				first, second, healthy := recoveryAccount(1), recoveryAccount(2), recoveryAccount(3)
				latest := first
				cache := &recoverySnapshotCache{openAISnapshotCacheStub: openAISnapshotCacheStub{
					snapshotAccounts: []*Account{&first, &second}, accountsByID: map[int64]*Account{1: &first, 2: &second},
				}}
				switch state {
				case "disabled":
					latest.Schedulable = false
				case "removed":
					latest.GroupIDs = []int64{82}
				case "re_enabled", "write_failed":
					stale := healthy
					stale.Schedulable = false
					cache.accountsByID[healthy.ID] = &stale
					if state == "write_failed" {
						cache.writeErr = errors.New("redis unavailable for publish")
					}
				}
				svc := recoveryGateway(t, mode, latest, second, healthy)
				svc.schedulerSnapshot = NewSchedulerSnapshotService(cache, nil, svc.accountRepo, nil, svc.cfg)
				coolRecoveryModel(svc, second)
				if state != "disabled" && state != "removed" {
					coolRecoveryModel(svc, first)
				}
				require.NoError(t, svc.BindStickySession(t.Context(), &group, "old", first.ID))
				selection, err := selectRecoveryAccount(t.Context(), svc, group, "old", nil)
				require.NoError(t, err)
				require.Equal(t, healthy.ID, selection.Account.ID)
				require.True(t, selection.Account.IsSchedulable())
				require.True(t, selection.Acquired)
				selection.ReleaseFunc()
				if cache.writeErr == nil {
					require.Equal(t, 1, cache.published)
					require.Equal(t, SchedulerBucket{GroupID: group, Platform: PlatformOpenAI, Mode: SchedulerModeSingle}, cache.bucket)
				}
			})
		}
	}
}
