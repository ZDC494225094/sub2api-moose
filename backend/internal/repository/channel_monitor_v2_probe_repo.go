package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

type channelMonitorV2ProbeRepository struct {
	db *sql.DB
}

func NewChannelMonitorV2ProbeRepository(db *sql.DB) service.ChannelMonitorV2ProbeRepository {
	return &channelMonitorV2ProbeRepository{db: db}
}

func (r *channelMonitorV2ProbeRepository) GetConfig(ctx context.Context) (*service.ChannelMonitorV2ProbeConfig, error) {
	cfg := service.DefaultChannelMonitorV2ProbeConfig()
	var (
		probeUserID sql.NullInt64
		updatedBy   sql.NullInt64
		rawTargets  []byte
	)
	err := r.db.QueryRowContext(ctx, `
SELECT version, enabled, interval_minutes, probe_user_id, mark_results, targets, updated_at, updated_by
FROM channel_monitor_v2_probe_config WHERE id = 1`).Scan(
		&cfg.Version, &cfg.Enabled, &cfg.IntervalMinutes, &probeUserID, &cfg.MarkResults, &rawTargets, &cfg.UpdatedAt, &updatedBy,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return &cfg, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get channel monitor v2 probe config: %w", err)
	}
	if probeUserID.Valid {
		id := probeUserID.Int64
		cfg.ProbeUserID = &id
	}
	if updatedBy.Valid {
		id := updatedBy.Int64
		cfg.UpdatedBy = &id
	}
	cfg.Targets = []service.ChannelMonitorV2ProbeTarget{}
	if len(rawTargets) > 0 {
		if err := json.Unmarshal(rawTargets, &cfg.Targets); err != nil {
			return nil, fmt.Errorf("decode channel monitor v2 probe targets: %w", err)
		}
	}
	return &cfg, nil
}

func (r *channelMonitorV2ProbeRepository) UpdateConfig(ctx context.Context, cfg service.ChannelMonitorV2ProbeConfig, expectedVersion int) (*service.ChannelMonitorV2ProbeConfig, error) {
	targets := cfg.Targets
	if targets == nil {
		targets = []service.ChannelMonitorV2ProbeTarget{}
	}
	rawTargets, err := json.Marshal(targets)
	if err != nil {
		return nil, err
	}
	var probeUserID any
	if cfg.ProbeUserID != nil {
		probeUserID = *cfg.ProbeUserID
	}
	var updatedBy any
	if cfg.UpdatedBy != nil {
		updatedBy = *cfg.UpdatedBy
	}
	// Seed the row for deployments that ran the migration's INSERT on another
	// database state; the optimistic version check below still applies.
	if _, err := r.db.ExecContext(ctx, `INSERT INTO channel_monitor_v2_probe_config (id) VALUES (1) ON CONFLICT (id) DO NOTHING`); err != nil {
		return nil, err
	}
	result, err := r.db.ExecContext(ctx, `
UPDATE channel_monitor_v2_probe_config
SET version = version + 1, enabled = $1, interval_minutes = $2, probe_user_id = $3,
    targets = $4, updated_at = NOW(), updated_by = $5, mark_results = $7
WHERE id = 1 AND version = $6`,
		cfg.Enabled, cfg.IntervalMinutes, probeUserID, rawTargets, updatedBy, expectedVersion, cfg.MarkResults)
	if err != nil {
		return nil, fmt.Errorf("update channel monitor v2 probe config: %w", err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return nil, service.ErrChannelMonitorV2ProbeConfigConflict
	}
	return r.GetConfig(ctx)
}

func (r *channelMonitorV2ProbeRepository) InsertResult(ctx context.Context, result *service.ChannelMonitorV2ProbeResult) (int64, error) {
	if result == nil {
		return 0, errors.New("nil probe result")
	}
	trigger := result.Trigger
	if trigger == "" {
		trigger = service.ChannelMonitorV2ProbeTriggerSchedule
	}
	var id int64
	err := r.db.QueryRowContext(ctx, `
INSERT INTO channel_monitor_v2_probe_results (
    bucket_start, created_at, platform, group_id, model, trigger, outcome, upstream_state,
    http_status, upstream_status, error_category, error_message, ttft_ms, duration_ms,
    input_tokens, output_tokens
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
RETURNING id`,
		result.BucketStart, result.CreatedAt, result.Platform, result.GroupID, result.Model, trigger,
		result.Outcome, result.UpstreamState, nullableIntPtr(result.HTTPStatus), nullableIntPtr(result.UpstreamStatus),
		result.ErrorCategory, result.ErrorMessage, nullableIntPtr(result.TTFTMs), nullableIntPtr(result.DurationMs),
		result.InputTokens, result.OutputTokens,
	).Scan(&id)
	return id, err
}

const channelMonitorV2ProbeResultColumns = `id, bucket_start, created_at, platform, group_id, model, trigger, outcome, upstream_state,
       http_status, upstream_status, error_category, error_message, ttft_ms, duration_ms, input_tokens, output_tokens`

func scanChannelMonitorV2ProbeResult(row interface{ Scan(...any) error }, extra ...any) (service.ChannelMonitorV2ProbeResult, error) {
	var (
		result         service.ChannelMonitorV2ProbeResult
		httpStatus     sql.NullInt64
		upstreamStatus sql.NullInt64
		ttft           sql.NullInt64
		duration       sql.NullInt64
	)
	dest := []any{
		&result.ID, &result.BucketStart, &result.CreatedAt, &result.Platform, &result.GroupID, &result.Model,
		&result.Trigger, &result.Outcome, &result.UpstreamState, &httpStatus, &upstreamStatus,
		&result.ErrorCategory, &result.ErrorMessage, &ttft, &duration, &result.InputTokens, &result.OutputTokens,
	}
	if err := row.Scan(append(dest, extra...)...); err != nil {
		return result, err
	}
	result.HTTPStatus = nullIntToPtr(httpStatus)
	result.UpstreamStatus = nullIntToPtr(upstreamStatus)
	result.TTFTMs = nullIntToPtr(ttft)
	result.DurationMs = nullIntToPtr(duration)
	return result, nil
}

func nullIntToPtr(value sql.NullInt64) *int {
	if !value.Valid {
		return nil
	}
	out := int(value.Int64)
	return &out
}

func (r *channelMonitorV2ProbeRepository) LatestByTarget(ctx context.Context, since time.Time) (map[service.ChannelMonitorV2ProbeTarget]service.ChannelMonitorV2ProbeResult, error) {
	rows, err := r.db.QueryContext(ctx, `
SELECT DISTINCT ON (group_id, model) `+channelMonitorV2ProbeResultColumns+`
FROM channel_monitor_v2_probe_results
WHERE created_at >= $1
ORDER BY group_id, model, created_at DESC`, since)
	if err != nil {
		return nil, fmt.Errorf("load latest probe results: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[service.ChannelMonitorV2ProbeTarget]service.ChannelMonitorV2ProbeResult{}
	for rows.Next() {
		result, err := scanChannelMonitorV2ProbeResult(rows)
		if err != nil {
			return nil, err
		}
		out[service.ChannelMonitorV2ProbeTarget{GroupID: result.GroupID, Model: result.Model}] = result
	}
	return out, rows.Err()
}

func (r *channelMonitorV2ProbeRepository) RecentByTarget(ctx context.Context, since time.Time, perTarget int) (map[service.ChannelMonitorV2ProbeTarget][]service.ChannelMonitorV2ProbeResult, error) {
	if perTarget <= 0 {
		perTarget = 10
	}
	rows, err := r.db.QueryContext(ctx, `
SELECT `+channelMonitorV2ProbeResultColumns+`
FROM (
    SELECT *, ROW_NUMBER() OVER (PARTITION BY group_id, model ORDER BY created_at DESC) AS rn
    FROM channel_monitor_v2_probe_results
    WHERE created_at >= $1
) ranked
WHERE rn <= $2
ORDER BY group_id, model, created_at DESC`, since, perTarget)
	if err != nil {
		return nil, fmt.Errorf("load recent probe results: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[service.ChannelMonitorV2ProbeTarget][]service.ChannelMonitorV2ProbeResult{}
	for rows.Next() {
		result, err := scanChannelMonitorV2ProbeResult(rows)
		if err != nil {
			return nil, err
		}
		key := service.ChannelMonitorV2ProbeTarget{GroupID: result.GroupID, Model: result.Model}
		out[key] = append(out[key], result)
	}
	return out, rows.Err()
}

// HasRealTraffic matches the V2 model key (requested model first) and skips
// the probe account's own requests, so probes never keep themselves busy.
func (r *channelMonitorV2ProbeRepository) HasRealTraffic(ctx context.Context, groupID int64, model string, since time.Time, excludeUserID int64) (bool, error) {
	var busy bool
	err := r.db.QueryRowContext(ctx, `
SELECT EXISTS (
    SELECT 1 FROM usage_logs
    WHERE group_id = $1 AND created_at >= $2 AND user_id <> $3
      AND COALESCE(NULLIF(TRIM(requested_model), ''), model) = $4
) OR EXISTS (
    SELECT 1 FROM ops_error_logs
    WHERE group_id = $1 AND created_at >= $2 AND (user_id IS NULL OR user_id <> $3)
      AND is_count_tokens = FALSE
      AND COALESCE(NULLIF(TRIM(requested_model), ''), model) = $4
)`, groupID, since, excludeUserID, model).Scan(&busy)
	if err != nil {
		return false, fmt.Errorf("check real traffic: %w", err)
	}
	return busy, nil
}

func (r *channelMonitorV2ProbeRepository) FindManagedKeyID(ctx context.Context, userID, groupID int64, name string) (int64, error) {
	var id int64
	err := r.db.QueryRowContext(ctx, `
SELECT id FROM api_keys
WHERE user_id = $1 AND group_id = $2 AND name = $3 AND status = 'active' AND deleted_at IS NULL
ORDER BY id
LIMIT 1`, userID, groupID, name).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

func (r *channelMonitorV2ProbeRepository) GroupInfo(ctx context.Context, ids []int64) (map[int64]service.ChannelMonitorV2ProbeGroupInfo, error) {
	out := map[int64]service.ChannelMonitorV2ProbeGroupInfo{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.db.QueryContext(ctx, `
SELECT id, COALESCE(name, ''), lower(COALESCE(NULLIF(TRIM(platform), ''), 'unknown')), status = 'active'
FROM groups
WHERE id = ANY($1) AND deleted_at IS NULL`, pq.Array(ids))
	if err != nil {
		return nil, fmt.Errorf("load probe groups: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			id   int64
			info service.ChannelMonitorV2ProbeGroupInfo
		)
		if err := rows.Scan(&id, &info.Name, &info.Platform, &info.Active); err != nil {
			return nil, err
		}
		out[id] = info
	}
	return out, rows.Err()
}

func (r *channelMonitorV2ProbeRepository) Prune(ctx context.Context, before time.Time) (int64, error) {
	result, err := r.db.ExecContext(ctx, `DELETE FROM channel_monitor_v2_probe_results WHERE created_at < $1`, before)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// channelMonitorV2ProbeAgg is one (bucket, target, outcome) aggregate.
type channelMonitorV2ProbeAgg struct {
	bucket       time.Time
	platform     string
	groupID      int64
	groupName    string
	model        string
	outcome      string
	count        int64
	ttftSum      int64
	ttftCount    int64
	durationSum  int64
	durCount     int64
	lastAt       time.Time
	lastCategory string
}

// loadProbeAggs reads probe aggregates in the V2 filter scope. Scope rules
// (enabled platforms, configured groups, the viewer's allowed groups) are the
// same channelMonitorV2Where the passive queries use, so a user never sees a
// probe of a group they cannot see.
func (r *channelMonitorV2ProbeRepository) loadProbeAggs(ctx context.Context, filter service.ChannelMonitorV2Filter, cfg service.ChannelMonitorV2Config) ([]channelMonitorV2ProbeAgg, error) {
	if channelMonitorV2RestrictedGroupScopeEmpty(filter, cfg) {
		return nil, nil
	}
	where, args := channelMonitorV2Where(filter, cfg, "p")
	bucket := filter.Bucket
	if bucket <= 0 {
		bucket = 5 * time.Minute
	}
	args = append([]any{fmt.Sprintf("%d seconds", int(bucket.Seconds()))}, args...)
	where = shiftSQLPlaceholders(where, 1)
	query := `
SELECT ` + channelMonitorV2DateBinExpr("p.bucket_start") + `, p.platform, p.group_id, COALESCE(g.name, ''), p.model, p.outcome,
       COUNT(*), COALESCE(SUM(p.ttft_ms), 0), COUNT(p.ttft_ms), COALESCE(SUM(p.duration_ms), 0), COUNT(p.duration_ms),
       MAX(p.created_at), (ARRAY_AGG(p.error_category ORDER BY p.created_at DESC))[1]
FROM channel_monitor_v2_probe_results p
LEFT JOIN groups g ON g.id = p.group_id
` + where + `
GROUP BY 1, 2, 3, 4, 5, 6`
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("load probe aggregates: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []channelMonitorV2ProbeAgg{}
	for rows.Next() {
		var agg channelMonitorV2ProbeAgg
		var lastCategory sql.NullString
		if err := rows.Scan(&agg.bucket, &agg.platform, &agg.groupID, &agg.groupName, &agg.model, &agg.outcome,
			&agg.count, &agg.ttftSum, &agg.ttftCount, &agg.durationSum, &agg.durCount, &agg.lastAt, &lastCategory); err != nil {
			return nil, err
		}
		agg.bucket = agg.bucket.UTC()
		agg.lastCategory = lastCategory.String
		if !channelMonitorV2ModelSelected(filter, cfg, agg.platform, agg.model) {
			continue
		}
		out = append(out, agg)
	}
	return out, rows.Err()
}

func addProbeAgg(acc *service.ChannelMonitorV2ProbeAccumulator, agg channelMonitorV2ProbeAgg) {
	acc.AddAggregate(agg.outcome, agg.count, agg.ttftSum, agg.ttftCount, agg.durationSum, agg.durCount, agg.lastAt, agg.lastCategory)
}

func (r *channelMonitorV2ProbeRepository) OverlayMatrix(ctx context.Context, filter service.ChannelMonitorV2Filter, cfg service.ChannelMonitorV2Config, matrix *service.ChannelMonitorV2Matrix, admin bool) error {
	if matrix == nil {
		return nil
	}
	aggs, err := r.loadProbeAggs(ctx, filter, cfg)
	if err != nil || len(aggs) == 0 {
		return err
	}
	groupBy := matrix.GroupBy
	needsGroup := groupBy == service.ChannelMonitorV2GroupByPlatformGroup || groupBy == service.ChannelMonitorV2GroupByPlatformGroupModel
	type rowAcc struct {
		groupName string
		total     *service.ChannelMonitorV2ProbeAccumulator
		buckets   map[int64]*service.ChannelMonitorV2ProbeAccumulator
	}
	accs := map[channelMonitorV2MatrixKey]*rowAcc{}
	for _, agg := range aggs {
		if needsGroup && agg.groupID <= 0 {
			continue
		}
		key := channelMonitorV2MatrixDimensionKey(groupBy, cfg, agg.platform, agg.groupID, agg.model)
		acc := accs[key]
		if acc == nil {
			acc = &rowAcc{total: &service.ChannelMonitorV2ProbeAccumulator{}, buckets: map[int64]*service.ChannelMonitorV2ProbeAccumulator{}}
			accs[key] = acc
		}
		if needsGroup {
			acc.groupName = agg.groupName
		}
		addProbeAgg(acc.total, agg)
		bucketAcc := acc.buckets[agg.bucket.Unix()]
		if bucketAcc == nil {
			bucketAcc = &service.ChannelMonitorV2ProbeAccumulator{}
			acc.buckets[agg.bucket.Unix()] = bucketAcc
		}
		addProbeAgg(bucketAcc, agg)
	}
	rowIndex := map[channelMonitorV2MatrixKey]int{}
	for i, row := range matrix.Items {
		key := channelMonitorV2MatrixKey{platform: row.Platform, model: row.Model}
		if row.GroupID != nil {
			key.groupID = *row.GroupID
		}
		rowIndex[key] = i
	}
	added := false
	emptyHealth := service.ChannelMonitorV2HealthForWithThresholds(service.ChannelMonitorV2Metric{}, cfg.HealthThresholds)
	for key, acc := range accs {
		summary := acc.total.Summary(admin)
		if summary == nil {
			continue
		}
		index, ok := rowIndex[key]
		if !ok {
			row := service.ChannelMonitorV2MatrixRow{Platform: key.platform, Model: key.model, Health: emptyHealth, Buckets: []service.ChannelMonitorV2TrendPoint{}}
			if key.groupID > 0 {
				id := key.groupID
				row.GroupID = &id
				row.GroupName = acc.groupName
			}
			matrix.Items = append(matrix.Items, row)
			index = len(matrix.Items) - 1
			rowIndex[key] = index
			added = true
		}
		row := &matrix.Items[index]
		row.Probe = summary
		row.Buckets = overlayProbeBuckets(row.Buckets, acc.buckets, emptyHealth, admin)
	}
	if added {
		sort.SliceStable(matrix.Items, func(i, j int) bool {
			a, b := matrix.Items[i], matrix.Items[j]
			if a.Platform != b.Platform {
				return a.Platform < b.Platform
			}
			if a.GroupName != b.GroupName {
				return a.GroupName < b.GroupName
			}
			if a.GroupID != nil && b.GroupID != nil && *a.GroupID != *b.GroupID {
				return *a.GroupID < *b.GroupID
			}
			return a.Model < b.Model
		})
	}
	return nil
}

func overlayProbeBuckets(points []service.ChannelMonitorV2TrendPoint, buckets map[int64]*service.ChannelMonitorV2ProbeAccumulator, emptyHealth service.ChannelMonitorV2Health, admin bool) []service.ChannelMonitorV2TrendPoint {
	if len(buckets) == 0 {
		return points
	}
	byStart := map[int64]int{}
	for i := range points {
		byStart[points[i].BucketStart.UTC().Unix()] = i
	}
	added := false
	for start, acc := range buckets {
		summary := acc.Summary(admin)
		if summary == nil {
			continue
		}
		if index, ok := byStart[start]; ok {
			points[index].Probe = summary
			continue
		}
		points = append(points, service.ChannelMonitorV2TrendPoint{BucketStart: time.Unix(start, 0).UTC(), Health: emptyHealth, Probe: summary})
		added = true
	}
	if added {
		sort.Slice(points, func(i, j int) bool { return points[i].BucketStart.Before(points[j].BucketStart) })
	}
	return points
}

func (r *channelMonitorV2ProbeRepository) OverlayModels(ctx context.Context, filter service.ChannelMonitorV2Filter, cfg service.ChannelMonitorV2Config, list *service.ChannelMonitorV2List[service.ChannelMonitorV2ModelRow], admin bool) error {
	if list == nil {
		return nil
	}
	aggs, err := r.loadProbeAggs(ctx, filter, cfg)
	if err != nil || len(aggs) == 0 {
		return err
	}
	type modelKey struct{ platform, model string }
	accs := map[modelKey]*service.ChannelMonitorV2ProbeAccumulator{}
	for _, agg := range aggs {
		key := modelKey{platform: agg.platform, model: channelMonitorV2DisplayModel(cfg, agg.platform, agg.model)}
		if accs[key] == nil {
			accs[key] = &service.ChannelMonitorV2ProbeAccumulator{}
		}
		addProbeAgg(accs[key], agg)
	}
	index := map[modelKey]int{}
	for i, row := range list.Items {
		index[modelKey{platform: row.Platform, model: row.Model}] = i
	}
	emptyHealth := service.ChannelMonitorV2HealthForWithThresholds(service.ChannelMonitorV2Metric{}, cfg.HealthThresholds)
	keys := make([]modelKey, 0, len(accs))
	for key := range accs {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].platform != keys[j].platform {
			return keys[i].platform < keys[j].platform
		}
		return keys[i].model < keys[j].model
	})
	for _, key := range keys {
		summary := accs[key].Summary(admin)
		if summary == nil {
			continue
		}
		if i, ok := index[key]; ok {
			list.Items[i].Probe = summary
			continue
		}
		list.Items = append(list.Items, service.ChannelMonitorV2ModelRow{Platform: key.platform, Model: key.model, Health: emptyHealth, Probe: summary})
	}
	return nil
}

func (r *channelMonitorV2ProbeRepository) OverlaySnapshot(ctx context.Context, filter service.ChannelMonitorV2Filter, cfg service.ChannelMonitorV2Config, snap *service.ChannelMonitorV2Snapshot, admin bool) error {
	if snap == nil {
		return nil
	}
	aggs, err := r.loadProbeAggs(ctx, filter, cfg)
	if err != nil || len(aggs) == 0 {
		return err
	}
	total := &service.ChannelMonitorV2ProbeAccumulator{}
	buckets := map[int64]*service.ChannelMonitorV2ProbeAccumulator{}
	for _, agg := range aggs {
		addProbeAgg(total, agg)
		bucketAcc := buckets[agg.bucket.Unix()]
		if bucketAcc == nil {
			bucketAcc = &service.ChannelMonitorV2ProbeAccumulator{}
			buckets[agg.bucket.Unix()] = bucketAcc
		}
		addProbeAgg(bucketAcc, agg)
	}
	snap.Probe = total.Summary(admin)
	emptyHealth := service.ChannelMonitorV2HealthForWithThresholds(service.ChannelMonitorV2Metric{}, cfg.HealthThresholds)
	snap.Trend = overlayProbeBuckets(snap.Trend, buckets, emptyHealth, admin)
	return nil
}
