package pricing_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/amount"
	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/pricing"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
	"github.com/Orfeo42/NoFreeLunch/internal/testutil"
	"github.com/Orfeo42/NoFreeLunch/internal/vatrate"
)

const (
	totalsPath = "/api/v1/document-totals"
	unknownID  = 999
)

func send(t *testing.T, handler http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, totalsPath, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestServiceCalculate(t *testing.T) {
	db := testdb.New(t)
	rates := vatrate.NewService(db)
	service := pricing.NewService(rates)

	t.Run("uses archived rates too", func(t *testing.T) {
		_, err := rates.Archive(t.Context(), 4)
		require.NoError(t, err)

		calculation, err := service.Calculate(t.Context(),
			[]pricing.LineDraft{{Quantity: "2", NetUnitPrice: "10", VatRateID: 4}})

		require.NoError(t, err)
		assert.Equal(t, amount.Money(80), calculation.Totals.VATCents)
	})

	t.Run("reports every line problem", func(t *testing.T) {
		_, err := service.Calculate(t.Context(), []pricing.LineDraft{
			{Quantity: "0", NetUnitPrice: "1", VatRateID: 1},
			{Quantity: "1", NetUnitPrice: "x", VatRateID: unknownID},
		})

		assertFields(t, err,
			field("body.lines[0].quantity", apperr.FieldOutOfRange),
			field("body.lines[1].net_unit_price", apperr.FieldInvalid),
			field("body.lines[1].vat_rate_id", apperr.FieldInvalid),
		)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := pricing.NewService(vatrate.NewService(closed)).Calculate(t.Context(), nil)

		require.Error(t, err)
	})
}

func TestRegister(t *testing.T) {
	db := testdb.New(t)
	handler, spec := httpapi.New("test", pricing.NewService(vatrate.NewService(db)).Register)

	t.Run("documents the operation", func(t *testing.T) {
		assert.Equal(t, "calculate-document-totals", spec.Paths[totalsPath].Post.OperationID)
	})

	t.Run("answers the totals", func(t *testing.T) {
		response := send(t, handler, `{"lines":[{"quantity":"3","net_unit_price":"1.5","vat_rate_id":2}]}`)

		assert.Equal(t, http.StatusOK, response.Code)
		assert.JSONEq(t, `{"line_net_cents":[450],"totals":{"net_cents":450,"vat_cents":45,"gross_cents":495,
			"vat_summary":[{"vat_rate_id":2,"percentage":"10","description":"Aliquota ridotta 10%",
			"taxable_cents":450,"vat_cents":45}]}}`, response.Body.String())
	})

	t.Run("refuses no lines", func(t *testing.T) {
		testutil.CaptureLogs(t)

		response := send(t, handler, `{"lines":[]}`)

		assert.Equal(t, http.StatusUnprocessableEntity, response.Code)
		assert.Contains(t, response.Body.String(), `"location":"body.lines"`)
	})

	t.Run("refuses a wrong quantity", func(t *testing.T) {
		testutil.CaptureLogs(t)

		response := send(t, handler, `{"lines":[{"quantity":"-1","net_unit_price":"1","vat_rate_id":2}]}`)

		assert.Contains(t, response.Body.String(), `{"location":"body.lines[0].quantity","code":"out_of_range"}`)
	})
}
