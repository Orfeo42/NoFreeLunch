package health_test

import (
	"database/sql"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/health"
	"github.com/Orfeo42/NoFreeLunch/internal/testutil"
)

const pingTimeout = 2 * time.Second

func pool(t *testing.T, port uint16) *sql.DB {
	t.Helper()
	address := net.JoinHostPort(testutil.Loopback, strconv.Itoa(int(port)))
	db, err := sql.Open("pgx", "postgres://"+address+"/billing?sslmode=disable")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	return db
}

func get(t *testing.T, handler http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
	return recorder
}

func TestHandler(t *testing.T) {
	t.Run("healthz does not depend on the database", func(t *testing.T) {
		response := get(t, health.NewHandler(pool(t, testutil.FreePort(t))), "/healthz")

		assert.Equal(t, http.StatusOK, response.Code)
	})

	t.Run("readyz hides the cause and logs it once", func(t *testing.T) {
		db := pool(t, testutil.FreePort(t))
		logs := testutil.CaptureLogs(t)

		response := get(t, health.NewHandler(db), "/readyz")

		assert.Equal(t, http.StatusServiceUnavailable, response.Code)
		assert.Empty(t, response.Body.String())
		require.Equal(t, 1, strings.Count(logs.String(), "\n"))
		assert.Contains(t, logs.String(), `"level":"WARN"`)
		assert.Contains(t, logs.String(), "connection refused")
	})

	t.Run("readyz gives up on a silent database after the ping timeout", func(t *testing.T) {
		silent, port := testutil.Listen(t, 0)
		t.Cleanup(func() { require.NoError(t, silent.Close()) })
		db := pool(t, port)
		testutil.CaptureLogs(t)
		begin := time.Now()

		response := get(t, health.NewHandler(db), "/readyz")

		assert.Equal(t, http.StatusServiceUnavailable, response.Code)
		assert.InDelta(t, pingTimeout, time.Since(begin), float64(time.Second))
	})
}
