package server_test

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/server"
)

const (
	waitFor = 5 * time.Second
	tick    = 10 * time.Millisecond
)

func listen(t *testing.T) (net.Listener, uint16) {
	t.Helper()
	var config net.ListenConfig
	listener, err := config.Listen(t.Context(), "tcp", ":0")
	require.NoError(t, err)
	address, ok := listener.Addr().(*net.TCPAddr)
	require.True(t, ok)
	return listener, uint16(address.Port)
}

func freePort(t *testing.T) uint16 {
	t.Helper()
	listener, port := listen(t)
	require.NoError(t, listener.Close())
	return port
}

func reachable(ctx context.Context, port uint16) bool {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:"+strconv.Itoa(int(port)), nil)
	if err != nil {
		return false
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return false
	}
	return response.Body.Close() == nil
}

func TestNew(t *testing.T) {
	srv := server.New(8080, http.NotFoundHandler())

	assert.Equal(t, ":8080", srv.Addr)
	assert.Positive(t, srv.ReadHeaderTimeout)
	assert.Positive(t, srv.ReadTimeout)
	assert.Positive(t, srv.WriteTimeout)
	assert.Positive(t, srv.IdleTimeout)
}

func TestRun(t *testing.T) {
	t.Run("cancelling the context stops both servers", func(t *testing.T) {
		first, second := freePort(t), freePort(t)
		ctx, cancel := context.WithCancel(t.Context())
		result := make(chan error, 1)
		go func() {
			result <- server.Run(ctx,
				server.New(first, http.NotFoundHandler()),
				server.New(second, http.NotFoundHandler()))
		}()
		require.Eventually(t, func() bool {
			return reachable(t.Context(), first) && reachable(t.Context(), second)
		}, waitFor, tick)

		cancel()

		select {
		case err := <-result:
			require.NoError(t, err)
		case <-time.After(waitFor):
			require.FailNow(t, "servers did not stop")
		}
		assert.False(t, reachable(t.Context(), first))
		assert.False(t, reachable(t.Context(), second))
	})

	t.Run("a busy port fails and stops the other server", func(t *testing.T) {
		listener, busy := listen(t)
		t.Cleanup(func() { require.NoError(t, listener.Close()) })
		other := freePort(t)

		err := server.Run(t.Context(),
			server.New(busy, http.NotFoundHandler()),
			server.New(other, http.NotFoundHandler()))

		require.ErrorContains(t, err, "serve http")
		assert.False(t, reachable(t.Context(), other))
	})
}
