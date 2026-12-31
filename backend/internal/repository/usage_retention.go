package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// Keep the reporting dimensions and calculations in sync with the live side
// of usage_stat_rows. Neither cleanup path stores request IDs, IPs or traces.
const retentionUsageColumns = `
	u.created_at, user_id, api_key_id, account_id, group_id,
	model, requested_model, upstream_model, upstream_model_mismatch, native_compaction_v2,
	request_type, stream, openai_ws_mode, billing_type, billing_mode, inbound_endpoint, upstream_endpoint,
	ARRAY(SELECT DISTINCT l.source::text FROM playground_request_links l
	      WHERE l.usage_request_id = u.request_id ORDER BY 1) AS linked_sources,
	(actual_cost > 0 OR total_cost > 0 OR COALESCE(account_stats_cost,0) > 0
	 OR input_tokens > 0 OR output_tokens > 0 OR cache_creation_tokens > 0 OR cache_read_tokens > 0
	 OR image_input_tokens > 0 OR image_output_tokens > 0 OR COALESCE(image_count,0) > 0 OR video_count > 0) AS meaningful,
	input_tokens, output_tokens, cache_creation_tokens, cache_read_tokens, image_count,
	total_cost, actual_cost, COALESCE(account_stats_cost, total_cost) * COALESCE(account_rate_multiplier, 1) AS account_cost,
	duration_ms`

// Quarter-hour boundaries preserve calendar days and hourly charts even for
// time zones with fractional UTC offsets. Separate charged, meaningful and
// legacy image requests so their existing filters also work after compaction.
const insertUsageRollups = `, saved AS (
	INSERT INTO usage_retention_rollups (
		first_used_at, last_used_at, user_id, api_key_id, account_id, group_id,
		model, requested_model, upstream_model, upstream_model_mismatch, native_compaction_v2,
		request_type, stream, openai_ws_mode, billing_type, billing_mode, inbound_endpoint, upstream_endpoint,
		linked_sources, meaningful, request_count, input_tokens, output_tokens, cache_creation_tokens,
		cache_read_tokens, image_count, total_cost, actual_cost, account_cost, total_duration_ms, duration_count
	)
	SELECT MIN(created_at), MAX(created_at), user_id, api_key_id, account_id, group_id,
		model, requested_model, upstream_model, upstream_model_mismatch, native_compaction_v2,
		request_type, stream, openai_ws_mode, billing_type, billing_mode, inbound_endpoint, upstream_endpoint,
		linked_sources, meaningful, COUNT(*), SUM(input_tokens), SUM(output_tokens), SUM(cache_creation_tokens),
		SUM(cache_read_tokens), COALESCE(SUM(image_count), 0), SUM(total_cost), SUM(actual_cost), SUM(account_cost),
		COALESCE(SUM(duration_ms), 0), COUNT(duration_ms)
	FROM expired
	GROUP BY date_bin('15 minutes', created_at, TIMESTAMPTZ 'epoch'),
		user_id, api_key_id, account_id, group_id, model, requested_model, upstream_model,
		upstream_model_mismatch, native_compaction_v2, request_type, stream, openai_ws_mode,
		billing_type, billing_mode, inbound_endpoint, upstream_endpoint, linked_sources, meaningful,
		(actual_cost > 0), (COALESCE(image_count, 0) > 0)
	RETURNING last_used_at, group_id, request_count, input_tokens, output_tokens, cache_creation_tokens,
		cache_read_tokens, total_cost, actual_cost, account_cost, total_duration_ms
), daily AS (
	SELECT (last_used_at AT TIME ZONE $1::text)::date AS bucket_date, COALESCE(group_id, 0) AS group_id,
		SUM(request_count) AS total_requests, SUM(input_tokens) AS input_tokens, SUM(output_tokens) AS output_tokens,
		SUM(cache_creation_tokens) AS cache_creation_tokens, SUM(cache_read_tokens) AS cache_read_tokens,
		SUM(total_cost) AS total_cost, SUM(actual_cost) AS actual_cost, SUM(account_cost) AS account_cost,
		SUM(total_duration_ms) AS total_duration_ms
	FROM saved
	GROUP BY 1, 2
), merged AS (
	INSERT INTO usage_retention_daily AS d (bucket_date, group_id, total_requests, input_tokens, output_tokens,
		cache_creation_tokens, cache_read_tokens, total_cost, actual_cost, account_cost, total_duration_ms)
	SELECT * FROM daily ORDER BY bucket_date, group_id
	ON CONFLICT (bucket_date, group_id) DO UPDATE SET
		total_requests = d.total_requests + EXCLUDED.total_requests,
		input_tokens = d.input_tokens + EXCLUDED.input_tokens,
		output_tokens = d.output_tokens + EXCLUDED.output_tokens,
		cache_creation_tokens = d.cache_creation_tokens + EXCLUDED.cache_creation_tokens,
		cache_read_tokens = d.cache_read_tokens + EXCLUDED.cache_read_tokens,
		total_cost = d.total_cost + EXCLUDED.total_cost,
		actual_cost = d.actual_cost + EXCLUDED.actual_cost,
		account_cost = d.account_cost + EXCLUDED.account_cost,
		total_duration_ms = d.total_duration_ms + EXCLUDED.total_duration_ms
)
SELECT COALESCE(SUM(total_requests), 0) FROM daily`

// Only rows actually removed by this statement contribute to the archive. A
// failing insert rolls back the delete, and a retry cannot count a row twice.
func (r *dashboardAggregationRepository) cleanupUsageLogsBatches(ctx context.Context, cutoff time.Time) error {
	const query = `
		WITH victims AS (
			SELECT tableoid, ctid
			FROM usage_logs
			WHERE created_at < $2
			ORDER BY created_at ASC, id ASC
			LIMIT $3
			FOR UPDATE
		), expired AS (
			DELETE FROM usage_logs u USING victims v
			WHERE u.tableoid = v.tableoid AND u.ctid = v.ctid
			  AND u.created_at < $2
			  -- Enable a bounded TID scan. The join above still checks the
			  -- partition because different children can have the same ctid.
			  AND u.ctid = ANY(ARRAY(SELECT ctid FROM victims))
			RETURNING ` + retentionUsageColumns + `
		)` + insertUsageRollups
	args := []any{service.GroupUsageTimezoneName(), cutoff.UTC(), usageLogsCleanupBatchSize}
	for {
		var deleted int64
		if err := scanSingleRow(ctx, r.sql, query, args, &deleted); err != nil {
			return fmt.Errorf("archive expired usage logs: %w", err)
		}
		if deleted < usageLogsCleanupBatchSize {
			return nil
		}
	}
}
