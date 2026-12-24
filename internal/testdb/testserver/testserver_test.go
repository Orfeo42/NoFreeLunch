package testserver_test

import (
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/config"
	"github.com/Orfeo42/NoFreeLunch/internal/postgres"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb/testserver"
)

type role struct {
	Name       string `db:"rolname"`
	Superuser  bool   `db:"rolsuper"`
	CreateDB   bool   `db:"rolcreatedb"`
	CreateRole bool   `db:"rolcreaterole"`
	Owner      bool   `db:"owner"`
}

func open(t *testing.T, cfg config.Postgres) *sqlx.DB {
	t.Helper()
	db, err := postgres.Open(t.Context(), cfg)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	return db
}

func TestNewDatabase(t *testing.T) {
	t.Run("connects as the unprivileged owner of the database", func(t *testing.T) {
		cfg := testserver.NewDatabase(t)

		var current role
		require.NoError(t, open(t, cfg).GetContext(t.Context(), &current,
			`SELECT rolname, rolsuper, rolcreatedb, rolcreaterole,
				oid = (SELECT datdba FROM pg_database WHERE datname = current_database()) AS owner
			FROM pg_roles WHERE rolname = current_user`))

		assert.Equal(t, role{Name: cfg.User, Owner: true}, current)
	})

	t.Run("shares the server and separates the databases", func(t *testing.T) {
		first := testserver.NewDatabase(t)
		second := testserver.NewDatabase(t)
		_, err := open(t, first).ExecContext(t.Context(), "CREATE TABLE only_here (id int)")
		require.NoError(t, err)

		var found bool
		require.NoError(t, open(t, second).GetContext(t.Context(), &found, "SELECT to_regclass('only_here') IS NOT NULL"))

		assert.False(t, found)
		assert.Equal(t, first.Port, second.Port)
		assert.NotEqual(t, first.Database, second.Database)
	})
}
