package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

const internalDetail = "Errore interno, riprova più tardi"

type handledError struct {
	*huma.ErrorModel
}

func defaultDetail(status int) string {
	detail, known := map[int]string{
		http.StatusBadRequest:            "Richiesta non leggibile",
		http.StatusUnauthorized:          "Accesso richiesto",
		http.StatusForbidden:             "Operazione non consentita",
		http.StatusNotFound:              "Elemento non trovato",
		http.StatusNotAcceptable:         "Formato di risposta non disponibile",
		http.StatusRequestTimeout:        "Tempo scaduto durante l'invio della richiesta",
		http.StatusConflict:              "Operazione in conflitto con i dati esistenti",
		http.StatusRequestEntityTooLarge: "Richiesta troppo grande",
		http.StatusUnsupportedMediaType:  "Formato della richiesta non supportato",
		http.StatusUnprocessableEntity:   "Dati non validi",
	}[status]
	switch {
	case known:
		return detail
	case status < http.StatusInternalServerError:
		return "Richiesta non valida"
	default:
		return internalDetail
	}
}

func translateRejection(ctx huma.Context, _ string, body any) (any, error) {
	model, rejected := body.(*huma.ErrorModel)
	if !rejected {
		return body, nil
	}
	causes := redactServerError(model)
	model.Detail = defaultDetail(model.Status)
	slog.LogAttrs(ctx.Context(), failureLevel(ctx.Context(), model.Status), "request rejected", append(causes,
		slog.String("operation_id", ctx.Operation().OperationID),
		slog.Int("status", model.Status))...)
	return model, nil
}

func redactServerError(model *huma.ErrorModel) []slog.Attr {
	if model.Status < http.StatusInternalServerError {
		return nil
	}
	var causes []string
	for _, detail := range model.Errors {
		if detail != nil {
			causes = append(causes, detail.Message)
		}
	}
	model.Errors = nil
	model.Detail = defaultDetail(model.Status)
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
	if err := json.NewEncoder(w).Encode(&huma.ErrorModel{
		Title:  http.StatusText(status),
		Status: status,
		Detail: defaultDetail(status),
	}); err != nil {
		slog.LogAttrs(ctx, slog.LevelInfo, "problem response not written", slog.Any("error", err))
	}
}
