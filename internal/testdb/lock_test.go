package testdb_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

func TestWaitForLock(t *testing.T) {
	db := testdb.New(t)

	t.Run("returns when a statement waits for a lock", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		holder, err := db.BeginTxx(t.Context(), nil)
		require.NoError(t, err)
		_, err = holder.ExecContext(t.Context(), "LOCK TABLE settings IN ACCESS EXCLUSIVE MODE")
		require.NoError(t, err)
		done := make(chan error, 1)
		go func() {
			_, err := db.ExecContext(t.Context(), "SELECT 1 FROM settings")
			done <- err
		}()

		testdb.WaitForLock(t, db)

		require.NoError(t, holder.Commit())
		require.NoError(t, <-done)
	})
}
