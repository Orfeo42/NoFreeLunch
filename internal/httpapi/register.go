package httpapi

import (
	"cmp"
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

		kind, _ := errors.AsType[apperr.KindError](err)
		status := cmp.Or(map[apperr.KindError]int{
			apperr.ErrNotFound:     http.StatusNotFound,
			apperr.ErrValidation:   http.StatusUnprocessableEntity,
			apperr.ErrConflict:     http.StatusConflict,
			apperr.ErrUnauthorized: http.StatusUnauthorized,
			apperr.ErrForbidden:    http.StatusForbidden,
		}[kind], http.StatusInternalServerError)
		detail := cmp.Or(apperr.PublicMessage(err), defaultDetail(status))

		var response huma.StatusError = &handledError{&huma.ErrorModel{
			Title:  http.StatusText(status),
			Status: status,
			Detail: detail,
		}}
		if statusErr, ok := errors.AsType[huma.StatusError](err); ok {
			response = statusErr
			if model, ok := errors.AsType[*huma.ErrorModel](statusErr); ok {
				response = &handledError{model}
			}
		}

		level := slog.LevelInfo
		if response.GetStatus() >= http.StatusInternalServerError && !errors.Is(ctx.Err(), context.Canceled) {
			level = slog.LevelError
		}
		slog.LogAttrs(ctx, level, "request failed", append(apperr.Attrs(err),
			slog.Any("error", err),
			slog.String("operation_id", op.OperationID),
			slog.Int("status", response.GetStatus()))...)

		if headersErr, ok := errors.AsType[huma.HeadersError](err); ok {
			return nil, huma.ErrorWithHeaders(response, headersErr.GetHeaders())
		}
		return nil, response
	})
}
