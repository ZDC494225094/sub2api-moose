package wiring

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/customize/modules/botnotify"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

type botMatrixRepo struct {
	service.ChannelMonitorV2Repository
	filters []service.ChannelMonitorV2Filter
	rows    func(service.ChannelMonitorV2Filter) []service.ChannelMonitorV2MatrixRow
	t       *testing.T
}

func (r *botMatrixRepo) GetConfig(context.Context) (*service.ChannelMonitorV2Config, error) {
	return &service.ChannelMonitorV2Config{Enabled: true}, nil
}

func (r *botMatrixRepo) GetMatrix(_ context.Context, f service.ChannelMonitorV2Filter, _ service.ChannelMonitorV2Config, by service.ChannelMonitorV2GroupBy, admin bool) (*service.ChannelMonitorV2Matrix, error) {
	r.filters = append(r.filters, f)
	require.False(r.t, admin)
	require.True(r.t, f.RestrictGroups)
	require.Equal(r.t, service.ChannelMonitorV2GroupByPlatformGroup, by)
	return &service.ChannelMonitorV2Matrix{Items: r.rows(f)}, nil
}

func matrixGroup(f service.ChannelMonitorV2Filter, id int64, name string, requests int64, rate float64, scores ...float64) service.ChannelMonitorV2MatrixRow {
	total := service.ChannelMonitorV2Metric{RequestCount: requests}
	if requests > 0 {
		total.SuccessRate, total.ErrorRate = rate, 1-rate
	}
	row := service.ChannelMonitorV2MatrixRow{
		Platform: "openai", GroupID: &id, GroupName: name,
		Metrics: total, Health: service.ChannelMonitorV2HealthFor(total),
	}
	for i, score := range scores {
		// With error rate as the only sampled signal this produces the
		// requested score, including the real coarse "critical" for a 40.
		metrics := service.ChannelMonitorV2Metric{RequestCount: 1}
		if !math.IsNaN(score) {
			metrics.RequestCount = 100
			metrics.ErrorRate = (1 - score/100) * service.DefaultChannelMonitorV2HealthThresholds().CriticalErrorRate
		}
		row.Buckets = append(row.Buckets, service.ChannelMonitorV2TrendPoint{
			BucketStart: f.End.Add(-time.Duration(len(scores)-i) * f.Bucket),
			Metrics:     metrics,
			Health:      service.ChannelMonitorV2HealthFor(metrics),
		})
	}
	return row
}

func passiveBotFixture(t *testing.T, ids string, rows func(service.ChannelMonitorV2Filter) []service.ChannelMonitorV2MatrixRow) (botData, *botMatrixRepo) {
	t.Helper()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, mock.ExpectationsWereMet())
		_ = db.Close()
	})
	mock.ExpectQuery("SELECT ARRAY.*is_exclusive = false").WillReturnRows(sqlmock.NewRows([]string{"ids"}).AddRow(ids))
	repo := &botMatrixRepo{t: t, rows: rows}
	data := botData{db: db, passive: service.NewChannelMonitorV2Service(repo), runtime: func(context.Context) (service.ChannelMonitorRuntime, error) {
		return service.ChannelMonitorRuntime{Enabled: true, Mode: service.ChannelMonitorModeV2}, nil
	}}
	return data, repo
}

func TestBotPassiveStatusReportsRawNinetyMinuteMatrix(t *testing.T) {
	data, repo := passiveBotFixture(t, "{3,4,5,6,7}", func(f service.ChannelMonitorV2Filter) []service.ChannelMonitorV2MatrixRow {
		require.Equal(t, 5*time.Minute, f.Bucket)
		return []service.ChannelMonitorV2MatrixRow{
			matrixGroup(f, 3, "活跃组", 10000, 0.9952, 100, 70, 60, 50, 60, 60, 50, 40, 40, 40),
			matrixGroup(f, 4, "低流量组", 1600, 0.875, 70, math.NaN(), 70),
			matrixGroup(f, 5, "无流量组", 0, 0),
			matrixGroup(f, 6, "全部失败组", service.DefaultChannelMonitorV2HealthThresholds().MinimumSample, 0, math.NaN()),
			// Eighteen buckets: only the latest ten are drawn.
			matrixGroup(f, 7, "满窗口组", 5000, 1, 0, 0, 0, 0, 0, 0, 0, 0, 100, 100, 100, 100, 100, 100, 100, 100, 100, 100),
		}
	})
	now := time.Date(2026, 3, 7, 9, 5, 0, 0, time.FixedZone("CST", 8*3600))
	output, err := botnotify.Render(context.Background(), data, "{channel_status}\n---\n{channel_status_abnormal}", now)
	require.NoError(t, err)
	require.Len(t, repo.filters, 1)
	recent := repo.filters[0]
	require.Equal(t, 90*time.Minute, recent.End.Sub(recent.Start))
	require.Empty(t, recent.GroupIDs)
	require.Equal(t, []int64{3, 4, 5, 6, 7}, []int64(recent.AllowedGroupIDs))
	title := "【03月07日 09:05】分组状态"
	empty := strings.Repeat("⬜", botnotify.StatusBarSlots)
	sparse := "低流量组\n" + strings.Repeat("⬜", 7) + "🟩⬜🟩\n近90分钟成功率 87.50%"
	allFailed := "全部失败组\n" + empty + "\n近90分钟成功率 0.00%"
	require.Equal(t, strings.Join([]string{
		title,
		"活跃组\n🟩🟩🟨🟨🟨🟨🟨🟧🟧🟧\n近90分钟成功率 99.52%",
		sparse,
		"无流量组\n" + empty + "\n近90分钟成功率 -",
		allFailed,
		"满窗口组\n" + strings.Repeat("🟩", botnotify.StatusBarSlots) + "\n近90分钟成功率 100.00%",
	}, "\n\n")+"\n---\n"+strings.Join([]string{title, sparse, allFailed}, "\n\n"), output)
}

func TestBotGroupStatusToolReportsRawNinetyMinuteRate(t *testing.T) {
	data, repo := passiveBotFixture(t, "{8,9}", func(f service.ChannelMonitorV2Filter) []service.ChannelMonitorV2MatrixRow {
		return []service.ChannelMonitorV2MatrixRow{
			matrixGroup(f, 8, "同名组", 1, 1, math.NaN()),
			matrixGroup(f, 9, "其他组", 0, 0),
		}
	})
	tools := &botAITools{data: data}
	require.Equal(t, "同名组｜近90分钟成功率 100.00%", tools.groupStatus(t.Context(), "同名"))
	require.Len(t, repo.filters, 1)
}

func TestBotChannelModeReadFailureAndDisabledMonitor(t *testing.T) {
	failure := errors.New("read settings failed")
	data := botData{runtime: func(context.Context) (service.ChannelMonitorRuntime, error) {
		return service.ChannelMonitorRuntime{}, failure
	}}
	_, err := data.Channels(context.Background())
	require.ErrorIs(t, err, failure)
	data.runtime = func(context.Context) (service.ChannelMonitorRuntime, error) {
		return service.ChannelMonitorRuntime{}, nil
	}
	output, err := botnotify.Render(context.Background(), data, "日报\n{channel_status}", time.Now())
	require.NoError(t, err)
	require.Equal(t, "日报\n渠道监控已关闭", output)
}

func TestPassiveTimelineAlignsLatestTenWebsiteBuckets(t *testing.T) {
	const width = 5 * time.Minute
	end := time.Date(2026, 11, 27, 14, 20, 0, 0, time.FixedZone("CST", 8*3600))
	bucket := func(at time.Time, score float64) service.ChannelMonitorV2TrendPoint {
		return service.ChannelMonitorV2TrendPoint{BucketStart: at.UTC(), Health: service.ChannelMonitorV2Health{Score: &score}}
	}
	probed := service.ChannelMonitorV2TrendPoint{
		BucketStart: end.UTC(),
		Probe:       &service.ChannelMonitorV2ProbeSummary{Count: 2, Success: 2, Status: "healthy"},
	}
	metrics := passiveTimeline([]service.ChannelMonitorV2TrendPoint{
		bucket(end.Add(-width), 40),
		bucket(end.Add(-11*width), 25),
		bucket(end.Add(-10*width), 0),
		bucket(end.Add(-time.Minute), 90),
		probed,
		{BucketStart: end.Add(-2 * width).UTC(), Probe: &service.ChannelMonitorV2ProbeSummary{Count: 1, Failure: 1, Status: "critical"}},
	}, end, width)
	require.Equal(t, 0.0, *metrics.Scores[0])
	require.Equal(t, 40.0, *metrics.Scores[botnotify.StatusBarSlots-1])
	require.Equal(t, "critical", metrics.ProbeStatus[botnotify.StatusBarSlots-2])
	// A probe landing on the bucket at the exclusive end belongs to no slot.
	require.Empty(t, metrics.ProbeStatus[botnotify.StatusBarSlots-1])
}

func TestBotPassiveStatusPaintsProbeOnlyBuckets(t *testing.T) {
	data, _ := passiveBotFixture(t, "{3}", func(f service.ChannelMonitorV2Filter) []service.ChannelMonitorV2MatrixRow {
		row := matrixGroup(f, 3, "探测组", 0, 0)
		// Passive aggregation has not caught up with the newest buckets yet;
		// only active probes reported there.
		row.Buckets = []service.ChannelMonitorV2TrendPoint{
			{BucketStart: f.End.Add(-2 * f.Bucket), Probe: &service.ChannelMonitorV2ProbeSummary{Count: 3, Failure: 3, Status: "critical"}},
			{BucketStart: f.End.Add(-f.Bucket), Probe: &service.ChannelMonitorV2ProbeSummary{Count: 3, Success: 3, Status: "healthy"}},
		}
		row.Probe = &service.ChannelMonitorV2ProbeSummary{Count: 6, Success: 3, Failure: 3, Status: "warning"}
		return []service.ChannelMonitorV2MatrixRow{row}
	})
	channels, err := data.Channels(context.Background())
	require.NoError(t, err)
	require.Contains(t, botnotify.ChannelStatus(channels, false, time.Now()),
		"\n探测组\n"+strings.Repeat("⬜", botnotify.StatusBarSlots-2)+"🟥🟩\n近90分钟成功率 -")
	// Without scorable traffic the group's state comes from its probes, so an
	// abnormal-only report still lists a group whose probes are failing.
	require.Contains(t, botnotify.ChannelStatus(channels, true, time.Now()), "\n探测组\n")
}
