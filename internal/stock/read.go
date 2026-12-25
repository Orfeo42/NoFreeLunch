package stock

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
)

const OnHandSum = `CAST(coalesce((SELECT sum(m.quantity) FROM stock_movements AS m WHERE m.product_id = p.id), 0)
	AS bigint)`

const (
	levels = `(SELECT p.id, p.code, p.name, p.description, p.unit, p.minimum_quantity, p.track_stock,
			p.archived_at IS NOT NULL AS archived,
			` + OnHandSum + ` AS on_hand,
			coalesce(q.quantity, 0) AS promised
		FROM products AS p
		LEFT JOIN promised_quantities AS q ON q.product_id = p.id) AS l`
	selectLevel = `SELECT id, code, name, unit, minimum_quantity, archived, on_hand, promised,
			on_hand - promised AS available,
			coalesce(on_hand < minimum_quantity, false) AS below_minimum, on_hand < 0 AS below_zero`
	selectByID = selectLevel + ", track_stock FROM " + levels + " WHERE id = :id"

	listedLevels = levels + `
		WHERE track_stock
			AND (:status = 'all' OR archived = (:status = 'archived'))
			AND contains_all_words(concat_ws(' ', code, name), :search)
			AND (NOT :below_minimum OR on_hand < minimum_quantity)`
	countLevels  = "SELECT count(*) FROM " + listedLevels
	selectLevels = selectLevel + " FROM " + listedLevels + `
		ORDER BY
			CASE WHEN :sort = 'code' AND :direction = 'asc' THEN code END COLLATE italian ASC,
			CASE WHEN :sort = 'code' AND :direction = 'desc' THEN code END COLLATE italian DESC,
			CASE WHEN :sort = 'name' AND :direction = 'asc' THEN name END COLLATE italian ASC,
			CASE WHEN :sort = 'name' AND :direction = 'desc' THEN name END COLLATE italian DESC,
			CASE WHEN :sort = 'on_hand' AND :direction = 'asc' THEN on_hand END ASC,
			CASE WHEN :sort = 'on_hand' AND :direction = 'desc' THEN on_hand END DESC,
			id
		LIMIT :limit OFFSET :offset`

	selectProductExists = "SELECT EXISTS (SELECT 1 FROM products WHERE id = :product_id)"
	countMovements      = "SELECT count(*) FROM stock_movements WHERE product_id = :product_id"
	selectMovements     = `SELECT m.id, m.kind, to_char(m.movement_date, 'YYYY-MM-DD') AS movement_date, m.quantity,
			m.reason, m.recorded_at, m.invoice_id, i.number AS invoice_number, i.year AS invoice_year,
			coalesce(i.number_mark, '') AS invoice_number_mark
		FROM stock_movements AS m
		LEFT JOIN invoices AS i ON i.id = m.invoice_id
		WHERE m.product_id = :product_id
		ORDER BY m.movement_date DESC, m.id DESC
		LIMIT :limit OFFSET :offset`
)

type Sort string

const (
	SortCode   Sort = "code"
	SortName   Sort = "name"
	SortOnHand Sort = "on_hand"
)

type Level struct {
	ID              int64            `json:"id" db:"id"`
	Code            string           `json:"code" db:"code"`
	Name            string           `json:"name" db:"name"`
	Unit            string           `json:"unit" db:"unit"`
	OnHand          amount.Quantity  `json:"on_hand" db:"on_hand"`
	Promised        amount.Quantity  `json:"promised" db:"promised"`
	Available       amount.Quantity  `json:"available" db:"available"`
	MinimumQuantity *amount.Quantity `json:"minimum_quantity" db:"minimum_quantity"`
	BelowMinimum    bool             `json:"below_minimum" db:"below_minimum"`
	BelowZero       bool             `json:"below_zero" db:"below_zero"`
	Archived        bool             `json:"archived" db:"archived"`
}

type Movement struct {
	ID            int64           `json:"id" db:"id"`
	Kind          Kind            `json:"kind" db:"kind" enum:"correction,load,return,return_cancelled,sale,sale_cancelled,unload"`
	Date          string          `json:"date" db:"movement_date" format:"date"`
	Quantity      amount.Quantity `json:"quantity" db:"quantity"`
	Reason        string          `json:"reason" db:"reason"`
	RecordedAt    time.Time       `json:"recorded_at" db:"recorded_at"`
	InvoiceID     *int64          `json:"invoice_id" db:"invoice_id"`
	InvoiceNumber *int64          `json:"invoice_number" db:"invoice_number"`
	InvoiceYear   *int64          `json:"invoice_year" db:"invoice_year"`

	InvoiceNumberMark string `json:"invoice_number_mark" db:"invoice_number_mark"`
}

type Filter struct {
	Search       string
	Status       httpapi.Status
	BelowMinimum bool
	Sort         Sort
	Direction    httpapi.Direction
	Paging       httpapi.Paging
}

type LevelPage struct {
	Items []Level
	Total int
}

type MovementPage struct {
	Items []Movement
	Total int
}

type listQuery struct {
	Search       string            `db:"search"`
	Status       httpapi.Status    `db:"status"`
	BelowMinimum bool              `db:"below_minimum"`
	Sort         Sort              `db:"sort"`
	Direction    httpapi.Direction `db:"direction"`
	Limit        int               `db:"limit"`
	Offset       int               `db:"offset"`
}

type movementQuery struct {
	ProductID int64 `db:"product_id"`
	Limit     int   `db:"limit"`
	Offset    int   `db:"offset"`
}

type levelRecord struct {
	Level

	TrackStock bool `db:"track_stock"`
}

func (s *Service) List(ctx context.Context, filter Filter) (LevelPage, error) {
	bound := listQuery{
		Search:       filter.Search,
		Status:       filter.Status,
		BelowMinimum: filter.BelowMinimum,
		Sort:         filter.Sort,
		Direction:    filter.Direction,
		Limit:        filter.Paging.Limit(),
		Offset:       filter.Paging.Offset(),
	}
	query, args, err := s.db.BindNamed(countLevels, bound)
	if err != nil {
		return LevelPage{}, apperr.Wrap(err, "bind stock count")
	}
	page := LevelPage{Items: []Level{}}
	if err := s.db.GetContext(ctx, &page.Total, query, args...); err != nil {
		return LevelPage{}, apperr.Wrap(err, "count stock levels")
	}
	query, args, err = s.db.BindNamed(selectLevels, bound)
	if err != nil {
		return LevelPage{}, apperr.Wrap(err, "bind stock levels")
	}
	if err := s.db.SelectContext(ctx, &page.Items, query, args...); err != nil {
		return LevelPage{}, apperr.Wrap(err, "read stock levels")
	}
	return page, nil
}

func (s *Service) Level(ctx context.Context, productID int64) (Level, error) {
	return readLevel(ctx, s.db, productID)
}

func readLevel(ctx context.Context, queryer sqlx.QueryerContext, productID int64) (Level, error) {
	query, args, err := sqlx.BindNamed(sqlx.DOLLAR, selectByID, Level{ID: productID})
	if err != nil {
		return Level{}, apperr.Wrap(err, "bind stock level")
	}
	var found levelRecord
	err = sqlx.GetContext(ctx, queryer, &found, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return Level{}, apperr.New(apperr.ErrNotFound, "no such product")
	}
	if err != nil {
		return Level{}, apperr.Wrap(err, "read stock level")
	}
	if !found.TrackStock {
		return Level{}, apperr.New(apperr.ErrConflict, "product without stock tracking")
	}
	return found.Level, nil
}

func (s *Service) Movements(ctx context.Context, productID int64, paging httpapi.Paging) (MovementPage, error) {
	bound := movementQuery{ProductID: productID, Limit: paging.Limit(), Offset: paging.Offset()}
	query, args, err := s.db.BindNamed(selectProductExists, bound)
	if err != nil {
		return MovementPage{}, apperr.Wrap(err, "bind stock product lookup")
	}
	var exists bool
	if err := s.db.GetContext(ctx, &exists, query, args...); err != nil {
		return MovementPage{}, apperr.Wrap(err, "look up stock product")
	}
	if !exists {
		return MovementPage{}, apperr.New(apperr.ErrNotFound, "no such product")
	}
	query, args, err = s.db.BindNamed(countMovements, bound)
	if err != nil {
		return MovementPage{}, apperr.Wrap(err, "bind stock movement count")
	}
	page := MovementPage{Items: []Movement{}}
	if err := s.db.GetContext(ctx, &page.Total, query, args...); err != nil {
		return MovementPage{}, apperr.Wrap(err, "count stock movements")
	}
	query, args, err = s.db.BindNamed(selectMovements, bound)
	if err != nil {
		return MovementPage{}, apperr.Wrap(err, "bind stock movements")
	}
	if err := s.db.SelectContext(ctx, &page.Items, query, args...); err != nil {
		return MovementPage{}, apperr.Wrap(err, "read stock movements")
	}
	for index := range page.Items {
		page.Items[index].RecordedAt = page.Items[index].RecordedAt.UTC()
	}
	return page, nil
}
