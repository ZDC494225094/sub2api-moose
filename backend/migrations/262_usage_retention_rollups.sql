-- 仅保留过期用量的统计维度和可加指标。每条汇总来自一个清理批次，
-- 同一时间段可有多批（含迟到的用量），读取时按请求数、耗时样本数加权。
CREATE TABLE IF NOT EXISTS usage_retention_rollups (
    first_used_at TIMESTAMPTZ NOT NULL,
    last_used_at TIMESTAMPTZ NOT NULL,
    user_id BIGINT NOT NULL,
    api_key_id BIGINT NOT NULL,
    account_id BIGINT NOT NULL,
    group_id BIGINT,
    model VARCHAR(100) NOT NULL,
    requested_model VARCHAR(100),
    upstream_model VARCHAR(100),
    upstream_model_mismatch BOOLEAN,
    native_compaction_v2 BOOLEAN NOT NULL,
    request_type SMALLINT NOT NULL,
    stream BOOLEAN NOT NULL,
    openai_ws_mode BOOLEAN NOT NULL,
    billing_type SMALLINT NOT NULL,
    billing_mode VARCHAR(20),
    inbound_endpoint VARCHAR(128),
    upstream_endpoint VARCHAR(128),
    linked_sources TEXT[] NOT NULL,
    meaningful BOOLEAN NOT NULL,
    request_count BIGINT NOT NULL CHECK (request_count > 0),
    input_tokens BIGINT NOT NULL,
    output_tokens BIGINT NOT NULL,
    cache_creation_tokens BIGINT NOT NULL,
    cache_read_tokens BIGINT NOT NULL,
    image_count BIGINT NOT NULL,
    total_cost NUMERIC NOT NULL,
    actual_cost NUMERIC NOT NULL,
    account_cost NUMERIC NOT NULL,
    total_duration_ms BIGINT NOT NULL,
    duration_count BIGINT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_usage_retention_time ON usage_retention_rollups (last_used_at);
CREATE INDEX IF NOT EXISTS idx_usage_retention_user_time ON usage_retention_rollups (user_id, last_used_at);
CREATE INDEX IF NOT EXISTS idx_usage_retention_key_time ON usage_retention_rollups (api_key_id, last_used_at);
CREATE INDEX IF NOT EXISTS idx_usage_retention_account_time ON usage_retention_rollups (account_id, last_used_at);

-- 看板和分组列表频繁读取全站累计值，按日和分组再合计，避免每次扫描全部历史用户。
-- group_id = 0 对应没有分组的用量。
CREATE TABLE IF NOT EXISTS usage_retention_daily (
    bucket_date DATE NOT NULL,
    group_id BIGINT NOT NULL,
    total_requests BIGINT NOT NULL,
    input_tokens BIGINT NOT NULL,
    output_tokens BIGINT NOT NULL,
    cache_creation_tokens BIGINT NOT NULL,
    cache_read_tokens BIGINT NOT NULL,
    total_cost NUMERIC NOT NULL,
    actual_cost NUMERIC NOT NULL,
    account_cost NUMERIC NOT NULL,
    total_duration_ms BIGINT NOT NULL,
    PRIMARY KEY (bucket_date, group_id)
);

-- 统计查询在同一快照中合并明细和已清理部分。请求列表、追踪、IP 查询仍只读明细。
-- 一行可以代表多次请求，created_at 为该时间段最后一次使用的实际时间。
CREATE OR REPLACE VIEW usage_stat_rows AS
SELECT created_at AS first_used_at, created_at, user_id, api_key_id, account_id, group_id,
       model, requested_model, upstream_model, upstream_model_mismatch, native_compaction_v2,
       request_type, stream, openai_ws_mode, billing_type, billing_mode, inbound_endpoint, upstream_endpoint,
       ARRAY(SELECT DISTINCT l.source::text FROM playground_request_links l
             WHERE l.usage_request_id = u.request_id ORDER BY 1) AS linked_sources,
       (actual_cost > 0 OR total_cost > 0 OR COALESCE(account_stats_cost,0) > 0
        OR input_tokens > 0 OR output_tokens > 0 OR cache_creation_tokens > 0 OR cache_read_tokens > 0
        OR image_input_tokens > 0 OR image_output_tokens > 0 OR COALESCE(image_count,0) > 0 OR video_count > 0) AS meaningful,
       1::bigint AS request_count, input_tokens::bigint, output_tokens::bigint,
       cache_creation_tokens::bigint, cache_read_tokens::bigint, image_count::bigint,
       total_cost, actual_cost, COALESCE(account_stats_cost, total_cost) * COALESCE(account_rate_multiplier, 1) AS account_cost,
       COALESCE(duration_ms, 0)::bigint AS total_duration_ms, (duration_ms IS NOT NULL)::int::bigint AS duration_count,
       ip_address
FROM usage_logs u
UNION ALL
SELECT first_used_at, last_used_at, user_id, api_key_id, account_id, group_id,
       model, requested_model, upstream_model, upstream_model_mismatch, native_compaction_v2,
       request_type, stream, openai_ws_mode, billing_type, billing_mode, inbound_endpoint, upstream_endpoint,
       linked_sources, meaningful, request_count, input_tokens, output_tokens, cache_creation_tokens,
       cache_read_tokens, image_count, total_cost, actual_cost, account_cost, total_duration_ms, duration_count,
       NULL::varchar AS ip_address
FROM usage_retention_rollups;
