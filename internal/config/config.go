package config

import (
	"log/slog"

	"github.com/caarlos0/env/v11"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

const minConnections = 1

type Postgres struct {
	Host     string `env:"POSTGRES_HOST,required,notEmpty"`
	Port     uint16 `env:"POSTGRES_PORT,required,notEmpty"`
	User     string `env:"POSTGRES_USER,required,notEmpty"`
	Password string `env:"POSTGRES_PASSWORD,required,notEmpty"`
	Database string `env:"POSTGRES_DB,required,notEmpty"`
	SSLMode  string `env:"POSTGRES_SSLMODE" envDefault:"require"`

	MaxConnections int `env:"POSTGRES_MAX_CONNECTIONS" envDefault:"20"`
}

type S3 struct {
	Host            string `env:"S3_HOST,required,notEmpty"`
	Port            uint16 `env:"S3_PORT,required,notEmpty"`
	Region          string `env:"S3_REGION,required,notEmpty"`
	AccessKeyID     string `env:"S3_ACCESS_KEY_ID,required,notEmpty"`
	SecretAccessKey string `env:"S3_SECRET_ACCESS_KEY,required,notEmpty"`
	Bucket          string `env:"S3_BUCKET,required,notEmpty"`
}

type Config struct {
	HTTPPort   uint16 `env:"HTTP_PORT" envDefault:"8080"`
	HealthPort uint16 `env:"HEALTH_PORT" envDefault:"8081"`
	Version    string `env:"APP_VERSION" envDefault:"dev"`
	WebDir     string `env:"WEB_DIR"`
	Postgres   Postgres
	S3         S3
}

func Load() (Config, error) {
	cfg, err := env.ParseAs[Config]()
	if err != nil {
		return Config{}, apperr.Wrap(err, "parse environment")
	}
	if cfg.HTTPPort == cfg.HealthPort {
		return Config{}, apperr.New(apperr.ErrValidation, "HTTP_PORT and HEALTH_PORT must differ",
			slog.Int("port", int(cfg.HTTPPort)))
	}
	if err := cfg.Postgres.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func LoadPostgres() (Postgres, error) {
	cfg, err := env.ParseAs[Postgres]()
	if err != nil {
		return Postgres{}, apperr.Wrap(err, "parse environment")
	}
	if err := cfg.validate(); err != nil {
		return Postgres{}, err
	}
	return cfg, nil
}

func (p Postgres) validate() error {
	if p.MaxConnections < minConnections {
		return apperr.New(apperr.ErrValidation, "POSTGRES_MAX_CONNECTIONS must be at least 1",
			slog.Int("max_connections", p.MaxConnections))
	}
	return nil
}
