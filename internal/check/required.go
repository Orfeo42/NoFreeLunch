package check

import (
	"slices"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

type Value struct {
	Location string
	Text     string
}

func Missing(prefix string, required []Value) []apperr.FieldError {
	var fields []apperr.FieldError
	for _, value := range required {
		if value.Text == "" {
			fields = append(fields, apperr.FieldError{Location: prefix + value.Location, Code: apperr.FieldRequired})
		}
	}
	return fields
}

func AddMissing(found, missing []apperr.FieldError) []apperr.FieldError {
	fields := slices.DeleteFunc(slices.Clone(found), func(field apperr.FieldError) bool { return field.Code == "" })
	for _, added := range missing {
		reported := func(field apperr.FieldError) bool { return field.Location == added.Location }
		if !slices.ContainsFunc(fields, reported) {
			fields = append(fields, added)
		}
	}
	return fields
}
