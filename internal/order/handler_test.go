package order_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
	"github.com/Orfeo42/NoFreeLunch/internal/testutil"
)

const (
	ordersPath = "/api/v1/orders"
	orderPath  = "/api/v1/orders/1"

	newOrder = `{"customer_id":1,"date":"2026-03-10","expected_delivery_date":null,"notes":"","version":0,
		"lines":[{"id":null,"product_id":null,"description":"Widget","quantity":"2","unit":"pz",
		"net_unit_price":"1.5","vat_rate_id":1}]}`
	savedOrder = `{"id":1,"number":1,"year":2026,"customer_id":1,"customer_name":"Acme Example",
		"date":"2026-03-10","expected_delivery_date":null,"notes":"","status":"open","version":1,"actions":["cancel","edit","invoice"],
		"lines":[{"id":1,"product_id":null,"product_code":"","description":"Widget","quantity":"2","unit":"pz",
		"net_unit_price":"1.50","net_cents":300,"vat_rate":{"id":1,"percentage":"22",
		"description":"Aliquota ordinaria","exemption_reason":"","archived":false,"version":1},"invoiced_quantity":"0","remaining_quantity":"2"}],
		"totals":{"net_cents":300,"vat_cents":66,"gross_cents":366,"vat_summary":[{"vat_rate_id":1,
		"percentage":"22","description":"Aliquota ordinaria","taxable_cents":300,"vat_cents":66}]}}`
	listedOrders = `{"total":1,"items":[{"id":1,"number":1,"year":2026,"customer_id":1,
		"customer_name":"Acme Example","date":"2026-03-10","expected_delivery_date":null,"status":"open",
		"gross_cents":366}]}`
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
		assert.Equal(t, "list-orders", spec.Paths[ordersPath].Get.OperationID)
		assert.Equal(t, "create-order", spec.Paths[ordersPath].Post.OperationID)
		assert.Equal(t, "get-order", spec.Paths["/api/v1/orders/{id}"].Get.OperationID)
		assert.Equal(t, "update-order", spec.Paths["/api/v1/orders/{id}"].Put.OperationID)
		assert.Equal(t, "cancel-order", spec.Paths["/api/v1/orders/{id}/cancel"].Post.OperationID)
	})

	t.Run("creates, reads, lists, saves and cancels", func(t *testing.T) {
		reset(t, db)
		testutil.CaptureLogs(t)

		created := send(t, handler, http.MethodPost, ordersPath, newOrder)
		read := send(t, handler, http.MethodGet, orderPath, "")
		listed := send(t, handler, http.MethodGet, ordersPath+"?customer_id=1&from=2026-03-10&to=2026-03-10", "")
		saved := send(t, handler, http.MethodPut, orderPath, strings.Replace(newOrder, `"version":0`, `"version":1`, 1))
		cancelled := send(t, handler, http.MethodPost, orderPath+"/cancel", "")
		refused := send(t, handler, http.MethodPut, orderPath, strings.Replace(newOrder, `"version":0`, `"version":3`, 1))

		assertAnswer(t, created, http.StatusCreated, savedOrder)
		assertAnswer(t, read, http.StatusOK, savedOrder)
		assertAnswer(t, listed, http.StatusOK, listedOrders)
		assert.Equal(t, http.StatusOK, saved.Code)
		assert.Contains(t, cancelled.Body.String(), `"status":"cancelled"`)
		assert.Equal(t, http.StatusConflict, refused.Code)
		assert.Contains(t, refused.Body.String(), `"code":"order_not_open"`)
	})

	t.Run("lists what is left to invoice", func(t *testing.T) {
		reset(t, db)
		send(t, handler, http.MethodPost, ordersPath, newOrder)

		listed := send(t, handler, http.MethodGet, ordersPath+"?status=to_invoice", "")

		assertAnswer(t, listed, http.StatusOK, listedOrders)
	})

	t.Run("field problems", func(t *testing.T) {
		reset(t, db)
		testutil.CaptureLogs(t)

		response := send(t, handler, http.MethodPost, ordersPath, strings.Replace(newOrder, `"2"`, `"0"`, 1))

		assert.Equal(t, http.StatusUnprocessableEntity, response.Code)
		assert.Contains(t, response.Body.String(), `{"location":"body.lines[0].quantity","code":"out_of_range"}`)
	})

	t.Run("malformed filter date", func(t *testing.T) {
		testutil.CaptureLogs(t)

		response := send(t, handler, http.MethodGet, ordersPath+"?from=yesterday", "")

		assert.Contains(t, response.Body.String(), `{"location":"query.from","code":"invalid"}`)
	})

	t.Run("unknown order", func(t *testing.T) {
		testutil.CaptureLogs(t)

		response := send(t, handler, http.MethodGet, ordersPath+"/999", "")

		assert.Equal(t, http.StatusNotFound, response.Code)
	})
}
