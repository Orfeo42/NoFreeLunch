package amount_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

const (
	standard amount.Percentage = 2200
	reduced  amount.Percentage = 1000
)

func assertLine(t *testing.T, quantity amount.Quantity, price amount.UnitPrice, want amount.Money) {
	t.Helper()
	got, err := amount.LineTotal(quantity, price)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func assertVAT(t *testing.T, taxable amount.Money, percentage amount.Percentage, want amount.Money) {
	t.Helper()
	got, err := amount.VAT(taxable, percentage)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func assertOverflow(t *testing.T, lines ...amount.Line) {
	t.Helper()
	got, err := amount.Summarise(lines)
	require.ErrorIs(t, err, apperr.ErrInternal)
	assert.Zero(t, got)
}

func TestLineTotal(t *testing.T) {
	t.Run("one unit", func(t *testing.T) {
		assertLine(t, 1000, 2900, 29)
	})

	t.Run("half a cent goes up", func(t *testing.T) {
		assertLine(t, 1000, 50, 1)
	})

	t.Run("below half a cent goes down", func(t *testing.T) {
		assertLine(t, 1000, 49, 0)
	})

	t.Run("negative half a cent goes away from zero", func(t *testing.T) {
		assertLine(t, -1000, 50, -1)
	})

	t.Run("negative below half a cent", func(t *testing.T) {
		assertLine(t, -1000, 49, 0)
	})

	t.Run("largest price times largest quantity", func(t *testing.T) {
		assertLine(t, 9999999999, 99999999999, 9999999998900000)
	})

	t.Run("overflow", func(t *testing.T) {
		_, err := amount.LineTotal(math.MaxInt64, math.MaxInt64)

		require.ErrorIs(t, err, apperr.ErrInternal)
	})

	t.Run("overflow that fits 64 unsigned bits", func(t *testing.T) {
		_, err := amount.LineTotal(math.MaxInt64, 150_000)

		require.ErrorIs(t, err, apperr.ErrInternal)
	})
}

func TestVAT(t *testing.T) {
	t.Run("22 percent", func(t *testing.T) {
		assertVAT(t, 10000, standard, 2200)
	})

	t.Run("half a cent goes up", func(t *testing.T) {
		assertVAT(t, 25, standard, 6)
		assertVAT(t, 5, reduced, 1)
	})

	t.Run("negative half a cent goes away from zero", func(t *testing.T) {
		assertVAT(t, -5, reduced, -1)
	})

	t.Run("largest amount at hundred percent", func(t *testing.T) {
		assertVAT(t, math.MaxInt64, 10000, math.MaxInt64)
	})

	t.Run("smallest amount overflows", func(t *testing.T) {
		_, err := amount.VAT(math.MinInt64, 10000)

		require.ErrorIs(t, err, apperr.ErrInternal)
	})
}

func TestSummarise(t *testing.T) {
	t.Run("two rates in the order of their first line", func(t *testing.T) {
		got, err := amount.Summarise([]amount.Line{
			{RateKey: "a", Percentage: standard, Taxable: 10000},
			{RateKey: "b", Percentage: reduced, Taxable: 500},
			{RateKey: "a", Percentage: standard, Taxable: -1000},
		})

		require.NoError(t, err)
		assert.Equal(t, amount.Summary{
			Rates: []amount.RateTotal{
				{RateKey: "a", Percentage: standard, Taxable: 9000, VAT: 1980},
				{RateKey: "b", Percentage: reduced, Taxable: 500, VAT: 50},
			},
			Net: 9500, VAT: 2030, Gross: 11530,
		}, got)
	})

	t.Run("rounds the sum of the lines and not each line", func(t *testing.T) {
		got, err := amount.Summarise([]amount.Line{
			{RateKey: "a", Percentage: standard, Taxable: 2},
			{RateKey: "a", Percentage: standard, Taxable: 2},
			{RateKey: "a", Percentage: standard, Taxable: 2},
		})

		require.NoError(t, err)
		assert.Equal(t, amount.Money(1), got.VAT)
		assertVAT(t, 2, standard, 0)
	})

	t.Run("same percentage under two keys stays apart", func(t *testing.T) {
		got, err := amount.Summarise([]amount.Line{{RateKey: "a", Taxable: 1}, {RateKey: "b", Taxable: 1}})

		require.NoError(t, err)
		assert.Len(t, got.Rates, 2)
	})

	t.Run("no lines", func(t *testing.T) {
		got, err := amount.Summarise(nil)

		require.NoError(t, err)
		assert.Equal(t, amount.Summary{Rates: []amount.RateTotal{}}, got)
	})

	t.Run("one key with two percentages", func(t *testing.T) {
		assertOverflow(t,
			amount.Line{RateKey: "a", Percentage: standard},
			amount.Line{RateKey: "a", Percentage: reduced})
	})

	t.Run("taxable overflow", func(t *testing.T) {
		assertOverflow(t,
			amount.Line{RateKey: "a", Taxable: math.MaxInt64},
			amount.Line{RateKey: "a", Taxable: 1})
	})

	t.Run("net overflow below zero", func(t *testing.T) {
		assertOverflow(t,
			amount.Line{RateKey: "a", Taxable: -math.MaxInt64},
			amount.Line{RateKey: "b", Taxable: -2})
	})

	t.Run("gross overflow", func(t *testing.T) {
		assertOverflow(t, amount.Line{RateKey: "a", Percentage: standard, Taxable: math.MaxInt64})
	})
}

func TestExactQuantity(t *testing.T) {
	t.Run("whole", func(t *testing.T) {
		quantity, exact := amount.ExactQuantity(2000, 100_000)

		assert.True(t, exact)
		assert.Equal(t, amount.Quantity(2000), quantity)
	})

	t.Run("not exact", func(t *testing.T) {
		_, exact := amount.ExactQuantity(1000, 30_000)

		assert.False(t, exact)
	})

	t.Run("no price", func(t *testing.T) {
		_, exact := amount.ExactQuantity(1000, 0)

		assert.False(t, exact)
	})

	t.Run("beyond the largest quantity", func(t *testing.T) {
		_, exact := amount.ExactQuantity(math.MaxInt64, 1)

		assert.False(t, exact)
	})
}

func TestHighestUnitPrice(t *testing.T) {
	t.Run("exact", func(t *testing.T) {
		assert.Equal(t, amount.UnitPrice(333_300), amount.HighestUnitPrice(3333, 1000))
	})

	t.Run("fills the amount when it cannot be exact", func(t *testing.T) {
		price := amount.HighestUnitPrice(2500, 3000)

		assert.Equal(t, amount.UnitPrice(83_349), price)
		assertLine(t, 3000, price, 2500)
		assertLine(t, 3000, price+1, 2501)
	})

	t.Run("never above the largest price", func(t *testing.T) {
		assert.Equal(t, amount.UnitPrice(99_999_999_999), amount.HighestUnitPrice(math.MaxInt64, 1))
		assert.Equal(t, amount.UnitPrice(99_999_999_999), amount.HighestUnitPrice(1_000_000_000_000, 1000))
	})
}
