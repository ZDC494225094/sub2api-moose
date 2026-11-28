-- Every scheduled balance capture (each 15 minutes) is kept so the operations
-- balance chart can show intraday (hourly) and weekly curves. balance_daily_stats
-- keeps only the latest capture of a day and stays the source for daily closes.
CREATE TABLE IF NOT EXISTS balance_stat_samples (
    captured_at TIMESTAMPTZ PRIMARY KEY,
    total_balance DECIMAL(20,8) NOT NULL,
    total_subscription_remaining DECIMAL(20,8) NOT NULL
);

-- Seed with the daily closes captured before this table existed.
INSERT INTO balance_stat_samples (captured_at, total_balance, total_subscription_remaining)
SELECT captured_at, total_balance, total_subscription_remaining FROM balance_daily_stats
ON CONFLICT (captured_at) DO NOTHING;
