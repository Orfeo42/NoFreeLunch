package overview_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
	"github.com/Orfeo42/NoFreeLunch/internal/testutil"
)

const (
	overviewPath  = "/api/v1/overview"
	emptyOverview = `{
		"today": "2026-03-10",
		"month": {"from":"2026-03-01","to":"2026-03-31","invoiced_cents":0,"receipts_cents":0,"collected_cents":0,"owed_cents":0},
		"year": {"from":"2026-01-01","to":"2026-12-31","invoiced_cents":0,"receipts_cents":0,"collected_cents":0,"owed_cents":0},
		"months": [
			{"month":"2025-04","invoiced_cents":0,"receipts_cents":0,"collected_cents":0},
			{"month":"2025-05","invoiced_cents":0,"receipts_cents":0,"collected_cents":0},
			{"month":"2025-06","invoiced_cents":0,"receipts_cents":0,"collected_cents":0},
			{"month":"2025-07","invoiced_cents":0,"receipts_cents":0,"collected_cents":0},
			{"month":"2025-08","invoiced_cents":0,"receipts_cents":0,"collected_cents":0},
			{"month":"2025-09","invoiced_cents":0,"receipts_cents":0,"collected_cents":0},
			{"month":"2025-10","invoiced_cents":0,"receipts_cents":0,"collected_cents":0},
			{"month":"2025-11","invoiced_cents":0,"receipts_cents":0,"collected_cents":0},
			{"month":"2025-12","invoiced_cents":0,"receipts_cents":0,"collected_cents":0},
			{"month":"2026-01","invoiced_cents":0,"receipts_cents":0,"collected_cents":0},
			{"month":"2026-02","invoiced_cents":0,"receipts_cents":0,"collected_cents":0},
			{"month":"2026-03","invoiced_cents":0,"receipts_cents":0,"collected_cents":0}
		],
		"overdue": {"items":[],"total":0,"gross_cents":0,"owed_cents":0},
		"overdue_cents": 0,
		"to_invoice": {"items":[],"total":0},
		"below_minimum": {"items":[],"total":0},
		"setup": {
			"company":false,"customers":false,"products":false,"orders":false,"invoices":false,"figures":false
		}
	}`
)

func TestRegister(t *testing.T) {
	db := testdb.New(t)
	handler, spec := httpapi.New("test", wire(db, clock).overview.Register)

	t.Run("documents the operation with the shared page schemas", func(t *testing.T) {
		assert.Equal(t, "get-overview", spec.Paths[overviewPath].Get.OperationID)
		properties := spec.Components.Schemas.Map()["Overview"].Properties
		assert.Equal(t, "#/components/schemas/InvoicePage", properties["overdue"].Ref)
		assert.Equal(t, "#/components/schemas/OrderPage", properties["to_invoice"].Ref)
		assert.Equal(t, "#/components/schemas/StockLevelPage", properties["below_minimum"].Ref)
	})

	t.Run("answers for an empty database", func(t *testing.T) {
		response := httptest.NewRecorder()

		handler.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, overviewPath, nil))

		assert.Equal(t, http.StatusOK, response.Code)
		assert.JSONEq(t, emptyOverview, response.Body.String())
	})

	t.Run("fails without a database", func(t *testing.T) {
		testutil.CaptureLogs(t)
		require.NoError(t, db.Close())
		response := httptest.NewRecorder()

		handler.ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, overviewPath, nil))

		assert.Equal(t, http.StatusInternalServerError, response.Code)
	})
}
