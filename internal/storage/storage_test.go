package storage_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/config"
	"github.com/Orfeo42/NoFreeLunch/internal/server"
	"github.com/Orfeo42/NoFreeLunch/internal/storage"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb/testserver"
	"github.com/Orfeo42/NoFreeLunch/internal/testutil"
)

const (
	key       = "folder/object"
	mediaType = "image/png"
	readLimit = 8 << 20
)

func local(port uint16) config.S3 {
	return config.S3{
		Host: testutil.Loopback, Port: port, Region: "garage",
		AccessKeyID: "id", SecretAccessKey: "secret", Bucket: "bucket",
	}
}

func silent(t *testing.T) config.S3 {
	t.Helper()
	listener, port := testutil.Listen(t, 0)
	t.Cleanup(func() { require.NoError(t, listener.Close()) })
	return local(port)
}

func answering(t *testing.T, handler http.HandlerFunc) config.S3 {
	t.Helper()
	fake := httptest.NewServer(handler)
	t.Cleanup(fake.Close)
	address, err := url.Parse(fake.URL)
	require.NoError(t, err)
	port, err := strconv.ParseUint(address.Port(), 10, 16)
	require.NoError(t, err)
	return local(uint16(port))
}

func assertUnavailableInTime(t *testing.T, call func(context.Context) error) {
	t.Helper()
	start := time.Now()

	require.ErrorIs(t, call(t.Context()), apperr.ErrStorageUnavailable)

	assert.Less(t, time.Since(start), server.ReadTimeout)
}

func TestPut(t *testing.T) {
	t.Run("stores what get returns", func(t *testing.T) {
		store := storage.New(testserver.NewBucket(t))

		require.NoError(t, store.Put(t.Context(), key, mediaType, []byte("content")))

		got, err := store.Get(t.Context(), key)
		require.NoError(t, err)
		assert.Equal(t, []byte("content"), got)
	})

	t.Run("accepts the same content twice", func(t *testing.T) {
		store := storage.New(testserver.NewBucket(t))
		require.NoError(t, store.Put(t.Context(), key, mediaType, []byte("content")))

		require.NoError(t, store.Put(t.Context(), key, mediaType, []byte("content")))

		got, err := store.Get(t.Context(), key)
		require.NoError(t, err)
		assert.Equal(t, []byte("content"), got)
	})

	t.Run("missing bucket", func(t *testing.T) {
		cfg := testserver.NewBucket(t)
		cfg.Bucket = "missing"

		err := storage.New(cfg).Put(t.Context(), key, mediaType, nil)

		require.ErrorIs(t, err, apperr.ErrInternal)
		require.NotErrorIs(t, err, apperr.ErrStorageUnavailable)
	})

	t.Run("wrong secret", func(t *testing.T) {
		cfg := testserver.NewBucket(t)
		cfg.SecretAccessKey = "wrong"

		err := storage.New(cfg).Put(t.Context(), key, mediaType, nil)

		require.ErrorIs(t, err, apperr.ErrInternal)
		require.NotErrorIs(t, err, apperr.ErrStorageUnavailable)
	})

	t.Run("storage that fails", func(t *testing.T) {
		store := storage.New(answering(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))

		require.ErrorIs(t, store.Put(t.Context(), key, mediaType, nil), apperr.ErrStorageUnavailable)
	})

	t.Run("unreachable storage", func(t *testing.T) {
		store := storage.New(local(testutil.FreePort(t)))

		assertUnavailableInTime(t, func(ctx context.Context) error {
			return store.Put(ctx, key, mediaType, []byte("content"))
		})
	})

	t.Run("storage that never answers", func(t *testing.T) {
		store := storage.New(silent(t))

		assertUnavailableInTime(t, func(ctx context.Context) error {
			return store.Put(ctx, key, mediaType, []byte("content"))
		})
	})
}

func TestGet(t *testing.T) {
	t.Run("missing key", func(t *testing.T) {
		_, err := storage.New(testserver.NewBucket(t)).Get(t.Context(), key)

		require.ErrorIs(t, err, apperr.ErrInternal)
		require.NotErrorIs(t, err, apperr.ErrStorageUnavailable)
		require.NotErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("object at the read limit", func(t *testing.T) {
		store := storage.New(testserver.NewBucket(t))
		require.NoError(t, store.Put(t.Context(), key, mediaType, make([]byte, readLimit)))

		got, err := store.Get(t.Context(), key)

		require.NoError(t, err)
		assert.Len(t, got, readLimit)
	})

	t.Run("object above the read limit", func(t *testing.T) {
		store := storage.New(testserver.NewBucket(t))
		require.NoError(t, store.Put(t.Context(), key, mediaType, make([]byte, readLimit+1)))

		_, err := store.Get(t.Context(), key)

		require.ErrorIs(t, err, apperr.ErrInternal)
	})

	t.Run("body cut short", func(t *testing.T) {
		store := storage.New(answering(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "100")
			_, err := w.Write([]byte("short"))
			assert.NoError(t, err)
		}))

		_, err := store.Get(t.Context(), key)

		require.ErrorIs(t, err, apperr.ErrStorageUnavailable)
		require.ErrorContains(t, err, "read object")
	})

	t.Run("unreachable storage", func(t *testing.T) {
		store := storage.New(local(testutil.FreePort(t)))

		assertUnavailableInTime(t, func(ctx context.Context) error {
			_, err := store.Get(ctx, key)
			return err
		})
	})

	t.Run("storage that never answers", func(t *testing.T) {
		store := storage.New(silent(t))

		assertUnavailableInTime(t, func(ctx context.Context) error {
			_, err := store.Get(ctx, key)
			return err
		})
	})
}
