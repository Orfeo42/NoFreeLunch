package cashreceipt_test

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
	receiptsPath = "/api/v1/cash-receipts"
	cancelPath   = "/api/v1/cash-receipts/1/cancel"

	newReceipt = `{"date":"2026-03-10","gross_cents":999,"vat_rate_id":1,"method":"card","note":"stall"}`
	untaxed    = `{"date":"2026-03-10","gross_cents":50,"vat_rate_id":null,"method":"cash","note":""}`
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
		assert.Equal(t, "list-cash-receipts", spec.Paths[receiptsPath].Get.OperationID)
		assert.Equal(t, "create-cash-receipt", spec.Paths[receiptsPath].Post.OperationID)
		assert.Equal(t, "get-cash-receipt", spec.Paths["/api/v1/cash-receipts/{id}"].Get.OperationID)
		assert.Equal(t, "cancel-cash-receipt", spec.Paths["/api/v1/cash-receipts/{id}/cancel"].Post.OperationID)
		rate := spec.Components.Schemas.Map()["CashReceipt"].Properties["vat_rate"]
		assert.Len(t, rate.AnyOf, 2)
		method := spec.Components.Schemas.Map()["CashReceiptInput"].Properties["method"]
		assert.Equal(t, []any{"bank_transfer", "bank_receipt", "card", "cash", "check", "other"}, method.Enum)
	})

	t.Run("records, lists and cancels", func(t *testing.T) {
		reset(t, db)
		testutil.CaptureLogs(t)

		recorded := send(t, handler, http.MethodPost, receiptsPath, newReceipt)
		plain := send(t, handler, http.MethodPost, receiptsPath, untaxed)
		cancelled := send(t, handler, http.MethodPost, cancelPath, `{"reason":"twice"}`)
		again := send(t, handler, http.MethodPost, cancelPath, `{"reason":"twice"}`)
		unknown := send(t, handler, http.MethodPost, receiptsPath+"/999/cancel", `{"reason":"no"}`)
		listed := send(t, handler, http.MethodGet, receiptsPath+"?status=active", "")

		assert.Equal(t, http.StatusCreated, recorded.Code)
		assert.Contains(t, recorded.Body.String(), `{"id":1,"date":"2026-03-10","gross_cents":999,"vat_cents":180,`+
			`"net_cents":819,"vat_rate":{"id":1,"percentage":"22","description":"Aliquota ordinaria",`+
			`"exemption_reason":"","archived":false,"version":1},"method":"card","note":"stall","recorded_at":"`)
		assert.Contains(t, plain.Body.String(), `"vat_cents":null,"net_cents":null,"vat_rate":null`)
		assert.Equal(t, http.StatusOK, cancelled.Code)
		assert.Contains(t, cancelled.Body.String(), `"cancel_reason":"twice"`)
		assert.Equal(t, http.StatusConflict, again.Code)
		assert.Contains(t, again.Body.String(), `"code":"receipt_cancelled"`)
		assert.Equal(t, http.StatusNotFound, unknown.Code)
		assert.Contains(t, listed.Body.String(), `"total":1,"gross_cents":50}`)
	})

	t.Run("reads one receipt", func(t *testing.T) {
		reset(t, db)
		testutil.CaptureLogs(t)
		send(t, handler, http.MethodPost, receiptsPath, newReceipt)

		found := send(t, handler, http.MethodGet, receiptsPath+"/1", "")
		send(t, handler, http.MethodPost, cancelPath, `{"reason":"twice"}`)
		cancelled := send(t, handler, http.MethodGet, receiptsPath+"/1", "")
		unknown := send(t, handler, http.MethodGet, receiptsPath+"/999", "")

		assert.Equal(t, http.StatusOK, found.Code)
		assert.Contains(t, found.Body.String(), `"id":1,"date":"2026-03-10","gross_cents":999,"vat_cents":180`)
		assert.NotContains(t, found.Body.String(), `"cancel_reason":"twice"`)
		assert.Equal(t, http.StatusOK, cancelled.Code)
		assert.Contains(t, cancelled.Body.String(), `"cancel_reason":"twice"`)
		assert.Equal(t, http.StatusNotFound, unknown.Code)
		assert.Contains(t, unknown.Body.String(), `"code":"not_found"`)
	})

	t.Run("refused inputs", func(t *testing.T) {
		testutil.CaptureLogs(t)

		response := send(t, handler, http.MethodPost, receiptsPath,
			`{"date":"soon","gross_cents":0,"vat_rate_id":null,"method":"gold","note":""}`)
		reason := send(t, handler, http.MethodPost, cancelPath, `{"reason":""}`)
		filtered := send(t, handler, http.MethodGet, receiptsPath+"?status=archived", "")

		assert.Contains(t, response.Body.String(), `{"location":"body.date","code":"invalid"}`)
		assert.Contains(t, response.Body.String(), `{"location":"body.gross_cents","code":"out_of_range"}`)
		assert.Contains(t, response.Body.String(), `{"location":"body.method","code":"invalid"}`)
		assert.Contains(t, reason.Body.String(), `{"location":"body.reason","code":"required"}`)
		assert.Equal(t, http.StatusUnprocessableEntity, filtered.Code)
	})
}
