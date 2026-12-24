package webui_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/testutil"
	"github.com/Orfeo42/NoFreeLunch/internal/webui"
)

const (
	index     = "<html>shell</html>"
	script    = "console.log(1)"
	secret    = "outside-secret"
	immutable = "public, max-age=31536000, immutable"
	fileMode  = 0o600
	dirMode   = 0o700
)

func write(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), dirMode))
	require.NoError(t, os.WriteFile(path, []byte(content), fileMode))
}

func site(t *testing.T) string {
	t.Helper()
	parent := t.TempDir()
	dir := filepath.Join(parent, "web")
	write(t, filepath.Join(dir, "index.html"), index)
	write(t, filepath.Join(dir, "favicon.svg"), "<svg/>")
	write(t, filepath.Join(dir, "assets", "app.js"), script)
	write(t, filepath.Join(parent, "secret.txt"), secret)
	require.NoError(t, os.Symlink(filepath.Join(parent, "secret.txt"), filepath.Join(dir, "link.txt")))
	return dir
}

func request(t *testing.T, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	handler, err := webui.NewHandler(site(t))
	require.NoError(t, err)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), method, target, nil))
	assert.Equal(t, "nosniff", response.Header().Get("X-Content-Type-Options"))
	return response
}

func assertServes(t *testing.T, target, body, cacheControl string) {
	t.Helper()

	response := request(t, http.MethodGet, target)

	assert.Equal(t, http.StatusOK, response.Code)
	assert.Equal(t, body, response.Body.String())
	assert.Equal(t, cacheControl, response.Header().Get("Cache-Control"))
}

func assertMissing(t *testing.T, target string) {
	t.Helper()

	response := request(t, http.MethodGet, target)

	assert.Equal(t, http.StatusNotFound, response.Code)
	assert.Equal(t, "no-cache", response.Header().Get("Cache-Control"))
	assert.NotContains(t, response.Body.String(), secret)
}

func handlerFor(t *testing.T, dir string) http.Handler {
	t.Helper()
	handler, err := webui.NewHandler(dir)
	require.NoError(t, err)
	return handler
}

func conditional(t *testing.T, handler http.Handler, method, target, header, value string) *httptest.ResponseRecorder {
	t.Helper()
	incoming := httptest.NewRequestWithContext(t.Context(), method, target, nil)
	incoming.Header.Set(header, value)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, incoming)
	return response
}

func TestRevalidation(t *testing.T) {
	t.Run("answers not modified for the same content", func(t *testing.T) {
		handler := handlerFor(t, site(t))
		tag := conditional(t, handler, http.MethodGet, "/", "If-None-Match", "").Header().Get("ETag")
		require.Regexp(t, `^"[0-9a-f]{64}"$`, tag)

		response := conditional(t, handler, http.MethodGet, "/customers", "If-None-Match", tag)

		assert.Equal(t, http.StatusNotModified, response.Code)
		assert.Empty(t, response.Body.String())
	})

	t.Run("answers changed content with a new tag", func(t *testing.T) {
		dir := site(t)
		handler := handlerFor(t, dir)
		tag := conditional(t, handler, http.MethodGet, "/", "If-None-Match", "").Header().Get("ETag")
		write(t, filepath.Join(dir, "index.html"), "<html>rolled back</html>")

		response := conditional(t, handler, http.MethodGet, "/", "If-None-Match", tag)

		assert.Equal(t, http.StatusOK, response.Code)
		assert.Equal(t, "<html>rolled back</html>", response.Body.String())
		assert.NotEqual(t, tag, response.Header().Get("ETag"))
	})

	t.Run("ignores the date for an older file", func(t *testing.T) {
		dir := site(t)
		old := time.Now().Add(-time.Hour)
		require.NoError(t, os.Chtimes(filepath.Join(dir, "index.html"), old, old))

		response := conditional(t, handlerFor(t, dir), http.MethodGet, "/", "If-Modified-Since",
			time.Now().UTC().Format(http.TimeFormat))

		assert.Equal(t, http.StatusOK, response.Code)
		assert.Equal(t, index, response.Body.String())
		assert.Empty(t, response.Header().Get("Last-Modified"))
	})

	t.Run("tags a HEAD answer without a body", func(t *testing.T) {
		handler := handlerFor(t, site(t))
		tag := conditional(t, handler, http.MethodGet, "/favicon.svg", "If-None-Match", "").Header().Get("ETag")

		response := conditional(t, handler, http.MethodHead, "/favicon.svg", "If-None-Match", "")

		assert.Equal(t, http.StatusOK, response.Code)
		assert.Equal(t, tag, response.Header().Get("ETag"))
		assert.NotEmpty(t, tag)
		assert.Empty(t, response.Body.String())
	})

	t.Run("sends no validator for an asset", func(t *testing.T) {
		response := request(t, http.MethodGet, "/assets/app.js")

		assert.Empty(t, response.Header().Get("Last-Modified"))
		assert.Empty(t, response.Header().Get("ETag"))
	})
}

func TestNewHandler(t *testing.T) {
	t.Run("refuses a directory that does not exist", func(t *testing.T) {
		_, err := webui.NewHandler(filepath.Join(t.TempDir(), "missing"))

		require.ErrorIs(t, err, os.ErrNotExist)
	})

	t.Run("refuses a directory without an index", func(t *testing.T) {
		_, err := webui.NewHandler(t.TempDir())

		require.ErrorIs(t, err, os.ErrNotExist)
	})

	t.Run("refuses an index that is a directory", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.Mkdir(filepath.Join(dir, "index.html"), dirMode))

		_, err := webui.NewHandler(dir)

		require.ErrorIs(t, err, os.ErrNotExist)
	})
}

func TestHandler(t *testing.T) {
	t.Run("serves the index at the root", func(t *testing.T) {
		assertServes(t, "/", index, "no-cache")
	})

	t.Run("serves the index by name", func(t *testing.T) {
		assertServes(t, "/index.html", index, "no-cache")
	})

	t.Run("serves a file for revalidation", func(t *testing.T) {
		assertServes(t, "/favicon.svg", "<svg/>", "no-cache")
	})

	t.Run("serves an asset as immutable", func(t *testing.T) {
		assertServes(t, "/assets/app.js", script, immutable)
	})

	t.Run("answers a route of the interface with the index", func(t *testing.T) {
		assertServes(t, "/customers/42", index, "no-cache")
	})

	t.Run("answers a directory with the index instead of a listing", func(t *testing.T) {
		assertServes(t, "/assets", index, "no-cache")
	})

	t.Run("does not list the assets", func(t *testing.T) {
		assertMissing(t, "/assets/")
	})

	t.Run("does not answer a missing asset with the index", func(t *testing.T) {
		assertMissing(t, "/assets/old-chunk")
	})

	t.Run("does not answer a missing file with the index", func(t *testing.T) {
		assertMissing(t, "/robots.txt")
	})

	t.Run("does not leave the directory with dot segments", func(t *testing.T) {
		response := request(t, http.MethodGet, "/../secret.txt")

		assert.NotEqual(t, http.StatusOK, response.Code)
		assert.NotContains(t, response.Body.String(), secret)
	})

	t.Run("does not leave the directory with encoded dot segments", func(t *testing.T) {
		assertMissing(t, "/assets/%2e%2e/%2e%2e/secret.txt")
	})

	t.Run("does not follow a link out of the directory", func(t *testing.T) {
		assertMissing(t, "/link.txt")
	})

	t.Run("answers HEAD without a body", func(t *testing.T) {
		response := request(t, http.MethodHead, "/customers")

		assert.Equal(t, http.StatusOK, response.Code)
		assert.Empty(t, response.Body.String())
	})

	t.Run("refuses other methods", func(t *testing.T) {
		response := request(t, http.MethodPost, "/")

		assert.Equal(t, http.StatusMethodNotAllowed, response.Code)
		assert.Equal(t, "GET, HEAD", response.Header().Get("Allow"))
	})

	t.Run("logs once when the index disappears", func(t *testing.T) {
		dir := site(t)
		handler, err := webui.NewHandler(dir)
		require.NoError(t, err)
		require.NoError(t, os.Remove(filepath.Join(dir, "index.html")))
		logs := testutil.CaptureLogs(t)
		response := httptest.NewRecorder()

		handler.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))

		assert.Equal(t, http.StatusInternalServerError, response.Code)
		assert.Contains(t, logs.String(), `"level":"ERROR"`)
	})
}
