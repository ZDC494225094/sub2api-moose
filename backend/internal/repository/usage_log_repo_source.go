package repository

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

// Call source (调用来源) of usage records. Playground and canvas runs link
// each gateway call to their ledger row in playground_request_links; canvas
// calls also use canvas-managed keys. Everything else is an API call.

var usageRunRowIDOffsetSQL = strconv.FormatInt(service.UsageRunRowIDOffset, 10)

func usageLogColumn(alias, name string) string {
	if alias == "" {
		return name
	}
	return alias + "." + name
}

func usageLogCanvasKeyExists(apiKeyColumn string, args []any) (string, []any) {
	prefixArg := fmt.Sprintf("$%d", len(args)+1)
	args = append(args, service.CanvasManagedAPIKeyNamePrefix)
	return fmt.Sprintf("EXISTS (SELECT 1 FROM api_keys source_key WHERE source_key.id = %s AND LEFT(source_key.name, LENGTH(%s)) = %s)", apiKeyColumn, prefixArg, prefixArg), args
}

// usageLinkExists matches a call-source link by one of its keys; source ""
// matches any source.
func usageLinkExists(linkColumn, keyExpr, source string) string {
	condition := fmt.Sprintf("EXISTS (SELECT 1 FROM playground_request_links source_link WHERE source_link.%s = %s", linkColumn, keyExpr)
	if source != "" {
		condition += " AND source_link.source = '" + source + "'"
	}
	return condition + ")"
}

// appendUsageLogSourceWhereCondition applies the legacy canvas switch and the
// call-source filter to a usage_logs query.
func appendUsageLogSourceWhereCondition(conditions []string, args []any, source usagestats.SourceFilter, alias string) ([]string, []any) {
	return appendUsageSourceWhereCondition(conditions, args, source, alias, func(name string) string {
		return usageLinkExists("usage_request_id", usageLogColumn(alias, "request_id"), name)
	})
}

// Statistics retain the set of linked sources, without the request ID.
func appendUsageStatsSourceWhereCondition(conditions []string, args []any, source usagestats.SourceFilter, alias string) ([]string, []any) {
	column := usageLogColumn(alias, "linked_sources")
	return appendUsageSourceWhereCondition(conditions, args, source, alias, func(name string) string {
		if name == "" {
			return "(cardinality(" + column + ") > 0)"
		}
		return "'" + name + "' = ANY(" + column + ")"
	})
}

func appendUsageSourceWhereCondition(conditions []string, args []any, source usagestats.SourceFilter, alias string, linked func(string) string) ([]string, []any) {
	conditions, args = appendUsageLogCanvasManagedWhereCondition(conditions, args, source.CanvasManaged, alias)
	if source.RequestSource == "" {
		return conditions, args
	}
	var canvasKey string
	switch source.RequestSource {
	case usagestats.RequestSourcePlayground:
		conditions = append(conditions, linked(usagestats.RequestSourcePlayground))
	case usagestats.RequestSourceCanvas:
		canvasKey, args = usageLogCanvasKeyExists(usageLogColumn(alias, "api_key_id"), args)
		conditions = append(conditions, "("+canvasKey+" OR "+linked(usagestats.RequestSourceCanvas)+")")
	case usagestats.RequestSourceAPI:
		canvasKey, args = usageLogCanvasKeyExists(usageLogColumn(alias, "api_key_id"), args)
		conditions = append(conditions, "NOT "+canvasKey, "NOT "+linked(""))
	default:
		conditions = append(conditions, "FALSE")
	}
	return conditions, args
}

func appendUsageStatsSourceQueryFilter(query string, args []any, source usagestats.SourceFilter, alias string) (string, []any) {
	conditions, args := appendUsageStatsSourceWhereCondition(nil, args, source, alias)
	for _, condition := range conditions {
		query += " AND " + condition
	}
	return query, args
}

// adminMergedLinked matches usage and gateway error rows of the merged admin
// listing by their link key; run rows carry request_source themselves.
func adminMergedLinked(source string) string {
	return "((request_kind = 'success' AND " + usageLinkExists("usage_request_id", "link_key", source) + ")" +
		" OR (request_kind = 'error' AND link_key IS NOT NULL AND " + usageLinkExists("ops_client_request_id", "link_key", source) + "))"
}

// appendAdminMergedSourceCondition filters the admin merged listing.
func appendAdminMergedSourceCondition(conditions []string, args []any, source usagestats.SourceFilter) ([]string, []any) {
	var canvasKey string
	if source.CanvasManaged != nil {
		canvasKey, args = usageLogCanvasKeyExists("api_key_id", args)
		if *source.CanvasManaged {
			conditions = append(conditions, "(request_source = 'canvas' OR (request_source IS NULL AND ("+canvasKey+" OR "+adminMergedLinked(usagestats.RequestSourceCanvas)+")))")
		} else {
			conditions = append(conditions, "(request_source IS NULL OR request_source <> 'canvas')", "NOT "+canvasKey, "NOT "+adminMergedLinked(usagestats.RequestSourceCanvas))
		}
	}
	switch source.RequestSource {
	case "":
	case usagestats.RequestSourcePlayground:
		conditions = append(conditions, "(request_source = 'playground' OR (request_source IS NULL AND "+adminMergedLinked(usagestats.RequestSourcePlayground)+"))")
	case usagestats.RequestSourceCanvas:
		canvasKey, args = usageLogCanvasKeyExists("api_key_id", args)
		conditions = append(conditions, "(request_source = 'canvas' OR (request_source IS NULL AND ("+canvasKey+" OR "+adminMergedLinked(usagestats.RequestSourceCanvas)+")))")
	case usagestats.RequestSourceAPI:
		canvasKey, args = usageLogCanvasKeyExists("api_key_id", args)
		conditions = append(conditions, "request_source IS NULL", "NOT "+canvasKey, "NOT "+adminMergedLinked(""))
	default:
		conditions = append(conditions, "FALSE")
	}
	return conditions, args
}

// isUsageRunRowID reports whether a merged row id stands for a run.
func isUsageRunRowID(id int64) bool {
	return id <= -service.UsageRunRowIDOffset
}

// hydrateUsageLogSources labels each row with its call source: a link to a
// playground / canvas run, else a canvas-managed key, else an API call.
func (r *usageLogRepository) hydrateUsageLogSources(ctx context.Context, logs []service.UsageLog) error {
	if len(logs) == 0 {
		return nil
	}
	usageIDs := make([]string, 0, len(logs))
	opsIDs := make([]int64, 0)
	for i := range logs {
		switch {
		case logs[i].RequestSource != "":
		case logs[i].RequestKind == "error":
			if logs[i].ID < 0 && !isUsageRunRowID(logs[i].ID) {
				opsIDs = append(opsIDs, -logs[i].ID)
			}
		default:
			if id := strings.TrimSpace(logs[i].RequestID); id != "" {
				usageIDs = append(usageIDs, id)
			}
		}
	}
	byUsageID := map[string]string{}
	if len(usageIDs) > 0 {
		if err := r.scanSourcePairs(ctx, `
SELECT usage_request_id, MIN(source)
FROM playground_request_links
WHERE usage_request_id = ANY($1)
GROUP BY usage_request_id`, pq.Array(usageIDs), func(key, source string) {
			byUsageID[key] = source
		}); err != nil {
			return err
		}
	}
	byOpsID := map[string]string{}
	if len(opsIDs) > 0 {
		if err := r.scanSourcePairs(ctx, `
SELECT o.id::text, MIN(l.source)
FROM ops_error_logs o
JOIN playground_request_links l ON l.ops_client_request_id = o.client_request_id
WHERE o.id = ANY($1) AND o.client_request_id <> ''
GROUP BY o.id`, pq.Array(opsIDs), func(key, source string) {
			byOpsID[key] = source
		}); err != nil {
			return err
		}
	}
	for i := range logs {
		if logs[i].RequestSource != "" {
			continue
		}
		var source string
		if logs[i].RequestKind == "error" {
			source = byOpsID[strconv.FormatInt(-logs[i].ID, 10)]
		} else {
			source = byUsageID[strings.TrimSpace(logs[i].RequestID)]
		}
		switch {
		case source != "":
			logs[i].RequestSource = source
		case logs[i].APIKey != nil && service.IsCanvasManagedAPIKey(logs[i].APIKey):
			logs[i].RequestSource = usagestats.RequestSourceCanvas
		default:
			logs[i].RequestSource = usagestats.RequestSourceAPI
		}
	}
	return nil
}

func (r *usageLogRepository) scanSourcePairs(ctx context.Context, query string, arg any, set func(key, source string)) error {
	rows, err := r.sql.QueryContext(ctx, query, arg)
	if err != nil {
		return fmt.Errorf("load usage call sources: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var key, source string
		if err := rows.Scan(&key, &source); err != nil {
			return err
		}
		set(key, source)
	}
	return rows.Err()
}

// hydrateUsageRunInfo fills the run diagnosis of run rows that came from the
// admin merged listing.
func (r *usageLogRepository) hydrateUsageRunInfo(ctx context.Context, logs []service.UsageLog) error {
	ids := make([]int64, 0)
	for i := range logs {
		if logs[i].Run == nil && isUsageRunRowID(logs[i].ID) {
			ids = append(ids, -logs[i].ID-service.UsageRunRowIDOffset)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	traces, err := r.loadRunTraces(ctx, 0, ids)
	if err != nil {
		return err
	}
	byID := make(map[int64]*service.PlaygroundRunTrace, len(traces))
	for i := range traces {
		byID[traces[i].ID] = &traces[i]
	}
	for i := range logs {
		if logs[i].Run != nil || !isUsageRunRowID(logs[i].ID) {
			continue
		}
		if trace, ok := byID[-logs[i].ID-service.UsageRunRowIDOffset]; ok {
			logs[i].Run = usageRunInfoFromTrace(trace)
		}
	}
	return nil
}

// usageRunMergeAllowed reports whether failed playground / canvas runs are
// listed next to the user's usage rows. Runs have no request type, billing,
// IP or account dimension, and are never API calls.
func usageRunMergeAllowed(filters UsageLogFilters) bool {
	if !filters.IncludeRuns || filters.UserID <= 0 {
		return false
	}
	if filters.RequestType != nil || filters.Stream != nil || filters.BillingType != nil || filters.BillingMode != "" ||
		filters.NativeCompactionV2 != nil || filters.UpstreamModelMismatch != nil || strings.TrimSpace(filters.RequestID) != "" ||
		strings.TrimSpace(filters.IPAddress) != "" || filters.AccountID > 0 {
		return false
	}
	switch filters.RequestSource {
	case "", usagestats.RequestSourcePlayground, usagestats.RequestSourceCanvas:
	default:
		return false
	}
	return filters.CanvasManaged == nil || *filters.CanvasManaged
}

// usageRunWhere builds the playground_run_traces conditions matching a usage
// query; placeholders continue after the usage query's arguments.
func usageRunWhere(filters UsageLogFilters, args []any) (string, []any) {
	conditions := []string{"t.status IN ('failed', 'canceled')"}
	add := func(clause string, value any) {
		args = append(args, value)
		conditions = append(conditions, fmt.Sprintf(clause, len(args)))
	}
	add("t.user_id = $%d", filters.UserID)
	if filters.APIKeyID > 0 {
		add("t.api_key_id = $%d", filters.APIKeyID)
	}
	if filters.GroupID > 0 {
		add("t.group_id = $%d", filters.GroupID)
	}
	if model := strings.TrimSpace(filters.Model); model != "" {
		add("t.model = $%d", model)
	}
	switch {
	case filters.RequestSource == usagestats.RequestSourcePlayground:
		conditions = append(conditions, "t.source = 'playground'")
	case filters.RequestSource == usagestats.RequestSourceCanvas, filters.CanvasManaged != nil && *filters.CanvasManaged:
		conditions = append(conditions, "t.source = 'canvas'")
	}
	if filters.StartTime != nil {
		add("t.created_at >= $%d", *filters.StartTime)
	}
	if filters.EndTime != nil {
		add("t.created_at < $%d", *filters.EndTime)
	}
	return " WHERE " + strings.Join(conditions, " AND "), args
}

func usageMergedOrderBy(params pagination.PaginationParams) string {
	sortOrder := strings.ToUpper(params.NormalizedSortOrder(pagination.SortOrderDesc))
	if strings.EqualFold(strings.TrimSpace(params.SortBy), "model") {
		return fmt.Sprintf("sort_model %s, created_at %s, row_kind %s, row_id %s", sortOrder, sortOrder, sortOrder, sortOrder)
	}
	return fmt.Sprintf("created_at %s, row_kind %s, row_id %s", sortOrder, sortOrder, sortOrder)
}

// listUsageLogsWithRuns pages a user's usage rows together with their failed
// playground / canvas runs. It pages over (kind, id) keys first, then loads
// the full rows with the regular scanners.
func (r *usageLogRepository) listUsageLogsWithRuns(ctx context.Context, whereClause string, args []any, filters UsageLogFilters, params pagination.PaginationParams) ([]service.UsageLog, *pagination.PaginationResult, error) {
	runWhere, allArgs := usageRunWhere(filters, append([]any(nil), args...))

	var total int64
	countQuery := "SELECT (SELECT COUNT(*) FROM usage_logs " + whereClause + ") + (SELECT COUNT(*) FROM playground_run_traces t" + runWhere + ")"
	if err := scanSingleRow(ctx, r.sql, countQuery, allArgs, &total); err != nil {
		return nil, nil, err
	}
	if total == 0 {
		return []service.UsageLog{}, paginationResultFromTotal(0, params), nil
	}

	keysQuery := fmt.Sprintf(`
WITH merged AS (
    SELECT id AS row_id, 'usage'::text AS row_kind, created_at, COALESCE(NULLIF(TRIM(requested_model), ''), model) AS sort_model
    FROM usage_logs %s
    UNION ALL
    SELECT t.id AS row_id, 'run'::text AS row_kind, t.created_at, t.model AS sort_model
    FROM playground_run_traces t%s
)
SELECT row_kind, row_id FROM merged ORDER BY %s LIMIT $%d OFFSET $%d`, whereClause, runWhere, usageMergedOrderBy(params), len(allArgs)+1, len(allArgs)+2)
	keyArgs := append(append([]any(nil), allArgs...), params.Limit(), params.Offset())
	rows, err := r.sql.QueryContext(ctx, keysQuery, keyArgs...)
	if err != nil {
		return nil, nil, err
	}
	type rowKey struct {
		kind string
		id   int64
	}
	keys := make([]rowKey, 0, params.Limit())
	var usageIDs, traceIDs []int64
	for rows.Next() {
		var key rowKey
		if err := rows.Scan(&key.kind, &key.id); err != nil {
			_ = rows.Close()
			return nil, nil, err
		}
		keys = append(keys, key)
		if key.kind == "run" {
			traceIDs = append(traceIDs, key.id)
		} else {
			usageIDs = append(usageIDs, key.id)
		}
	}
	if err := rows.Close(); err != nil {
		return nil, nil, err
	}

	usageByID := map[int64]service.UsageLog{}
	if len(usageIDs) > 0 {
		logs, err := r.queryUsageLogs(ctx, "SELECT "+usageLogSelectColumns+" FROM usage_logs WHERE id = ANY($1)", pq.Array(usageIDs))
		if err != nil {
			return nil, nil, err
		}
		for _, log := range logs {
			usageByID[log.ID] = log
		}
	}
	runByID := map[int64]service.UsageLog{}
	if len(traceIDs) > 0 {
		traces, err := r.loadRunTraces(ctx, filters.UserID, traceIDs)
		if err != nil {
			return nil, nil, err
		}
		for i := range traces {
			runByID[traces[i].ID] = usageLogFromRunTrace(&traces[i])
		}
	}
	out := make([]service.UsageLog, 0, len(keys))
	for _, key := range keys {
		byID := usageByID
		if key.kind == "run" {
			byID = runByID
		}
		if log, ok := byID[key.id]; ok {
			out = append(out, log)
		}
	}
	return out, paginationResultFromTotal(total, params), nil
}

// loadRunTraces loads ledger rows by id; userID 0 loads any user's rows.
func (r *usageLogRepository) loadRunTraces(ctx context.Context, userID int64, ids []int64) ([]service.PlaygroundRunTrace, error) {
	query := playgroundTraceSelectColumns + ` WHERE t.id = ANY($1)`
	args := []any{pq.Array(ids)}
	if userID > 0 {
		query += ` AND t.user_id = $2`
		args = append(args, userID)
	}
	rows, err := r.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make([]service.PlaygroundRunTrace, 0, len(ids))
	for rows.Next() {
		trace, err := scanPlaygroundTrace(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *trace)
	}
	return out, rows.Err()
}

func usageRunInfoFromTrace(trace *service.PlaygroundRunTrace) *service.UsageRunInfo {
	return &service.UsageRunInfo{
		TraceID:        trace.ID,
		RunID:          trace.RunID,
		Mode:           trace.Mode,
		Status:         trace.Status,
		FailureStage:   trace.FailureStage,
		UpstreamState:  trace.UpstreamState,
		ErrorCategory:  trace.ErrorCategory,
		UpstreamStatus: trace.UpstreamStatus,
		RequestCount:   trace.RequestCount,
	}
}

// usageLogFromRunTrace renders a failed run as a usage record row.
func usageLogFromRunTrace(trace *service.PlaygroundRunTrace) service.UsageLog {
	log := service.UsageLog{
		ID:             service.UsageRunRowID(trace.ID),
		RequestKind:    "error",
		RequestSource:  trace.Source,
		UserID:         trace.UserID,
		RequestID:      "run:" + trace.RunID,
		Model:          trace.Model,
		RequestedModel: trace.Model,
		GroupID:        trace.GroupID,
		RateMultiplier: 1,
		CreatedAt:      trace.CreatedAt,
		StatusCode:     trace.GatewayStatus,
		Run:            usageRunInfoFromTrace(trace),
	}
	if trace.APIKeyID != nil {
		log.APIKeyID = *trace.APIKeyID
	}
	if message := strings.TrimSpace(trace.ErrorMessage); message != "" {
		log.ErrorMessage = &message
	}
	if stage := strings.TrimSpace(trace.FailureStage); stage != "" {
		log.ErrorPhase = &stage
	}
	if trace.DurationMs != nil {
		duration := int(*trace.DurationMs)
		log.DurationMs = &duration
	}
	return log
}
