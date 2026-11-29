package repository

import (
	"context"
	"encoding/json"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestPlaygroundTraceRepoUpsertWritesAllColumns(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := NewPlaygroundTraceRepository(db)

	keyID, groupID := int64(5), int64(7)
	gateway, upstream := 502, 529
	duration := int64(1200)
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	trace := &service.PlaygroundRunTrace{
		UserID: 3, RunID: "run-1", Source: "playground", Mode: "image", Model: "gpt-image-1",
		APIKeyID: &keyID, GroupID: &groupID, Platform: "openai",
		Status: "failed", Stage: "upstream_submit", FailureStage: "upstream_submit", UpstreamState: "reached",
		GatewayStatus: &gateway, UpstreamStatus: &upstream, ErrorCategory: "upstream", ErrorMessage: "overloaded",
		RequestCount: 1, Attempts: []service.PlaygroundTraceAttempt{{Seq: 1, Kind: "image", Target: "gateway", Status: 502}},
		DurationMs: &duration, CreatedAt: now, UpdatedAt: now,
	}
	attempts, _ := json.Marshal(trace.Attempts)
	mock.ExpectQuery(regexp.QuoteMeta("INSERT INTO playground_run_traces")).
		WithArgs(int64(3), "run-1", "playground", "image", "gpt-image-1", int64(5), int64(7), "openai",
			"failed", "upstream_submit", "upstream_submit", "reached", 502, 529,
			"upstream", "overloaded", "", 1, 0, attempts, int64(1200), now, now, nil).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(int64(77)))

	id, err := repo.Upsert(context.Background(), trace)
	require.NoError(t, err)
	require.Equal(t, int64(77), id)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPlaygroundTraceRepoInsertIfAbsentDoesNotUpdate(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := NewPlaygroundTraceRepository(db)

	mock.ExpectExec(`ON CONFLICT \(user_id, run_id\) DO NOTHING`).WillReturnResult(sqlmock.NewResult(0, 0))
	require.NoError(t, repo.(*playgroundTraceRepository).InsertIfAbsent(context.Background(), &service.PlaygroundRunTrace{UserID: 1, RunID: "r", Mode: "chat", Status: "failed"}))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPlaygroundTraceRepoListScopesToUserAndFilters(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := NewPlaygroundTraceRepository(db)

	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	filter := service.PlaygroundTraceFilter{Page: 2, PageSize: 10, Mode: "video", Status: "failed", UpstreamState: "not_sent", Model: "veo_3%", StartTime: &start}
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM playground_run_traces t WHERE t.user_id = $1 AND t.mode = $2 AND t.status = $3 AND t.upstream_state = $4 AND t.model ILIKE $5 AND t.created_at >= $6`)).
		WithArgs(int64(9), "video", "failed", "not_sent", `%veo\_3\%%`, start).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(int64(11)))

	columns := []string{"id", "user_id", "run_id", "source", "mode", "model", "api_key_id", "key_name", "key_deleted",
		"group_id", "group_name", "platform", "status", "stage", "failure_stage", "upstream_state", "gateway_status", "upstream_status",
		"error_category", "error_message", "upstream_task_id", "request_count", "output_count", "attempts", "duration_ms",
		"created_at", "updated_at", "completed_at"}
	now := time.Now().UTC()
	mock.ExpectQuery(regexp.QuoteMeta(`ORDER BY t.created_at DESC, t.id DESC LIMIT $7 OFFSET $8`)).
		WithArgs(int64(9), "video", "failed", "not_sent", `%veo\_3\%%`, start, 10, 10).
		WillReturnRows(sqlmock.NewRows(columns).AddRow(
			int64(1), int64(9), "run-v", "playground", "video", "veo_3", nil, "", false,
			int64(4), "Video", "gemini", "failed", "validation", "validation", "not_sent", nil, nil,
			"invalid_request", "bad duration", "", 0, 0, []byte(`[]`), int64(0), now, now, now,
		))

	items, total, err := repo.List(context.Background(), 9, filter)
	require.NoError(t, err)
	require.Equal(t, int64(11), total)
	require.Len(t, items, 1)
	require.Equal(t, "run-v", items[0].RunID)
	require.Nil(t, items[0].APIKeyID)
	require.NotNil(t, items[0].GroupID)
	require.Equal(t, "Video", items[0].GroupName)
	require.NotNil(t, items[0].CompletedAt)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPlaygroundTraceRepoUsageScopedToUser(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := NewPlaygroundTraceRepository(db)

	mock.ExpectQuery(regexp.QuoteMeta(`FROM usage_logs
WHERE user_id = $1 AND request_id = ANY($2)`)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "request_id", "input_tokens", "output_tokens", "actual_cost"}).
			AddRow(int64(1), "client:a", int64(3), int64(4), 0.25))
	rows, err := repo.UsageByRequestIDs(context.Background(), 2, []string{"client:a"})
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, 0.25, rows[0].ActualCost)
	require.NoError(t, mock.ExpectationsWereMet())

	empty, err := repo.UsageByRequestIDs(context.Background(), 2, nil)
	require.NoError(t, err)
	require.Empty(t, empty)
}

func TestPlaygroundTraceRepoMarkStaleAndCleanup(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	repo := NewPlaygroundTraceRepository(db)
	before := time.Now()

	mock.ExpectExec(regexp.QuoteMeta(`WHERE status = 'running' AND updated_at < $1`)).
		WithArgs(before, "interrupted").WillReturnResult(sqlmock.NewResult(0, 2))
	n, err := repo.MarkStale(context.Background(), before, "interrupted")
	require.NoError(t, err)
	require.Equal(t, int64(2), n)

	mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM playground_run_traces`)).
		WithArgs(before, 500).WillReturnResult(sqlmock.NewResult(0, 500))
	n, err = repo.DeleteBefore(context.Background(), before, 500)
	require.NoError(t, err)
	require.Equal(t, int64(500), n)
	require.NoError(t, mock.ExpectationsWereMet())
}
