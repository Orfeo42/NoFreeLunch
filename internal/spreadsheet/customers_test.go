package spreadsheet

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Orfeo42/NoFreeLunch/internal/customer"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
)

func TestMatchCustomers(t *testing.T) {
	t.Run("matches ignoring case and spaces and keeps the first spelling", func(t *testing.T) {
		found := matchCustomers(
			[]customer.Named{{ID: 1, Name: "Alfa  Prova"}, {ID: 2, Name: "alfa prova"}},
			[]string{"ALFA PROVA", "Beta Prova", "beta  prova"},
			[]invoice.Imported{{CustomerName: "BETA PROVA"}, {CustomerName: "Gamma"}},
		)

		assert.Equal(t, []string{"Beta Prova", "Gamma"}, found.created)
		assert.Equal(t, 1, found.matched)
		assert.EqualValues(t, 1, found.byKey["alfa prova"].ID)
		assert.Empty(t, found.similar)
	})

	t.Run("lists similar names without merging them", func(t *testing.T) {
		found := matchCustomers(
			[]customer.Named{{ID: 1, Name: "Delta S.r.l."}, {ID: 2, Name: "Omega"}, {ID: 3, Name: "O-mega"}},
			[]string{"Delta srl", "De-lta S. R. L.", "Epsilon snc", "Epsilon S.p.A.", "Zeta", "..."},
			nil,
		)

		assert.Equal(t, [][]string{
			{"De-lta S. R. L.", "Delta S.r.l.", "Delta srl"},
			{"Epsilon S.p.A.", "Epsilon snc"},
		}, found.similar)
		assert.Len(t, found.created, 6)
	})
}
