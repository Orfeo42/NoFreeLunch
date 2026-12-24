package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
)

const (
	version  = "1.2.3"
	probe    = "/api/v1/probe"
	internal = "Errore interno, riprova più tardi"
)

var errSecret = errors.New("password authentication failed for billing")

type probeBody struct {
	Value string `json:"value"`
}

type probeOutput struct {
	Body probeBody
}

func failing(err error) httpapi.Registrar {
	return func(api huma.API) {
		httpapi.Register(api, huma.Operation{OperationID: "probe", Method: http.MethodGet, Path: "/probe"},
			func(context.Context, *struct{}) (*probeOutput, error) {
				if err != nil {
					return nil, err
				}
				return &probeOutput{Body: probeBody{Value: "ok"}}, nil
			})
	}
}

func panicking(value error) httpapi.Registrar {
	return func(api huma.API) {
		httpapi.Register(api, huma.Operation{OperationID: "probe", Method: http.MethodGet, Path: "/probe"},
			func(context.Context, *struct{}) (*probeOutput, error) {
				panic(value)
			})
	}
}

func get(ctx context.Context, handler http.Handler, path string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil))
	return recorder
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	logs := &bytes.Buffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return logs
}

func decodeProblem(t *testing.T, response *httptest.ResponseRecorder) huma.ErrorModel {
	t.Helper()
	assert.Equal(t, "application/problem+json", response.Header().Get("Content-Type"))
	var problem huma.ErrorModel
	require.NoError(t, json.Unmarshal(response.Body.Bytes(), &problem))
	return problem
}

func TestNew(t *testing.T) {
	handler, spec := httpapi.New(version, failing(nil))

	t.Run("serves the version without a schema field", func(t *testing.T) {
		response := get(t.Context(), handler, "/api/v1/version")

		assert.Equal(t, http.StatusOK, response.Code)
		assert.JSONEq(t, `{"version":"1.2.3"}`, response.Body.String())
		assert.Empty(t, response.Header().Get("Link"))
	})

	t.Run("documents every operation under the base path", func(t *testing.T) {
		assert.Equal(t, "NoFreeLunch", spec.Info.Title)
		require.Contains(t, spec.Paths, "/api/v1/version")
		assert.Equal(t, "get-version", spec.Paths["/api/v1/version"].Get.OperationID)
		assert.Contains(t, spec.Paths, probe)
	})

	for _, path := range []string{"/openapi.json", "/openapi.yaml", "/docs", "/schemas/versionBody.json", "/api/v1/openapi.json"} {
		t.Run("does not publish "+path, func(t *testing.T) {
			assert.Equal(t, http.StatusNotFound, get(t.Context(), handler, path).Code)
		})
	}
}

func TestRegisterErrors(t *testing.T) {
	cases := []struct {
		name   string
		err    error
		status int
		detail string
		level  string
	}{
		{"not found", apperr.Wrap(apperr.ErrNotFound, "load"), http.StatusNotFound, "Elemento non trovato", "INFO"},
		{"validation", apperr.ErrValidation, http.StatusUnprocessableEntity, "Dati non validi", "INFO"},
		{"conflict", apperr.ErrConflict, http.StatusConflict, "Operazione in conflitto con i dati esistenti", "INFO"},
		{"unauthorized", apperr.ErrUnauthorized, http.StatusUnauthorized, "Accesso richiesto", "INFO"},
		{"forbidden", apperr.ErrForbidden, http.StatusForbidden, "Operazione non consentita", "INFO"},
		{"public message", apperr.Wrap(apperr.New(apperr.ErrConflict, "Cliente già presente"), "save"), http.StatusConflict, "Cliente già presente", "INFO"},
		{"unknown error", apperr.Wrap(errSecret, "query"), http.StatusInternalServerError, internal, "ERROR"},
		{"unknown kind", apperr.KindError("odd"), http.StatusInternalServerError, internal, "ERROR"},
		{"huma error", huma.Error400BadRequest("bad"), http.StatusBadRequest, "bad", "INFO"},
		{"wrapped huma error", apperr.Wrap(huma.Error503ServiceUnavailable("later"), "call"), http.StatusServiceUnavailable, "later", "ERROR"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			logs := captureLogs(t)
			handler, _ := httpapi.New(version, failing(testCase.err))

			response := get(t.Context(), handler, probe)

			assert.Equal(t, testCase.status, response.Code)
			assert.Equal(t, testCase.detail, decodeProblem(t, response).Detail)
			assert.NotContains(t, response.Body.String(), errSecret.Error())
			require.Equal(t, 1, strings.Count(logs.String(), "\n"))
			assert.Contains(t, logs.String(), `"level":"`+testCase.level+`"`)
			assert.Contains(t, logs.String(), `"operation_id":"probe"`)
		})
	}

	t.Run("a gone client is not an error", func(t *testing.T) {
		logs := captureLogs(t)
		handler, _ := httpapi.New(version, failing(errSecret))
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		get(ctx, handler, probe)

		assert.Contains(t, logs.String(), `"level":"INFO"`)
		assert.NotContains(t, logs.String(), `"level":"ERROR"`)
	})
}

func TestRecovery(t *testing.T) {
	t.Run("answers a static 500 and logs once", func(t *testing.T) {
		logs := captureLogs(t)
		handler, _ := httpapi.New(version, panicking(errSecret))

		response := get(t.Context(), handler, probe)

		assert.Equal(t, http.StatusInternalServerError, response.Code)
		assert.Equal(t, internal, decodeProblem(t, response).Detail)
		assert.NotContains(t, response.Body.String(), errSecret.Error())
		require.Equal(t, 1, strings.Count(logs.String(), "\n"))
		assert.Contains(t, logs.String(), `"level":"ERROR"`)
		assert.Contains(t, logs.String(), `"stack":`)
	})

	t.Run("re-panics an aborted handler", func(t *testing.T) {
		handler, _ := httpapi.New(version, panicking(http.ErrAbortHandler))

		assert.PanicsWithError(t, http.ErrAbortHandler.Error(), func() {
			get(t.Context(), handler, probe)
		})
	})

	t.Run("leaves a started response alone", func(t *testing.T) {
		captureLogs(t)
		handler, _ := httpapi.New(version, func(api huma.API) {
			httpapi.Register(api, huma.Operation{OperationID: "probe", Method: http.MethodGet, Path: "/probe"},
				func(context.Context, *struct{}) (*huma.StreamResponse, error) {
					return &huma.StreamResponse{Body: func(ctx huma.Context) {
						ctx.SetStatus(http.StatusAccepted)
						panic(errSecret)
					}}, nil
				})
		})

		response := get(t.Context(), handler, probe)

		assert.Equal(t, http.StatusAccepted, response.Code)
		assert.Empty(t, response.Body.String())
	})
}
