package customer

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/check"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/paymentterm"
	"github.com/Orfeo42/NoFreeLunch/internal/postgres"
)

const (
	vatNumberIndex    = "customers_active_vat_number"
	vatNumberLocation = "body.vat_number"
)

const (
	selectAny       = "SELECT EXISTS (SELECT 1 FROM customers)"
	customerColumns = `id, kind, name, vat_number, tax_code,
		street AS "address.street", postal_code AS "address.postal_code", city AS "address.city",
		province AS "address.province", country AS "address.country",
		email, phone, notes, payment_term_id, archived_at IS NOT NULL AS archived, version`
	selectCustomer = "SELECT " + customerColumns + " FROM customers WHERE id = :id"
	insertCustomer = `INSERT INTO customers (kind, name, vat_number, tax_code, street, postal_code, city, province,
			country, email, phone, notes, payment_term_id)
		VALUES (:kind, :name, :vat_number, :tax_code, :address.street, :address.postal_code, :address.city,
			:address.province, :address.country, :email, :phone, :notes, :payment_term_id)
		RETURNING ` + customerColumns
	updateCustomer = `UPDATE customers SET kind = :kind, name = :name, vat_number = :vat_number,
			tax_code = :tax_code, street = :address.street, postal_code = :address.postal_code, city = :address.city,
			province = :address.province, country = :address.country, email = :email, phone = :phone,
			notes = :notes, payment_term_id = :payment_term_id, version = version + 1, updated_at = now()
		WHERE id = :id AND version = :version
		RETURNING ` + customerColumns
	archiveCustomer = `UPDATE customers SET archived_at = now(), version = version + 1, updated_at = now()
		WHERE id = :id AND archived_at IS NULL
		RETURNING ` + customerColumns
	restoreCustomer = `UPDATE customers SET archived_at = NULL, version = version + 1, updated_at = now()
		WHERE id = :id AND archived_at IS NOT NULL
		RETURNING ` + customerColumns
	lockArchived    = `SELECT archived_at IS NOT NULL FROM customers WHERE id = :id FOR SHARE`
	lockStored      = `SELECT payment_term_id, version FROM customers WHERE id = :id FOR NO KEY UPDATE`
	selectDuplicate = `SELECT EXISTS (SELECT 1 FROM customers
			WHERE vat_identity(country, vat_number) = vat_identity(:address.country, :vat_number)
				AND archived_at IS NULL AND id <> :id)
		AND NOT EXISTS (SELECT 1 FROM customers WHERE id = :id AND archived_at IS NOT NULL)`
	listedCustomers = ` FROM customers
		WHERE (:status = 'all' OR (archived_at IS NOT NULL) = (:status = 'archived'))
			AND contains_all_words(concat_ws(' ', name, vat_number, tax_code, email, city,
				CASE WHEN :search ~ '[0-9]' THEN vat_identity(country, vat_number) END), :search)`
	countCustomers  = "SELECT count(*)" + listedCustomers
	selectCustomers = "SELECT " + customerColumns + listedCustomers + `
		ORDER BY
			CASE WHEN :sort = 'city' AND :direction = 'asc' THEN city END COLLATE italian ASC,
			CASE WHEN :sort = 'city' AND :direction = 'desc' THEN city END COLLATE italian DESC,
			CASE WHEN :sort = 'name' AND :direction = 'desc' THEN name END COLLATE italian DESC,
			name COLLATE italian ASC,
			id ASC
		LIMIT :limit OFFSET :offset`
)

type Kind string

const (
	KindBusiness Kind = "business"
	KindPerson   Kind = "person"
)

type Sort string

const (
	SortName Sort = "name"
	SortCity Sort = "city"
)

type Details struct {
	Kind          Kind          `json:"kind" db:"kind" enum:"business,person"`
	Name          string        `json:"name" db:"name"`
	VATNumber     string        `json:"vat_number" db:"vat_number"`
	TaxCode       string        `json:"tax_code" db:"tax_code"`
	Address       check.Address `json:"address" db:"address"`
	Email         string        `json:"email" db:"email"`
	Phone         string        `json:"phone" db:"phone"`
	Notes         string        `json:"notes" db:"notes"`
	PaymentTermID *int64        `json:"payment_term_id" db:"payment_term_id"`
}

type Customer struct {
	Details

	ID       int64 `json:"id" db:"id"`
	Archived bool  `json:"archived" db:"archived"`
	Version  int64 `json:"version" db:"version"`
}

func (d Details) MissingForInvoice(prefix string) []apperr.FieldError {
	required := []check.Value{
		{Location: ".name", Text: d.Name},
		{Location: ".address.street", Text: d.Address.Street},
		{Location: ".address.city", Text: d.Address.City},
		{Location: ".address.country", Text: d.Address.Country},
	}
	if d.Address.Country == check.Italy || d.Address.Country == "" {
		location := ".vat_number"
		if d.Kind == KindPerson {
			location = ".tax_code"
		}
		required = append(required,
			check.Value{Location: ".address.postal_code", Text: d.Address.PostalCode},
			check.Value{Location: location, Text: d.VATNumber + d.TaxCode})
	}
	return check.Missing(prefix, required)
}

type Filter struct {
	Search    string
	Status    httpapi.Status
	Sort      Sort
	Direction httpapi.Direction
	Paging    httpapi.Paging
}

type Page struct {
	Items []Customer
	Total int
}

type listParameters struct {
	Search    string            `db:"search"`
	Status    httpapi.Status    `db:"status"`
	Sort      Sort              `db:"sort"`
	Direction httpapi.Direction `db:"direction"`
	Limit     int               `db:"limit"`
	Offset    int               `db:"offset"`
}

type Service struct {
	db *sqlx.DB
}

func NewService(db *sqlx.DB) *Service {
	return &Service{db: db}
}

func (s *Service) List(ctx context.Context, filter Filter) (Page, error) {
	parameters := listParameters{
		Search:    filter.Search,
		Status:    filter.Status,
		Sort:      filter.Sort,
		Direction: filter.Direction,
		Limit:     filter.Paging.Limit(),
		Offset:    filter.Paging.Offset(),
	}

	query, args, err := s.db.BindNamed(countCustomers, parameters)
	if err != nil {
		return Page{}, apperr.Wrap(err, "bind customer count")
	}
	page := Page{Items: []Customer{}}
	if err := s.db.GetContext(ctx, &page.Total, query, args...); err != nil {
		return Page{}, apperr.Wrap(err, "count customers")
	}

	query, args, err = s.db.BindNamed(selectCustomers, parameters)
	if err != nil {
		return Page{}, apperr.Wrap(err, "bind customers")
	}
	if err := s.db.SelectContext(ctx, &page.Items, query, args...); err != nil {
		return Page{}, apperr.Wrap(err, "read customers")
	}
	return page, nil
}

func (s *Service) Exists(ctx context.Context) (bool, error) {
	var found bool
	if err := s.db.GetContext(ctx, &found, selectAny); err != nil {
		return false, apperr.Wrap(err, "look up customers")
	}
	return found, nil
}

func (s *Service) Get(ctx context.Context, id int64) (Customer, error) {
	return Read(ctx, s.db, id)
}

func Read(ctx context.Context, queryer sqlx.QueryerContext, id int64) (Customer, error) {
	query, args, err := sqlx.BindNamed(sqlx.DOLLAR, selectCustomer, Customer{ID: id})
	if err != nil {
		return Customer{}, apperr.Wrap(err, "bind customer")
	}
	var found Customer
	err = sqlx.GetContext(ctx, queryer, &found, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return Customer{}, apperr.New(apperr.ErrNotFound, "no customer")
	}
	if err != nil {
		return Customer{}, apperr.Wrap(err, "read customer")
	}
	return found, nil
}

func (s *Service) Create(ctx context.Context, details Details, version int64) (Customer, error) {
	normalized, fields := normalize(details)
	if version != 0 {
		fields = append(fields, apperr.FieldError{Location: "body.version", Code: apperr.FieldInvalid})
	}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Customer{}, apperr.Wrap(err, "begin customer transaction")
	}
	customer, err := save(ctx, tx, insertCustomer, Customer{Details: normalized}, nil, fields)
	if err != nil {
		return Customer{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back customer transaction"))
	}
	if err := tx.Commit(); err != nil {
		return Customer{}, apperr.Wrap(err, "commit customer transaction")
	}
	return customer, nil
}

func (s *Service) Update(ctx context.Context, id int64, details Details, version int64) (Customer, error) {
	normalized, fields := normalize(details)
	next := Customer{ID: id, Details: normalized, Version: version}
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return Customer{}, apperr.Wrap(err, "begin customer transaction")
	}
	customer, err := update(ctx, tx, next, fields)
	if err != nil {
		return Customer{}, errors.Join(err, apperr.Wrap(tx.Rollback(), "roll back customer transaction"))
	}
	if err := tx.Commit(); err != nil {
		return Customer{}, apperr.Wrap(err, "commit customer transaction")
	}
	return customer, nil
}

func update(ctx context.Context, tx *sqlx.Tx, next Customer, fields []apperr.FieldError) (Customer, error) {
	query, args, err := tx.BindNamed(lockStored, next)
	if err != nil {
		return Customer{}, apperr.Wrap(err, "bind stored customer")
	}
	var stored Customer
	err = tx.GetContext(ctx, &stored, query, args...)
	missing := errors.Is(err, sql.ErrNoRows)
	if err != nil && !missing {
		return Customer{}, apperr.Wrap(err, "lock stored customer")
	}
	switch {
	case len(fields) > 0:
	case missing:
		return Customer{}, apperr.New(apperr.ErrNotFound, "no customer")
	case stored.Version != next.Version:
		return Customer{}, apperr.New(apperr.ErrOutdated, "customer changed since it was loaded")
	}
	return save(ctx, tx, updateCustomer, next, stored.PaymentTermID, fields)
}

func save(ctx context.Context, tx *sqlx.Tx, statement string, next Customer, keptTermID *int64,
	fields []apperr.FieldError,
) (Customer, error) {
	if next.PaymentTermID != nil {
		usable, err := paymentterm.LockUsable(ctx, tx, *next.PaymentTermID, keptTermID)
		if err != nil {
			return Customer{}, err
		}
		if !usable {
			fields = append(fields, apperr.FieldError{Location: "body.payment_term_id", Code: apperr.FieldInvalid})
		}
	}
	if len(fields) > 0 {
		return Customer{}, refusal(ctx, tx, next, fields)
	}
	customer, err := queryOne(ctx, tx, statement, next)
	if postgres.IsUniqueViolation(err, vatNumberIndex) {
		return Customer{}, apperr.NewValidation("customer VAT number taken",
			[]apperr.FieldError{{Location: vatNumberLocation, Code: apperr.FieldAlreadyUsed}})
	}
	return customer, err
}

func (s *Service) Archive(ctx context.Context, id int64) (Customer, error) {
	customer, err := queryOne(ctx, s.db, archiveCustomer, Customer{ID: id})
	if errors.Is(err, sql.ErrNoRows) {
		return s.Get(ctx, id)
	}
	return customer, err
}

func (s *Service) Restore(ctx context.Context, id int64) (Customer, error) {
	customer, err := queryOne(ctx, s.db, restoreCustomer, Customer{ID: id})
	switch {
	case postgres.IsUniqueViolation(err, vatNumberIndex):
		return Customer{}, apperr.New(apperr.ErrVATNumberInUse, "an active customer has the same VAT number")
	case errors.Is(err, sql.ErrNoRows):
		return s.Get(ctx, id)
	default:
		return customer, err
	}
}

func queryOne(ctx context.Context, queryer sqlx.QueryerContext, statement string, parameters Customer) (
	Customer, error,
) {
	query, args, err := sqlx.BindNamed(sqlx.DOLLAR, statement, parameters)
	if err != nil {
		return Customer{}, apperr.Wrap(err, "bind customer statement")
	}
	var customer Customer
	if err := sqlx.GetContext(ctx, queryer, &customer, query, args...); err != nil {
		return Customer{}, apperr.Wrap(err, "run customer statement")
	}
	return customer, nil
}

func refusal(ctx context.Context, tx *sqlx.Tx, refused Customer, fields []apperr.FieldError) error {
	vatNumberWrong := slices.ContainsFunc(fields, func(field apperr.FieldError) bool {
		return field.Location == vatNumberLocation
	})
	if refused.VATNumber != "" && !vatNumberWrong {
		query, args, err := tx.BindNamed(selectDuplicate, refused)
		if err != nil {
			return apperr.Wrap(err, "bind customer VAT number lookup")
		}
		var taken bool
		if err := tx.GetContext(ctx, &taken, query, args...); err != nil {
			return apperr.Wrap(err, "look up customer VAT number")
		}
		if taken {
			fields = append(fields, apperr.FieldError{Location: vatNumberLocation, Code: apperr.FieldAlreadyUsed})
		}
	}
	return apperr.NewValidation("invalid customer", fields)
}

func normalize(details Details) (Details, []apperr.FieldError) {
	address, fields := check.NormalizeAddress("body.address", details.Address)
	normalized := Details{
		Kind:          details.Kind,
		Name:          strings.TrimSpace(details.Name),
		Address:       address,
		Phone:         strings.TrimSpace(details.Phone),
		Notes:         strings.TrimSpace(details.Notes),
		PaymentTermID: details.PaymentTermID,
	}
	var vat, taxCode, email apperr.FieldCode
	normalized.VATNumber, vat = check.VATNumber(address.Country, details.VATNumber)
	if vat != "" && normalized.VATNumber == "" {
		normalized.VATNumber = strings.TrimSpace(details.VATNumber)
	}
	normalized.TaxCode, taxCode = check.TaxCode(address.Country, details.TaxCode)
	normalized.Email, email = check.Email(details.Email)
	fields = append(fields,
		apperr.FieldError{Location: vatNumberLocation, Code: vat},
		apperr.FieldError{Location: "body.tax_code", Code: taxCode},
		apperr.FieldError{Location: "body.email", Code: email},
	)
	return normalized, check.AddMissing(fields, normalized.MissingForInvoice("body"))
}

func LockUsable(ctx context.Context, tx *sqlx.Tx, id, keptID int64) (bool, error) {
	query, args, err := tx.BindNamed(lockArchived, Customer{ID: id})
	if err != nil {
		return false, apperr.Wrap(err, "bind customer lock")
	}
	var archived bool
	err = tx.GetContext(ctx, &archived, query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, apperr.Wrap(err, "lock customer")
	}
	return !archived || id == keptID, nil
}
