package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

const (
	waitFor = 15 * time.Second
	tick    = 50 * time.Millisecond
)

func freePort(t *testing.T) string {
	t.Helper()
	var config net.ListenConfig
	listener, err := config.Listen(t.Context(), "tcp", ":0")
	require.NoError(t, err)
	address, ok := listener.Addr().(*net.TCPAddr)
	require.True(t, ok)
	require.NoError(t, listener.Close())
	return strconv.Itoa(address.Port)
}

func answersOK(ctx context.Context, url string) bool {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return false
	}
	return response.Body.Close() == nil && response.StatusCode == http.StatusOK
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	logs := &bytes.Buffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return logs
}

func TestRun(t *testing.T) {
	t.Run("openapi writes the document without configuration", func(t *testing.T) {
		t.Setenv("POSTGRES_HOST", "")
		stdout := &bytes.Buffer{}

		require.NoError(t, run(t.Context(), []string{"openapi"}, stdout))

		assert.Contains(t, stdout.String(), "title: NoFreeLunch")
		assert.Contains(t, stdout.String(), "/api/v1/version")
		assert.Contains(t, stdout.String(), "operationId: get-version")
	})

	for name, args := range map[string][]string{
		"unknown command": {"rollback"},
		"extra argument":  {"openapi", "now"},
	} {
		t.Run("refuses "+name, func(t *testing.T) {
			require.ErrorIs(t, run(t.Context(), args, io.Discard), errUsage)
		})
	}

	for name, args := range map[string][]string{
		"no argument":     nil,
		"serve command":   {"serve"},
		"migrate command": {"migrate"},
	} {
		t.Run(name+" needs the configuration", func(t *testing.T) {
			t.Setenv("POSTGRES_HOST", "")

			require.ErrorContains(t, run(t.Context(), args, io.Discard), "load configuration")
		})
	}
}

func TestMigrateThenServe(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test needs postgres")
	}
	container, err := postgres.Run(t.Context(), "postgres:19.0-alpine3.25", postgres.BasicWaitStrategies())
	testcontainers.CleanupContainer(t, container)
	require.NoError(t, err)
	host, err := container.Host(t.Context())
	require.NoError(t, err)
	port, err := container.MappedPort(t.Context(), "5432/tcp")
	require.NoError(t, err)

	t.Setenv("POSTGRES_HOST", host)
	t.Setenv("POSTGRES_PORT", strconv.Itoa(int(port.Num())))
	t.Setenv("POSTGRES_USER", "postgres")
	t.Setenv("POSTGRES_PASSWORD", "postgres")
	t.Setenv("POSTGRES_DB", "postgres")
	t.Setenv("POSTGRES_SSLMODE", "disable")

	t.Run("serve refuses pending migrations", func(t *testing.T) {
		t.Setenv("HTTP_PORT", freePort(t))
		t.Setenv("HEALTH_PORT", freePort(t))

		require.ErrorIs(t, run(t.Context(), []string{"serve"}, io.Discard), apperr.ErrConflict)
	})

	t.Run("migrate ignores the server ports and logs once", func(t *testing.T) {
		t.Setenv("HTTP_PORT", "not-a-port")
		t.Setenv("HEALTH_PORT", "not-a-port")
		logs := captureLogs(t)

		require.NoError(t, run(t.Context(), []string{"migrate"}, io.Discard))

		assert.Equal(t, 1, strings.Count(logs.String(), "database migrations applied"))
	})

	t.Run("serve answers and stops on cancellation", func(t *testing.T) {
		httpPort, healthPort := freePort(t), freePort(t)
		t.Setenv("HTTP_PORT", httpPort)
		t.Setenv("HEALTH_PORT", healthPort)
		ctx, cancel := context.WithCancel(t.Context())
		result := make(chan error, 1)
		go func() { result <- run(ctx, nil, io.Discard) }()

		require.Eventually(t, func() bool {
			return answersOK(t.Context(), "http://127.0.0.1:"+httpPort+"/api/v1/version") &&
				answersOK(t.Context(), "http://127.0.0.1:"+healthPort+"/readyz")
		}, waitFor, tick)
		cancel()

		select {
		case err := <-result:
			require.NoError(t, err)
		case <-time.After(waitFor):
			require.FailNow(t, "serve did not stop")
		}
	})
}
