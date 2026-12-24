package pricing_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/pricing"
	"github.com/Orfeo42/NoFreeLunch/internal/vatrate"
)

const (
	location = "body.lines[0]"
	halfCent = amount.UnitPrice(50)
	onePiece = amount.Quantity(1000)
	euro     = amount.UnitPrice(10_000)
)

func standard() vatrate.VatRate {
	return vatrate.VatRate{ID: 1, Percentage: 2200, Description: "Standard"}
}

func reduced() vatrate.VatRate {
	return vatrate.VatRate{ID: 2, Percentage: 1000, Description: "Reduced"}
}

func line(quantity amount.Quantity, price amount.UnitPrice, rate vatrate.VatRate) pricing.Line {
	return pricing.Line{Quantity: quantity, UnitPrice: price, VatRate: rate}
}

func assertFields(t *testing.T, err error, want ...apperr.FieldError) {
	t.Helper()
	var invalid *apperr.ValidationError
	require.ErrorAs(t, err, &invalid)
	assert.Equal(t, want, invalid.Fields)
}

func field(at string, code apperr.FieldCode) apperr.FieldError {
	return apperr.FieldError{Location: at, Code: code}
}

func TestLineLocation(t *testing.T) {
	t.Run("counts from zero", func(t *testing.T) {
		assert.Equal(t, "body.lines[2]", pricing.LineLocation(2))
	})
}

func TestParseLine(t *testing.T) {
	t.Run("accepts a free line", func(t *testing.T) {
		parsed, fields := pricing.ParseLine(location, "1.5", "0")

		assert.Empty(t, fields)
		assert.Equal(t, amount.Quantity(1500), parsed.Quantity)
		assert.Zero(t, parsed.UnitPrice)
	})

	t.Run("zero quantity", func(t *testing.T) {
		_, fields := pricing.ParseLine(location, "0", "1")

		assert.Equal(t, []apperr.FieldError{field(location+".quantity", apperr.FieldOutOfRange)}, fields)
	})

	t.Run("negative quantity", func(t *testing.T) {
		_, fields := pricing.ParseLine(location, "-1", "1")

		assert.Equal(t, []apperr.FieldError{field(location+".quantity", apperr.FieldOutOfRange)}, fields)
	})

	t.Run("both wrong", func(t *testing.T) {
		_, fields := pricing.ParseLine(location, "x", "-1")

		assert.Equal(t, []apperr.FieldError{
			field(location+".quantity", apperr.FieldInvalid),
			field(location+".net_unit_price", apperr.FieldInvalid),
		}, fields)
	})
}

func TestCalculate(t *testing.T) {
	t.Run("rounds each line and takes VAT on the sum of a rate", func(t *testing.T) {
		calculation, err := pricing.Calculate([]pricing.Line{
			line(onePiece, halfCent, reduced()),
			line(onePiece, euro, standard()),
			line(onePiece, halfCent, reduced()),
		})

		require.NoError(t, err)
		assert.Equal(t, pricing.Calculation{
			LineNetCents: []amount.Money{1, 100, 1},
			Totals: pricing.DocumentTotals{
				NetCents: 102, VATCents: 22, GrossCents: 124,
				VatSummary: []pricing.VatSummary{
					{VatRateID: 1, Percentage: 2200, Description: "Standard", TaxableCents: 100, VATCents: 22},
					{VatRateID: 2, Percentage: 1000, Description: "Reduced", TaxableCents: 2, VATCents: 0},
				},
			},
		}, calculation)
	})

	t.Run("orders equal percentages by rate id", func(t *testing.T) {
		other := vatrate.VatRate{ID: 7, Percentage: 2200}

		calculation, err := pricing.Calculate([]pricing.Line{
			line(onePiece, euro, other), line(onePiece, euro, standard()),
		})

		require.NoError(t, err)
		require.Len(t, calculation.Totals.VatSummary, 2)
		assert.Equal(t, int64(1), calculation.Totals.VatSummary[0].VatRateID)
		assert.Equal(t, int64(7), calculation.Totals.VatSummary[1].VatRateID)
	})

	t.Run("a line too large on its own", func(t *testing.T) {
		_, err := pricing.Calculate([]pricing.Line{
			line(onePiece, euro, standard()), line(math.MaxInt64, math.MaxInt64, standard()),
		})

		assertFields(t, err, field("body.lines[1]", apperr.FieldOutOfRange))
	})

	t.Run("a sum too large", func(t *testing.T) {
		big := line(100_000_000_000_000, 5_000_000_000, reduced())

		_, err := pricing.Calculate([]pricing.Line{big, big, big})

		assertFields(t, err, field("body.lines[1]", apperr.FieldOutOfRange))
	})
}

func TestIncludedVAT(t *testing.T) {
	t.Run("22 percent", func(t *testing.T) {
		assert.Equal(t, amount.Money(22), pricing.IncludedVAT(122, 2200))
		assert.Equal(t, amount.Money(180), pricing.IncludedVAT(999, 2200))
		assert.Equal(t, amount.Money(0), pricing.IncludedVAT(1, 2200))
		assert.Equal(t, amount.Money(1), pricing.IncludedVAT(3, 2200))
	})

	t.Run("10 percent", func(t *testing.T) {
		assert.Equal(t, amount.Money(91), pricing.IncludedVAT(999, 1000))
		assert.Equal(t, amount.Money(1), pricing.IncludedVAT(6, 1000))
		assert.Equal(t, amount.Money(0), pricing.IncludedVAT(5, 1000))
	})

	t.Run("5 percent", func(t *testing.T) {
		assert.Equal(t, amount.Money(48), pricing.IncludedVAT(999, 500))
		assert.Equal(t, amount.Money(1), pricing.IncludedVAT(11, 500))
		assert.Equal(t, amount.Money(0), pricing.IncludedVAT(10, 500))
	})

	t.Run("4 percent rounds a half cent up", func(t *testing.T) {
		assert.Equal(t, amount.Money(1), pricing.IncludedVAT(13, 400))
		assert.Equal(t, amount.Money(0), pricing.IncludedVAT(12, 400))
		assert.Equal(t, amount.Money(2), pricing.IncludedVAT(39, 400))
		assert.Equal(t, amount.Money(38), pricing.IncludedVAT(999, 400))
	})

	t.Run("0 percent", func(t *testing.T) {
		assert.Equal(t, amount.Money(0), pricing.IncludedVAT(999, 0))
	})

	t.Run("the largest amount of a cash receipt", func(t *testing.T) {
		assert.Equal(t, amount.Money(50_000_000_000), pricing.IncludedVAT(99_999_999_999, 10_000))
	})
}
