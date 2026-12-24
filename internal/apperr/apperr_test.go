package apperr_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"log/slog"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

func TestNew(t *testing.T) {
	err := apperr.New(apperr.ErrNotFound, "customer missing")

	t.Run("matches its code only", func(t *testing.T) {
		require.ErrorIs(t, err, apperr.ErrNotFound)
		assert.NotErrorIs(t, err, apperr.ErrConflict)
	})

	t.Run("exposes the code through As", func(t *testing.T) {
		var code apperr.CodeError
		require.ErrorAs(t, err, &code)
		assert.Equal(t, apperr.ErrNotFound, code)
	})

	t.Run("prints the code before the message", func(t *testing.T) {
		assert.EqualError(t, err, "not_found: customer missing")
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

	t.Run("keeps the code of the wrapped error", func(t *testing.T) {
		err := apperr.Wrap(fmt.Errorf("save: %w", apperr.New(apperr.ErrConflict, "already there")), "create customer")

		require.ErrorIs(t, err, apperr.ErrConflict)
		assert.EqualError(t, err, "create customer: save: conflict: already there")
	})
}

func declaredCodes(t *testing.T) []apperr.CodeError {
	t.Helper()
	paths, err := filepath.Glob("*.go")
	require.NoError(t, err)
	require.NotEmpty(t, paths)
	var codes []apperr.CodeError
	for _, path := range paths {
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		require.NoError(t, err)
		ast.Inspect(file, func(node ast.Node) bool {
			spec, ok := node.(*ast.ValueSpec)
			if !ok {
				return true
			}
			kind, ok := spec.Type.(*ast.Ident)
			if !ok || kind.Name != "CodeError" {
				return true
			}
			for _, value := range spec.Values {
				literal, ok := value.(*ast.BasicLit)
				require.True(t, ok)
				code, err := strconv.Unquote(literal.Value)
				require.NoError(t, err)
				codes = append(codes, apperr.CodeError(code))
			}
			return true
		})
	}
	return codes
}

func TestCodes(t *testing.T) {
	t.Run("lists every declared code", func(t *testing.T) {
		assert.ElementsMatch(t, declaredCodes(t), apperr.Codes())
	})

	t.Run("is sorted", func(t *testing.T) {
		assert.IsIncreasing(t, apperr.Codes())
	})
}

func TestAttrs(t *testing.T) {
	t.Run("collects the whole chain with innermost origin first", func(t *testing.T) {
		inner := apperr.New(apperr.ErrValidation, "wrong value", slog.String("field", "name"))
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
