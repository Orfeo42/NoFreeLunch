package pricing

import (
	"cmp"
	"slices"
	"strconv"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/vatrate"
)

const (
	rateKeyBase = 10
	wholeRate   = 10_000
)

type Line struct {
	Quantity  amount.Quantity
	UnitPrice amount.UnitPrice
	VatRate   vatrate.VatRate
}

type VatSummary struct {
	VatRateID    int64             `json:"vat_rate_id"`
	Percentage   amount.Percentage `json:"percentage"`
	Description  string            `json:"description"`
	TaxableCents amount.Money      `json:"taxable_cents"`
	VATCents     amount.Money      `json:"vat_cents"`
}

type DocumentTotals struct {
	NetCents   amount.Money `json:"net_cents"`
	VATCents   amount.Money `json:"vat_cents"`
	GrossCents amount.Money `json:"gross_cents"`
	VatSummary []VatSummary `json:"vat_summary" nullable:"false"`
}

type Calculation struct {
	LineNetCents []amount.Money
	Totals       DocumentTotals
}

func IncludedVAT(gross amount.Money, percentage amount.Percentage) amount.Money {
	divisor := wholeRate + int64(percentage)
	return amount.Money((int64(gross)*int64(percentage) + divisor/2) / divisor)
}

func LineLocation(index int) string {
	return "body.lines[" + strconv.Itoa(index) + "]"
}

func ParseLine(location, quantity, unitPrice string) (Line, []apperr.FieldError) {
	var line Line
	var fields []apperr.FieldError
	parsedQuantity, code := amount.ParseQuantity(quantity)
	if code == "" && parsedQuantity <= 0 {
		code = apperr.FieldOutOfRange
	}
	if code != "" {
		fields = append(fields, apperr.FieldError{Location: location + ".quantity", Code: code})
	}
	parsedPrice, code := amount.ParseUnitPrice(unitPrice)
	if code != "" {
		fields = append(fields, apperr.FieldError{Location: location + ".net_unit_price", Code: code})
	}
	line.Quantity, line.UnitPrice = parsedQuantity, parsedPrice
	return line, fields
}

func Calculate(lines []Line) (Calculation, error) {
	calculation := Calculation{LineNetCents: make([]amount.Money, 0, len(lines))}
	taxed := make([]amount.Line, 0, len(lines))
	rates := make(map[string]vatrate.VatRate, len(lines))
	for index, line := range lines {
		net, err := amount.LineTotal(line.Quantity, line.UnitPrice)
		if err != nil {
			return Calculation{}, overflow(index)
		}
		key := strconv.FormatInt(line.VatRate.ID, rateKeyBase)
		rates[key] = line.VatRate
		calculation.LineNetCents = append(calculation.LineNetCents, net)
		taxed = append(taxed, amount.Line{RateKey: key, Percentage: line.VatRate.Percentage, Taxable: net})
	}
	summary, err := amount.Summarise(taxed)
	if err != nil {
		for index := range taxed {
			if _, err := amount.Summarise(taxed[:index+1]); err != nil {
				return Calculation{}, overflow(index)
			}
		}
		return Calculation{}, apperr.Wrap(err, "summarise document")
	}

	calculation.Totals = DocumentTotals{
		NetCents:   summary.Net,
		VATCents:   summary.VAT,
		GrossCents: summary.Gross,
		VatSummary: make([]VatSummary, 0, len(summary.Rates)),
	}
	for _, total := range summary.Rates {
		rate := rates[total.RateKey]
		calculation.Totals.VatSummary = append(calculation.Totals.VatSummary, VatSummary{
			VatRateID:    rate.ID,
			Percentage:   total.Percentage,
			Description:  rate.Description,
			TaxableCents: total.Taxable,
			VATCents:     total.VAT,
		})
	}
	slices.SortFunc(calculation.Totals.VatSummary, func(left, right VatSummary) int {
		return cmp.Or(cmp.Compare(right.Percentage, left.Percentage), cmp.Compare(left.VatRateID, right.VatRateID))
	})
	return calculation, nil
}

func overflow(index int) error {
	return apperr.NewValidation("amount too large",
		[]apperr.FieldError{{Location: LineLocation(index), Code: apperr.FieldOutOfRange}})
}
