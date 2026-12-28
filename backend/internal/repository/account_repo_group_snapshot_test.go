package repository

import (
	"context"
	"errors"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/DATA-DOG/go-sqlmock"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

type groupPauseCache struct {
	service.SchedulerCache
	last *service.Account
}

func (c *groupPauseCache) SetAccount(_ context.Context, a *service.Account) error {
	c.last = a
	return nil
}

func TestGroupPauseRefreshesSchedulerOnlyAfterEvidenceCommit(t *testing.T) {
	db, mock := newSQLMock(t)
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	cache := &groupPauseCache{}
	repo := newAccountRepositoryWithSQL(client, db, cache)
	for _, commit := range []bool{false, true} {
		mock.ExpectBegin()
		mock.ExpectExec("UPDATE accounts SET extra").WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("INSERT INTO scheduler_outbox").WillReturnResult(sqlmock.NewResult(1, 1))
		tx, err := client.Tx(t.Context())
		require.NoError(t, err)
		ctx := dbent.NewTxContext(t.Context(), tx)
		require.NoError(t, repo.UpdateExtra(ctx, 42, map[string]any{service.AccountGroupPausesKey: map[string]any{"20": "paused"}}))
		require.Nil(t, cache.last)
		if !commit {
			mock.ExpectRollback()
			require.NoError(t, tx.Rollback())
			require.Nil(t, cache.last)
			continue
		}
		mock.ExpectCommit()
		mock.ExpectQuery(`SELECT .* FROM "accounts"`).WillReturnRows(sqlmock.NewRows([]string{"id", "extra"}).
			AddRow(42, []byte(`{"scheduling_paused_groups":{"20":"paused"}}`)))
		mock.ExpectQuery(`SELECT .* FROM "account_groups"`).WillReturnRows(sqlmock.NewRows([]string{"account_id", "group_id"}))
		require.NoError(t, tx.Commit())
		require.NotNil(t, cache.last)
		require.True(t, service.GroupSchedulingPaused(cache.last.Extra, 20))
	}
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestSetSchedulableRollsBackWhenOutboxFails(t *testing.T) {
	db, mock := newSQLMock(t)
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	repo := newAccountRepositoryWithSQL(client, db, nil)
	outboxErr := errors.New("outbox unavailable")
	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE "accounts" SET .*"schedulable"`).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO scheduler_outbox").WillReturnError(outboxErr)
	mock.ExpectRollback()
	require.ErrorIs(t, repo.SetSchedulable(t.Context(), 42, false), outboxErr)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestBindGroupsClearingLastGroupPublishesFormerMembership(t *testing.T) {
	db, mock := newSQLMock(t)
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	repo := newAccountRepositoryWithSQL(client, db, nil)
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT .* FROM "accounts" .* FOR UPDATE`).WithArgs(42).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(42))
	mock.ExpectQuery(`SELECT .* FROM "account_groups"`).WithArgs(42).
		WillReturnRows(sqlmock.NewRows([]string{"group_id"}).AddRow(81))
	mock.ExpectExec(`DELETE FROM "account_groups"`).WithArgs(42).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO scheduler_outbox").
		WithArgs(service.SchedulerOutboxEventAccountGroupsChanged, 42, nil, []byte(`{"group_ids":[81]}`)).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	require.NoError(t, repo.BindGroups(context.Background(), 42, nil))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestReplaceGroupAccountsPublishesChangedMembershipAtomically(t *testing.T) {
	outboxErr := errors.New("outbox unavailable")
	for _, tc := range []struct {
		name string
		ids  []int64
		want string
		err  error
	}{
		{"replace", []int64{2, 3, 2, -1}, `{"account_ids":[1,2,3],"group_ids":[81]}`, nil},
		{"clear", nil, `{"account_ids":[1,2],"group_ids":[81]}`, nil},
		{"rollback", nil, `{"account_ids":[1,2],"group_ids":[81]}`, outboxErr},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := newSQLMock(t)
			client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
			repo := newAccountRepositoryWithSQL(client, db, nil)
			mock.ExpectBegin()
			mock.ExpectQuery(`SELECT .* FROM "groups" .* FOR UPDATE`).
				WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(81))
			mock.ExpectQuery(`SELECT .* FROM "account_groups"`).WithArgs(81).
				WillReturnRows(sqlmock.NewRows([]string{"account_id"}).AddRow(1).AddRow(2))
			mock.ExpectExec(`DELETE FROM "account_groups"`).WithArgs(81).WillReturnResult(sqlmock.NewResult(0, 2))
			if len(tc.ids) > 0 {
				mock.ExpectExec(`INSERT INTO "account_groups"`).WillReturnResult(sqlmock.NewResult(0, 2))
			}
			insert := mock.ExpectExec("INSERT INTO scheduler_outbox").
				WithArgs(service.SchedulerOutboxEventAccountBulkChanged, nil, nil, []byte(tc.want))
			if tc.err != nil {
				insert.WillReturnError(tc.err)
				mock.ExpectRollback()
			} else {
				insert.WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			}
			require.ErrorIs(t, repo.ReplaceGroupAccounts(context.Background(), 81, tc.ids), tc.err)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
