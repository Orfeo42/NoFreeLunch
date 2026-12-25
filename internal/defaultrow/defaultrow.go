package defaultrow

import (
	"context"
	"slices"

	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

type Statements struct {
	LockAll string
	Clear   string
	Set     string
}

type row struct {
	ID       int64 `db:"id"`
	Default  bool  `db:"is_default"`
	Archived bool  `db:"archived"`
}

func Make(ctx context.Context, tx *sqlx.Tx, statements Statements, id int64) error {
	found, err := lock(ctx, tx, statements, id)
	if err != nil {
		return err
	}
	if found.Archived {
		return apperr.New(apperr.ErrDefaultArchived, "an archived row cannot be the default")
	}
	if found.Default {
		return nil
	}
	if _, err := tx.ExecContext(ctx, statements.Clear); err != nil {
		return apperr.Wrap(err, "clear default")
	}
	if _, err := tx.NamedExecContext(ctx, statements.Set, found); err != nil {
		return apperr.Wrap(err, "store default")
	}
	return nil
}

func CheckArchivable(ctx context.Context, tx *sqlx.Tx, statements Statements, id int64) error {
	found, err := lock(ctx, tx, statements, id)
	if err != nil {
		return err
	}
	if found.Default {
		return apperr.New(apperr.ErrDefaultRequired, "the default cannot be archived")
	}
	return nil
}

func lock(ctx context.Context, tx *sqlx.Tx, statements Statements, id int64) (row, error) {
	var all []row
	if err := tx.SelectContext(ctx, &all, statements.LockAll); err != nil {
		return row{}, apperr.Wrap(err, "lock rows of the default")
	}
	index := slices.IndexFunc(all, func(found row) bool { return found.ID == id })
	if index < 0 {
		return row{}, apperr.New(apperr.ErrNotFound, "no such row")
	}
	return all[index], nil
}
