-- Call-source links: one row per gateway call a playground / canvas run made,
-- keyed by the ids the gateway writes into usage_logs.request_id and
-- ops_error_logs (request_id / client_request_id). Usage records use them to
-- show and filter the call source (API / 体验中心 / 无限画布) and to replace
-- a failed run's own gateway error rows with its ledger row.
CREATE TABLE IF NOT EXISTS playground_request_links (
    id BIGSERIAL PRIMARY KEY,
    trace_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,
    source VARCHAR(16) NOT NULL,
    usage_request_id VARCHAR(160) NOT NULL DEFAULT '',
    ops_request_id VARCHAR(64) NOT NULL DEFAULT '',
    ops_client_request_id VARCHAR(64) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Full (non-partial) indexes: the usage filters probe them from correlated
-- EXISTS subqueries keyed by a column of the outer row.
CREATE INDEX IF NOT EXISTS idx_playground_request_links_usage
    ON playground_request_links (usage_request_id);

CREATE INDEX IF NOT EXISTS idx_playground_request_links_ops_client
    ON playground_request_links (ops_client_request_id);

CREATE INDEX IF NOT EXISTS idx_playground_request_links_trace
    ON playground_request_links (trace_id);

CREATE INDEX IF NOT EXISTS idx_playground_request_links_created
    ON playground_request_links (created_at);

-- Failed / canceled runs are listed in usage records next to usage rows.
CREATE INDEX IF NOT EXISTS idx_playground_run_traces_failed_created
    ON playground_run_traces (created_at DESC, id DESC)
    WHERE status IN ('failed', 'canceled');

-- Active probe results can be shown as normal monitor data (no probe marker).
ALTER TABLE channel_monitor_v2_probe_config
    ADD COLUMN IF NOT EXISTS mark_results BOOLEAN NOT NULL DEFAULT TRUE;
