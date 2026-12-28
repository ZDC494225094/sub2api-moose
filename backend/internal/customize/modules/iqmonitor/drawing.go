package iqmonitor

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

const (
	ActionDisabled        = "disabled"
	ActionGroupDisabled   = "group_disabled"
	ActionAlreadyDisabled = "already_disabled"
	ActionGroupChanged    = "group_changed"
	ActionDisableFailed   = "disable_failed"
	ActionCanceled        = "canceled"
	noRedrawAccount       = "同组没有其他可用账号，无法完成重测"
)

var errDrawingClosed = errors.New("iq-monitor: drawing attempt already closed")

func (r *Runtime) runDrawing(ctx context.Context, cfg Config, round Round, t Target, res *Result) error {
	if err := r.Store.StartResult(ctx, res.ID); err != nil {
		return err
	}
	key, err := r.probeKey(ctx, cfg, t)
	if err != nil {
		res.Status, res.Reason = StatusSkipped, err.Error()
		return r.Store.SaveResult(ctx, *res)
	}
	prompt := renderPrompt(cfg.Drawing.PromptTemplate, "{topic}", round.Topic)
	var exclude []int64
	for attempt := 1; attempt <= 1+cfg.Drawing.RedrawLimit; attempt++ {
		res.Attempts = attempt
		out, callErr := r.call(ctx, cfg, key, t, prompt, res, exclude)
		if ctx.Err() != nil {
			return nil
		}
		if res.TotalMS == nil {
			res.TotalMS = new(int)
		}
		*res.TotalMS += out.TotalMS
		res.FirstTokenMS, res.Truncated = out.FirstTokenMS, out.Truncated
		resp := Response{ResultID: res.ID, Attempt: attempt, Content: out.Content, FinishReason: out.FinishReason, Truncated: out.Truncated,
			InputTokens: out.InputTokens, OutputTokens: out.OutputTokens, FirstTokenMS: out.FirstTokenMS, TotalMS: &out.TotalMS}
		switch {
		case callErr != nil:
			resp.Error = callErr.Error()
			resp.Check = DrawingCheck{Verdict: StatusError, Reason: resp.Error}
			// Removing the last account serving the model can change the
			// gateway's local selection error from capacity to model_not_found.
			if attempt > 1 && (out.Route.RoutingLimited || out.Route.ModelUnavailable) {
				resp.Check.Reason = noRedrawAccount
			}
		case out.Truncated:
			resp.Check = DrawingCheck{Verdict: StatusFail, Reason: "回复被截断，画作未完成"}
		case out.Route.AccountID <= 0 || out.Route.GroupID != t.GroupID:
			resp.Check = DrawingCheck{Verdict: StatusUnverified, Reason: "无法确认出图账号属于本次检测分组"}
		case slices.Contains(exclude, out.Route.AccountID):
			resp.Check = DrawingCheck{Verdict: StatusUnverified, Reason: "重测仍命中已排除的账号"}
		default:
			resp.Check = r.evaluateDrawing(ctx, cfg, round.Topic, out, exclude)
		}
		if ctx.Err() != nil {
			return nil
		}
		resp.Check.Attempt = attempt
		resp.Check.AccountID, resp.Check.AccountName = out.Route.AccountID, out.Route.AccountName
		resp.Check.ActualGroupID = out.Route.GroupID
		resp.Correct = resp.Check.Verdict == StatusPass
		if err := r.finishDrawingAttempt(ctx, cfg, t, out.Route, resp, res); err != nil {
			return err
		}
		if res.Status != StatusRunning {
			return nil
		}
		exclude = append(exclude, out.Route.AccountID)
	}
	return nil
}

// Redraw only after committing both the failed work and the scheduling change.
// Two probes of the same account can race: an already paused account is safe
// to exclude but must not be toggled again.
func (r *Runtime) finishDrawingAttempt(ctx context.Context, cfg Config, target Target, route CallRoute, resp Response, res *Result) error {
	var next Result
	record := func(db SQLExecutor, action string) error {
		resp.Check.Action = action
		next = drawingResult(*res, resp.Check, cfg.Drawing.RedrawLimit)
		return r.Store.recordDrawing(ctx, db, next, resp, target.APIKeyID)
	}
	action := ""
	if resp.Check.Verdict == VerdictDegraded {
		switch {
		case !r.canPauseDrawing(ctx, cfg, target):
			action = ActionCanceled
		case r.Host.DisableAccount == nil:
			action = ActionDisableFailed
		default:
			err := r.Host.DisableAccount(ctx, route, record)
			if err == nil {
				*res = next
				return nil
			}
			if ctx.Err() != nil {
				return err
			}
			if errors.Is(err, errDrawingClosed) {
				action = ActionCanceled
			} else {
				r.report(fmt.Errorf("iq-monitor: 停用账号 #%d 失败: %w", route.AccountID, err))
				action = ActionDisableFailed
			}
		}
	}
	tx, err := r.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := record(tx, action); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	*res = next
	return nil
}

func (r *Runtime) canPauseDrawing(ctx context.Context, cfg Config, target Target) bool {
	if !r.enabled(ctx) {
		return false
	}
	current, err := r.Store.Target(ctx, target.ID)
	if err != nil || !current.Enabled || keyOf(current) != keyOf(target) || current.APIKeyID != target.APIKeyID {
		return false
	}
	latest, _, err := r.Store.Config(ctx)
	key, model := cfg.drawingJudge()
	currentKey, currentModel := latest.drawingJudge()
	return err == nil && latest.Drawing.Enabled && latest.ProbeUserID == cfg.ProbeUserID &&
		latest.Drawing.PromptTemplate == cfg.Drawing.PromptTemplate && key == currentKey && model == currentModel
}

func drawingResult(res Result, check DrawingCheck, redrawLimit int) Result {
	res.Status, res.Reason = check.Verdict, check.Reason
	switch check.Verdict {
	case StatusPass:
		res.Reason = ""
		if res.Attempts > 1 {
			res.Status, res.Reason = StatusRetryPass, "已停用降智账号，同组换号重画通过"
		}
	case StatusUnverified:
		// Reviewer errors and free-form evidence are for administrators only.
		res.Reason = "画作未能完成核验"
	case VerdictDegraded:
		res.DegradedCount++
		res.Status = StatusFail
		defect, _, _ := strings.Cut(check.Reason, "：")
		switch check.Action {
		case ActionDisabled, ActionGroupDisabled, ActionAlreadyDisabled:
			res.DisabledCount++
			res.Reason = defect + "，已停用降智账号，重画次数已达上限"
			if res.Attempts <= redrawLimit {
				res.Status, res.Reason = StatusRunning, "已停用降智账号，正在同组换号重画"
			}
		case ActionGroupChanged, ActionCanceled:
			res.Reason = defect + "，检测配置或账号归属已变更，未停用"
		default:
			res.Reason = defect + "，账号停用失败"
		}
	}
	return res
}

// The compare-and-set also fences late work from an interrupted round. If it
// loses, the host rolls back the account update and its scheduler event too.
func (s *Store) recordDrawing(ctx context.Context, db SQLExecutor, res Result, resp Response, keyID int64) error {
	var finished any
	if res.Status != StatusRunning {
		finished = s.now()
	}
	checkTarget := resp.Check.Action == ActionDisabled || resp.Check.Action == ActionGroupDisabled || resp.Check.Action == ActionAlreadyDisabled
	updated, err := db.ExecContext(ctx, `UPDATE iq_monitor_results AS r SET status = $1, reason = $2, attempts = $3, request_count = $4, input_tokens = $5, output_tokens = $6,
first_token_ms = $7, total_ms = $8, truncated = $9, finished_at = $10, degraded_count = $11, disabled_count = $12
WHERE id = $13 AND status = 'running' AND kind = 'drawing' AND group_id = $14 AND attempts = $15
AND (NOT $16 OR EXISTS (SELECT 1 FROM iq_monitor_targets t WHERE t.id = r.target_id AND t.enabled AND t.api_key_id = $17
AND t.group_id = r.group_id AND t.model = r.model AND t.reasoning_effort = r.reasoning_effort))`,
		res.Status, truncateRunes(res.Reason, 480), res.Attempts, res.RequestCount, res.InputTokens, res.OutputTokens,
		intArg(res.FirstTokenMS), intArg(res.TotalMS), res.Truncated, finished, res.DegradedCount, res.DisabledCount, res.ID, res.GroupID, res.Attempts-1, checkTarget, keyID)
	if err != nil {
		return err
	}
	if n, err := updated.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return errDrawingClosed
	}
	return s.addResponse(ctx, db, resp)
}
