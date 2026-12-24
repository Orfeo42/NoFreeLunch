package invoice_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

func TestShortages(t *testing.T) {
	db := testdb.New(t)

	t.Run("adds up the lines of a product", func(t *testing.T) {
		service := ready(t, db)
		productID := addStocked(t, db, "5")
		made := create(t, service, draft(selling(productID, "3"), selling(productID, "4"), free("9")))

		found, err := service.Shortages(t.Context(), made.ID)

		require.NoError(t, err)
		assert.Equal(t, []invoice.StockShortage{{
			ProductID: productID, Code: "S-1", Name: "Stocked", Unit: "pz",
			Needed: amount.Quantity(7000), OnHand: amount.Quantity(5000),
		}}, found)
	})

	t.Run("nothing when the stock is just enough", func(t *testing.T) {
		service := ready(t, db)
		productID := addStocked(t, db, "5")
		made := create(t, service, draft(selling(productID, "5")))

		found, err := service.Shortages(t.Context(), made.ID)

		require.NoError(t, err)
		assert.Empty(t, found)
	})

	t.Run("nothing for an issued invoice", func(t *testing.T) {
		service := ready(t, db)
		productID := addStocked(t, db, "1")
		made := create(t, service, draft(selling(productID, "5")))
		issue(t, service, made.ID, 1)

		found, err := service.Shortages(t.Context(), made.ID)

		require.NoError(t, err)
		assert.Empty(t, found)
	})

	t.Run("an unknown invoice", func(t *testing.T) {
		_, err := ready(t, db).Shortages(t.Context(), 99)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})
}
