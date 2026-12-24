package testdb_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/postgres"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

func TestNew(t *testing.T) {
	t.Run("returns a migrated database", func(t *testing.T) {
		require.NoError(t, postgres.CheckMigrated(t.Context(), testdb.New(t)))
	})
}
