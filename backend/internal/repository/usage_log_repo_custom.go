package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

// The admin usage listing pages three kinds of rows together: usage rows,
// gateway error rows (ops_error_logs with status >= 400) and failed /
// canceled playground and canvas runs.
//
// Every branch of adminUsageMergedCTE exposes all regular usage columns
// (usageLogSelectColumns) under the same names, so usage rows are read by
// scanUsageLog exactly as ListWithFilters reads them: the upstream response
// model audit, requested reasoning effort, native compaction, long-context
// billing, upstream request id and cache TTL columns all reach the admin page.
// A column added to usageLogSelectColumns must be added to all three branches;
// TestAdminUsageMergedCTEBranchesMatchUsageColumns fails until it is.

// adminMergedExtraColumns follow the usage columns in the admin listing.
const adminMergedExtraColumns = "request_kind, status_code, error_message, error_phase, error_severity, request_source"

var adminMergedUsageSelectColumns = usageLogSelectColumns + ", " + adminMergedExtraColumns

func (r *usageLogRepository) ListAdminWithFilters(ctx context.Context, params pagination.PaginationParams, filters UsageLogFilters) ([]service.UsageLog, *pagination.PaginationResult, error) {
	logs, page, err := r.listAdminMergedUsageLogs(ctx, params, filters)
	if err != nil {
		return nil, nil, err
	}
	if err := r.hydrateUsageLogAssociations(ctx, logs); err != nil {
		return nil, nil, err
	}
	if err := r.hydrateUsageLogSources(ctx, logs); err != nil {
		return nil, nil, err
	}
	if err := r.hydrateUsageRunInfo(ctx, logs); err != nil {
		return nil, nil, err
	}
	if err := r.hydrateAdminUsageDiagnostics(ctx, logs); err != nil {
		return nil, nil, err
	}
	return logs, page, nil
}

func (repo *usageLogRepository) hydrateAdminUsageDiagnostics(ctx context.Context, logs []service.UsageLog) error {
	ids := make([]int64, 0)
	for index := range logs {
		row := &logs[index]
		if row.RequestKind == "error" && row.ID < 0 && !isUsageRunRowID(row.ID) {
			ids = append(ids, -row.ID)
		}
	}
	diagnostics, err := loadOpsErrorDiagnostics(ctx, repo.sql, ids)
	if err != nil {
		return err
	}
	for index := range logs {
		logs[index].ErrorDiagnostic = diagnostics[-logs[index].ID]
	}
	return nil
}

// listAdminMergedUsageLogs pages the merged rows with ListWithFilters' total
// policy: without exact_total or a user, key or account filter it skips
// COUNT(*) and only reports whether another page exists.
func (r *usageLogRepository) listAdminMergedUsageLogs(ctx context.Context, params pagination.PaginationParams, filters UsageLogFilters) ([]service.UsageLog, *pagination.PaginationResult, error) {
	whereClause, args := adminUsageMergedWhere(filters)
	withMerged := "WITH merged AS (" + r.adminUsageMergedCTE() + ") "
	limit := params.Limit()
	offset := params.Offset()
	exactTotal := !shouldUseFastUsageLogTotal(filters)

	var total int64
	if exactTotal {
		if err := scanSingleRow(ctx, r.sql, withMerged+"SELECT COUNT(*) FROM merged "+whereClause, args, &total); err != nil {
			return nil, nil, err
		}
	}

	fetch := limit
	if !exactTotal {
		fetch = limit + 1
	}
	query := fmt.Sprintf(
		"%sSELECT %s FROM merged %s ORDER BY %s LIMIT $%d OFFSET $%d",
		withMerged,
		adminMergedUsageSelectColumns,
		whereClause,
		adminUsageOrderBy(params),
		len(args)+1,
		len(args)+2,
	)
	logs, err := r.queryAdminMergedUsageLogs(ctx, query, append(append([]any{}, args...), fetch, offset)...)
	if err != nil {
		return nil, nil, err
	}
	if !exactTotal {
		total = int64(offset) + int64(len(logs))
		if len(logs) > limit {
			// Only promise a next page instead of counting the merged tables.
			logs = logs[:limit]
			total = int64(offset) + int64(limit) + 1
		}
	}
	return logs, paginationResultFromTotal(total, params), nil
}

// adminUsageMergedWhere applies ListWithFilters' filters, plus the IP filter,
// to the merged rows. Error and run rows carry no response-model audit or
// native compaction data, so those filters keep usage rows only.
func adminUsageMergedWhere(filters UsageLogFilters) (string, []any) {
	conditions := make([]string, 0, 12)
	args := make([]any, 0, 12)

	if filters.UserID > 0 {
		conditions = append(conditions, fmt.Sprintf("user_id = $%d", len(args)+1))
		args = append(args, filters.UserID)
	}
	if filters.APIKeyID > 0 {
		conditions = append(conditions, fmt.Sprintf("api_key_id = $%d", len(args)+1))
		args = append(args, filters.APIKeyID)
	}
	if filters.AccountID > 0 {
		conditions = append(conditions, fmt.Sprintf("account_id = $%d", len(args)+1))
		args = append(args, filters.AccountID)
	}
	if filters.GroupID > 0 {
		conditions = append(conditions, fmt.Sprintf("group_id = $%d", len(args)+1))
		args = append(args, filters.GroupID)
	}
	if requestID := strings.TrimSpace(filters.RequestID); requestID != "" {
		conditions = append(conditions, fmt.Sprintf("request_id = $%d", len(args)+1))
		args = append(args, requestID)
	}
	conditions, args = appendUsageLogModelWhereCondition(conditions, args, filters.Model, filters.ModelFilterSource)
	conditions, args = appendRequestTypeOrStreamWhereCondition(conditions, args, filters.RequestType, filters.Stream)
	conditions, args = appendNativeCompactionV2WhereCondition(conditions, args, filters.NativeCompactionV2, "")
	if filters.BillingType != nil {
		conditions = append(conditions, fmt.Sprintf("billing_type = $%d", len(args)+1))
		args = append(args, int16(*filters.BillingType))
	}
	conditions, args = appendUsageLogBillingModeWhereCondition(conditions, args, filters.BillingMode)
	conditions, args = appendAdminMergedSourceCondition(conditions, args, filters.SourceFilter())
	if filters.UpstreamModelMismatch != nil {
		conditions = append(conditions, upstreamModelMismatchCondition("upstream_model_mismatch", *filters.UpstreamModelMismatch))
	}
	conditions, args = appendUsageLogIPWhereCondition(conditions, args, filters.IPAddress, "")
	if filters.StartTime != nil {
		conditions = append(conditions, fmt.Sprintf("created_at >= $%d", len(args)+1))
		args = append(args, *filters.StartTime)
	}
	if filters.EndTime != nil {
		conditions = append(conditions, fmt.Sprintf("created_at < $%d", len(args)+1))
		args = append(args, *filters.EndTime)
	}
	return buildWhere(conditions), args
}

// adminUsageMergedCTE lists usage rows, gateway error rows and failed /
// canceled playground and canvas runs. A failed run replaces the error rows
// of its own gateway calls; request_source is set on run rows only and
// link_key is the id the call-source links are keyed by. The branches are
// combined by position, so they list the columns in the same order:
// usageLogSelectColumns first, then the merged-only columns.
func (r *usageLogRepository) adminUsageMergedCTE() string {
	return `
	SELECT
		ul.id,
		ul.user_id,
		ul.api_key_id,
		ul.account_id,
		ul.request_id,
		ul.model,
		ul.requested_model,
		ul.upstream_model,
		ul.upstream_response_model,
		ul.upstream_model_mismatch,
		ul.group_id,
		ul.subscription_id,
		ul.input_tokens,
		ul.output_tokens,
		ul.cache_creation_tokens,
		ul.cache_read_tokens,
		ul.cache_creation_5m_tokens,
		ul.cache_creation_1h_tokens,
		ul.image_output_tokens,
		ul.image_output_cost,
		ul.image_input_tokens,
		ul.image_input_cost,
		ul.input_cost,
		ul.output_cost,
		ul.cache_creation_cost,
		ul.cache_read_cost,
		ul.total_cost,
		ul.actual_cost,
		ul.rate_multiplier,
		ul.account_rate_multiplier,
		ul.billing_type,
		ul.request_type,
		ul.stream,
		ul.openai_ws_mode,
		ul.duration_ms,
		ul.first_token_ms,
		ul.user_agent,
		CASE
			WHEN ul.ip_address IS NULL THEN NULL::text
			ELSE ul.ip_address::text
		END AS ip_address,
		ul.image_count,
		ul.image_size,
		ul.image_input_size,
		ul.image_output_size,
		ul.image_size_source,
		ul.image_size_breakdown,
		ul.video_count,
		ul.video_resolution,
		ul.video_duration_seconds,
		ul.service_tier,
		ul.reasoning_effort,
		ul.requested_reasoning_effort,
		ul.inbound_endpoint,
		ul.upstream_endpoint,
		ul.cache_ttl_overridden,
		ul.long_context_billing_applied,
		ul.channel_id,
		ul.model_mapping_chain,
		ul.billing_tier,
		ul.billing_mode,
		ul.account_stats_cost,
		ul.request_timing,
		ul.upstream_request_id,
		ul.session_id,
		ul.native_compaction_v2,
		ul.cache_creation_30m_tokens,
		ul.cache_creation_12h_tokens,
		ul.created_at,
		'success'::text AS request_kind,
		NULL::integer AS status_code,
		NULL::text AS error_message,
		NULL::text AS error_phase,
		NULL::text AS error_severity,
		NULL::text AS request_source,
		COALESCE(NULLIF(TRIM(ul.requested_model), ''), ul.model) AS sort_model,
		ul.request_id AS link_key
	FROM usage_logs ul

	UNION ALL

	SELECT
		-o.id AS id,
		COALESCE(o.user_id, 0) AS user_id,
		COALESCE(o.api_key_id, 0) AS api_key_id,
		COALESCE(o.account_id, 0) AS account_id,
		COALESCE(NULLIF(o.request_id, ''), NULLIF(o.client_request_id, ''), '') AS request_id,
		COALESCE(NULLIF(o.requested_model, ''), NULLIF(o.model, ''), NULLIF(o.upstream_model, ''), '') AS model,
		NULLIF(o.requested_model, '') AS requested_model,
		NULLIF(o.upstream_model, '') AS upstream_model,
		NULL::text AS upstream_response_model,
		NULL::boolean AS upstream_model_mismatch,
		o.group_id,
		NULL::bigint AS subscription_id,
		0 AS input_tokens,
		0 AS output_tokens,
		0 AS cache_creation_tokens,
		0 AS cache_read_tokens,
		0 AS cache_creation_5m_tokens,
		0 AS cache_creation_1h_tokens,
		0 AS image_output_tokens,
		0::numeric AS image_output_cost,
		0 AS image_input_tokens,
		0::numeric AS image_input_cost,
		0::numeric AS input_cost,
		0::numeric AS output_cost,
		0::numeric AS cache_creation_cost,
		0::numeric AS cache_read_cost,
		0::numeric AS total_cost,
		0::numeric AS actual_cost,
		1::numeric AS rate_multiplier,
		NULL::numeric AS account_rate_multiplier,
		0::smallint AS billing_type,
		COALESCE(o.request_type, 0)::smallint AS request_type,
		COALESCE(o.stream, false) AS stream,
		false AS openai_ws_mode,
		o.duration_ms,
		COALESCE(o.time_to_first_token_ms::integer, NULL) AS first_token_ms,
		NULLIF(o.user_agent, '') AS user_agent,
		CASE
			WHEN o.client_ip IS NULL OR o.client_ip::text = '' THEN NULL::text
			ELSE o.client_ip::text
		END AS ip_address,
		0 AS image_count,
		NULL::text AS image_size,
		NULL::text AS image_input_size,
		NULL::text AS image_output_size,
		NULL::text AS image_size_source,
		NULL::jsonb AS image_size_breakdown,
		0 AS video_count,
		NULL::text AS video_resolution,
		NULL::integer AS video_duration_seconds,
		NULL::text AS service_tier,
		NULL::text AS reasoning_effort,
		NULL::text AS requested_reasoning_effort,
		NULLIF(o.inbound_endpoint, '') AS inbound_endpoint,
		NULLIF(o.upstream_endpoint, '') AS upstream_endpoint,
		false AS cache_ttl_overridden,
		false AS long_context_billing_applied,
		NULL::bigint AS channel_id,
		NULL::text AS model_mapping_chain,
		NULL::text AS billing_tier,
		NULL::text AS billing_mode,
		NULL::numeric AS account_stats_cost,
		o.request_timing,
		NULL::text AS upstream_request_id,
		NULL::text AS session_id,
		false AS native_compaction_v2,
		0 AS cache_creation_30m_tokens,
		0 AS cache_creation_12h_tokens,
		o.created_at,
		'error'::text AS request_kind,
		o.status_code,
		NULLIF(o.error_message, '') AS error_message,
		NULLIF(o.error_phase, '') AS error_phase,
		NULLIF(o.severity, '') AS error_severity,
		NULL::text AS request_source,
		COALESCE(NULLIF(TRIM(o.requested_model), ''), NULLIF(TRIM(o.model), ''), NULLIF(TRIM(o.upstream_model), '')) AS sort_model,
		NULLIF(o.client_request_id, '') AS link_key
	FROM ops_error_logs o
	WHERE COALESCE(o.status_code, 0) >= 400
		AND NOT EXISTS (
			SELECT 1
			FROM playground_request_links pl
			JOIN playground_run_traces pt ON pt.id = pl.trace_id
			WHERE pl.ops_client_request_id = o.client_request_id
				AND pl.ops_client_request_id <> ''
				AND pt.status IN ('failed', 'canceled')
		)

	UNION ALL

	SELECT
		-(` + usageRunRowIDOffsetSQL + ` + t.id) AS id,
		t.user_id,
		COALESCE(t.api_key_id, 0) AS api_key_id,
		0::bigint AS account_id,
		'run:' || t.run_id AS request_id,
		t.model,
		NULLIF(t.model, '') AS requested_model,
		NULL::text AS upstream_model,
		NULL::text AS upstream_response_model,
		NULL::boolean AS upstream_model_mismatch,
		t.group_id,
		NULL::bigint AS subscription_id,
		0 AS input_tokens,
		0 AS output_tokens,
		0 AS cache_creation_tokens,
		0 AS cache_read_tokens,
		0 AS cache_creation_5m_tokens,
		0 AS cache_creation_1h_tokens,
		0 AS image_output_tokens,
		0::numeric AS image_output_cost,
		0 AS image_input_tokens,
		0::numeric AS image_input_cost,
		0::numeric AS input_cost,
		0::numeric AS output_cost,
		0::numeric AS cache_creation_cost,
		0::numeric AS cache_read_cost,
		0::numeric AS total_cost,
		0::numeric AS actual_cost,
		1::numeric AS rate_multiplier,
		NULL::numeric AS account_rate_multiplier,
		0::smallint AS billing_type,
		0::smallint AS request_type,
		false AS stream,
		false AS openai_ws_mode,
		t.duration_ms::integer AS duration_ms,
		NULL::integer AS first_token_ms,
		NULL::text AS user_agent,
		NULL::text AS ip_address,
		0 AS image_count,
		NULL::text AS image_size,
		NULL::text AS image_input_size,
		NULL::text AS image_output_size,
		NULL::text AS image_size_source,
		NULL::jsonb AS image_size_breakdown,
		0 AS video_count,
		NULL::text AS video_resolution,
		NULL::integer AS video_duration_seconds,
		NULL::text AS service_tier,
		NULL::text AS reasoning_effort,
		NULL::text AS requested_reasoning_effort,
		NULL::text AS inbound_endpoint,
		NULL::text AS upstream_endpoint,
		false AS cache_ttl_overridden,
		false AS long_context_billing_applied,
		NULL::bigint AS channel_id,
		NULL::text AS model_mapping_chain,
		NULL::text AS billing_tier,
		NULL::text AS billing_mode,
		NULL::numeric AS account_stats_cost,
		NULL::jsonb AS request_timing,
		NULL::text AS upstream_request_id,
		NULL::text AS session_id,
		false AS native_compaction_v2,
		0 AS cache_creation_30m_tokens,
		0 AS cache_creation_12h_tokens,
		t.created_at,
		'error'::text AS request_kind,
		t.gateway_status AS status_code,
		NULLIF(t.error_message, '') AS error_message,
		NULLIF(t.failure_stage, '') AS error_phase,
		NULL::text AS error_severity,
		t.source AS request_source,
		t.model AS sort_model,
		NULL::text AS link_key
	FROM playground_run_traces t
	WHERE t.status IN ('failed', 'canceled')
	`
}

func adminUsageOrderBy(params pagination.PaginationParams) string {
	sortBy := strings.ToLower(strings.TrimSpace(params.SortBy))
	sortOrder := strings.ToUpper(params.NormalizedSortOrder(pagination.SortOrderDesc))

	column := "created_at"
	if sortBy == "model" {
		column = "sort_model"
	}
	// Merged ids are unique, so they settle the remaining ties and OFFSET
	// pages neither repeat nor skip rows.
	return fmt.Sprintf("%s %s, request_kind %s, request_id %s, id %s", column, sortOrder, sortOrder, sortOrder, sortOrder)
}

func (r *usageLogRepository) queryAdminMergedUsageLogs(ctx context.Context, query string, args ...any) (logs []service.UsageLog, err error) {
	rows, err := r.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			logs = nil
		}
	}()

	logs = make([]service.UsageLog, 0)
	for rows.Next() {
		log, scanErr := scanAdminMergedUsageLog(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		logs = append(logs, *log)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return logs, nil
}

// scanAdminMergedUsageLog reads the usage columns with scanUsageLog, then the
// merged-only columns that follow them.
func scanAdminMergedUsageLog(scanner interface{ Scan(...any) error }) (*service.UsageLog, error) {
	var (
		requestKind   string
		statusCode    sql.NullInt64
		errorMessage  sql.NullString
		errorPhase    sql.NullString
		errorSeverity sql.NullString
		requestSource sql.NullString
	)
	log, err := scanUsageLog(trailingColumnsScanner{
		scanner:  scanner,
		trailing: []any{&requestKind, &statusCode, &errorMessage, &errorPhase, &errorSeverity, &requestSource},
	})
	if err != nil {
		return nil, err
	}
	log.RequestKind = requestKind
	log.StatusCode = nullIntPtr(statusCode)
	log.ErrorMessage = nullStringPtr(errorMessage)
	log.ErrorPhase = nullStringPtr(errorPhase)
	log.ErrorSeverity = nullStringPtr(errorSeverity)
	log.RequestSource = strings.TrimSpace(requestSource.String)
	return log, nil
}

// trailingColumnsScanner adds destinations for the columns that follow the
// ones a wrapped scan function reads.
type trailingColumnsScanner struct {
	scanner  interface{ Scan(...any) error }
	trailing []any
}

func (s trailingColumnsScanner) Scan(dest ...any) error {
	return s.scanner.Scan(append(dest, s.trailing...)...)
}

func nullIntPtr(v sql.NullInt64) *int {
	if !v.Valid {
		return nil
	}
	i := int(v.Int64)
	return &i
}

func nullStringPtr(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	return strPtr(v.String)
}

func strPtr(v string) *string {
	value := strings.TrimSpace(v)
	return &value
}
