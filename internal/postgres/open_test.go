package postgres

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgproto3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/config"
)

const (
	secret       = "hunter2-very-secret"
	loopback     = "127.0.0.1"
	lateStart    = 3 * time.Second
	cancelAfter  = 500 * time.Millisecond
	codeBadLogin = "28P01"
)

func unreachableConfig(port uint16) config.Postgres {
	return config.Postgres{
		Host: loopback, Port: port, User: "app", Password: secret, Database: "billing", SSLMode: "disable",
	}
}

func listen(t *testing.T, port uint16) (net.Listener, uint16) {
	t.Helper()
	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(context.Background(), "tcp", net.JoinHostPort(loopback, strconv.Itoa(int(port))))
	require.NoError(t, err)
	address, ok := listener.Addr().(*net.TCPAddr)
	require.True(t, ok)
	return listener, uint16(address.Port)
}

func refusingServer(t *testing.T, code string) (uint16, *atomic.Int32) {
	t.Helper()
	listener, port := listen(t, 0)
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
		if testing.Short() {
			t.Skip("integration test needs postgres")
		}

		db, err := Open(t.Context(), testConfig)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, db.Close()) })

		var user string
		require.NoError(t, db.GetContext(t.Context(), &user, "SELECT current_user"))
		assert.Equal(t, testUser, user)
	})

	badMode := unreachableConfig(1)
	badMode.SSLMode = "nonsense"
	badHost := unreachableConfig(1)
	badHost.Host = "bad host/with?chars"

	for name, cfg := range map[string]config.Postgres{
		"unreachable server": unreachableConfig(1),
		"invalid sslmode":    badMode,
		"invalid host":       badHost,
	} {
		t.Run("hides the password on "+name, func(t *testing.T) {
			db, err := Open(t.Context(), cfg)

			require.Error(t, err)
			assert.Nil(t, db)
			assert.NotContains(t, err.Error(), secret)
		})
	}
}

func TestWaitOpen(t *testing.T) {
	t.Run("succeeds when the database appears late", func(t *testing.T) {
		if testing.Short() {
			t.Skip("integration test needs postgres")
		}
		reserved, port := listen(t, 0)
		require.NoError(t, reserved.Close())
		cfg := testConfig
		cfg.Host, cfg.Port = loopback, port
		target := net.JoinHostPort(testConfig.Host, strconv.Itoa(int(testConfig.Port)))
		started := make(chan net.Listener, 1)
		done := make(chan struct{})
		go func() {
			defer close(done)
			defer close(started)
			time.Sleep(lateStart)
			var listenConfig net.ListenConfig
			listener, err := listenConfig.Listen(context.Background(), "tcp", net.JoinHostPort(loopback, strconv.Itoa(int(port))))
			if err != nil {
				t.Error(err)
				return
			}
			started <- listener
			forward(t, listener, target)
		}()
		begin := time.Now()

		db, err := WaitOpen(t.Context(), cfg)

		require.NoError(t, err)
		assert.GreaterOrEqual(t, time.Since(begin), lateStart)
		require.NoError(t, db.Close())
		require.NoError(t, (<-started).Close())
		<-done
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

	for _, code := range []string{codeCannotConnectNow, codeAdminShutdown} {
		t.Run("retries a server answering "+code, func(t *testing.T) {
			logs := &bytes.Buffer{}
			previous := slog.Default()
			slog.SetDefault(slog.New(slog.NewJSONHandler(logs, nil)))
			t.Cleanup(func() { slog.SetDefault(previous) })
			port, connections := refusingServer(t, code)
			ctx, cancel := context.WithTimeout(t.Context(), lateStart)
			defer cancel()

			_, err := WaitOpen(ctx, unreachableConfig(port))

			require.ErrorIs(t, err, context.DeadlineExceeded)
			assert.Greater(t, connections.Load(), int32(1))
			assert.Equal(t, 1, bytes.Count(logs.Bytes(), []byte("waiting for database")))
			assert.NotContains(t, logs.String(), secret)
		})
	}

	t.Run("fails at once on any other server error", func(t *testing.T) {
		port, connections := refusingServer(t, codeBadLogin)

		_, err := WaitOpen(t.Context(), unreachableConfig(port))

		var serverErr *pgconn.PgError
		require.ErrorAs(t, err, &serverErr)
		assert.Equal(t, codeBadLogin, serverErr.Code)
		assert.EqualValues(t, 1, connections.Load())
	})

	wrongPassword := func(cfg *config.Postgres) { cfg.Password = secret }
	unknownDatabase := func(cfg *config.Postgres) { cfg.Database = "missing" }
	for name, change := range map[string]func(*config.Postgres){
		"wrong password":   wrongPassword,
		"unknown database": unknownDatabase,
	} {
		t.Run("fails at once on "+name, func(t *testing.T) {
			if testing.Short() {
				t.Skip("integration test needs postgres")
			}
			cfg := testConfig
			change(&cfg)
			begin := time.Now()

			_, err := WaitOpen(t.Context(), cfg)

			var serverErr *pgconn.PgError
			require.ErrorAs(t, err, &serverErr)
			assert.Less(t, time.Since(begin), retryInterval)
		})
	}

	t.Run("fails at once on an invalid configuration", func(t *testing.T) {
		cfg := unreachableConfig(1)
		cfg.SSLMode = "nonsense"
		begin := time.Now()

		_, err := WaitOpen(t.Context(), cfg)

		require.ErrorContains(t, err, "parse database configuration")
		assert.Less(t, time.Since(begin), retryInterval)
	})
}
