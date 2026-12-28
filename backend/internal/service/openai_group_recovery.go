package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"
)

// Recovery always runs the original selector, preserving its group, model,
// transport, eligibility checks, slot limits and request-local exclusions.
type openAIRecoveryPass struct {
	fresh []Account // nil means use the normal snapshot path
	probe *openAIRecoveryProbe
}

type openAIRecoveryProbe struct {
	busy    map[int64]struct{}
	limited atomic.Bool
}

type openAIRecoveryKey struct{}

func openAIRecoveryFromContext(ctx context.Context) openAIRecoveryPass {
	pass, _ := ctx.Value(openAIRecoveryKey{}).(openAIRecoveryPass)
	return pass
}

func (s *OpenAIGatewayService) isOpenAIAccountBlockedForSelection(ctx context.Context, account *Account, model string) bool {
	if !s.isOpenAIAccountRequestRuntimeBlocked(account, model) {
		return false
	}
	probe := openAIRecoveryFromContext(ctx).probe
	if probe == nil || !account.IsOpenAIApiKey() || accountPersistedSchedulingCooldownActive(account) {
		return true
	}
	if _, busy := probe.busy[account.ID]; busy {
		return true
	}
	canonical := canonicalOpenAIAccountSchedulingModel(account, model)
	_, allowed := s.getOpenAIAccountModelTransientState().tryProbe(account.ID, canonical, time.Now(), false)
	if !allowed {
		probe.limited.Store(true)
	}
	return !allowed
}

// A populated Redis bucket can predate a group edit or a restart. Reload the
// configured pool before relaxing any local transient cooldown. A successful
// empty read must be authoritative as well (the last member may have left).
func (s *OpenAIGatewayService) recheckExhaustedOpenAIGroup(ctx context.Context, groupID *int64, platform string, selectionErr error) (context.Context, bool) {
	snapshot := s.schedulerSnapshot
	var unavailable openAINoAvailableSelectionError
	if snapshot == nil || snapshot.cache == nil || ctx.Err() != nil ||
		NormalizeOpenAICompatiblePlatform(platform) != PlatformOpenAI || openAICompositePoolActive(ctx) ||
		(!errors.As(selectionErr, &unavailable) && !errors.Is(selectionErr, ErrNoAvailableCompactAccounts)) {
		return ctx, false
	}
	if snapshot.accountRepo == nil {
		return ctx, unavailable.accountChanged
	}
	bucket := snapshot.bucketFor(groupID, PlatformOpenAI, SchedulerModeSingle)
	fresh, err := snapshot.loadFallbackAccounts(ctx, bucket, false, true)
	if err != nil {
		if ctx.Err() == nil && !errors.Is(err, ErrSchedulerFallbackLimited) && !errors.Is(err, ErrSchedulerCacheNotReady) {
			slog.Warn("openai.group_snapshot_refresh_failed", "group_id", bucket.GroupID, "error", err)
		}
		// The per-account snapshot changed during admission. Even when DB
		// fallback is disabled, one new selection can use the updated cache.
		return ctx, unavailable.accountChanged && ctx.Err() == nil
	}
	if fresh == nil {
		fresh = []Account{}
	}
	return context.WithValue(ctx, openAIRecoveryKey{}, openAIRecoveryPass{fresh: excludeGroupPauses(fresh, groupID)}), true
}

func (s *OpenAIGatewayService) selectWithOpenAIRecovery(
	ctx context.Context, groupID *int64, platform, model string, selectAccount openAIAccountSelectFunc,
) (*AccountSelectionResult, OpenAIAccountScheduleDecision, error) {
	selection, decision, err := selectAccount(ctx)
	if err == nil || NormalizeOpenAICompatiblePlatform(platform) != PlatformOpenAI || ctx.Err() != nil {
		return selection, decision, err
	}
	// The recovery attempt can itself race a second admin edit. The caller
	// has already released the obsolete slot. Retry the same pass just once
	// so the normal DB checks can reject that account and pick another.
	retrySelection := func(passCtx context.Context) (*AccountSelectionResult, OpenAIAccountScheduleDecision, error) {
		result, decision, err := selectAccount(passCtx)
		var changed openAINoAvailableSelectionError
		if errors.As(err, &changed) && changed.accountChanged && passCtx.Err() == nil {
			return selectAccount(passCtx)
		}
		return result, decision, err
	}
	if freshCtx, refreshed := s.recheckExhaustedOpenAIGroup(ctx, groupID, platform, err); refreshed {
		ctx = freshCtx
		originalErr := err
		selection, decision, err = retrySelection(ctx)
		if err == nil && selection != nil && selection.Account != nil && openAIRecoveryFromContext(ctx).fresh != nil {
			slog.Info("openai.group_snapshot_recovered", "group_id", derefGroupID(groupID), "model", model,
				"account_id", selection.Account.ID, "fresh_pool", len(openAIRecoveryFromContext(ctx).fresh), "previous_error", originalErr)
		}
	}
	if err == nil {
		return selection, decision, nil
	}
	if ctx.Err() != nil {
		return nil, decision, ctx.Err()
	}
	// Preserve the existing proxy fallback. An otherwise healthy account
	// behind a quarantined proxy still wins over a cooled model.
	if (errors.Is(err, ErrNoAvailableAccounts) || errors.Is(err, ErrNoAvailableCompactAccounts)) && !openAIProxyStreamQuarantineBypassed(ctx) {
		if blocked := s.getOpenAIProxyStreamCircuit().activeBlockCount(time.Now()); blocked > 0 {
			s.logOpenAIProxyStreamQuarantineFailOpen(model, blocked)
			ctx = withOpenAIProxyStreamQuarantineBypass(ctx)
			selection, decision, err = retrySelection(ctx)
		}
	}
	var unavailable openAINoAvailableSelectionError
	if !errors.As(err, &unavailable) || unavailable.runtimeBlocked == 0 || ctx.Err() != nil {
		return selection, decision, err
	}

	// Only a real slot can own a probe. A busy winner must not prevent a
	// lower-ranked member from being tried. Bound work by the actual number
	// of cooled candidates and the existing scheduler probe limit.
	pass := openAIRecoveryFromContext(ctx)
	pass.probe = &openAIRecoveryProbe{busy: make(map[int64]struct{})}
	probeCtx := context.WithValue(ctx, openAIRecoveryKey{}, pass)
	for range min(unavailable.runtimeBlocked, openAIAccountSelectionProbeLimit) {
		probe, probeDecision, probeErr := retrySelection(probeCtx)
		if errors.As(probeErr, &unavailable) {
			if len(pass.probe.busy) > 0 {
				break
			}
			if pass.probe.limited.Load() {
				return nil, probeDecision, fmt.Errorf("%w, model_probe=limited", probeErr)
			}
		}
		if probeErr != nil || probe == nil || probe.Account == nil {
			return probe, probeDecision, probeErr
		}
		account := probe.Account
		if !probe.Acquired {
			if !s.isOpenAIAccountRequestRuntimeBlocked(account, model) {
				return probe, probeDecision, nil // Recovered during selection. Normal queueing applies.
			}
			pass.probe.busy[account.ID] = struct{}{}
			continue
		}
		canonical := canonicalOpenAIAccountSchedulingModel(account, model)
		release, allowed := s.getOpenAIAccountModelTransientState().tryProbe(account.ID, canonical, time.Now(), true)
		if !allowed {
			if probe.ReleaseFunc != nil {
				probe.ReleaseFunc()
			}
			continue
		}
		if release != nil {
			releaseSlot := probe.ReleaseFunc
			probe.ReleaseFunc = func() {
				release()
				if releaseSlot != nil {
					releaseSlot()
				}
			}
			slog.Info("openai.model_recovery_probe", "group_id", derefGroupID(groupID), "account_id", account.ID, "model", canonical)
		}
		return probe, probeDecision, nil
	}
	if len(pass.probe.busy) > 0 {
		return nil, decision, fmt.Errorf("%w, model_probe=slot_busy", err)
	}
	return nil, decision, fmt.Errorf("%w, model_probe=limited", err)
}
