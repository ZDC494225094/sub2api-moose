package service

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// The gateway owns the scheduler instance used by requests. Admin writes use
// that same instance after commit. The durable outbox remains the retry path.
type openAIPoolRefresher interface {
	refreshOpenAIPools(context.Context, []int64) error
}

func (s *adminServiceImpl) refreshOpenAIPoolsAfterCommit(ctx context.Context, groupIDs []int64) {
	refresher, ok := s.runtimeBlocker.(openAIPoolRefresher)
	if !ok {
		return
	}
	AfterAccountCommit(ctx, func(committed context.Context) {
		refreshCtx, cancel := context.WithTimeout(context.WithoutCancel(committed), 5*time.Second)
		defer cancel()
		if err := refresher.refreshOpenAIPools(refreshCtx, groupIDs); err != nil {
			slog.Warn("openai.group_snapshot_update_failed", "error", err)
		}
	})
}

// An empty membership belongs to bucket zero. A move into or out of a group
// can change it as well as the named groups.
func appendOpenAIPoolIDs(dst []int64, groupIDs []int64) []int64 {
	if len(groupIDs) == 0 {
		return append(dst, 0)
	}
	return append(dst, groupIDs...)
}

// Advancing the epoch fences startup, outbox and cache-miss loads that began
// before this change. A retired group stays retired. Until the new version is
// active, other readers can keep using the previous snapshot with DB rechecks.
type schedulerBucketWriteAdvancer interface {
	AdvanceBucketWriteToken(context.Context, SchedulerBucket) (SchedulerBucketWriteToken, error)
}

func (s *OpenAIGatewayService) refreshOpenAIPools(ctx context.Context, groupIDs []int64) error {
	if s == nil || s.schedulerSnapshot == nil || s.schedulerSnapshot.cache == nil {
		return nil
	}
	snapshot := s.schedulerSnapshot
	if snapshot.cfg.UsesSharedSimpleModePool() {
		groupIDs = []int64{0}
	}
	buckets := snapshot.bucketsForPlatform(PlatformOpenAI, groupIDs, make(map[batchSeenKey]struct{}))
	capture := snapshot.cache.CaptureBucketWriteToken
	if advancer, ok := snapshot.cache.(schedulerBucketWriteAdvancer); ok {
		capture = advancer.AdvanceBucketWriteToken
	}
	tasks := make([]schedulerBucketWriteTask, 0, len(buckets))
	for _, bucket := range buckets {
		token, err := capture(ctx, bucket)
		if errors.Is(err, ErrSchedulerBucketRetired) {
			continue
		}
		if err != nil {
			return err
		}
		tasks = append(tasks, schedulerBucketWriteTask{bucket: bucket, token: token})
	}
	queries := newSchedulerAccountQueryCache(tasks)
	for _, task := range tasks {
		// An old worker may still hold the rebuild lock. The newer writer
		// token allows publication without waiting for that worker.
		accounts, err := snapshot.loadAccountsForRebuild(ctx, task.bucket, queries)
		if err != nil {
			return err
		}
		err = snapshot.setRebuildSnapshot(ctx, task, accounts, queries)
		queries.release(task.bucket)
		if err != nil && !errors.Is(err, ErrSchedulerBucketWriteFenced) && !errors.Is(err, ErrSchedulerBucketRetired) {
			return err
		}
	}
	return nil
}
