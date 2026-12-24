package product

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/postgres"
	"github.com/Orfeo42/NoFreeLunch/internal/vatrate"
)

const (
	codeIndex    = "products_code_key"
	codeLocation = "body.code"

	trackStockLocation = "body.track_stock"
)

const (
	selectAny     = "SELECT EXISTS (SELECT 1 FROM products)"
	selectProduct = `SELECT p.id, p.code, p.name, p.description, p.unit, p.net_unit_price, p.kind, p.track_stock,
			p.archived_at IS NOT NULL AS archived, p.version, p.minimum_quantity,
			r.id AS "vat_rate.id", r.percentage AS "vat_rate.percentage", r.description AS "vat_rate.description",
			r.exemption_reason AS "vat_rate.exemption_reason", r.archived_at IS NOT NULL AS "vat_rate.archived",
			r.version AS "vat_rate.version"
		FROM products AS p
		JOIN vat_rates AS r ON r.id = p.vat_rate_id`
	selectByID    = selectProduct + " WHERE p.id = :id"
	countProducts = `SELECT count(*) FROM products AS p
		WHERE (:status = 'all' OR (p.archived_at IS NOT NULL) = (:status = 'archived'))
			AND contains_all_words(concat_ws(' ', p.code, p.name, p.description), :search)`
	selectProducts = selectProduct + `
		WHERE (:status = 'all' OR (p.archived_at IS NOT NULL) = (:status = 'archived'))
			AND contains_all_words(concat_ws(' ', p.code, p.name, p.description), :search)
		ORDER BY
			CASE WHEN :sort = 'code' AND :direction = 'asc' THEN p.code END COLLATE italian ASC,
			CASE WHEN :sort = 'code' AND :direction = 'desc' THEN p.code END COLLATE italian DESC,
			CASE WHEN :sort = 'name' AND :direction = 'asc' THEN p.name END COLLATE italian ASC,
			CASE WHEN :sort = 'name' AND :direction = 'desc' THEN p.name END COLLATE italian DESC,
			CASE WHEN :sort = 'net_unit_price' AND :direction = 'asc' THEN p.net_unit_price END ASC,
			CASE WHEN :sort = 'net_unit_price' AND :direction = 'desc' THEN p.net_unit_price END DESC,
			p.id
		LIMIT :limit OFFSET :offset`
	lockProduct = "SELECT id, vat_rate_id, version, track_stock FROM products WHERE id = :id FOR UPDATE"
	selectMoved = "SELECT EXISTS (SELECT 1 FROM stock_movements WHERE product_id = :id)"
	lockVatRate = "SELECT archived_at IS NOT NULL FROM vat_rates WHERE id = :vat_rate_id FOR SHARE"
	selectTaken = `SELECT EXISTS (SELECT 1 FROM products
		WHERE lower(code COLLATE italian) COLLATE "C" = lower(CAST(:code AS text) COLLATE italian) COLLATE "C"
			AND id <> :id)`
	insertProduct = `INSERT INTO products (code, name, description, unit, net_unit_price, vat_rate_id, kind, track_stock,
			minimum_quantity)
		VALUES (:code, :name, :description, :unit, :net_unit_price, :vat_rate_id, :kind, :track_stock,
			:minimum_quantity)
		RETURNING id`
	updateProduct = `UPDATE products SET code = :code, name = :name, description = :description, unit = :unit,
			net_unit_price = :net_unit_price, vat_rate_id = :vat_rate_id, kind = :kind, track_stock = :track_stock,
			minimum_quantity = :minimum_quantity, version = version + 1, updated_at = now()
		WHERE id = :id
		RETURNING id`
	archiveProduct = `UPDATE products SET archived_at = now(), version = version + 1, updated_at = now()
		WHERE id = :id AND archived_at IS NULL`
	restoreProduct = `UPDATE products SET archived_at = NULL, version = version + 1, updated_at = now()
		WHERE id = :id AND archived_at IS NOT NULL`
)

type Kind string

const (
	KindGoods   Kind = "goods"
	KindService Kind = "service"
)

type Sort string

const (
	SortCode         Sort = "code"
	SortName         Sort = "name"
	SortNetUnitPrice Sort = "net_unit_price"
)

type Product struct {
	ID           int64            `json:"id" db:"id"`
	Code         string           `json:"code" db:"code"`
	Name         string           `json:"name" db:"name"`
	Description  string           `json:"description" db:"description"`
	Unit         string           `json:"unit" db:"unit"`
	NetUnitPrice amount.UnitPrice `json:"net_unit_price" db:"net_unit_price"`
	VatRate      vatrate.VatRate  `json:"vat_rate" db:"vat_rate"`
	Kind         Kind             `json:"kind" db:"kind" enum:"goods,service"`
	TrackStock   bool             `json:"track_stock" db:"track_stock"`
	Archived     bool             `json:"archived" db:"archived"`
	Version      int64            `json:"version" db:"version"`

	MinimumQuantity *amount.Quantity `json:"minimum_quantity" db:"minimum_quantity"`
}

type Draft struct {
	Code         string
	Name         string
	Description  string
	Unit         string
	NetUnitPrice string
	VatRateID    int64
	Kind         Kind
	TrackStock   bool

	MinimumQuantity *string
}

type Filter struct {
	Search    string
	Status    httpapi.Status
	Sort      Sort
	Direction httpapi.Direction
	Paging    httpapi.Paging
}

type Page struct {
	Items []Product
	Total int
}

type record struct {
	ID           int64            `db:"id"`
	Code         string           `db:"code"`
	Name         string           `db:"name"`
	Description  string           `db:"description"`
	Unit         string           `db:"unit"`
	NetUnitPrice amount.UnitPrice `db:"net_unit_price"`
	VatRateID    int64            `db:"vat_rate_id"`
	Kind         Kind             `db:"kind"`
	TrackStock   bool             `db:"track_stock"`
	Version      int64            `db:"version"`

	MinimumQuantity *amount.Quantity `db:"minimum_quantity"`
}

type listQuery struct {
	Search    string            `db:"search"`
	Status    httpapi.Status    `db:"status"`
	Sort      Sort              `db:"sort"`
	Direction httpapi.Direction `db:"direction"`
	Limit     int               `db:"limit"`
	Offset    int               `db:"offset"`
}

type Service struct {
	db *sqlx.DB
}

func NewService(db *sqlx.DB) *Service {
	return &Service{db: db}
}

func (s *Service) List(ctx context.Context, filter Filter) (Page, error) {
	bound := listQuery{
		Search:    filter.Search,
		Status:    filter.Status,
		Sort:      filter.Sort,
		Direction: filter.Direction,
		Limit:     filter.Paging.Limit(),
		Offset:    filter.Paging.Offset(),
	}
	query, args, err := s.db.BindNamed(countProducts, bound)
	if err != nil {
		return Page{}, apperr.Wrap(err, "bind product count")
	}
	page := Page{Items: []Product{}}
	if err := s.db.GetContext(ctx, &page.Total, query, args...); err != nil {
		return Page{}, apperr.Wrap(err, "count products")
	}
	query, args, err = s.db.BindNamed(selectProducts, bound)
	if err != nil {
		return Page{}, apperr.Wrap(err, "bind products")
	}
	if err := s.db.SelectContext(ctx, &page.Items, query, args...); err != nil {
		return Page{}, apperr.Wrap(err, "read products")
	}
	return page, nil
}

func (s *Service) Exists(ctx context.Context) (bool, error) {
	var found bool
	if err := s.db.GetContext(ctx, &found, selectAny); err != nil {
		return false, apperr.Wrap(err, "look up products")
	}
	return found, nil
}

func (s *Service) Get(ctx context.Context, id int64) (Product, error) {
	query, args, err := s.db.BindNamed(selectByID, record{ID: id})
	if err != nil {
		return Product{}, apperr.Wrap(err, "bind product")
	}
	var product Product
	err = s.db.GetContext(ctx, &product, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return Product{}, apperr.New(apperr.ErrNotFound, "no such product")
	}
	if err != nil {
		return Product{}, apperr.Wrap(err, "read product")
	}
	return product, nil
}

func (s *Service) Create(ctx context.Context, draft Draft, version int64) (Product, error) {
	var fields []apperr.FieldError
	if version != 0 {
		fields = append(fields, apperr.FieldError{Location: "body.version", Code: apperr.FieldInvalid})
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Product{}, apperr.Wrap(err, "begin product transaction")
	}
	id, err := save(ctx, tx, insertProduct, draft, record{}, fields)
	if err != nil {
		return Product{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back product transaction"))
	}
	if err := tx.Commit(); err != nil {
		return Product{}, apperr.Wrap(err, "commit product transaction")
	}
	return s.Get(ctx, id)
}

func (s *Service) Update(ctx context.Context, id int64, draft Draft, version int64) (Product, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Product{}, apperr.Wrap(err, "begin product transaction")
	}
	if err := update(ctx, tx, id, draft, version); err != nil {
		return Product{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back product transaction"))
	}
	if err := tx.Commit(); err != nil {
		return Product{}, apperr.Wrap(err, "commit product transaction")
	}
	return s.Get(ctx, id)
}

func (s *Service) Archive(ctx context.Context, id int64) (Product, error) {
	if _, err := s.db.NamedExecContext(ctx, archiveProduct, record{ID: id}); err != nil {
		return Product{}, apperr.Wrap(err, "archive product")
	}
	return s.Get(ctx, id)
}

func (s *Service) Restore(ctx context.Context, id int64) (Product, error) {
	if _, err := s.db.NamedExecContext(ctx, restoreProduct, record{ID: id}); err != nil {
		return Product{}, apperr.Wrap(err, "restore product")
	}
	return s.Get(ctx, id)
}

func update(ctx context.Context, tx *sqlx.Tx, id int64, draft Draft, version int64) error {
	query, args, err := tx.BindNamed(lockProduct, record{ID: id})
	if err != nil {
		return apperr.Wrap(err, "bind product lock")
	}
	var current record
	err = tx.GetContext(ctx, &current, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return apperr.New(apperr.ErrNotFound, "no such product")
	}
	if err != nil {
		return apperr.Wrap(err, "lock product")
	}
	if current.Version != version {
		return apperr.New(apperr.ErrOutdated, "product changed since it was loaded")
	}
	var fields []apperr.FieldError
	if current.TrackStock && !draft.TrackStock {
		query, args, err := tx.BindNamed(selectMoved, current)
		if err != nil {
			return apperr.Wrap(err, "bind product movement lookup")
		}
		var moved bool
		if err := tx.GetContext(ctx, &moved, query, args...); err != nil {
			return apperr.Wrap(err, "look up product movements")
		}
		if moved {
			fields = append(fields, apperr.FieldError{Location: trackStockLocation, Code: apperr.FieldInUse})
		}
	}
	_, err = save(ctx, tx, updateProduct, draft, current, fields)
	return err
}

func save(ctx context.Context, tx *sqlx.Tx, statement string, draft Draft, current record,
	fields []apperr.FieldError,
) (int64, error) {
	next, invalid := normalize(draft)
	next.ID = current.ID
	fields = append(fields, invalid...)

	usable, err := lockUsableVatRate(ctx, tx, next, current)
	if err != nil {
		return 0, err
	}
	if !usable {
		fields = append(fields, apperr.FieldError{Location: "body.vat_rate_id", Code: apperr.FieldInvalid})
	}
	taken, err := isCodeTaken(ctx, tx, next)
	if err != nil {
		return 0, err
	}
	if taken {
		fields = append(fields, apperr.FieldError{Location: codeLocation, Code: apperr.FieldAlreadyUsed})
	}
	if len(fields) > 0 {
		return 0, apperr.NewValidation("invalid product", fields)
	}

	query, args, err := tx.BindNamed(statement, next)
	if err != nil {
		return 0, apperr.Wrap(err, "bind product write")
	}
	var id int64
	err = tx.GetContext(ctx, &id, query, args...)
	if postgres.IsUniqueViolation(err, codeIndex) {
		return 0, apperr.NewValidation("product code taken",
			[]apperr.FieldError{{Location: codeLocation, Code: apperr.FieldAlreadyUsed}})
	}
	if err != nil {
		return 0, apperr.Wrap(err, "store product")
	}
	return id, nil
}

func lockUsableVatRate(ctx context.Context, tx *sqlx.Tx, next, current record) (bool, error) {
	query, args, err := tx.BindNamed(lockVatRate, next)
	if err != nil {
		return false, apperr.Wrap(err, "bind product vat rate")
	}
	var archived bool
	err = tx.GetContext(ctx, &archived, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, apperr.Wrap(err, "lock product vat rate")
	}
	return !archived || next.VatRateID == current.VatRateID, nil
}

func isCodeTaken(ctx context.Context, tx *sqlx.Tx, next record) (bool, error) {
	query, args, err := tx.BindNamed(selectTaken, next)
	if err != nil {
		return false, apperr.Wrap(err, "bind product code lookup")
	}
	var taken bool
	if err := tx.GetContext(ctx, &taken, query, args...); err != nil {
		return false, apperr.Wrap(err, "look up product code")
	}
	return taken, nil
}

func normalize(draft Draft) (record, []apperr.FieldError) {
	normalized := record{
		Code:        strings.TrimSpace(draft.Code),
		Name:        strings.TrimSpace(draft.Name),
		Description: strings.TrimSpace(draft.Description),
		Unit:        strings.TrimSpace(draft.Unit),
		VatRateID:   draft.VatRateID,
		Kind:        draft.Kind,
		TrackStock:  draft.TrackStock,
	}
	var fields []apperr.FieldError
	if normalized.Code == "" {
		fields = append(fields, apperr.FieldError{Location: codeLocation, Code: apperr.FieldRequired})
	}
	if normalized.Name == "" {
		fields = append(fields, apperr.FieldError{Location: "body.name", Code: apperr.FieldRequired})
	}
	price, code := amount.ParseUnitPrice(draft.NetUnitPrice)
	normalized.NetUnitPrice = price
	if code != "" {
		fields = append(fields, apperr.FieldError{Location: "body.net_unit_price", Code: code})
	}
	if normalized.TrackStock && normalized.Kind == KindService {
		fields = append(fields, apperr.FieldError{Location: trackStockLocation, Code: apperr.FieldInvalid})
	}
	minimum, code := parseMinimum(draft.MinimumQuantity, normalized.TrackStock)
	normalized.MinimumQuantity = minimum
	if code != "" {
		fields = append(fields, apperr.FieldError{Location: "body.minimum_quantity", Code: code})
	}
	return normalized, fields
}

func parseMinimum(text *string, tracked bool) (*amount.Quantity, apperr.FieldCode) {
	if text == nil {
		return nil, ""
	}
	minimum, code := amount.ParseQuantity(*text)
	if code != "" {
		return nil, code
	}
	if minimum < 0 || !tracked {
		return nil, apperr.FieldInvalid
	}
	return &minimum, ""
}
