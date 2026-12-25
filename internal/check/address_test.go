package check_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/check"
)

const isoCountries = 249

func assertCountryRejected(t *testing.T, country string) {
	t.Helper()
	_, fields := check.NormalizeAddress("body.address", check.Address{Country: country})
	assert.Equal(t, []apperr.FieldError{{Location: "body.address.country", Code: apperr.FieldInvalid}}, fields)
}

func TestNormalizeAddress(t *testing.T) {
	t.Run("empty Italian address", func(t *testing.T) {
		address, fields := check.NormalizeAddress("body.address", check.Address{Country: "IT"})

		assert.Equal(t, check.Address{Country: "IT"}, address)
		assert.Empty(t, fields)
	})

	t.Run("normalises an Italian address", func(t *testing.T) {
		address, fields := check.NormalizeAddress("body.address", check.Address{
			Street: " Via Inventata 1 ", PostalCode: " 00 100 ", City: " Roma ", Province: " rm ", Country: "it",
		})

		assert.Equal(t, check.Address{
			Street: "Via Inventata 1", PostalCode: "00100", City: "Roma", Province: "RM", Country: "IT",
		}, address)
		assert.Empty(t, fields)
	})

	t.Run("wrong Italian postal code and province", func(t *testing.T) {
		_, fields := check.NormalizeAddress("body.address",
			check.Address{PostalCode: "0010", Province: "ROMA", Country: "IT"})

		assert.Equal(t, []apperr.FieldError{
			{Location: "body.address.postal_code", Code: apperr.FieldInvalid},
			{Location: "body.address.province", Code: apperr.FieldInvalid},
		}, fields)
	})

	t.Run("foreign address is only trimmed", func(t *testing.T) {
		address, fields := check.NormalizeAddress("body.address",
			check.Address{PostalCode: " sw1a 1aa ", Province: " Greater London ", Country: "GB"})

		assert.Equal(t, check.Address{PostalCode: "sw1a 1aa", Province: "Greater London", Country: "GB"}, address)
		assert.Empty(t, fields)
	})

	t.Run("accepts as many codes as ISO 3166-1 has", func(t *testing.T) {
		accepted := 0
		for first := 'A'; first <= 'Z'; first++ {
			for second := 'A'; second <= 'Z'; second++ {
				_, fields := check.NormalizeAddress("body.address", check.Address{Country: string([]rune{first, second})})
				if len(fields) == 0 {
					accepted++
				}
			}
		}

		assert.Equal(t, isoCountries, accepted)
	})

	t.Run("no country", func(t *testing.T) {
		_, fields := check.NormalizeAddress("body.address", check.Address{})
		assert.Equal(t, []apperr.FieldError{{Location: "body.address.country", Code: apperr.FieldRequired}}, fields)
	})
	t.Run("grouping", func(t *testing.T) { assertCountryRejected(t, "EU") })
	t.Run("unknown", func(t *testing.T) { assertCountryRejected(t, "XX") })
	t.Run("private use", func(t *testing.T) { assertCountryRejected(t, "XK") })
	t.Run("withdrawn", func(t *testing.T) { assertCountryRejected(t, "YU") })
	t.Run("three letters", func(t *testing.T) { assertCountryRejected(t, "ITA") })
}
