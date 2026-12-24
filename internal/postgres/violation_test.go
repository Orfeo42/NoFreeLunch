package postgres

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

func TestIsUniqueViolation(t *testing.T) {
	violation := &pgconn.PgError{Code: codeUniqueViolation, ConstraintName: "things_key"}

	t.Run("finds a wrapped violation of the constraint", func(t *testing.T) {
		assert.True(t, IsUniqueViolation(apperr.Wrap(violation, "store"), "things_key"))
	})

	t.Run("another constraint", func(t *testing.T) {
		assert.False(t, IsUniqueViolation(violation, "other_key"))
	})

	t.Run("another database error", func(t *testing.T) {
		assert.False(t, IsUniqueViolation(&pgconn.PgError{Code: "23503", ConstraintName: "things_key"}, "things_key"))
	})

	t.Run("not a database error", func(t *testing.T) {
		assert.False(t, IsUniqueViolation(errors.ErrUnsupported, "things_key"))
	})

	t.Run("no error", func(t *testing.T) {
		assert.False(t, IsUniqueViolation(nil, "things_key"))
	})
}
