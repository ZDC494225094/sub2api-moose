package repository

import (
	"context"
	"database/sql/driver"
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

func splitSQLColumns(list string) []string {
	parts := strings.Split(list, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		out = append(out, strings.TrimSpace(part))
	}
	return out
}

// adminMergedBranchColumns returns the output column names of one UNION ALL
// branch: the select list between the first SELECT and the top-level FROM.
func adminMergedBranchColumns(t *testing.T, branch string) []string {
	t.Helper()
	start := strings.Index(branch, "SELECT")
	require.GreaterOrEqual(t, start, 0)
	body := branch[start+len("SELECT"):]

	var items []string
	depth, itemStart := 0, 0
	for i := 0; i < len(body); i++ {
		switch body[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				items = append(items, body[itemStart:i])
				itemStart = i + 1
			}
		}
		if depth == 0 && strings.HasPrefix(body[i:], "\n\tFROM ") {
			items = append(items, body[itemStart:i])
			break
		}
	}

	names := make([]string, 0, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if idx := strings.LastIndex(item, " AS "); idx >= 0 {
			names = append(names, strings.TrimSpace(item[idx+len(" AS "):]))
			continue
		}
		names = append(names, item[strings.LastIndex(item, ".")+1:])
	}
	return names
}

// TestAdminUsageMergedCTEBranchesMatchUsageColumns keeps every regular usage
// column in the admin listing: a column added to usageLogSelectColumns (for
// example by an upstream merge) must be added to all three branches, in the
// same position, before the merged listing can select it.
func TestAdminUsageMergedCTEBranchesMatchUsageColumns(t *testing.T) {
	branches := strings.Split((&usageLogRepository{}).adminUsageMergedCTE(), "UNION ALL")
	require.Len(t, branches, 3)
	require.Contains(t, branches[1], "o.reasoning_effort,")
	require.Contains(t, branches[1], "o.requested_reasoning_effort,")

	want := append(splitSQLColumns(usageLogSelectColumns), splitSQLColumns(adminMergedExtraColumns)...)
	want = append(want, "sort_model", "link_key")
	for i, branch := range branches {
		require.Equalf(t, want, adminMergedBranchColumns(t, branch), "merged admin usage branch %d", i)
	}
	require.Equal(t, usageLogSelectColumns+", "+adminMergedExtraColumns, adminMergedUsageSelectColumns)
}

func adminMergedTestColumns() []string {
	return splitSQLColumns(adminMergedUsageSelectColumns)
}

func TestAdminUsageErrorDiagnosticsBatchOnlyGatewayErrors(t *testing.T) {
	database, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: database}
	logs := []service.UsageLog{
		{ID: 42, RequestKind: "success"},
		{ID: service.UsageRunRowID(3), RequestKind: "error"},
		{ID: -42, RequestKind: "error"},
		{ID: -43, RequestKind: "error"},
	}
	require.NoError(t, repo.hydrateAdminUsageDiagnostics(context.Background(), logs[:2]))
	mock.ExpectQuery(`FROM ops_error_logs WHERE id = ANY\(\$1\)`).WithArgs(pq.Array([]int64{42, 43})).
		WillReturnRows(sqlmock.NewRows([]string{"id", "status_code", "upstream_status_code", "message", "detail", "events"}).
			AddRow(43, 503, 0, "", "", "").
			AddRow(42, 502, 403, "forbidden", "", ""))
	require.NoError(t, repo.hydrateAdminUsageDiagnostics(context.Background(), logs))
	require.Nil(t, logs[0].ErrorDiagnostic)
	require.Nil(t, logs[1].ErrorDiagnostic)
	require.Equal(t, int64(42), logs[2].ErrorDiagnostic.LogID)
	require.Equal(t, "forbidden", logs[2].ErrorDiagnostic.Evidence.Message)
	require.Nil(t, logs[3].ErrorDiagnostic.Evidence)
	require.NoError(t, mock.ExpectationsWereMet())
}

// adminMergedRow returns one merged admin row; columns without an override
// take the value an error or run row has.
func adminMergedRow(t *testing.T, overrides map[string]driver.Value) []driver.Value {
	t.Helper()
	defaults := map[string]driver.Value{
		"id": int64(0), "user_id": int64(0), "api_key_id": int64(0), "account_id": int64(0),
		"request_id": nil, "model": "", "requested_model": nil, "upstream_model": nil,
		"upstream_response_model": nil, "upstream_model_mismatch": nil, "group_id": nil, "subscription_id": nil,
		"input_tokens": int64(0), "output_tokens": int64(0), "cache_creation_tokens": int64(0), "cache_read_tokens": int64(0),
		"cache_creation_5m_tokens": int64(0), "cache_creation_1h_tokens": int64(0),
		"image_output_tokens": int64(0), "image_output_cost": float64(0), "image_input_tokens": int64(0), "image_input_cost": float64(0),
		"input_cost": float64(0), "output_cost": float64(0), "cache_creation_cost": float64(0), "cache_read_cost": float64(0),
		"total_cost": float64(0), "actual_cost": float64(0), "rate_multiplier": float64(1), "account_rate_multiplier": nil,
		"billing_type": int64(0), "request_type": int64(0), "stream": false, "openai_ws_mode": false,
		"duration_ms": nil, "first_token_ms": nil, "user_agent": nil, "ip_address": nil, "image_count": int64(0),
		"image_size": nil, "image_input_size": nil, "image_output_size": nil, "image_size_source": nil, "image_size_breakdown": nil,
		"video_count": int64(0), "video_resolution": nil, "video_duration_seconds": nil, "service_tier": nil,
		"reasoning_effort": nil, "requested_reasoning_effort": nil, "inbound_endpoint": nil, "upstream_endpoint": nil,
		"cache_ttl_overridden": false, "long_context_billing_applied": false, "channel_id": nil, "model_mapping_chain": nil,
		"billing_tier": nil, "billing_mode": nil, "account_stats_cost": nil, "request_timing": nil, "upstream_request_id": nil, "session_id": nil,
		"native_compaction_v2": false, "cache_creation_30m_tokens": int64(0), "cache_creation_12h_tokens": int64(0),
		"created_at":   time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC),
		"request_kind": "success", "status_code": nil, "error_message": nil, "error_phase": nil, "error_severity": nil, "request_source": nil,
	}
	row := make([]driver.Value, 0, len(defaults))
	for _, column := range adminMergedTestColumns() {
		value, ok := overrides[column]
		if !ok {
			value, ok = defaults[column]
		}
		require.Truef(t, ok, "no test value for merged admin usage column %q", column)
		row = append(row, value)
	}
	return row
}

// The admin listing used to select its own column list and dropped the
// upstream response-model audit and other usage columns; usage rows must now
// carry them like ListWithFilters rows do.
func TestListAdminMergedUsageLogsReadsUpstreamUsageColumns(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	at := time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC)

	usage := adminMergedRow(t, map[string]driver.Value{
		"id": int64(11), "user_id": int64(7), "request_id": "req-11", "created_at": at,
		"model": "gpt-5.6-sol", "requested_model": "gpt-5.6-sol", "upstream_model": "gpt-5.5",
		"upstream_response_model": "gpt-5.4", "upstream_model_mismatch": true,
		"reasoning_effort": "medium", "requested_reasoning_effort": "high",
		"native_compaction_v2": true, "long_context_billing_applied": true,
		"upstream_request_id": "upstream-11", "session_id": "session-11",
		"request_timing":     `{"total_ms":523,"attempts":2,"previous_ms":300,"write_ms":0}`,
		"image_input_tokens": int64(256), "image_input_cost": 0.25,
		"cache_creation_30m_tokens": int64(30), "cache_creation_12h_tokens": int64(12),
	})
	failure := adminMergedRow(t, map[string]driver.Value{
		"id": int64(-21), "user_id": int64(7), "request_id": "client-21", "created_at": at.Add(-time.Minute),
		"model": "claude-sonnet-5", "requested_model": "claude-sonnet-5",
		"reasoning_effort": "high", "requested_reasoning_effort": "max",
		"request_kind": "error", "status_code": int64(502), "error_message": "upstream busy",
		"request_timing": `{"total_ms":234,"attempts":1,"wait_ms":200}`,
		"error_phase":    "upstream", "error_severity": "P1",
	})
	next := adminMergedRow(t, map[string]driver.Value{"id": int64(10), "request_id": "req-10", "model": "gpt-5.5", "created_at": at.Add(-2 * time.Minute)})

	listQuery := `(?s)^WITH merged AS \(.*FROM usage_logs ul.*UNION ALL.*FROM ops_error_logs o.*UNION ALL.*FROM playground_run_traces t.*\) SELECT ` +
		regexp.QuoteMeta(adminMergedUsageSelectColumns) +
		` FROM merged\s+ORDER BY created_at DESC, request_kind DESC, request_id DESC, id DESC LIMIT \$1 OFFSET \$2$`
	mock.ExpectQuery(listQuery).
		WithArgs(3, 0).
		WillReturnRows(sqlmock.NewRows(adminMergedTestColumns()).AddRow(usage...).AddRow(failure...).AddRow(next...))

	logs, page, err := repo.listAdminMergedUsageLogs(context.Background(), pagination.PaginationParams{Page: 1, PageSize: 2}, UsageLogFilters{})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
	require.Len(t, logs, 2)
	require.NotNil(t, logs[0].RequestTiming)
	require.EqualValues(t, 300, logs[0].RequestTiming.PreviousMs)
	require.NotNil(t, logs[0].RequestTiming.WriteMs)
	require.Zero(t, *logs[0].RequestTiming.WriteMs)
	require.NotNil(t, logs[1].RequestTiming)
	require.EqualValues(t, 200, *logs[1].RequestTiming.WaitMs)
	// Without exact_total or a user/key/account filter there is no COUNT(*):
	// the total only shows that another page exists, as in ListWithFilters.
	require.Equal(t, int64(3), page.Total)
	require.True(t, page.TotalIsLowerBound)

	got := logs[0]
	require.Equal(t, int64(11), got.ID)
	require.Equal(t, "success", got.RequestKind)
	require.Equal(t, "gpt-5.5", *got.UpstreamModel)
	require.Equal(t, "gpt-5.4", *got.UpstreamResponseModel)
	require.True(t, *got.UpstreamModelMismatch)
	require.Equal(t, "medium", *got.ReasoningEffort)
	require.Equal(t, "high", *got.RequestedReasoningEffort)
	require.True(t, got.NativeCompactionV2)
	require.True(t, got.LongContextBillingApplied)
	require.Equal(t, "upstream-11", *got.UpstreamRequestID)
	require.Equal(t, "session-11", *got.SessionID)
	require.Equal(t, 256, got.ImageInputTokens)
	require.Equal(t, 0.25, got.ImageInputCost)
	require.Equal(t, 30, got.CacheCreation30mTokens)
	require.Equal(t, 12, got.CacheCreation12hTokens)
	require.Nil(t, got.StatusCode)
	require.Nil(t, got.ErrorMessage)

	failed := logs[1]
	require.Equal(t, int64(-21), failed.ID)
	require.Equal(t, "error", failed.RequestKind)
	require.Equal(t, "claude-sonnet-5", failed.RequestedModel)
	require.Equal(t, "high", *failed.ReasoningEffort)
	require.Equal(t, "max", *failed.RequestedReasoningEffort)
	require.Equal(t, 502, *failed.StatusCode)
	require.Equal(t, "upstream busy", *failed.ErrorMessage)
	require.Equal(t, "upstream", *failed.ErrorPhase)
	require.Equal(t, "P1", *failed.ErrorSeverity)
	require.Nil(t, failed.UpstreamResponseModel)
	require.Nil(t, failed.UpstreamModelMismatch)
}

// The request id, requested-model, native compaction and response-model
// mismatch filters are applied to the merged rows like ListWithFilters
// applies them; a user filter keeps the exact total.
func TestListAdminMergedUsageLogsAppliesUpstreamFilters(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	compaction, mismatch := true, true
	filters := UsageLogFilters{
		UserID:                7,
		RequestID:             " req-1 ",
		Model:                 "gpt-5.6-sol",
		ModelFilterSource:     usagestats.ModelSourceRequested,
		NativeCompactionV2:    &compaction,
		UpstreamModelMismatch: &mismatch,
	}
	where := regexp.QuoteMeta(`WHERE user_id = $1 AND request_id = $2 AND COALESCE(NULLIF(TRIM(requested_model), ''), model) = $3 AND native_compaction_v2 = $4 AND upstream_model_mismatch IS TRUE`)

	mock.ExpectQuery(`(?s)^WITH merged AS \(.*\) SELECT COUNT\(\*\) FROM merged `+where+`$`).
		WithArgs(int64(7), "req-1", "gpt-5.6-sol", true).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(4)))
	mock.ExpectQuery(`(?s)^WITH merged AS \(.*\) SELECT .* FROM merged `+where+` ORDER BY created_at DESC, request_kind DESC, request_id DESC, id DESC LIMIT \$5 OFFSET \$6$`).
		WithArgs(int64(7), "req-1", "gpt-5.6-sol", true, 20, 0).
		WillReturnRows(sqlmock.NewRows(adminMergedTestColumns()))

	logs, page, err := repo.listAdminMergedUsageLogs(context.Background(), pagination.PaginationParams{Page: 1, PageSize: 20}, filters)
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
	require.Empty(t, logs)
	require.Equal(t, int64(4), page.Total)
	require.False(t, page.TotalIsLowerBound)
}

func TestListAdminMergedUsageLogsExactTotalAndModelSort(t *testing.T) {
	db, mock := newSQLMock(t)
	repo := &usageLogRepository{sql: db}
	mismatch := false

	mock.ExpectQuery(`(?s)SELECT COUNT\(\*\) FROM merged WHERE upstream_model_mismatch IS FALSE$`).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(0)))
	mock.ExpectQuery(`(?s)FROM merged WHERE upstream_model_mismatch IS FALSE ORDER BY sort_model ASC, request_kind ASC, request_id ASC, id ASC LIMIT \$1 OFFSET \$2$`).
		WithArgs(20, 20).
		WillReturnRows(sqlmock.NewRows(adminMergedTestColumns()))

	params := pagination.PaginationParams{Page: 2, PageSize: 20, SortBy: "model", SortOrder: "asc"}
	logs, page, err := repo.listAdminMergedUsageLogs(context.Background(), params, UsageLogFilters{UpstreamModelMismatch: &mismatch, ExactTotal: true})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
	require.Empty(t, logs)
	require.Equal(t, int64(0), page.Total)
	require.False(t, page.TotalIsLowerBound)
}
