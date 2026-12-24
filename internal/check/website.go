package check

import (
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

const longestWebsite = 200

var schemePattern = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+-]*:`)

func Website(text string) (string, apperr.FieldCode) {
	value := strings.TrimSpace(text)
	if value == "" {
		return "", ""
	}
	if !schemePattern.MatchString(value) {
		value = "https://" + value
	}
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" || parsed.User != nil {
		return value, apperr.FieldInvalid
	}
	if utf8.RuneCountInString(value) > longestWebsite {
		return value, apperr.FieldTooLong
	}
	return value, ""
}
