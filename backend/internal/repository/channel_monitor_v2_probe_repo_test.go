package repository

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestChannelMonitorV2ProbeRepoConfigRoundTripAndConflict(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := NewChannelMonitorV2ProbeRepository(db)
	now := time.Now().UTC()

	mock.ExpectQuery(regexp.QuoteMeta(`FROM channel_monitor_v2_probe_config WHERE id = 1`)).
		WillReturnRows(sqlmock.NewRows([]string{"version", "enabled", "interval_minutes", "probe_user_id", "mark_results", "targets", "updated_at", "updated_by"}).
			AddRow(3, true, 10, int64(42), false, []byte(`[{"group_id":1,"model":"gpt-4o"}]`), now, nil))
	cfg, err := repo.GetConfig(context.Background())
	require.NoError(t, err)
	require.Equal(t, 3, cfg.Version)
	require.Equal(t, int64(42), *cfg.ProbeUserID)
	require.False(t, cfg.MarkResults)
	require.Equal(t, []service.ChannelMonitorV2ProbeTarget{{GroupID: 1, Model: "gpt-4o"}}, cfg.Targets)

	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO channel_monitor_v2_probe_config (id) VALUES (1) ON CONFLICT (id) DO NOTHING`)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(regexp.QuoteMeta(`WHERE id = 1 AND version = $6`)).
		WithArgs(true, 10, int64(42), []byte(`[{"group_id":1,"model":"gpt-4o"}]`), nil, 2, false).
		WillReturnResult(sqlmock.NewResult(0, 0))
	_, err = repo.UpdateConfig(context.Background(), *cfg, 2)
	require.ErrorIs(t, err, service.ErrChannelMonitorV2ProbeConfigConflict)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestChannelMonitorV2ProbeRepoTrafficCheckExcludesProbeAccount(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := NewChannelMonitorV2ProbeRepository(db)
	since := time.Now().Add(-5 * time.Minute)

	mock.ExpectQuery(`(?s)FROM usage_logs.*user_id <> \$3.*FROM ops_error_logs.*is_count_tokens = FALSE`).
		WithArgs(int64(7), since, int64(42), "gpt-4o").
		WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	busy, err := repo.HasRealTraffic(context.Background(), 7, "gpt-4o", since, 42)
	require.NoError(t, err)
	require.True(t, busy)
	require.NoError(t, mock.ExpectationsWereMet())
}

func probeAggRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"bucket", "platform", "group_id", "group_name", "model", "outcome",
		"count", "ttft_sum", "ttft_count", "dur_sum", "dur_count", "last_at", "last_category"})
}

func TestChannelMonitorV2ProbeRepoOverlayMatrixMergesBucketsAndAddsRows(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := NewChannelMonitorV2ProbeRepository(db)

	end := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	filter := service.ChannelMonitorV2Filter{Range: "90m", Start: end.Add(-90 * time.Minute), End: end, Bucket: 5 * time.Minute,
		RestrictGroups: true, AllowedGroupIDs: []int64{1, 2}}
	cfg := service.ChannelMonitorV2Config{Platforms: []service.ChannelMonitorV2PlatformConfig{{Platform: "openai", Enabled: true}},
		HealthThresholds: service.DefaultChannelMonitorV2HealthThresholds()}
	t1 := end.Add(-10 * time.Minute)
	t2 := end.Add(-5 * time.Minute)
	groupOne := int64(1)
	matrix := &service.ChannelMonitorV2Matrix{
		GroupBy: service.ChannelMonitorV2GroupByPlatformGroupModel,
		Items: []service.ChannelMonitorV2MatrixRow{{
			Platform: "openai", GroupID: &groupOne, GroupName: "Alpha", Model: "gpt-4o",
			Buckets: []service.ChannelMonitorV2TrendPoint{{BucketStart: t1}},
		}},
	}

	mock.ExpectQuery(`(?s)FROM channel_monitor_v2_probe_results p.*p\.platform = ANY\(\$4\).*p\.group_id = ANY\(\$5\)`).
		WithArgs("300 seconds", filter.Start, filter.End, pq.Array([]string{"openai"}), pq.Array([]int64{1, 2})).
		WillReturnRows(probeAggRows().
			AddRow(t1, "openai", int64(1), "Alpha", "gpt-4o", "ok", int64(1), int64(400), int64(1), int64(900), int64(1), t1, "").
			AddRow(t2, "openai", int64(1), "Alpha", "gpt-4o", "fail", int64(1), int64(0), int64(0), int64(60000), int64(1), t2, "timeout").
			AddRow(t2, "openai", int64(2), "Beta", "gpt-4o-mini", "setup", int64(1), int64(0), int64(0), int64(0), int64(0), t2, "quota_or_balance"))

	require.NoError(t, repo.OverlayMatrix(context.Background(), filter, cfg, matrix, false))
	require.NoError(t, mock.ExpectationsWereMet())

	// The setup-only row (Beta) is admin information and is not added for users.
	require.Len(t, matrix.Items, 1)
	row := matrix.Items[0]
	require.NotNil(t, row.Probe)
	require.Equal(t, int64(2), row.Probe.Count)
	require.Equal(t, "warning", row.Probe.Status)
	require.Len(t, row.Buckets, 2)
	require.Equal(t, "healthy", row.Buckets[0].Probe.Status)
	require.True(t, row.Buckets[1].BucketStart.Equal(t2))
	require.Equal(t, "critical", row.Buckets[1].Probe.Status)
	require.Equal(t, "timeout", row.Buckets[1].Probe.LastCategory)
}

func TestChannelMonitorV2ProbeRepoOverlayMatrixAdminSeesSetupRows(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := NewChannelMonitorV2ProbeRepository(db)

	end := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	filter := service.ChannelMonitorV2Filter{Range: "90m", Start: end.Add(-90 * time.Minute), End: end, Bucket: 5 * time.Minute}
	cfg := service.ChannelMonitorV2Config{Platforms: []service.ChannelMonitorV2PlatformConfig{{Platform: "openai", Enabled: true}}}
	matrix := &service.ChannelMonitorV2Matrix{GroupBy: service.ChannelMonitorV2GroupByPlatformGroup}
	t2 := end.Add(-5 * time.Minute)

	mock.ExpectQuery(`FROM channel_monitor_v2_probe_results p`).
		WillReturnRows(probeAggRows().
			AddRow(t2, "openai", int64(2), "Beta", "gpt-4o-mini", "setup", int64(1), int64(0), int64(0), int64(0), int64(0), t2, "quota_or_balance"))
	require.NoError(t, repo.OverlayMatrix(context.Background(), filter, cfg, matrix, true))
	require.Len(t, matrix.Items, 1)
	require.Equal(t, "Beta", matrix.Items[0].GroupName)
	require.Equal(t, int64(1), matrix.Items[0].Probe.Setup)
	require.Equal(t, "unknown", matrix.Items[0].Probe.Status)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestChannelMonitorV2ProbeRepoOverlaySkipsEmptyRestrictedScope(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := NewChannelMonitorV2ProbeRepository(db)
	filter := service.ChannelMonitorV2Filter{RestrictGroups: true, Bucket: time.Hour}
	snap := &service.ChannelMonitorV2Snapshot{}
	require.NoError(t, repo.OverlaySnapshot(context.Background(), filter, service.ChannelMonitorV2Config{}, snap, false))
	require.Nil(t, snap.Probe)
	require.NoError(t, mock.ExpectationsWereMet())
}
