-- A retry belongs to the original target result. Its verdict and account
-- snapshot survive later renames, retries and changes to the active pool.
ALTER TABLE iq_monitor_results ADD COLUMN degraded_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE iq_monitor_results ADD COLUMN disabled_count INTEGER NOT NULL DEFAULT 0;
ALTER TABLE iq_monitor_responses ADD COLUMN account_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE iq_monitor_responses ADD COLUMN account_name TEXT NOT NULL DEFAULT '';
ALTER TABLE iq_monitor_responses ADD COLUMN actual_group_id BIGINT NOT NULL DEFAULT 0;
ALTER TABLE iq_monitor_responses ADD COLUMN verdict VARCHAR(20) NOT NULL DEFAULT '';
ALTER TABLE iq_monitor_responses ADD COLUMN judge_reason TEXT NOT NULL DEFAULT '';
ALTER TABLE iq_monitor_responses ADD COLUMN judge_model TEXT NOT NULL DEFAULT '';
ALTER TABLE iq_monitor_responses ADD COLUMN account_action VARCHAR(32) NOT NULL DEFAULT '';
CREATE INDEX iq_monitor_degraded_results_idx ON iq_monitor_results (id DESC) WHERE degraded_count > 0;
