package wiring

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/account"
	"github.com/Wei-Shaw/sub2api/ent/accountgroup"
	"github.com/Wei-Shaw/sub2api/ent/group"
	"github.com/Wei-Shaw/sub2api/internal/customize/modules/iqmonitor"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

type iqMonitorAccounts struct {
	client *ent.Client
	admin  service.AdminService
}

// Lock the account before reading the current set of bindings. This also
// serializes different targets evaluating the same shared account.
func lockProbeAccount(ctx context.Context, db *ent.Client, id int64) (*ent.Account, error) {
	return db.Account.Query().Where(account.IDEQ(id), account.DeletedAtIsNil()).
		ForUpdate().Select(account.FieldID, account.FieldSchedulable, account.FieldExtra).Only(ctx)
}

// Commit the scheduler change, its outbox event and the evidence together.
// The host refreshes cached accounts after commit, before the next attempt.
func (a iqMonitorAccounts) disable(ctx context.Context, route iqmonitor.CallRoute, record func(iqmonitor.SQLExecutor, string) error) error {
	tx, err := a.client.Tx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	db := tx.Client()
	action, err := a.pauseInGroup(ent.NewTxContext(ctx, tx), db, route)
	if err != nil {
		return err
	}
	if err := record(db, action); err != nil {
		return err
	}
	return tx.Commit()
}

func (a iqMonitorAccounts) pauseInGroup(ctx context.Context, db *ent.Client, route iqmonitor.CallRoute) (string, error) {
	acc, err := lockProbeAccount(ctx, db, route.AccountID)
	if ent.IsNotFound(err) {
		return iqmonitor.ActionGroupChanged, nil
	}
	if err != nil {
		return "", err
	}
	var bindings []int64
	err = db.AccountGroup.Query().Where(accountgroup.AccountIDEQ(acc.ID), accountgroup.HasGroupWith(group.DeletedAtIsNil())).
		Unique(false).ForUpdate().Select(accountgroup.FieldGroupID).Scan(ctx, &bindings)
	if err != nil {
		return "", err
	}
	if !slices.Contains(bindings, route.GroupID) {
		return iqmonitor.ActionGroupChanged, nil
	}
	if !acc.Schedulable || service.GroupSchedulingPaused(acc.Extra, route.GroupID) {
		return iqmonitor.ActionAlreadyDisabled, nil
	}
	if len(bindings) == 1 {
		updated, err := a.admin.SetAccountSchedulable(ctx, acc.ID, false)
		if err != nil {
			return "", err
		}
		if updated == nil || updated.Schedulable {
			return "", errors.New("账号仍可调度")
		}
		return iqmonitor.ActionDisabled, nil
	}
	// Keep the account bound and preserve all per-group priorities. The
	// account-wide switch would also take it out of unrelated pools.
	pauses, _ := acc.Extra[service.AccountGroupPausesKey].(map[string]any)
	if pauses == nil {
		pauses = make(map[string]any)
	}
	pauses[strconv.FormatInt(route.GroupID, 10)] = time.Now().UTC().Format(time.RFC3339Nano)
	err = a.admin.UpdateAccountExtra(ctx, acc.ID, map[string]any{service.AccountGroupPausesKey: pauses})
	return iqmonitor.ActionGroupDisabled, err
}

// Active pauses are independent of the drawing retention period. This list
// is fetched on demand, not on every status poll.
func (a iqMonitorAccounts) groupPauses(ctx context.Context) ([]iqmonitor.GroupPause, error) {
	rows, err := a.client.QueryContext(ctx, `SELECT a.id, a.name, g.id, g.name, a.extra -> $1::text ->> g.id::text
FROM accounts a JOIN account_groups ag ON ag.account_id = a.id JOIN groups g ON g.id = ag.group_id
WHERE a.deleted_at IS NULL AND g.deleted_at IS NULL AND a.extra -> $1::text ->> g.id::text <> ''
ORDER BY 5 DESC, a.id, g.id`, service.AccountGroupPausesKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []iqmonitor.GroupPause{}
	for rows.Next() {
		var p iqmonitor.GroupPause
		if err := rows.Scan(&p.AccountID, &p.AccountName, &p.GroupID, &p.GroupName, &p.PausedAt); err != nil {
			return nil, err
		}
		items = append(items, p)
	}
	return items, rows.Err()
}

func (a iqMonitorAccounts) resumeGroup(ctx context.Context, pause iqmonitor.GroupPause) (bool, error) {
	tx, err := a.client.Tx(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	acc, err := lockProbeAccount(ctx, tx.Client(), pause.AccountID)
	if ent.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	pauses, _ := acc.Extra[service.AccountGroupPausesKey].(map[string]any)
	key := strconv.FormatInt(pause.GroupID, 10)
	if pause.PausedAt == "" || pauses[key] != pause.PausedAt {
		return false, nil
	}
	delete(pauses, key)
	if err := a.admin.UpdateAccountExtra(ent.NewTxContext(ctx, tx), acc.ID, map[string]any{service.AccountGroupPausesKey: pauses}); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}
