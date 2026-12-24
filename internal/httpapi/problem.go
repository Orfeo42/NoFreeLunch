package httpapi

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

func init() {
	huma.NewError = newProblem
}

type problem struct {
	Title  string              `json:"title"`
	Status int                 `json:"status"`
	Code   apperr.CodeError    `json:"code"`
	Errors []*huma.ErrorDetail `json:"errors,omitempty"`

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

func (p *problem) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	codes := apperr.Codes()
	code := schema.Properties["code"]
	code.Enum = make([]any, 0, len(codes))
	for _, value := range codes {
		code.Enum = append(code.Enum, string(value))
	}
	return schema
}

func newProblem(status int, message string, errs ...error) huma.StatusError {
	var details []*huma.ErrorDetail
	for _, err := range errs {
		if err == nil {
			continue
		}
		detail, ok := errors.AsType[*huma.ErrorDetail](err)
		if !ok {
			detail = &huma.ErrorDetail{Message: err.Error()}
		}
		details = append(details, detail)
	}
	return &problem{
		Title:   http.StatusText(status),
		Status:  status,
		Code:    defaultCode(status),
		Errors:  details,
		message: message,
	}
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
	causes := redactServerError(model)
	slog.LogAttrs(ctx.Context(), failureLevel(ctx.Context(), model.Status), "request rejected", append(causes,
		slog.String("operation_id", ctx.Operation().OperationID),
		slog.Int("status", model.Status))...)
	return model, nil
}

func redactServerError(model *problem) []slog.Attr {
	if model.Status < http.StatusInternalServerError {
		return nil
	}
	var causes []string
	for _, detail := range model.Errors {
		causes = append(causes, detail.Message)
	}
	model.Errors = nil
	return []slog.Attr{slog.Any("causes", causes)}
}

func failureLevel(ctx context.Context, status int) slog.Level {
	if status >= http.StatusInternalServerError && !errors.Is(ctx.Err(), context.Canceled) {
		return slog.LevelError
	}
	return slog.LevelInfo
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
