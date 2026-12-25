package customer_test

import (
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/check"
	"github.com/Orfeo42/NoFreeLunch/internal/customer"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
	"github.com/Orfeo42/NoFreeLunch/internal/testutil/testparty"
)

const (
	vatNumber = "12345678903"
	missingID = 999999
	pageSize  = 20

	insertHolder = "INSERT INTO customers (kind, name, vat_number, country) " +
		"VALUES ('business', 'Holder', '12345678903', 'IT')"
	archiveAll = "UPDATE customers SET archived_at = now(), version = version + 1"
	renameAll  = "UPDATE customers SET name = 'Changed', version = version + 1"
)

func reset(t *testing.T, db *sqlx.DB) *customer.Service {
	t.Helper()
	_, err := db.ExecContext(t.Context(), "TRUNCATE credit_uses, payments, invoice_lines, invoices, order_lines, orders, stock_movements, customers, settings, setting_changes")
	require.NoError(t, err)
	return customer.NewService(db)
}

func named(name string) customer.Details {
	return testparty.Customer(name)
}

func bare(kind customer.Kind, country string) customer.Details {
	return customer.Details{Kind: kind, Address: check.Address{Country: country}}
}

func taxed(name, number string) customer.Details {
	details := named(name)
	details.VATNumber = number
	return details
}

func required(locations ...string) []apperr.FieldError {
	fields := make([]apperr.FieldError, 0, len(locations))
	for _, location := range locations {
		fields = append(fields, field(location, apperr.FieldRequired))
	}
	return fields
}

func located(name, city string) customer.Details {
	details := named(name)
	details.Address.City = city
	return details
}

func create(t *testing.T, service *customer.Service, details customer.Details) customer.Customer {
	t.Helper()
	created, err := service.Create(t.Context(), details, 0)
	require.NoError(t, err)
	return created
}

func get(t *testing.T, service *customer.Service, id int64) customer.Customer {
	t.Helper()
	found, err := service.Get(t.Context(), id)
	require.NoError(t, err)
	return found
}

func filter() customer.Filter {
	return customer.Filter{
		Status:    httpapi.StatusActive,
		Sort:      customer.SortName,
		Direction: httpapi.Ascending,
		Paging:    httpapi.Paging{Page: 1, PageSize: pageSize},
	}
}

func names(t *testing.T, service *customer.Service, wanted customer.Filter) []string {
	t.Helper()
	page, err := service.List(t.Context(), wanted)
	require.NoError(t, err)
	found := make([]string, 0, len(page.Items))
	for _, item := range page.Items {
		found = append(found, item.Name)
	}
	return found
}

func search(t *testing.T, service *customer.Service, text string) []string {
	t.Helper()
	wanted := filter()
	wanted.Search = text
	return names(t, service, wanted)
}

func begin(t *testing.T, db *sqlx.DB, statement string) *sqlx.Tx {
	t.Helper()
	tx, err := db.BeginTxx(t.Context(), nil)
	require.NoError(t, err)
	_, err = tx.ExecContext(t.Context(), statement)
	require.NoError(t, err)
	return tx
}

func assertFields(t *testing.T, err error, fields ...apperr.FieldError) {
	t.Helper()
	var invalid *apperr.ValidationError
	require.ErrorAs(t, err, &invalid)
	assert.ElementsMatch(t, fields, invalid.Fields)
}

func field(location string, code apperr.FieldCode) apperr.FieldError {
	return apperr.FieldError{Location: location, Code: code}
}

func taken() apperr.FieldError {
	return field("body.vat_number", apperr.FieldAlreadyUsed)
}

func abroad(country, number string) customer.Details {
	details := taxed("Example", number)
	details.Address.Country = country
	return details
}

func assertSameNumber(t *testing.T, service *customer.Service, first, second customer.Details) {
	t.Helper()
	create(t, service, first)
	_, err := service.Create(t.Context(), second, 0)
	assertFields(t, err, taken())
}

func TestCreate(t *testing.T) {
	db := testdb.New(t)

	t.Run("stores a complete customer", func(t *testing.T) {
		service := reset(t, db)

		created := create(t, service, named("Example"))

		assert.Equal(t, int64(1), created.Version)
		assert.False(t, created.Archived)
		assert.Nil(t, created.PaymentTermID)
		assert.Equal(t, created, get(t, service, created.ID))
	})

	t.Run("trims the texts and keeps the inner line breaks", func(t *testing.T) {
		service := reset(t, db)
		details := customer.Details{
			Kind: customer.KindPerson, Name: "  Example ", VATNumber: " it 123 456 789 03 ",
			TaxCode: " 12345678903 ", Email: " info@example.com ", Phone: " 000 ",
			Notes:         "\n first\nsecond \n",
			PaymentTermID: new(int64(1)),
			Address: check.Address{
				Street: " Street 1 ", PostalCode: " 00100 ", City: " Town ", Country: "IT", Province: "xx",
			},
		}

		created := create(t, service, details)

		assert.Equal(t, customer.Details{
			Kind: customer.KindPerson, Name: "Example", VATNumber: vatNumber, TaxCode: vatNumber,
			Email: "info@example.com", Phone: "000", Notes: "first\nsecond", PaymentTermID: new(int64(1)),
			Address: check.Address{
				Street: "Street 1", PostalCode: "00100", City: "Town", Country: "IT", Province: "XX",
			},
		}, created.Details)
	})

	t.Run("reports every problem together", func(t *testing.T) {
		service := reset(t, db)
		details := taxed("   ", "1")
		details.TaxCode = "x"
		details.Email = "x"
		details.Address = check.Address{PostalCode: "x", Country: "IT"}

		_, err := service.Create(t.Context(), details, 1)

		assertFields(t, err,
			field("body.name", apperr.FieldRequired),
			field("body.vat_number", apperr.FieldInvalid),
			field("body.tax_code", apperr.FieldInvalid),
			field("body.email", apperr.FieldInvalid),
			field("body.address.postal_code", apperr.FieldInvalid),
			field("body.address.street", apperr.FieldRequired),
			field("body.address.city", apperr.FieldRequired),
			field("body.version", apperr.FieldInvalid),
		)
	})

	t.Run("asks a business in Italy for everything", func(t *testing.T) {
		_, err := reset(t, db).Create(t.Context(), bare(customer.KindBusiness, "IT"), 0)

		assertFields(t, err, required("body.name", "body.address.street", "body.address.city",
			"body.address.postal_code", "body.vat_number")...)
	})

	t.Run("asks a person in Italy for everything", func(t *testing.T) {
		_, err := reset(t, db).Create(t.Context(), bare(customer.KindPerson, "IT"), 0)

		assertFields(t, err, required("body.name", "body.address.street", "body.address.city",
			"body.address.postal_code", "body.tax_code")...)
	})

	t.Run("asks a business abroad for name, street and city", func(t *testing.T) {
		_, err := reset(t, db).Create(t.Context(), bare(customer.KindBusiness, "FR"), 0)

		assertFields(t, err, required("body.name", "body.address.street", "body.address.city")...)
	})

	t.Run("asks a person abroad for name, street and city", func(t *testing.T) {
		_, err := reset(t, db).Create(t.Context(), bare(customer.KindPerson, "FR"), 0)

		assertFields(t, err, required("body.name", "body.address.street", "body.address.city")...)
	})

	t.Run("asks for a missing country", func(t *testing.T) {
		details := named("Example")
		details.Address.Country = ""

		_, err := reset(t, db).Create(t.Context(), details, 0)

		assertFields(t, err, required("body.address.country")...)
	})

	t.Run("accepts an association with only a tax code", func(t *testing.T) {
		details := named("Example")
		details.VATNumber, details.TaxCode = "", "11111111115"

		create(t, reset(t, db), details)
	})

	t.Run("accepts a person with only a VAT number", func(t *testing.T) {
		details := taxed("Example", vatNumber)
		details.Kind, details.TaxCode = customer.KindPerson, ""

		create(t, reset(t, db), details)
	})

	t.Run("reports an invalid VAT number once", func(t *testing.T) {
		details := taxed("Example", "1")
		details.TaxCode = ""

		_, err := reset(t, db).Create(t.Context(), details, 0)

		assertFields(t, err, field("body.vat_number", apperr.FieldInvalid))
	})

	t.Run("asks nothing else when a person's VAT number is only its prefix", func(t *testing.T) {
		details := taxed("Example", "IT")
		details.Kind, details.TaxCode = customer.KindPerson, ""

		_, err := reset(t, db).Create(t.Context(), details, 0)

		assertFields(t, err, field("body.vat_number", apperr.FieldInvalid))
	})

	t.Run("reports an invalid tax code once", func(t *testing.T) {
		details := named("Example")
		details.Kind, details.TaxCode = customer.KindPerson, "x"

		_, err := reset(t, db).Create(t.Context(), details, 0)

		assertFields(t, err, field("body.tax_code", apperr.FieldInvalid))
	})

	t.Run("reports an invalid postal code once", func(t *testing.T) {
		details := named("Example")
		details.Address.PostalCode = "x"

		_, err := reset(t, db).Create(t.Context(), details, 0)

		assertFields(t, err, field("body.address.postal_code", apperr.FieldInvalid))
	})

	t.Run("refuses the VAT number of an active customer", func(t *testing.T) {
		service := reset(t, db)
		create(t, service, taxed("First", vatNumber))

		_, err := service.Create(t.Context(), taxed("Second", "IT"+vatNumber), 0)

		assertFields(t, err, taken())
		assert.Equal(t, []string{"First"}, search(t, service, ""))
	})

	t.Run("reports the taken VAT number with the other problems", func(t *testing.T) {
		service := reset(t, db)
		create(t, service, taxed("First", vatNumber))

		_, err := service.Create(t.Context(), taxed(" ", vatNumber), 0)

		assertFields(t, err, field("body.name", apperr.FieldRequired), taken())
	})

	t.Run("accepts the same VAT number in another country", func(t *testing.T) {
		service := reset(t, db)
		create(t, service, taxed("First", vatNumber))
		foreign := taxed("Second", vatNumber)
		foreign.Address.Country = "DE"

		create(t, service, foreign)
	})

	t.Run("refuses the same VAT number: German with and without the prefix", func(t *testing.T) {
		assertSameNumber(t, reset(t, db), abroad("DE", "DE136695976"), abroad("DE", "136 695 976"))
	})

	t.Run("refuses the same VAT number: German from another address", func(t *testing.T) {
		assertSameNumber(t, reset(t, db), abroad("DE", "136695976"), abroad("FR", "DE136695976"))
	})

	t.Run("refuses the same VAT number: Italian from an address abroad", func(t *testing.T) {
		assertSameNumber(t, reset(t, db), abroad("IT", vatNumber), abroad("FR", "IT"+vatNumber))
	})

	t.Run("refuses the same VAT number: Greek with either prefix", func(t *testing.T) {
		assertSameNumber(t, reset(t, db), abroad("GR", "EL094259216"), abroad("GR", "GR094259216"))
	})

	t.Run("refuses the same VAT number: Greek without the prefix", func(t *testing.T) {
		assertSameNumber(t, reset(t, db), abroad("GR", "094259216"), abroad("GR", "EL094259216"))
	})

	t.Run("refuses the same VAT number: Swiss with and without the prefix", func(t *testing.T) {
		assertSameNumber(t, reset(t, db), abroad("CH", "CHE123456789"), abroad("CH", "123 456 789"))
	})

	t.Run("refuses the same VAT number: Swiss with the country code", func(t *testing.T) {
		assertSameNumber(t, reset(t, db), abroad("CH", "CH123456789"), abroad("CH", "123456789"))
	})

	t.Run("refuses the same VAT number: Swiss with the tax suffix", func(t *testing.T) {
		assertSameNumber(t, reset(t, db), abroad("CH", "CHE123456789TVA"), abroad("CH", "CHE123456789"))
	})

	t.Run("refuses the same VAT number: Monaco with and without the French prefix", func(t *testing.T) {
		assertSameNumber(t, reset(t, db), abroad("MC", "FR12345678901"), abroad("MC", "12345678901"))
	})

	t.Run("accepts the VAT number of an archived customer", func(t *testing.T) {
		service := reset(t, db)
		first := create(t, service, taxed("First", vatNumber))
		_, err := service.Archive(t.Context(), first.ID)
		require.NoError(t, err)

		create(t, service, taxed("Second", vatNumber))
	})

	t.Run("refuses a VAT number taken at the same moment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		holder := begin(t, db, insertHolder)
		done := make(chan error, 1)
		go func() {
			_, err := service.Create(t.Context(), taxed("Example", vatNumber), 0)
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		assertFields(t, <-done, taken())
	})
}

func TestGet(t *testing.T) {
	db := testdb.New(t)

	t.Run("unknown id", func(t *testing.T) {
		_, err := reset(t, db).Get(t.Context(), missingID)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})
}

func TestUpdate(t *testing.T) {
	db := testdb.New(t)

	t.Run("stores the loaded version once", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, taxed("Example", vatNumber))
		details := taxed("Changed", vatNumber)
		details.PaymentTermID = new(int64(3))

		updated, err := service.Update(t.Context(), created.ID, details, created.Version)
		require.NoError(t, err)
		_, again := service.Update(t.Context(), created.ID, details, created.Version)

		assert.Equal(t, "Changed", updated.Name)
		assert.Equal(t, int64(2), updated.Version)
		assert.Equal(t, updated, get(t, service, created.ID))
		require.ErrorIs(t, again, apperr.ErrOutdated)
	})

	t.Run("unknown id", func(t *testing.T) {
		_, err := reset(t, db).Update(t.Context(), missingID, named("Example"), 1)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("refuses the VAT number of another active customer", func(t *testing.T) {
		service := reset(t, db)
		create(t, service, taxed("First", vatNumber))
		second := create(t, service, taxed("Second", ""))

		_, err := service.Update(t.Context(), second.ID, taxed("Second", vatNumber), second.Version)

		assertFields(t, err, taken())
		assert.Equal(t, second, get(t, service, second.ID))
	})

	t.Run("reports the taken VAT number with the other problems", func(t *testing.T) {
		service := reset(t, db)
		create(t, service, taxed("First", vatNumber))
		second := create(t, service, named("Second"))

		_, err := service.Update(t.Context(), second.ID, taxed("", vatNumber), second.Version)

		assertFields(t, err, field("body.name", apperr.FieldRequired), taken())
	})

	t.Run("does not count the customer's own VAT number", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, taxed("Example", vatNumber))

		_, err := service.Update(t.Context(), created.ID, taxed("", vatNumber), created.Version)

		assertFields(t, err, field("body.name", apperr.FieldRequired))
	})

	t.Run("edits an archived customer without conflict", func(t *testing.T) {
		service := reset(t, db)
		first := create(t, service, taxed("First", vatNumber))
		archived, err := service.Archive(t.Context(), first.ID)
		require.NoError(t, err)
		create(t, service, taxed("Second", vatNumber))

		_, invalid := service.Update(t.Context(), first.ID, taxed("", vatNumber), archived.Version)
		updated, err := service.Update(t.Context(), first.ID, taxed("Changed", vatNumber), archived.Version)

		assertFields(t, invalid, field("body.name", apperr.FieldRequired))
		require.NoError(t, err)
		assert.True(t, updated.Archived)
		assert.Equal(t, "Changed", updated.Name)
	})

	t.Run("is outdated after an archive at the same moment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		created := create(t, service, named("Example"))
		holder := begin(t, db, archiveAll)
		done := make(chan error, 1)
		go func() {
			_, err := service.Update(t.Context(), created.ID, named("Changed"), created.Version)
			done <- err
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())

		require.ErrorIs(t, <-done, apperr.ErrOutdated)
		found := get(t, service, created.ID)
		assert.True(t, found.Archived)
		assert.Equal(t, "Example", found.Name)
	})
}

func TestArchive(t *testing.T) {
	db := testdb.New(t)

	t.Run("raises the version once", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, named("Example"))

		first, err := service.Archive(t.Context(), created.ID)
		require.NoError(t, err)
		second, err := service.Archive(t.Context(), created.ID)
		require.NoError(t, err)

		assert.True(t, first.Archived)
		assert.Equal(t, int64(2), first.Version)
		assert.Equal(t, first, second)
	})

	t.Run("keeps a change saved at the same moment", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		created := create(t, service, named("Example"))
		holder := begin(t, db, renameAll)
		done := make(chan customer.Customer, 1)
		go func() {
			archived, err := service.Archive(t.Context(), created.ID)
			assert.NoError(t, err)
			done <- archived
		}()

		testdb.WaitForLock(t, db)
		require.NoError(t, holder.Commit())
		got := <-done

		assert.Equal(t, "Changed", got.Name)
		assert.True(t, got.Archived)
		assert.Equal(t, int64(3), got.Version)
	})

	t.Run("unknown id", func(t *testing.T) {
		_, err := reset(t, db).Archive(t.Context(), missingID)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})
}

func TestRestore(t *testing.T) {
	db := testdb.New(t)

	t.Run("raises the version once", func(t *testing.T) {
		service := reset(t, db)
		created := create(t, service, named("Example"))
		_, err := service.Archive(t.Context(), created.ID)
		require.NoError(t, err)

		first, err := service.Restore(t.Context(), created.ID)
		require.NoError(t, err)
		second, err := service.Restore(t.Context(), created.ID)
		require.NoError(t, err)

		assert.False(t, first.Archived)
		assert.Equal(t, int64(3), first.Version)
		assert.Equal(t, first, second)
	})

	t.Run("refuses a VAT number in use and changes nothing", func(t *testing.T) {
		service := reset(t, db)
		first := create(t, service, taxed("First", vatNumber))
		archived, err := service.Archive(t.Context(), first.ID)
		require.NoError(t, err)
		create(t, service, taxed("Second", vatNumber))

		_, err = service.Restore(t.Context(), first.ID)

		require.ErrorIs(t, err, apperr.ErrVATNumberInUse)
		assert.Equal(t, archived, get(t, service, first.ID))
	})

	t.Run("unknown id", func(t *testing.T) {
		_, err := reset(t, db).Restore(t.Context(), missingID)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})
}

func TestList(t *testing.T) {
	db := testdb.New(t)

	t.Run("empty list", func(t *testing.T) {
		page, err := reset(t, db).List(t.Context(), filter())

		require.NoError(t, err)
		assert.Equal(t, customer.Page{Items: []customer.Customer{}}, page)
	})

	t.Run("pages with the total", func(t *testing.T) {
		service := reset(t, db)
		create(t, service, named("a"))
		create(t, service, named("b"))
		create(t, service, named("c"))
		wanted := filter()
		wanted.Paging = httpapi.Paging{Page: 2, PageSize: 2}

		page, err := service.List(t.Context(), wanted)

		require.NoError(t, err)
		assert.Equal(t, 3, page.Total)
		assert.Equal(t, []string{"c"}, names(t, service, wanted))
	})

	t.Run("filters by status", func(t *testing.T) {
		service := reset(t, db)
		create(t, service, named("active"))
		old := create(t, service, named("old"))
		_, err := service.Archive(t.Context(), old.ID)
		require.NoError(t, err)
		archived, all := filter(), filter()
		archived.Status, all.Status = httpapi.StatusArchived, httpapi.StatusAll

		assert.Equal(t, []string{"active"}, names(t, service, filter()))
		assert.Equal(t, []string{"old"}, names(t, service, archived))
		assert.Equal(t, []string{"active", "old"}, names(t, service, all))
	})

	t.Run("sorts by name with the italian collation", func(t *testing.T) {
		service := reset(t, db)
		create(t, service, named("elmo"))
		create(t, service, named("Èlite"))
		create(t, service, named("elica"))
		descending := filter()
		descending.Direction = httpapi.Descending

		assert.Equal(t, []string{"elica", "Èlite", "elmo"}, names(t, service, filter()))
		assert.Equal(t, []string{"elmo", "Èlite", "elica"}, names(t, service, descending))
	})

	t.Run("sorts by city then name", func(t *testing.T) {
		service := reset(t, db)
		create(t, service, located("d", "Zeta"))
		create(t, service, located("c", "Èra"))
		create(t, service, located("b", "Zeta"))
		create(t, service, located("a", "Eta"))
		ascending := filter()
		ascending.Sort = customer.SortCity
		descending := ascending
		descending.Direction = httpapi.Descending

		assert.Equal(t, []string{"c", "a", "b", "d"}, names(t, service, ascending))
		assert.Equal(t, []string{"b", "d", "a", "c"}, names(t, service, descending))
	})

	t.Run("keeps equal names in id order", func(t *testing.T) {
		service := reset(t, db)
		first := create(t, service, named("same"))
		second := create(t, service, named("same"))

		page, err := service.List(t.Context(), filter())

		require.NoError(t, err)
		assert.Equal(t, []customer.Customer{first, second}, page.Items)
	})

	t.Run("searches every word in every column ignoring case and accents", func(t *testing.T) {
		service := reset(t, db)
		details := located("Società Àlfa", "Forlì")
		details.VATNumber = vatNumber
		details.Email = "info@example.com"
		create(t, service, details)
		person := named("Beta")
		person.TaxCode = "RSSMRA80A01H501U"
		create(t, service, person)

		assert.Equal(t, []string{"Società Àlfa"}, search(t, service, "  alfa SOCIETA "))
		assert.Equal(t, []string{"Società Àlfa"}, search(t, service, "456789"))
		assert.Equal(t, []string{"Società Àlfa"}, search(t, service, "IT"+vatNumber))
		assert.Equal(t, []string{"Società Àlfa"}, search(t, service, "example.com forli"))
		assert.Equal(t, []string{"Beta"}, search(t, service, "mra80"))
		assert.Empty(t, search(t, service, "it"))
		assert.Empty(t, search(t, service, "alfa beta"))
		assert.Equal(t, []string{"Beta", "Società Àlfa"}, search(t, service, "   "))
	})

	t.Run("finds a VAT number typed with its country prefix", func(t *testing.T) {
		service := reset(t, db)
		create(t, service, taxed("Italian", vatNumber))
		dutch := abroad("NL", "123456789B01")
		dutch.Name = "Dutch"
		create(t, service, dutch)

		assert.Equal(t, []string{"Italian"}, search(t, service, "it"+vatNumber))
		assert.Equal(t, []string{"Italian"}, search(t, service, "IT "+vatNumber))
		assert.Equal(t, []string{"Italian"}, search(t, service, "IT"+vatNumber[:4]))
		assert.Equal(t, []string{"Dutch"}, search(t, service, "NL123456789B01"))
		assert.Empty(t, search(t, service, "FR"+vatNumber))
	})

	t.Run("finds an email address with letters and digits", func(t *testing.T) {
		service := reset(t, db)
		details := named("Example")
		details.Email = "info-it2026001@example.com"
		create(t, service, details)

		assert.Equal(t, []string{"Example"}, search(t, service, details.Email))
	})

	t.Run("takes pattern characters literally", func(t *testing.T) {
		service := reset(t, db)
		create(t, service, named("100% a_b c\\d"))
		create(t, service, named("1000 axb cd"))

		assert.Equal(t, []string{"100% a_b c\\d"}, search(t, service, "0%"))
		assert.Equal(t, []string{"100% a_b c\\d"}, search(t, service, "a_b"))
		assert.Equal(t, []string{"100% a_b c\\d"}, search(t, service, "c\\d"))
	})
}

func TestLockUsable(t *testing.T) {
	db := testdb.New(t)

	t.Run("active, archived, kept and unknown", func(t *testing.T) {
		service := reset(t, db)
		active, err := service.Create(t.Context(), named("Active Example"), 0)
		require.NoError(t, err)
		archived, err := service.Create(t.Context(), named("Archived Example"), 0)
		require.NoError(t, err)
		_, err = service.Archive(t.Context(), archived.ID)
		require.NoError(t, err)
		tx, err := db.BeginTxx(t.Context(), nil)
		require.NoError(t, err)
		defer func() { require.NoError(t, tx.Rollback()) }()

		usable, err := customer.LockUsable(t.Context(), tx, active.ID, 0)
		require.NoError(t, err)
		refused, err := customer.LockUsable(t.Context(), tx, archived.ID, 0)
		require.NoError(t, err)
		kept, err := customer.LockUsable(t.Context(), tx, archived.ID, archived.ID)
		require.NoError(t, err)
		unknown, err := customer.LockUsable(t.Context(), tx, missingID, 0)

		require.NoError(t, err)
		assert.True(t, usable)
		assert.False(t, refused)
		assert.True(t, kept)
		assert.False(t, unknown)
	})
}

func imported(t *testing.T, db *sqlx.DB) int64 {
	t.Helper()
	tx, err := db.BeginTxx(t.Context(), nil)
	require.NoError(t, err)
	inserted, err := customer.InsertNamed(t.Context(), tx, []string{"Imported Example"})
	require.NoError(t, err)
	require.NoError(t, tx.Commit())
	return inserted[0].ID
}

func TestImported(t *testing.T) {
	db := testdb.New(t)

	t.Run("can be used in a draft", func(t *testing.T) {
		reset(t, db)
		id := imported(t, db)
		tx, err := db.BeginTxx(t.Context(), nil)
		require.NoError(t, err)
		defer func() { require.NoError(t, tx.Rollback()) }()

		usable, err := customer.LockUsable(t.Context(), tx, id, 0)

		require.NoError(t, err)
		assert.True(t, usable)
	})

	t.Run("can be archived", func(t *testing.T) {
		service := reset(t, db)

		archived, err := service.Archive(t.Context(), imported(t, db))

		require.NoError(t, err)
		assert.True(t, archived.Archived)
	})

	t.Run("can be restored", func(t *testing.T) {
		service := reset(t, db)
		id := imported(t, db)
		_, err := service.Archive(t.Context(), id)
		require.NoError(t, err)

		restored, err := service.Restore(t.Context(), id)

		require.NoError(t, err)
		assert.False(t, restored.Archived)
	})

	t.Run("is refused on update until complete", func(t *testing.T) {
		service := reset(t, db)
		id := imported(t, db)
		found := get(t, service, id)

		_, refused := service.Update(t.Context(), id, found.Details, found.Version)
		updated, err := service.Update(t.Context(), id, named("Imported Example"), found.Version)

		assertFields(t, refused, required("body.address.street", "body.address.postal_code", "body.address.city",
			"body.address.country", "body.vat_number")...)
		require.NoError(t, err)
		assert.Equal(t, int64(2), updated.Version)
	})
}

func TestExists(t *testing.T) {
	db := testdb.New(t)

	t.Run("after the first customer", func(t *testing.T) {
		service := reset(t, db)
		before, err := service.Exists(t.Context())
		require.NoError(t, err)
		create(t, service, named("Example"))

		after, err := service.Exists(t.Context())

		require.NoError(t, err)
		assert.False(t, before)
		assert.True(t, after)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := customer.NewService(closed).Exists(t.Context())

		require.Error(t, err)
	})
}
