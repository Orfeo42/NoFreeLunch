package check_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/check"
)

const longestWebsite = 200

func assertWebsite(t *testing.T, text, value string, code apperr.FieldCode) {
	t.Helper()
	gotValue, gotCode := check.Website(text)
	assert.Equal(t, value, gotValue)
	assert.Equal(t, code, gotCode)
}

func TestWebsite(t *testing.T) {
	t.Run("empty", func(t *testing.T) { assertWebsite(t, " ", "", "") })
	t.Run("https", func(t *testing.T) { assertWebsite(t, " https://example.com/x ", "https://example.com/x", "") })
	t.Run("http", func(t *testing.T) { assertWebsite(t, "HTTP://example.com", "HTTP://example.com", "") })
	t.Run("no scheme", func(t *testing.T) { assertWebsite(t, "www.example.com", "https://www.example.com", "") })
	t.Run("no scheme with port and path", func(t *testing.T) {
		assertWebsite(t, "www.example.com:8443/x", "https://www.example.com:8443/x", "")
	})
	t.Run("other scheme", func(t *testing.T) {
		assertWebsite(t, "ftp://example.com", "ftp://example.com", apperr.FieldInvalid)
	})
	t.Run("scheme without slashes", func(t *testing.T) {
		assertWebsite(t, "mailto:info@example.com", "mailto:info@example.com", apperr.FieldInvalid)
	})
	t.Run("email address", func(t *testing.T) {
		assertWebsite(t, "info@example.com", "https://info@example.com", apperr.FieldInvalid)
	})
	t.Run("no host", func(t *testing.T) { assertWebsite(t, "https:///path", "https:///path", apperr.FieldInvalid) })
	t.Run("spaces", func(t *testing.T) {
		assertWebsite(t, "www example.com", "https://www example.com", apperr.FieldInvalid)
	})
	t.Run("too long once completed", func(t *testing.T) {
		text := "example.com/" + strings.Repeat("a", longestWebsite-len("example.com/"))
		assertWebsite(t, text, "https://"+text, apperr.FieldTooLong)
	})
}
