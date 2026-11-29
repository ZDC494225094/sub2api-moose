package repository

import (
	"context"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestUsageLogSourceConditions(t *testing.T) {
	linked := "EXISTS (SELECT 1 FROM playground_request_links source_link WHERE source_link.usage_request_id = ul.request_id"
	canvasKey := "EXISTS (SELECT 1 FROM api_keys source_key WHERE source_key.id = ul.api_key_id AND LEFT(source_key.name, LENGTH($2)) = $2)"
	cases := map[string][]string{
		usagestats.RequestSourcePlayground: {linked + " AND source_link.source = 'playground')"},
		usagestats.RequestSourceCanvas:     {"(" + canvasKey + " OR " + linked + " AND source_link.source = 'canvas'))"},
		usagestats.RequestSourceAPI:        {"NOT " + canvasKey, "NOT " + linked + ")"},
		"bogus":                            {"FALSE"},
	}
	for source, want := range cases {
		t.Run(source, func(t *testing.T) {
			conditions, args := appendUsageLogSourceWhereCondition(nil, []any{int64(7)}, usagestats.SourceFilter{RequestSource: source}, "ul")
			require.Equal(t, want, conditions)
			if strings.Contains(strings.Join(want, " "), "$2") {
				require.Equal(t, []any{int64(7), service.CanvasManagedAPIKeyNamePrefix}, args)
			} else {
				require.Equal(t, []any{int64(7)}, args)
			}
		})
	}
	conditions, args := appendUsageLogSourceWhereCondition(nil, nil, usagestats.SourceFilter{}, "")
	require.Empty(t, conditions)
	require.Empty(t, args)
}

func TestAdminMergedSourceConditionUsesRunSourceAndLinkKeys(t *testing.T) {
	conditions, args := appendAdminMergedSourceCondition(nil, nil, usagestats.SourceFilter{RequestSource: usagestats.RequestSourcePlayground})
	require.Empty(t, args)
	require.Len(t, conditions, 1)
	require.Contains(t, conditions[0], "request_source = 'playground' OR (request_source IS NULL AND")
	require.Contains(t, conditions[0], "request_kind = 'success' AND EXISTS (SELECT 1 FROM playground_request_links source_link WHERE source_link.usage_request_id = link_key AND source_link.source = 'playground')")
	require.Contains(t, conditions[0], "request_kind = 'error' AND link_key IS NOT NULL AND EXISTS (SELECT 1 FROM playground_request_links source_link WHERE source_link.ops_client_request_id = link_key AND source_link.source = 'playground')")

	conditions, args = appendAdminMergedSourceCondition(nil, []any{int64(1)}, usagestats.SourceFilter{RequestSource: usagestats.RequestSourceAPI})
	require.Equal(t, []any{int64(1), service.CanvasManagedAPIKeyNamePrefix}, args)
	require.Equal(t, "request_source IS NULL", conditions[0])
	require.Equal(t, "NOT EXISTS (SELECT 1 FROM api_keys source_key WHERE source_key.id = api_key_id AND LEFT(source_key.name, LENGTH($2)) = $2)", conditions[1])
	require.True(t, strings.HasPrefix(conditions[2], "NOT ((request_kind = 'success' AND"))
	require.NotContains(t, conditions[2], "source_link.source =")
}

func TestUsageRunMergeAllowed(t *testing.T) {
	yes, no := true, false
	base := UsageLogFilters{UserID: 5, IncludeRuns: true}
	require.True(t, usageRunMergeAllowed(base))
	for name, mutate := range map[string]func(*UsageLogFilters){
		"not requested":  func(f *UsageLogFilters) { f.IncludeRuns = false },
		"no user":        func(f *UsageLogFilters) { f.UserID = 0 },
		"api only":       func(f *UsageLogFilters) { f.RequestSource = usagestats.RequestSourceAPI },
		"non canvas":     func(f *UsageLogFilters) { f.CanvasManaged = &no },
		"stream filter":  func(f *UsageLogFilters) { f.Stream = &yes },
		"billing mode":   func(f *UsageLogFilters) { f.BillingMode = "token" },
		"request id":     func(f *UsageLogFilters) { f.RequestID = "client:x" },
		"ip filter":      func(f *UsageLogFilters) { f.IPAddress = "1.2.3.4" },
		"account filter": func(f *UsageLogFilters) { f.AccountID = 3 },
	} {
		filters := base
		mutate(&filters)
		require.False(t, usageRunMergeAllowed(filters), name)
	}
	canvas := base
	canvas.CanvasManaged = &yes
	require.True(t, usageRunMergeAllowed(canvas))
}

func TestUsageRunWhereMatchesUsageFilters(t *testing.T) {
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	where, args := usageRunWhere(UsageLogFilters{UserID: 5, APIKeyID: 6, GroupID: 7, Model: "gpt-image-1", RequestSource: usagestats.RequestSourceCanvas, StartTime: &start, EndTime: &end}, []any{"usage-arg"})
	require.Equal(t, " WHERE t.status IN ('failed', 'canceled') AND t.user_id = $2 AND t.api_key_id = $3 AND t.group_id = $4 AND t.model = $5 AND t.source = 'canvas' AND t.created_at >= $6 AND t.created_at < $7", where)
	require.Equal(t, []any{"usage-arg", int64(5), int64(6), int64(7), "gpt-image-1", start, end}, args)
}

func runTraceRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "user_id", "run_id", "source", "mode", "model", "api_key_id", "key_name", "key_deleted",
		"group_id", "group_name", "platform", "status", "stage", "failure_stage", "upstream_state", "gateway_status", "upstream_status",
		"error_category", "error_message", "upstream_task_id", "request_count", "output_count", "attempts", "duration_ms",
		"created_at", "updated_at", "completed_at"})
}

func TestListUsageLogsWithRunsPagesRunsNextToUsage(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	now := time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC)
	filters := UsageLogFilters{UserID: 5, IncludeRuns: true}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT (SELECT COUNT(*) FROM usage_logs WHERE user_id = $1) + (SELECT COUNT(*) FROM playground_run_traces t WHERE t.status IN ('failed', 'canceled') AND t.user_id = $2)`)).
		WithArgs(int64(5), int64(5)).
		WillReturnRows(sqlmock.NewRows([]string{"total"}).AddRow(int64(3)))
	mock.ExpectQuery(`(?s)WITH merged AS \(.*FROM usage_logs WHERE user_id = \$1.*UNION ALL.*FROM playground_run_traces t WHERE t\.status IN \('failed', 'canceled'\) AND t\.user_id = \$2.*ORDER BY created_at DESC, row_kind DESC, row_id DESC LIMIT \$3 OFFSET \$4`).
		WithArgs(int64(5), int64(5), 2, 0).
		WillReturnRows(sqlmock.NewRows([]string{"row_kind", "row_id"}).AddRow("run", int64(41)).AddRow("run", int64(40)))
	mock.ExpectQuery(regexp.QuoteMeta(`WHERE t.id = ANY($1) AND t.user_id = $2`)).
		WithArgs(pq.Array([]int64{41, 40}), int64(5)).
		WillReturnRows(runTraceRows().
			AddRow(int64(40), int64(5), "run-a", "playground", "image", "gpt-image-1", int64(6), "mine", false,
				int64(7), "Images", "openai", "failed", "upstream_submit", "upstream_submit", "reached", 502, 429,
				"upstream", "upstream busy", "", 1, 0, []byte(`[]`), int64(1200), now, now, now).
			AddRow(int64(41), int64(5), "run-b", "canvas", "video", "veo", nil, "", false,
				nil, "", "gemini", "canceled", "upstream_poll", "upstream_poll", "reached", nil, nil,
				"canceled", "", "task-1", 3, 0, []byte(`[]`), nil, now.Add(time.Minute), now, nil))

	logs, page, err := repo.listUsageLogsWithRuns(context.Background(), "WHERE user_id = $1", []any{int64(5)}, filters, pagination.PaginationParams{Page: 1, PageSize: 2})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
	require.Equal(t, int64(3), page.Total)
	require.Len(t, logs, 2)

	// Page order comes from the keys query, not from the trace load.
	require.Equal(t, service.UsageRunRowID(41), logs[0].ID)
	require.Equal(t, "canvas", logs[0].RequestSource)
	require.Equal(t, "canceled", logs[0].Run.Status)
	require.Nil(t, logs[0].ErrorMessage)

	failed := logs[1]
	require.Equal(t, service.UsageRunRowID(40), failed.ID)
	require.Equal(t, "error", failed.RequestKind)
	require.Equal(t, "playground", failed.RequestSource)
	require.Equal(t, "run:run-a", failed.RequestID)
	require.Equal(t, int64(6), failed.APIKeyID)
	require.Equal(t, 502, *failed.StatusCode)
	require.Equal(t, "upstream busy", *failed.ErrorMessage)
	require.Equal(t, "upstream_submit", *failed.ErrorPhase)
	require.Equal(t, 1200, *failed.DurationMs)
	require.Equal(t, service.UsageRunInfo{TraceID: 40, RunID: "run-a", Mode: "image", Status: "failed", FailureStage: "upstream_submit",
		UpstreamState: "reached", ErrorCategory: "upstream", UpstreamStatus: failed.Run.UpstreamStatus, RequestCount: 1}, *failed.Run)
	require.Equal(t, 429, *failed.Run.UpstreamStatus)
}

func TestListUsageLogsWithRunsShortCircuitsEmptyResult(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	mock.ExpectQuery(`SELECT \(SELECT COUNT`).WillReturnRows(sqlmock.NewRows([]string{"total"}).AddRow(int64(0)))
	logs, page, err := repo.listUsageLogsWithRuns(context.Background(), "WHERE user_id = $1", []any{int64(5)}, UsageLogFilters{UserID: 5, IncludeRuns: true}, pagination.PaginationParams{Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Empty(t, logs)
	require.Equal(t, int64(0), page.Total)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestHydrateUsageLogSourcesLabelsEveryRow(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	canvasKey := &service.APIKey{ID: 3, Name: service.CanvasManagedAPIKeyName(9)}
	logs := []service.UsageLog{
		{ID: 1, RequestKind: "success", RequestID: "client:a"},
		{ID: 2, RequestKind: "success", RequestID: "client:b", APIKey: canvasKey},
		{ID: 3, RequestKind: "success", RequestID: "client:c", APIKey: &service.APIKey{ID: 4, Name: "mine"}},
		{ID: -70, RequestKind: "error", RequestID: "req-70"},
		{ID: -71, RequestKind: "error", RequestID: "req-71"},
		{ID: service.UsageRunRowID(5), RequestKind: "error", RequestSource: "playground"},
	}
	mock.ExpectQuery(regexp.QuoteMeta(`WHERE usage_request_id = ANY($1)`)).
		WithArgs(pq.Array([]string{"client:a", "client:b", "client:c"})).
		WillReturnRows(sqlmock.NewRows([]string{"usage_request_id", "source"}).AddRow("client:a", "playground"))
	mock.ExpectQuery(regexp.QuoteMeta(`JOIN playground_request_links l ON l.ops_client_request_id = o.client_request_id`)).
		WithArgs(pq.Array([]int64{70, 71})).
		WillReturnRows(sqlmock.NewRows([]string{"id", "source"}).AddRow("70", "canvas"))

	require.NoError(t, repo.hydrateUsageLogSources(context.Background(), logs))
	require.NoError(t, mock.ExpectationsWereMet())
	got := make([]string, 0, len(logs))
	for _, log := range logs {
		got = append(got, log.RequestSource)
	}
	require.Equal(t, []string{"playground", "canvas", "api", "canvas", "api", "playground"}, got)
}

func TestPlaygroundTraceRepoInsertsAndPrunesLinks(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := NewPlaygroundTraceRepository(db)
	at := time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC)
	mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO playground_request_links (trace_id, user_id, source, usage_request_id, ops_request_id, ops_client_request_id, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7), ($8, $9, $10, $11, $12, $13, $14)`)).
		WithArgs(int64(4), int64(5), "playground", "client:c1", "r1", "c1", at,
			int64(4), int64(5), "playground", "grok-video:t1", "", "", at).
		WillReturnResult(sqlmock.NewResult(0, 2))
	require.NoError(t, repo.InsertLinks(context.Background(), []service.PlaygroundRequestLink{
		{TraceID: 4, UserID: 5, Source: "playground", UsageRequestID: "client:c1", OpsRequestID: "r1", OpsClientRequestID: "c1", CreatedAt: at},
		{TraceID: 4, UserID: 5, Source: "playground", UsageRequestID: "grok-video:t1", CreatedAt: at},
	}))
	require.NoError(t, repo.InsertLinks(context.Background(), nil))

	mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM playground_request_links`)).
		WithArgs(at, 500).
		WillReturnResult(sqlmock.NewResult(0, 12))
	deleted, err := repo.DeleteLinksBefore(context.Background(), at, 500)
	require.NoError(t, err)
	require.Equal(t, int64(12), deleted)
	require.NoError(t, mock.ExpectationsWereMet())
}
