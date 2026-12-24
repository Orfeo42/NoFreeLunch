package testserver

import (
	"context"
	"crypto/rand"
	"net"
	"net/url"
	"strconv"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/Orfeo42/NoFreeLunch/internal/config"
)

const (
	image              = "postgres:19.0-alpine3.25"
	namePrefix         = "nofreelunch-test-"
	databasePrefix     = "test_"
	sessionLabel       = "org.testcontainers.sessionId"
	adminName          = "postgres"
	reservedCharacters = "p@ss:w/rd?#% x"
	sslMode            = "disable"
	maxConnections     = 20
)

func NewDatabase(t *testing.T) config.Postgres {
	t.Helper()
	if testing.Short() {
		t.Skip("integration test needs postgres")
	}
	server, err := postgres.Run(t.Context(), image,
		testcontainers.WithReuseByName(namePrefix+testcontainers.GenericLabels()[sessionLabel]),
		testcontainers.WithCmdArgs("-c", "synchronous_commit=off", "-c", "full_page_writes=off", "-c", "max_connections=200"),
		postgres.BasicWaitStrategies(),
	)
	require.NoError(t, err)
	host, err := server.Host(t.Context())
	require.NoError(t, err)
	port, err := server.MappedPort(t.Context(), "5432/tcp")
	require.NoError(t, err)

	adminURL := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(adminName, adminName),
		Host:     net.JoinHostPort(host, strconv.Itoa(int(port.Num()))),
		Path:     "/" + adminName,
		RawQuery: url.Values{"sslmode": {sslMode}}.Encode(),
	}
	admin, err := sqlx.ConnectContext(t.Context(), "pgx", adminURL.String())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, admin.Close()) })

	name := databasePrefix + strings.ToLower(rand.Text())
	password := reservedCharacters + rand.Text()
	_, err = admin.ExecContext(t.Context(),
		"CREATE ROLE "+name+" LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD '"+password+"'")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := admin.ExecContext(context.Background(), "DROP ROLE "+name)
		require.NoError(t, err)
	})
	_, err = admin.ExecContext(t.Context(), "CREATE DATABASE "+name+" OWNER "+name)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := admin.ExecContext(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)")
		require.NoError(t, err)
	})

	return config.Postgres{
		Host:     host,
		Port:     port.Num(),
		User:     name,
		Password: password,
		Database: name,
		SSLMode:  sslMode,

		MaxConnections: maxConnections,
	}
}
