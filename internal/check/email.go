package check

import (
	"net/mail"
	"strings"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

func Email(text string) (string, apperr.FieldCode) {
	value := strings.TrimSpace(text)
	if value == "" {
		return "", ""
	}
	address, err := mail.ParseAddress(value)
	if err != nil || address.Address != value || !strings.Contains(value[strings.LastIndex(value, "@"):], ".") {
		return value, apperr.FieldInvalid
	}
	return value, ""
}
