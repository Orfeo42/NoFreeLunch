package customer_test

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
	customersPath = "/api/v1/customers"
	firstPath     = "/api/v1/customers/1"

	validInput = `{"kind":"business","name":"Example","vat_number":"12345678903","tax_code":"",` +
		`"address":{"street":"Via Esempio 1","postal_code":"00100","city":"Roma","province":"","country":"IT"},` +
		`"email":"","phone":"","notes":"","payment_terms_days":null,"version":0}`
	stored = `{"id":1,"kind":"business","name":"Example","vat_number":"12345678903","tax_code":"",` +
		`"address":{"street":"Via Esempio 1","postal_code":"00100","city":"Roma","province":"","country":"IT"},` +
		`"email":"","phone":"","notes":"","payment_terms_days":null,"archived":false,"version":1}`
)

func send(t *testing.T, handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func assertProblem(t *testing.T, response *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	assert.Equal(t, status, response.Code)
	assert.Contains(t, response.Body.String(), `"code":"`+code+`"`)
}

func TestRegister(t *testing.T) {
	db := testdb.New(t)
	handler, spec := httpapi.New("test", reset(t, db).Register)
	restart := func(t *testing.T) {
		t.Helper()
		_, err := db.ExecContext(t.Context(), "TRUNCATE credit_uses, payments, invoice_lines, invoices, order_lines, orders, stock_movements, customers RESTART IDENTITY")
		require.NoError(t, err)
		testutil.CaptureLogs(t)
	}

	t.Run("documents the operations", func(t *testing.T) {
		assert.Equal(t, "list-customers", spec.Paths[customersPath].Get.OperationID)
		assert.Equal(t, "create-customer", spec.Paths[customersPath].Post.OperationID)
		assert.Equal(t, "get-customer", spec.Paths[customersPath+"/{id}"].Get.OperationID)
		assert.Equal(t, "update-customer", spec.Paths[customersPath+"/{id}"].Put.OperationID)
		assert.Equal(t, "archive-customer", spec.Paths[customersPath+"/{id}/archive"].Post.OperationID)
		assert.Equal(t, "restore-customer", spec.Paths[customersPath+"/{id}/restore"].Post.OperationID)
		assert.Nil(t, spec.Paths[customersPath+"/{id}/archive"].Post.RequestBody)
		assert.Contains(t, spec.Paths[customersPath].Post.Responses, "201")
		require.Len(t, spec.Paths[customersPath+"/{id}"].Put.Parameters, 1)
		assert.Equal(t, "id", spec.Paths[customersPath+"/{id}"].Put.Parameters[0].Name)
	})

	t.Run("creates, reads, lists and updates", func(t *testing.T) {
		restart(t)

		created := send(t, handler, http.MethodPost, customersPath, validInput)
		found := send(t, handler, http.MethodGet, firstPath, "")
		list := send(t, handler, http.MethodGet, customersPath+"?search=exa&sort=city&direction=desc", "")
		update := strings.Replace(validInput, `"version":0`, `"version":1`, 1)
		updated := send(t, handler, http.MethodPut, firstPath, update)
		again := send(t, handler, http.MethodPut, firstPath, update)

		assert.Equal(t, http.StatusCreated, created.Code)
		assert.JSONEq(t, stored, created.Body.String())
		assert.JSONEq(t, stored, found.Body.String())
		assert.JSONEq(t, `{"items":[`+stored+`],"total":1}`, list.Body.String())
		assert.Contains(t, updated.Body.String(), `"version":2`)
		assertProblem(t, again, http.StatusConflict, "outdated")
	})

	t.Run("archives and restores without a body", func(t *testing.T) {
		restart(t)
		require.Equal(t, http.StatusCreated, send(t, handler, http.MethodPost, customersPath, validInput).Code)

		archived := send(t, handler, http.MethodPost, firstPath+"/archive", "")
		taken := send(t, handler, http.MethodPost, customersPath, validInput)
		refused := send(t, handler, http.MethodPost, firstPath+"/restore", "")

		assert.Equal(t, http.StatusOK, archived.Code)
		assert.Contains(t, archived.Body.String(), `"archived":true`)
		assert.Equal(t, http.StatusCreated, taken.Code)
		assertProblem(t, refused, http.StatusConflict, "vat_number_in_use")

		require.Equal(t, http.StatusOK,
			send(t, handler, http.MethodPost, customersPath+"/2/archive", "").Code)
		restored := send(t, handler, http.MethodPost, firstPath+"/restore", "")

		assert.Contains(t, restored.Body.String(), `"archived":false`)
	})

	t.Run("taken VAT number", func(t *testing.T) {
		restart(t)
		require.Equal(t, http.StatusCreated, send(t, handler, http.MethodPost, customersPath, validInput).Code)

		response := send(t, handler, http.MethodPost, customersPath, validInput)

		assertProblem(t, response, http.StatusUnprocessableEntity, "validation_failed")
		assert.Contains(t, response.Body.String(), `{"location":"body.vat_number","code":"already_used"}`)
	})

	t.Run("empty mandatory fields", func(t *testing.T) {
		restart(t)
		body := strings.NewReplacer(`"12345678903"`, `""`, `"Via Esempio 1"`, `""`, `"00100"`, `""`, `"Roma"`, `""`).
			Replace(validInput)

		response := send(t, handler, http.MethodPost, customersPath, body)

		assertProblem(t, response, http.StatusUnprocessableEntity, "validation_failed")
		assert.Contains(t, response.Body.String(), `{"location":"body.vat_number","code":"required"}`)
		assert.Contains(t, response.Body.String(), `{"location":"body.address.street","code":"required"}`)
		assert.Contains(t, response.Body.String(), `{"location":"body.address.postal_code","code":"required"}`)
		assert.Contains(t, response.Body.String(), `{"location":"body.address.city","code":"required"}`)
	})

	t.Run("payment terms out of range", func(t *testing.T) {
		restart(t)

		response := send(t, handler, http.MethodPost, customersPath,
			strings.Replace(validInput, `"payment_terms_days":null`, `"payment_terms_days":366`, 1))

		assert.Contains(t, response.Body.String(), `{"location":"body.payment_terms_days","code":"out_of_range"}`)
	})

	t.Run("unknown kind", func(t *testing.T) {
		restart(t)

		response := send(t, handler, http.MethodPost, customersPath,
			strings.Replace(validInput, `"business"`, `"club"`, 1))

		assert.Contains(t, response.Body.String(), `{"location":"body.kind","code":"invalid"}`)
	})

	t.Run("unknown id", func(t *testing.T) {
		restart(t)

		assertProblem(t, send(t, handler, http.MethodGet, firstPath, ""), http.StatusNotFound, "not_found")
		assertProblem(t, send(t, handler, http.MethodPost, firstPath+"/archive", ""), http.StatusNotFound, "not_found")
		assertProblem(t, send(t, handler, http.MethodPost, firstPath+"/restore", ""), http.StatusNotFound, "not_found")
	})

	t.Run("answers a problem when the database is gone", func(t *testing.T) {
		testutil.CaptureLogs(t)
		closed := testdb.New(t)
		broken, _ := httpapi.New("test", reset(t, closed).Register)
		require.NoError(t, closed.Close())
		invalid := strings.Replace(validInput, `"Example"`, `" "`, 1)

		assert.Equal(t, http.StatusInternalServerError, send(t, broken, http.MethodGet, customersPath, "").Code)
		assert.Equal(t, http.StatusInternalServerError, send(t, broken, http.MethodGet, firstPath, "").Code)
		assert.Equal(t, http.StatusInternalServerError, send(t, broken, http.MethodPost, customersPath, validInput).Code)
		assert.Equal(t, http.StatusInternalServerError, send(t, broken, http.MethodPost, customersPath, invalid).Code)
		assert.Equal(t, http.StatusInternalServerError, send(t, broken, http.MethodPut, firstPath, validInput).Code)
		assert.Equal(t, http.StatusInternalServerError, send(t, broken, http.MethodPost, firstPath+"/archive", "").Code)
		assert.Equal(t, http.StatusInternalServerError, send(t, broken, http.MethodPost, firstPath+"/restore", "").Code)
	})
}
