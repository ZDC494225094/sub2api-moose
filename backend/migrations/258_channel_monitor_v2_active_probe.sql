-- Channel monitor V2 active probe ("主动检测"). Independent of the V1
-- monitor tables: when a configured group/model had no real traffic in the
-- probe interval, one minimal request (max_tokens=1) is sent through this
-- server's own gateway with the probe account's managed key, and its outcome
-- is stored here so the V2 views show a status for otherwise empty periods.
CREATE TABLE IF NOT EXISTS channel_monitor_v2_probe_config (
    id SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    version INT NOT NULL DEFAULT 1,
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    interval_minutes INT NOT NULL DEFAULT 10,
    probe_user_id BIGINT,
    targets JSONB NOT NULL DEFAULT '[]'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by BIGINT
);

INSERT INTO channel_monitor_v2_probe_config (id) VALUES (1) ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS channel_monitor_v2_probe_results (
    id BIGSERIAL PRIMARY KEY,
    bucket_start TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    platform VARCHAR(32) NOT NULL DEFAULT '',
    group_id BIGINT NOT NULL,
    model VARCHAR(200) NOT NULL,
    trigger VARCHAR(16) NOT NULL DEFAULT 'schedule',
    outcome VARCHAR(16) NOT NULL,
    upstream_state VARCHAR(16) NOT NULL DEFAULT 'unknown',
    http_status INT,
    upstream_status INT,
    error_category VARCHAR(48) NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    ttft_ms INT,
    duration_ms INT,
    input_tokens INT NOT NULL DEFAULT 0,
    output_tokens INT NOT NULL DEFAULT 0,
    CONSTRAINT channel_monitor_v2_probe_results_outcome_check CHECK (outcome IN ('ok', 'fail', 'setup')),
    CONSTRAINT channel_monitor_v2_probe_results_trigger_check CHECK (trigger IN ('schedule', 'manual'))
);

CREATE INDEX IF NOT EXISTS idx_cm_v2_probe_results_bucket
    ON channel_monitor_v2_probe_results (bucket_start);

CREATE INDEX IF NOT EXISTS idx_cm_v2_probe_results_target
    ON channel_monitor_v2_probe_results (group_id, model, created_at DESC);
