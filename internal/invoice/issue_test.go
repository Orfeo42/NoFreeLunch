package invoice_test

import (
	"bytes"
	"image"
	"image/png"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/check"
	"github.com/Orfeo42/NoFreeLunch/internal/company"
	"github.com/Orfeo42/NoFreeLunch/internal/customer"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/invoice"
	"github.com/Orfeo42/NoFreeLunch/internal/order"
	"github.com/Orfeo42/NoFreeLunch/internal/product"
	"github.com/Orfeo42/NoFreeLunch/internal/settings"
	"github.com/Orfeo42/NoFreeLunch/internal/stock"
	"github.com/Orfeo42/NoFreeLunch/internal/storage"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb/testserver"
)

const (
	vatNumber      = "12345678903"
	taxCode        = "RSSMRA80A01H501U"
	tomorrow       = "2026-03-11"
	issuedYear     = int64(2026)
	truncateSeller = "TRUNCATE company_profile, company_logo, settings, setting_changes"
	forbidNegative = "INSERT INTO settings (key, value) VALUES ('allow_negative_stock', 'false')"
	countMovements = "SELECT count(*) FROM stock_movements WHERE kind <> 'load'"

	normalNumbering = int64(1)
	eNumbering      = int64(2)
	bisNumbering    = int64(3)

	forceCustomer = `UPDATE customers SET kind = :kind, name = :name, vat_number = :vat_number, tax_code = :tax_code,
		street = :address.street, postal_code = :address.postal_code, city = :address.city, country = :address.country
		WHERE id = 1`
	forceCompany = `UPDATE company_profile SET name = :name, vat_number = :vat_number, street = :address.street,
		postal_code = :address.postal_code, city = :address.city, country = :address.country`
)

func address(country string) check.Address {
	return check.Address{Street: "Via Esempio 1", PostalCode: "00100", City: "Roma", Country: country}
}

func seller() company.Profile {
	return company.Profile{Name: "Example Seller", VATNumber: vatNumber, Address: address("IT")}
}

func buyer() customer.Details {
	return customer.Details{
		Kind: customer.KindBusiness, Name: "Acme Example", VATNumber: vatNumber, Address: address("IT"),
	}
}

func ready(t *testing.T, db *sqlx.DB) *invoice.Service {
	t.Helper()
	service := reset(t, db)
	execute(t, db, truncateSeller)
	require.NoError(t, company.NewService(db, nil).Update(t.Context(), seller(), 0))
	_, err := customers(db).Update(t.Context(), 1, buyer(), 1)
	require.NoError(t, err)
	return service
}

func assertCustomerRefusedByBoth(t *testing.T, db *sqlx.DB, details customer.Details, location string) {
	t.Helper()
	service := ready(t, db)

	_, saving := customers(db).Update(t.Context(), 1, details, 2)
	_, err := db.NamedExecContext(t.Context(), forceCustomer, details)
	require.NoError(t, err)
	_, issuing := service.Issue(t.Context(), create(t, service, draft(free("1"))).ID, normal(1), 1)

	assertFields(t, saving, field("body."+location, apperr.FieldRequired))
	assertFields(t, issuing, field("customer."+location, apperr.FieldRequired))
}

func assertCompanyRefusedByBoth(t *testing.T, db *sqlx.DB, profile company.Profile, location string) {
	t.Helper()
	service := ready(t, db)

	saving := company.NewService(db, nil).Update(t.Context(), profile, 1)
	_, err := db.NamedExecContext(t.Context(), forceCompany, profile)
	require.NoError(t, err)
	_, issuing := service.Issue(t.Context(), create(t, service, draft(free("1"))).ID, normal(1), 1)

	assertFields(t, saving, field("body."+location, apperr.FieldRequired))
	assertFields(t, issuing, field("company."+location, apperr.FieldRequired))
}

func TestSavingAndIssuingAgree(t *testing.T) {
	db := testdb.New(t)

	t.Run("customer name", func(t *testing.T) {
		details := buyer()
		details.Name = ""

		assertCustomerRefusedByBoth(t, db, details, "name")
	})

	t.Run("customer street", func(t *testing.T) {
		details := buyer()
		details.Address.Street = ""

		assertCustomerRefusedByBoth(t, db, details, "address.street")
	})

	t.Run("customer city", func(t *testing.T) {
		details := buyer()
		details.Address.City = ""

		assertCustomerRefusedByBoth(t, db, details, "address.city")
	})

	t.Run("customer country", func(t *testing.T) {
		details := buyer()
		details.Address.Country = ""

		assertCustomerRefusedByBoth(t, db, details, "address.country")
	})

	t.Run("customer postal code in Italy", func(t *testing.T) {
		details := buyer()
		details.Address.PostalCode = ""

		assertCustomerRefusedByBoth(t, db, details, "address.postal_code")
	})

	t.Run("business VAT number and tax code in Italy", func(t *testing.T) {
		details := buyer()
		details.VATNumber = ""

		assertCustomerRefusedByBoth(t, db, details, "vat_number")
	})

	t.Run("person tax code and VAT number in Italy", func(t *testing.T) {
		details := buyer()
		details.Kind, details.VATNumber = customer.KindPerson, ""

		assertCustomerRefusedByBoth(t, db, details, "tax_code")
	})

	t.Run("company name", func(t *testing.T) {
		profile := seller()
		profile.Name = ""

		assertCompanyRefusedByBoth(t, db, profile, "name")
	})

	t.Run("company VAT number", func(t *testing.T) {
		profile := seller()
		profile.VATNumber = ""

		assertCompanyRefusedByBoth(t, db, profile, "vat_number")
	})

	t.Run("company street", func(t *testing.T) {
		profile := seller()
		profile.Address.Street = ""

		assertCompanyRefusedByBoth(t, db, profile, "address.street")
	})

	t.Run("company postal code", func(t *testing.T) {
		profile := seller()
		profile.Address.PostalCode = ""

		assertCompanyRefusedByBoth(t, db, profile, "address.postal_code")
	})

	t.Run("company city", func(t *testing.T) {
		profile := seller()
		profile.Address.City = ""

		assertCompanyRefusedByBoth(t, db, profile, "address.city")
	})

	t.Run("company country", func(t *testing.T) {
		profile := seller()
		profile.Address.Country = ""

		assertCompanyRefusedByBoth(t, db, profile, "address.country")
	})
}

func stocks(db *sqlx.DB) *stock.Service {
	return stock.NewService(db, settings.NewService(db), now)
}

func addStocked(t *testing.T, db *sqlx.DB, quantity string) int64 {
	t.Helper()
	created, err := product.NewService(db).Create(t.Context(), product.Draft{
		Code: "S-1", Name: "Stocked", Unit: "pz", NetUnitPrice: "1", VatRateID: 1, Kind: product.KindGoods,
		TrackStock: true,
	}, 0)
	require.NoError(t, err)
	_, err = stocks(db).Create(t.Context(), created.ID, stock.Draft{Kind: stock.KindLoad, Date: today, Quantity: quantity})
	require.NoError(t, err)
	return created.ID
}

func selling(productID int64, quantity string) invoice.LineDraft {
	line := free(quantity)
	line.ProductID = &productID
	return line
}

func level(t *testing.T, db *sqlx.DB, productID int64) stock.Level {
	t.Helper()
	found, err := stocks(db).Level(t.Context(), productID)
	require.NoError(t, err)
	return found
}

func movements(t *testing.T, db *sqlx.DB) int {
	t.Helper()
	var count int
	require.NoError(t, db.GetContext(t.Context(), &count, countMovements))
	return count
}

func normal(number int64) invoice.IssueNumber {
	return invoice.IssueNumber{Number: number, NumberingID: normalNumbering}
}

func nextNormal(t *testing.T, service *invoice.Service) int64 {
	t.Helper()
	return numbering(t, service, normalNumbering).NextNumber
}

func issue(t *testing.T, service *invoice.Service, id, number int64) invoice.Invoice {
	t.Helper()
	issued, err := service.Issue(t.Context(), id, normal(number), 1)
	require.NoError(t, err)
	return issued
}

func cancel(t *testing.T, service *invoice.Service, id int64) invoice.Invoice {
	t.Helper()
	cancelled, err := service.Cancel(t.Context(), id, "wrong amounts", 2)
	require.NoError(t, err)
	return cancelled
}

func assertStillDraft(t *testing.T, service *invoice.Service, db *sqlx.DB, made invoice.Invoice) {
	t.Helper()
	found, err := service.Get(t.Context(), made.ID)
	require.NoError(t, err)
	assert.Equal(t, made, found)
	assert.Nil(t, found.Number)
	assert.Zero(t, movements(t, db))
	_, err = service.Update(t.Context(), made.ID, draft(free("1")), made.Version)
	require.NoError(t, err)
}

func together(calls ...func() error) []error {
	failures := make([]error, len(calls))
	var group sync.WaitGroup
	for index, call := range calls {
		group.Go(func() { failures[index] = call() })
	}
	group.Wait()
	if failures[0] == nil {
		failures[0], failures[1] = failures[1], failures[0]
	}
	return failures
}

func logo(t *testing.T, side int) []byte {
	t.Helper()
	var content bytes.Buffer
	require.NoError(t, png.Encode(&content, image.NewRGBA(image.Rect(0, 0, side, side))))
	return content.Bytes()
}

func TestIssue(t *testing.T) {
	db := testdb.New(t)

	t.Run("makes the draft final", func(t *testing.T) {
		service := ready(t, db)
		source := place(t, db, ordered("10"))
		created := create(t, service, from(source, linked(source.Lines[0], "4")))

		issued := issue(t, service, created.ID, 7)

		assert.Equal(t, invoice.StatusIssued, issued.Status)
		assert.Equal(t, int64(7), *issued.Number)
		assert.Equal(t, issuedYear, *issued.Year)
		assert.WithinDuration(t, time.Now(), *issued.IssuedAt, time.Minute)
		assert.Equal(t, time.UTC, issued.IssuedAt.Location())
		assert.Nil(t, issued.CancelledAt)
		assert.Equal(t, int64(2), issued.Version)
		assert.Equal(t, &invoice.InvoiceCompany{Profile: seller()}, issued.Company)
		assert.Equal(t, "Acme Example", issued.Customer.Name)
		assert.Equal(t, vatNumber, issued.Customer.VATNumber)
		assert.Equal(t, address("IT"), issued.Customer.Address)
		assert.Equal(t, &source.Number, issued.OrderNumber)
		assert.Equal(t, &source.Year, issued.OrderYear)
		assert.Equal(t, created.Lines, issued.Lines)
		assert.Equal(t, created.Totals, issued.Totals)
	})

	t.Run("a draft shows no company and no customer", func(t *testing.T) {
		service := ready(t, db)

		created := create(t, service, draft(free("1")))

		assert.Nil(t, created.Company)
		assert.Nil(t, created.Customer)
		assert.Nil(t, created.IssuedAt)
	})

	t.Run("takes the stock of tracked products only", func(t *testing.T) {
		service := ready(t, db)
		stocked, untracked := addStocked(t, db, "10"), addProduct(t, db)
		created := create(t, service, draft(selling(stocked, "3"), selling(untracked, "2"), free("1")))

		issue(t, service, created.ID, 1)

		page, err := stocks(db).Movements(t.Context(), stocked, httpapi.Paging{Page: 1, PageSize: pageSize})
		require.NoError(t, err)
		assert.Equal(t, 1, movements(t, db))
		assert.Equal(t, "7", level(t, db, stocked).OnHand.String())
		assert.Equal(t, stock.KindSale, page.Items[0].Kind)
		assert.Equal(t, "-3", page.Items[0].Quantity.String())
		assert.Equal(t, today, page.Items[0].Date)
		assert.Equal(t, &created.ID, page.Items[0].InvoiceID)
		assert.Equal(t, int64(1), *page.Items[0].InvoiceNumber)
		assert.Equal(t, issuedYear, *page.Items[0].InvoiceYear)
		assert.Nil(t, page.Items[1].InvoiceID)
		assert.Nil(t, page.Items[1].InvoiceNumber)
		assert.Nil(t, page.Items[1].InvoiceYear)
	})

	t.Run("two at the same time with the same number", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := ready(t, db)
		stocked := addStocked(t, db, "10")
		first := create(t, service, draft(selling(stocked, "1")))
		second := create(t, service, draft(selling(stocked, "1")))

		failures := together(
			func() error {
				_, err := service.Issue(t.Context(), first.ID, normal(1), 1)
				return err
			},
			func() error {
				_, err := service.Issue(t.Context(), second.ID, normal(1), 1)
				return err
			},
		)

		require.NoError(t, failures[1])
		assertFields(t, failures[0], field("body.number", apperr.FieldAlreadyUsed))
		assert.Equal(t, 1, movements(t, db))
	})

	t.Run("the same draft twice at the same time", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := ready(t, db)
		stocked := addStocked(t, db, "10")
		created := create(t, service, draft(selling(stocked, "1")))

		failures := together(
			func() error {
				_, err := service.Issue(t.Context(), created.ID, normal(1), 1)
				return err
			},
			func() error {
				_, err := service.Issue(t.Context(), created.ID, normal(2), 1)
				return err
			},
		)

		require.NoError(t, failures[1])
		require.ErrorIs(t, failures[0], apperr.ErrOutdated)
		assert.Equal(t, 1, movements(t, db))
	})

	t.Run("two at the same time beyond the stock", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := ready(t, db)
		stocked := addStocked(t, db, "10")
		execute(t, db, forbidNegative)
		first := create(t, service, draft(selling(stocked, "6")))
		second := create(t, service, draft(selling(stocked, "6")))

		failures := together(
			func() error {
				_, err := service.Issue(t.Context(), first.ID, normal(1), 1)
				return err
			},
			func() error {
				_, err := service.Issue(t.Context(), second.ID, normal(2), 1)
				return err
			},
		)

		require.NoError(t, failures[1])
		assertFields(t, failures[0], field("lines[0].quantity", apperr.FieldStockTooLow))
		assert.Equal(t, "4", level(t, db, stocked).OnHand.String())
	})

	t.Run("stock too low leaves the draft", func(t *testing.T) {
		service := ready(t, db)
		stocked := addStocked(t, db, "1")
		execute(t, db, forbidNegative)
		created := create(t, service, draft(free("1"), selling(stocked, "2")))

		_, err := service.Issue(t.Context(), created.ID, normal(1), 1)

		assertFields(t, err, field("lines[1].quantity", apperr.FieldStockTooLow))
		assertStillDraft(t, service, db, created)
	})

	t.Run("stock may go below zero when allowed", func(t *testing.T) {
		service := ready(t, db)
		stocked := addStocked(t, db, "1")
		created := create(t, service, draft(selling(stocked, "2")))

		issue(t, service, created.ID, 1)

		assert.Equal(t, "-1", level(t, db, stocked).OnHand.String())
	})

	t.Run("a number used in the year leaves the draft", func(t *testing.T) {
		service := ready(t, db)
		issue(t, service, create(t, service, draft(free("1"))).ID, 1)
		stocked := addStocked(t, db, "10")
		created := create(t, service, draft(selling(stocked, "1")))

		_, err := service.Issue(t.Context(), created.ID, normal(1), 1)

		assertFields(t, err, field("body.number", apperr.FieldAlreadyUsed))
		assertStillDraft(t, service, db, created)
	})

	t.Run("the same number in another year", func(t *testing.T) {
		service := ready(t, db)
		issue(t, service, create(t, service, draft(free("1"))).ID, 1)
		older := draft(free("1"))
		older.Date = "2025-12-31"

		issued := issue(t, service, create(t, service, older).ID, 1)

		assert.Equal(t, int64(2025), *issued.Year)
	})

	t.Run("no company, no customer data and a future date", func(t *testing.T) {
		service := reset(t, db)
		execute(t, db, truncateSeller)
		execute(t, db, "UPDATE customers SET street = '', postal_code = '', city = '', tax_code = ''")
		made := draft(free("1"))
		made.Date = tomorrow
		created := create(t, service, made)

		_, err := service.Issue(t.Context(), created.ID, normal(1), 1)

		assertFields(t, err,
			field("invoice.date", apperr.FieldOutOfRange),
			field("company.name", apperr.FieldRequired),
			field("company.vat_number", apperr.FieldRequired),
			field("company.address.street", apperr.FieldRequired),
			field("company.address.postal_code", apperr.FieldRequired),
			field("company.address.city", apperr.FieldRequired),
			field("company.address.country", apperr.FieldRequired),
			field("customer.address.street", apperr.FieldRequired),
			field("customer.address.postal_code", apperr.FieldRequired),
			field("customer.address.city", apperr.FieldRequired),
			field("customer.vat_number", apperr.FieldRequired),
		)
		assertStillDraft(t, service, db, created)
	})

	t.Run("an Italian person without codes", func(t *testing.T) {
		service := ready(t, db)
		execute(t, db, "UPDATE customers SET kind = 'person', vat_number = ''")

		_, err := service.Issue(t.Context(), create(t, service, draft(free("1"))).ID, normal(1), 1)

		assertFields(t, err, field("customer.tax_code", apperr.FieldRequired))
	})

	t.Run("an Italian person with a tax code", func(t *testing.T) {
		service := ready(t, db)
		details := buyer()
		details.Kind, details.VATNumber, details.TaxCode = customer.KindPerson, "", taxCode
		_, err := customers(db).Update(t.Context(), 1, details, 2)
		require.NoError(t, err)

		issued := issue(t, service, create(t, service, draft(free("1"))).ID, 1)

		assert.Equal(t, taxCode, issued.Customer.TaxCode)
	})

	t.Run("an Italian business with a tax code only", func(t *testing.T) {
		service := ready(t, db)
		details := buyer()
		details.VATNumber, details.TaxCode = "", "12345678903"
		_, err := customers(db).Update(t.Context(), 1, details, 2)
		require.NoError(t, err)

		issued := issue(t, service, create(t, service, draft(free("1"))).ID, 1)

		assert.Equal(t, "12345678903", issued.Customer.TaxCode)
	})

	t.Run("an Italian business without codes", func(t *testing.T) {
		service := ready(t, db)
		execute(t, db, "UPDATE customers SET vat_number = ''")

		_, err := service.Issue(t.Context(), create(t, service, draft(free("1"))).ID, normal(1), 1)

		assertFields(t, err, field("customer.vat_number", apperr.FieldRequired))
	})

	t.Run("an Italian customer without a postal code", func(t *testing.T) {
		service := ready(t, db)
		execute(t, db, "UPDATE customers SET postal_code = ''")

		_, err := service.Issue(t.Context(), create(t, service, draft(free("1"))).ID, normal(1), 1)

		assertFields(t, err, field("customer.address.postal_code", apperr.FieldRequired))
	})

	t.Run("a foreign customer without a postal code", func(t *testing.T) {
		service := ready(t, db)
		details := buyer()
		details.Address = address("FR")
		details.Address.PostalCode = ""
		_, err := customers(db).Update(t.Context(), 1, details, 2)
		require.NoError(t, err)

		issue(t, service, create(t, service, draft(free("1"))).ID, 1)
	})

	t.Run("a foreign business needs no codes", func(t *testing.T) {
		service := ready(t, db)
		details := buyer()
		details.VATNumber, details.Address = "", address("FR")
		_, err := customers(db).Update(t.Context(), 1, details, 2)
		require.NoError(t, err)

		issue(t, service, create(t, service, draft(free("1"))).ID, 1)
	})

	t.Run("a customer without a country", func(t *testing.T) {
		service := ready(t, db)
		execute(t, db, "UPDATE customers SET country = ''")

		_, err := service.Issue(t.Context(), create(t, service, draft(free("1"))).ID, normal(1), 1)

		assertFields(t, err, field("customer.address.country", apperr.FieldRequired))
	})

	t.Run("an outdated version", func(t *testing.T) {
		service := ready(t, db)
		created := create(t, service, draft(free("1")))

		_, err := service.Issue(t.Context(), created.ID, normal(1), 2)

		require.ErrorIs(t, err, apperr.ErrOutdated)
	})

	t.Run("an issued invoice", func(t *testing.T) {
		service := ready(t, db)
		created := create(t, service, draft(free("1")))
		issue(t, service, created.ID, 1)

		_, err := service.Issue(t.Context(), created.ID, normal(2), 2)

		require.ErrorIs(t, err, apperr.ErrInvoiceNotDraft)
	})

	t.Run("an unknown invoice", func(t *testing.T) {
		_, err := ready(t, db).Issue(t.Context(), unknownID, normal(1), 1)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := newService(closed).Issue(t.Context(), 1, normal(1), 1)

		require.Error(t, err)
	})

	t.Run("later changes leave it unchanged", func(t *testing.T) {
		service := ready(t, db)
		companies := company.NewService(db, storage.New(testserver.NewBucket(t)))
		require.NoError(t, companies.SaveLogo(t.Context(), "image/png", logo(t, 1)))
		widget := addProduct(t, db)
		issued := issue(t, service, create(t, service, draft(selling(widget, "1"))).ID, 1)

		changed := buyer()
		changed.Name, changed.Address.City = "Zeta Example", "Milano"
		_, err := customers(db).Update(t.Context(), 1, changed, 2)
		require.NoError(t, err)
		profile := seller()
		profile.Name = "Other Seller"
		require.NoError(t, companies.Update(t.Context(), profile, 1))
		require.NoError(t, companies.SaveLogo(t.Context(), "image/png", logo(t, 2)))
		execute(t, db, "UPDATE products SET code = 'W-2'")
		execute(t, db, "UPDATE vat_rates SET percentage = 1000 WHERE id = 1")
		archiveAll(t, db, widget)

		found, err := service.Get(t.Context(), issued.ID)
		require.NoError(t, err)
		asked := filter()
		asked.Search, asked.Sort = "acme", invoice.SortCustomer
		page, err := service.List(t.Context(), asked)

		require.NoError(t, err)
		assert.Equal(t, issued, found)
		assert.NotEmpty(t, found.Company.LogoVersion)
		assert.Equal(t, productCode, found.Lines[0].ProductCode)
		require.Len(t, page.Items, 1)
		assert.Equal(t, "Acme Example", page.Items[0].CustomerName)
	})

	t.Run("stores the logo type with the document", func(t *testing.T) {
		service := ready(t, db)
		require.NoError(t, company.NewService(db, storage.New(testserver.NewBucket(t))).SaveLogo(t.Context(), "image/png", logo(t, 1)))
		issue(t, service, create(t, service, draft(free("1"))).ID, 1)

		var mediaType string
		require.NoError(t, db.GetContext(t.Context(), &mediaType, "SELECT document->>'logo_media_type' FROM invoices"))

		assert.Equal(t, "image/png", mediaType)
	})
}

func TestIssuedIsFinal(t *testing.T) {
	db := testdb.New(t)

	t.Run("no update", func(t *testing.T) {
		service := ready(t, db)
		created := create(t, service, draft(free("1")))
		issue(t, service, created.ID, 1)

		_, err := service.Update(t.Context(), created.ID, draft(free("2")), 2)

		require.ErrorIs(t, err, apperr.ErrInvoiceNotDraft)
	})

	t.Run("no delete, also once cancelled", func(t *testing.T) {
		service := ready(t, db)
		created := create(t, service, draft(free("1")))
		issue(t, service, created.ID, 1)

		require.ErrorIs(t, service.Delete(t.Context(), created.ID), apperr.ErrInvoiceNotDraft)
		cancel(t, service, created.ID)
		require.ErrorIs(t, service.Delete(t.Context(), created.ID), apperr.ErrInvoiceNotDraft)
	})
}

const (
	refusedInvoice = "issued invoices cannot be changed or deleted"
	refusedLine    = "lines of issued invoices cannot be changed"
)

func issuedFromOrder(t *testing.T, db *sqlx.DB) *invoice.Service {
	t.Helper()
	service := ready(t, db)
	source := place(t, db, ordered("5"))
	issue(t, service, create(t, service, from(source, linked(source.Lines[0], "5"))).ID, 1)
	return service
}

func assertRefused(t *testing.T, db *sqlx.DB, statement, message string) {
	t.Helper()
	_, err := db.ExecContext(t.Context(), statement)
	require.ErrorContains(t, err, message)
}

func TestDatabaseKeepsIssuedFinal(t *testing.T) {
	db := testdb.New(t)

	t.Run("no delete", func(t *testing.T) {
		issuedFromOrder(t, db)

		assertRefused(t, db, "DELETE FROM invoices", refusedInvoice)
	})

	t.Run("no change of a value", func(t *testing.T) {
		issuedFromOrder(t, db)

		assertRefused(t, db, "UPDATE invoices SET notes = 'x'", refusedInvoice)
	})

	t.Run("no change of the number", func(t *testing.T) {
		issuedFromOrder(t, db)

		assertRefused(t, db, "UPDATE invoices SET number = 2", refusedInvoice)
	})

	t.Run("no change of the document", func(t *testing.T) {
		issuedFromOrder(t, db)

		assertRefused(t, db, "UPDATE invoices SET document = '{}'", refusedInvoice)
	})

	t.Run("no way back to a draft", func(t *testing.T) {
		issuedFromOrder(t, db)

		assertRefused(t, db,
			"UPDATE invoices SET number = NULL, year = NULL, issued_at = NULL, document = NULL", refusedInvoice)
	})

	t.Run("no other change with the cancellation", func(t *testing.T) {
		issuedFromOrder(t, db)

		assertRefused(t, db, "UPDATE invoices SET cancelled_at = now(), notes = 'x'", refusedInvoice)
	})

	t.Run("no lines added", func(t *testing.T) {
		issuedFromOrder(t, db)

		assertRefused(t, db, `INSERT INTO invoice_lines
			(invoice_id, position, description, quantity, net_unit_price, vat_rate_id)
			SELECT id, 9, 'x', 1, 1, 1 FROM invoices`, refusedLine)
	})

	t.Run("no lines removed", func(t *testing.T) {
		issuedFromOrder(t, db)

		assertRefused(t, db, "DELETE FROM invoice_lines", refusedLine)
	})

	t.Run("no lines changed", func(t *testing.T) {
		issuedFromOrder(t, db)

		assertRefused(t, db, "UPDATE invoice_lines SET quantity = 1", refusedLine)
	})

	t.Run("no lines moved in from a draft", func(t *testing.T) {
		service := issuedFromOrder(t, db)
		create(t, service, draft(free("1")))

		assertRefused(t, db, `UPDATE invoice_lines SET invoice_id = (SELECT id FROM invoices WHERE issued_at IS NOT NULL)
			WHERE order_line_id IS NULL`, refusedLine)
	})

	t.Run("no unlinking while the order line exists", func(t *testing.T) {
		issuedFromOrder(t, db)

		assertRefused(t, db, "UPDATE invoice_lines SET order_line_id = NULL", refusedLine)
	})

	t.Run("one cancellation", func(t *testing.T) {
		issuedFromOrder(t, db)

		execute(t, db, `UPDATE invoices SET cancelled_at = now(), cancel_reason = 'x',
			version = version + 1, updated_at = now()`)

		assertRefused(t, db, "UPDATE invoices SET cancelled_at = now()", refusedInvoice)
		assertRefused(t, db, "UPDATE invoices SET cancelled_at = NULL", refusedInvoice)
		assertRefused(t, db, "UPDATE invoices SET cancel_reason = 'y'", refusedInvoice)
		assertRefused(t, db, "DELETE FROM invoices", refusedInvoice)
		assertRefused(t, db, "DELETE FROM invoice_lines", refusedLine)
	})

	t.Run("an order line removed unlinks the line", func(t *testing.T) {
		issuedFromOrder(t, db)

		execute(t, db, "DELETE FROM order_lines")

		var linkedLines int
		require.NoError(t, db.GetContext(t.Context(), &linkedLines, "SELECT count(order_line_id) FROM invoice_lines"))
		assert.Zero(t, linkedLines)
	})

	t.Run("a draft stays free", func(t *testing.T) {
		service := ready(t, db)
		create(t, service, draft(free("1")))

		execute(t, db, "UPDATE invoice_lines SET quantity = 2000")
		execute(t, db, "DELETE FROM invoice_lines")
		execute(t, db, "DELETE FROM invoices")
	})
}

func TestCancel(t *testing.T) {
	db := testdb.New(t)

	t.Run("gives back the stock and the order quantities", func(t *testing.T) {
		service := ready(t, db)
		stocked := addStocked(t, db, "10")
		line := ordered("4")
		line.ProductID = &stocked
		source := place(t, db, line)
		created := create(t, service, from(source, linked(source.Lines[0], "4")))
		issue(t, service, created.ID, 1)
		invoiced := reread(t, db, source.ID)

		cancelled, err := service.Cancel(t.Context(), created.ID, "  wrong amounts  ", 2)

		require.NoError(t, err)
		page, err := stocks(db).Movements(t.Context(), stocked, httpapi.Paging{Page: 1, PageSize: pageSize})
		require.NoError(t, err)
		assert.Equal(t, order.StatusInvoiced, invoiced.Status)
		assert.Equal(t, order.StatusOpen, reread(t, db, source.ID).Status)
		assert.Equal(t, "4", reread(t, db, source.ID).Lines[0].RemainingQuantity.String())
		assert.Equal(t, invoice.StatusCancelled, cancelled.Status)
		assert.Equal(t, "wrong amounts", cancelled.CancelReason)
		assert.Equal(t, int64(1), *cancelled.Number)
		assert.Equal(t, int64(3), cancelled.Version)
		assert.WithinDuration(t, time.Now(), *cancelled.CancelledAt, time.Minute)
		assert.Equal(t, "10", level(t, db, stocked).OnHand.String())
		assert.Equal(t, stock.KindSaleCancelled, page.Items[0].Kind)
		assert.Equal(t, "4", page.Items[0].Quantity.String())
		assert.Equal(t, today, page.Items[0].Date)
		assert.Equal(t, &created.ID, page.Items[0].InvoiceID)
		create(t, service, from(source, linked(source.Lines[0], "4")))
	})

	t.Run("reverses the movements, not the lines", func(t *testing.T) {
		service := ready(t, db)
		stocked := addStocked(t, db, "10")
		created := create(t, service, draft(selling(stocked, "3")))
		issue(t, service, created.ID, 1)
		execute(t, db, "ALTER TABLE invoice_lines DISABLE TRIGGER issued_invoice_lines_are_final")
		execute(t, db, "UPDATE invoice_lines SET quantity = 9000")
		execute(t, db, "ALTER TABLE invoice_lines ENABLE TRIGGER issued_invoice_lines_are_final")

		cancel(t, service, created.ID)

		assert.Equal(t, "10", level(t, db, stocked).OnHand.String())
	})

	t.Run("is never refused because of stock", func(t *testing.T) {
		service := ready(t, db)
		stocked := addStocked(t, db, "1")
		created := create(t, service, draft(selling(stocked, "5")))
		issue(t, service, created.ID, 1)
		execute(t, db, forbidNegative)

		cancel(t, service, created.ID)

		assert.Equal(t, "1", level(t, db, stocked).OnHand.String())
	})

	t.Run("a number is never used again", func(t *testing.T) {
		service := ready(t, db)
		created := create(t, service, draft(free("1")))
		issue(t, service, created.ID, 1)
		cancel(t, service, created.ID)
		another := create(t, service, draft(free("1")))

		_, err := service.Issue(t.Context(), another.ID, normal(1), 1)
		next, nextErr := service.GetNumbering(t.Context(), normalNumbering)

		assertFields(t, err, field("body.number", apperr.FieldAlreadyUsed))
		require.NoError(t, nextErr)
		assert.Equal(t, int64(2), next.NextNumber)
	})

	t.Run("two at the same time", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := ready(t, db)
		stocked := addStocked(t, db, "10")
		created := create(t, service, draft(selling(stocked, "3")))
		issue(t, service, created.ID, 1)
		call := func() error { _, err := service.Cancel(t.Context(), created.ID, "twice", 2); return err }

		failures := together(call, call)

		require.NoError(t, failures[1])
		require.ErrorIs(t, failures[0], apperr.ErrOutdated)
		assert.Equal(t, "10", level(t, db, stocked).OnHand.String())
	})

	t.Run("the order can be cancelled afterwards", func(t *testing.T) {
		service := ready(t, db)
		source := place(t, db, ordered("5"))
		created := create(t, service, from(source, linked(source.Lines[0], "5")))
		issue(t, service, created.ID, 1)
		cancel(t, service, created.ID)

		cancelled, err := order.NewService(db).Cancel(t.Context(), source.ID)

		require.NoError(t, err)
		assert.Equal(t, order.StatusCancelled, cancelled.Status)
	})

	t.Run("an order line can be removed afterwards", func(t *testing.T) {
		service := ready(t, db)
		source := place(t, db, ordered("5"), ordered("5"))
		created := create(t, service, from(source, linked(source.Lines[0], "5")))
		issue(t, service, created.ID, 1)
		cancelled := cancel(t, service, created.ID)
		kept := ordered("5")
		kept.ID = &source.Lines[1].ID

		saved, err := order.NewService(db).Update(t.Context(), source.ID, orderDraft(kept), 1)

		require.NoError(t, err)
		found, err := service.Get(t.Context(), created.ID)
		require.NoError(t, err)
		assert.Len(t, saved.Lines, 1)
		assert.Equal(t, cancelled, found)
		var linkedLines int
		require.NoError(t, db.GetContext(t.Context(), &linkedLines,
			"SELECT count(order_line_id) FROM invoice_lines"))
		assert.Zero(t, linkedLines)
	})

	t.Run("a draft", func(t *testing.T) {
		service := ready(t, db)
		created := create(t, service, draft(free("1")))

		_, err := service.Cancel(t.Context(), created.ID, "no", 1)

		require.ErrorIs(t, err, apperr.ErrInvoiceNotIssued)
	})

	t.Run("a blank reason", func(t *testing.T) {
		service := ready(t, db)
		created := create(t, service, draft(free("1")))
		issued := issue(t, service, created.ID, 1)

		_, err := service.Cancel(t.Context(), created.ID, "   ", 2)

		assertFields(t, err, field("body.reason", apperr.FieldRequired))
		found, err := service.Get(t.Context(), created.ID)
		require.NoError(t, err)
		assert.Equal(t, issued, found)
	})

	t.Run("an outdated version", func(t *testing.T) {
		service := ready(t, db)
		created := create(t, service, draft(free("1")))
		issue(t, service, created.ID, 1)

		_, err := service.Cancel(t.Context(), created.ID, "no", 1)

		require.ErrorIs(t, err, apperr.ErrOutdated)
	})

	t.Run("an unknown invoice", func(t *testing.T) {
		_, err := ready(t, db).Cancel(t.Context(), unknownID, "no", 1)

		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := newService(closed).Cancel(t.Context(), 1, "no", 1)

		require.Error(t, err)
	})
}
