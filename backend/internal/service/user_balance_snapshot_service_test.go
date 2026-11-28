package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type balanceHistoryRepo struct {
	UserBalanceSnapshotRepository
	samples     []BalanceObservation
	hourly      []BalanceObservation
	hourlyRange [2]time.Time
	live        BalanceTotals
	reads       int
}

func (r *balanceHistoryRepo) ListHourlyBalanceObservations(_ context.Context, start, end time.Time) ([]BalanceObservation, error) {
	r.hourlyRange = [2]time.Time{start, end}
	return r.hourly, nil
}

func (r *balanceHistoryRepo) ListBalanceObservations(_ context.Context, start, end time.Time) ([]BalanceObservation, error) {
	var points []BalanceObservation
	for _, p := range r.samples {
		if p.ObservedOn >= start.Format(time.DateOnly) && p.ObservedOn <= end.Format(time.DateOnly) {
			points = append(points, p)
		}
	}
	return points, nil
}

func (r *balanceHistoryRepo) CurrentBalanceTotals(context.Context) (*BalanceTotals, error) {
	r.reads++
	return &r.live, nil
}

func TestBalanceHistoryUsesLastInRangeAndPreservesGaps(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Shanghai")
	require.NoError(t, err)
	date := func(month time.Month, day int) time.Time { return time.Date(2026, month, day, 0, 0, 0, 0, loc) }
	sample := func(day string, balance float64) BalanceObservation {
		return BalanceObservation{ObservedOn: day, Source: "daily", TotalBalance: &balance}
	}
	repo := &balanceHistoryRepo{samples: []BalanceObservation{
		sample("2026-08-28", 99), sample("2026-08-29", 12), sample("2026-08-31", 0),
		sample("2026-09-02", 20), sample("2026-09-07", 31),
	}, live: BalanceTotals{TotalBalance: 35, TotalSubscriptionRemaining: 6, AsOf: date(9, 7).Add(4 * time.Hour).UTC()}}
	svc := NewUserBalanceSnapshotService(repo)
	svc.now = func() time.Time { return repo.live.AsOf }
	start, end := date(8, 29), date(9, 7) // Saturday through the following Monday
	ctx := context.Background()
	days, err := svc.GetHistory(ctx, start, end, "day")
	require.NoError(t, err)
	require.Len(t, days, 10)
	require.Equal(t, "missing", days[1].Source)
	require.Nil(t, days[1].TotalBalance)
	require.Zero(t, *days[2].TotalBalance)
	require.Nil(t, days[2].TotalSubscriptionRemaining)
	require.True(t, days[9].Realtime)
	require.Equal(t, 6.0, *days[9].TotalSubscriptionRemaining)
	require.Equal(t, 35.0, *days[9].TotalBalance)

	weeks, err := svc.GetHistory(ctx, start, end, "week")
	require.NoError(t, err)
	require.Len(t, weeks, 3)
	require.Equal(t, "2026-08-30", weeks[0].EndDate)
	require.Equal(t, "2026-08-29", weeks[0].ObservedOn)
	require.Equal(t, "2026-08-31", weeks[1].StartDate)
	require.Equal(t, "2026-09-06", weeks[1].EndDate)
	require.Equal(t, 20.0, *weeks[1].TotalBalance)
	require.True(t, weeks[2].Realtime)

	reads := repo.reads
	months, err := svc.GetHistory(ctx, start, date(9, 5), "month")
	require.NoError(t, err)
	require.Len(t, months, 2)
	require.Equal(t, "2026-08", months[0].Period)
	require.Zero(t, *months[0].TotalBalance)
	require.Equal(t, 20.0, *months[1].TotalBalance)
	period, err := svc.GetHistory(ctx, start, date(9, 1), "range")
	require.NoError(t, err)
	require.Len(t, period, 1)
	require.Equal(t, "2026-08-31", period[0].ObservedOn)
	require.Zero(t, *period[0].TotalBalance)
	require.False(t, period[0].Realtime)
	require.Equal(t, reads, repo.reads, "a purely historical range must not consult current balances")
}

func TestHourlyBalanceHistoryKeepsGapsAndEndsWithLiveHour(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Shanghai")
	require.NoError(t, err)
	day := time.Date(2026, 11, 28, 0, 0, 0, 0, loc)
	amount := func(v float64) *float64 { return &v }
	at := func(hour, minute int) *time.Time { v := day.Add(time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute); return &v }
	repo := &balanceHistoryRepo{
		hourly: []BalanceObservation{
			{ObservedOn: "2026-11-28 00:00", AsOf: at(0, 59), Source: "sample", TotalBalance: amount(100), TotalSubscriptionRemaining: amount(10)},
			{ObservedOn: "2026-11-28 02:00", AsOf: at(2, 59), Source: "sample", TotalBalance: amount(90), TotalSubscriptionRemaining: amount(8)},
			{ObservedOn: "2026-11-28 03:00", AsOf: at(3, 14), Source: "sample", TotalBalance: amount(85), TotalSubscriptionRemaining: amount(7)},
		},
		live: BalanceTotals{TotalBalance: 80, TotalSubscriptionRemaining: 6, AsOf: at(3, 20).UTC()},
	}
	svc := NewUserBalanceSnapshotService(repo)
	svc.now = func() time.Time { return *at(3, 20) }
	points, err := svc.GetHistory(context.Background(), day, day, "hour")
	require.NoError(t, err)
	require.Len(t, points, 4, "future hours of today are not returned")
	require.Equal(t, []string{"2026-11-28 00:00", "2026-11-28 01:00", "2026-11-28 02:00", "2026-11-28 03:00"},
		[]string{points[0].Period, points[1].Period, points[2].Period, points[3].Period})
	require.Equal(t, 100.0, *points[0].TotalBalance)
	require.Equal(t, "missing", points[1].Source)
	require.Nil(t, points[1].TotalBalance)
	require.False(t, points[2].Realtime)
	require.True(t, points[3].Realtime, "live totals replace the last capture of the current hour")
	require.Equal(t, 80.0, *points[3].TotalBalance)
	require.Equal(t, 6.0, *points[3].TotalSubscriptionRemaining)
	require.Equal(t, "2026-11-28", points[3].StartDate)
	require.True(t, repo.hourlyRange[0].Equal(day))
	require.True(t, repo.hourlyRange[1].Equal(*at(3, 20)))

	reads := repo.reads
	yesterday := day.AddDate(0, 0, -1)
	repo.hourly = nil
	past, err := svc.GetHistory(context.Background(), yesterday.AddDate(0, 0, -6), yesterday, "hour")
	require.NoError(t, err)
	require.Len(t, past, 7*24)
	require.Equal(t, "2026-11-21 00:00", past[0].Period)
	require.Equal(t, "2026-11-27 23:00", past[len(past)-1].Period)
	require.True(t, repo.hourlyRange[1].Equal(day), "a past week reads captures up to the end of its last day")
	require.Equal(t, reads, repo.reads, "a past range must not consult current balances")
}
