package service

import (
	"context"
	"errors"
	"strings"
	"time"
)

// ErrPlaygroundTraceUnavailable is returned when the ledger is not wired.
var ErrPlaygroundTraceUnavailable = errors.New("playground run ledger is not available")

func (s *PlaygroundRunService) traceRepository() PlaygroundTraceRepository {
	if s == nil || s.traces == nil {
		return nil
	}
	return s.traces.repo
}

// ListTraces returns one page of the user's run ledger with the billing that
// usage_logs recorded for each run. Attempts are omitted from list rows.
func (s *PlaygroundRunService) ListTraces(ctx context.Context, userID int64, filter PlaygroundTraceFilter) ([]PlaygroundRunTrace, int64, error) {
	repo := s.traceRepository()
	if repo == nil {
		return nil, 0, ErrPlaygroundTraceUnavailable
	}
	items, total, err := repo.List(ctx, userID, filter)
	if err != nil {
		return nil, 0, err
	}
	s.attachTraceUsage(ctx, repo, userID, items, false)
	for i := range items {
		items[i].Attempts = nil
	}
	return items, total, nil
}

// GetTrace returns one ledger row with attempts, matched usage rows and the
// user's own error-request rows produced by its gateway calls.
func (s *PlaygroundRunService) GetTrace(ctx context.Context, userID, id int64) (*PlaygroundRunTrace, error) {
	repo := s.traceRepository()
	if repo == nil {
		return nil, ErrPlaygroundTraceUnavailable
	}
	trace, err := repo.Get(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	return s.traceDetail(ctx, repo, trace), nil
}

// GetTraceAdmin returns any user's ledger row for the admin usage records.
// Usage and error rows are matched within the run owner's own records.
func (s *PlaygroundRunService) GetTraceAdmin(ctx context.Context, id int64) (*PlaygroundRunTrace, error) {
	repo := s.traceRepository()
	if repo == nil {
		return nil, ErrPlaygroundTraceUnavailable
	}
	trace, err := repo.GetAny(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.traceDetail(ctx, repo, trace), nil
}

func (s *PlaygroundRunService) traceDetail(ctx context.Context, repo PlaygroundTraceRepository, trace *PlaygroundRunTrace) *PlaygroundRunTrace {
	items := []PlaygroundRunTrace{*trace}
	s.attachTraceUsage(ctx, repo, trace.UserID, items, true)
	out := items[0]
	requestIDs, clientIDs := playgroundTraceCorrelationIDs(out)
	if len(requestIDs) > 0 || len(clientIDs) > 0 {
		since := out.CreatedAt.Add(-time.Minute)
		ids, err := repo.ErrorLogIDs(ctx, trace.UserID, requestIDs, clientIDs, since)
		if err == nil {
			out.ErrorLogIDs = ids
		}
	}
	return &out
}

// attachTraceUsage matches usage_logs rows of the same user by the request
// ids the gateway reported for each attempt. Usage of a shared key owned by
// someone else belongs to that owner and is never matched.
func (s *PlaygroundRunService) attachTraceUsage(ctx context.Context, repo PlaygroundTraceRepository, userID int64, items []PlaygroundRunTrace, withIDs bool) {
	candidatesByTrace := make([][]string, len(items))
	all := make([]string, 0, len(items)*2)
	seen := make(map[string]struct{})
	for i := range items {
		candidates := playgroundTraceUsageRequestIDs(items[i])
		candidatesByTrace[i] = candidates
		for _, candidate := range candidates {
			if _, ok := seen[candidate]; ok {
				continue
			}
			seen[candidate] = struct{}{}
			all = append(all, candidate)
		}
	}
	if len(all) == 0 {
		return
	}
	rows, err := repo.UsageByRequestIDs(ctx, userID, all)
	if err != nil || len(rows) == 0 {
		return
	}
	byRequestID := make(map[string][]PlaygroundTraceUsageRow, len(rows))
	for _, row := range rows {
		byRequestID[row.RequestID] = append(byRequestID[row.RequestID], row)
	}
	for i := range items {
		var usage *PlaygroundTraceUsage
		counted := make(map[int64]struct{})
		for _, candidate := range candidatesByTrace[i] {
			for _, row := range byRequestID[candidate] {
				if _, ok := counted[row.ID]; ok {
					continue
				}
				counted[row.ID] = struct{}{}
				if usage == nil {
					usage = &PlaygroundTraceUsage{}
				}
				usage.Records++
				usage.InputTokens += row.InputTokens
				usage.OutputTokens += row.OutputTokens
				usage.ActualCost += row.ActualCost
				if withIDs {
					usage.UsageLogIDs = append(usage.UsageLogIDs, row.ID)
				}
			}
		}
		items[i].Usage = usage
	}
}

// playgroundTraceUsageRequestIDs lists the usage_logs.request_id values a run
// can have produced: gateway calls bill under "client:<X-Client-Request-ID>"
// (or "local:<X-Request-Id>" when no client id exists) and async video tasks
// under their stable task billing id.
func playgroundTraceUsageRequestIDs(trace PlaygroundRunTrace) []string {
	out := make([]string, 0, 4)
	add := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" || len(value) > 256 {
			return
		}
		for _, existing := range out {
			if existing == value {
				return
			}
		}
		out = append(out, value)
	}
	for _, attempt := range trace.Attempts {
		if attempt.Target != "gateway" {
			continue
		}
		if attempt.ClientRequestID != "" {
			add("client:" + attempt.ClientRequestID)
		}
		if attempt.RequestID != "" {
			add("local:" + attempt.RequestID)
		}
	}
	if task := strings.TrimSpace(trace.UpstreamTaskID); task != "" && trace.Mode == "video" {
		add(StableGrokVideoBillingRequestID(task))
		add(task)
	}
	return out
}

func playgroundTraceCorrelationIDs(trace PlaygroundRunTrace) ([]string, []string) {
	var requestIDs, clientIDs []string
	for _, attempt := range trace.Attempts {
		if attempt.Target != "gateway" {
			continue
		}
		if attempt.RequestID != "" {
			requestIDs = append(requestIDs, attempt.RequestID)
		}
		if attempt.ClientRequestID != "" {
			clientIDs = append(clientIDs, attempt.ClientRequestID)
		}
	}
	return requestIDs, clientIDs
}
