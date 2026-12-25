package stock_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/product"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
	"github.com/Orfeo42/NoFreeLunch/internal/testutil"
)

const (
	stockPath     = "/api/v1/stock"
	levelPath     = "/api/v1/products/1/stock"
	movementsPath = "/api/v1/products/1/stock-movements"

	newLoad     = `{"kind":"load","date":"2026-03-10","quantity":"2.5","reason":""}`
	loadedLevel = `{"id":1,"code":"A","name":"Alpha","unit":"pz","on_hand":"2.5","promised":"0",` +
		`"available":"2.5","minimum_quantity":"3","below_minimum":true,"below_zero":false,"archived":false}`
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
		assert.Equal(t, "list-stock", spec.Paths[stockPath].Get.OperationID)
		assert.Equal(t, "get-product-stock", spec.Paths["/api/v1/products/{id}/stock"].Get.OperationID)
		assert.Equal(t, "list-stock-movements", spec.Paths["/api/v1/products/{id}/stock-movements"].Get.OperationID)
		assert.Equal(t, "create-stock-movement", spec.Paths["/api/v1/products/{id}/stock-movements"].Post.OperationID)
	})

	t.Run("records and reads stock", func(t *testing.T) {
		reset(t, db)
		add(t, db, "A", "Alpha", "3")

		created := send(t, handler, http.MethodPost, movementsPath, newLoad)
		level := send(t, handler, http.MethodGet, levelPath, "")
		listed := send(t, handler, http.MethodGet, stockPath+"?below_minimum=true&sort=on_hand&direction=desc", "")
		movements := send(t, handler, http.MethodGet, movementsPath, "")

		assertAnswer(t, created, http.StatusCreated, loadedLevel)
		assertAnswer(t, level, http.StatusOK, loadedLevel)
		assertAnswer(t, listed, http.StatusOK, `{"items":[`+loadedLevel+`],"total":1}`)
		assert.Contains(t, movements.Body.String(),
			`{"id":1,"kind":"load","date":"2026-03-10","quantity":"2.5","reason":"","recorded_at":"`)
		assert.Contains(t, movements.Body.String(), `"invoice_id":null,"invoice_number":null,"invoice_year":null,"invoice_number_mark":""}`)
		assert.Contains(t, movements.Body.String(), `"total":1`)
	})

	t.Run("field problems", func(t *testing.T) {
		reset(t, db)
		add(t, db, "A", "Alpha", "")
		testutil.CaptureLogs(t)

		response := send(t, handler, http.MethodPost, movementsPath,
			strings.Replace(newLoad, `"2.5"`, `"-2.5"`, 1))

		assert.Equal(t, http.StatusUnprocessableEntity, response.Code)
		assert.Contains(t, response.Body.String(), `{"location":"body.quantity","code":"invalid"}`)
	})

	t.Run("malformed date", func(t *testing.T) {
		testutil.CaptureLogs(t)

		response := send(t, handler, http.MethodPost, movementsPath,
			strings.Replace(newLoad, "2026-03-10", "10/03/2026", 1))

		assert.Contains(t, response.Body.String(), `{"location":"body.date","code":"invalid"}`)
	})

	t.Run("a sale cannot be recorded by hand", func(t *testing.T) {
		testutil.CaptureLogs(t)

		response := send(t, handler, http.MethodPost, movementsPath,
			strings.Replace(newLoad, `"load"`, `"sale"`, 1))

		assert.Contains(t, response.Body.String(), `{"location":"body.kind","code":"invalid"}`)
	})

	t.Run("untracked product", func(t *testing.T) {
		reset(t, db)
		addUntracked(t, db, product.KindService)
		testutil.CaptureLogs(t)

		response := send(t, handler, http.MethodPost, movementsPath, newLoad)

		assertAnswer(t, response, http.StatusConflict, `{"title":"Conflict","status":409,"code":"conflict"}`)
	})

	t.Run("unknown ids", func(t *testing.T) {
		reset(t, db)
		testutil.CaptureLogs(t)

		level := send(t, handler, http.MethodGet, levelPath, "")
		movements := send(t, handler, http.MethodGet, movementsPath, "")
		created := send(t, handler, http.MethodPost, movementsPath, newLoad)

		assert.Equal(t, http.StatusNotFound, level.Code)
		assert.Equal(t, http.StatusNotFound, movements.Code)
		assert.Equal(t, http.StatusNotFound, created.Code)
	})

	t.Run("answers a problem when the database is gone", func(t *testing.T) {
		testutil.CaptureLogs(t)
		closed := testdb.New(t)
		broken, _ := httpapi.New("test", reset(t, closed).Register)
		require.NoError(t, closed.Close())

		list := send(t, broken, http.MethodGet, stockPath, "")

		assert.Equal(t, http.StatusInternalServerError, list.Code)
	})
}
