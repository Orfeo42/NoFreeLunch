package testparty_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Orfeo42/NoFreeLunch/internal/company"
	"github.com/Orfeo42/NoFreeLunch/internal/testutil/testparty"
)

func TestComplete(t *testing.T) {
	t.Run("customer", func(t *testing.T) {
		assert.Empty(t, testparty.Customer("Example").MissingForInvoice("body"))
	})

	t.Run("company", func(t *testing.T) {
		saved := company.Company{Profile: testparty.Company("Example"), Version: 1}

		assert.Empty(t, saved.MissingForInvoice())
	})
}
