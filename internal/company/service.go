package company

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"slices"
	"strings"

	"github.com/jmoiron/sqlx"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/check"
	"github.com/Orfeo42/NoFreeLunch/internal/storage"
)

const (
	logoKeyPrefix = "company-logo/"
	mediaTypePNG  = "image/png"
	mediaTypeJPEG = "image/jpeg"
	maxLogoSide   = 2000
)

const (
	selectCompany = `SELECT coalesce(p.name, '') AS name,
			coalesce(p.vat_number, '') AS vat_number,
			coalesce(p.tax_code, '') AS tax_code,
			coalesce(p.street, '') AS "address.street",
			coalesce(p.postal_code, '') AS "address.postal_code",
			coalesce(p.city, '') AS "address.city",
			coalesce(p.province, '') AS "address.province",
			coalesce(p.country, 'IT') AS "address.country",
			coalesce(p.email, '') AS email,
			coalesce(p.certified_email, '') AS certified_email,
			coalesce(p.phone, '') AS phone,
			coalesce(p.website, '') AS website,
			coalesce(p.bank_name, '') AS bank_name,
			coalesce(p.iban, '') AS iban,
			coalesce(p.version, 0) AS version,
			coalesce(l.sha256, '') AS logo_version,
			coalesce(l.media_type, '') AS logo_media_type
		FROM (SELECT 1) AS single
		LEFT JOIN company_profile AS p ON true
		LEFT JOIN company_logo AS l ON true`
	insertProfile = `INSERT INTO company_profile (name, vat_number, tax_code, street, postal_code, city, province,
			country, email, certified_email, phone, website, bank_name, iban, version)
		VALUES (:name, :vat_number, :tax_code, :address.street, :address.postal_code, :address.city, :address.province,
			:address.country, :email, :certified_email, :phone, :website, :bank_name, :iban, 1)
		ON CONFLICT (id) DO NOTHING`
	updateProfile = `UPDATE company_profile SET name = :name, vat_number = :vat_number, tax_code = :tax_code,
			street = :address.street, postal_code = :address.postal_code, city = :address.city,
			province = :address.province, country = :address.country, email = :email,
			certified_email = :certified_email, phone = :phone, website = :website, bank_name = :bank_name,
			iban = :iban, version = version + 1, updated_at = now()
		WHERE version = :version`
	selectLogo = "SELECT object_key, media_type, sha256 FROM company_logo"
	upsertLogo = `INSERT INTO company_logo (object_key, media_type, sha256)
		VALUES (:object_key, :media_type, :sha256)
		ON CONFLICT (id) DO UPDATE SET object_key = excluded.object_key, media_type = excluded.media_type,
			sha256 = excluded.sha256, updated_at = now()`
	deleteLogo = "DELETE FROM company_logo"
)

type Profile struct {
	Name           string        `json:"name" db:"name"`
	VATNumber      string        `json:"vat_number" db:"vat_number"`
	TaxCode        string        `json:"tax_code" db:"tax_code"`
	Address        check.Address `json:"address" db:"address"`
	Email          string        `json:"email" db:"email"`
	CertifiedEmail string        `json:"certified_email" db:"certified_email"`
	Phone          string        `json:"phone" db:"phone"`
	Website        string        `json:"website" db:"website"`
	BankName       string        `json:"bank_name" db:"bank_name"`
	IBAN           string        `json:"iban" db:"iban"`
}

type Company struct {
	Profile

	Version       int64  `json:"version" db:"version"`
	LogoVersion   string `json:"logo_version" db:"logo_version"`
	LogoMediaType string `json:"-" db:"logo_media_type"`
}

type logoEntity struct {
	ObjectKey string `db:"object_key"`
	MediaType string `db:"media_type"`
	SHA256    string `db:"sha256"`
}

func (c Company) MissingForInvoice() []apperr.FieldError {
	profile := c.Profile
	if c.Version == 0 {
		profile.Address.Country = ""
	}
	return profile.missingFields("company")
}

func (p Profile) missingFields(prefix string) []apperr.FieldError {
	required := []struct{ location, value string }{
		{location: ".name", value: p.Name},
		{location: ".vat_number", value: p.VATNumber},
		{location: ".address.street", value: p.Address.Street},
		{location: ".address.postal_code", value: p.Address.PostalCode},
		{location: ".address.city", value: p.Address.City},
		{location: ".address.country", value: p.Address.Country},
	}
	var fields []apperr.FieldError
	for _, needed := range required {
		if needed.value == "" {
			fields = append(fields, apperr.FieldError{Location: prefix + needed.location, Code: apperr.FieldRequired})
		}
	}
	return fields
}

func (e logoEntity) etag() string {
	return `"` + e.SHA256 + `"`
}

type Logo struct {
	logoEntity

	Content []byte
}

type Service struct {
	db    *sqlx.DB
	store *storage.Store
}

func NewService(db *sqlx.DB, store *storage.Store) *Service {
	return &Service{db: db, store: store}
}

func (s *Service) Get(ctx context.Context) (Company, error) {
	return Read(ctx, s.db)
}

func Read(ctx context.Context, queryer sqlx.QueryerContext) (Company, error) {
	var company Company
	if err := sqlx.GetContext(ctx, queryer, &company, selectCompany); err != nil {
		return Company{}, apperr.Wrap(err, "read company")
	}
	return company, nil
}

func (s *Service) Update(ctx context.Context, profile Profile, version int64) error {
	normalized, fields := normalize(profile)
	if len(fields) > 0 {
		return apperr.NewValidation("invalid company profile", fields)
	}
	statement := updateProfile
	if version == 0 {
		statement = insertProfile
	}
	result, err := s.db.NamedExecContext(ctx, statement, Company{Profile: normalized, Version: version})
	if err != nil {
		return apperr.Wrap(err, "store company profile")
	}
	stored, err := result.RowsAffected()
	if err != nil {
		return apperr.Wrap(err, "count stored company profiles")
	}
	if stored == 0 {
		return apperr.New(apperr.ErrOutdated, "company profile changed since it was loaded")
	}
	return nil
}

func (s *Service) Logo(ctx context.Context) (Logo, error) {
	entity, err := s.logoEntity(ctx)
	if err != nil {
		return Logo{}, err
	}
	content, err := s.store.Get(ctx, entity.ObjectKey)
	if err != nil {
		return Logo{}, apperr.Wrap(err, "load company logo")
	}
	return Logo{logoEntity: entity, Content: content}, nil
}

func (s *Service) logoEntity(ctx context.Context) (logoEntity, error) {
	var entity logoEntity
	err := s.db.GetContext(ctx, &entity, selectLogo)
	if errors.Is(err, sql.ErrNoRows) {
		return logoEntity{}, apperr.New(apperr.ErrNotFound, "no company logo")
	}
	if err != nil {
		return logoEntity{}, apperr.Wrap(err, "read company logo")
	}
	return entity, nil
}

func (s *Service) SaveLogo(ctx context.Context, mediaType string, content []byte) error {
	if err := checkLogo(mediaType, content); err != nil {
		return err
	}
	sum := sha256.Sum256(content)
	checksum := hex.EncodeToString(sum[:])
	logo := logoEntity{ObjectKey: logoKeyPrefix + checksum, MediaType: mediaType, SHA256: checksum}
	if err := s.store.Put(ctx, logo.ObjectKey, mediaType, content); err != nil {
		return apperr.Wrap(err, "upload company logo")
	}
	if _, err := s.db.NamedExecContext(ctx, upsertLogo, logo); err != nil {
		return apperr.Wrap(err, "store company logo")
	}
	return nil
}

func (s *Service) DeleteLogo(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, deleteLogo); err != nil {
		return apperr.Wrap(err, "delete company logo")
	}
	return nil
}

func checkLogo(mediaType string, content []byte) error {
	if mediaType != mediaTypePNG && mediaType != mediaTypeJPEG {
		return apperr.New(apperr.ErrUnsupportedMediaType, "logo type not accepted")
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil {
		return apperr.Wrap(errors.Join(apperr.ErrUnsupportedMediaType, err), "read logo header")
	}
	if "image/"+format != mediaType || config.Width < 1 || config.Height < 1 {
		return apperr.New(apperr.ErrUnsupportedMediaType, "logo content does not match its type")
	}
	if config.Width > maxLogoSide || config.Height > maxLogoSide {
		return apperr.New(apperr.ErrPayloadTooLarge, "logo has too many pixels")
	}
	return nil
}

func normalize(profile Profile) (Profile, []apperr.FieldError) {
	address, fields := check.NormalizeAddress("body.address", profile.Address)
	normalized := Profile{
		Name:     strings.TrimSpace(profile.Name),
		Address:  address,
		Phone:    strings.TrimSpace(profile.Phone),
		BankName: strings.TrimSpace(profile.BankName),
	}
	var vat, taxCode, email, certified, website, iban apperr.FieldCode
	normalized.VATNumber, vat = check.VATNumber(address.Country, profile.VATNumber)
	normalized.TaxCode, taxCode = check.TaxCode(address.Country, profile.TaxCode)
	normalized.Email, email = check.Email(profile.Email)
	normalized.CertifiedEmail, certified = check.Email(profile.CertifiedEmail)
	normalized.IBAN, iban = check.IBAN(profile.IBAN)
	normalized.Website, website = check.Website(profile.Website)
	fields = append(fields,
		apperr.FieldError{Location: "body.vat_number", Code: vat},
		apperr.FieldError{Location: "body.tax_code", Code: taxCode},
		apperr.FieldError{Location: "body.email", Code: email},
		apperr.FieldError{Location: "body.certified_email", Code: certified},
		apperr.FieldError{Location: "body.website", Code: website},
		apperr.FieldError{Location: "body.iban", Code: iban},
	)
	fields = slices.DeleteFunc(fields, func(field apperr.FieldError) bool { return field.Code == "" })
	for _, missing := range normalized.missingFields("body") {
		if !slices.ContainsFunc(fields, func(field apperr.FieldError) bool { return field.Location == missing.Location }) {
			fields = append(fields, missing)
		}
	}
	return normalized, fields
}
