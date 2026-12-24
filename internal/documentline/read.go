package documentline

import (
	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/pricing"
	"github.com/Orfeo42/NoFreeLunch/internal/vatrate"
)

type Line struct {
	ID           int64            `json:"id" db:"id"`
	ProductID    *int64           `json:"product_id" db:"product_id"`
	ProductCode  string           `json:"product_code" db:"product_code"`
	Description  string           `json:"description" db:"description"`
	Quantity     amount.Quantity  `json:"quantity" db:"quantity"`
	Unit         string           `json:"unit" db:"unit"`
	NetUnitPrice amount.UnitPrice `json:"net_unit_price" db:"net_unit_price"`
	VatRate      vatrate.VatRate  `json:"vat_rate" db:"vat_rate"`
	NetCents     amount.Money     `json:"net_cents" db:"-"`
}

func Totals(lines []*Line) (pricing.DocumentTotals, error) {
	priced := make([]pricing.Line, 0, len(lines))
	for _, line := range lines {
		priced = append(priced, pricing.Line{Quantity: line.Quantity, UnitPrice: line.NetUnitPrice, VatRate: line.VatRate})
	}
	calculation, err := pricing.Calculate(priced)
	if err != nil {
		return pricing.DocumentTotals{}, apperr.New(apperr.ErrInternal, "stored document amounts too large")
	}
	for index, line := range lines {
		line.NetCents = calculation.LineNetCents[index]
	}
	return calculation.Totals, nil
}
