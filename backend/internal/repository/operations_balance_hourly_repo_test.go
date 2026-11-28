package repository

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestListHourlyBalanceObservationsBucketsByBusinessHour(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	loc, err := time.LoadLocation("Asia/Shanghai")
	require.NoError(t, err)
	start := time.Date(2026, 11, 28, 0, 0, 0, 0, loc)
	end := start.Add(5 * time.Hour)
	capturedAt := start.Add(59*time.Minute + 59*time.Second)

	mock.ExpectQuery(regexp.QuoteMeta(`date_trunc('hour', captured_at AT TIME ZONE $3)`)).
		WithArgs(start, end, "Asia/Shanghai").
		WillReturnRows(sqlmock.NewRows([]string{"hour", "total_balance", "total_subscription_remaining", "captured_at"}).
			AddRow("2026-11-28 00:00", 100.5, 12.25, capturedAt))

	points, err := NewUserBalanceSnapshotRepository(db).ListHourlyBalanceObservations(context.Background(), start, end)
	require.NoError(t, err)
	require.Len(t, points, 1)
	require.Equal(t, "2026-11-28 00:00", points[0].ObservedOn)
	require.Equal(t, "sample", points[0].Source)
	require.Equal(t, 100.5, *points[0].TotalBalance)
	require.Equal(t, 12.25, *points[0].TotalSubscriptionRemaining)
	require.True(t, points[0].AsOf.Equal(capturedAt))
	require.NoError(t, mock.ExpectationsWereMet())
}
