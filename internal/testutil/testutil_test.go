package testutil_test

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/testutil"
)

func TestCaptureLogs(t *testing.T) {
	previous := slog.Default()

	t.Run("collects what the default logger writes", func(t *testing.T) {
		logs := testutil.CaptureLogs(t)

		slog.InfoContext(t.Context(), "captured")

		assert.Contains(t, logs.String(), `"msg":"captured"`)
	})

	t.Run("restores the default logger afterwards", func(t *testing.T) {
		assert.Same(t, previous, slog.Default())
	})
}

func TestFreePort(t *testing.T) {
	t.Run("returns a port that can be listened on", func(t *testing.T) {
		port := testutil.FreePort(t)

		listener, bound := testutil.Listen(t, port)

		assert.Equal(t, port, bound)
		require.NoError(t, listener.Close())
	})
}
