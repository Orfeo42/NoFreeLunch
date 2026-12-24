package postgres

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/url"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/config"
)

const (
	pingTimeout   = 10 * time.Second
	retryInterval = 2 * time.Second
	waitTimeout   = 2 * time.Minute
	decimalBase   = 10
	idleTime      = 5 * time.Minute

	codeAdminShutdown    = "57P01"
	codeCannotConnectNow = "57P03"
)

func Open(ctx context.Context, cfg config.Postgres) (*sqlx.DB, error) {
	dsn := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(cfg.User, cfg.Password),
		Host:     net.JoinHostPort(cfg.Host, strconv.FormatUint(uint64(cfg.Port), decimalBase)),
		Path:     "/" + cfg.Database,
		RawQuery: url.Values{"sslmode": {cfg.SSLMode}}.Encode(),
	}
	connConfig, err := pgx.ParseConfig(dsn.String())
	if err != nil {
		return nil, apperr.Wrap(err, "parse database configuration")
	}
	db := sqlx.NewDb(stdlib.OpenDB(*connConfig), "pgx")
	db.SetMaxOpenConns(cfg.MaxConnections)
	db.SetMaxIdleConns(cfg.MaxConnections)
	db.SetConnMaxIdleTime(idleTime)

	pingCtx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		return nil, apperr.Wrap(errors.Join(err, db.Close()), "ping database")
	}
	return db, nil
}

func WaitOpen(ctx context.Context, cfg config.Postgres) (*sqlx.DB, error) {
	waitCtx, cancel := context.WithTimeout(ctx, waitTimeout)
	defer cancel()
	ticker := time.NewTicker(retryInterval)
	defer ticker.Stop()

	announced := false
	for {
		db, err := Open(waitCtx, cfg)
		if err == nil {
			return db, nil
		}
		var retryable bool
		if serverErr, ok := errors.AsType[*pgconn.PgError](err); ok {
			retryable = serverErr.Code == codeCannotConnectNow || serverErr.Code == codeAdminShutdown
		} else {
			_, retryable = errors.AsType[*pgconn.ConnectError](err)
		}
		if !retryable {
			return nil, err
		}
		if !announced {
			slog.LogAttrs(ctx, slog.LevelInfo, "waiting for database", slog.Any("error", err))
			announced = true
		}
		select {
		case <-waitCtx.Done():
			return nil, apperr.Wrap(errors.Join(waitCtx.Err(), err), "wait for database")
		case <-ticker.C:
		}
	}
}
