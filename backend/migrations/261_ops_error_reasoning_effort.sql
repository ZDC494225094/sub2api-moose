-- Keep the client selection even for errors raised before an upstream attempt.
-- reasoning_effort is NULL without an observation, '' for an inspected request with no recognized level.
ALTER TABLE ops_error_logs
    ADD COLUMN IF NOT EXISTS requested_reasoning_effort VARCHAR(20),
    ADD COLUMN IF NOT EXISTS reasoning_effort VARCHAR(20);
