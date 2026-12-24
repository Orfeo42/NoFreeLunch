package settings_test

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
	listPath     = "/api/v1/settings"
	changesPath  = "/api/v1/settings/changes"
	stockSetting = `,{"key":"allow_negative_stock","section":"stock","type":"boolean","default_value":true,"value":true}]}`
	daysSetting  = `{"key":"payment_terms_days","section":"invoices","type":"integer","default_value":30,"minimum":0,"maximum":365,"value":`
)

func send(t *testing.T, handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func assertRejectedUpdate(t *testing.T, handler http.Handler, body, errors string) {
	t.Helper()
	testutil.CaptureLogs(t)

	response := send(t, handler, http.MethodPatch, listPath, body)

	assert.Equal(t, http.StatusUnprocessableEntity, response.Code)
	assert.JSONEq(t, `{"title":"Unprocessable Entity","status":422,"code":"validation_failed","errors":`+errors+`}`,
		response.Body.String())
}

func TestRegister(t *testing.T) {
	db := testdb.New(t)
	handler, spec := httpapi.New("test", reset(t, db).Register)

	t.Run("documents the operations", func(t *testing.T) {
		assert.Equal(t, "list-settings", spec.Paths[listPath].Get.OperationID)
		assert.Equal(t, "update-settings", spec.Paths[listPath].Patch.OperationID)
		assert.Equal(t, "list-setting-changes", spec.Paths[changesPath].Get.OperationID)
		schemas := spec.Components.Schemas.Map()
		assert.Equal(t, []any{"allow_negative_stock", "payment_terms_days"}, schemas["SettingKey"].Enum)
		assert.Len(t, schemas["SettingValue"].OneOf, 2)
		assert.Equal(t, []any{"invoices", "stock"}, schemas["Setting"].Properties["section"].Enum)
		assert.Equal(t, []any{"boolean", "integer"}, schemas["Setting"].Properties["type"].Enum)
	})

	t.Run("lists the settings", func(t *testing.T) {
		reset(t, db)

		response := send(t, handler, http.MethodGet, listPath, "")

		assert.Equal(t, http.StatusOK, response.Code)
		assert.JSONEq(t, `{"items":[`+daysSetting+`30}`+stockSetting, response.Body.String())
	})

	t.Run("updates and answers the full list", func(t *testing.T) {
		reset(t, db)

		response := send(t, handler, http.MethodPatch, listPath, `{"values":[{"key":"payment_terms_days","value":60}]}`)

		assert.Equal(t, http.StatusOK, response.Code)
		assert.JSONEq(t, `{"items":[`+daysSetting+`60}`+stockSetting, response.Body.String())
		changes := send(t, handler, http.MethodGet, changesPath, "")
		assert.Contains(t, changes.Body.String(), `"old_value":30,"new_value":60,"changed_at":"`)
		assert.Contains(t, changes.Body.String(), `"total":1`)
	})

	t.Run("lists an empty history", func(t *testing.T) {
		reset(t, db)

		response := send(t, handler, http.MethodGet, changesPath, "")

		assert.JSONEq(t, `{"items":[],"total":0}`, response.Body.String())
	})

	t.Run("boolean for an integer", func(t *testing.T) {
		assertRejectedUpdate(t, handler, `{"values":[{"key":"payment_terms_days","value":true}]}`,
			`[{"location":"body.values[0].value","code":"invalid"}]`)
	})

	t.Run("string value", func(t *testing.T) {
		assertRejectedUpdate(t, handler, `{"values":[{"key":"payment_terms_days","value":"30"}]}`,
			`[{"location":"body.values[0].value","code":"invalid"}]`)
	})

	t.Run("fraction value", func(t *testing.T) {
		assertRejectedUpdate(t, handler, `{"values":[{"key":"payment_terms_days","value":1.5}]}`,
			`[{"location":"body.values[0].value","code":"invalid"}]`)
	})

	t.Run("null value", func(t *testing.T) {
		assertRejectedUpdate(t, handler, `{"values":[{"key":"payment_terms_days","value":null}]}`,
			`[{"location":"body.values[0].value","code":"invalid"}]`)
	})

	t.Run("value out of range", func(t *testing.T) {
		assertRejectedUpdate(t, handler, `{"values":[{"key":"payment_terms_days","value":366}]}`,
			`[{"location":"body.values[0].value","code":"out_of_range"}]`)
	})

	t.Run("unknown key", func(t *testing.T) {
		assertRejectedUpdate(t, handler, `{"values":[{"key":"unknown","value":1}]}`,
			`[{"location":"body.values[0].key","code":"invalid"}]`)
	})

	t.Run("missing value", func(t *testing.T) {
		assertRejectedUpdate(t, handler, `{"values":[{"key":"payment_terms_days"}]}`,
			`[{"location":"body.values[0].value","code":"required"}]`)
	})

	t.Run("no values", func(t *testing.T) {
		assertRejectedUpdate(t, handler, `{"values":[]}`, `[{"location":"body.values","code":"invalid"}]`)
	})

	t.Run("answers a problem when the database is gone", func(t *testing.T) {
		testutil.CaptureLogs(t)
		closed := testdb.New(t)
		broken, _ := httpapi.New("test", reset(t, closed).Register)
		require.NoError(t, closed.Close())

		list := send(t, broken, http.MethodGet, listPath, "")
		update := send(t, broken, http.MethodPatch, listPath, `{"values":[{"key":"payment_terms_days","value":1}]}`)
		changes := send(t, broken, http.MethodGet, changesPath, "")

		assert.Equal(t, http.StatusInternalServerError, list.Code)
		assert.Equal(t, http.StatusInternalServerError, update.Code)
		assert.Equal(t, http.StatusInternalServerError, changes.Code)
	})
}
