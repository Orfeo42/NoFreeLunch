package httpapi_test

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/stretchr/testify/assert"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/testutil"
)

const largestPageSize = 100

type pagingInput struct {
	httpapi.Paging
}

func paged(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "probe", Method: http.MethodGet, Path: "/probe"},
		func(_ context.Context, input *pagingInput) (*probeOutput, error) {
			value := strconv.Itoa(input.Limit()) + " " + strconv.Itoa(input.Offset())
			return &probeOutput{Body: probeBody{Value: value}}, nil
		})
}

func assertPage(t *testing.T, query, want string) {
	t.Helper()
	handler, _ := httpapi.New(version, paged)

	response := get(t.Context(), handler, probe+query)

	assert.JSONEq(t, `{"value":"`+want+`"}`, response.Body.String())
}

func assertPageRefused(t *testing.T, query, location string, code apperr.FieldCode) {
	t.Helper()
	testutil.CaptureLogs(t)
	handler, _ := httpapi.New(version, paged)

	response := get(t.Context(), handler, probe+query)

	assert.Equal(t, http.StatusUnprocessableEntity, response.Code)
	assert.Equal(t, []apperr.FieldError{{Location: location, Code: code}}, decodeProblem(t, response).Errors)
}

func TestPaging(t *testing.T) {
	t.Run("defaults to the first page of twenty", func(t *testing.T) {
		assertPage(t, "", "20 0")
	})

	t.Run("skips the previous pages", func(t *testing.T) {
		assertPage(t, "?page=3&page_size=100", "100 200")
	})

	t.Run("page below one", func(t *testing.T) {
		assertPageRefused(t, "?page=0", "query.page", apperr.FieldOutOfRange)
	})

	t.Run("page size below one", func(t *testing.T) {
		assertPageRefused(t, "?page_size=0", "query.page_size", apperr.FieldOutOfRange)
	})

	t.Run("page size above the limit", func(t *testing.T) {
		assertPageRefused(t, "?page_size=101", "query.page_size", apperr.FieldOutOfRange)
	})

	t.Run("page that is not a number", func(t *testing.T) {
		assertPageRefused(t, "?page=two", "query.page", apperr.FieldInvalid)
	})
}

func TestPagingOffset(t *testing.T) {
	t.Run("saturates instead of overflowing", func(t *testing.T) {
		paging := httpapi.Paging{Page: math.MaxInt, PageSize: largestPageSize}

		assert.Equal(t, math.MaxInt, paging.Offset())
	})
}

type listingInput struct {
	httpapi.StatusFilter
	httpapi.SortDirection
}

func listed(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "probe", Method: http.MethodGet, Path: "/probe"},
		func(_ context.Context, input *listingInput) (*probeOutput, error) {
			return &probeOutput{Body: probeBody{Value: string(input.Status) + " " + string(input.Direction)}}, nil
		})
}

func assertListing(t *testing.T, query, want string) {
	t.Helper()
	handler, _ := httpapi.New(version, listed)

	response := get(t.Context(), handler, probe+query)

	assert.JSONEq(t, `{"value":"`+want+`"}`, response.Body.String())
}

func assertListingRefused(t *testing.T, query, location string) {
	t.Helper()
	testutil.CaptureLogs(t)
	handler, _ := httpapi.New(version, listed)

	response := get(t.Context(), handler, probe+query)

	assert.Equal(t, []apperr.FieldError{{Location: location, Code: apperr.FieldInvalid}},
		decodeProblem(t, response).Errors)
}

func TestStatusFilter(t *testing.T) {
	t.Run("defaults to the active records", func(t *testing.T) {
		assertListing(t, "", "active asc")
	})

	t.Run("archived", func(t *testing.T) {
		assertListing(t, "?status=archived", "archived asc")
	})

	t.Run("all", func(t *testing.T) {
		assertListing(t, "?status=all", "all asc")
	})

	t.Run("unknown status", func(t *testing.T) {
		assertListingRefused(t, "?status=deleted", "query.status")
	})
}

func TestSortDirection(t *testing.T) {
	t.Run("descending", func(t *testing.T) {
		assertListing(t, "?direction=desc", "active desc")
	})

	t.Run("unknown direction", func(t *testing.T) {
		assertListingRefused(t, "?direction=up", "query.direction")
	})
}
