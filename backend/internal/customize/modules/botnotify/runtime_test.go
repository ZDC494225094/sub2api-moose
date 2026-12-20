package botnotify

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestBotWorkerReleasesLockOnStop(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	r := NewRuntime(&Store{DB: db}, map[string]Platform{"qq": &testPlatform{}}, &testData{}, enabledState{true})
	defer r.stopAllWorkers()
	bot := BotEntry{ID: 7, Platform: "qq", Config: Config{BotToken: "test", PushEnabled: true}}
	mock.ExpectQuery("SELECT pg_try_advisory_lock").WithArgs(20261017, 770007).
		WillReturnRows(sqlmock.NewRows([]string{"locked"}).AddRow(true))
	mock.ExpectQuery("SELECT last_push_at, updated_at").WithArgs(7).
		WillReturnRows(sqlmock.NewRows([]string{"last_push_at", "updated_at"}).AddRow(nil, time.Now()))
	mock.ExpectQuery("SELECT pg_advisory_unlock").WithArgs(20261017, 770007).
		WillReturnRows(sqlmock.NewRows([]string{"unlocked"}).AddRow(true))

	r.reconcile(t.Context(), []BotEntry{bot})
	require.Eventually(t, func() bool { return r.Status(bot.ID).NextPushAt != nil }, time.Second, time.Millisecond)
	r.stopWorker(bot.ID)
	require.False(t, r.Status(bot.ID).Pushing)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestBotWorkerWaitingForLeaseDoesNotUnlockAnotherSession(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	r := NewRuntime(&Store{DB: db}, map[string]Platform{"qq": &testPlatform{}}, &testData{}, enabledState{true})
	defer r.stopAllWorkers()
	bot := BotEntry{ID: 7, Platform: "qq", Config: Config{BotToken: "test", ReceiveEnabled: true}}
	mock.ExpectQuery("SELECT pg_try_advisory_lock").WithArgs(20261017, 770007).
		WillReturnRows(sqlmock.NewRows([]string{"locked"}).AddRow(false))

	r.reconcile(t.Context(), []BotEntry{bot})
	require.Eventually(t, func() bool { return r.Status(bot.ID).WaitingForLease }, time.Second, time.Millisecond)
	require.False(t, r.Status(bot.ID).Polling)
	r.stopWorker(bot.ID)
	require.False(t, r.Status(bot.ID).WaitingForLease)
	require.Equal(t, 1, db.Stats().Idle)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestBotLeaseDiscardsSessionOnUncertainLockResult(t *testing.T) {
	for _, operation := range []string{"acquire", "release"} {
		t.Run(operation, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer db.Close()
			r := NewRuntime(&Store{DB: db}, nil, nil, enabledState{true})
			lock := mock.ExpectQuery("SELECT pg_try_advisory_lock").WithArgs(20261017, 770007)
			if operation == "acquire" {
				lock.WillReturnError(errors.New("lost reply"))
			} else {
				lock.WillReturnRows(sqlmock.NewRows([]string{"locked"}).AddRow(true))
				mock.ExpectQuery("SELECT pg_advisory_unlock").WithArgs(20261017, 770007).
					WillReturnError(context.DeadlineExceeded)
			}
			mock.ExpectClose()
			conn, err := r.acquireLease(t.Context(), 7)
			if operation == "acquire" {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				releaseBotLease(conn, 7)
			}
			require.Zero(t, db.Stats().OpenConnections)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
