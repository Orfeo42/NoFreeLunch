package documentline

import (
	"context"
	"slices"
	"strings"

	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/pricing"
	"github.com/Orfeo42/NoFreeLunch/internal/vatrate"
)

const (
	FirstDate = "2000-01-01"
	LastDate  = "2100-12-31"
)

const (
	lockProducts = `SELECT id, archived_at IS NOT NULL AS archived FROM products
		WHERE id = ANY(:ids) ORDER BY id FOR SHARE`
	lockRates = `SELECT id, percentage, description, exemption_reason, archived_at IS NOT NULL AS archived, version
		FROM vat_rates WHERE id = ANY(:ids) ORDER BY id FOR SHARE`
)

type Draft struct {
	ID           *int64
	ProductID    *int64
	Description  string
	Quantity     string
	Unit         string
	NetUnitPrice string
	VatRateID    int64
}

type Key struct {
	ID        int64  `db:"id"`
	ProductID *int64 `db:"product_id"`
	VatRateID int64  `db:"vat_rate_id"`
}

type Record struct {
	ID           int64            `db:"id"`
	OwnerID      int64            `db:"owner_id"`
	OrderLineID  *int64           `db:"order_line_id"`
	Position     int              `db:"position"`
	ProductID    *int64           `db:"product_id"`
	Description  string           `db:"description"`
	Quantity     amount.Quantity  `db:"quantity"`
	Unit         string           `db:"unit"`
	NetUnitPrice amount.UnitPrice `db:"net_unit_price"`
	VatRateID    int64            `db:"vat_rate_id"`

	CreditedLineID *int64 `db:"credited_line_id"`
	Returned       bool   `db:"returned"`
}

type Checked struct {
	Records []Record
	Fields  []apperr.FieldError
	priced  []pricing.Line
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
	IDs []int64 `db:"ids"`
}

func (k Key) HasProduct(productID *int64) bool {
	if k.ProductID == nil || productID == nil {
		return k.ProductID == productID
	}
	return *k.ProductID == *productID
}

func Check(ctx context.Context, tx *sqlx.Tx, drafts []Draft, current map[int64]Key, sources []Key) (Checked, error) {
	found, err := lockReferences(ctx, tx, drafts)
	if err != nil {
		return Checked{}, err
	}
	checked := Checked{
		Records: make([]Record, 0, len(drafts)),
		priced:  make([]pricing.Line, 0, len(drafts)),
	}
	seen := make(map[int64]bool, len(drafts))
	for index, draft := range drafts {
		var previous Key
		if draft.ID != nil {
			key, known := current[*draft.ID]
			if !known || seen[*draft.ID] {
				checked.Fields = append(checked.Fields,
					apperr.FieldError{Location: pricing.LineLocation(index) + ".id", Code: apperr.FieldInvalid})
			} else {
				previous = key
			}
			seen[*draft.ID] = true
		}
		kept := []Key{previous}
		if sources != nil {
			kept = append(kept, sources[index])
		}
		checked.add(index, draft, previous.ID, kept, found)
	}
	return checked, nil
}

func (c *Checked) add(index int, draft Draft, id int64, kept []Key, found references) {
	location := pricing.LineLocation(index)
	priced, fields := pricing.ParseLine(location, draft.Quantity, draft.NetUnitPrice)
	record := Record{
		ID:           id,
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
		had := slices.ContainsFunc(kept, func(key Key) bool { return key.HasProduct(draft.ProductID) })
		if !known || (archived && !had) {
			fields = append(fields, apperr.FieldError{Location: location + ".product_id", Code: apperr.FieldInvalid})
		}
	}
	rate, known := found.rates[draft.VatRateID]
	had := slices.ContainsFunc(kept, func(key Key) bool { return key.VatRateID == draft.VatRateID })
	if !known || (rate.Archived && !had) {
		fields = append(fields, apperr.FieldError{Location: location + ".vat_rate_id", Code: apperr.FieldInvalid})
	}
	priced.VatRate = rate
	c.Records = append(c.Records, record)
	c.priced = append(c.priced, priced)
	c.Fields = append(c.Fields, fields...)
}

func (c *Checked) Calculate() (pricing.DocumentTotals, error) {
	calculation, err := pricing.Calculate(c.priced)
	if err != nil {
		return pricing.DocumentTotals{}, err
	}
	return calculation.Totals, nil
}

func lockReferences(ctx context.Context, tx *sqlx.Tx, drafts []Draft) (references, error) {
	var products, rates idSet
	for _, draft := range drafts {
		if draft.ProductID != nil {
			products.IDs = append(products.IDs, *draft.ProductID)
		}
		rates.IDs = append(rates.IDs, draft.VatRateID)
	}

	query, args, err := tx.BindNamed(lockProducts, products)
	if err != nil {
		return references{}, apperr.Wrap(err, "bind line products")
	}
	var lockedProducts []productState
	if err := tx.SelectContext(ctx, &lockedProducts, query, args...); err != nil {
		return references{}, apperr.Wrap(err, "lock line products")
	}
	query, args, err = tx.BindNamed(lockRates, rates)
	if err != nil {
		return references{}, apperr.Wrap(err, "bind line vat rates")
	}
	var lockedRates []vatrate.VatRate
	if err := tx.SelectContext(ctx, &lockedRates, query, args...); err != nil {
		return references{}, apperr.Wrap(err, "lock line vat rates")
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
