package service

// UsageRunInfo describes a failed playground / canvas run shown in usage
// records (用量明细): where it stopped and whether it reached the upstream.
type UsageRunInfo struct {
	TraceID        int64
	RunID          string
	Mode           string
	Status         string
	FailureStage   string
	UpstreamState  string
	ErrorCategory  string
	UpstreamStatus *int
	RequestCount   int
}

// UsageRunRowIDOffset keeps synthesized run rows (negative ids) apart from
// usage rows and from the negated ops_error_logs ids of admin listings.
const UsageRunRowIDOffset int64 = 1_000_000_000_000_000

// UsageRunRowID is the usage-record id of a run ledger row.
func UsageRunRowID(traceID int64) int64 {
	return -(UsageRunRowIDOffset + traceID)
}
