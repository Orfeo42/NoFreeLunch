package postgres

import (
	"context"
	"embed"
	"io/fs"

	"github.com/jmoiron/sqlx"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

func newProvider(db *sqlx.DB) (*goose.Provider, error) {
	fsys, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		return nil, apperr.Wrap(err, "open embedded migrations")
	}
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return nil, apperr.Wrap(err, "create migration locker")
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db.DB, fsys, goose.WithSessionLocker(locker))
	if err != nil {
		return nil, apperr.Wrap(err, "create migration provider")
	}
	return provider, nil
}

func Migrate(ctx context.Context, db *sqlx.DB) error {
	provider, err := newProvider(db)
	if err != nil {
		return err
	}
	if _, err := provider.Up(ctx); err != nil {
		return apperr.Wrap(err, "apply migrations")
	}
	return nil
}

func CheckMigrated(ctx context.Context, db *sqlx.DB) error {
	var versioned bool
	if err := db.GetContext(ctx, &versioned,
		"SELECT to_regclass('"+goose.DefaultTablename+"') IS NOT NULL"); err != nil {
		return apperr.Wrap(err, "look up migration table")
	}
	pending := true
	if versioned {
		provider, err := newProvider(db)
		if err != nil {
			return err
		}
		pending, err = provider.HasPending(ctx)
		if err != nil {
			return apperr.Wrap(err, "check pending migrations")
		}
	}
	if pending {
		return apperr.New(apperr.ErrConflict, "database has pending migrations: run the migrate command first")
	}
	return nil
}
