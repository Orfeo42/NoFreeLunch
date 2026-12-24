package customer

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/check"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
)

const (
	codeUniqueViolation = "23505"
	vatNumberIndex      = "customers_active_vat_number"
	vatNumberLocation   = "body.vat_number"
)

const (
	customerColumns = `id, kind, name, vat_number, tax_code,
		street AS "address.street", postal_code AS "address.postal_code", city AS "address.city",
		province AS "address.province", country AS "address.country",
		email, phone, notes, payment_terms_days, archived_at IS NOT NULL AS archived, version`
	selectCustomer = "SELECT " + customerColumns + " FROM customers WHERE id = :id"
	insertCustomer = `INSERT INTO customers (kind, name, vat_number, tax_code, street, postal_code, city, province,
			country, email, phone, notes, payment_terms_days)
		VALUES (:kind, :name, :vat_number, :tax_code, :address.street, :address.postal_code, :address.city,
			:address.province, :address.country, :email, :phone, :notes, :payment_terms_days)
		RETURNING ` + customerColumns
	updateCustomer = `UPDATE customers SET kind = :kind, name = :name, vat_number = :vat_number,
			tax_code = :tax_code, street = :address.street, postal_code = :address.postal_code, city = :address.city,
			province = :address.province, country = :address.country, email = :email, phone = :phone,
			notes = :notes, payment_terms_days = :payment_terms_days, version = version + 1, updated_at = now()
		WHERE id = :id AND version = :version
		RETURNING ` + customerColumns
	archiveCustomer = `UPDATE customers SET archived_at = now(), version = version + 1, updated_at = now()
		WHERE id = :id AND archived_at IS NULL
		RETURNING ` + customerColumns
	restoreCustomer = `UPDATE customers SET archived_at = NULL, version = version + 1, updated_at = now()
		WHERE id = :id AND archived_at IS NOT NULL
		RETURNING ` + customerColumns
	selectDuplicate = `SELECT EXISTS (SELECT 1 FROM customers
			WHERE country = :address.country AND vat_number = :vat_number AND archived_at IS NULL AND id <> :id)
		AND NOT EXISTS (SELECT 1 FROM customers WHERE id = :id AND archived_at IS NOT NULL)`
	listedCustomers = ` FROM customers
		WHERE (:status = 'all' OR (archived_at IS NOT NULL) = (:status = 'archived'))
			AND NOT EXISTS (SELECT 1 FROM unnest(CAST(:words AS text[])) AS word
				WHERE strpos(lower(unaccent(concat_ws(' ', name, vat_number, tax_code, email, city))),
					lower(unaccent(word))) = 0)`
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
	Kind             Kind          `json:"kind" db:"kind" enum:"business,person"`
	Name             string        `json:"name" db:"name"`
	VATNumber        string        `json:"vat_number" db:"vat_number"`
	TaxCode          string        `json:"tax_code" db:"tax_code"`
	Address          check.Address `json:"address" db:"address"`
	Email            string        `json:"email" db:"email"`
	Phone            string        `json:"phone" db:"phone"`
	Notes            string        `json:"notes" db:"notes"`
	PaymentTermsDays *int          `json:"payment_terms_days" db:"payment_terms_days"`
}

type Customer struct {
	Details

	ID       int64 `json:"id" db:"id"`
	Archived bool  `json:"archived" db:"archived"`
	Version  int64 `json:"version" db:"version"`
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
	Words     []string          `db:"words"`
	Status    httpapi.Status    `db:"status"`
	Sort      Sort              `db:"sort"`
	Direction httpapi.Direction `db:"direction"`
	Limit     int               `db:"limit"`
	Offset    int               `db:"offset"`
}

type DefaultPaymentTerms interface {
	PaymentTermsDays(ctx context.Context) (int, error)
}

type Service struct {
	db       *sqlx.DB
	defaults DefaultPaymentTerms
}

func NewService(db *sqlx.DB, defaults DefaultPaymentTerms) *Service {
	return &Service{db: db, defaults: defaults}
}

func (s *Service) List(ctx context.Context, filter Filter) (Page, error) {
	parameters := listParameters{
		Words:     strings.Fields(filter.Search),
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

func (s *Service) Get(ctx context.Context, id int64) (Customer, error) {
	customer, err := s.queryOne(ctx, selectCustomer, Customer{ID: id})
	if errors.Is(err, sql.ErrNoRows) {
		return Customer{}, apperr.New(apperr.ErrNotFound, "no customer")
	}
	return customer, err
}

func (s *Service) Create(ctx context.Context, details Details, version int64) (Customer, error) {
	normalized, fields := normalize(details)
	if version != 0 {
		fields = append(fields, apperr.FieldError{Location: "body.version", Code: apperr.FieldInvalid})
	}
	if len(fields) > 0 {
		return Customer{}, s.refusal(ctx, Customer{Details: normalized}, fields)
	}
	customer, err := s.queryOne(ctx, insertCustomer, Customer{Details: normalized})
	if isVATNumberTaken(err) {
		return Customer{}, apperr.NewValidation("customer VAT number taken",
			[]apperr.FieldError{{Location: vatNumberLocation, Code: apperr.FieldAlreadyUsed}})
	}
	return customer, err
}

func (s *Service) Update(ctx context.Context, id int64, details Details, version int64) (Customer, error) {
	normalized, fields := normalize(details)
	next := Customer{ID: id, Details: normalized, Version: version}
	if len(fields) > 0 {
		return Customer{}, s.refusal(ctx, next, fields)
	}
	customer, err := s.queryOne(ctx, updateCustomer, next)
	switch {
	case isVATNumberTaken(err):
		return Customer{}, apperr.NewValidation("customer VAT number taken",
			[]apperr.FieldError{{Location: vatNumberLocation, Code: apperr.FieldAlreadyUsed}})
	case errors.Is(err, sql.ErrNoRows):
		if _, err := s.Get(ctx, id); err != nil {
			return Customer{}, err
		}
		return Customer{}, apperr.New(apperr.ErrOutdated, "customer changed since it was loaded")
	default:
		return customer, err
	}
}

func (s *Service) Archive(ctx context.Context, id int64) (Customer, error) {
	customer, err := s.queryOne(ctx, archiveCustomer, Customer{ID: id})
	if errors.Is(err, sql.ErrNoRows) {
		return s.Get(ctx, id)
	}
	return customer, err
}

func (s *Service) Restore(ctx context.Context, id int64) (Customer, error) {
	customer, err := s.queryOne(ctx, restoreCustomer, Customer{ID: id})
	switch {
	case isVATNumberTaken(err):
		return Customer{}, apperr.New(apperr.ErrVATNumberInUse, "an active customer has the same VAT number")
	case errors.Is(err, sql.ErrNoRows):
		return s.Get(ctx, id)
	default:
		return customer, err
	}
}

func (s *Service) PaymentTermsDays(ctx context.Context, id int64) (int, error) {
	customer, err := s.Get(ctx, id)
	if err != nil {
		return 0, err
	}
	if customer.PaymentTermsDays != nil {
		return *customer.PaymentTermsDays, nil
	}
	days, err := s.defaults.PaymentTermsDays(ctx)
	if err != nil {
		return 0, apperr.Wrap(err, "read default payment terms")
	}
	return days, nil
}

func (s *Service) queryOne(ctx context.Context, statement string, parameters Customer) (Customer, error) {
	query, args, err := s.db.BindNamed(statement, parameters)
	if err != nil {
		return Customer{}, apperr.Wrap(err, "bind customer statement")
	}
	var customer Customer
	if err := s.db.GetContext(ctx, &customer, query, args...); err != nil {
		return Customer{}, apperr.Wrap(err, "run customer statement")
	}
	return customer, nil
}

func (s *Service) refusal(ctx context.Context, refused Customer, fields []apperr.FieldError) error {
	vatNumberWrong := slices.ContainsFunc(fields, func(field apperr.FieldError) bool {
		return field.Location == vatNumberLocation
	})
	if refused.VATNumber != "" && !vatNumberWrong {
		query, args, err := s.db.BindNamed(selectDuplicate, refused)
		if err != nil {
			return apperr.Wrap(err, "bind customer VAT number lookup")
		}
		var taken bool
		if err := s.db.GetContext(ctx, &taken, query, args...); err != nil {
			return apperr.Wrap(err, "look up customer VAT number")
		}
		if taken {
			fields = append(fields, apperr.FieldError{Location: vatNumberLocation, Code: apperr.FieldAlreadyUsed})
		}
	}
	return apperr.NewValidation("invalid customer", fields)
}

func isVATNumberTaken(err error) bool {
	violation, ok := errors.AsType[*pgconn.PgError](err)
	return ok && violation.Code == codeUniqueViolation && violation.ConstraintName == vatNumberIndex
}

func normalize(details Details) (Details, []apperr.FieldError) {
	address, fields := check.NormalizeAddress("body.address", details.Address)
	normalized := Details{
		Kind:             details.Kind,
		Name:             strings.TrimSpace(details.Name),
		Address:          address,
		Phone:            strings.TrimSpace(details.Phone),
		Notes:            strings.TrimSpace(details.Notes),
		PaymentTermsDays: details.PaymentTermsDays,
	}
	var name, vat, taxCode, email apperr.FieldCode
	if normalized.Name == "" {
		name = apperr.FieldRequired
	}
	normalized.VATNumber, vat = check.VATNumber(address.Country, details.VATNumber)
	normalized.TaxCode, taxCode = check.TaxCode(address.Country, details.TaxCode)
	normalized.Email, email = check.Email(details.Email)
	fields = append(fields,
		apperr.FieldError{Location: "body.name", Code: name},
		apperr.FieldError{Location: vatNumberLocation, Code: vat},
		apperr.FieldError{Location: "body.tax_code", Code: taxCode},
		apperr.FieldError{Location: "body.email", Code: email},
	)
	return normalized, slices.DeleteFunc(fields, func(field apperr.FieldError) bool { return field.Code == "" })
}
