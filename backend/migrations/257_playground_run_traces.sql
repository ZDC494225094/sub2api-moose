-- Playground / canvas run ledger shown in the user's usage records.
-- One row per run: lifecycle stage, whether the request reached the upstream
-- provider, the gateway calls it made (attempts) and the sanitized failure.
-- Usage cost is not copied here; it is joined from usage_logs by request id.
CREATE TABLE IF NOT EXISTS playground_run_traces (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    run_id VARCHAR(128) NOT NULL,
    source VARCHAR(16) NOT NULL DEFAULT 'playground',
    mode VARCHAR(16) NOT NULL,
    model VARCHAR(200) NOT NULL DEFAULT '',
    api_key_id BIGINT,
    group_id BIGINT,
    platform VARCHAR(32) NOT NULL DEFAULT '',
    status VARCHAR(16) NOT NULL DEFAULT 'running',
    stage VARCHAR(32) NOT NULL DEFAULT '',
    failure_stage VARCHAR(32) NOT NULL DEFAULT '',
    upstream_state VARCHAR(16) NOT NULL DEFAULT 'pending',
    gateway_status INT,
    upstream_status INT,
    error_category VARCHAR(32) NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    upstream_task_id VARCHAR(512) NOT NULL DEFAULT '',
    request_count INT NOT NULL DEFAULT 0,
    output_count INT NOT NULL DEFAULT 0,
    attempts JSONB NOT NULL DEFAULT '[]'::jsonb,
    duration_ms BIGINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ,
    CONSTRAINT playground_run_traces_user_run_unique UNIQUE (user_id, run_id),
    CONSTRAINT playground_run_traces_status_check CHECK (status IN ('running', 'succeeded', 'failed', 'canceled')),
    CONSTRAINT playground_run_traces_upstream_state_check CHECK (upstream_state IN ('pending', 'reached', 'not_sent', 'network', 'unknown'))
);

CREATE INDEX IF NOT EXISTS idx_playground_run_traces_user_created
    ON playground_run_traces (user_id, created_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_playground_run_traces_created
    ON playground_run_traces (created_at);

CREATE INDEX IF NOT EXISTS idx_playground_run_traces_running
    ON playground_run_traces (updated_at)
    WHERE status = 'running';
