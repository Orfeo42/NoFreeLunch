package postgres

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/Orfeo42/NoFreeLunch/internal/config"
)

const (
	testImage    = "postgres:19.0-alpine3.25"
	testUser     = "billing"
	testPassword = "p@ss:w/rd?#% x"
	testDatabase = "billing"
	exitFailure  = 1
)

var testConfig config.Postgres

func TestMain(m *testing.M) {
	flag.Parse()
	if testing.Short() {
		os.Exit(m.Run())
	}
	os.Exit(runWithContainer(m))
}

func runWithContainer(m *testing.M) int {
	ctx := context.Background()
	container, err := postgres.Run(ctx, testImage,
		postgres.WithDatabase(testDatabase),
		postgres.WithUsername(testUser),
		postgres.WithPassword(testPassword),
		postgres.BasicWaitStrategies(),
	)
	defer func() {
		if err := testcontainers.TerminateContainer(container); err != nil {
			slog.ErrorContext(ctx, "terminate postgres container", slog.Any("error", err))
		}
	}()
	if err != nil {
		slog.ErrorContext(ctx, "start postgres container", slog.Any("error", err))
		return exitFailure
	}
	host, err := container.Host(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "read container host", slog.Any("error", err))
		return exitFailure
	}
	port, err := container.MappedPort(ctx, "5432/tcp")
	if err != nil {
		slog.ErrorContext(ctx, "read container port", slog.Any("error", err))
		return exitFailure
	}
	testConfig = config.Postgres{
		Host:     host,
		Port:     port.Num(),
		User:     testUser,
		Password: testPassword,
		Database: testDatabase,
		SSLMode:  "disable",
	}
	return m.Run()
}
