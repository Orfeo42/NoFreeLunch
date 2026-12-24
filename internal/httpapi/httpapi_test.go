package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/danielgtaylor/huma/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/testutil"
)

const (
	version  = "1.2.3"
	probe    = "/api/v1/probe"
	internal = "Errore interno, riprova più tardi"

	bodyLimit     = 64
	streamedBytes = 64 * 1024
	jsonType      = "application/json"
	privateValue  = "private-request-value"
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

func rejecting(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "probe", Method: http.MethodPost, Path: "/probe", MaxBodyBytes: bodyLimit},
		func(context.Context, *struct{ Body probeBody }) (*probeOutput, error) {
			return &probeOutput{Body: probeBody{Value: "ok"}}, nil
		})
}

func streamingThenPanicking(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "probe", Method: http.MethodGet, Path: "/probe"},
		func(context.Context, *struct{}) (*huma.StreamResponse, error) {
			return &huma.StreamResponse{Body: func(ctx huma.Context) {
				ctx.SetStatus(http.StatusOK)
				_, err := ctx.BodyWriter().Write(make([]byte, streamedBytes))
				if err != nil {
					panic(err)
				}
				panic(errSecret)
			}}, nil
		})
}

func assertHandledError(t *testing.T, err error, status int, detail, level string) {
	t.Helper()
	logs := testutil.CaptureLogs(t)
	handler, _ := httpapi.New(version, failing(err))

	response := get(t.Context(), handler, probe)

	assert.Equal(t, status, response.Code)
	assert.Equal(t, detail, decodeProblem(t, response).Detail)
	assert.NotContains(t, response.Body.String(), errSecret.Error())
	require.Equal(t, 1, strings.Count(logs.String(), "\n"))
	assert.Contains(t, logs.String(), `"msg":"request failed"`)
	assert.Contains(t, logs.String(), `"level":"`+level+`"`)
	assert.Contains(t, logs.String(), `"operation_id":"probe"`)
}

func assertRejected(t *testing.T, contentType, body string, status int, detail string) huma.ErrorModel {
	t.Helper()
	logs := testutil.CaptureLogs(t)
	handler, _ := httpapi.New(version, rejecting)
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, probe, strings.NewReader(body))
	request.Header.Set("Content-Type", contentType)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	assert.Equal(t, status, response.Code)
	problem := decodeProblem(t, response)
	assert.Equal(t, detail, problem.Detail)
	require.Equal(t, 1, strings.Count(logs.String(), "\n"))
	assert.Contains(t, logs.String(), `"level":"INFO"`)
	assert.Contains(t, logs.String(), `"msg":"request rejected"`)
	assert.Contains(t, logs.String(), `"operation_id":"probe"`)
	assert.NotContains(t, logs.String(), privateValue)
	return problem
}

func assertNotFound(t *testing.T, method, path string) {
	t.Helper()
	handler, _ := httpapi.New(version)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), method, path, nil))

	assert.Equal(t, http.StatusNotFound, response.Code)
	assert.Equal(t, "Elemento non trovato", decodeProblem(t, response).Detail)
}

func assertNotPublished(t *testing.T, handler http.Handler, path string) {
	t.Helper()
	assert.Equal(t, http.StatusNotFound, get(t.Context(), handler, path).Code)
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

	t.Run("does not publish the json document", func(t *testing.T) {
		assertNotPublished(t, handler, "/openapi.json")
	})

	t.Run("does not publish the yaml document", func(t *testing.T) {
		assertNotPublished(t, handler, "/openapi.yaml")
	})

	t.Run("does not publish the docs", func(t *testing.T) {
		assertNotPublished(t, handler, "/docs")
	})

	t.Run("does not publish the schemas", func(t *testing.T) {
		assertNotPublished(t, handler, "/schemas/versionBody.json")
	})

	t.Run("does not publish the document under the base path", func(t *testing.T) {
		assertNotPublished(t, handler, "/api/v1/openapi.json")
	})

	t.Run("answers an unmatched api path with a problem", func(t *testing.T) {
		assertNotFound(t, http.MethodGet, "/api/v1/missing")
	})

	t.Run("answers a wrong method with a problem", func(t *testing.T) {
		assertNotFound(t, http.MethodDelete, "/api/v1/version")
	})

	t.Run("logs an unmatched api path once without the path or query", func(t *testing.T) {
		logs := testutil.CaptureLogs(t)

		get(t.Context(), handler, "/api/v1/customers/mario.rossi?email=mario@example.com")

		require.Equal(t, 1, strings.Count(logs.String(), "\n"))
		assert.Contains(t, logs.String(), `"level":"INFO"`)
		assert.Contains(t, logs.String(), `"msg":"request rejected"`)
		assert.Contains(t, logs.String(), `"method":"GET"`)
		assert.Contains(t, logs.String(), `"status":404`)
		assert.NotContains(t, logs.String(), "mario")
		assert.NotContains(t, logs.String(), "customers")
	})

	t.Run("leaves paths outside the api alone", func(t *testing.T) {
		response := get(t.Context(), handler, "/missing")

		assert.Equal(t, http.StatusNotFound, response.Code)
		assert.Contains(t, response.Header().Get("Content-Type"), "text/plain")
	})
}

func TestRegisterErrors(t *testing.T) {
	t.Run("not found", func(t *testing.T) {
		assertHandledError(t, apperr.Wrap(apperr.ErrNotFound, "load"), http.StatusNotFound, "Elemento non trovato", "INFO")
	})

	t.Run("validation", func(t *testing.T) {
		assertHandledError(t, apperr.ErrValidation, http.StatusUnprocessableEntity, "Dati non validi", "INFO")
	})

	t.Run("conflict", func(t *testing.T) {
		assertHandledError(t, apperr.ErrConflict, http.StatusConflict, "Operazione in conflitto con i dati esistenti", "INFO")
	})

	t.Run("unauthorized", func(t *testing.T) {
		assertHandledError(t, apperr.ErrUnauthorized, http.StatusUnauthorized, "Accesso richiesto", "INFO")
	})

	t.Run("forbidden", func(t *testing.T) {
		assertHandledError(t, apperr.ErrForbidden, http.StatusForbidden, "Operazione non consentita", "INFO")
	})

	t.Run("public message", func(t *testing.T) {
		assertHandledError(t, apperr.Wrap(apperr.New(apperr.ErrConflict, "Cliente già presente"), "save"), http.StatusConflict, "Cliente già presente", "INFO")
	})

	t.Run("unknown error", func(t *testing.T) {
		assertHandledError(t, apperr.Wrap(errSecret, "query"), http.StatusInternalServerError, internal, "ERROR")
	})

	t.Run("unknown kind", func(t *testing.T) {
		assertHandledError(t, apperr.KindError("odd"), http.StatusInternalServerError, internal, "ERROR")
	})

	t.Run("huma error", func(t *testing.T) {
		assertHandledError(t, huma.Error400BadRequest("bad"), http.StatusBadRequest, "bad", "INFO")
	})

	t.Run("wrapped huma error", func(t *testing.T) {
		assertHandledError(t, apperr.Wrap(huma.Error503ServiceUnavailable("later"), "call"), http.StatusServiceUnavailable, internal, "ERROR")
	})

	t.Run("hides the causes of a server error and logs them", func(t *testing.T) {
		logs := testutil.CaptureLogs(t)
		cause := huma.Error500InternalServerError("x", errSecret)
		handler, _ := httpapi.New(version, failing(cause))

		response := get(t.Context(), handler, probe)

		assert.Equal(t, http.StatusInternalServerError, response.Code)
		problem := decodeProblem(t, response)
		assert.Equal(t, internal, problem.Detail)
		assert.Empty(t, problem.Errors)
		assert.NotContains(t, response.Body.String(), errSecret.Error())
		require.Equal(t, 1, strings.Count(logs.String(), "\n"))
		assert.Contains(t, logs.String(), `"level":"ERROR"`)
		assert.Contains(t, logs.String(), `"causes":["`+errSecret.Error()+`"]`)
		var model *huma.ErrorModel
		require.ErrorAs(t, cause, &model)
		assert.Len(t, model.Errors, 1)
	})

	t.Run("keeps the errors of a client error", func(t *testing.T) {
		testutil.CaptureLogs(t)
		handler, _ := httpapi.New(version, failing(huma.Error400BadRequest("bad", errors.New("field is wrong"))))

		response := get(t.Context(), handler, probe)

		problem := decodeProblem(t, response)
		require.Len(t, problem.Errors, 1)
		assert.Equal(t, "field is wrong", problem.Errors[0].Message)
	})

	t.Run("keeps the headers of an error", func(t *testing.T) {
		testutil.CaptureLogs(t)
		err := huma.ErrorWithHeaders(apperr.ErrForbidden, http.Header{"Retry-After": {"1"}})
		handler, _ := httpapi.New(version, failing(err))

		response := get(t.Context(), handler, probe)

		assert.Equal(t, http.StatusForbidden, response.Code)
		assert.Equal(t, "1", response.Header().Get("Retry-After"))
	})

	t.Run("a gone client is not an error", func(t *testing.T) {
		logs := testutil.CaptureLogs(t)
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
		logs := testutil.CaptureLogs(t)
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

	t.Run("cuts the connection of a started response", func(t *testing.T) {
		logs := testutil.CaptureLogs(t)
		handler, _ := httpapi.New(version, streamingThenPanicking)
		server := httptest.NewServer(handler)
		defer server.Close()
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+probe, nil)
		require.NoError(t, err)

		response, err := server.Client().Do(request)
		require.NoError(t, err)
		_, readErr := io.ReadAll(response.Body)
		require.NoError(t, response.Body.Close())
		server.Close()

		assert.Equal(t, http.StatusOK, response.StatusCode)
		require.ErrorIs(t, readErr, io.ErrUnexpectedEOF)
		assert.Equal(t, 1, strings.Count(logs.String(), `"msg":"request panicked"`))
	})
}

func TestRejections(t *testing.T) {
	t.Run("failing body reader hides the cause and logs it", func(t *testing.T) {
		logs := testutil.CaptureLogs(t)
		handler, _ := httpapi.New(version, rejecting)
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, probe, iotest.ErrReader(errSecret))
		request.Header.Set("Content-Type", jsonType)
		response := httptest.NewRecorder()

		handler.ServeHTTP(response, request)

		assert.Equal(t, http.StatusInternalServerError, response.Code)
		problem := decodeProblem(t, response)
		assert.Equal(t, internal, problem.Detail)
		assert.Empty(t, problem.Errors)
		assert.NotContains(t, response.Body.String(), errSecret.Error())
		require.Equal(t, 1, strings.Count(logs.String(), "\n"))
		assert.Contains(t, logs.String(), `"level":"ERROR"`)
		assert.Contains(t, logs.String(), `"msg":"request rejected"`)
		assert.Contains(t, logs.String(), `"causes":["`+errSecret.Error()+`"]`)
	})

	t.Run("upload cut short logs the cause", func(t *testing.T) {
		logs := testutil.CaptureLogs(t)
		handler, _ := httpapi.New(version, rejecting)
		server := httptest.NewServer(handler)
		defer server.Close()
		var dialer net.Dialer
		conn, err := dialer.DialContext(t.Context(), "tcp", server.Listener.Addr().String())
		require.NoError(t, err)
		_, err = io.WriteString(conn, "POST "+probe+" HTTP/1.1\r\nHost: test\r\nContent-Type: "+jsonType+
			"\r\nContent-Length: "+strconv.Itoa(bodyLimit)+"\r\n\r\n{\"value\":")
		require.NoError(t, err)
		tcp, ok := conn.(*net.TCPConn)
		require.True(t, ok)

		require.NoError(t, tcp.CloseWrite())
		answer, err := io.ReadAll(conn)
		require.NoError(t, err)
		require.NoError(t, conn.Close())
		server.Close()

		assert.NotContains(t, string(answer), io.ErrUnexpectedEOF.Error())
		require.Equal(t, 1, strings.Count(logs.String(), `"msg":"request rejected"`))
		assert.Contains(t, logs.String(), `"level":"INFO"`)
		assert.Contains(t, logs.String(), `"status":500`)
		assert.Contains(t, logs.String(), `"causes":["`+io.ErrUnexpectedEOF.Error()+`"]`)
	})

	t.Run("invalid body keeps the error list", func(t *testing.T) {
		problem := assertRejected(t, jsonType, `{"value":1}`, http.StatusUnprocessableEntity, "Dati non validi")

		require.Len(t, problem.Errors, 1)
		assert.Equal(t, "body.value", problem.Errors[0].Location)
		assert.Equal(t, "expected string", problem.Errors[0].Message)
	})

	t.Run("invalid value is not logged", func(t *testing.T) {
		assertRejected(t, jsonType, `{"value":"ok","`+privateValue+`":1}`, http.StatusUnprocessableEntity, "Dati non validi")
	})

	t.Run("malformed body", func(t *testing.T) {
		assertRejected(t, jsonType, `{`, http.StatusBadRequest, "Richiesta non leggibile")
	})

	t.Run("unsupported media type", func(t *testing.T) {
		assertRejected(t, "text/csv", privateValue, http.StatusUnsupportedMediaType, "Formato della richiesta non supportato")
	})

	t.Run("too large body", func(t *testing.T) {
		body := `{"value":"` + strings.Repeat("a", bodyLimit) + `"}`

		assertRejected(t, jsonType, body, http.StatusRequestEntityTooLarge, "Richiesta troppo grande")
	})
}
