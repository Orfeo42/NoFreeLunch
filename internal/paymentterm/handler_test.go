package paymentterm_test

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
	termsPath = "/api/v1/payment-terms"
	termPath  = "/api/v1/payment-terms/1"

	newTerm     = `{"description":"30 days","days":30,"end_of_month":false,"version":0}`
	createdTerm = `{"id":1,"description":"30 days","days":30,"end_of_month":false,` +
		`"default":false,"archived":false,"version":1}`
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
		assert.Equal(t, "list-payment-terms", spec.Paths[termsPath].Get.OperationID)
		assert.Equal(t, "create-payment-term", spec.Paths[termsPath].Post.OperationID)
		assert.Equal(t, "get-payment-term", spec.Paths[termsPath+"/{id}"].Get.OperationID)
		assert.Equal(t, "update-payment-term", spec.Paths[termsPath+"/{id}"].Put.OperationID)
		assert.Equal(t, "archive-payment-term", spec.Paths[termsPath+"/{id}/archive"].Post.OperationID)
		assert.Equal(t, "restore-payment-term", spec.Paths[termsPath+"/{id}/restore"].Post.OperationID)
		assert.Equal(t, "set-default-payment-term", spec.Paths[termsPath+"/{id}/default"].Post.OperationID)
	})

	t.Run("creates, reads, updates, archives and restores", func(t *testing.T) {
		reset(t, db)

		created := send(t, handler, http.MethodPost, termsPath, newTerm)
		got := send(t, handler, http.MethodGet, termPath, "")
		updated := send(t, handler, http.MethodPut, termPath, strings.Replace(newTerm, `"version":0`, `"version":1`, 1))
		archived := send(t, handler, http.MethodPost, termPath+"/archive", "")
		hidden := send(t, handler, http.MethodGet, termsPath, "")
		restored := send(t, handler, http.MethodPost, termPath+"/restore", "")
		listed := send(t, handler, http.MethodGet, termsPath+"?status=all", "")

		assertAnswer(t, created, http.StatusCreated, createdTerm)
		assertAnswer(t, got, http.StatusOK, createdTerm)
		assert.Contains(t, updated.Body.String(), `"version":2`)
		assert.Contains(t, archived.Body.String(), `"archived":true`)
		assertAnswer(t, hidden, http.StatusOK, `{"items":[]}`)
		assert.Contains(t, restored.Body.String(), `"version":4`)
		assert.Contains(t, listed.Body.String(), `"id":1`)
	})

	t.Run("sets the default and keeps it", func(t *testing.T) {
		reset(t, db)
		testutil.CaptureLogs(t)
		require.Equal(t, http.StatusCreated, send(t, handler, http.MethodPost, termsPath, newTerm).Code)

		chosen := send(t, handler, http.MethodPost, termPath+"/default", "")
		refused := send(t, handler, http.MethodPost, termPath+"/archive", "")

		assert.Equal(t, http.StatusOK, chosen.Code)
		assert.Contains(t, chosen.Body.String(), `"default":true`)
		assert.Equal(t, http.StatusConflict, refused.Code)
		assert.Contains(t, refused.Body.String(), `"code":"default_required"`)
	})

	t.Run("field problems", func(t *testing.T) {
		reset(t, db)
		testutil.CaptureLogs(t)

		blank := send(t, handler, http.MethodPost, termsPath, strings.Replace(newTerm, "30 days", " ", 1))
		beyond := send(t, handler, http.MethodPost, termsPath, strings.Replace(newTerm, `"days":30`, `"days":366`, 1))

		assert.Equal(t, http.StatusUnprocessableEntity, blank.Code)
		assert.Contains(t, blank.Body.String(), `{"location":"body.description","code":"required"}`)
		assert.Contains(t, beyond.Body.String(), `{"location":"body.days","code":"out_of_range"}`)
	})

	t.Run("creates and updates an end of month term", func(t *testing.T) {
		reset(t, db)
		monthly := strings.Replace(newTerm, `"end_of_month":false`, `"end_of_month":true`, 1)

		created := send(t, handler, http.MethodPost, termsPath, monthly)
		updated := send(t, handler, http.MethodPut, termPath, strings.Replace(newTerm, `"version":0`, `"version":1`, 1))

		assert.Equal(t, http.StatusCreated, created.Code)
		assert.Contains(t, created.Body.String(), `"end_of_month":true`)
		assert.Contains(t, updated.Body.String(), `"end_of_month":false`)
	})

	t.Run("end of month with days that are no months", func(t *testing.T) {
		reset(t, db)
		testutil.CaptureLogs(t)
		monthly := strings.Replace(newTerm, `"days":30,"end_of_month":false`, `"days":45,"end_of_month":true`, 1)

		refused := send(t, handler, http.MethodPost, termsPath, monthly)

		assert.Equal(t, http.StatusUnprocessableEntity, refused.Code)
		assert.Contains(t, refused.Body.String(), `{"location":"body.days","code":"invalid"}`)
	})

	t.Run("end of month left out", func(t *testing.T) {
		reset(t, db)
		testutil.CaptureLogs(t)

		refused := send(t, handler, http.MethodPost, termsPath, strings.Replace(newTerm, `"end_of_month":false,`, "", 1))

		assert.Equal(t, http.StatusUnprocessableEntity, refused.Code)
	})

	t.Run("unknown ids", func(t *testing.T) {
		reset(t, db)
		testutil.CaptureLogs(t)

		got := send(t, handler, http.MethodGet, termPath, "")
		updated := send(t, handler, http.MethodPut, termPath, newTerm)
		archived := send(t, handler, http.MethodPost, termPath+"/archive", "")
		restored := send(t, handler, http.MethodPost, termPath+"/restore", "")
		chosen := send(t, handler, http.MethodPost, termPath+"/default", "")

		assert.Equal(t, http.StatusNotFound, got.Code)
		assert.Equal(t, http.StatusNotFound, updated.Code)
		assert.Equal(t, http.StatusNotFound, archived.Code)
		assert.Equal(t, http.StatusNotFound, restored.Code)
		assert.Equal(t, http.StatusNotFound, chosen.Code)
	})

	t.Run("answers a problem when the database is gone", func(t *testing.T) {
		testutil.CaptureLogs(t)
		closed := testdb.New(t)
		broken, _ := httpapi.New("test", reset(t, closed).Register)
		require.NoError(t, closed.Close())

		list := send(t, broken, http.MethodGet, termsPath, "")
		created := send(t, broken, http.MethodPost, termsPath, newTerm)

		assert.Equal(t, http.StatusInternalServerError, list.Code)
		assert.Equal(t, http.StatusInternalServerError, created.Code)
	})
}
