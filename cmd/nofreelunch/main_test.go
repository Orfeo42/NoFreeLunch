package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb/testserver"
	"github.com/Orfeo42/NoFreeLunch/internal/testutil"
)

const (
	waitFor = 15 * time.Second
	tick    = 50 * time.Millisecond
)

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

func assertUsageError(t *testing.T, args ...string) {
	t.Helper()
	require.ErrorIs(t, run(t.Context(), args, nil, io.Discard), errUsage)
}

func assertNeedsConfiguration(t *testing.T, args ...string) {
	t.Helper()
	t.Setenv("POSTGRES_HOST", "")

	require.ErrorContains(t, run(t.Context(), args, nil, io.Discard), "load configuration")
}

func setUnreachableStorage(t *testing.T) {
	t.Helper()
	t.Setenv("S3_HOST", testutil.Loopback)
	t.Setenv("S3_PORT", strconv.Itoa(int(testutil.FreePort(t))))
	t.Setenv("S3_REGION", "garage")
	t.Setenv("S3_ACCESS_KEY_ID", "id")
	t.Setenv("S3_SECRET_ACCESS_KEY", "secret")
	t.Setenv("S3_BUCKET", "bucket")
}

func TestRegistrars(t *testing.T) {
	t.Run("registers without a database", func(t *testing.T) {
		_, spec := httpapi.New(openAPIVersion, registrars(nil, nil)...)

		assert.Contains(t, spec.Paths, "/api/v1/settings")
		assert.Contains(t, spec.Paths, "/api/v1/company")
		assert.Contains(t, spec.Paths, "/api/v1/customers")
		assert.Contains(t, spec.Paths, "/api/v1/vat-rates")
		assert.Contains(t, spec.Paths, "/api/v1/products")
		assert.Contains(t, spec.Paths, "/api/v1/stock")
		assert.Contains(t, spec.Paths, "/api/v1/cash-receipts")
	})
}

func TestRun(t *testing.T) {
	t.Run("openapi writes the document without configuration", func(t *testing.T) {
		t.Setenv("POSTGRES_HOST", "")
		stdout := &bytes.Buffer{}

		require.NoError(t, run(t.Context(), []string{"openapi"}, nil, stdout))

		assert.Contains(t, stdout.String(), "title: NoFreeLunch")
		assert.Contains(t, stdout.String(), "/api/v1/version")
		assert.Contains(t, stdout.String(), "operationId: get-version")
		assert.Contains(t, stdout.String(), "operationId: list-settings")
		assert.Contains(t, stdout.String(), "operationId: create-stock-movement")
		assert.Contains(t, stdout.String(), "operationId: update-settings")
		assert.Contains(t, stdout.String(), "operationId: list-setting-changes")
		assert.Contains(t, stdout.String(), "operationId: get-company")
		assert.Contains(t, stdout.String(), "operationId: update-company")
		assert.Contains(t, stdout.String(), "operationId: get-company-logo")
		assert.Contains(t, stdout.String(), "operationId: update-company-logo")
		assert.Contains(t, stdout.String(), "operationId: delete-company-logo")
		assert.Contains(t, stdout.String(), "operationId: list-customers")
		assert.Contains(t, stdout.String(), "operationId: create-customer")
		assert.Contains(t, stdout.String(), "operationId: get-customer")
		assert.Contains(t, stdout.String(), "operationId: update-customer")
		assert.Contains(t, stdout.String(), "operationId: archive-customer")
		assert.Contains(t, stdout.String(), "operationId: restore-customer")
		assert.Contains(t, stdout.String(), "operationId: list-vat-rates")
		assert.Contains(t, stdout.String(), "operationId: list-numberings")
		assert.Contains(t, stdout.String(), "operationId: list-products")
	})

	t.Run("refuses unknown command", func(t *testing.T) {
		assertUsageError(t, "rollback")
	})

	t.Run("refuses extra argument", func(t *testing.T) {
		assertUsageError(t, "openapi", "now")
	})

	t.Run("no argument needs the configuration", func(t *testing.T) {
		assertNeedsConfiguration(t)
	})

	t.Run("serve refuses a web directory without an interface", func(t *testing.T) {
		t.Setenv("POSTGRES_HOST", "127.0.0.1")
		t.Setenv("POSTGRES_PORT", "1")
		t.Setenv("POSTGRES_USER", "app")
		t.Setenv("POSTGRES_PASSWORD", "app")
		t.Setenv("POSTGRES_DB", "billing")
		t.Setenv("WEB_DIR", t.TempDir())
		setUnreachableStorage(t)

		require.ErrorContains(t, run(t.Context(), []string{"serve"}, nil, io.Discard), "open web interface")
	})

	t.Run("serve command needs the configuration", func(t *testing.T) {
		assertNeedsConfiguration(t, "serve")
	})

	t.Run("migrate command needs the configuration", func(t *testing.T) {
		assertNeedsConfiguration(t, "migrate")
	})

	t.Run("import needs the configuration", func(t *testing.T) {
		assertNeedsConfiguration(t, "import")
	})

	t.Run("confirmed import needs the configuration", func(t *testing.T) {
		assertNeedsConfiguration(t, "import", "--confirm")
	})

	t.Run("import refuses another flag", func(t *testing.T) {
		assertUsageError(t, "import", "--force")
	})

	t.Run("confirm belongs to import only", func(t *testing.T) {
		assertUsageError(t, "serve", "--confirm")
	})
}

func TestMigrateThenServe(t *testing.T) {
	database := testserver.NewDatabase(t)

	t.Setenv("POSTGRES_HOST", database.Host)
	t.Setenv("POSTGRES_PORT", strconv.Itoa(int(database.Port)))
	t.Setenv("POSTGRES_USER", database.User)
	t.Setenv("POSTGRES_PASSWORD", database.Password)
	t.Setenv("POSTGRES_DB", database.Database)
	t.Setenv("POSTGRES_SSLMODE", database.SSLMode)
	setUnreachableStorage(t)

	t.Run("serve refuses pending migrations", func(t *testing.T) {
		t.Setenv("HTTP_PORT", strconv.Itoa(int(testutil.FreePort(t))))
		t.Setenv("HEALTH_PORT", strconv.Itoa(int(testutil.FreePort(t))))

		require.ErrorIs(t, run(t.Context(), []string{"serve"}, nil, io.Discard), apperr.ErrConflict)
	})

	t.Run("migrate ignores the server ports and logs once", func(t *testing.T) {
		t.Setenv("HTTP_PORT", "not-a-port")
		t.Setenv("HEALTH_PORT", "not-a-port")
		logs := testutil.CaptureLogs(t)

		require.NoError(t, run(t.Context(), []string{"migrate"}, nil, io.Discard))

		assert.Equal(t, 1, strings.Count(logs.String(), "database migrations applied"))
	})

	t.Run("import refuses a file that is not a workbook", func(t *testing.T) {
		err := run(t.Context(), []string{"import"}, strings.NewReader("nothing"), io.Discard)

		require.ErrorContains(t, err, "open workbook")
	})

	t.Run("serve with a web directory answers both the api and the interface", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>shell</html>"), 0o600))
		httpPort := strconv.Itoa(int(testutil.FreePort(t)))
		t.Setenv("HTTP_PORT", httpPort)
		t.Setenv("HEALTH_PORT", strconv.Itoa(int(testutil.FreePort(t))))
		t.Setenv("WEB_DIR", dir)
		ctx, cancel := context.WithCancel(t.Context())
		result := make(chan error, 1)
		go func() { result <- run(ctx, nil, nil, io.Discard) }()

		require.Eventually(t, func() bool {
			return answersOK(t.Context(), "http://127.0.0.1:"+httpPort+"/api/v1/version") &&
				answersOK(t.Context(), "http://127.0.0.1:"+httpPort+"/customers")
		}, waitFor, tick)
		assert.False(t, answersOK(t.Context(), "http://127.0.0.1:"+httpPort+"/api/v1/missing"))
		cancel()

		select {
		case err := <-result:
			require.NoError(t, err)
		case <-time.After(waitFor):
			require.FailNow(t, "serve did not stop")
		}
	})

	t.Run("serve answers and stops on cancellation", func(t *testing.T) {
		httpPort, healthPort := strconv.Itoa(int(testutil.FreePort(t))), strconv.Itoa(int(testutil.FreePort(t)))
		t.Setenv("HTTP_PORT", httpPort)
		t.Setenv("HEALTH_PORT", healthPort)
		ctx, cancel := context.WithCancel(t.Context())
		result := make(chan error, 1)
		go func() { result <- run(ctx, nil, nil, io.Discard) }()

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
