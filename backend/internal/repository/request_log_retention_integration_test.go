//go:build integration

package repository

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/stretchr/testify/require"
)

// Bind the statistics view to the test's own usage_logs, including in tests
// which replace the production table with a partitioned one.
func setupUsageRetentionFixture(t *testing.T, tx *sql.Tx, partitioned bool) {
	t.Helper()
	ddl := `CREATE TEMP TABLE usage_logs (LIKE public.usage_logs INCLUDING DEFAULTS)`
	if partitioned {
		ddl += ` PARTITION BY RANGE (created_at)`
	}
	_, err := tx.Exec(ddl + `;
		ALTER TABLE usage_logs ALTER COLUMN user_id SET DEFAULT 1,
			ALTER COLUMN account_id SET DEFAULT 1, ALTER COLUMN api_key_id SET DEFAULT 1,
			ALTER COLUMN model SET DEFAULT 'test';
		CREATE TEMP TABLE playground_request_links (LIKE public.playground_request_links INCLUDING DEFAULTS);
		SET LOCAL search_path TO pg_temp, public;
	`)
	require.NoError(t, err)
	migration, err := migrations.FS.ReadFile("262_usage_retention_rollups.sql")
	require.NoError(t, err)
	_, err = tx.Exec(string(migration))
	require.NoError(t, err)
}

func TestRequestLogRetention_PartitionBoundaryKeepsRecentRows(t *testing.T) {
	ctx := context.Background()
	tx := testTx(t)
	setupUsageRetentionFixture(t, tx, true)
	_, err := tx.ExecContext(ctx, `
		CREATE TEMP TABLE retention_july PARTITION OF usage_logs FOR VALUES FROM ('2026-07-01') TO ('2026-08-01');
		CREATE TEMP TABLE retention_august PARTITION OF usage_logs FOR VALUES FROM ('2026-08-01') TO ('2026-09-01');
		INSERT INTO usage_logs (id, created_at) VALUES
			(1, '2026-07-17 23:59:59+00'),
			(2, '2026-07-18 00:00:00+00'),
			(3, '2026-08-01 00:00:00+00');
	`)
	require.NoError(t, err)
	var collidingCTIDs bool
	require.NoError(t, tx.QueryRowContext(ctx, `SELECT a.ctid = b.ctid FROM usage_logs a, usage_logs b WHERE a.id = 1 AND b.id = 3`).Scan(&collidingCTIDs))
	require.True(t, collidingCTIDs, "fixture must exercise identical row locations in different partitions")
	repo := newDashboardAggregationRepositoryWithSQL(tx)
	cutoff := time.Date(2026, 7, 18, 0, 0, 0, 0, time.UTC)
	for range 2 {
		require.NoError(t, repo.cleanupUsageLogsBatches(ctx, cutoff))
		rows, err := tx.QueryContext(ctx, `SELECT id FROM usage_logs ORDER BY id`)
		require.NoError(t, err)
		var ids []int64
		for rows.Next() {
			var id int64
			require.NoError(t, rows.Scan(&id))
			ids = append(ids, id)
		}
		require.NoError(t, rows.Err())
		require.NoError(t, rows.Close())
		require.Equal(t, []int64{2, 3}, ids)
		var requests int64
		require.NoError(t, tx.QueryRow(`SELECT SUM(request_count) FROM usage_retention_rollups`).Scan(&requests))
		require.Equal(t, int64(1), requests)
	}
}

func TestRequestLogRetention_PreservesUserAndOperationsStats(t *testing.T) {
	ctx := context.Background()
	tx := testTx(t)
	setupUsageRetentionFixture(t, tx, false)
	_, err := tx.Exec(`
		CREATE TEMP TABLE users (LIKE public.users INCLUDING DEFAULTS);
		CREATE TEMP TABLE groups (LIKE public.groups INCLUDING DEFAULTS);
		CREATE TEMP TABLE accounts (LIKE public.accounts INCLUDING DEFAULTS);
		CREATE TEMP TABLE api_keys (LIKE public.api_keys INCLUDING DEFAULTS);
		CREATE TEMP TABLE payment_orders (LIKE public.payment_orders INCLUDING DEFAULTS);
		CREATE TEMP TABLE user_subscriptions (LIKE public.user_subscriptions INCLUDING DEFAULTS);
		INSERT INTO users (id,email,password_hash,created_at) VALUES (1,'a@example.test','','2026-04-01'),(2,'b@example.test','','2026-04-01');
		INSERT INTO groups (id, name, platform) VALUES (11, 'test', 'composite');
		INSERT INTO accounts (id, name, platform, type) VALUES (1, 'account', 'openai', 'apikey');
		INSERT INTO api_keys (id,user_id,name,key) VALUES (1,1,'a','a'),(2,2,'b','b');
		INSERT INTO usage_logs (id, user_id, api_key_id, group_id, created_at, input_tokens, output_tokens,
			cache_creation_tokens, cache_read_tokens, total_cost, actual_cost, account_stats_cost, account_rate_multiplier, duration_ms, request_id)
		VALUES (1,1,1,11,'2026-04-01 08:01+00',1,2,3,4,8,2,5,0.5,100,'old-a'),
		       (2,1,1,11,'2026-04-01 08:02+00',1,2,3,4,6,4,NULL,2,NULL,'old-b'),
		       (3,1,1,11,'2026-04-01 08:03+00',0,0,0,0,4,0,0,2,200,'free'),
		       (4,2,2,11,'2026-04-01 08:04+00',0,0,0,0,0,0,NULL,NULL,NULL,'placeholder'),
		       (5,1,1,11,'2026-04-02 00:00+00',4,5,6,7,1,1,NULL,NULL,600,'recent');
		INSERT INTO playground_request_links (trace_id,user_id,source,usage_request_id)
		VALUES (1,1,'playground','old-a'), (1,1,'playground','old-b');
	`)
	require.NoError(t, err)
	start := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	cutoff := start.AddDate(0, 0, 1)
	end := cutoff.AddDate(0, 0, 1)
	usage := newUsageLogRepositoryWithSQL(nil, tx)
	users := newUserRepositoryWithSQL(nil, tx)
	operations := &operationsRepository{sql: tx}
	reports := service.NewOperationsService(operations)
	agg := newDashboardAggregationRepositoryWithSQL(tx)
	checkReports := func() {
		t.Helper()
		user, err := usage.GetUserDashboardStats(ctx, 1)
		require.NoError(t, err)
		require.Equal(t, int64(4), user.TotalRequests)
		require.Equal(t, int64(42), user.TotalTokens)
		require.Equal(t, 7.0, user.TotalActualCost)
		require.Equal(t, 300.0, user.AverageDurationMs)
		require.Zero(t, user.TodayRequests)
		require.Len(t, user.ByPlatform, 1)
		require.Equal(t, int64(3), user.ByPlatform[0].TotalRequests)
		key, err := usage.GetAPIKeyDashboardStats(ctx, 1)
		require.NoError(t, err)
		require.Equal(t, user.TotalRequests, key.TotalRequests)
		require.Equal(t, user.TotalTokens, key.TotalTokens)
		require.Equal(t, user.TotalActualCost, key.TotalActualCost)
		latest, err := users.GetLatestUsedAtByUserID(ctx, 1)
		require.NoError(t, err)
		require.NotNil(t, latest)
		require.True(t, latest.Equal(cutoff))
		totals, err := usage.GetUserStatsAggregated(ctx, 1, start, end)
		require.NoError(t, err)
		require.Equal(t, user.TotalRequests, totals.TotalRequests)
		require.Equal(t, 225.0, totals.AverageDurationMs) // This report treats missing durations as zero.
		stats, err := usage.GetStatsWithFilters(ctx, usagestats.UsageLogFilters{UserID: 1, StartTime: &start, EndTime: &cutoff})
		require.NoError(t, err)
		require.Equal(t, int64(3), stats.TotalRequests)
		require.Equal(t, 14.5, *stats.TotalAccountCost)
		require.Equal(t, 150.0, stats.AverageDurationMs)
		linked, err := usage.GetStatsWithFilters(ctx, usagestats.UsageLogFilters{UserID: 1, RequestSource: usagestats.RequestSourcePlayground})
		require.NoError(t, err)
		require.Equal(t, int64(2), linked.TotalRequests)
		batch, err := usage.GetBatchUserUsageStats(ctx, []int64{1}, start, end)
		require.NoError(t, err)
		require.Equal(t, user.TotalActualCost, batch[1].TotalActualCost)
		ranking, err := usage.GetUserSpendingRanking(ctx, start, end, 1)
		require.NoError(t, err)
		require.Len(t, ranking.Ranking, 1)
		require.Equal(t, int64(5), ranking.TotalRequests)
		require.Equal(t, user.TotalRequests, ranking.Ranking[0].Requests)
		require.Equal(t, user.TotalActualCost, ranking.Ranking[0].ActualCost)
		trend, err := usage.GetUserUsageTrendByUserID(ctx, 1, start, end, "day")
		require.NoError(t, err)
		require.Len(t, trend, 2)
		require.Equal(t, int64(3), trend[0].Requests)
		require.Equal(t, int64(1), trend[1].Requests)
		models, err := usage.GetUserModelStats(ctx, 1, start, end)
		require.NoError(t, err)
		require.Len(t, models, 1)
		require.Equal(t, user.TotalRequests, models[0].Requests)
		finance, err := reports.GetOperationsFinance(ctx, start, end)
		require.NoError(t, err)
		require.Equal(t, int64(5), finance.Summary.Requests)
		require.Equal(t, 7.0, finance.Summary.Consumption)
		require.Equal(t, 15.5, finance.Summary.Cost)
		require.Equal(t, -8.5, finance.Summary.Profit)
		customers, err := reports.GetOperationsCustomers(ctx, service.OperationsCustomerFilter{
			Start: start, End: cutoff, ChurnDays: 7, Segment: "active", Page: 1, PageSize: 10,
		})
		require.NoError(t, err)
		require.Equal(t, int64(1), customers.Summary.Active)
		require.Len(t, customers.Items, 1)
		require.Equal(t, 6.0, customers.Items[0].Consumption)
		require.NotNil(t, customers.Items[0].LastUsedAt)
		require.True(t, customers.Items[0].LastUsedAt.Equal(start.Add(8*time.Hour+3*time.Minute)))
		churned, err := reports.GetOperationsCustomers(ctx, service.OperationsCustomerFilter{
			Start: start, End: end.AddDate(0, 0, 7), ChurnDays: 7, Segment: "churned", Page: 1, PageSize: 10,
		})
		require.NoError(t, err)
		require.Equal(t, int64(1), churned.Summary.Churned)
		require.Len(t, churned.Items, 1)
		require.Equal(t, user.TotalActualCost, churned.Items[0].Consumption)
		funnel, err := operations.GetOperationsFunnel(ctx, start, cutoff)
		require.NoError(t, err)
		require.Equal(t, int64(1), funnel.ActiveUsers)
		require.Equal(t, int64(1), funnel.AllActiveUsers)
		people, total, err := operations.ListOperationsUserDetails(ctx, service.OperationsUserDetailFilter{
			Segment: "active", StartTime: start, EndTime: cutoff, Pagination: pagination.DefaultPagination(),
		})
		require.NoError(t, err)
		require.Equal(t, int64(1), total)
		require.Len(t, people, 1)
		require.Equal(t, int64(2), people[0].PeriodRequests)
		require.Equal(t, 6.0, people[0].PeriodUsageCost)
	}
	checkReports()
	for range 2 {
		require.NoError(t, agg.cleanupUsageLogsBatches(ctx, cutoff))
		checkReports()
	}
	var remaining, archived int
	require.NoError(t, tx.QueryRow(`SELECT (SELECT COUNT(*) FROM usage_logs), (SELECT COUNT(*) FROM usage_retention_rollups)`).Scan(&remaining, &archived))
	require.Equal(t, 1, remaining)
	require.Equal(t, 3, archived)
	items, total, err := reports.ListOperationsUsage(ctx, service.OperationsUsageFilter{
		OperationsRecordPage: service.OperationsRecordPage{Start: start, End: end, Pagination: pagination.DefaultPagination()},
	})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, items, 1)
	require.Equal(t, "recent", items[0].RequestID)

	// A second retention window expires the last detail. Source links can
	// also age out independently, without changing the archived breakdown.
	require.NoError(t, agg.cleanupUsageLogsBatches(ctx, end))
	_, err = tx.Exec(`DELETE FROM playground_request_links`)
	require.NoError(t, err)
	checkReports()
	details, _, err := usage.ListByUserAndTimeRange(ctx, 1, start, end)
	require.NoError(t, err)
	require.Empty(t, details)
	_, err = usage.GetByID(ctx, 5)
	require.ErrorIs(t, err, service.ErrUsageLogNotFound)
}

func TestRequestLogRetention_ArchiveFailureRollsBackAndRetryCountsAllBatches(t *testing.T) {
	ctx := context.Background()
	tx := testTx(t)
	setupUsageRetentionFixture(t, tx, true)
	cutoff := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	const count = usageLogsCleanupBatchSize + 1
	_, err := tx.Exec(`CREATE TEMP TABLE usage_logs_202606 PARTITION OF usage_logs FOR VALUES FROM ('2026-06-01') TO ('2026-07-01')`)
	require.NoError(t, err)
	_, err = tx.Exec(`INSERT INTO usage_logs (id, created_at, actual_cost)
		SELECT n, '2026-06-28 01:00:00+00', 0.0000000001 FROM generate_series(1, $1) n`, count)
	require.NoError(t, err)
	agg := newDashboardAggregationRepositoryWithSQL(tx)
	// The entire month is expired, but too large to archive in a single transaction.
	require.NoError(t, agg.dropUsageLogsPartitions(ctx, cutoff))
	_, err = tx.Exec(`ALTER TABLE usage_retention_daily ADD CONSTRAINT fail_archive CHECK (total_requests = 0);
		SAVEPOINT before_cleanup`)
	require.NoError(t, err)
	require.ErrorContains(t, agg.cleanupUsageLogsBatches(ctx, cutoff), "fail_archive")
	_, err = tx.Exec(`ROLLBACK TO SAVEPOINT before_cleanup;
		ALTER TABLE usage_retention_daily DROP CONSTRAINT fail_archive`)
	require.NoError(t, err)
	var remaining, saved int
	require.NoError(t, tx.QueryRow(`SELECT (SELECT COUNT(*) FROM usage_logs), (SELECT COUNT(*) FROM usage_retention_rollups)`).Scan(&remaining, &saved))
	require.Equal(t, count, remaining)
	require.Zero(t, saved)
	require.NoError(t, agg.cleanupUsageLogsBatches(ctx, cutoff))
	require.NoError(t, agg.dropUsageLogsPartitions(ctx, cutoff))
	var dropped bool
	require.NoError(t, tx.QueryRow(`SELECT to_regclass('pg_temp.usage_logs_202606') IS NULL`).Scan(&dropped))
	require.True(t, dropped)
	var total, costUnits int
	require.NoError(t, tx.QueryRow(`SELECT (SELECT COUNT(*) FROM usage_logs),
		(SELECT SUM(request_count) FROM usage_retention_rollups), total_requests,
		(actual_cost * 10000000000)::bigint FROM usage_retention_daily`).Scan(&remaining, &saved, &total, &costUnits))
	require.Zero(t, remaining)
	require.Equal(t, count, saved)
	require.Equal(t, count, total)
	require.Equal(t, count, costUnits)
}

func TestRequestLogRetention_DropsOnlyFullyArchivedPartitions(t *testing.T) {
	ctx := context.Background()
	useGroupUsageRepositoryTestTimezone(t, "UTC")
	schema := createGroupUsageRollupTriggerTestSchema(t, ctx, true)
	db := openGroupUsageRollupSchemaDB(t, schema, "UTC")
	execGroupUsageRollupSQL(t, ctx, db, `
		CREATE TABLE usage_logs_202605 PARTITION OF usage_logs FOR VALUES FROM ('2026-05-01') TO ('2026-06-01');
		CREATE TABLE usage_logs_202606 PARTITION OF usage_logs FOR VALUES FROM ('2026-06-01') TO ('2026-07-01 05:00+00');
		INSERT INTO groups (id) VALUES (10);
		INSERT INTO users (id) VALUES (1);
		INSERT INTO usage_logs (id, user_id, group_id, actual_cost, created_at) VALUES
			(1,1,10,2,'2026-05-01 01:00+00'), (2,1,10,3,'2026-06-30 23:59+00'),
			(3,1,10,4,'2026-07-01 00:00+00');
	`)
	cutoff := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	agg := newDashboardAggregationRepositoryWithSQL(db)
	agg.clock = func() time.Time { return cutoff.AddDate(0, 0, 1) }
	for range 2 {
		require.NoError(t, agg.CleanupUsageLogs(ctx, cutoff))
		var dropped bool
		var requests int
		require.NoError(t, db.QueryRow(`SELECT to_regclass('usage_logs_202605') IS NULL,
			(SELECT COUNT(*) FROM usage_logs_202606 WHERE id = 3)`).Scan(&dropped, &requests))
		require.True(t, dropped)
		require.Equal(t, 1, requests)
		stats, err := newUsageLogRepositoryWithSQL(nil, db).GetUserStatsAggregated(ctx, 1, cutoff.AddDate(0, -2, 0), agg.now())
		require.NoError(t, err)
		require.Equal(t, int64(3), stats.TotalRequests)
		require.Equal(t, 9.0, stats.TotalActualCost)
		require.Equal(t, [3]float64{9, 0, 4}, groupUsageSummaryByGroup(t, ctx, db, agg.now())[10])
	}
}

func TestRequestLogRetention_ConcurrentCleanupAndTimezoneChange(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	useGroupUsageRepositoryTestTimezone(t, "Asia/Shanghai")
	schema := createGroupUsageRollupTriggerTestSchema(t, ctx, false)
	db := openGroupUsageRollupSchemaDB(t, schema, "Asia/Shanghai")
	execGroupUsageRollupSQL(t, ctx, db, `
		INSERT INTO users (id) VALUES (1);
		INSERT INTO groups (id) VALUES (10);
		INSERT INTO usage_logs (id, user_id, group_id, created_at, actual_cost) VALUES
			(1, 1, 10, '2026-07-01 23:59:58+08', 2), (2, 1, 10, '2026-07-01 23:59:59+08', 3),
			(3, 1, 10, '2026-07-02 00:00:00+08', 7);
	`)
	cutoff := time.Date(2026, 7, 1, 16, 0, 0, 0, time.UTC)
	repo := newDashboardAggregationRepositoryWithSQL(db)
	repo.clock = func() time.Time { return cutoff.AddDate(0, 0, 2) }
	require.NoError(t, repo.SyncGroupUsageRollups(ctx, repo.now()))
	require.NoError(t, expireGroupUsageRollupsBefore(ctx, db, cutoff))
	// Hold the first worker's transaction open so the other worker encounters
	// the same rows. Readers still see the original totals until commit.
	first, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = first.Rollback() }()
	require.NoError(t, newDashboardAggregationRepositoryWithSQL(first).cleanupUsageLogsBatches(ctx, cutoff))
	result := make(chan error, 1)
	go func() { result <- repo.cleanupUsageLogsBatches(ctx, cutoff) }()
	waitForBlockedGroupUsageRollupStatement(t, ctx, "WITH victims AS")
	require.Equal(t, 12.0, groupUsageSummaryByGroup(t, ctx, db, repo.now())[10][0])
	require.NoError(t, first.Commit())
	require.NoError(t, <-result)
	var requests int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT SUM(request_count) FROM usage_retention_rollups`).Scan(&requests))
	require.Equal(t, 2, requests)
	require.Equal(t, 12.0, groupUsageSummaryByGroup(t, ctx, db, repo.now())[10][0])
	useGroupUsageRepositoryTestTimezone(t, "UTC")
	require.Equal(t, 12.0, groupUsageSummaryByGroup(t, ctx, db, repo.now())[10][0])
	require.NoError(t, repo.SyncGroupUsageRollups(ctx, repo.now()))
	require.Equal(t, 12.0, groupUsageSummaryByGroup(t, ctx, db, repo.now())[10][0])
}

func TestRequestLogRetention_DashboardRebuildAndCacheExpiry(t *testing.T) {
	ctx := context.Background()
	useGroupUsageRepositoryTestTimezone(t, "UTC")
	tx := testTx(t)
	setupUsageRetentionFixture(t, tx, false)
	_, err := tx.Exec(`
		CREATE TEMP TABLE usage_dashboard_hourly (LIKE public.usage_dashboard_hourly INCLUDING ALL);
		CREATE TEMP TABLE usage_dashboard_daily (LIKE public.usage_dashboard_daily INCLUDING ALL);
		CREATE TEMP TABLE usage_dashboard_hourly_users (LIKE public.usage_dashboard_hourly_users INCLUDING ALL);
		CREATE TEMP TABLE usage_dashboard_daily_users (LIKE public.usage_dashboard_daily_users INCLUDING ALL);
		INSERT INTO usage_logs (id, created_at, group_id, actual_cost, input_tokens, duration_ms) VALUES
			(1, '2026-07-01 23:52+00', 12, 1, 2, 10), (2, '2026-07-01 23:57+00', 12, 2, 4, 20),
			(3, '2026-07-02 00:00+00', NULL, 3, 6, 30);
	`)
	require.NoError(t, err)
	start := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	cutoff := start.AddDate(0, 0, 1)
	end := cutoff.AddDate(0, 0, 1)
	usage := newUsageLogRepositoryWithSQL(nil, tx)
	agg := newDashboardAggregationRepositoryWithSQL(tx)
	checkTrend := func(secondDay int64) {
		t.Helper()
		for _, granularity := range []string{"day", "hour"} {
			points, err := usage.GetUsageTrendWithUsageFilters(ctx, start, end, granularity, UsageLogFilters{})
			require.NoError(t, err)
			require.Len(t, points, 2, granularity)
			require.Equal(t, int64(2), points[0].Requests)
			require.Equal(t, secondDay, points[1].Requests)
		}
	}
	checkDashboard := func(secondDay int64) {
		t.Helper()
		var stats DashboardStats
		require.NoError(t, usage.fillDashboardUsageStatsAggregated(ctx, &stats, cutoff, cutoff))
		require.Equal(t, 2+secondDay, stats.TotalRequests)
		require.Equal(t, 6+6*secondDay, stats.TotalTokens)
		require.Equal(t, float64(3+3*secondDay), stats.TotalActualCost)
		require.Equal(t, float64(30+30*secondDay)/float64(2+secondDay), stats.AverageDurationMs)
		checkTrend(secondDay)
	}
	require.NoError(t, agg.cleanupUsageLogsBatches(ctx, cutoff))
	checkTrend(1) // The scheduled dashboard aggregator can be disabled.
	require.NoError(t, agg.RecomputeRange(ctx, start, end))
	checkDashboard(1)
	require.NoError(t, agg.CleanupAggregates(ctx, cutoff, cutoff))
	checkDashboard(1)
	require.NoError(t, agg.RecomputeRange(ctx, start, end))
	// A late request makes the second cached day incomplete. It must still
	// count after cleanup, with either stale or missing dashboard buckets.
	_, err = tx.Exec(`INSERT INTO usage_logs (id, created_at, actual_cost, input_tokens, duration_ms)
		VALUES (4, '2026-07-02 00:10+00', 3, 6, 30)`)
	require.NoError(t, err)
	require.NoError(t, agg.cleanupUsageLogsBatches(ctx, end))
	checkDashboard(2)
	_, err = tx.Exec(`DELETE FROM usage_dashboard_hourly WHERE bucket_start >= '2026-07-02';
		DELETE FROM usage_dashboard_daily WHERE bucket_date >= '2026-07-02'`)
	require.NoError(t, err)
	checkDashboard(2)
}
