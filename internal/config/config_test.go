package config_test

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/config"
)

const (
	password           = "s3cr3t-Passw0rd"
	defaultConnections = 20
	chosenConnections  = 7
)

func setRequired(t *testing.T) {
	t.Helper()
	t.Setenv("POSTGRES_HOST", "db.local")
	t.Setenv("POSTGRES_PORT", "5432")
	t.Setenv("POSTGRES_USER", "app")
	t.Setenv("POSTGRES_PASSWORD", password)
	t.Setenv("POSTGRES_DB", "billing")
	t.Setenv("S3_HOST", "storage.local")
	t.Setenv("S3_PORT", "3900")
	t.Setenv("S3_REGION", "garage")
	t.Setenv("S3_ACCESS_KEY_ID", "key-id")
	t.Setenv("S3_SECRET_ACCESS_KEY", password)
	t.Setenv("S3_BUCKET", "images")
}

func expectedPostgres() config.Postgres {
	return config.Postgres{
		Host:     "db.local",
		Port:     5432,
		User:     "app",
		Password: password,
		Database: "billing",
		SSLMode:  "require",

		MaxConnections: defaultConnections,
	}
}

func assertRefusesEmpty(t *testing.T, name string) {
	t.Helper()
	setRequired(t)
	t.Setenv(name, "")

	_, err := config.Load()

	require.ErrorContains(t, err, name)
	assert.NotContains(t, err.Error(), password)
}

func TestLoad(t *testing.T) {
	t.Run("applies defaults", func(t *testing.T) {
		setRequired(t)
		t.Setenv("WEB_DIR", "")

		cfg, err := config.Load()

		require.NoError(t, err)
		assert.Equal(t, config.Config{
			HTTPPort:   8080,
			HealthPort: 8081,
			Version:    "dev",
			Postgres:   expectedPostgres(),
			S3: config.S3{
				Host: "storage.local", Port: 3900, Region: "garage",
				AccessKeyID: "key-id", SecretAccessKey: password, Bucket: "images",
			},
		}, cfg)
	})

	t.Run("reads overrides", func(t *testing.T) {
		setRequired(t)
		t.Setenv("HTTP_PORT", "9000")
		t.Setenv("HEALTH_PORT", "9001")
		t.Setenv("APP_VERSION", "1.2.3")
		t.Setenv("WEB_DIR", "/srv/web")
		t.Setenv("POSTGRES_SSLMODE", "disable")
		t.Setenv("POSTGRES_MAX_CONNECTIONS", strconv.Itoa(chosenConnections))

		cfg, err := config.Load()

		require.NoError(t, err)
		assert.EqualValues(t, 9000, cfg.HTTPPort)
		assert.EqualValues(t, 9001, cfg.HealthPort)
		assert.Equal(t, "1.2.3", cfg.Version)
		assert.Equal(t, "/srv/web", cfg.WebDir)
		assert.Equal(t, "disable", cfg.Postgres.SSLMode)
		assert.Equal(t, chosenConnections, cfg.Postgres.MaxConnections)
	})

	t.Run("refuses empty POSTGRES_HOST", func(t *testing.T) {
		assertRefusesEmpty(t, "POSTGRES_HOST")
	})

	t.Run("refuses empty POSTGRES_PORT", func(t *testing.T) {
		assertRefusesEmpty(t, "POSTGRES_PORT")
	})

	t.Run("refuses empty POSTGRES_USER", func(t *testing.T) {
		assertRefusesEmpty(t, "POSTGRES_USER")
	})

	t.Run("refuses empty POSTGRES_PASSWORD", func(t *testing.T) {
		assertRefusesEmpty(t, "POSTGRES_PASSWORD")
	})

	t.Run("refuses empty POSTGRES_DB", func(t *testing.T) {
		assertRefusesEmpty(t, "POSTGRES_DB")
	})

	t.Run("refuses empty S3_HOST", func(t *testing.T) {
		assertRefusesEmpty(t, "S3_HOST")
	})

	t.Run("refuses empty S3_PORT", func(t *testing.T) {
		assertRefusesEmpty(t, "S3_PORT")
	})

	t.Run("refuses empty S3_REGION", func(t *testing.T) {
		assertRefusesEmpty(t, "S3_REGION")
	})

	t.Run("refuses empty S3_ACCESS_KEY_ID", func(t *testing.T) {
		assertRefusesEmpty(t, "S3_ACCESS_KEY_ID")
	})

	t.Run("refuses empty S3_SECRET_ACCESS_KEY", func(t *testing.T) {
		assertRefusesEmpty(t, "S3_SECRET_ACCESS_KEY")
	})

	t.Run("refuses empty S3_BUCKET", func(t *testing.T) {
		assertRefusesEmpty(t, "S3_BUCKET")
	})

	t.Run("accepts a single connection", func(t *testing.T) {
		setRequired(t)
		t.Setenv("POSTGRES_MAX_CONNECTIONS", "1")

		cfg, err := config.Load()

		require.NoError(t, err)
		assert.Equal(t, 1, cfg.Postgres.MaxConnections)
	})

	t.Run("refuses no connection", func(t *testing.T) {
		setRequired(t)
		t.Setenv("POSTGRES_MAX_CONNECTIONS", "0")

		_, err := config.Load()

		require.ErrorIs(t, err, apperr.ErrValidation)
		assert.NotContains(t, err.Error(), password)
	})

	t.Run("refuses a negative number of connections", func(t *testing.T) {
		setRequired(t)
		t.Setenv("POSTGRES_MAX_CONNECTIONS", "-1")

		_, err := config.Load()

		require.ErrorIs(t, err, apperr.ErrValidation)
	})

	t.Run("refuses an invalid port without leaking the password", func(t *testing.T) {
		setRequired(t)
		t.Setenv("POSTGRES_PORT", "not-a-port")

		_, err := config.Load()

		require.Error(t, err)
		assert.NotContains(t, err.Error(), password)
	})

	t.Run("refuses equal ports", func(t *testing.T) {
		setRequired(t)
		t.Setenv("HTTP_PORT", "9000")
		t.Setenv("HEALTH_PORT", "9000")

		_, err := config.Load()

		require.ErrorContains(t, err, "must differ")
		assert.NotContains(t, err.Error(), password)
	})
}

func TestLoadPostgres(t *testing.T) {
	t.Run("ignores the server settings", func(t *testing.T) {
		setRequired(t)
		t.Setenv("HTTP_PORT", "not-a-port")
		t.Setenv("HEALTH_PORT", "not-a-port")

		cfg, err := config.LoadPostgres()

		require.NoError(t, err)
		assert.Equal(t, expectedPostgres(), cfg)
	})

	t.Run("needs no object storage", func(t *testing.T) {
		setRequired(t)
		t.Setenv("S3_HOST", "")

		cfg, err := config.LoadPostgres()

		require.NoError(t, err)
		assert.Equal(t, expectedPostgres(), cfg)
	})

	t.Run("refuses no connection", func(t *testing.T) {
		setRequired(t)
		t.Setenv("POSTGRES_MAX_CONNECTIONS", "0")

		_, err := config.LoadPostgres()

		require.ErrorIs(t, err, apperr.ErrValidation)
		assert.NotContains(t, err.Error(), password)
	})

	t.Run("refuses a missing setting without leaking the password", func(t *testing.T) {
		setRequired(t)
		t.Setenv("POSTGRES_HOST", "")

		_, err := config.LoadPostgres()

		require.ErrorContains(t, err, "POSTGRES_HOST")
		assert.NotContains(t, err.Error(), password)
	})
}
