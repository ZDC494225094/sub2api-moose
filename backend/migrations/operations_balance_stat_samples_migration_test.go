package migrations

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBalanceStatSamplesMigrationKeepsEveryCaptureAndSeedsDailyCloses(t *testing.T) {
	content, err := FS.ReadFile("256_operations_balance_stat_samples.sql")
	require.NoError(t, err)
	query := strings.Join(strings.Fields(string(content)), " ")
	require.Contains(t, query, "CREATE TABLE IF NOT EXISTS balance_stat_samples ( captured_at TIMESTAMPTZ PRIMARY KEY")
	require.Contains(t, query, "FROM balance_daily_stats ON CONFLICT (captured_at) DO NOTHING")
}
