package iqmonitor

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// Record filters for the admin record list.
const (
	RecordPassed      = "passed"   // pass and retry_pass
	RecordDegraded    = "degraded" // any attempt, including a successful redraw
	RecordFail        = StatusFail
	RecordError       = StatusError
	RecordInterrupted = StatusInterrupted
	RecordSkipped     = StatusSkipped
	RecordRunning     = "running" // pending and running
)

// MaxDeleteRecords bounds one batch delete.
const MaxDeleteRecords = 200

type RecordFilter struct {
	Kind     string
	Status   string
	GroupID  int64
	Model    string
	Page     int
	PageSize int
}

// Record is one test result with the round material it answered.
type Record struct {
	Result
	Trigger string `json:"trigger"`
	// Material is the round's question (logic) or topic (drawing).
	Material      string         `json:"material"`
	DrawingChecks []DrawingCheck `json:"drawing_checks,omitempty"`
}

// RecordModel is one group+model that has history, for the list filter.
type RecordModel struct {
	GroupID     int64  `json:"group_id"`
	GroupName   string `json:"group_name"`
	Model       string `json:"model"`
	DisplayName string `json:"display_name"`
}

type RecordPage struct {
	Items    []Record      `json:"items"`
	Total    int           `json:"total"`
	Page     int           `json:"page"`
	PageSize int           `json:"page_size"`
	Models   []RecordModel `json:"models"`
}

// prefixedResultColumns qualifies resultColumns with the results alias.
var prefixedResultColumns = "r." + strings.ReplaceAll(resultColumns, ", ", ", r.")

// scanExtra lets scanResult read a row that carries extra trailing columns.
type scanExtra struct {
	row   interface{ Scan(...any) error }
	extra []any
}

func (s scanExtra) Scan(dest ...any) error { return s.row.Scan(append(dest, s.extra...)...) }

// recordWhere builds the filter clause. Every value gets its own parameter
// (PostgreSQL must deduce one type per parameter).
func recordWhere(f RecordFilter) (string, []any) {
	var conds []string
	var args []any
	param := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if f.Kind == KindLogic || f.Kind == KindDrawing {
		conds = append(conds, "r.kind = "+param(f.Kind))
	}
	switch f.Status {
	case RecordPassed:
		conds = append(conds, "r.status IN ("+param(StatusPass)+", "+param(StatusRetryPass)+")")
	case RecordRunning:
		conds = append(conds, "r.status IN ("+param(StatusPending)+", "+param(StatusRunning)+")")
	case RecordDegraded:
		conds = append(conds, "r.degraded_count > 0")
	case RecordFail, RecordError, RecordInterrupted, RecordSkipped, StatusUnverified:
		conds = append(conds, "r.status = "+param(f.Status))
	}
	if f.GroupID > 0 && f.Model != "" {
		conds = append(conds, "r.group_id = "+param(f.GroupID), "r.model = "+param(f.Model))
	}
	if len(conds) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

// Records lists results newest first with the round material.
func (s *Store) Records(ctx context.Context, f RecordFilter) (RecordPage, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 || f.PageSize > 100 {
		f.PageSize = 20
	}
	out := RecordPage{Items: []Record{}, Page: f.Page, PageSize: f.PageSize, Models: []RecordModel{}}
	if err := s.ready(); err != nil {
		return out, err
	}
	where, args := recordWhere(f)
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM iq_monitor_results r`+where, args...).Scan(&out.Total); err != nil {
		return out, fmt.Errorf("iq-monitor: count records: %w", err)
	}
	n := len(args)
	q := `SELECT ` + prefixedResultColumns + `, o.trigger_kind, CASE WHEN r.kind = 'logic' THEN o.question ELSE o.topic END
FROM iq_monitor_results r JOIN iq_monitor_rounds o ON o.id = r.round_id` + where +
		fmt.Sprintf(` ORDER BY r.id DESC LIMIT $%d OFFSET $%d`, n+1, n+2)
	rows, err := s.DB.QueryContext(ctx, q, append(args, f.PageSize, (f.Page-1)*f.PageSize)...)
	if err != nil {
		return out, fmt.Errorf("iq-monitor: list records: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var rec Record
		res, err := scanResult(scanExtra{row: rows, extra: []any{&rec.Trigger, &rec.Material}})
		if err != nil {
			return out, err
		}
		rec.Result = res
		rec.Material = truncateRunes(rec.Material, 120)
		out.Items = append(out.Items, rec)
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	if err := s.loadDrawingChecks(ctx, out.Items); err != nil {
		return out, err
	}
	out.Models, err = s.recordModels(ctx)
	return out, err
}

// Load only the audit columns in a single query for the admin page. Drawing
// documents can be large and are only fetched when opening an individual result.
func (s *Store) loadDrawingChecks(ctx context.Context, items []Record) error {
	byID := make(map[int64]*Record)
	var args []any
	var params []string
	for i := range items {
		if items[i].Kind != KindDrawing {
			continue
		}
		byID[items[i].ID] = &items[i]
		args = append(args, items[i].ID)
		params = append(params, fmt.Sprintf("$%d", len(args)))
	}
	if len(args) == 0 {
		return nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT result_id, attempt, `+checkColumns+` FROM iq_monitor_responses
WHERE result_id IN (`+strings.Join(params, ",")+`) AND verdict <> '' ORDER BY result_id, attempt`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var c DrawingCheck
		if err := rows.Scan(&id, &c.Attempt, &c.AccountID, &c.AccountName, &c.ActualGroupID, &c.Verdict, &c.Reason, &c.JudgeModel, &c.Action); err != nil {
			return err
		}
		byID[id].DrawingChecks = append(byID[id].DrawingChecks, c)
	}
	return rows.Err()
}

// RecentDegraded includes recovered targets, which intentionally don't occur
// in the ordinary list of final failures.
func (s *Store) RecentDegraded(ctx context.Context, limit int) ([]Record, error) {
	results, err := s.queryResults(ctx, `SELECT `+resultColumns+` FROM iq_monitor_results WHERE degraded_count > 0 ORDER BY id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	items := make([]Record, len(results))
	for i := range results {
		items[i].Result = results[i]
	}
	return items, s.loadDrawingChecks(ctx, items)
}

// recordModels lists every group+model with stored results, newest names.
func (s *Store) recordModels(ctx context.Context) ([]RecordModel, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT r.group_id, r.group_name, r.model, r.display_name FROM iq_monitor_results r
JOIN (SELECT MAX(id) AS id FROM iq_monitor_results GROUP BY group_id, model) last ON last.id = r.id
ORDER BY r.group_name, r.model`)
	if err != nil {
		return nil, fmt.Errorf("iq-monitor: record models: %w", err)
	}
	defer rows.Close()
	out := []RecordModel{}
	for rows.Next() {
		var m RecordModel
		if err := rows.Scan(&m.GroupID, &m.GroupName, &m.Model, &m.DisplayName); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// DeleteRecords deletes finished results with their replies; results of a
// round still in progress are skipped. Rounds are kept: their slot stays
// claimed so the scheduler does not re-run it, and the drawing wall skips
// rounds with no drawing result left. Returns how many were deleted.
func (s *Store) DeleteRecords(ctx context.Context, ids []int64) (int64, error) {
	if err := s.ready(); err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, nil
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	var deleted int64
	for _, id := range ids {
		var roundID int64
		err := tx.QueryRowContext(ctx, `SELECT r.round_id FROM iq_monitor_results r JOIN iq_monitor_rounds o ON o.id = r.round_id
WHERE r.id = $1 AND o.status <> 'running' AND r.status NOT IN ('pending', 'running')`, id).Scan(&roundID)
		if err != nil {
			if err == sql.ErrNoRows {
				continue
			}
			return 0, fmt.Errorf("iq-monitor: delete records: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM iq_monitor_responses WHERE result_id = $1`, id); err != nil {
			return 0, fmt.Errorf("iq-monitor: delete records: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM iq_monitor_results WHERE id = $1`, id); err != nil {
			return 0, fmt.Errorf("iq-monitor: delete records: %w", err)
		}
		deleted++
	}
	return deleted, tx.Commit()
}
