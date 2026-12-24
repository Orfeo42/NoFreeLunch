package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

func Register[I, O any](api huma.API, op huma.Operation, handler func(context.Context, *I) (*O, error)) {
	huma.Register(api, op, func(ctx context.Context, input *I) (*O, error) {
		output, err := handler(ctx, input)
		if err == nil {
			return output, nil
		}

		code, _ := errors.AsType[apperr.CodeError](err)
		status, listed := map[apperr.CodeError]int{
			apperr.ErrBadRequest:           http.StatusBadRequest,
			apperr.ErrUnauthorized:         http.StatusUnauthorized,
			apperr.ErrForbidden:            http.StatusForbidden,
			apperr.ErrNotFound:             http.StatusNotFound,
			apperr.ErrNotAcceptable:        http.StatusNotAcceptable,
			apperr.ErrRequestTimeout:       http.StatusRequestTimeout,
			apperr.ErrConflict:             http.StatusConflict,
			apperr.ErrOutdated:             http.StatusConflict,
			apperr.ErrPayloadTooLarge:      http.StatusRequestEntityTooLarge,
			apperr.ErrUnsupportedMediaType: http.StatusUnsupportedMediaType,
			apperr.ErrValidation:           http.StatusUnprocessableEntity,
			apperr.ErrInternal:             http.StatusInternalServerError,
		}[code]
		if !listed {
			code, status = apperr.ErrInternal, http.StatusInternalServerError
		}

		coded := &problem{
			Title:   http.StatusText(status),
			Status:  status,
			Code:    code,
			handled: true,
		}
		if invalid, ok := errors.AsType[*apperr.ValidationError](err); ok && code == apperr.ErrValidation {
			coded.Errors = invalid.Fields
		}
		var response huma.StatusError = coded
		var causes []slog.Attr
		if statusErr, ok := errors.AsType[huma.StatusError](err); ok {
			response = statusErr
			if model, ok := errors.AsType[*problem](statusErr); ok {
				redacted := *model
				redacted.handled = true
				causes = takeCauses(&redacted)
				response = &redacted
			}
		}

		attrs := append(apperr.Attrs(err),
			slog.Any("error", err),
			slog.String("operation_id", op.OperationID),
			slog.Int("status", response.GetStatus()))
		slog.LogAttrs(ctx, failureLevel(ctx, response.GetStatus()), "request failed", append(attrs, causes...)...)

		if headersErr, ok := errors.AsType[huma.HeadersError](err); ok {
			return nil, huma.ErrorWithHeaders(response, headersErr.GetHeaders())
		}
		return nil, response
	})
}
