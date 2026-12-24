package documentline_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/documentline"
)

const (
	firstID = int64(1)
	otherID = int64(2)

	hugeQuantity = amount.Quantity(9_000_000_000_000_000_000)
	hugePrice    = amount.UnitPrice(99_999_999_999)
)

func TestHasProduct(t *testing.T) {
	first, same, other := firstID, firstID, otherID

	t.Run("the same product", func(t *testing.T) {
		assert.True(t, documentline.Key{ProductID: &first}.HasProduct(&same))
	})

	t.Run("another product", func(t *testing.T) {
		assert.False(t, documentline.Key{ProductID: &first}.HasProduct(&other))
	})

	t.Run("no product on both", func(t *testing.T) {
		assert.True(t, documentline.Key{}.HasProduct(nil))
	})

	t.Run("a product on one only", func(t *testing.T) {
		assert.False(t, documentline.Key{}.HasProduct(&first))
		assert.False(t, documentline.Key{ProductID: &first}.HasProduct(nil))
	})
}

func TestTotals(t *testing.T) {
	t.Run("fills the line amounts", func(t *testing.T) {
		line := documentline.Line{Quantity: 2000, NetUnitPrice: 15000}

		totals, err := documentline.Totals([]*documentline.Line{&line})

		require.NoError(t, err)
		assert.Equal(t, amount.Money(300), line.NetCents)
		assert.Equal(t, amount.Money(300), totals.NetCents)
	})

	t.Run("stored amounts beyond the limit", func(t *testing.T) {
		line := documentline.Line{Quantity: hugeQuantity, NetUnitPrice: hugePrice}

		_, err := documentline.Totals([]*documentline.Line{&line})

		require.ErrorIs(t, err, apperr.ErrInternal)
	})
}
