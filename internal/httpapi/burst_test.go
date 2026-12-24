package httpapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/check"
	"github.com/Orfeo42/NoFreeLunch/internal/customer"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/order"
	"github.com/Orfeo42/NoFreeLunch/internal/postgres"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb/testserver"
)

const (
	burstRequests    = 200
	burstConnections = 5
	burstTimeout     = time.Minute

	burstOrder = `{"customer_id":1,"date":"2026-03-10","expected_delivery_date":null,"notes":"","version":0,
		"lines":[{"id":null,"product_id":null,"description":"Widget","quantity":"2","unit":"pz",
		"net_unit_price":"1.5","vat_rate_id":1}]}`
)

func TestRequestBurst(t *testing.T) {
	t.Run("more writes than connections all succeed", func(t *testing.T) {
		cfg := testserver.NewDatabase(t)
		cfg.MaxConnections = burstConnections
		db, err := postgres.Open(t.Context(), cfg)
		require.NoError(t, err)
		t.Cleanup(func() { require.NoError(t, db.Close()) })
		require.NoError(t, postgres.Migrate(t.Context(), db))
		customers := customer.NewService(db)
		_, err = customers.Create(t.Context(), customer.Details{
			Kind: customer.KindBusiness, Name: "Acme Example", Address: check.Address{Country: "IT"},
		}, 0)
		require.NoError(t, err)
		handler, _ := httpapi.New(version, customers.Register, order.NewService(db).Register)
		ctx, cancel := context.WithTimeout(t.Context(), burstTimeout)
		defer cancel()
		statuses := make([]int, burstRequests)
		var group sync.WaitGroup

		for index := range statuses {
			group.Go(func() {
				request := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/v1/orders",
					strings.NewReader(burstOrder))
				request.Header.Set("Content-Type", "application/json")
				response := httptest.NewRecorder()
				handler.ServeHTTP(response, request)
				statuses[index] = response.Code
			})
		}
		group.Wait()

		assert.Equal(t, slices.Repeat([]int{http.StatusCreated}, burstRequests), statuses)
		assert.Equal(t, burstConnections, db.Stats().MaxOpenConnections)
		assert.Positive(t, db.Stats().WaitCount)
	})
}
