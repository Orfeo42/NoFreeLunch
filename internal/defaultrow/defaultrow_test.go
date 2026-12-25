package defaultrow_test

import (
	"context"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/defaultrow"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

const (
	firstID    = 1
	secondID   = 2
	archivedID = 3
	unknownID  = 999

	createTable = `CREATE TABLE choices (
		id bigint PRIMARY KEY, is_default boolean NOT NULL, archived_at timestamptz)`
	seedTable = `INSERT INTO choices (id, is_default, archived_at)
		VALUES (1, true, NULL), (2, false, NULL), (3, false, now())`
)

func statements() defaultrow.Statements {
	return defaultrow.Statements{
		LockAll: "SELECT id, is_default, archived_at IS NOT NULL AS archived FROM choices ORDER BY id FOR NO KEY UPDATE",
		Clear:   "UPDATE choices SET is_default = false WHERE is_default",
		Set:     "UPDATE choices SET is_default = true WHERE id = :id",
	}
}

func begin(t *testing.T, db *sqlx.DB) *sqlx.Tx {
	t.Helper()
	_, err := db.ExecContext(t.Context(), "DROP TABLE IF EXISTS choices")
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), createTable)
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), seedTable)
	require.NoError(t, err)
	tx, err := db.BeginTxx(context.Background(), nil)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, tx.Rollback()) })
	return tx
}

func defaults(t *testing.T, tx *sqlx.Tx) []int64 {
	t.Helper()
	found := []int64{}
	require.NoError(t, tx.SelectContext(t.Context(), &found, "SELECT id FROM choices WHERE is_default ORDER BY id"))
	return found
}

func TestMake(t *testing.T) {
	db := testdb.New(t)

	t.Run("moves the default", func(t *testing.T) {
		tx := begin(t, db)

		require.NoError(t, defaultrow.Make(t.Context(), tx, statements(), secondID))

		assert.Equal(t, []int64{secondID}, defaults(t, tx))
	})

	t.Run("the current default writes nothing", func(t *testing.T) {
		tx := begin(t, db)
		refusing := statements()
		refusing.Clear = "not a statement"

		require.NoError(t, defaultrow.Make(t.Context(), tx, refusing, firstID))

		assert.Equal(t, []int64{firstID}, defaults(t, tx))
	})

	t.Run("an archived row", func(t *testing.T) {
		err := defaultrow.Make(t.Context(), begin(t, db), statements(), archivedID)

		require.ErrorIs(t, err, apperr.ErrDefaultArchived)
	})

	t.Run("unknown id", func(t *testing.T) {
		err := defaultrow.Make(t.Context(), begin(t, db), statements(), unknownID)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("fails when the rows cannot be locked", func(t *testing.T) {
		broken := statements()
		broken.LockAll = "not a statement"

		err := defaultrow.Make(t.Context(), begin(t, db), broken, secondID)

		require.ErrorContains(t, err, "lock rows of the default")
	})

	t.Run("fails when the default cannot be cleared", func(t *testing.T) {
		broken := statements()
		broken.Clear = "not a statement"

		err := defaultrow.Make(t.Context(), begin(t, db), broken, secondID)

		require.ErrorContains(t, err, "clear default")
	})

	t.Run("fails when the default cannot be stored", func(t *testing.T) {
		broken := statements()
		broken.Set = "not a statement"

		err := defaultrow.Make(t.Context(), begin(t, db), broken, secondID)

		require.ErrorContains(t, err, "store default")
	})
}

func TestCheckArchivable(t *testing.T) {
	db := testdb.New(t)

	t.Run("a row that is not the default", func(t *testing.T) {
		require.NoError(t, defaultrow.CheckArchivable(t.Context(), begin(t, db), statements(), secondID))
	})

	t.Run("an archived row", func(t *testing.T) {
		require.NoError(t, defaultrow.CheckArchivable(t.Context(), begin(t, db), statements(), archivedID))
	})

	t.Run("the default", func(t *testing.T) {
		err := defaultrow.CheckArchivable(t.Context(), begin(t, db), statements(), firstID)

		require.ErrorIs(t, err, apperr.ErrDefaultRequired)
	})

	t.Run("unknown id", func(t *testing.T) {
		err := defaultrow.CheckArchivable(t.Context(), begin(t, db), statements(), unknownID)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})
}
