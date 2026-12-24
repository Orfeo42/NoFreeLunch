package httpapi_test

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/testutil"
)

type queryInput struct {
	Search string `query:"search" required:"true"`
}

type pathInput struct {
	ID string `path:"id"`
}

type headerInput struct {
	Key string `header:"X-Key" required:"true"`
}

type cookieInput struct {
	Session string `cookie:"session" required:"true"`
}

type deepInput struct {
	Filter struct {
		Name string `json:"name,omitempty"`
	} `query:"filter,deepObject" required:"true"`
}

type dependentInput struct {
	Body struct {
		From string `json:"from,omitempty" dependentRequired:"to"`
		To   string `json:"to,omitempty"`
	}
}

type shape struct{}

func (shape) Schema(huma.Registry) *huma.Schema {
	return &huma.Schema{
		Type:          huma.TypeObject,
		OneOf:         []*huma.Schema{{Type: huma.TypeObject}},
		Discriminator: &huma.Discriminator{PropertyName: "kind", Mapping: map[string]string{}},
	}
}

type shapeInput struct {
	Body shape
}

type upload struct {
	Name   string        `form:"name" required:"true"`
	Single huma.FormFile `form:"single" required:"true"`
}

type uploadInput struct {
	RawBody huma.MultipartFormFiles[upload]
}

type uploads struct {
	Many []huma.FormFile `form:"many" required:"true"`
}

type uploadsInput struct {
	RawBody huma.MultipartFormFiles[uploads]
}

func probing[I any](method string) httpapi.Registrar {
	return func(api huma.API) {
		httpapi.Register(api, huma.Operation{OperationID: "probe", Method: method, Path: "/probe"},
			func(context.Context, *I) (*probeOutput, error) {
				return &probeOutput{Body: probeBody{Value: "ok"}}, nil
			})
	}
}

func form(t *testing.T, field, file string) (io.Reader, string) {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	if field != "" {
		require.NoError(t, writer.WriteField(field, "value"))
	}
	if file != "" {
		part, err := writer.CreateFormFile(file, "a.txt")
		require.NoError(t, err)
		_, err = part.Write([]byte("content"))
		require.NoError(t, err)
	}
	require.NoError(t, writer.Close())
	return body, writer.FormDataContentType()
}

func assertMissing(t *testing.T, registrar httpapi.Registrar, method, contentType string, body io.Reader, status int, location string) {
	t.Helper()
	logs := testutil.CaptureLogs(t)
	handler, _ := httpapi.New(version, registrar)
	request := httptest.NewRequestWithContext(t.Context(), method, probe, body)
	request.Header.Set("Content-Type", contentType)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	assert.Equal(t, status, response.Code)
	assert.Equal(t, []apperr.FieldError{{Location: location, Code: apperr.FieldRequired}}, decodeProblem(t, response).Errors)
	assert.Contains(t, logs.String(), location+": ")
}

func TestMissingInput(t *testing.T) {
	t.Run("query parameter", func(t *testing.T) {
		assertMissing(t, probing[queryInput](http.MethodGet), http.MethodGet, "", nil,
			http.StatusUnprocessableEntity, "query.search")
	})

	t.Run("deep object query parameter", func(t *testing.T) {
		assertMissing(t, probing[deepInput](http.MethodGet), http.MethodGet, "", nil,
			http.StatusUnprocessableEntity, "query.filter")
	})

	t.Run("path parameter", func(t *testing.T) {
		assertMissing(t, probing[pathInput](http.MethodGet), http.MethodGet, "", nil,
			http.StatusUnprocessableEntity, "path.id")
	})

	t.Run("header parameter", func(t *testing.T) {
		assertMissing(t, probing[headerInput](http.MethodGet), http.MethodGet, "", nil,
			http.StatusUnprocessableEntity, "header.X-Key")
	})

	t.Run("cookie parameter", func(t *testing.T) {
		assertMissing(t, probing[cookieInput](http.MethodGet), http.MethodGet, "", nil,
			http.StatusUnprocessableEntity, "cookie.session")
	})

	t.Run("request body", func(t *testing.T) {
		assertMissing(t, rejecting, http.MethodPost, jsonType, strings.NewReader(""), http.StatusBadRequest, "body")
	})

	t.Run("dependent property", func(t *testing.T) {
		assertMissing(t, probing[dependentInput](http.MethodPost), http.MethodPost, jsonType,
			strings.NewReader(`{"from":"a"}`), http.StatusUnprocessableEntity, "body.to")
	})

	t.Run("discriminator property", func(t *testing.T) {
		assertMissing(t, probing[shapeInput](http.MethodPost), http.MethodPost, jsonType,
			strings.NewReader(`{}`), http.StatusUnprocessableEntity, "body.kind")
	})

	t.Run("form field", func(t *testing.T) {
		body, contentType := form(t, "", "single")

		assertMissing(t, probing[uploadInput](http.MethodPost), http.MethodPost, contentType, body,
			http.StatusUnprocessableEntity, "form.name")
	})

	t.Run("form file", func(t *testing.T) {
		body, contentType := form(t, "name", "")

		assertMissing(t, probing[uploadInput](http.MethodPost), http.MethodPost, contentType, body,
			http.StatusUnprocessableEntity, "form.single")
	})

	t.Run("form files", func(t *testing.T) {
		body, contentType := form(t, "", "")

		assertMissing(t, probing[uploadsInput](http.MethodPost), http.MethodPost, contentType, body,
			http.StatusUnprocessableEntity, "form.many")
	})
}
