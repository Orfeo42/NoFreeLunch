package order

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/pricing"
	"github.com/Orfeo42/NoFreeLunch/internal/vatrate"
)

const (
	firstDate = "2000-01-01"
	lastDate  = "2100-12-31"

	dateLocation     = "body.date"
	expectedLocation = "body.expected_delivery_date"
)

const (
	lockOrder = `SELECT id, year, customer_id, version, cancelled_at IS NOT NULL AS cancelled
		FROM orders WHERE id = :id FOR UPDATE`
	selectLineKeys = `SELECT id, product_id, vat_rate_id FROM order_lines WHERE order_id = :id`

	lockCustomer = `SELECT archived_at IS NOT NULL FROM customers WHERE id = :customer_id FOR SHARE`
	lockProducts = `SELECT id, archived_at IS NOT NULL AS archived FROM products
		WHERE id = ANY(:ids) ORDER BY id FOR SHARE`
	lockRates = `SELECT id, percentage, description, exemption_reason, archived_at IS NOT NULL AS archived, version
		FROM vat_rates WHERE id = ANY(:ids) ORDER BY id FOR SHARE`

	takeNumber = `INSERT INTO document_numbers (kind, year, last_number) VALUES ('order', :year, 1)
		ON CONFLICT (kind, year) DO UPDATE SET last_number = document_numbers.last_number + 1
		RETURNING last_number`
	insertOrder = `INSERT INTO orders (year, number, customer_id, order_date, expected_delivery_date, notes,
			net_cents, vat_cents, gross_cents)
		VALUES (:year, :number, :customer_id, :order_date, :expected_delivery_date, :notes,
			:net_cents, :vat_cents, :gross_cents)
		RETURNING id`
	updateOrder = `UPDATE orders SET customer_id = :customer_id, order_date = :order_date,
			expected_delivery_date = :expected_delivery_date, notes = :notes, net_cents = :net_cents,
			vat_cents = :vat_cents, gross_cents = :gross_cents, version = version + 1, updated_at = now()
		WHERE id = :id`
	cancelOrder = `UPDATE orders SET cancelled_at = now(), version = version + 1, updated_at = now()
		WHERE id = :id AND cancelled_at IS NULL`

	deleteLines = `DELETE FROM order_lines WHERE order_id = :id AND NOT (id = ANY(:ids))`
	updateLines = `INSERT INTO order_lines (id, order_id, position, product_id, description, quantity, unit,
			net_unit_price, vat_rate_id, net_cents)
		VALUES (:id, :order_id, :position, :product_id, :description, :quantity, :unit,
			:net_unit_price, :vat_rate_id, :net_cents)
		ON CONFLICT (id) DO UPDATE SET position = excluded.position, product_id = excluded.product_id,
			description = excluded.description, quantity = excluded.quantity, unit = excluded.unit,
			net_unit_price = excluded.net_unit_price, vat_rate_id = excluded.vat_rate_id,
			net_cents = excluded.net_cents`
	insertLines = `INSERT INTO order_lines (order_id, position, product_id, description, quantity, unit,
			net_unit_price, vat_rate_id, net_cents)
		VALUES (:order_id, :position, :product_id, :description, :quantity, :unit,
			:net_unit_price, :vat_rate_id, :net_cents)`
)

type Draft struct {
	CustomerID           int64
	Date                 string
	ExpectedDeliveryDate *string
	Notes                string
	Lines                []LineDraft
}

type LineDraft struct {
	ID           *int64
	ProductID    *int64
	Description  string
	Quantity     string
	Unit         string
	NetUnitPrice string
	VatRateID    int64
}

type header struct {
	ID                   int64        `db:"id"`
	Year                 int          `db:"year"`
	Number               int64        `db:"number"`
	CustomerID           int64        `db:"customer_id"`
	Date                 string       `db:"order_date"`
	ExpectedDeliveryDate *string      `db:"expected_delivery_date"`
	Notes                string       `db:"notes"`
	NetCents             amount.Money `db:"net_cents"`
	VATCents             amount.Money `db:"vat_cents"`
	GrossCents           amount.Money `db:"gross_cents"`
	Version              int64        `db:"version"`
	Cancelled            bool         `db:"cancelled"`
}

type lineKey struct {
	ID        int64  `db:"id"`
	ProductID *int64 `db:"product_id"`
	VatRateID int64  `db:"vat_rate_id"`
}

type lineRecord struct {
	ID           int64            `db:"id"`
	OrderID      int64            `db:"order_id"`
	Position     int              `db:"position"`
	ProductID    *int64           `db:"product_id"`
	Description  string           `db:"description"`
	Quantity     amount.Quantity  `db:"quantity"`
	Unit         string           `db:"unit"`
	NetUnitPrice amount.UnitPrice `db:"net_unit_price"`
	VatRateID    int64            `db:"vat_rate_id"`
	NetCents     amount.Money     `db:"net_cents"`
}

type stored struct {
	header header
	lines  map[int64]lineKey
}

type productState struct {
	ID       int64 `db:"id"`
	Archived bool  `db:"archived"`
}

type references struct {
	products map[int64]bool
	rates    map[int64]vatrate.VatRate
}

type idSet struct {
	ID  int64   `db:"id"`
	IDs []int64 `db:"ids"`
}

type prepared struct {
	header header
	lines  []lineRecord
}

type checkedLine struct {
	record lineRecord
	priced pricing.Line
}

type Service struct {
	db *sqlx.DB
}

func NewService(db *sqlx.DB) *Service {
	return &Service{db: db}
}

func (s *Service) Create(ctx context.Context, draft Draft, version int64) (Order, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Order{}, apperr.Wrap(err, "begin order transaction")
	}
	id, err := create(ctx, tx, draft, version)
	if err != nil {
		return Order{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back order transaction"))
	}
	if err := tx.Commit(); err != nil {
		return Order{}, apperr.Wrap(err, "commit order transaction")
	}
	return s.Get(ctx, id)
}

func (s *Service) Update(ctx context.Context, id int64, draft Draft, version int64) (Order, error) {
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Order{}, apperr.Wrap(err, "begin order transaction")
	}
	if err := update(ctx, tx, id, draft, version); err != nil {
		return Order{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back order transaction"))
	}
	if err := tx.Commit(); err != nil {
		return Order{}, apperr.Wrap(err, "commit order transaction")
	}
	return s.Get(ctx, id)
}

func (s *Service) Cancel(ctx context.Context, id int64) (Order, error) {
	if _, err := s.db.NamedExecContext(ctx, cancelOrder, header{ID: id}); err != nil {
		return Order{}, apperr.Wrap(err, "cancel order")
	}
	return s.Get(ctx, id)
}

func create(ctx context.Context, tx *sqlx.Tx, draft Draft, version int64) (int64, error) {
	var fields []apperr.FieldError
	if version != 0 {
		fields = append(fields, apperr.FieldError{Location: "body.version", Code: apperr.FieldInvalid})
	}
	next, err := prepare(ctx, tx, draft, stored{}, fields)
	if err != nil {
		return 0, err
	}
	query, args, err := tx.BindNamed(takeNumber, next.header)
	if err != nil {
		return 0, apperr.Wrap(err, "bind order number")
	}
	if err := tx.GetContext(ctx, &next.header.Number, query, args...); err != nil {
		return 0, apperr.Wrap(err, "take order number")
	}
	query, args, err = tx.BindNamed(insertOrder, next.header)
	if err != nil {
		return 0, apperr.Wrap(err, "bind new order")
	}
	if err := tx.GetContext(ctx, &next.header.ID, query, args...); err != nil {
		return 0, apperr.Wrap(err, "store order")
	}
	return next.header.ID, writeLines(ctx, tx, next.header.ID, next.lines)
}

func update(ctx context.Context, tx *sqlx.Tx, id int64, draft Draft, version int64) error {
	current, err := lockStored(ctx, tx, id, version)
	if err != nil {
		return err
	}
	next, err := prepare(ctx, tx, draft, current, nil)
	if err != nil {
		return err
	}
	next.header.ID = id
	if _, err := tx.NamedExecContext(ctx, updateOrder, next.header); err != nil {
		return apperr.Wrap(err, "store order")
	}
	return writeLines(ctx, tx, id, next.lines)
}

func lockStored(ctx context.Context, tx *sqlx.Tx, id, version int64) (stored, error) {
	query, args, err := tx.BindNamed(lockOrder, header{ID: id})
	if err != nil {
		return stored{}, apperr.Wrap(err, "bind order lock")
	}
	var current stored
	err = tx.GetContext(ctx, &current.header, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return stored{}, apperr.New(apperr.ErrNotFound, "no such order")
	}
	if err != nil {
		return stored{}, apperr.Wrap(err, "lock order")
	}
	if current.header.Cancelled {
		return stored{}, apperr.New(apperr.ErrOrderNotOpen, "order is cancelled")
	}
	if current.header.Version != version {
		return stored{}, apperr.New(apperr.ErrOutdated, "order changed since it was loaded")
	}
	query, args, err = tx.BindNamed(selectLineKeys, header{ID: id})
	if err != nil {
		return stored{}, apperr.Wrap(err, "bind order line keys")
	}
	var keys []lineKey
	if err := tx.SelectContext(ctx, &keys, query, args...); err != nil {
		return stored{}, apperr.Wrap(err, "read order line keys")
	}
	current.lines = make(map[int64]lineKey, len(keys))
	for _, key := range keys {
		current.lines[key.ID] = key
	}
	return current, nil
}

func prepare(ctx context.Context, tx *sqlx.Tx, draft Draft, current stored,
	fields []apperr.FieldError,
) (prepared, error) {
	next, invalid := toHeader(draft, current.header)
	fields = append(fields, invalid...)

	usable, err := lockUsableCustomer(ctx, tx, next, current.header)
	if err != nil {
		return prepared{}, err
	}
	if !usable {
		fields = append(fields, apperr.FieldError{Location: "body.customer_id", Code: apperr.FieldInvalid})
	}
	found, err := lockReferences(ctx, tx, draft.Lines)
	if err != nil {
		return prepared{}, err
	}

	lines := make([]lineRecord, 0, len(draft.Lines))
	priced := make([]pricing.Line, 0, len(draft.Lines))
	for index, line := range draft.Lines {
		var previous lineKey
		var invalidID bool
		if line.ID != nil {
			key, known := current.lines[*line.ID]
			previous, invalidID = key, !known
			delete(current.lines, *line.ID)
		}
		checked, invalid := checkLine(index, line, previous, found)
		if invalidID {
			fields = append(fields,
				apperr.FieldError{Location: pricing.LineLocation(index) + ".id", Code: apperr.FieldInvalid})
		}
		fields = append(fields, invalid...)
		lines = append(lines, checked.record)
		priced = append(priced, checked.priced)
	}
	if len(fields) > 0 {
		return prepared{}, apperr.NewValidation("invalid order", fields)
	}

	calculation, err := pricing.Calculate(priced)
	if err != nil {
		return prepared{}, err
	}
	for index := range lines {
		lines[index].NetCents = calculation.LineNetCents[index]
	}
	next.NetCents = calculation.Totals.NetCents
	next.VATCents = calculation.Totals.VATCents
	next.GrossCents = calculation.Totals.GrossCents
	return prepared{header: next, lines: lines}, nil
}

func toHeader(draft Draft, current header) (header, []apperr.FieldError) {
	next := header{
		CustomerID:           draft.CustomerID,
		Date:                 draft.Date,
		ExpectedDeliveryDate: draft.ExpectedDeliveryDate,
		Notes:                strings.TrimSpace(draft.Notes),
	}
	var fields []apperr.FieldError
	date, err := time.Parse(time.DateOnly, draft.Date)
	next.Year = date.Year()
	switch {
	case err != nil:
		fields = append(fields, apperr.FieldError{Location: dateLocation, Code: apperr.FieldInvalid})
	case draft.Date < firstDate || draft.Date > lastDate:
		fields = append(fields, apperr.FieldError{Location: dateLocation, Code: apperr.FieldOutOfRange})
	case current.Year != 0 && current.Year != next.Year:
		fields = append(fields, apperr.FieldError{Location: dateLocation, Code: apperr.FieldOtherYear})
	}
	if draft.ExpectedDeliveryDate != nil {
		expected, expectedErr := time.Parse(time.DateOnly, *draft.ExpectedDeliveryDate)
		if expectedErr != nil || (err == nil && expected.Before(date)) {
			fields = append(fields, apperr.FieldError{Location: expectedLocation, Code: apperr.FieldInvalid})
		}
	}
	return next, fields
}

func checkLine(index int, draft LineDraft, previous lineKey, found references) (checkedLine, []apperr.FieldError) {
	location := pricing.LineLocation(index)
	priced, fields := pricing.ParseLine(location, draft.Quantity, draft.NetUnitPrice)
	record := lineRecord{
		ID:           previous.ID,
		Position:     index,
		ProductID:    draft.ProductID,
		Description:  strings.TrimSpace(draft.Description),
		Quantity:     priced.Quantity,
		Unit:         strings.TrimSpace(draft.Unit),
		NetUnitPrice: priced.UnitPrice,
		VatRateID:    draft.VatRateID,
	}
	if record.Description == "" {
		fields = append(fields, apperr.FieldError{Location: location + ".description", Code: apperr.FieldRequired})
	}
	if draft.ProductID != nil {
		archived, known := found.products[*draft.ProductID]
		kept := previous.ProductID != nil && *previous.ProductID == *draft.ProductID
		if !known || (archived && !kept) {
			fields = append(fields, apperr.FieldError{Location: location + ".product_id", Code: apperr.FieldInvalid})
		}
	}
	rate, known := found.rates[draft.VatRateID]
	if !known || (rate.Archived && previous.VatRateID != draft.VatRateID) {
		fields = append(fields, apperr.FieldError{Location: location + ".vat_rate_id", Code: apperr.FieldInvalid})
	}
	priced.VatRate = rate
	return checkedLine{record: record, priced: priced}, fields
}

func lockUsableCustomer(ctx context.Context, tx *sqlx.Tx, next, current header) (bool, error) {
	query, args, err := tx.BindNamed(lockCustomer, next)
	if err != nil {
		return false, apperr.Wrap(err, "bind order customer")
	}
	var archived bool
	err = tx.GetContext(ctx, &archived, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, apperr.Wrap(err, "lock order customer")
	}
	return !archived || next.CustomerID == current.CustomerID, nil
}

func lockReferences(ctx context.Context, tx *sqlx.Tx, lines []LineDraft) (references, error) {
	var products, rates idSet
	for _, line := range lines {
		if line.ProductID != nil {
			products.IDs = append(products.IDs, *line.ProductID)
		}
		rates.IDs = append(rates.IDs, line.VatRateID)
	}

	query, args, err := tx.BindNamed(lockProducts, products)
	if err != nil {
		return references{}, apperr.Wrap(err, "bind order products")
	}
	var lockedProducts []productState
	if err := tx.SelectContext(ctx, &lockedProducts, query, args...); err != nil {
		return references{}, apperr.Wrap(err, "lock order products")
	}
	query, args, err = tx.BindNamed(lockRates, rates)
	if err != nil {
		return references{}, apperr.Wrap(err, "bind order vat rates")
	}
	var lockedRates []vatrate.VatRate
	if err := tx.SelectContext(ctx, &lockedRates, query, args...); err != nil {
		return references{}, apperr.Wrap(err, "lock order vat rates")
	}

	found := references{
		products: make(map[int64]bool, len(lockedProducts)),
		rates:    make(map[int64]vatrate.VatRate, len(lockedRates)),
	}
	for _, product := range lockedProducts {
		found.products[product.ID] = product.Archived
	}
	for _, rate := range lockedRates {
		found.rates[rate.ID] = rate
	}
	return found, nil
}

func writeLines(ctx context.Context, tx *sqlx.Tx, orderID int64, lines []lineRecord) error {
	kept := idSet{ID: orderID, IDs: []int64{}}
	for index := range lines {
		lines[index].OrderID = orderID
		if lines[index].ID != 0 {
			kept.IDs = append(kept.IDs, lines[index].ID)
		}
	}
	if _, err := tx.NamedExecContext(ctx, deleteLines, kept); err != nil {
		return apperr.Wrap(err, "delete order lines")
	}
	added := slices.DeleteFunc(slices.Clone(lines), func(line lineRecord) bool { return line.ID != 0 })
	changed := slices.DeleteFunc(lines, func(line lineRecord) bool { return line.ID == 0 })
	if len(changed) > 0 {
		if _, err := tx.NamedExecContext(ctx, updateLines, changed); err != nil {
			return apperr.Wrap(err, "change order lines")
		}
	}
	if len(added) > 0 {
		if _, err := tx.NamedExecContext(ctx, insertLines, added); err != nil {
			return apperr.Wrap(err, "add order lines")
		}
	}
	return nil
}
