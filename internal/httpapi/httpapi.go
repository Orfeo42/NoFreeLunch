package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
)

const (
	title        = "NoFreeLunch"
	basePath     = "/api/v1"
	fallbackPath = "/api/"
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
	huma.NewError = newProblem
	mux := http.NewServeMux()
	cfg := huma.DefaultConfig(title, version)
	cfg.OpenAPIPath = ""
	cfg.DocsPath = ""
	cfg.SchemasPath = ""
	cfg.CreateHooks = nil
	cfg.Transformers = append(cfg.Transformers, logRejection)
	api := humago.New(mux, cfg)
	group := huma.NewGroup(api, basePath)

	Register(group, huma.Operation{OperationID: "get-version", Method: http.MethodGet, Path: "/version"},
		func(context.Context, *struct{}) (*versionOutput, error) {
			return &versionOutput{Body: versionBody{Version: version}}, nil
		})
	for _, register := range registrars {
		register(group)
	}
	mux.HandleFunc(fallbackPath, func(w http.ResponseWriter, r *http.Request) {
		slog.LogAttrs(r.Context(), slog.LevelInfo, "request rejected",
			slog.String("method", r.Method),
			slog.Int("status", http.StatusNotFound))
		writeProblem(r.Context(), w, http.StatusNotFound)
	})

	return Recover(refuseCrossSiteWrites(mux)), api.OpenAPI()
}

func refuseCrossSiteWrites(next http.Handler) http.Handler {
	protection := http.NewCrossOriginProtection()
	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slog.LogAttrs(r.Context(), slog.LevelWarn, "cross-site write refused",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.String("host", r.Host),
			slog.String("origin", r.Header.Get("Origin")),
			slog.String("site", r.Header.Get("Sec-Fetch-Site")),
			slog.Int("status", http.StatusForbidden))
		writeProblem(r.Context(), w, http.StatusForbidden)
	}))
	return protection.Handler(next)
}

func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
				panic(http.ErrAbortHandler)
			}
			writeProblem(ctx, w, http.StatusInternalServerError)
		}()
		next.ServeHTTP(tracked, r)
	})
}
