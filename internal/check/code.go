package check

import (
	"regexp"
	"strings"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

const (
	italy = "IT"

	decimalBase = 10
	alphabet    = 26
)

const (
	omocodiaDigits = "LMNPQRSTUV0123456789"
	dayStart       = 9
	dayEnd         = 11
	lastDay        = 31
	femaleOffset   = 40

	domesticIBANLength = 27
	ibanHeader         = 4
	ibanModulus        = 97
	letterBase         = 100
	lowestCheckDigits  = "02"
	highestCheckDigits = "98"
)

var (
	italianNumberPattern = regexp.MustCompile(`^[0-9]{11}$`)
	foreignVATPattern    = regexp.MustCompile(`^[A-Z0-9]{2,15}$`)
	personalCodePattern  = regexp.MustCompile(
		`^[A-Z]{6}[0-9LMNPQRSTUV]{2}[ABCDEHLMPRST][0-9LMNPQRSTUV]{2}[A-Z][0-9LMNPQRSTUV]{3}[A-Z]$`)
	foreignTaxCodePattern = regexp.MustCompile(`^[A-Z0-9./-]{1,20}$`)
	ibanPattern           = regexp.MustCompile(`^[A-Z]{2}[0-9]{2}[A-Z0-9]{11,30}$`)
	domesticIBANPrefix    = regexp.MustCompile(`^(IT|SM)`)
)

func VATNumber(country, text string) (string, apperr.FieldCode) {
	value := compact(text)
	if value == "" {
		return "", ""
	}
	if country != italy {
		if !foreignVATPattern.MatchString(value) {
			return value, apperr.FieldInvalid
		}
		return value, ""
	}
	value = strings.TrimPrefix(value, italy)
	return value, italianNumber(value)
}

func TaxCode(country, text string) (string, apperr.FieldCode) {
	value := compact(text)
	switch {
	case value == "":
		return "", ""
	case country != italy:
		if !foreignTaxCodePattern.MatchString(value) {
			return value, apperr.FieldInvalid
		}
		return value, ""
	case italianNumberPattern.MatchString(value):
		return value, italianNumber(value)
	default:
		return value, personalCode(value)
	}
}

func IBAN(text string) (string, apperr.FieldCode) {
	value := compact(text)
	if value == "" {
		return "", ""
	}
	if !ibanPattern.MatchString(value) || (domesticIBANPrefix.MatchString(value) && len(value) != domesticIBANLength) {
		return value, apperr.FieldInvalid
	}
	remainder := 0
	for _, character := range value[ibanHeader:] + value[:ibanHeader] {
		if character >= 'A' {
			remainder = (remainder*letterBase + int(character-'A') + decimalBase) % ibanModulus
		} else {
			remainder = (remainder*decimalBase + int(character-'0')) % ibanModulus
		}
	}
	digits := value[2:ibanHeader]
	if remainder != 1 || digits < lowestCheckDigits || digits > highestCheckDigits {
		return value, apperr.FieldWrongCheckDigit
	}
	return value, ""
}

func compact(text string) string {
	return strings.Join(strings.Fields(strings.ToUpper(text)), "")
}

func italianNumber(value string) apperr.FieldCode {
	if !italianNumberPattern.MatchString(value) || strings.Trim(value, "0") == "" {
		return apperr.FieldInvalid
	}
	sum := 0
	last := len(value) - 1
	for index, character := range value[:last] {
		digit := int(character - '0')
		if index%2 == 1 {
			digit *= 2
			digit = digit/decimalBase + digit%decimalBase
		}
		sum += digit
	}
	if (decimalBase-sum%decimalBase)%decimalBase != int(value[last]-'0') {
		return apperr.FieldWrongCheckDigit
	}
	return ""
}

func personalCode(value string) apperr.FieldCode {
	if !personalCodePattern.MatchString(value) {
		return apperr.FieldInvalid
	}
	day := 0
	for _, character := range value[dayStart:dayEnd] {
		day = day*decimalBase + strings.IndexRune(omocodiaDigits, character)%decimalBase
	}
	if day > femaleOffset {
		day -= femaleOffset
	}
	if day < 1 || day > lastDay {
		return apperr.FieldInvalid
	}
	oddValues := [alphabet]int{
		1, 0, 5, 7, 9, 13, 15, 17, 19, 21, 2, 4, 18, 20, 11, 3, 6, 8, 12, 14, 16, 10, 22, 25, 24, 23,
	}
	sum := 0
	last := len(value) - 1
	for index, character := range value[:last] {
		rank := int(character - 'A')
		if character <= '9' {
			rank = int(character - '0')
		}
		if index%2 == 0 {
			rank = oddValues[rank]
		}
		sum += rank
	}
	if int(value[last]-'A') != sum%alphabet {
		return apperr.FieldWrongCheckDigit
	}
	return ""
}
