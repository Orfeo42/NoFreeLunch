package httpapi_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/stretchr/testify/assert"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/testutil"
)

type listingInput struct {
	httpapi.StatusInput
	httpapi.DirectionInput
}

func listed(api huma.API) {
	httpapi.Register(api, huma.Operation{OperationID: "probe", Method: http.MethodGet, Path: "/probe"},
		func(_ context.Context, input *listingInput) (*probeOutput, error) {
			value := string(input.Status) + " " + string(input.Direction)
			return &probeOutput{Body: probeBody{Value: value}}, nil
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

	assert.Equal(t, http.StatusUnprocessableEntity, response.Code)
	assert.Equal(t, []apperr.FieldError{{Location: location, Code: apperr.FieldInvalid}},
		decodeProblem(t, response).Errors)
}

func TestListingInputs(t *testing.T) {
	t.Run("defaults to active and ascending", func(t *testing.T) {
		assertListing(t, "", "active asc")
	})

	t.Run("reads the choices", func(t *testing.T) {
		assertListing(t, "?status=archived&direction=desc", "archived desc")
	})

	t.Run("unknown status", func(t *testing.T) {
		assertListingRefused(t, "?status=deleted", "query.status")
	})

	t.Run("unknown direction", func(t *testing.T) {
		assertListingRefused(t, "?direction=up", "query.direction")
	})
}
