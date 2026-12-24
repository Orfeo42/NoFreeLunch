package httpapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
	"github.com/Orfeo42/NoFreeLunch/internal/testutil"
)

type storedText struct {
	Text string `json:"text" db:"text"`
}

type nestedText struct {
	Inner storedText `json:"inner"`
}

func storing(db *sqlx.DB) httpapi.Registrar {
	return func(api huma.API) {
		httpapi.Register(api, huma.Operation{OperationID: "probe-query", Method: http.MethodGet, Path: "/probe"},
			func(ctx context.Context, input *struct {
				Text string `query:"text"`
			},
			) (*probeOutput, error) {
				if _, err := db.NamedExecContext(ctx, "SELECT CAST(:text AS text)", storedText{Text: input.Text}); err != nil {
					return nil, apperr.Wrap(err, "read by text")
				}
				return &probeOutput{Body: probeBody{Value: input.Text}}, nil
			})
		httpapi.Register(api, huma.Operation{OperationID: "probe-body", Method: http.MethodPost, Path: "/probe"},
			func(ctx context.Context, input *struct{ Body nestedText }) (*probeOutput, error) {
				if _, err := db.NamedExecContext(ctx, "SELECT CAST(:text AS text)", input.Body.Inner); err != nil {
					return nil, apperr.Wrap(err, "store text")
				}
				return &probeOutput{Body: probeBody{Value: input.Body.Inner.Text}}, nil
			})
		httpapi.Register(api, huma.Operation{OperationID: "probe-json", Method: http.MethodPut, Path: "/probe"},
			func(ctx context.Context, input *struct{ Body nestedText }) (*probeOutput, error) {
				document := storedText{Text: `{"text":"\u0000"}`}
				if _, err := db.NamedExecContext(ctx, "SELECT CAST(:text AS jsonb)", document); err != nil {
					return nil, apperr.Wrap(err, "store document")
				}
				return &probeOutput{Body: probeBody{Value: input.Body.Inner.Text}}, nil
			})
	}
}

func sendText(t *testing.T, handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", jsonType)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func assertUnstorable(t *testing.T, handler http.Handler, method, path, body, sqlState string) {
	t.Helper()
	logs := testutil.CaptureLogs(t)

	response := sendText(t, handler, method, path, body)

	assert.Equal(t, http.StatusUnprocessableEntity, response.Code)
	problem := decodeProblem(t, response)
	assert.Equal(t, apperr.ErrValidation, problem.Code)
	assert.Empty(t, problem.Errors)
	require.Equal(t, 1, strings.Count(logs.String(), "\n"))
	assert.Contains(t, logs.String(), `"level":"INFO"`)
	assert.Contains(t, logs.String(), `"sqlstate":"`+sqlState+`"`)
	assert.Regexp(t, `"origin":\["text_test\.go:\d+"\]`, logs.String())
	assert.NotContains(t, logs.String(), privateValue)
	assert.NotContains(t, logs.String(), "0x")
}

func assertReplaced(t *testing.T, handler http.Handler, text string) {
	t.Helper()

	response := sendText(t, handler, http.MethodPost, probe, `{"inner":{"text":"`+text+`"}}`)

	assert.Equal(t, http.StatusOK, response.Code)
	assert.Contains(t, response.Body.String(), "\ufffd")
}

func TestUnstorableText(t *testing.T) {
	handler, _ := httpapi.New(version, storing(testdb.New(t)))

	t.Run("NUL in a query value", func(t *testing.T) {
		assertUnstorable(t, handler, http.MethodGet, probe+"?text="+privateValue+"%00", "", "22021")
	})

	t.Run("invalid UTF-8 in a query value", func(t *testing.T) {
		assertUnstorable(t, handler, http.MethodGet, probe+"?text="+privateValue+"%ff%fe", "", "22021")
	})

	t.Run("NUL in a nested body text", func(t *testing.T) {
		assertUnstorable(t, handler, http.MethodPost, probe, `{"inner":{"text":"`+privateValue+`\u0000"}}`, "22021")
	})

	t.Run("NUL in a jsonb document", func(t *testing.T) {
		assertUnstorable(t, handler, http.MethodPut, probe, `{"inner":{"text":""}}`, "22P05")
	})

	t.Run("invalid UTF-8 in a body is replaced by the decoder", func(t *testing.T) {
		assertReplaced(t, handler, "a\xffb")
	})

	t.Run("lone surrogate in a body is replaced by the decoder", func(t *testing.T) {
		assertReplaced(t, handler, `a\ud800b`)
	})
}
