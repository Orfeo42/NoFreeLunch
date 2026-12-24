package postgres

import (
	"context"
	"errors"
	"io"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/config"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb/testserver"
	"github.com/Orfeo42/NoFreeLunch/internal/testutil"
)

const (
	secret       = "hunter2-very-secret"
	lateStart    = 3 * time.Second
	cancelAfter  = 500 * time.Millisecond
	codeBadLogin = "28P01"
	limit        = 3
)

func unreachableConfig(port uint16) config.Postgres {
	return config.Postgres{
		Host: testutil.Loopback, Port: port, User: "app", Password: secret, Database: "billing", SSLMode: "disable",
	}
}

func refusingServer(t *testing.T, code string) (uint16, *atomic.Int32) {
	t.Helper()
	listener, port := testutil.Listen(t, 0)
	t.Cleanup(func() { assert.NoError(t, listener.Close()) })
	connections := &atomic.Int32{}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			connections.Add(1)
			backend := pgproto3.NewBackend(conn, conn)
			_, err = backend.ReceiveStartupMessage()
			assert.NoError(t, err)
			backend.Send(&pgproto3.ErrorResponse{Severity: "FATAL", Code: code, Message: "refused"})
			assert.NoError(t, backend.Flush())
			assert.NoError(t, conn.Close())
		}
	}()
	return port, connections
}

func assertHidesPassword(t *testing.T, cfg config.Postgres) {
	t.Helper()

	db, err := Open(t.Context(), cfg)

	require.Error(t, err)
	assert.Nil(t, db)
	assert.NotContains(t, err.Error(), secret)
}

func assertRetries(t *testing.T, code string) {
	t.Helper()
	port, connections := refusingServer(t, code)
	ctx, cancel := context.WithTimeout(t.Context(), lateStart)
	defer cancel()

	_, err := WaitOpen(ctx, unreachableConfig(port))

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Greater(t, connections.Load(), int32(1))
}

func assertServerRejectsAtOnce(t *testing.T, cfg config.Postgres) {
	t.Helper()
	begin := time.Now()

	_, err := WaitOpen(t.Context(), cfg)

	var serverErr *pgconn.PgError
	require.ErrorAs(t, err, &serverErr)
	assert.Less(t, time.Since(begin), retryInterval)
}

func forward(t *testing.T, listener net.Listener, target string) {
	t.Helper()
	var pipes sync.WaitGroup
	defer pipes.Wait()
	pipe := func(dst, src net.Conn) {
		if _, err := io.Copy(dst, src); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Log(err)
		}
		if err := dst.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Log(err)
		}
	}
	for {
		client, err := listener.Accept()
		if err != nil {
			return
		}
		var dialer net.Dialer
		server, err := dialer.DialContext(context.Background(), "tcp", target)
		if err != nil {
			t.Error(err)
			return
		}
		pipes.Go(func() { pipe(server, client) })
		pipes.Go(func() { pipe(client, server) })
	}
}

func TestOpen(t *testing.T) {
	t.Run("connects with a password full of reserved characters", func(t *testing.T) {
		cfg := testserver.NewDatabase(t)

		db, err := Open(t.Context(), cfg)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, db.Close()) })

		var user string
		require.NoError(t, db.GetContext(t.Context(), &user, "SELECT current_user"))
		assert.Equal(t, cfg.User, user)
	})

	t.Run("keeps up to the maximum of connections open and idle", func(t *testing.T) {
		cfg := testserver.NewDatabase(t)
		cfg.MaxConnections = limit
		db, err := Open(t.Context(), cfg)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, db.Close()) })
		first, err := db.Conn(t.Context())
		require.NoError(t, err)
		second, err := db.Conn(t.Context())
		require.NoError(t, err)
		third, err := db.Conn(t.Context())
		require.NoError(t, err)
		ctx, cancel := context.WithTimeout(t.Context(), cancelAfter)
		defer cancel()

		_, err = db.Conn(ctx)

		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.NoError(t, first.Close())
		require.NoError(t, second.Close())
		require.NoError(t, third.Close())
		assert.Equal(t, limit, db.Stats().MaxOpenConnections)
		assert.Equal(t, limit, db.Stats().Idle)
	})

	t.Run("hides the password on unreachable server", func(t *testing.T) {
		assertHidesPassword(t, unreachableConfig(1))
	})

	t.Run("hides the password on invalid sslmode", func(t *testing.T) {
		cfg := unreachableConfig(1)
		cfg.SSLMode = "nonsense"

		assertHidesPassword(t, cfg)
	})

	t.Run("hides the password on invalid host", func(t *testing.T) {
		cfg := unreachableConfig(1)
		cfg.Host = "bad host/with?chars"

		assertHidesPassword(t, cfg)
	})
}

func TestWaitOpen(t *testing.T) {
	t.Run("succeeds when the database appears late", func(t *testing.T) {
		cfg := testserver.NewDatabase(t)
		target := net.JoinHostPort(cfg.Host, strconv.Itoa(int(cfg.Port)))
		port := testutil.FreePort(t)
		cfg.Host, cfg.Port = testutil.Loopback, port
		var db *sqlx.DB
		var err error
		opened := make(chan struct{})
		begin := time.Now()
		go func() {
			defer close(opened)
			db, err = WaitOpen(t.Context(), cfg)
		}()
		time.Sleep(lateStart)
		listener, _ := testutil.Listen(t, port)
		forwarded := make(chan struct{})
		go func() {
			defer close(forwarded)
			forward(t, listener, target)
		}()

		<-opened

		require.NoError(t, err)
		assert.GreaterOrEqual(t, time.Since(begin), lateStart)
		require.NoError(t, db.Close())
		require.NoError(t, listener.Close())
		<-forwarded
	})

	t.Run("stops on cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		time.AfterFunc(cancelAfter, cancel)
		begin := time.Now()

		db, err := WaitOpen(ctx, unreachableConfig(1))

		require.ErrorIs(t, err, context.Canceled)
		assert.Nil(t, db)
		assert.Less(t, time.Since(begin), retryInterval)
		assert.NotContains(t, err.Error(), secret)
	})

	t.Run("retries a server that is starting up", func(t *testing.T) {
		assertRetries(t, codeCannotConnectNow)
	})

	t.Run("retries a server that is shutting down", func(t *testing.T) {
		assertRetries(t, codeAdminShutdown)
	})

	t.Run("fails at once on any other server error", func(t *testing.T) {
		port, connections := refusingServer(t, codeBadLogin)

		_, err := WaitOpen(t.Context(), unreachableConfig(port))

		var serverErr *pgconn.PgError
		require.ErrorAs(t, err, &serverErr)
		assert.Equal(t, codeBadLogin, serverErr.Code)
		assert.EqualValues(t, 1, connections.Load())
	})

	t.Run("fails at once on wrong password", func(t *testing.T) {
		cfg := testserver.NewDatabase(t)
		cfg.Password = secret

		assertServerRejectsAtOnce(t, cfg)
	})

	t.Run("fails at once on unknown database", func(t *testing.T) {
		cfg := testserver.NewDatabase(t)
		cfg.Database = "missing"

		assertServerRejectsAtOnce(t, cfg)
	})

	t.Run("fails at once on an invalid configuration", func(t *testing.T) {
		cfg := unreachableConfig(1)
		cfg.SSLMode = "nonsense"
		begin := time.Now()

		_, err := WaitOpen(t.Context(), cfg)

		require.ErrorContains(t, err, "parse database configuration")
		assert.Less(t, time.Since(begin), retryInterval)
	})
}
