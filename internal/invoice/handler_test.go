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

	descriptionTooLong = 101

	newInvoice = `{"order_id":null,"customer_id":1,"date":"2026-03-10","due_date":"2026-04-09","notes":"",
		"version":0,"kind":"invoice","credited_invoice_id":null,
		"lines":[{"id":null,"order_line_id":null,"product_id":null,"description":"Widget",
		"quantity":"2","unit":"pz","net_unit_price":"1.5","vat_rate_id":1,"credited_line_id":null,
		"returned":false}]}`
	savedInvoice = `{"id":1,"order_id":null,"order_number":null,"order_year":null,"customer_id":1,
		"customer_name":"Acme Example","date":"2026-03-10","due_date":"2026-04-09","status":"draft","notes":"",
		"version":1,"lines":[{"id":1,"order_line_id":null,"product_id":null,"product_code":"",
		"credited_line_id":null,"returned":false,
		"description":"Widget","quantity":"2","unit":"pz","net_unit_price":"1.50","net_cents":300,
		"vat_rate":{"id":1,"percentage":"22","description":"Aliquota ordinaria","exemption_reason":"",
		"archived":false,"version":1}}],"totals":{"net_cents":300,"vat_cents":66,"gross_cents":366,
		"vat_summary":[{"vat_rate_id":1,"percentage":"22","description":"Aliquota ordinaria",
		"taxable_cents":300,"vat_cents":66}]},"gross_cents":366,"number":null,"year":null,"issued_at":null,"cancelled_at":null,
		"cancel_reason":"","company":null,"customer":null,"paid_cents":0,"owed_cents":0,"payment_status":null,
		"payments":[],"kind":"invoice","credited_invoice":null,"credit_notes":[],"cancel_block":null,"actions":["delete","edit","issue"],"credited_cents":0,
		"credit_uses":[],"number_mark":"","imported":false}`
	listedInvoices = `{"total":1,"gross_cents":0,"owed_cents":0,"items":[{"id":1,"order_id":null,"order_number":null,"order_year":null,
		"customer_id":1,"customer_name":"Acme Example","date":"2026-03-10","due_date":"2026-04-09",
		"status":"draft","gross_cents":366,"number":null,"year":null,"owed_cents":0,"payment_status":null,
		"kind":"invoice","number_mark":"","imported":false}]}`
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
		assert.Equal(t, "list-numberings", spec.Paths["/api/v1/numberings"].Get.OperationID)
		assert.Equal(t, "create-numbering", spec.Paths["/api/v1/numberings"].Post.OperationID)
		assert.Equal(t, "get-numbering", spec.Paths["/api/v1/numberings/{id}"].Get.OperationID)
		assert.Equal(t, "update-numbering", spec.Paths["/api/v1/numberings/{id}"].Put.OperationID)
		assert.Equal(t, "archive-numbering", spec.Paths["/api/v1/numberings/{id}/archive"].Post.OperationID)
		assert.Equal(t, "restore-numbering", spec.Paths["/api/v1/numberings/{id}/restore"].Post.OperationID)
		assert.Equal(t, "set-default-numbering", spec.Paths["/api/v1/numberings/{id}/default"].Post.OperationID)
		assert.Contains(t, spec.Components.Schemas.Map(), "StockShortages")
		company := spec.Components.Schemas.Map()["Invoice"].Properties["company"]
		assert.Equal(t, "#/components/schemas/InvoiceCompany", company.AnyOf[0].Ref)
		assert.Equal(t, "null", company.AnyOf[1].Type)
		assert.Equal(t, "create-payment", spec.Paths["/api/v1/invoices/{id}/payments"].Post.OperationID)
		assert.Equal(t, "reverse-payment", spec.Paths["/api/v1/payments/{id}/reverse"].Post.OperationID)
		assert.Equal(t, "get-customer-balance", spec.Paths["/api/v1/customers/{id}/balance"].Get.OperationID)
		block := spec.Components.Schemas.Map()["Invoice"].Properties["cancel_block"]
		assert.Equal(t, []any{"credit_notes", "credit_used", "credits", "payments", nil}, block.Enum)
		assert.True(t, block.Nullable)
		allowed := spec.Components.Schemas.Map()["Invoice"].Properties["actions"]
		assert.False(t, allowed.Nullable)
		assert.Equal(t, []any{
			"cancel", "create_credit_note", "delete", "edit", "issue", "record_payment", "use_credit",
		}, allowed.Items.Enum)
		assert.Contains(t, spec.Components.Schemas.Map()["Invoice"].Required, "actions")
		assert.NotContains(t, spec.Components.Schemas.Map()["Invoice"].Properties, "can_credit")
		proposal := spec.Components.Schemas.Map()["CreditableLine"].Properties["proposal"]
		assert.Equal(t, "#/components/schemas/Proposal", proposal.AnyOf[0].Ref)
		assert.Equal(t, "get-creditable", spec.Paths["/api/v1/invoices/{id}/creditable"].Get.OperationID)
		assert.Equal(t, "create-credit-use", spec.Paths["/api/v1/invoices/{id}/credit-uses"].Post.OperationID)
		assert.Equal(t, "reverse-credit-use", spec.Paths["/api/v1/credit-uses/{id}/reverse"].Post.OperationID)
		credited := spec.Components.Schemas.Map()["Invoice"].Properties["credited_invoice"]
		assert.Equal(t, "#/components/schemas/CreditedInvoice", credited.AnyOf[0].Ref)
		for _, name := range []string{"Invoice", "InvoiceSummary"} {
			status := spec.Components.Schemas.Map()[name].Properties["payment_status"]
			assert.True(t, status.Nullable)
			assert.Equal(t, []any{"overdue", "paid", "partly_paid", "unpaid", "credit_left", nil}, status.Enum)
		}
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

	t.Run("answers an empty list of actions", func(t *testing.T) {
		reset(t, db)
		testutil.CaptureLogs(t)
		service := ready(t, db)
		made := issued(t, service, 1)
		cancel(t, service, made.ID)

		read := send(t, handler, http.MethodGet, invoicePath, "")

		assert.Equal(t, http.StatusOK, read.Code)
		assert.Contains(t, read.Body.String(), `"actions":[]`)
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

		assert.JSONEq(t, `{"due_date":"2026-04-09","days":30,"end_of_month":false,"source":"default"}`, proposed.Body.String())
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

		short := send(t, handler, http.MethodGet, invoicePath+"/stock-shortages", "")
		early := send(t, handler, http.MethodPost, invoicePath+"/cancel", `{"reason":"no","version":1}`)
		issued := send(t, handler, http.MethodPost, invoicePath+"/issue", `{"number":1,"numbering_id":1,"version":1}`)
		again := send(t, handler, http.MethodPost, invoicePath+"/issue", `{"number":2,"numbering_id":1,"version":2}`)
		deleted := send(t, handler, http.MethodDelete, invoicePath, "")
		cancelled := send(t, handler, http.MethodPost, invoicePath+"/cancel", `{"reason":"no","version":2}`)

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

	t.Run("manages numberings", func(t *testing.T) {
		seeded(t, db)
		testutil.CaptureLogs(t)
		body := `{"mark":"PA","description":"Public","version":0}`
		added := `{"id":4,"mark":"PA","description":"Public","default":false,"archived":false,"used":false,"next_number":1,"version":1}`
		path := "/api/v1/numberings/4"

		created := send(t, handler, http.MethodPost, "/api/v1/numberings", body)
		got := send(t, handler, http.MethodGet, path, "")
		saved := send(t, handler, http.MethodPut, path, strings.Replace(body, `"version":0`, `"version":1`, 1))
		archived := send(t, handler, http.MethodPost, path+"/archive", "")
		active := send(t, handler, http.MethodGet, "/api/v1/numberings?year=2025", "")
		restored := send(t, handler, http.MethodPost, path+"/restore", "")
		required := send(t, handler, http.MethodPost, "/api/v1/numberings/1/archive", "")
		taken := send(t, handler, http.MethodPost, "/api/v1/numberings", body)
		unknown := send(t, handler, http.MethodGet, "/api/v1/numberings/999", "")

		assert.Equal(t, http.StatusCreated, created.Code)
		assert.JSONEq(t, added, created.Body.String())
		assert.JSONEq(t, added, got.Body.String())
		assert.Contains(t, saved.Body.String(), `"version":2`)
		assert.Contains(t, archived.Body.String(), `"archived":true`)
		assert.Contains(t, active.Body.String(), `"year":2025,"items":[{"id":1,"mark":""`)
		assert.NotContains(t, active.Body.String(), `"mark":"PA"`)
		assert.Contains(t, restored.Body.String(), `"version":4`)
		assert.Equal(t, http.StatusConflict, required.Code)
		assert.Contains(t, required.Body.String(), `"code":"default_required"`)
		assert.Contains(t, taken.Body.String(), `{"location":"body.mark","code":"already_used"}`)
		assert.Equal(t, http.StatusNotFound, unknown.Code)
	})

	t.Run("sets the default numbering", func(t *testing.T) {
		seeded(t, db)
		testutil.CaptureLogs(t)

		chosen := send(t, handler, http.MethodPost, "/api/v1/numberings/2/default", "")
		archived := send(t, handler, http.MethodPost, "/api/v1/numberings/1/archive", "")
		refused := send(t, handler, http.MethodPost, "/api/v1/numberings/1/default", "")
		unknown := send(t, handler, http.MethodPost, "/api/v1/numberings/999/default", "")

		assert.Equal(t, http.StatusOK, chosen.Code)
		assert.Contains(t, chosen.Body.String(), `"default":true`)
		assert.Contains(t, archived.Body.String(), `"archived":true`)
		assert.Equal(t, http.StatusConflict, refused.Code)
		assert.Contains(t, refused.Body.String(), `"code":"default_archived"`)
		assert.Equal(t, http.StatusNotFound, unknown.Code)
	})

	t.Run("refused numbering inputs", func(t *testing.T) {
		testutil.CaptureLogs(t)

		long := send(t, handler, http.MethodPost, "/api/v1/numberings",
			`{"mark":"aaaaaaaaaaaaaaaaaaaaa","description":"`+strings.Repeat("a", descriptionTooLong)+`","version":0}`)
		missing := send(t, handler, http.MethodPut, "/api/v1/numberings/1", `{}`)
		year := send(t, handler, http.MethodGet, "/api/v1/numberings?year=1999", "")

		assert.Contains(t, long.Body.String(), `{"location":"body.mark","code":"too_long"}`)
		assert.Contains(t, long.Body.String(), `{"location":"body.description","code":"too_long"}`)
		assert.Contains(t, missing.Body.String(), `{"location":"body.mark","code":"required"}`)
		assert.Contains(t, year.Body.String(), `{"location":"query.year","code":"out_of_range"}`)
	})

	t.Run("issues in a numbering", func(t *testing.T) {
		seeded(t, db)
		testutil.CaptureLogs(t)
		send(t, handler, http.MethodPost, invoicesPath, newInvoice)

		refused := send(t, handler, http.MethodPost, invoicePath+"/issue",
			`{"number":12,"numbering_id":999,"version":1}`)
		issued := send(t, handler, http.MethodPost, invoicePath+"/issue",
			`{"number":12,"numbering_id":2,"version":1}`)

		assert.Contains(t, refused.Body.String(), `{"location":"body.numbering_id","code":"invalid"}`)
		assert.Equal(t, http.StatusOK, issued.Code)
		assert.Contains(t, issued.Body.String(), `"number_mark":"E"`)
	})

	t.Run("refused inputs", func(t *testing.T) {
		testutil.CaptureLogs(t)

		number := send(t, handler, http.MethodPost, invoicePath+"/issue", `{"number":1000000000,"numbering_id":1,"version":1}`)
		reason := send(t, handler, http.MethodPost, invoicePath+"/cancel", `{"reason":"","version":1}`)
		unnumbered := send(t, handler, http.MethodPost, invoicePath+"/issue", `{"number":1,"version":1}`)
		gone := send(t, handler, http.MethodGet, "/api/v1/next-invoice-number?year=2026", "")

		assert.Contains(t, number.Body.String(), `{"location":"body.number","code":"out_of_range"}`)
		assert.Contains(t, reason.Body.String(), `{"location":"body.reason","code":"required"}`)
		assert.Contains(t, unnumbered.Body.String(), `{"location":"body.numbering_id","code":"required"}`)
		assert.Equal(t, http.StatusNotFound, gone.Code)
	})

	t.Run("field problems", func(t *testing.T) {
		reset(t, db)
		testutil.CaptureLogs(t)

		response := send(t, handler, http.MethodPost, invoicesPath, strings.Replace(newInvoice, `"2"`, `"0"`, 1))

		assert.Equal(t, http.StatusUnprocessableEntity, response.Code)
		assert.Contains(t, response.Body.String(), `{"location":"body.lines[0].quantity","code":"out_of_range"}`)
	})
	t.Run("records and reverses payments", func(t *testing.T) {
		ready(t, db)
		testutil.CaptureLogs(t)
		send(t, handler, http.MethodPost, invoicesPath, newInvoice)
		send(t, handler, http.MethodPost, invoicePath+"/issue", `{"number":1,"numbering_id":1,"version":1}`)
		payment := `{"date":"2026-03-10","amount_cents":100,"method":"cash","note":""}`

		paid := send(t, handler, http.MethodPost, invoicePath+"/payments", payment)
		above := send(t, handler, http.MethodPost, invoicePath+"/payments",
			strings.Replace(payment, `100`, `267`, 1))
		refused := send(t, handler, http.MethodPost, invoicePath+"/cancel", `{"reason":"no","version":2}`)
		listed := send(t, handler, http.MethodGet, invoicesPath+"?payment_status=owed", "")
		balance := send(t, handler, http.MethodGet, "/api/v1/customers/1/balance", "")
		reversed := send(t, handler, http.MethodPost, "/api/v1/payments/1/reverse", "")
		unknown := send(t, handler, http.MethodPost, "/api/v1/payments/999/reverse", "")
		missing := send(t, handler, http.MethodGet, "/api/v1/customers/999/balance", "")

		assert.Equal(t, http.StatusCreated, paid.Code)
		assert.Contains(t, paid.Body.String(), `"paid_cents":100,"owed_cents":266,"payment_status":"partly_paid"`)
		assert.Contains(t, paid.Body.String(), `"payments":[{"id":1,"date":"2026-03-10","amount_cents":100,`+
			`"method":"cash","note":"","recorded_at":"`)
		assert.Contains(t, paid.Body.String(), `"reversed_at":null}]`)
		assert.Contains(t, above.Body.String(), `{"location":"body.amount_cents","code":"more_than_remaining"}`)
		assert.Equal(t, http.StatusConflict, refused.Code)
		assert.Contains(t, refused.Body.String(), `"code":"invoice_has_payments"`)
		assert.Contains(t, listed.Body.String(), `"owed_cents":266,"payment_status":"partly_paid"`)
		assert.JSONEq(t, `{"invoiced_cents":366,"paid_cents":100,"owed_cents":266,"overdue_cents":0,"credit_cents":0}`,
			balance.Body.String())
		assert.Equal(t, http.StatusOK, reversed.Code)
		assert.Contains(t, reversed.Body.String(), `"paid_cents":0,"owed_cents":366,"payment_status":"unpaid"`)
		assert.Equal(t, http.StatusNotFound, unknown.Code)
		assert.Equal(t, http.StatusNotFound, missing.Code)
	})

	t.Run("records the whole rest of a very large invoice", func(t *testing.T) {
		ready(t, db)
		testutil.CaptureLogs(t)
		send(t, handler, http.MethodPost, invoicesPath, strings.NewReplacer(
			`"quantity":"2"`, `"quantity":"1000000"`,
			`"net_unit_price":"1.5"`, `"net_unit_price":"1000"`,
		).Replace(newInvoice))
		send(t, handler, http.MethodPost, invoicePath+"/issue", `{"number":1,"numbering_id":1,"version":1}`)

		paid := send(t, handler, http.MethodPost, invoicePath+"/payments",
			`{"date":"2026-03-10","amount_cents":122000000000,"method":"bank_receipt","note":""}`)

		assert.Equal(t, http.StatusCreated, paid.Code)
		assert.Contains(t, paid.Body.String(), `"paid_cents":122000000000,"owed_cents":0,"payment_status":"paid"`)
		assert.Contains(t, paid.Body.String(), `"method":"bank_receipt"`)
	})

	t.Run("credits an invoice", func(t *testing.T) {
		ready(t, db)
		testutil.CaptureLogs(t)
		send(t, handler, http.MethodPost, invoicesPath, newInvoice)
		send(t, handler, http.MethodPost, invoicePath+"/issue", `{"number":1,"numbering_id":1,"version":1}`)
		use := `{"invoice_id":null,"date":"2026-03-10","amount_cents":100,"method":"cash","note":""}`
		note := strings.NewReplacer(
			`"kind":"invoice","credited_invoice_id":null`, `"kind":"credit_note","credited_invoice_id":1`,
			`"due_date":"2026-04-09"`, `"due_date":null`,
			`"credited_line_id":null`, `"credited_line_id":1`,
		).Replace(newInvoice)

		creditable := send(t, handler, http.MethodGet, invoicePath+"/creditable", "")
		created := send(t, handler, http.MethodPost, invoicesPath, note)
		send(t, handler, http.MethodPost, "/api/v1/invoices/2/issue", `{"number":2,"numbering_id":1,"version":1}`)
		refusedCancel := send(t, handler, http.MethodPost, invoicePath+"/cancel", `{"reason":"no","version":2}`)
		payment := send(t, handler, http.MethodPost, "/api/v1/invoices/2/payments",
			`{"date":"2026-03-10","amount_cents":1,"method":"cash","note":""}`)
		onInvoice := send(t, handler, http.MethodPost, invoicePath+"/credit-uses", use)
		unused := send(t, handler, http.MethodPost, "/api/v1/invoices/2/credit-uses", use)
		reversed := send(t, handler, http.MethodPost, "/api/v1/credit-uses/1/reverse", "")
		used := send(t, handler, http.MethodPost, "/api/v1/invoices/2/credit-uses", use)
		cancelled := send(t, handler, http.MethodPost, "/api/v1/invoices/2/cancel", `{"reason":"no","version":2}`)
		listed := send(t, handler, http.MethodGet, invoicesPath+"?kind=credit_note&payment_status=credit_left", "")
		balance := send(t, handler, http.MethodGet, "/api/v1/customers/1/balance", "")
		notInvoice := send(t, handler, http.MethodGet, "/api/v1/invoices/2/creditable", "")

		assert.JSONEq(t, `{"remaining_cents":366,"lines":[{"invoice_line_id":1,"returnable_quantity":"2",
			"remaining_net_cents":300,
			"proposal":{"quantity":"2","net_unit_price":"1.50"}}]}`,
			creditable.Body.String())
		assert.Equal(t, http.StatusCreated, created.Code)
		assert.Contains(t, created.Body.String(),
			`"credited_invoice":{"id":1,"number":1,"year":2026,"date":"2026-03-10","number_mark":""}`)
		assert.Contains(t, refusedCancel.Body.String(), `"code":"invoice_credited"`)
		assert.Equal(t, http.StatusConflict, payment.Code)
		assert.Contains(t, payment.Body.String(), `"code":"not_an_invoice"`)
		assert.Equal(t, http.StatusConflict, onInvoice.Code)
		assert.Contains(t, onInvoice.Body.String(), `"code":"not_a_credit_note"`)
		assert.Contains(t, unused.Body.String(), `{"location":"body.amount_cents","code":"more_than_remaining"}`)
		assert.Equal(t, http.StatusOK, reversed.Code)
		assert.Equal(t, http.StatusCreated, used.Code)
		assert.Contains(t, used.Body.String(), `"method":"cash"`)
		assert.Contains(t, used.Body.String(), `"payment_status":"credit_left"`)
		assert.Contains(t, cancelled.Body.String(), `"code":"credit_used"`)
		assert.Contains(t, listed.Body.String(), `"gross_cents":-366`)
		assert.Contains(t, listed.Body.String(), `"owed_cents":-266`)
		assert.JSONEq(t, `{"invoiced_cents":0,"paid_cents":-100,"owed_cents":366,"overdue_cents":0,
			"credit_cents":266}`, balance.Body.String())
		assert.Contains(t, notInvoice.Body.String(), `"code":"not_an_invoice"`)
	})

	t.Run("refused credit inputs", func(t *testing.T) {
		testutil.CaptureLogs(t)

		response := send(t, handler, http.MethodPost, invoicePath+"/credit-uses",
			`{"invoice_id":null,"date":"soon","amount_cents":0,"method":"gold","note":""}`)
		kind := send(t, handler, http.MethodPost, invoicesPath,
			strings.Replace(newInvoice, `"kind":"invoice"`, `"kind":"other"`, 1))

		assert.Contains(t, response.Body.String(), `{"location":"body.date","code":"invalid"}`)
		assert.Contains(t, response.Body.String(), `{"location":"body.amount_cents","code":"out_of_range"}`)
		assert.Contains(t, response.Body.String(), `{"location":"body.method","code":"invalid"}`)
		assert.Contains(t, kind.Body.String(), `{"location":"body.kind","code":"invalid"}`)
	})

	t.Run("refused payment inputs", func(t *testing.T) {
		testutil.CaptureLogs(t)

		response := send(t, handler, http.MethodPost, invoicePath+"/payments",
			`{"date":"soon","amount_cents":0,"method":"gold","note":""}`)
		filtered := send(t, handler, http.MethodGet, invoicesPath+"?payment_status=none", "")

		assert.Contains(t, response.Body.String(), `{"location":"body.date","code":"invalid"}`)
		assert.Contains(t, response.Body.String(), `{"location":"body.amount_cents","code":"out_of_range"}`)
		assert.Contains(t, response.Body.String(), `{"location":"body.method","code":"invalid"}`)
		assert.Equal(t, http.StatusUnprocessableEntity, filtered.Code)
	})
}
