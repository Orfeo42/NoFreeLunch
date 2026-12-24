package vatrate_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
	"github.com/Orfeo42/NoFreeLunch/internal/testutil"
)

const (
	ratesPath = "/api/v1/vat-rates"
	ratePath  = "/api/v1/vat-rates/1"

	newRate     = `{"percentage":"22.00","description":"Ordinary","exemption_reason":"","version":0}`
	createdRate = `{"id":1,"percentage":"22","description":"Ordinary","exemption_reason":"","archived":false,"version":1}`
)

func send(t *testing.T, handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func assertAnswer(t *testing.T, response *httptest.ResponseRecorder, status int, body string) {
	t.Helper()
	assert.Equal(t, status, response.Code)
	assert.JSONEq(t, body, response.Body.String())
}

func TestRegister(t *testing.T) {
	db := testdb.New(t)
	handler, spec := httpapi.New("test", reset(t, db).Register)

	t.Run("documents the operations", func(t *testing.T) {
		assert.Equal(t, "list-vat-rates", spec.Paths[ratesPath].Get.OperationID)
		assert.Equal(t, "create-vat-rate", spec.Paths[ratesPath].Post.OperationID)
		assert.Equal(t, "get-vat-rate", spec.Paths[ratesPath+"/{id}"].Get.OperationID)
		assert.Equal(t, "update-vat-rate", spec.Paths[ratesPath+"/{id}"].Put.OperationID)
		assert.Equal(t, "archive-vat-rate", spec.Paths[ratesPath+"/{id}/archive"].Post.OperationID)
		assert.Equal(t, "restore-vat-rate", spec.Paths[ratesPath+"/{id}/restore"].Post.OperationID)
		assert.Equal(t, "string", spec.Components.Schemas.Map()["VatRate"].Properties["percentage"].Type)
	})

	t.Run("creates, reads, updates, archives and restores", func(t *testing.T) {
		reset(t, db)

		created := send(t, handler, http.MethodPost, ratesPath, newRate)
		got := send(t, handler, http.MethodGet, ratePath, "")
		updated := send(t, handler, http.MethodPut, ratePath, strings.Replace(newRate, `"version":0`, `"version":1`, 1))
		archived := send(t, handler, http.MethodPost, ratePath+"/archive", "")
		hidden := send(t, handler, http.MethodGet, ratesPath, "")
		restored := send(t, handler, http.MethodPost, ratePath+"/restore", "")
		listed := send(t, handler, http.MethodGet, ratesPath+"?status=all", "")

		assertAnswer(t, created, http.StatusCreated, createdRate)
		assertAnswer(t, got, http.StatusOK, createdRate)
		assert.Contains(t, updated.Body.String(), `"version":2`)
		assert.Contains(t, archived.Body.String(), `"archived":true`)
		assertAnswer(t, hidden, http.StatusOK, `{"items":[]}`)
		assert.Contains(t, restored.Body.String(), `"version":4`)
		assert.Contains(t, listed.Body.String(), `"id":1`)
	})

	t.Run("field problems", func(t *testing.T) {
		reset(t, db)
		testutil.CaptureLogs(t)

		response := send(t, handler, http.MethodPost, ratesPath, strings.Replace(newRate, "22.00", "0", 1))

		assert.Equal(t, http.StatusUnprocessableEntity, response.Code)
		assert.Contains(t, response.Body.String(), `{"location":"body.exemption_reason","code":"required"}`)
	})

	t.Run("unknown ids", func(t *testing.T) {
		reset(t, db)
		testutil.CaptureLogs(t)

		got := send(t, handler, http.MethodGet, ratePath, "")
		updated := send(t, handler, http.MethodPut, ratePath, newRate)
		archived := send(t, handler, http.MethodPost, ratePath+"/archive", "")
		restored := send(t, handler, http.MethodPost, ratePath+"/restore", "")

		assert.Equal(t, http.StatusNotFound, got.Code)
		assert.Equal(t, http.StatusNotFound, updated.Code)
		assert.Equal(t, http.StatusNotFound, archived.Code)
		assert.Equal(t, http.StatusNotFound, restored.Code)
	})

	t.Run("answers a problem when the database is gone", func(t *testing.T) {
		testutil.CaptureLogs(t)
		closed := testdb.New(t)
		broken, _ := httpapi.New("test", reset(t, closed).Register)
		require.NoError(t, closed.Close())

		list := send(t, broken, http.MethodGet, ratesPath, "")
		created := send(t, broken, http.MethodPost, ratesPath, newRate)

		assert.Equal(t, http.StatusInternalServerError, list.Code)
		assert.Equal(t, http.StatusInternalServerError, created.Code)
	})
}
