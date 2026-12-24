package amount_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

const (
	centsBelowThousand = 100_000
	priceUnitsPerCent  = 100
)

func assertPrice(t *testing.T, text string, want amount.UnitPrice, written string) {
	t.Helper()
	got, code := amount.ParseUnitPrice(text)
	require.Empty(t, code)
	assert.Equal(t, want, got)
	assert.Equal(t, written, got.String())
}

func assertPriceRefused(t *testing.T, text string, want apperr.FieldCode) {
	t.Helper()
	got, code := amount.ParseUnitPrice(text)
	assert.Equal(t, want, code)
	assert.Zero(t, got)
}

func assertQuantity(t *testing.T, text string, want amount.Quantity, written string) {
	t.Helper()
	got, code := amount.ParseQuantity(text)
	require.Empty(t, code)
	assert.Equal(t, want, got)
	assert.Equal(t, written, got.String())
}

func assertQuantityRefused(t *testing.T, text string, want apperr.FieldCode) {
	t.Helper()
	_, code := amount.ParseQuantity(text)
	assert.Equal(t, want, code)
}

func assertPercentage(t *testing.T, text string, want amount.Percentage, written string) {
	t.Helper()
	got, code := amount.ParsePercentage(text)
	require.Empty(t, code)
	assert.Equal(t, want, got)
	assert.Equal(t, written, got.String())
}

func assertPercentageRefused(t *testing.T, text string, want apperr.FieldCode) {
	t.Helper()
	_, code := amount.ParsePercentage(text)
	assert.Equal(t, want, code)
}

func TestMoneyString(t *testing.T) {
	t.Run("two decimals", func(t *testing.T) {
		assert.Equal(t, "12.00", amount.Money(1200).String())
	})

	t.Run("negative cents", func(t *testing.T) {
		assert.Equal(t, "-0.05", amount.Money(-5).String())
	})
}

func TestParseUnitPrice(t *testing.T) {
	t.Run("every amount from 0.00 to 999.99 reads back the same", func(t *testing.T) {
		for cents := range amount.UnitPrice(centsBelowThousand) {
			price := cents * priceUnitsPerCent
			got, code := amount.ParseUnitPrice(price.String())
			require.Empty(t, code)
			require.Equal(t, price, got)
		}
	})

	t.Run("0.29", func(t *testing.T) {
		assertPrice(t, "0.29", 2900, "0.29")
	})

	t.Run("whole number gets two decimals", func(t *testing.T) {
		assertPrice(t, "22", 220000, "22.00")
	})

	t.Run("one decimal gets two", func(t *testing.T) {
		assertPrice(t, "12.5", 125000, "12.50")
	})

	t.Run("four decimals", func(t *testing.T) {
		assertPrice(t, "0.0001", 1, "0.0001")
	})

	t.Run("trailing zeros beyond two are dropped", func(t *testing.T) {
		assertPrice(t, "007.1200", 71200, "7.12")
	})

	t.Run("largest", func(t *testing.T) {
		assertPrice(t, "9999999.9999", 99999999999, "9999999.9999")
	})

	t.Run("above the largest", func(t *testing.T) {
		assertPriceRefused(t, "10000000", apperr.FieldOutOfRange)
	})

	t.Run("far above the largest", func(t *testing.T) {
		assertPriceRefused(t, "999999999999999999999999999999", apperr.FieldOutOfRange)
	})

	t.Run("minus", func(t *testing.T) {
		assertPriceRefused(t, "-1", apperr.FieldInvalid)
	})

	t.Run("plus", func(t *testing.T) {
		assertPriceRefused(t, "+1", apperr.FieldInvalid)
	})

	t.Run("five decimals", func(t *testing.T) {
		assertPriceRefused(t, "1.00000", apperr.FieldInvalid)
	})

	t.Run("exponent", func(t *testing.T) {
		assertPriceRefused(t, "1e3", apperr.FieldInvalid)
	})

	t.Run("comma", func(t *testing.T) {
		assertPriceRefused(t, "0,29", apperr.FieldInvalid)
	})

	t.Run("space", func(t *testing.T) {
		assertPriceRefused(t, "1 000", apperr.FieldInvalid)
	})

	t.Run("outer space", func(t *testing.T) {
		assertPriceRefused(t, " 1", apperr.FieldInvalid)
	})

	t.Run("empty", func(t *testing.T) {
		assertPriceRefused(t, "", apperr.FieldInvalid)
	})

	t.Run("no digit before the point", func(t *testing.T) {
		assertPriceRefused(t, ".5", apperr.FieldInvalid)
	})

	t.Run("no digit after the point", func(t *testing.T) {
		assertPriceRefused(t, "5.", apperr.FieldInvalid)
	})

	t.Run("two points", func(t *testing.T) {
		assertPriceRefused(t, "1.2.3", apperr.FieldInvalid)
	})

	t.Run("digits of another script", func(t *testing.T) {
		assertPriceRefused(t, "١", apperr.FieldInvalid)
	})
}

func TestParseQuantity(t *testing.T) {
	t.Run("drops trailing zeros", func(t *testing.T) {
		assertQuantity(t, "12.500", 12500, "12.5")
	})

	t.Run("negative", func(t *testing.T) {
		assertQuantity(t, "-0.001", -1, "-0.001")
	})

	t.Run("minus zero", func(t *testing.T) {
		assertQuantity(t, "-0", 0, "0")
	})

	t.Run("largest negative", func(t *testing.T) {
		assertQuantity(t, "-9999999.999", -9999999999, "-9999999.999")
	})

	t.Run("above the largest", func(t *testing.T) {
		assertQuantityRefused(t, "10000000", apperr.FieldOutOfRange)
	})

	t.Run("below the smallest", func(t *testing.T) {
		assertQuantityRefused(t, "-10000000", apperr.FieldOutOfRange)
	})

	t.Run("two minus signs", func(t *testing.T) {
		assertQuantityRefused(t, "--1", apperr.FieldInvalid)
	})

	t.Run("minus alone", func(t *testing.T) {
		assertQuantityRefused(t, "-", apperr.FieldInvalid)
	})

	t.Run("four decimals", func(t *testing.T) {
		assertQuantityRefused(t, "1.0000", apperr.FieldInvalid)
	})
}

func TestParsePercentage(t *testing.T) {
	t.Run("whole", func(t *testing.T) {
		assertPercentage(t, "22", 2200, "22")
	})

	t.Run("zero", func(t *testing.T) {
		assertPercentage(t, "0.00", 0, "0")
	})

	t.Run("hundred", func(t *testing.T) {
		assertPercentage(t, "100", 10000, "100")
	})

	t.Run("above hundred", func(t *testing.T) {
		assertPercentageRefused(t, "100.01", apperr.FieldOutOfRange)
	})

	t.Run("three decimals", func(t *testing.T) {
		assertPercentageRefused(t, "22.000", apperr.FieldInvalid)
	})

	t.Run("minus", func(t *testing.T) {
		assertPercentageRefused(t, "-1", apperr.FieldInvalid)
	})
}

type amounts struct {
	Total      amount.Money      `json:"total"`
	Price      amount.UnitPrice  `json:"price"`
	Quantity   amount.Quantity   `json:"quantity"`
	Percentage amount.Percentage `json:"percentage"`
}

const encodedAmounts = `{"total":29,"price":"0.29","quantity":"-12.5","percentage":"22"}`

func TestJSON(t *testing.T) {
	want := amounts{Total: 29, Price: 2900, Quantity: -12500, Percentage: 2200}

	t.Run("writes cents as a number and decimals as strings", func(t *testing.T) {
		got, err := json.Marshal(want)

		require.NoError(t, err)
		assert.JSONEq(t, encodedAmounts, string(got))
	})

	t.Run("reads them back", func(t *testing.T) {
		var got amounts

		require.NoError(t, json.Unmarshal([]byte(encodedAmounts), &got))

		assert.Equal(t, want, got)
	})

	t.Run("refuses a number as price", func(t *testing.T) {
		var got amounts

		require.Error(t, json.Unmarshal([]byte(`{"price":0.29}`), &got))
	})

	t.Run("refuses a fraction of a cent", func(t *testing.T) {
		var got amounts

		require.Error(t, json.Unmarshal([]byte(`{"total":0.5}`), &got))
	})

	t.Run("refuses a wrong price", func(t *testing.T) {
		var got amounts

		require.ErrorIs(t, json.Unmarshal([]byte(`{"price":"1,5"}`), &got), apperr.ErrValidation)
	})

	t.Run("refuses a wrong quantity", func(t *testing.T) {
		var got amounts

		require.ErrorIs(t, json.Unmarshal([]byte(`{"quantity":"x"}`), &got), apperr.ErrValidation)
	})

	t.Run("refuses a wrong percentage", func(t *testing.T) {
		var got amounts

		require.ErrorIs(t, json.Unmarshal([]byte(`{"percentage":"101"}`), &got), apperr.ErrValidation)
	})
}

func TestDatabase(t *testing.T) {
	db := testdb.New(t)

	t.Run("goes through bigint columns", func(t *testing.T) {
		type row struct {
			Total      amount.Money      `db:"total"`
			Price      amount.UnitPrice  `db:"price"`
			Quantity   amount.Quantity   `db:"quantity"`
			Percentage amount.Percentage `db:"percentage"`
		}
		want := row{Total: 29, Price: 2900, Quantity: -12500, Percentage: 2200}
		query, args, err := db.BindNamed(`SELECT CAST(:total AS bigint) AS total, CAST(:price AS bigint) AS price,
			CAST(:quantity AS bigint) AS quantity, CAST(:percentage AS bigint) AS percentage`, want)
		require.NoError(t, err)

		var got row
		require.NoError(t, db.GetContext(t.Context(), &got, query, args...))

		assert.Equal(t, want, got)
	})
}
