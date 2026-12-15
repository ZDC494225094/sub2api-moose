CREATE TABLE request_trace_settings (
    id SMALLINT PRIMARY KEY CHECK (id = 1),
    visible BOOLEAN NOT NULL DEFAULT false,
    show_all_accounts BOOLEAN NOT NULL DEFAULT false,
    credential TEXT NOT NULL DEFAULT '',
    code_key TEXT NOT NULL DEFAULT '',
    accounts TEXT NOT NULL DEFAULT '[]',
    accounts_at TIMESTAMPTZ,
    usage_at TIMESTAMPTZ,
    accounts_error TEXT NOT NULL DEFAULT '',
    usage_error TEXT NOT NULL DEFAULT '',
    cursor_json TEXT NOT NULL DEFAULT '{}',
    last_attempt TIMESTAMPTZ,
    lease_until TIMESTAMPTZ,
    revision BIGINT NOT NULL DEFAULT 0
);
INSERT INTO request_trace_settings (id) VALUES (1);

-- Keep only references attributable to local usage. Requests and token counts
-- always come from the user's own usage_logs row.
CREATE TABLE request_trace_links (
    usage_id BIGINT PRIMARY KEY,
    user_id BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    code VARCHAR(12) NOT NULL,
    account_name VARCHAR(128) NOT NULL,
    state VARCHAR(16) NOT NULL
);
CREATE INDEX request_trace_user_time ON request_trace_links (user_id, created_at DESC, usage_id DESC);
CREATE INDEX request_trace_time ON request_trace_links (created_at DESC, usage_id DESC);
CREATE INDEX request_trace_code ON request_trace_links (code, created_at DESC, usage_id DESC);

INSERT INTO settings (key, value, updated_at) VALUES
('custom_extensions.request-trace.enabled', 'false', CURRENT_TIMESTAMP)
ON CONFLICT (key) DO NOTHING;
