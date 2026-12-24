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

		kind, _ := errors.AsType[apperr.KindError](err)
		problem, known := map[apperr.KindError]huma.ErrorModel{
			apperr.ErrNotFound:     {Status: http.StatusNotFound, Detail: "Elemento non trovato"},
			apperr.ErrValidation:   {Status: http.StatusUnprocessableEntity, Detail: "Dati non validi"},
			apperr.ErrConflict:     {Status: http.StatusConflict, Detail: "Operazione in conflitto con i dati esistenti"},
			apperr.ErrUnauthorized: {Status: http.StatusUnauthorized, Detail: "Accesso richiesto"},
			apperr.ErrForbidden:    {Status: http.StatusForbidden, Detail: "Operazione non consentita"},
		}[kind]
		if !known {
			problem = huma.ErrorModel{Status: http.StatusInternalServerError, Detail: internalDetail}
		}
		if public := apperr.PublicMessage(err); public != "" {
			problem.Detail = public
		}

		response := huma.NewError(problem.Status, problem.Detail)
		statusErr, passThrough := errors.AsType[huma.StatusError](err)
		if passThrough {
			response = statusErr
		}

		level := slog.LevelInfo
		if response.GetStatus() >= http.StatusInternalServerError && !errors.Is(ctx.Err(), context.Canceled) {
			level = slog.LevelError
		}
		slog.LogAttrs(ctx, level, "request failed", append(apperr.Attrs(err),
			slog.Any("error", err),
			slog.String("operation_id", op.OperationID),
			slog.Int("status", response.GetStatus()))...)

		if passThrough {
			return nil, err
		}
		return nil, response
	})
}
