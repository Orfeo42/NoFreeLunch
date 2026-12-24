package product_test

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
	productsPath = "/api/v1/products"
	productPath  = "/api/v1/products/1"

	newProduct = `{"code":"AB-1","name":"Widget","description":"","unit":"pz","net_unit_price":"0.29",` +
		`"vat_rate_id":1,"kind":"goods","track_stock":true,"version":0,` +
		`"minimum_quantity":null}`
	createdProduct = `{"id":1,"code":"AB-1","name":"Widget","description":"","unit":"pz","net_unit_price":"0.29",` +
		`"vat_rate":{"id":1,"percentage":"22","description":"Aliquota ordinaria","exemption_reason":"",` +
		`"archived":false,"version":1},"kind":"goods","track_stock":true,"archived":false,"version":1,` +
		`"minimum_quantity":null}`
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
		assert.Equal(t, "list-products", spec.Paths[productsPath].Get.OperationID)
		assert.Equal(t, "create-product", spec.Paths[productsPath].Post.OperationID)
		assert.Equal(t, "get-product", spec.Paths[productsPath+"/{id}"].Get.OperationID)
		assert.Equal(t, "update-product", spec.Paths[productsPath+"/{id}"].Put.OperationID)
		assert.Equal(t, "archive-product", spec.Paths[productsPath+"/{id}/archive"].Post.OperationID)
		assert.Equal(t, "restore-product", spec.Paths[productsPath+"/{id}/restore"].Post.OperationID)
		assert.Len(t, spec.Paths[productsPath].Get.Parameters, 6)
	})

	t.Run("creates, reads, updates, archives and restores", func(t *testing.T) {
		reset(t, db)

		created := send(t, handler, http.MethodPost, productsPath, newProduct)
		got := send(t, handler, http.MethodGet, productPath, "")
		listed := send(t, handler, http.MethodGet, productsPath+"?search=widg", "")
		updated := send(t, handler, http.MethodPut, productPath,
			strings.Replace(newProduct, `"version":0`, `"version":1`, 1))
		archived := send(t, handler, http.MethodPost, productPath+"/archive", "")
		hidden := send(t, handler, http.MethodGet, productsPath, "")
		restored := send(t, handler, http.MethodPost, productPath+"/restore", "")

		assertAnswer(t, created, http.StatusCreated, createdProduct)
		assertAnswer(t, got, http.StatusOK, createdProduct)
		assertAnswer(t, listed, http.StatusOK, `{"items":[`+createdProduct+`],"total":1}`)
		assert.Contains(t, updated.Body.String(), `"version":2`)
		assert.Contains(t, archived.Body.String(), `"archived":true`)
		assertAnswer(t, hidden, http.StatusOK, `{"items":[],"total":0}`)
		assert.Contains(t, restored.Body.String(), `"version":4`)
	})

	t.Run("field problems", func(t *testing.T) {
		reset(t, db)
		testutil.CaptureLogs(t)

		response := send(t, handler, http.MethodPost, productsPath,
			strings.Replace(newProduct, `"0.29"`, `"1e3"`, 1))

		assert.Equal(t, http.StatusUnprocessableEntity, response.Code)
		assert.Contains(t, response.Body.String(), `{"location":"body.net_unit_price","code":"invalid"}`)
	})

	t.Run("unknown sort order", func(t *testing.T) {
		testutil.CaptureLogs(t)

		response := send(t, handler, http.MethodGet, productsPath+"?sort=unit", "")

		assert.Contains(t, response.Body.String(), `{"location":"query.sort","code":"invalid"}`)
	})

	t.Run("search above the limit", func(t *testing.T) {
		testutil.CaptureLogs(t)

		response := send(t, handler, http.MethodGet, productsPath+"?search="+strings.Repeat("a", 101), "")

		assert.Contains(t, response.Body.String(), `{"location":"query.search","code":"too_long"}`)
	})

	t.Run("unknown ids", func(t *testing.T) {
		reset(t, db)
		testutil.CaptureLogs(t)

		got := send(t, handler, http.MethodGet, productPath, "")
		updated := send(t, handler, http.MethodPut, productPath, newProduct)
		archived := send(t, handler, http.MethodPost, productPath+"/archive", "")
		restored := send(t, handler, http.MethodPost, productPath+"/restore", "")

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

		list := send(t, broken, http.MethodGet, productsPath, "")
		created := send(t, broken, http.MethodPost, productsPath, newProduct)

		assert.Equal(t, http.StatusInternalServerError, list.Code)
		assert.Equal(t, http.StatusInternalServerError, created.Code)
	})
}
