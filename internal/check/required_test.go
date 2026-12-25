package check_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/check"
)

func TestMissing(t *testing.T) {
	t.Run("names only the empty values", func(t *testing.T) {
		fields := check.Missing("body", []check.Value{
			{Location: ".name", Text: "Example"},
			{Location: ".address.city", Text: ""},
		})

		assert.Equal(t, []apperr.FieldError{{Location: "body.address.city", Code: apperr.FieldRequired}}, fields)
	})
}

func TestAddMissing(t *testing.T) {
	t.Run("keeps one error for each field and drops those without a code", func(t *testing.T) {
		fields := check.AddMissing(
			[]apperr.FieldError{
				{Location: "body.vat_number", Code: apperr.FieldInvalid},
				{Location: "body.email", Code: ""},
			},
			[]apperr.FieldError{
				{Location: "body.vat_number", Code: apperr.FieldRequired},
				{Location: "body.name", Code: apperr.FieldRequired},
			})

		assert.Equal(t, []apperr.FieldError{
			{Location: "body.vat_number", Code: apperr.FieldInvalid},
			{Location: "body.name", Code: apperr.FieldRequired},
		}, fields)
	})
}
