package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

type playgroundTraceRepository struct {
	db *sql.DB
}

func NewPlaygroundTraceRepository(db *sql.DB) service.PlaygroundTraceRepository {
	return &playgroundTraceRepository{db: db}
}

const playgroundTraceUpsertSQL = `
INSERT INTO playground_run_traces (
    user_id, run_id, source, mode, model, api_key_id, group_id, platform,
    status, stage, failure_stage, upstream_state, gateway_status, upstream_status,
    error_category, error_message, upstream_task_id, request_count, output_count,
    attempts, duration_ms, created_at, updated_at, completed_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24)
ON CONFLICT (user_id, run_id) DO UPDATE SET
    source = EXCLUDED.source,
    mode = EXCLUDED.mode,
    model = EXCLUDED.model,
    api_key_id = EXCLUDED.api_key_id,
    group_id = EXCLUDED.group_id,
    platform = EXCLUDED.platform,
    status = EXCLUDED.status,
    stage = EXCLUDED.stage,
    failure_stage = EXCLUDED.failure_stage,
    upstream_state = EXCLUDED.upstream_state,
    gateway_status = EXCLUDED.gateway_status,
    upstream_status = EXCLUDED.upstream_status,
    error_category = EXCLUDED.error_category,
    error_message = EXCLUDED.error_message,
    upstream_task_id = EXCLUDED.upstream_task_id,
    request_count = EXCLUDED.request_count,
    output_count = EXCLUDED.output_count,
    attempts = EXCLUDED.attempts,
    duration_ms = EXCLUDED.duration_ms,
    created_at = EXCLUDED.created_at,
    updated_at = EXCLUDED.updated_at,
    completed_at = EXCLUDED.completed_at
RETURNING id`

const playgroundTraceInsertIfAbsentSQL = `
INSERT INTO playground_run_traces (
    user_id, run_id, source, mode, model, api_key_id, group_id, platform,
    status, stage, failure_stage, upstream_state, gateway_status, upstream_status,
    error_category, error_message, upstream_task_id, request_count, output_count,
    attempts, duration_ms, created_at, updated_at, completed_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24)
ON CONFLICT (user_id, run_id) DO NOTHING`

func playgroundTraceWriteArgs(trace *service.PlaygroundRunTrace) ([]any, error) {
	attempts := trace.Attempts
	if attempts == nil {
		attempts = []service.PlaygroundTraceAttempt{}
	}
	rawAttempts, err := json.Marshal(attempts)
	if err != nil {
		return nil, fmt.Errorf("encode playground trace attempts: %w", err)
	}
	updatedAt := trace.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = time.Now()
	}
	createdAt := trace.CreatedAt
	if createdAt.IsZero() {
		createdAt = updatedAt
	}
	return []any{
		trace.UserID, trace.RunID, trace.Source, trace.Mode, trace.Model,
		playgroundTraceNullableInt64(trace.APIKeyID), playgroundTraceNullableInt64(trace.GroupID), trace.Platform,
		trace.Status, trace.Stage, trace.FailureStage, trace.UpstreamState,
		nullableIntPtr(trace.GatewayStatus), nullableIntPtr(trace.UpstreamStatus),
		trace.ErrorCategory, trace.ErrorMessage, trace.UpstreamTaskID, trace.RequestCount, trace.OutputCount,
		rawAttempts, playgroundTraceNullableInt64(trace.DurationMs), createdAt, updatedAt, trace.CompletedAt,
	}, nil
}

func (r *playgroundTraceRepository) Upsert(ctx context.Context, trace *service.PlaygroundRunTrace) (int64, error) {
	if trace == nil {
		return 0, errors.New("nil playground trace")
	}
	args, err := playgroundTraceWriteArgs(trace)
	if err != nil {
		return 0, err
	}
	var id int64
	if err := r.db.QueryRowContext(ctx, playgroundTraceUpsertSQL, args...).Scan(&id); err != nil {
		return 0, err
	}
	return id, nil
}

// InsertIfAbsent keeps an existing row: a rejected retry of a run id must not
// overwrite the ledger of the run that already executed under it.
func (r *playgroundTraceRepository) InsertIfAbsent(ctx context.Context, trace *service.PlaygroundRunTrace) error {
	if trace == nil {
		return errors.New("nil playground trace")
	}
	args, err := playgroundTraceWriteArgs(trace)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, playgroundTraceInsertIfAbsentSQL, args...)
	return err
}

const playgroundTraceSelectColumns = `
SELECT t.id, t.user_id, t.run_id, t.source, t.mode, t.model,
       t.api_key_id, COALESCE(k.name, ''), (k.id IS NOT NULL AND k.deleted_at IS NOT NULL),
       t.group_id, COALESCE(g.name, ''), t.platform,
       t.status, t.stage, t.failure_stage, t.upstream_state, t.gateway_status, t.upstream_status,
       t.error_category, t.error_message, t.upstream_task_id, t.request_count, t.output_count,
       t.attempts, t.duration_ms, t.created_at, t.updated_at, t.completed_at
FROM playground_run_traces t
LEFT JOIN api_keys k ON k.id = t.api_key_id AND k.user_id = t.user_id
LEFT JOIN groups g ON g.id = t.group_id`

func scanPlaygroundTrace(row interface{ Scan(...any) error }) (*service.PlaygroundRunTrace, error) {
	var (
		trace          service.PlaygroundRunTrace
		apiKeyID       sql.NullInt64
		groupID        sql.NullInt64
		gatewayStatus  sql.NullInt64
		upstreamStatus sql.NullInt64
		durationMs     sql.NullInt64
		completedAt    sql.NullTime
		rawAttempts    []byte
	)
	if err := row.Scan(
		&trace.ID, &trace.UserID, &trace.RunID, &trace.Source, &trace.Mode, &trace.Model,
		&apiKeyID, &trace.APIKeyName, &trace.APIKeyDeleted,
		&groupID, &trace.GroupName, &trace.Platform,
		&trace.Status, &trace.Stage, &trace.FailureStage, &trace.UpstreamState, &gatewayStatus, &upstreamStatus,
		&trace.ErrorCategory, &trace.ErrorMessage, &trace.UpstreamTaskID, &trace.RequestCount, &trace.OutputCount,
		&rawAttempts, &durationMs, &trace.CreatedAt, &trace.UpdatedAt, &completedAt,
	); err != nil {
		return nil, err
	}
	if apiKeyID.Valid {
		value := apiKeyID.Int64
		trace.APIKeyID = &value
	}
	if groupID.Valid {
		value := groupID.Int64
		trace.GroupID = &value
	}
	if gatewayStatus.Valid {
		value := int(gatewayStatus.Int64)
		trace.GatewayStatus = &value
	}
	if upstreamStatus.Valid {
		value := int(upstreamStatus.Int64)
		trace.UpstreamStatus = &value
	}
	if durationMs.Valid {
		value := durationMs.Int64
		trace.DurationMs = &value
	}
	if completedAt.Valid {
		value := completedAt.Time
		trace.CompletedAt = &value
	}
	trace.Attempts = []service.PlaygroundTraceAttempt{}
	if len(rawAttempts) > 0 {
		if err := json.Unmarshal(rawAttempts, &trace.Attempts); err != nil {
			trace.Attempts = []service.PlaygroundTraceAttempt{}
		}
	}
	return &trace, nil
}

func playgroundTraceWhere(userID int64, filter service.PlaygroundTraceFilter) (string, []any) {
	clauses := []string{"t.user_id = $1"}
	args := []any{userID}
	add := func(clause string, value any) {
		args = append(args, value)
		clauses = append(clauses, fmt.Sprintf(clause, len(args)))
	}
	if filter.Mode != "" {
		add("t.mode = $%d", filter.Mode)
	}
	if filter.Status != "" {
		add("t.status = $%d", filter.Status)
	}
	if filter.UpstreamState != "" {
		add("t.upstream_state = $%d", filter.UpstreamState)
	}
	if filter.Source != "" {
		add("t.source = $%d", filter.Source)
	}
	if model := strings.TrimSpace(filter.Model); model != "" {
		add("t.model ILIKE $%d", "%"+escapeLikePattern(model)+"%")
	}
	if filter.APIKeyID > 0 {
		add("t.api_key_id = $%d", filter.APIKeyID)
	}
	if filter.StartTime != nil {
		add("t.created_at >= $%d", *filter.StartTime)
	}
	if filter.EndTime != nil {
		add("t.created_at < $%d", *filter.EndTime)
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

func (r *playgroundTraceRepository) List(ctx context.Context, userID int64, filter service.PlaygroundTraceFilter) ([]service.PlaygroundRunTrace, int64, error) {
	page, size := filter.Page, filter.PageSize
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	where, args := playgroundTraceWhere(userID, filter)
	var total int64
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM playground_run_traces t`+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count playground traces: %w", err)
	}
	if total == 0 {
		return []service.PlaygroundRunTrace{}, 0, nil
	}
	listArgs := append(append([]any(nil), args...), size, (page-1)*size)
	query := playgroundTraceSelectColumns + where +
		fmt.Sprintf(" ORDER BY t.created_at DESC, t.id DESC LIMIT $%d OFFSET $%d", len(listArgs)-1, len(listArgs))
	rows, err := r.db.QueryContext(ctx, query, listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list playground traces: %w", err)
	}
	defer func() { _ = rows.Close() }()
	items := make([]service.PlaygroundRunTrace, 0, size)
	for rows.Next() {
		trace, err := scanPlaygroundTrace(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scan playground trace: %w", err)
		}
		items = append(items, *trace)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *playgroundTraceRepository) Get(ctx context.Context, userID, id int64) (*service.PlaygroundRunTrace, error) {
	trace, err := scanPlaygroundTrace(r.db.QueryRowContext(ctx, playgroundTraceSelectColumns+` WHERE t.user_id = $1 AND t.id = $2`, userID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrPlaygroundTraceNotFound
	}
	if err != nil {
		return nil, err
	}
	return trace, nil
}

func (r *playgroundTraceRepository) GetAny(ctx context.Context, id int64) (*service.PlaygroundRunTrace, error) {
	trace, err := scanPlaygroundTrace(r.db.QueryRowContext(ctx, playgroundTraceSelectColumns+` WHERE t.id = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrPlaygroundTraceNotFound
	}
	if err != nil {
		return nil, err
	}
	return trace, nil
}

func (r *playgroundTraceRepository) UsageByRequestIDs(ctx context.Context, userID int64, requestIDs []string) ([]service.PlaygroundTraceUsageRow, error) {
	if len(requestIDs) == 0 {
		return nil, nil
	}
	rows, err := r.db.QueryContext(ctx, `
SELECT id, request_id, input_tokens, output_tokens, actual_cost
FROM usage_logs
WHERE user_id = $1 AND request_id = ANY($2)
ORDER BY id`, userID, pq.Array(requestIDs))
	if err != nil {
		return nil, fmt.Errorf("load playground trace usage: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := make([]service.PlaygroundTraceUsageRow, 0)
	for rows.Next() {
		var row service.PlaygroundTraceUsageRow
		if err := rows.Scan(&row.ID, &row.RequestID, &row.InputTokens, &row.OutputTokens, &row.ActualCost); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r *playgroundTraceRepository) ErrorLogIDs(ctx context.Context, userID int64, requestIDs, clientRequestIDs []string, since time.Time) ([]int64, error) {
	if len(requestIDs) == 0 && len(clientRequestIDs) == 0 {
		return nil, nil
	}
	if requestIDs == nil {
		requestIDs = []string{}
	}
	if clientRequestIDs == nil {
		clientRequestIDs = []string{}
	}
	rows, err := r.db.QueryContext(ctx, `
SELECT id
FROM ops_error_logs
WHERE user_id = $1 AND created_at >= $2
  AND (request_id = ANY($3) OR client_request_id = ANY($4))
ORDER BY id
LIMIT 50`, userID, since, pq.Array(requestIDs), pq.Array(clientRequestIDs))
	if err != nil {
		return nil, fmt.Errorf("load playground trace error logs: %w", err)
	}
	defer func() { _ = rows.Close() }()
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *playgroundTraceRepository) MarkStale(ctx context.Context, before time.Time, message string) (int64, error) {
	result, err := r.db.ExecContext(ctx, `
UPDATE playground_run_traces
SET status = 'failed',
    failure_stage = stage,
    error_category = 'interrupted',
    error_message = CASE WHEN error_message = '' THEN $2 ELSE error_message END,
    upstream_state = CASE WHEN upstream_state = 'pending' THEN 'unknown' ELSE upstream_state END,
    completed_at = NOW(),
    updated_at = NOW()
WHERE status = 'running' AND updated_at < $1`, before, message)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (r *playgroundTraceRepository) DeleteBefore(ctx context.Context, before time.Time, limit int) (int64, error) {
	if limit <= 0 {
		limit = 1000
	}
	result, err := r.db.ExecContext(ctx, `
DELETE FROM playground_run_traces
WHERE id IN (
    SELECT id FROM playground_run_traces
    WHERE created_at < $1
    ORDER BY created_at
    LIMIT $2
)`, before, limit)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (r *playgroundTraceRepository) InsertLinks(ctx context.Context, links []service.PlaygroundRequestLink) error {
	if len(links) == 0 {
		return nil
	}
	var query strings.Builder
	query.WriteString(`INSERT INTO playground_request_links (trace_id, user_id, source, usage_request_id, ops_request_id, ops_client_request_id, created_at) VALUES `)
	args := make([]any, 0, len(links)*7)
	for i, link := range links {
		if i > 0 {
			query.WriteString(", ")
		}
		n := len(args)
		fmt.Fprintf(&query, "($%d, $%d, $%d, $%d, $%d, $%d, $%d)", n+1, n+2, n+3, n+4, n+5, n+6, n+7)
		createdAt := link.CreatedAt
		if createdAt.IsZero() {
			createdAt = time.Now()
		}
		args = append(args, link.TraceID, link.UserID, link.Source, link.UsageRequestID, link.OpsRequestID, link.OpsClientRequestID, createdAt)
	}
	_, err := r.db.ExecContext(ctx, query.String(), args...)
	return err
}

func (r *playgroundTraceRepository) DeleteLinksBefore(ctx context.Context, before time.Time, limit int) (int64, error) {
	if limit <= 0 {
		limit = 1000
	}
	result, err := r.db.ExecContext(ctx, `
DELETE FROM playground_request_links
WHERE id IN (
    SELECT id FROM playground_request_links
    WHERE created_at < $1
    ORDER BY created_at
    LIMIT $2
)`, before, limit)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func playgroundTraceNullableInt64(value *int64) any {
	if value == nil {
		return nil
	}
	return *value
}
