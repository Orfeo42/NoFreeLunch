package httpapi_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/stretchr/testify/assert"

	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/testutil"
)

const (
	ownOrigin   = "http://app.example"
	otherOrigin = "https://other.example"
)

func countingWrites(calls *int) httpapi.Registrar {
	return func(api huma.API) {
		httpapi.Register(api, huma.Operation{OperationID: "write", Method: http.MethodPost, Path: "/probe"},
			func(context.Context, *struct{}) (*probeOutput, error) {
				*calls++
				return &probeOutput{Body: probeBody{Value: "ok"}}, nil
			})
		httpapi.Register(api, huma.Operation{OperationID: "read", Method: http.MethodGet, Path: "/probe"},
			func(context.Context, *struct{}) (*probeOutput, error) {
				return &probeOutput{Body: probeBody{Value: "ok"}}, nil
			})
	}
}

func sendFrom(t *testing.T, method, origin, site string, body io.Reader) (*httptest.ResponseRecorder, int) {
	t.Helper()
	calls := 0
	handler, _ := httpapi.New(version, countingWrites(&calls))
	request := httptest.NewRequestWithContext(t.Context(), method, ownOrigin+probe, body)
	if origin != "" {
		request.Header.Set("Origin", origin)
	}
	if site != "" {
		request.Header.Set("Sec-Fetch-Site", site)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder, calls
}

func TestCrossSiteWrites(t *testing.T) {
	t.Run("without a body are refused and logged", func(t *testing.T) {
		logs := testutil.CaptureLogs(t)

		response, calls := sendFrom(t, http.MethodPost, otherOrigin, "cross-site", nil)

		assert.Equal(t, http.StatusForbidden, response.Code)
		assert.Contains(t, response.Body.String(), `"code":"forbidden"`)
		assert.Zero(t, calls)
		assert.Contains(t, logs.String(), `"path":"`+probe+`"`)
		assert.Contains(t, logs.String(), `"origin":"`+otherOrigin+`"`)
	})

	t.Run("with a body are refused", func(t *testing.T) {
		response, calls := sendFrom(t, http.MethodPost, otherOrigin, "cross-site", strings.NewReader("{}"))

		assert.Equal(t, http.StatusForbidden, response.Code)
		assert.Zero(t, calls)
	})

	t.Run("from a sibling host are refused", func(t *testing.T) {
		response, calls := sendFrom(t, http.MethodPost, "http://other.app.example", "same-site", nil)

		assert.Equal(t, http.StatusForbidden, response.Code)
		assert.Zero(t, calls)
	})

	t.Run("from a browser that sends only the origin are refused", func(t *testing.T) {
		response, calls := sendFrom(t, http.MethodPost, otherOrigin, "", nil)

		assert.Equal(t, http.StatusForbidden, response.Code)
		assert.Zero(t, calls)
	})

	t.Run("reading stays possible", func(t *testing.T) {
		response, _ := sendFrom(t, http.MethodGet, otherOrigin, "cross-site", nil)

		assert.Equal(t, http.StatusOK, response.Code)
	})

	t.Run("the own interface can write", func(t *testing.T) {
		response, calls := sendFrom(t, http.MethodPost, ownOrigin, "same-origin", nil)

		assert.Equal(t, http.StatusOK, response.Code)
		assert.Equal(t, 1, calls)
	})

	t.Run("the own interface can write without fetch metadata", func(t *testing.T) {
		response, calls := sendFrom(t, http.MethodPost, ownOrigin, "", nil)

		assert.Equal(t, http.StatusOK, response.Code)
		assert.Equal(t, 1, calls)
	})

	t.Run("clients that are not browsers can write", func(t *testing.T) {
		response, calls := sendFrom(t, http.MethodPost, "", "", nil)

		assert.Equal(t, http.StatusOK, response.Code)
		assert.Equal(t, 1, calls)
	})
}
