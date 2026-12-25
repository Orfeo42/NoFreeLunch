package check

import (
	"regexp"
	"strings"

	"golang.org/x/text/language"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

var (
	italianPostalCodePattern = regexp.MustCompile(`^[0-9]{5}$`)
	italianProvincePattern   = regexp.MustCompile(`^[A-Z]{2}$`)
)

type Address struct {
	Street     string `json:"street" db:"street" maxLength:"200"`
	PostalCode string `json:"postal_code" db:"postal_code" maxLength:"16"`
	City       string `json:"city" db:"city" maxLength:"100"`
	Province   string `json:"province" db:"province" maxLength:"50"`
	Country    string `json:"country" db:"country" pattern:"^[A-Z]{2}$"`
}

func NormalizeAddress(prefix string, address Address) (Address, []apperr.FieldError) {
	normalized := Address{
		Street:     strings.TrimSpace(address.Street),
		PostalCode: strings.TrimSpace(address.PostalCode),
		City:       strings.TrimSpace(address.City),
		Province:   strings.TrimSpace(address.Province),
		Country:    compact(address.Country),
	}
	var fields []apperr.FieldError
	switch {
	case normalized.Country == "":
		fields = append(fields, apperr.FieldError{Location: prefix + ".country", Code: apperr.FieldRequired})
	case !isCountry(normalized.Country):
		fields = append(fields, apperr.FieldError{Location: prefix + ".country", Code: apperr.FieldInvalid})
	}
	if normalized.Country != italy {
		return normalized, fields
	}
	normalized.PostalCode = compact(normalized.PostalCode)
	normalized.Province = compact(normalized.Province)
	if normalized.PostalCode != "" && !italianPostalCodePattern.MatchString(normalized.PostalCode) {
		fields = append(fields, apperr.FieldError{Location: prefix + ".postal_code", Code: apperr.FieldInvalid})
	}
	if normalized.Province != "" && !italianProvincePattern.MatchString(normalized.Province) {
		fields = append(fields, apperr.FieldError{Location: prefix + ".province", Code: apperr.FieldInvalid})
	}
	return normalized, fields
}

func isCountry(code string) bool {
	switch code {
	case "AN", "CS", "NT", "SU", "YU":
		return false
	}
	region, err := language.ParseRegion(code)
	return err == nil && region.String() == code && region.Canonicalize() == region &&
		region.IsCountry() && !region.IsPrivateUse() && region.M49() != 0
}
