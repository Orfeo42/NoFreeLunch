package testdb

import (
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
)

const (
	lockWait = 10 * time.Second
	lockPoll = 10 * time.Millisecond

	countLockWaiters = `SELECT count(*) FROM pg_stat_activity
		WHERE datname = current_database() AND wait_event_type = 'Lock'`
)

func WaitForLock(t *testing.T, db *sqlx.DB) {
	t.Helper()
	require.Eventually(t, func() bool {
		var waiting int
		return db.GetContext(t.Context(), &waiting, countLockWaiters) == nil && waiting > 0
	}, lockWait, lockPoll)
}
