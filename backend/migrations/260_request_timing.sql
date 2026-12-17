-- Gateway-observed durations, in milliseconds. Historical rows have no timing sample.
ALTER TABLE usage_logs ADD COLUMN IF NOT EXISTS request_timing JSONB;
ALTER TABLE ops_error_logs ADD COLUMN IF NOT EXISTS request_timing JSONB;
