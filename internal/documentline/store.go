package documentline

import (
	"context"
	"slices"

	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

type Statements struct {
	Delete string
	Update string
	Insert string
}

type keptLines struct {
	OwnerID int64   `db:"owner_id"`
	IDs     []int64 `db:"ids"`
}

func Write(ctx context.Context, tx *sqlx.Tx, statements Statements, ownerID int64, records []Record) error {
	kept := keptLines{OwnerID: ownerID, IDs: []int64{}}
	for index := range records {
		records[index].OwnerID = ownerID
		if records[index].ID != 0 {
			kept.IDs = append(kept.IDs, records[index].ID)
		}
	}
	if _, err := tx.NamedExecContext(ctx, statements.Delete, kept); err != nil {
		return apperr.Wrap(err, "delete document lines")
	}
	added := slices.DeleteFunc(slices.Clone(records), func(record Record) bool { return record.ID != 0 })
	changed := slices.DeleteFunc(slices.Clone(records), func(record Record) bool { return record.ID == 0 })
	if len(changed) > 0 {
		if _, err := tx.NamedExecContext(ctx, statements.Update, changed); err != nil {
			return apperr.Wrap(err, "change document lines")
		}
	}
	if len(added) > 0 {
		if _, err := tx.NamedExecContext(ctx, statements.Insert, added); err != nil {
			return apperr.Wrap(err, "add document lines")
		}
	}
	return nil
}
