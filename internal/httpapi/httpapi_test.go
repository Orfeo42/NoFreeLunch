package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/server"
	"github.com/Orfeo42/NoFreeLunch/internal/testutil"
)

const (
	version = "1.2.3"
	probe   = "/api/v1/probe"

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

type problemBody struct {
	Title  string              `json:"title"`
	Status int                 `json:"status"`
	Code   apperr.CodeError    `json:"code"`
	Errors []apperr.FieldError `json:"errors"`
}

func TestMain(m *testing.M) {
	httpapi.New(version)
	os.Exit(m.Run())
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

func assertHandledError(t *testing.T, err error, status int, code apperr.CodeError, level string) {
	t.Helper()
	logs := testutil.CaptureLogs(t)
	handler, _ := httpapi.New(version, failing(err))

	response := get(t.Context(), handler, probe)

	assert.Equal(t, status, response.Code)
	assert.Equal(t, code, decodeProblem(t, response).Code)
	assert.NotContains(t, response.Body.String(), errSecret.Error())
	require.Equal(t, 1, strings.Count(logs.String(), "\n"))
	assert.Contains(t, logs.String(), `"msg":"request failed"`)
	assert.Contains(t, logs.String(), `"level":"`+level+`"`)
	assert.Contains(t, logs.String(), `"operation_id":"probe"`)
}

func assertRejected(t *testing.T, contentType, body string, status int, code apperr.CodeError) problemBody {
	t.Helper()
	logs := testutil.CaptureLogs(t)
	handler, _ := httpapi.New(version, rejecting)
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, probe, strings.NewReader(body))
	request.Header.Set("Content-Type", contentType)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	assert.Equal(t, status, response.Code)
	problem := decodeProblem(t, response)
	assert.Equal(t, code, problem.Code)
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
	assert.Equal(t, apperr.ErrNotFound, decodeProblem(t, response).Code)
}

func assertNotPublished(t *testing.T, handler http.Handler, path string) {
	t.Helper()
	assert.Equal(t, http.StatusNotFound, get(t.Context(), handler, path).Code)
}

func decodeProblem(t *testing.T, response *httptest.ResponseRecorder) problemBody {
	t.Helper()
	assert.Equal(t, "application/problem+json", response.Header().Get("Content-Type"))
	var problem problemBody
	decoder := json.NewDecoder(strings.NewReader(response.Body.String()))
	decoder.DisallowUnknownFields()
	require.NoError(t, decoder.Decode(&problem))
	assert.Equal(t, response.Code, problem.Status)
	assert.Equal(t, http.StatusText(response.Code), problem.Title)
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

	t.Run("describes errors as a problem with every code", func(t *testing.T) {
		schemas := spec.Components.Schemas.Map()
		require.Contains(t, schemas, "Problem")
		assert.NotContains(t, schemas, "ErrorModel")
		problem := schemas["Problem"]
		assert.ElementsMatch(t, []string{"title", "status", "code"}, problem.Required)
		assert.Len(t, problem.Properties, 4)
		assert.Len(t, problem.Properties["code"].Enum, len(apperr.Codes()))
		assert.Contains(t, spec.Paths["/api/v1/version"].Get.Responses["default"].Content, "application/problem+json")
		require.Contains(t, schemas, "FieldError")
		assert.ElementsMatch(t, []string{"location", "code"}, schemas["FieldError"].Required)
		assert.Len(t, schemas["FieldError"].Properties["code"].Enum, len(apperr.FieldCodes()))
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
		assertHandledError(t, apperr.Wrap(apperr.ErrNotFound, "load"), http.StatusNotFound, apperr.ErrNotFound, "INFO")
	})

	t.Run("validation", func(t *testing.T) {
		assertHandledError(t, apperr.ErrValidation, http.StatusUnprocessableEntity, apperr.ErrValidation, "INFO")
	})

	t.Run("conflict", func(t *testing.T) {
		assertHandledError(t, apperr.ErrConflict, http.StatusConflict, apperr.ErrConflict, "INFO")
	})

	t.Run("outdated", func(t *testing.T) {
		assertHandledError(t, apperr.ErrOutdated, http.StatusConflict, apperr.ErrOutdated, "INFO")
	})

	t.Run("unauthorized", func(t *testing.T) {
		assertHandledError(t, apperr.ErrUnauthorized, http.StatusUnauthorized, apperr.ErrUnauthorized, "INFO")
	})

	t.Run("forbidden", func(t *testing.T) {
		assertHandledError(t, apperr.ErrForbidden, http.StatusForbidden, apperr.ErrForbidden, "INFO")
	})

	t.Run("keeps the message of a coded error for the log only", func(t *testing.T) {
		logs := testutil.CaptureLogs(t)
		err := apperr.Wrap(apperr.New(apperr.ErrConflict, "customer already exists"), "save")
		handler, _ := httpapi.New(version, failing(err))

		response := get(t.Context(), handler, probe)

		assert.Equal(t, apperr.ErrConflict, decodeProblem(t, response).Code)
		assert.NotContains(t, response.Body.String(), "customer already exists")
		assert.Contains(t, logs.String(), "conflict: customer already exists")
	})

	t.Run("answers every code with itself", func(t *testing.T) {
		testutil.CaptureLogs(t)
		served := make([]apperr.CodeError, 0, len(apperr.Codes()))
		for _, code := range apperr.Codes() {
			handler, _ := httpapi.New(version, failing(code))

			served = append(served, decodeProblem(t, get(t.Context(), handler, probe)).Code)
		}

		assert.Equal(t, apperr.Codes(), served)
	})

	t.Run("unknown error", func(t *testing.T) {
		assertHandledError(t, apperr.Wrap(errSecret, "query"), http.StatusInternalServerError, apperr.ErrInternal, "ERROR")
	})

	t.Run("unreachable storage is a warning", func(t *testing.T) {
		assertHandledError(t, apperr.Wrap(apperr.ErrStorageUnavailable, "load"),
			http.StatusServiceUnavailable, apperr.ErrStorageUnavailable, "WARN")
	})

	t.Run("unknown code", func(t *testing.T) {
		assertHandledError(t, apperr.CodeError("odd"), http.StatusInternalServerError, apperr.ErrInternal, "ERROR")
	})

	t.Run("huma error", func(t *testing.T) {
		assertHandledError(t, huma.Error400BadRequest("bad"), http.StatusBadRequest, apperr.ErrBadRequest, "INFO")
	})

	t.Run("wrapped huma error", func(t *testing.T) {
		assertHandledError(t, apperr.Wrap(huma.Error503ServiceUnavailable("later"), "call"), http.StatusServiceUnavailable, apperr.ErrInternal, "ERROR")
	})

	t.Run("hides the causes of a server error and logs them", func(t *testing.T) {
		logs := testutil.CaptureLogs(t)
		handler, _ := httpapi.New(version, failing(huma.Error500InternalServerError("x", errSecret)))

		response := get(t.Context(), handler, probe)

		assert.Equal(t, http.StatusInternalServerError, response.Code)
		problem := decodeProblem(t, response)
		assert.Equal(t, apperr.ErrInternal, problem.Code)
		assert.Empty(t, problem.Errors)
		assert.NotContains(t, response.Body.String(), errSecret.Error())
		require.Equal(t, 1, strings.Count(logs.String(), "\n"))
		assert.Contains(t, logs.String(), `"level":"ERROR"`)
		assert.Contains(t, logs.String(), `"causes":["`+errSecret.Error()+`"]`)
		get(t.Context(), handler, probe)
		assert.Equal(t, 2, strings.Count(logs.String(), `"causes":["`+errSecret.Error()+`"]`))
	})

	t.Run("answers the fields of a validation error and logs them", func(t *testing.T) {
		logs := testutil.CaptureLogs(t)
		fields := []apperr.FieldError{{Location: "body.name", Code: apperr.FieldRequired}}
		handler, _ := httpapi.New(version, failing(apperr.Wrap(apperr.NewValidation("bad", fields), "save")))

		response := get(t.Context(), handler, probe)

		assert.Equal(t, http.StatusUnprocessableEntity, response.Code)
		assert.Equal(t, fields, decodeProblem(t, response).Errors)
		require.Equal(t, 1, strings.Count(logs.String(), "\n"))
		assert.Contains(t, logs.String(), `"fields":[{"location":"body.name","code":"required"}]`)
	})

	t.Run("keeps the errors of a client error", func(t *testing.T) {
		logs := testutil.CaptureLogs(t)
		handler, _ := httpapi.New(version, failing(huma.Error400BadRequest("bad", errors.New("field is wrong"))))

		response := get(t.Context(), handler, probe)

		problem := decodeProblem(t, response)
		require.Len(t, problem.Errors, 1)
		assert.Equal(t, apperr.FieldError{Code: apperr.FieldInvalid}, problem.Errors[0])
		assert.NotContains(t, response.Body.String(), "field is wrong")
		assert.Contains(t, logs.String(), `"causes":["field is wrong"]`)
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
		assert.Equal(t, apperr.ErrInternal, decodeProblem(t, response).Code)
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

func TestRecover(t *testing.T) {
	t.Run("answers a panic of any handler with a problem", func(t *testing.T) {
		logs := testutil.CaptureLogs(t)
		handler := httpapi.Recover(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			panic(errSecret)
		}))

		response := get(t.Context(), handler, "/")

		assert.Equal(t, http.StatusInternalServerError, response.Code)
		assert.Equal(t, apperr.ErrInternal, decodeProblem(t, response).Code)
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
		assert.Equal(t, apperr.ErrInternal, problem.Code)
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
		problem := assertRejected(t, jsonType, `{"value":1}`, http.StatusUnprocessableEntity, apperr.ErrValidation)

		require.Len(t, problem.Errors, 1)
		assert.Equal(t, apperr.FieldError{Location: "body.value", Code: apperr.FieldInvalid}, problem.Errors[0])
	})

	t.Run("invalid value is not logged", func(t *testing.T) {
		problem := assertRejected(t, jsonType, `{"value":"ok","`+privateValue+`":1}`, http.StatusUnprocessableEntity, apperr.ErrValidation)

		assert.Equal(t, []apperr.FieldError{{Location: "body", Code: apperr.FieldInvalid}}, problem.Errors)
	})

	t.Run("malformed body", func(t *testing.T) {
		assertRejected(t, jsonType, `{`, http.StatusBadRequest, apperr.ErrBadRequest)
	})

	t.Run("unsupported media type", func(t *testing.T) {
		assertRejected(t, "text/csv", privateValue, http.StatusUnsupportedMediaType, apperr.ErrUnsupportedMediaType)
	})

	t.Run("too large body", func(t *testing.T) {
		body := `{"value":"` + strings.Repeat("a", bodyLimit) + `"}`

		assertRejected(t, jsonType, body, http.StatusRequestEntityTooLarge, apperr.ErrPayloadTooLarge)
	})
}

type item struct {
	Key    string `json:"key"`
	Number int    `json:"number" minimum:"2" maximum:"5"`
	Label  string `json:"label,omitempty" maxLength:"3"`
	Title  string `json:"title,omitempty" required:"false" minLength:"1"`
	Code   string `json:"code,omitempty" minLength:"2"`
	Land   string `json:"land,omitempty" required:"false" pattern:"^[A-Z]{2}$"`
}

type itemsBody struct {
	Values []item `json:"values"`
}

func listing(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "probe", Method: http.MethodPost, Path: "/probe"},
		func(context.Context, *struct{ Body itemsBody }) (*probeOutput, error) {
			return &probeOutput{Body: probeBody{Value: "ok"}}, nil
		})
}

func assertFields(t *testing.T, body string, fields ...apperr.FieldError) string {
	t.Helper()
	logs := testutil.CaptureLogs(t)
	handler, _ := httpapi.New(version, listing)
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, probe, strings.NewReader(body))
	request.Header.Set("Content-Type", jsonType)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	assert.ElementsMatch(t, fields, decodeProblem(t, response).Errors)
	assert.NotContains(t, response.Body.String(), privateValue)
	assert.NotContains(t, logs.String(), privateValue)
	return logs.String()
}

func TestRegister(t *testing.T) {
	t.Run("reads a body as long as the server does", func(t *testing.T) {
		_, spec := httpapi.New(version, listing)

		assert.Equal(t, server.ReadTimeout, spec.Paths[probe].Post.BodyReadTimeout)
	})

	t.Run("keeps the timeout of an operation", func(t *testing.T) {
		_, spec := httpapi.New(version, func(api huma.API) {
			httpapi.Register(api, huma.Operation{
				OperationID: "probe", Method: http.MethodPost, Path: "/probe", BodyReadTimeout: time.Second,
			}, func(context.Context, *struct{ Body probeBody }) (*probeOutput, error) {
				return &probeOutput{}, nil
			})
		})

		assert.Equal(t, time.Second, spec.Paths[probe].Post.BodyReadTimeout)
	})
}

func TestFieldErrors(t *testing.T) {
	t.Run("missing property is located on itself", func(t *testing.T) {
		logs := assertFields(t, `{"values":[{"number":3}]}`,
			apperr.FieldError{Location: "body.values[0].key", Code: apperr.FieldRequired})

		assert.Contains(t, logs, "body.values[0].key: expected required property key to be present")
	})

	t.Run("missing property of the body", func(t *testing.T) {
		assertFields(t, `{}`, apperr.FieldError{Location: "body.values", Code: apperr.FieldRequired})
	})

	t.Run("below the minimum", func(t *testing.T) {
		assertFields(t, `{"values":[{"key":"a","number":1}]}`,
			apperr.FieldError{Location: "body.values[0].number", Code: apperr.FieldOutOfRange})
	})

	t.Run("above the maximum", func(t *testing.T) {
		assertFields(t, `{"values":[{"key":"a","number":6}]}`,
			apperr.FieldError{Location: "body.values[0].number", Code: apperr.FieldOutOfRange})
	})

	t.Run("above the maximum length", func(t *testing.T) {
		assertFields(t, `{"values":[{"key":"a","number":3,"label":"abcd"}]}`,
			apperr.FieldError{Location: "body.values[0].label", Code: apperr.FieldTooLong})
	})

	t.Run("empty text that needs one character", func(t *testing.T) {
		assertFields(t, `{"values":[{"key":"a","number":3,"title":""}]}`,
			apperr.FieldError{Location: "body.values[0].title", Code: apperr.FieldRequired})
	})

	t.Run("text shorter than a longer minimum", func(t *testing.T) {
		assertFields(t, `{"values":[{"key":"a","number":3,"code":"a"}]}`,
			apperr.FieldError{Location: "body.values[0].code", Code: apperr.FieldInvalid})
	})

	t.Run("empty text that needs a pattern", func(t *testing.T) {
		assertFields(t, `{"values":[{"key":"a","number":3,"land":""}]}`,
			apperr.FieldError{Location: "body.values[0].land", Code: apperr.FieldRequired})
	})

	t.Run("text that does not match a pattern", func(t *testing.T) {
		assertFields(t, `{"values":[{"key":"a","number":3,"land":"x"}]}`,
			apperr.FieldError{Location: "body.values[0].land", Code: apperr.FieldInvalid})
	})

	t.Run("wrong type does not echo the value", func(t *testing.T) {
		assertFields(t, `{"values":[{"key":"a","number":"`+privateValue+`"}]}`,
			apperr.FieldError{Location: "body.values[0].number", Code: apperr.FieldInvalid})
	})

	t.Run("unexpected property with dots is not echoed", func(t *testing.T) {
		assertFields(t, `{"values":[{"key":"a","number":3,"a.`+privateValue+`":1}]}`,
			apperr.FieldError{Location: "body.values[0]", Code: apperr.FieldInvalid})
	})

	t.Run("undecodable number is not logged", func(t *testing.T) {
		logs := assertFields(t, `{"values":[{"key":"a","number":1e400}]}`,
			apperr.FieldError{Location: "body", Code: apperr.FieldInvalid})

		assert.NotContains(t, logs, "1e400")
		assert.Contains(t, logs, "body: body not decodable")
	})
}
