package testdb

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/postgres"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb/testserver"
)

const (
	singleConnection    = 1
	parallelConnections = 10
	hangTimeout         = 15 * time.Second
	hangProbeInterval   = time.Second
)

func New(t *testing.T) *sqlx.DB {
	t.Helper()
	cfg := testserver.NewDatabase(t)
	cfg.MaxConnections = singleConnection
	db, err := postgres.Open(t.Context(), cfg)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })

	watch, stop := context.WithCancel(context.WithoutCancel(t.Context()))
	stopped := make(chan struct{})
	t.Cleanup(func() {
		stop()
		<-stopped
	})
	go func() {
		defer close(stopped)
		for {
			probe, cancel := context.WithTimeout(watch, hangTimeout)
			conn, err := db.Conn(probe)
			cancel()
			if err != nil {
				if errors.Is(err, context.DeadlineExceeded) {
					t.Errorf("no database connection became free for %s: either code takes a second connection "+
						"while it holds one (pass the transaction on), or the test needs testdb.AllowParallel; "+
						"closing the pool", hangTimeout)
					assert.NoError(t, db.Close())
				}
				return
			}
			assert.NoError(t, conn.Close())
			select {
			case <-watch.Done():
				return
			case <-time.After(hangProbeInterval):
			}
		}
	}()

	require.NoError(t, postgres.Migrate(t.Context(), db))
	return db
}

func AllowParallel(t *testing.T, db *sqlx.DB) {
	t.Helper()
	db.SetMaxOpenConns(parallelConnections)
	t.Cleanup(func() { db.SetMaxOpenConns(singleConnection) })
}
