package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type operationsRecordCapture struct {
	service.OperationsRepository
	usage  service.OperationsUsageFilter
	orders service.OperationsOrderFilter
}

func (repo *operationsRecordCapture) ListOperationsUsage(_ context.Context, filter service.OperationsUsageFilter) ([]service.OperationsUsageRecord, int64, error) {
	repo.usage = filter
	return []service.OperationsUsageRecord{}, 0, nil
}

func (repo *operationsRecordCapture) ListOperationsOrders(_ context.Context, filter service.OperationsOrderFilter) ([]service.OperationsOrderRecord, int64, error) {
	repo.orders = filter
	return []service.OperationsOrderRecord{}, 0, nil
}

func TestOperationsRecordFilters(test *testing.T) {
	repo := &operationsRecordCapture{}
	handler := NewOperationsHandler(service.NewOperationsService(repo), nil, nil)
	router := gin.New()
	router.GET("/usage", handler.ListOperationsUsage)
	router.GET("/orders", handler.ListOperationsOrders)
	dates := "?start_date=2024-02-29&end_date=2024-02-29&timezone=America/New_York"
	for _, sample := range []struct {
		path string
		code int
	}{
		{"/usage" + dates + "&model=billed&user_id=2&account_id=3&page=2", http.StatusOK},
		{"/orders" + dates + "&currency=usd&page_size=200", http.StatusOK},
		{"/usage" + dates + "&account_id=0", http.StatusBadRequest},
		{"/usage" + dates + "&user_id=abc", http.StatusBadRequest},
		{"/orders" + dates + "&currency=US", http.StatusBadRequest},
		{"/orders?start_date=2024-01-01&end_date=2024-04-30", http.StatusBadRequest},
	} {
		result := httptest.NewRecorder()
		router.ServeHTTP(result, httptest.NewRequest(http.MethodGet, sample.path, nil))
		require.Equal(test, sample.code, result.Code, sample.path)
	}
	require.Equal(test, int64(2), repo.usage.UserID)
	require.Equal(test, int64(3), repo.usage.AccountID)
	require.NotNil(test, repo.usage.Model)
	require.Equal(test, "billed", *repo.usage.Model)
	require.Equal(test, 20, repo.usage.Pagination.Offset())
	require.Equal(test, 100, repo.orders.Pagination.Limit())
	require.Equal(test, "USD", repo.orders.Currency)
	require.Equal(test, repo.orders.Start, repo.usage.Start)
	require.Equal(test, operationsReportingLocation().String(), repo.orders.Start.Location().String())
	require.Equal(test, "2024-03-01", repo.orders.End.Format(time.DateOnly))
}

func TestOperationsReportingRangeIgnoresBrowserTimezone(t *testing.T) {
	now := time.Date(2026, 9, 14, 18, 0, 0, 0, time.UTC)
	var expectedStart, expectedEnd time.Time
	for _, browserTZ := range []string{"America/New_York", "Asia/Shanghai", "Pacific/Honolulu"} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/?preset=today&timezone="+browserTZ, nil)
		start, end, err := parseOperationsReportingRange(c, now)
		require.NoError(t, err)
		if expectedStart.IsZero() {
			expectedStart, expectedEnd = start, end
		}
		require.Equal(t, expectedStart, start)
		require.Equal(t, expectedEnd, end)
	}
}

func TestOperationsReportingCustomRangeAndPresets(t *testing.T) {
	now := time.Date(2026, 9, 14, 18, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		query string
		valid bool
		days  int
	}{
		{"preset=7d", true, 7}, {"preset=30d", true, 30}, {"preset=yesterday", true, 1},
		{"start_date=2026-09-01&end_date=2026-09-01", true, 1},
		{"start_date=2026-09-02&end_date=2026-09-01", false, 0},
		{"start_date=2026-01-01&end_date=2026-09-01", false, 0},
		{"start_date=2026-09-01", false, 0}, {"preset=bad", false, 0},
		{"start_date=&end_date=", false, 0}, {"preset=today&end_date=2026-09-01", false, 0},
		{"start_date=2026-01-01&end_date=2026-03-31", true, 90},
		{"start_date=2026-01-01&end_date=2026-04-01", false, 0},
		{"start_date=2026-09-01&end_date=2026-09-17", false, 0},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/?"+test.query, nil)
		start, end, err := parseOperationsReportingRange(c, now)
		if !test.valid {
			require.Error(t, err)
			continue
		}
		require.NoError(t, err)
		require.Equal(t, start.AddDate(0, 0, test.days), end)
	}
}

func TestBalanceHistoryDateSelection(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Shanghai")
	require.NoError(t, err)
	now := time.Date(2026, 1, 5, 3, 0, 0, 0, loc)
	for _, tc := range []struct{ query, start, end, unit string }{
		{"months=3", "2025-11-01", "2026-01-05", "month"},
		{"start_date=2024-02-29&end_date=2026-01-05&granularity=range", "2024-02-29", "2026-01-05", "range"},
		{"months=4", "", "", ""},
		{"months=3&start_date=2025-11-01&end_date=2026-01-05", "", "", ""},
		{"start_date=2025-02-29&end_date=2025-03-01", "", "", ""},
		{"start_date=2026-01-01", "", "", ""},
		{"start_date=2026-01-07&end_date=2026-01-01", "", "", ""},
		{"start_date=2026-01-01&end_date=2026-01-06", "", "", ""},
		{"granularity=hour", "", "", ""},
		{"months=3&granularity=hour", "", "", ""},
		{"start_date=2026-01-05&end_date=2026-01-05&granularity=hour", "2026-01-05", "2026-01-05", "hour"},
		{"start_date=2025-12-06&end_date=2026-01-05&granularity=hour", "2025-12-06", "2026-01-05", "hour"},
		{"start_date=2025-12-05&end_date=2026-01-05&granularity=hour", "", "", ""},
		{"granularity=minute", "", "", ""},
	} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/?"+tc.query, nil)
		start, end, unit, err := parseBalanceHistoryRange(c, now)
		if tc.unit == "" {
			require.Error(t, err, tc.query)
			continue
		}
		require.NoError(t, err)
		require.Equal(t, tc.unit, unit)
		require.Equal(t, tc.start, start.Format(time.DateOnly))
		require.Equal(t, tc.end, end.Format(time.DateOnly))
	}
}
