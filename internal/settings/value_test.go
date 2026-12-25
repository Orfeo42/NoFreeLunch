package settings_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/settings"
)

func assertDecodes(t *testing.T, document string, want settings.Value) {
	t.Helper()
	var value settings.Value
	require.NoError(t, json.Unmarshal([]byte(document), &value))
	assert.Equal(t, want, value)
}

func assertNotDecoded(t *testing.T, document string) {
	t.Helper()
	var value settings.Value
	require.Error(t, json.Unmarshal([]byte(document), &value))
}

func assertEncodes(t *testing.T, value settings.Value, want string) {
	t.Helper()
	document, err := json.Marshal(value)
	require.NoError(t, err)
	assert.Equal(t, want, string(document))
}

func TestValueUnmarshalJSON(t *testing.T) {
	t.Run("true", func(t *testing.T) {
		assertDecodes(t, "true", settings.Boolean(true))
	})

	t.Run("false", func(t *testing.T) {
		assertDecodes(t, "false", settings.Boolean(false))
	})

	t.Run("number", func(t *testing.T) {
		assertNotDecoded(t, "1")
	})

	t.Run("string", func(t *testing.T) {
		assertNotDecoded(t, `"true"`)
	})

	t.Run("null", func(t *testing.T) {
		assertNotDecoded(t, "null")
	})

	t.Run("object", func(t *testing.T) {
		assertNotDecoded(t, "{}")
	})
}

func TestValueMarshalJSON(t *testing.T) {
	t.Run("true", func(t *testing.T) {
		assertEncodes(t, settings.Boolean(true), "true")
	})

	t.Run("false", func(t *testing.T) {
		assertEncodes(t, settings.Boolean(false), "false")
	})

	t.Run("no type", func(t *testing.T) {
		_, err := json.Marshal(settings.Value{})

		require.ErrorIs(t, err, apperr.ErrInternal)
	})
}
