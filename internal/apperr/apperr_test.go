package apperr_test

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

func TestNew(t *testing.T) {
	err := apperr.New(apperr.ErrNotFound, "Cliente non trovato")

	t.Run("matches its kind only", func(t *testing.T) {
		require.ErrorIs(t, err, apperr.ErrNotFound)
		assert.NotErrorIs(t, err, apperr.ErrConflict)
	})

	t.Run("exposes the kind through As", func(t *testing.T) {
		var kind apperr.KindError
		require.ErrorAs(t, err, &kind)
		assert.Equal(t, apperr.ErrNotFound, kind)
	})

	t.Run("has the public text", func(t *testing.T) {
		assert.Equal(t, "Cliente non trovato", apperr.PublicMessage(err))
		assert.EqualError(t, err, "Cliente non trovato")
	})
}

func TestWrap(t *testing.T) {
	t.Run("nil stays nil", func(t *testing.T) {
		assert.NoError(t, apperr.Wrap(nil, "read file"))
	})

	t.Run("keeps Is working", func(t *testing.T) {
		err := apperr.Wrap(apperr.Wrap(io.EOF, "read row"), "import")

		require.ErrorIs(t, err, io.EOF)
		assert.EqualError(t, err, "import: read row: EOF")
	})

	t.Run("message is never public", func(t *testing.T) {
		assert.Empty(t, apperr.PublicMessage(apperr.Wrap(io.EOF, "secret internal detail")))
	})

	t.Run("keeps the public text of the wrapped error", func(t *testing.T) {
		err := apperr.Wrap(fmt.Errorf("save: %w", apperr.New(apperr.ErrConflict, "Esiste già")), "create customer")

		require.ErrorIs(t, err, apperr.ErrConflict)
		assert.Equal(t, "Esiste già", apperr.PublicMessage(err))
	})
}

func TestPublicMessageWithoutNew(t *testing.T) {
	assert.Empty(t, apperr.PublicMessage(nil))
	assert.Empty(t, apperr.PublicMessage(errors.ErrUnsupported))
}

func TestAttrs(t *testing.T) {
	t.Run("collects the whole chain with innermost origin first", func(t *testing.T) {
		inner := apperr.New(apperr.ErrValidation, "Dato errato", slog.String("field", "name"))
		outer := apperr.Wrap(fmt.Errorf("context: %w", inner), "save", slog.String("table", "customer"))

		attrs := apperr.Attrs(outer)

		require.Len(t, attrs, 3)
		assert.Equal(t, slog.String("table", "customer"), attrs[0])
		assert.Equal(t, slog.String("field", "name"), attrs[1])
		assert.Equal(t, "origin", attrs[2].Key)
		origins, ok := attrs[2].Value.Any().([]string)
		require.True(t, ok)
		require.Len(t, origins, 2)
		assert.Regexp(t, `^apperr_test\.go:\d+$`, origins[0])
		assert.Regexp(t, `^apperr_test\.go:\d+$`, origins[1])
		assert.Less(t, origins[0], origins[1])
	})

	t.Run("plain error has none", func(t *testing.T) {
		assert.Empty(t, apperr.Attrs(io.EOF))
	})
}
