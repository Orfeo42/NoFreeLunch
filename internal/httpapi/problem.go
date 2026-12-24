package httpapi

import (
	"context"
	"encoding/json"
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
	model.Detail = defaultDetail(model.Status)
	slog.LogAttrs(ctx.Context(), slog.LevelInfo, "request rejected",
		slog.String("operation_id", ctx.Operation().OperationID),
		slog.Int("status", model.Status))
	return model, nil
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
