package testdb_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/postgres"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

func TestNew(t *testing.T) {
	t.Run("returns a migrated database", func(t *testing.T) {
		require.NoError(t, postgres.CheckMigrated(t.Context(), testdb.New(t)))
	})

	t.Run("returns a pool of one connection", func(t *testing.T) {
		assert.Equal(t, 1, testdb.New(t).Stats().MaxOpenConnections)
	})
}

func TestAllowParallel(t *testing.T) {
	db := testdb.New(t)

	t.Run("lets a second connection be taken", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		first, err := db.Conn(t.Context())
		require.NoError(t, err)

		second, err := db.Conn(t.Context())

		require.NoError(t, err)
		require.NoError(t, first.Close())
		require.NoError(t, second.Close())
	})

	t.Run("goes back to one connection after the subtest", func(t *testing.T) {
		assert.Equal(t, 1, db.Stats().MaxOpenConnections)
	})
}
