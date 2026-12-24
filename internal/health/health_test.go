package health_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/health"
)

var errDown = errors.New("connection refused on 10.0.0.1")

type fakePinger struct {
	err      error
	deadline time.Duration
}

func (p *fakePinger) PingContext(ctx context.Context) error {
	if deadline, ok := ctx.Deadline(); ok {
		p.deadline = time.Until(deadline)
	}
	return p.err
}

func get(t *testing.T, handler http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
	return recorder
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	logs := &bytes.Buffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return logs
}

func TestHandler(t *testing.T) {
	t.Run("healthz does not depend on the database", func(t *testing.T) {
		response := get(t, health.NewHandler(&fakePinger{err: errDown}), "/healthz")

		assert.Equal(t, http.StatusOK, response.Code)
	})

	t.Run("readyz is ok when the ping succeeds within its timeout", func(t *testing.T) {
		pinger := &fakePinger{}

		response := get(t, health.NewHandler(pinger), "/readyz")

		assert.Equal(t, http.StatusOK, response.Code)
		assert.InDelta(t, 2*time.Second, pinger.deadline, float64(time.Second))
	})

	t.Run("readyz hides the cause and logs it once", func(t *testing.T) {
		logs := captureLogs(t)

		response := get(t, health.NewHandler(&fakePinger{err: errDown}), "/readyz")

		assert.Equal(t, http.StatusServiceUnavailable, response.Code)
		assert.Empty(t, response.Body.String())
		require.Equal(t, 1, strings.Count(logs.String(), "\n"))
		assert.Contains(t, logs.String(), `"level":"WARN"`)
		assert.Contains(t, logs.String(), errDown.Error())
	})
}
