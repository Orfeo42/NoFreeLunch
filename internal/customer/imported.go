package customer

import (
	"context"

	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

const (
	selectNames = `SELECT id, name, kind FROM customers ORDER BY archived_at IS NOT NULL, id`
	insertNamed = `INSERT INTO customers (kind, name)
		SELECT :kind, n.name FROM unnest(CAST(:names AS text[])) AS n(name)
		RETURNING id, name, kind`
	analyzeCustomers = `ANALYZE customers`
)

type Named struct {
	ID   int64  `db:"id"`
	Name string `db:"name"`
	Kind Kind   `db:"kind"`
}

type namedColumns struct {
	Kind  Kind     `db:"kind"`
	Names []string `db:"names"`
}

func ReadNames(ctx context.Context, tx *sqlx.Tx) ([]Named, error) {
	var found []Named
	if err := tx.SelectContext(ctx, &found, selectNames); err != nil {
		return nil, apperr.Wrap(err, "read customer names")
	}
	return found, nil
}

func InsertNamed(ctx context.Context, tx *sqlx.Tx, names []string) ([]Named, error) {
	query, args, err := tx.BindNamed(insertNamed, namedColumns{Kind: KindBusiness, Names: names})
	if err != nil {
		return nil, apperr.Wrap(err, "bind imported customers")
	}
	var inserted []Named
	if err := tx.SelectContext(ctx, &inserted, query, args...); err != nil {
		return nil, apperr.Wrap(err, "store imported customers")
	}
	if _, err := tx.ExecContext(ctx, analyzeCustomers); err != nil {
		return nil, apperr.Wrap(err, "collect customer statistics")
	}
	return inserted, nil
}
