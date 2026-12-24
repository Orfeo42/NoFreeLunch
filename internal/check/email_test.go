package check_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/check"
)

func assertEmail(t *testing.T, text, value string, code apperr.FieldCode) {
	t.Helper()
	gotValue, gotCode := check.Email(text)
	assert.Equal(t, value, gotValue)
	assert.Equal(t, code, gotCode)
}

func TestEmail(t *testing.T) {
	t.Run("empty", func(t *testing.T) { assertEmail(t, " ", "", "") })
	t.Run("plain address", func(t *testing.T) { assertEmail(t, " Info@example.com ", "Info@example.com", "") })
	t.Run("display name", func(t *testing.T) {
		assertEmail(t, "Info <info@example.com>", "Info <info@example.com>", apperr.FieldInvalid)
	})
	t.Run("angle brackets", func(t *testing.T) {
		assertEmail(t, "<info@example.com>", "<info@example.com>", apperr.FieldInvalid)
	})
	t.Run("no dot in the domain", func(t *testing.T) {
		assertEmail(t, "first.last@localhost", "first.last@localhost", apperr.FieldInvalid)
	})
	t.Run("no at sign", func(t *testing.T) { assertEmail(t, "example.com", "example.com", apperr.FieldInvalid) })
	t.Run("two addresses", func(t *testing.T) {
		assertEmail(t, "a@example.com,b@example.com", "a@example.com,b@example.com", apperr.FieldInvalid)
	})
}
