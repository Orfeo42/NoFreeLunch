package testutil

import (
	"bytes"
	"log/slog"
	"net"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
)

const Loopback = "127.0.0.1"

func CaptureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	logs := &bytes.Buffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return logs
}

func Listen(t *testing.T, port uint16) (net.Listener, uint16) {
	t.Helper()
	var config net.ListenConfig
	listener, err := config.Listen(t.Context(), "tcp", net.JoinHostPort(Loopback, strconv.Itoa(int(port))))
	require.NoError(t, err)
	address, ok := listener.Addr().(*net.TCPAddr)
	require.True(t, ok)
	return listener, address.AddrPort().Port()
}

func FreePort(t *testing.T) uint16 {
	t.Helper()
	listener, port := Listen(t, 0)
	require.NoError(t, listener.Close())
	return port
}
