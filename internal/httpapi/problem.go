package httpapi

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/validation"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

const (
	bodyLocation = "body"
	formLocation = "form"

	bodyRequiredMessage      = "request body is required"
	fileRequiredMessage      = "File required"
	filesRequiredMessage     = "At least one file is required"
	parameterMissingTemplate = "required %s parameter is missing"
)

type problem struct {
	Title  string              `json:"title"`
	Status int                 `json:"status"`
	Code   apperr.CodeError    `json:"code"`
	Errors []apperr.FieldError `json:"errors,omitempty"`

	causes  []string
	message string
	handled bool
}

func (p *problem) Error() string {
	return cmp.Or(p.message, string(p.Code))
}

func (p *problem) GetStatus() int {
	return p.Status
}

func (p *problem) ContentType(contentType string) string {
	if contentType == "application/json" {
		return "application/problem+json"
	}
	return contentType
}

func (p *problem) TransformSchema(registry huma.Registry, schema *huma.Schema) *huma.Schema {
	codes := apperr.Codes()
	code := schema.Properties["code"]
	code.Enum = make([]any, 0, len(codes))
	for _, value := range codes {
		code.Enum = append(code.Enum, string(value))
	}
	fieldCodes := apperr.FieldCodes()
	fieldCode := registry.SchemaFromRef(schema.Properties["errors"].Items.Ref).Properties["code"]
	fieldCode.Enum = make([]any, 0, len(fieldCodes))
	for _, value := range fieldCodes {
		fieldCode.Enum = append(fieldCode.Enum, string(value))
	}
	return schema
}

func newProblem(status int, message string, errs ...error) huma.StatusError {
	var fields []apperr.FieldError
	var causes []string
	for _, err := range errs {
		if err == nil {
			continue
		}
		detail, ok := errors.AsType[*huma.ErrorDetail](err)
		if !ok {
			detail = &huma.ErrorDetail{Message: err.Error()}
		}
		field := toFieldError(detail)
		fields = append(fields, field)

		cause := detail.Message
		if _, undecoded := detail.Value.(string); undecoded && detail.Location == bodyLocation {
			cause = "body not decodable"
		}
		if detail.Location != "" {
			cause = field.Location + ": " + cause
		}
		causes = append(causes, cause)
	}
	if status == http.StatusBadRequest && message == bodyRequiredMessage {
		fields = append(fields, apperr.FieldError{Location: bodyLocation, Code: apperr.FieldRequired})
		causes = append(causes, bodyLocation+": "+message)
	}
	return &problem{
		Title:   http.StatusText(status),
		Status:  status,
		Code:    defaultCode(status),
		Errors:  fields,
		causes:  causes,
		message: message,
	}
}

func toFieldError(detail *huma.ErrorDetail) apperr.FieldError {
	field := apperr.FieldError{Location: detail.Location, Code: apperr.FieldInvalid}
	if detail.Message == validation.MsgUnexpectedProperty {
		field.Location = parentLocation(detail)
		return field
	}
	if location, missing := missingLocation(detail); missing {
		return apperr.FieldError{Location: location, Code: apperr.FieldRequired}
	}
	for _, format := range []string{
		validation.MsgExpectedMinimumNumber,
		validation.MsgExpectedExclusiveMinimumNumber,
		validation.MsgExpectedMaximumNumber,
		validation.MsgExpectedExclusiveMaximumNumber,
	} {
		limit, _, _ := strings.Cut(format, "%v")
		if strings.HasPrefix(detail.Message, limit) {
			field.Code = apperr.FieldOutOfRange
		}
	}
	tooLong, _, _ := strings.Cut(validation.MsgExpectedMaxLength, "%d")
	if strings.HasPrefix(detail.Message, tooLong) {
		field.Code = apperr.FieldTooLong
	}
	pattern, _, _ := strings.Cut(validation.MsgExpectedMatchPattern, "%s")
	emptyPattern := detail.Value == "" && strings.HasPrefix(detail.Message, pattern)
	if detail.Message == fmt.Sprintf(validation.MsgExpectedMinLength, 1) || emptyPattern {
		field.Code = apperr.FieldRequired
	}
	return field
}

func missingLocation(detail *huma.ErrorDetail) (string, bool) {
	switch detail.Message {
	case validation.MsgExpectedPropertyNameInObject:
		return detail.Location, true
	case fileRequiredMessage, filesRequiredMessage:
		return formLocation + "." + detail.Location, true
	}
	prefix, suffix, _ := strings.Cut(validation.MsgExpectedRequiredProperty, "%s")
	if rest, found := strings.CutPrefix(detail.Message, prefix); found {
		if name, found := strings.CutSuffix(rest, suffix); found {
			return detail.Location + "." + name, true
		}
	}
	prefix, rest, _ := strings.Cut(validation.MsgExpectedDependentRequiredProperty, "%s")
	separator, _, _ := strings.Cut(rest, "%s")
	if rest, found := strings.CutPrefix(detail.Message, prefix); found {
		if name, _, found := strings.Cut(rest, separator); found {
			return detail.Location + "." + name, true
		}
	}
	prefix, suffix, _ = strings.Cut(parameterMissingTemplate, "%s")
	return detail.Location, strings.HasPrefix(detail.Message, prefix) && strings.HasSuffix(detail.Message, suffix)
}

func parentLocation(detail *huma.ErrorDetail) string {
	object, ok := detail.Value.(map[string]any)
	if !ok {
		return bodyLocation
	}
	parent := detail.Location
	for name := range object {
		if trimmed, found := strings.CutSuffix(detail.Location, "."+name); found && len(trimmed) < len(parent) {
			parent = trimmed
		}
	}
	return parent
}

func defaultCode(status int) apperr.CodeError {
	code, known := map[int]apperr.CodeError{
		http.StatusUnauthorized:          apperr.ErrUnauthorized,
		http.StatusForbidden:             apperr.ErrForbidden,
		http.StatusNotFound:              apperr.ErrNotFound,
		http.StatusNotAcceptable:         apperr.ErrNotAcceptable,
		http.StatusRequestTimeout:        apperr.ErrRequestTimeout,
		http.StatusConflict:              apperr.ErrConflict,
		http.StatusRequestEntityTooLarge: apperr.ErrPayloadTooLarge,
		http.StatusUnsupportedMediaType:  apperr.ErrUnsupportedMediaType,
		http.StatusUnprocessableEntity:   apperr.ErrValidation,
	}[status]
	switch {
	case known:
		return code
	case status < http.StatusInternalServerError:
		return apperr.ErrBadRequest
	default:
		return apperr.ErrInternal
	}
}

func logRejection(ctx huma.Context, _ string, body any) (any, error) {
	model, rejected := body.(*problem)
	if !rejected || model.handled {
		return body, nil
	}
	causes := takeCauses(model)
	slog.LogAttrs(ctx.Context(), failureLevel(ctx.Context(), model.Code, model.Status), "request rejected", append(causes,
		slog.String("operation_id", ctx.Operation().OperationID),
		slog.Int("status", model.Status))...)
	return model, nil
}

func takeCauses(model *problem) []slog.Attr {
	if model.Status >= http.StatusInternalServerError {
		model.Errors = nil
	}
	if len(model.causes) == 0 {
		return nil
	}
	return []slog.Attr{slog.Any("causes", model.causes)}
}

func failureLevel(ctx context.Context, code apperr.CodeError, status int) slog.Level {
	if status < http.StatusInternalServerError || errors.Is(ctx.Err(), context.Canceled) {
		return slog.LevelInfo
	}
	if code == apperr.ErrStorageUnavailable {
		return slog.LevelWarn
	}
	return slog.LevelError
}

func writeProblem(ctx context.Context, w http.ResponseWriter, status int) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(&problem{
		Title:  http.StatusText(status),
		Status: status,
		Code:   defaultCode(status),
	}); err != nil {
		slog.LogAttrs(ctx, slog.LevelInfo, "problem response not written", slog.Any("error", err))
	}
}
