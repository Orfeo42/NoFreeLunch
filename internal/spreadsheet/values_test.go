package spreadsheet

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
)

func TestToMoney(t *testing.T) {
	t.Run("negative half", func(t *testing.T) {
		assert.Equal(t, money{state: cellNumber, cents: -101, rounded: true}, toMoney("-1.005", false))
	})

	t.Run("exact", func(t *testing.T) {
		assert.Equal(t, money{state: cellNumber, cents: 1234}, toMoney("12.34", false))
	})

	t.Run("not a number", func(t *testing.T) {
		assert.Equal(t, cellText, toMoney("NaN", false).state)
	})

	t.Run("italian text", func(t *testing.T) {
		assert.Equal(t, cellText, toMoney("1.234,56", false).state)
	})

	t.Run("exponent", func(t *testing.T) {
		assert.Equal(t, amount.Money(120000), toMoney("1.2E3", false).cents)
	})
}

func TestToDate(t *testing.T) {
	t.Run("1900 system", func(t *testing.T) {
		found, ok := toDate("45352", false, false)
		assert.True(t, ok)
		assert.Equal(t, "2024-03-01", found)
	})

	t.Run("1904 system", func(t *testing.T) {
		found, ok := toDate("43890", false, true)
		assert.True(t, ok)
		assert.Equal(t, "2024-03-01", found)
	})

	t.Run("out of range", func(t *testing.T) {
		_, ok := toDate("1e12", false, false)
		assert.False(t, ok)
	})
}

func TestToNumberE(t *testing.T) {
	t.Run("spaced", func(t *testing.T) {
		number, ok := toNumberE("5 / E")
		assert.True(t, ok)
		assert.EqualValues(t, 5, number)
	})

	t.Run("mark with a dot", func(t *testing.T) {
		number, ok := toNumberE("E. 12")
		assert.True(t, ok)
		assert.EqualValues(t, 12, number)
	})

	t.Run("two marks", func(t *testing.T) {
		_, ok := toNumberE("E5E")
		assert.False(t, ok)
	})
}

func TestToMethod(t *testing.T) {
	t.Run("bank transfer", func(t *testing.T) {
		method, _ := toMethod(" Bonifico ")
		assert.Equal(t, invoice.MethodBankTransfer, method)
	})

	t.Run("bank receipt spelled out", func(t *testing.T) {
		method, _ := toMethod("Ricevuta  Bancaria")
		assert.Equal(t, invoice.MethodBankReceipt, method)
	})

	t.Run("riba with dots", func(t *testing.T) {
		method, _ := toMethod("Ri.Ba.")
		assert.Equal(t, invoice.MethodBankReceipt, method)
	})

	t.Run("riba", func(t *testing.T) {
		method, _ := toMethod("RIBA")
		assert.Equal(t, invoice.MethodBankReceipt, method)
	})

	t.Run("check", func(t *testing.T) {
		method, _ := toMethod("assegno")
		assert.Equal(t, invoice.MethodCheck, method)
	})

	t.Run("card", func(t *testing.T) {
		method, _ := toMethod("POS")
		assert.Equal(t, invoice.MethodCard, method)
	})

	t.Run("cash", func(t *testing.T) {
		method, _ := toMethod("contanti")
		assert.Equal(t, invoice.MethodCash, method)
	})

	t.Run("empty", func(t *testing.T) {
		method, known := toMethod("")
		assert.Equal(t, invoice.MethodOther, method)
		assert.False(t, known)
	})
}
