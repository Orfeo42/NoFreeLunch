package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
)

const (
	title          = "NoFreeLunch"
	basePath       = "/api/v1"
	internalDetail = "Errore interno, riprova più tardi"
)

type Registrar func(api huma.API)

type versionBody struct {
	Version string `json:"version"`
}

type versionOutput struct {
	Body versionBody
}

type trackedWriter struct {
	http.ResponseWriter

	written bool
}

func (w *trackedWriter) WriteHeader(status int) {
	w.written = w.written || status >= http.StatusOK
	w.ResponseWriter.WriteHeader(status)
}

func (w *trackedWriter) Write(data []byte) (int, error) {
	w.written = true
	return w.ResponseWriter.Write(data)
}

func (w *trackedWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func New(version string, registrars ...Registrar) (http.Handler, *huma.OpenAPI) {
	mux := http.NewServeMux()
	cfg := huma.DefaultConfig(title, version)
	cfg.OpenAPIPath = ""
	cfg.DocsPath = ""
	cfg.SchemasPath = ""
	cfg.CreateHooks = nil
	api := humago.New(mux, cfg)
	group := huma.NewGroup(api, basePath)

	Register(group, huma.Operation{OperationID: "get-version", Method: http.MethodGet, Path: "/version"},
		func(context.Context, *struct{}) (*versionOutput, error) {
			return &versionOutput{Body: versionBody{Version: version}}, nil
		})
	for _, register := range registrars {
		register(group)
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		tracked := &trackedWriter{ResponseWriter: w}
		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}
			if err, ok := recovered.(error); ok && errors.Is(err, http.ErrAbortHandler) {
				panic(recovered)
			}
			slog.LogAttrs(ctx, slog.LevelError, "request panicked",
				slog.String("panic", fmt.Sprint(recovered)),
				slog.String("stack", string(debug.Stack())))
			if tracked.written {
				return
			}
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusInternalServerError)
			if err := json.NewEncoder(w).Encode(&huma.ErrorModel{
				Title:  http.StatusText(http.StatusInternalServerError),
				Status: http.StatusInternalServerError,
				Detail: internalDetail,
			}); err != nil {
				slog.LogAttrs(ctx, slog.LevelInfo, "panic response not written", slog.Any("error", err))
			}
		}()
		mux.ServeHTTP(tracked, r)
	})
	return handler, api.OpenAPI()
}
