package check_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/check"
)

const (
	longestTaxCode = 20
	longestIBAN    = 34
)

func assertVAT(t *testing.T, country, text, value string, code apperr.FieldCode) {
	t.Helper()
	gotValue, gotCode := check.VATNumber(country, text)
	assert.Equal(t, value, gotValue)
	assert.Equal(t, code, gotCode)
}

func assertTaxCode(t *testing.T, country, text, value string, code apperr.FieldCode) {
	t.Helper()
	gotValue, gotCode := check.TaxCode(country, text)
	assert.Equal(t, value, gotValue)
	assert.Equal(t, code, gotCode)
}

func assertIBAN(t *testing.T, text, value string, code apperr.FieldCode) {
	t.Helper()
	gotValue, gotCode := check.IBAN(text)
	assert.Equal(t, value, gotValue)
	assert.Equal(t, code, gotCode)
}

func TestVATNumber(t *testing.T) {
	t.Run("empty", func(t *testing.T) { assertVAT(t, "IT", "  ", "", "") })
	t.Run("valid", func(t *testing.T) { assertVAT(t, "IT", "12345678903", "12345678903", "") })
	t.Run("prefix and spaces dropped", func(t *testing.T) { assertVAT(t, "IT", " it 123 456 789 03 ", "12345678903", "") })
	t.Run("check digit after leading zeros", func(t *testing.T) { assertVAT(t, "IT", "00000000018", "00000000018", "") })
	t.Run("wrong check digit", func(t *testing.T) {
		assertVAT(t, "IT", "12345678904", "12345678904", apperr.FieldWrongCheckDigit)
	})
	t.Run("too short", func(t *testing.T) { assertVAT(t, "IT", "1234567890", "1234567890", apperr.FieldInvalid) })
	t.Run("too long", func(t *testing.T) { assertVAT(t, "IT", "123456789030", "123456789030", apperr.FieldInvalid) })
	t.Run("letters", func(t *testing.T) { assertVAT(t, "IT", "1234567890A", "1234567890A", apperr.FieldInvalid) })
	t.Run("only the prefix", func(t *testing.T) { assertVAT(t, "IT", "IT", "", apperr.FieldInvalid) })
	t.Run("all zeros", func(t *testing.T) { assertVAT(t, "IT", "00000000000", "00000000000", apperr.FieldInvalid) })
	t.Run("foreign", func(t *testing.T) { assertVAT(t, "DE", "de 123456789", "DE123456789", "") })
	t.Run("foreign keeps the Italian prefix", func(t *testing.T) { assertVAT(t, "FR", "IT12", "IT12", "") })
	t.Run("foreign too short", func(t *testing.T) { assertVAT(t, "DE", "1", "1", apperr.FieldInvalid) })
	t.Run("foreign too long", func(t *testing.T) {
		assertVAT(t, "DE", "1234567890123456", "1234567890123456", apperr.FieldInvalid)
	})
	t.Run("foreign punctuation", func(t *testing.T) { assertVAT(t, "DE", "12-34", "12-34", apperr.FieldInvalid) })
}

func TestTaxCode(t *testing.T) {
	t.Run("empty", func(t *testing.T) { assertTaxCode(t, "IT", "", "", "") })
	t.Run("company number", func(t *testing.T) { assertTaxCode(t, "IT", "12345678903", "12345678903", "") })
	t.Run("company number with wrong check digit", func(t *testing.T) {
		assertTaxCode(t, "IT", "12345678900", "12345678900", apperr.FieldWrongCheckDigit)
	})
	t.Run("company number all zeros", func(t *testing.T) {
		assertTaxCode(t, "IT", "00000000000", "00000000000", apperr.FieldInvalid)
	})
	t.Run("personal", func(t *testing.T) { assertTaxCode(t, "IT", "rssmra80a01 h501u", "RSSMRA80A01H501U", "") })
	t.Run("female day", func(t *testing.T) { assertTaxCode(t, "IT", "RSSMRA80A41H501Y", "RSSMRA80A41H501Y", "") })
	t.Run("omocodia", func(t *testing.T) { assertTaxCode(t, "IT", "RSSMRA80A01H50MM", "RSSMRA80A01H50MM", "") })
	t.Run("omocodia in every digit position is well formed", func(t *testing.T) {
		assertTaxCode(t, "IT", "RSSMRAULALMHRLMA", "RSSMRAULALMHRLMA", apperr.FieldWrongCheckDigit)
	})
	t.Run("wrong check character", func(t *testing.T) {
		assertTaxCode(t, "IT", "RSSMRA80A01H501A", "RSSMRA80A01H501A", apperr.FieldWrongCheckDigit)
	})
	t.Run("wrong month letter", func(t *testing.T) {
		assertTaxCode(t, "IT", "RSSMRA80F01H501U", "RSSMRA80F01H501U", apperr.FieldInvalid)
	})
	t.Run("day zero", func(t *testing.T) {
		assertTaxCode(t, "IT", "RSSMRA80A00H501U", "RSSMRA80A00H501U", apperr.FieldInvalid)
	})
	t.Run("day between the ranges", func(t *testing.T) {
		assertTaxCode(t, "IT", "RSSMRA80A32H501U", "RSSMRA80A32H501U", apperr.FieldInvalid)
	})
	t.Run("day above the female range", func(t *testing.T) {
		assertTaxCode(t, "IT", "RSSMRA80A72H501U", "RSSMRA80A72H501U", apperr.FieldInvalid)
	})
	t.Run("wrong omocodia letter", func(t *testing.T) {
		assertTaxCode(t, "IT", "RSSMRA8AA01H501U", "RSSMRA8AA01H501U", apperr.FieldInvalid)
	})
	t.Run("wrong length", func(t *testing.T) {
		assertTaxCode(t, "IT", "RSSMRA80A01H501", "RSSMRA80A01H501", apperr.FieldInvalid)
	})
	t.Run("wrong characters", func(t *testing.T) {
		assertTaxCode(t, "IT", "RSSMRA80A01H501-", "RSSMRA80A01H501-", apperr.FieldInvalid)
	})
	t.Run("foreign", func(t *testing.T) { assertTaxCode(t, "DE", "ab-12/3.4", "AB-12/3.4", "") })
	t.Run("foreign too long", func(t *testing.T) {
		text := strings.Repeat("A", longestTaxCode+1)
		assertTaxCode(t, "DE", text, text, apperr.FieldInvalid)
	})
	t.Run("foreign wrong characters", func(t *testing.T) { assertTaxCode(t, "DE", "AB_1", "AB_1", apperr.FieldInvalid) })
}

func TestIBAN(t *testing.T) {
	t.Run("empty", func(t *testing.T) { assertIBAN(t, "", "", "") })
	t.Run("Italy", func(t *testing.T) {
		assertIBAN(t, "it60 x054 2811 1010 0000 0123 456", "IT60X0542811101000000123456", "")
	})
	t.Run("San Marino", func(t *testing.T) { assertIBAN(t, "SM86U0322509800000000270100", "SM86U0322509800000000270100", "") })
	t.Run("United Kingdom", func(t *testing.T) { assertIBAN(t, "GB82 WEST 1234 5698 7654 32", "GB82WEST12345698765432", "") })
	t.Run("Germany", func(t *testing.T) { assertIBAN(t, "DE89370400440532013000", "DE89370400440532013000", "") })
	t.Run("shortest", func(t *testing.T) { assertIBAN(t, "NO9386011117947", "NO9386011117947", "") })
	t.Run("wrong check digits", func(t *testing.T) {
		assertIBAN(t, "DE88370400440532013000", "DE88370400440532013000", apperr.FieldWrongCheckDigit)
	})
	t.Run("highest check digits", func(t *testing.T) {
		assertIBAN(t, "DE98370400440000000042", "DE98370400440000000042", "")
	})
	t.Run("check digits outside the range with a passing remainder", func(t *testing.T) {
		assertIBAN(t, "DE01370400440000000042", "DE01370400440000000042", apperr.FieldWrongCheckDigit)
	})
	t.Run("short Italian", func(t *testing.T) {
		assertIBAN(t, "IT60X054281110100000012345", "IT60X054281110100000012345", apperr.FieldInvalid)
	})
	t.Run("long San Marino", func(t *testing.T) {
		assertIBAN(t, "SM86U03225098000000002701000", "SM86U03225098000000002701000", apperr.FieldInvalid)
	})
	t.Run("below the shortest", func(t *testing.T) {
		assertIBAN(t, "NO938601111794", "NO938601111794", apperr.FieldInvalid)
	})
	t.Run("above the longest", func(t *testing.T) {
		text := "DE89" + strings.Repeat("1", longestIBAN+1-len("DE89"))
		assertIBAN(t, text, text, apperr.FieldInvalid)
	})
	t.Run("digits as country", func(t *testing.T) {
		assertIBAN(t, "1289370400440532013000", "1289370400440532013000", apperr.FieldInvalid)
	})
	t.Run("punctuation", func(t *testing.T) {
		assertIBAN(t, "DE89-3704-0044-0532-0130-00", "DE89-3704-0044-0532-0130-00", apperr.FieldInvalid)
	})
}
