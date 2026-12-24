package invoice_test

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
	invoicesPath = "/api/v1/invoices"
	invoicePath  = "/api/v1/invoices/1"

	newInvoice = `{"order_id":null,"customer_id":1,"date":"2026-03-10","due_date":"2026-04-09","notes":"",
		"version":0,"lines":[{"id":null,"order_line_id":null,"product_id":null,"description":"Widget",
		"quantity":"2","unit":"pz","net_unit_price":"1.5","vat_rate_id":1}]}`
	savedInvoice = `{"id":1,"order_id":null,"order_number":null,"order_year":null,"customer_id":1,
		"customer_name":"Acme Example","date":"2026-03-10","due_date":"2026-04-09","status":"draft","notes":"",
		"version":1,"lines":[{"id":1,"order_line_id":null,"product_id":null,"product_code":"",
		"description":"Widget","quantity":"2","unit":"pz","net_unit_price":"1.50","net_cents":300,
		"vat_rate":{"id":1,"percentage":"22","description":"Aliquota ordinaria","exemption_reason":"",
		"archived":false,"version":1}}],"totals":{"net_cents":300,"vat_cents":66,"gross_cents":366,
		"vat_summary":[{"vat_rate_id":1,"percentage":"22","description":"Aliquota ordinaria",
		"taxable_cents":300,"vat_cents":66}]},"number":null,"year":null,"issued_at":null,"cancelled_at":null,
		"cancel_reason":"","company":null,"customer":null}`
	listedInvoices = `{"total":1,"items":[{"id":1,"order_id":null,"order_number":null,"order_year":null,
		"customer_id":1,"customer_name":"Acme Example","date":"2026-03-10","due_date":"2026-04-09",
		"status":"draft","gross_cents":366,"number":null,"year":null}]}`
)

func send(t *testing.T, handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestRegister(t *testing.T) {
	db := testdb.New(t)
	handler, spec := httpapi.New("test", reset(t, db).Register)

	t.Run("documents the operations", func(t *testing.T) {
		assert.Equal(t, "list-invoices", spec.Paths[invoicesPath].Get.OperationID)
		assert.Equal(t, "create-invoice", spec.Paths[invoicesPath].Post.OperationID)
		assert.Equal(t, "get-invoice", spec.Paths["/api/v1/invoices/{id}"].Get.OperationID)
		assert.Equal(t, "update-invoice", spec.Paths["/api/v1/invoices/{id}"].Put.OperationID)
		assert.Equal(t, "delete-invoice", spec.Paths["/api/v1/invoices/{id}"].Delete.OperationID)
		assert.Equal(t, "list-invoiceable-lines",
			spec.Paths["/api/v1/orders/{id}/invoiceable-lines"].Get.OperationID)
		assert.Equal(t, "get-proposed-due-date", spec.Paths["/api/v1/proposed-due-date"].Get.OperationID)
		assert.Equal(t, "issue-invoice", spec.Paths["/api/v1/invoices/{id}/issue"].Post.OperationID)
		assert.Equal(t, "cancel-invoice", spec.Paths["/api/v1/invoices/{id}/cancel"].Post.OperationID)
		assert.Equal(t, "get-next-invoice-number", spec.Paths["/api/v1/next-invoice-number"].Get.OperationID)
		assert.Contains(t, spec.Components.Schemas.Map(), "StockShortages")
		company := spec.Components.Schemas.Map()["Invoice"].Properties["company"]
		assert.Equal(t, "#/components/schemas/InvoiceCompany", company.AnyOf[0].Ref)
		assert.Equal(t, "null", company.AnyOf[1].Type)
	})

	t.Run("creates, reads, lists, saves and deletes", func(t *testing.T) {
		reset(t, db)
		testutil.CaptureLogs(t)

		created := send(t, handler, http.MethodPost, invoicesPath, newInvoice)
		read := send(t, handler, http.MethodGet, invoicePath, "")
		listed := send(t, handler, http.MethodGet, invoicesPath+"?customer_id=1&status=draft&sort=due_date", "")
		saved := send(t, handler, http.MethodPut, invoicePath,
			strings.Replace(newInvoice, `"version":0`, `"version":1`, 1))
		deleted := send(t, handler, http.MethodDelete, invoicePath, "")
		again := send(t, handler, http.MethodDelete, invoicePath, "")

		assert.Equal(t, http.StatusCreated, created.Code)
		assert.JSONEq(t, savedInvoice, created.Body.String())
		assert.JSONEq(t, savedInvoice, read.Body.String())
		assert.JSONEq(t, listedInvoices, listed.Body.String())
		assert.Equal(t, http.StatusOK, saved.Code)
		assert.Equal(t, http.StatusNoContent, deleted.Code)
		assert.Empty(t, deleted.Body.String())
		assert.Equal(t, http.StatusNotFound, again.Code)
	})

	t.Run("fills in a due date left empty", func(t *testing.T) {
		reset(t, db)

		created := send(t, handler, http.MethodPost, invoicesPath,
			strings.Replace(newInvoice, `"due_date":"2026-04-09"`, `"due_date":null`, 1))

		assert.Equal(t, http.StatusCreated, created.Code)
		assert.JSONEq(t, savedInvoice, created.Body.String())
	})

	t.Run("proposes a due date", func(t *testing.T) {
		reset(t, db)
		testutil.CaptureLogs(t)

		proposed := send(t, handler, http.MethodGet, "/api/v1/proposed-due-date?customer_id=1&date=2026-03-10", "")
		unknown := send(t, handler, http.MethodGet, "/api/v1/proposed-due-date?customer_id=999&date=2026-03-10", "")
		missing := send(t, handler, http.MethodGet, "/api/v1/proposed-due-date", "")

		assert.JSONEq(t, `{"due_date":"2026-04-09","days":30,"source":"default"}`, proposed.Body.String())
		assert.Equal(t, http.StatusNotFound, unknown.Code)
		assert.Equal(t, http.StatusUnprocessableEntity, missing.Code)
		assert.Contains(t, missing.Body.String(), `{"location":"query.customer_id","code":"required"}`)
		assert.Contains(t, missing.Body.String(), `{"location":"query.date","code":"required"}`)
	})

	t.Run("lists the invoiceable lines of an order", func(t *testing.T) {
		reset(t, db)
		testutil.CaptureLogs(t)
		source := place(t, db, ordered("10"))
		create(t, newService(db), from(source, linked(source.Lines[0], "4")))

		fresh := send(t, handler, http.MethodGet, "/api/v1/orders/1/invoiceable-lines", "")
		editing := send(t, handler, http.MethodGet, "/api/v1/orders/1/invoiceable-lines?invoice_id=1", "")
		unknown := send(t, handler, http.MethodGet, "/api/v1/orders/999/invoiceable-lines", "")

		assert.JSONEq(t, `{"items":[{"order_line_id":1,"available_quantity":"6"}]}`, fresh.Body.String())
		assert.JSONEq(t, `{"items":[{"order_line_id":1,"available_quantity":"10"}]}`, editing.Body.String())
		assert.Equal(t, http.StatusNotFound, unknown.Code)
	})

	t.Run("issues and cancels", func(t *testing.T) {
		ready(t, db)
		testutil.CaptureLogs(t)
		send(t, handler, http.MethodPost, invoicesPath, newInvoice)

		proposed := send(t, handler, http.MethodGet, "/api/v1/next-invoice-number?year=2026", "")
		short := send(t, handler, http.MethodGet, invoicePath+"/stock-shortages", "")
		early := send(t, handler, http.MethodPost, invoicePath+"/cancel", `{"reason":"no","version":1}`)
		issued := send(t, handler, http.MethodPost, invoicePath+"/issue", `{"number":1,"version":1}`)
		again := send(t, handler, http.MethodPost, invoicePath+"/issue", `{"number":2,"version":2}`)
		deleted := send(t, handler, http.MethodDelete, invoicePath, "")
		cancelled := send(t, handler, http.MethodPost, invoicePath+"/cancel", `{"reason":"no","version":2}`)

		assert.JSONEq(t, `{"year":2026,"number":1}`, proposed.Body.String())
		assert.JSONEq(t, `{"items":[]}`, short.Body.String())
		assert.Equal(t, http.StatusConflict, early.Code)
		assert.Contains(t, early.Body.String(), `"code":"invoice_not_issued"`)
		assert.Equal(t, http.StatusOK, issued.Code)
		assert.Contains(t, issued.Body.String(), `"status":"issued"`)
		assert.Contains(t, issued.Body.String(), `"company":{"name":"Example Seller"`)
		assert.NotContains(t, issued.Body.String(), "logo_media_type")
		assert.Equal(t, http.StatusConflict, again.Code)
		assert.Contains(t, again.Body.String(), `"code":"invoice_not_draft"`)
		assert.Contains(t, deleted.Body.String(), `"code":"invoice_not_draft"`)
		assert.Equal(t, http.StatusOK, cancelled.Code)
		assert.Contains(t, cancelled.Body.String(), `"status":"cancelled"`)
		assert.Contains(t, cancelled.Body.String(), `"cancel_reason":"no"`)
	})

	t.Run("refused inputs", func(t *testing.T) {
		testutil.CaptureLogs(t)

		number := send(t, handler, http.MethodPost, invoicePath+"/issue", `{"number":1000000000,"version":1}`)
		reason := send(t, handler, http.MethodPost, invoicePath+"/cancel", `{"reason":"","version":1}`)
		year := send(t, handler, http.MethodGet, "/api/v1/next-invoice-number", "")

		assert.Contains(t, number.Body.String(), `{"location":"body.number","code":"out_of_range"}`)
		assert.Contains(t, reason.Body.String(), `{"location":"body.reason","code":"required"}`)
		assert.Equal(t, http.StatusUnprocessableEntity, year.Code)
	})

	t.Run("field problems", func(t *testing.T) {
		reset(t, db)
		testutil.CaptureLogs(t)

		response := send(t, handler, http.MethodPost, invoicesPath, strings.Replace(newInvoice, `"2"`, `"0"`, 1))

		assert.Equal(t, http.StatusUnprocessableEntity, response.Code)
		assert.Contains(t, response.Body.String(), `{"location":"body.lines[0].quantity","code":"out_of_range"}`)
	})
}
