package company_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/company"
	"github.com/Orfeo42/NoFreeLunch/internal/httpapi"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
	"github.com/Orfeo42/NoFreeLunch/internal/testutil"
)

const (
	companyPath   = "/api/v1/company"
	logoPath      = "/api/v1/company/logo"
	logoLimit     = 1 << 20
	longestStreet = 200

	emptyCompany = `{"name":"","vat_number":"","tax_code":"",` +
		`"address":{"street":"","postal_code":"","city":"","province":"","country":"IT"},` +
		`"email":"","certified_email":"","phone":"","website":"","bank_name":"","iban":"",` +
		`"version":0,"logo_version":""}`
	validInput = `{"name":"Example","vat_number":"12345678903","tax_code":"",` +
		`"address":{"street":"Via Esempio 1","postal_code":"00100","city":"Roma","province":"","country":"IT"},` +
		`"email":"","certified_email":"","phone":"","website":"","bank_name":"","iban":"","version":0}`
)

func send(t *testing.T, handler http.Handler, method, path, contentType string, body io.Reader) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), method, path, body)
	request.Header.Set("Content-Type", contentType)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func putCompany(t *testing.T, handler http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	return send(t, handler, http.MethodPut, companyPath, "application/json", strings.NewReader(body))
}

func putLogo(t *testing.T, handler http.Handler, contentType string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	return send(t, handler, http.MethodPut, logoPath, contentType, bytes.NewReader(content))
}

func assertProblem(t *testing.T, response *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	assert.Equal(t, status, response.Code)
	assert.Contains(t, response.Body.String(), `"code":"`+code+`"`)
}

func TestRegister(t *testing.T) {
	db := testdb.New(t)
	handler, spec := httpapi.New("test", reset(t, db).Register)

	t.Run("documents the operations", func(t *testing.T) {
		assert.Equal(t, "get-company", spec.Paths[companyPath].Get.OperationID)
		assert.Equal(t, "update-company", spec.Paths[companyPath].Put.OperationID)
		assert.Equal(t, "get-company-logo", spec.Paths[logoPath].Get.OperationID)
		assert.Equal(t, "update-company-logo", spec.Paths[logoPath].Put.OperationID)
		assert.Equal(t, "delete-company-logo", spec.Paths[logoPath].Delete.OperationID)
		assert.Len(t, spec.Paths[logoPath].Get.Responses["200"].Content, 2)
		assert.Empty(t, spec.Paths[logoPath].Get.Parameters)
		assert.Empty(t, spec.Paths[logoPath].Put.Parameters)
		assert.Len(t, spec.Paths[logoPath].Put.RequestBody.Content, 2)
		assert.True(t, spec.Paths[logoPath].Put.RequestBody.Required)
	})

	t.Run("answers the empty company", func(t *testing.T) {
		reset(t, db)

		response := send(t, handler, http.MethodGet, companyPath, "", nil)

		assert.Equal(t, http.StatusOK, response.Code)
		assert.JSONEq(t, emptyCompany, response.Body.String())
	})

	t.Run("saves and then refuses the old version", func(t *testing.T) {
		reset(t, db)
		testutil.CaptureLogs(t)

		saved := putCompany(t, handler, validInput)
		again := putCompany(t, handler, validInput)

		assert.Equal(t, http.StatusOK, saved.Code)
		assert.Contains(t, saved.Body.String(), `"name":"Example"`)
		assert.Contains(t, saved.Body.String(), `"version":1`)
		assertProblem(t, again, http.StatusConflict, "outdated")
	})

	t.Run("field problems", func(t *testing.T) {
		reset(t, db)
		testutil.CaptureLogs(t)

		response := putCompany(t, handler, strings.Replace(validInput, `"iban":""`, `"iban":"DE88370400440532013000"`, 1))

		assertProblem(t, response, http.StatusUnprocessableEntity, "validation_failed")
		assert.Contains(t, response.Body.String(), `{"location":"body.iban","code":"wrong_check_digit"}`)
	})

	t.Run("empty name", func(t *testing.T) {
		testutil.CaptureLogs(t)

		response := putCompany(t, handler, strings.Replace(validInput, `"Example"`, `""`, 1))

		assert.Contains(t, response.Body.String(), `{"location":"body.name","code":"required"}`)
	})

	t.Run("empty mandatory fields", func(t *testing.T) {
		reset(t, db)
		testutil.CaptureLogs(t)
		body := strings.NewReplacer(`"12345678903"`, `""`, `"Via Esempio 1"`, `""`, `"00100"`, `""`, `"Roma"`, `""`).
			Replace(validInput)

		response := putCompany(t, handler, body)

		assertProblem(t, response, http.StatusUnprocessableEntity, "validation_failed")
		assert.Contains(t, response.Body.String(), `{"location":"body.vat_number","code":"required"}`)
		assert.Contains(t, response.Body.String(), `{"location":"body.address.street","code":"required"}`)
		assert.Contains(t, response.Body.String(), `{"location":"body.address.postal_code","code":"required"}`)
		assert.Contains(t, response.Body.String(), `{"location":"body.address.city","code":"required"}`)
	})

	t.Run("empty country", func(t *testing.T) {
		testutil.CaptureLogs(t)

		response := putCompany(t, handler, strings.Replace(validInput, `"country":"IT"`, `"country":""`, 1))

		assert.Contains(t, response.Body.String(), `{"location":"body.address.country","code":"required"}`)
	})

	t.Run("text the database cannot store", func(t *testing.T) {
		reset(t, db)
		logs := testutil.CaptureLogs(t)

		response := putCompany(t, handler, strings.Replace(validInput, `"Example"`, `"Private\u0000Name"`, 1))

		assertProblem(t, response, http.StatusUnprocessableEntity, "validation_failed")
		assert.Contains(t, logs.String(), `"level":"INFO"`)
		assert.NotContains(t, logs.String(), "Private")
	})

	t.Run("too long text", func(t *testing.T) {
		testutil.CaptureLogs(t)

		response := putCompany(t, handler,
			strings.Replace(validInput, `"street":"Via Esempio 1"`, `"street":"`+strings.Repeat("a", longestStreet+1)+`"`, 1))

		assert.Contains(t, response.Body.String(), `{"location":"body.address.street","code":"too_long"}`)
	})

	t.Run("logo round trip", func(t *testing.T) {
		reset(t, db)
		content := pngImage(t, side, side)

		saved := putLogo(t, handler, "image/png", content)
		got := send(t, handler, http.MethodGet, logoPath, "", nil)

		assert.Equal(t, http.StatusOK, saved.Code)
		assert.NotContains(t, saved.Body.String(), `"logo_version":""`)
		assert.Equal(t, http.StatusOK, got.Code)
		assert.Equal(t, content, got.Body.Bytes())
		assert.Equal(t, "image/png", got.Header().Get("Content-Type"))
		assert.Equal(t, "private, no-cache", got.Header().Get("Cache-Control"))
		assert.Equal(t, "nosniff", got.Header().Get("X-Content-Type-Options"))
		assert.Regexp(t, `^"[0-9a-f]{64}"$`, got.Header().Get("ETag"))

		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, logoPath, nil)
		request.Header.Set("If-None-Match", got.Header().Get("ETag"))
		cached := httptest.NewRecorder()
		handler.ServeHTTP(cached, request)

		assert.Equal(t, http.StatusNotModified, cached.Code)
		assert.Empty(t, cached.Body.Bytes())
		assert.Equal(t, got.Header().Get("ETag"), cached.Header().Get("ETag"))
		assert.Equal(t, "private, no-cache", cached.Header().Get("Cache-Control"))
	})

	t.Run("delete answers the company", func(t *testing.T) {
		reset(t, db)
		testutil.CaptureLogs(t)
		require.Equal(t, http.StatusOK, putLogo(t, handler, "image/png", pngImage(t, side, side)).Code)

		deleted := send(t, handler, http.MethodDelete, logoPath, "", nil)
		again := send(t, handler, http.MethodDelete, logoPath, "", nil)
		gone := send(t, handler, http.MethodGet, logoPath, "", nil)

		assert.JSONEq(t, emptyCompany, deleted.Body.String())
		assert.Equal(t, http.StatusOK, again.Code)
		assertProblem(t, gone, http.StatusNotFound, "not_found")
	})

	t.Run("other content type", func(t *testing.T) {
		testutil.CaptureLogs(t)

		response := putLogo(t, handler, "image/gif", []byte("GIF89a"))

		assertProblem(t, response, http.StatusUnsupportedMediaType, "unsupported_media_type")
	})

	t.Run("json content type", func(t *testing.T) {
		testutil.CaptureLogs(t)

		response := putLogo(t, handler, "application/json", []byte("{}"))

		assertProblem(t, response, http.StatusUnsupportedMediaType, "unsupported_media_type")
	})

	t.Run("no content type", func(t *testing.T) {
		testutil.CaptureLogs(t)

		response := putLogo(t, handler, "", pngImage(t, side, side))

		assertProblem(t, response, http.StatusUnsupportedMediaType, "unsupported_media_type")
	})

	t.Run("empty body", func(t *testing.T) {
		testutil.CaptureLogs(t)

		response := putLogo(t, handler, "image/png", nil)

		assertProblem(t, response, http.StatusBadRequest, "bad_request")
	})

	t.Run("body at the limit is read", func(t *testing.T) {
		testutil.CaptureLogs(t)

		response := putLogo(t, handler, "image/png", make([]byte, logoLimit))

		assertProblem(t, response, http.StatusUnsupportedMediaType, "unsupported_media_type")
	})

	t.Run("body above the limit", func(t *testing.T) {
		testutil.CaptureLogs(t)

		response := putLogo(t, handler, "image/png", make([]byte, logoLimit+1))

		assertProblem(t, response, http.StatusRequestEntityTooLarge, "payload_too_large")
	})

	t.Run("chunked body above the limit", func(t *testing.T) {
		testutil.CaptureLogs(t)
		body := io.MultiReader(bytes.NewReader(make([]byte, logoLimit+1)))

		response := send(t, handler, http.MethodPut, logoPath, "image/png", body)

		assertProblem(t, response, http.StatusRequestEntityTooLarge, "payload_too_large")
	})

	t.Run("answers 503 when the storage is gone and keeps the rest", func(t *testing.T) {
		testutil.CaptureLogs(t)
		require.NoError(t, reset(t, db).SaveLogo(t.Context(), "image/png", pngImage(t, side, side)))
		broken, _ := httpapi.New("test", company.NewService(db, unreachableStore(t)).Register)

		logo := send(t, broken, http.MethodGet, logoPath, "", nil)
		upload := putLogo(t, broken, "image/jpeg", jpegImage(t))
		get := send(t, broken, http.MethodGet, companyPath, "", nil)
		update := putCompany(t, broken, validInput)

		assertProblem(t, logo, http.StatusServiceUnavailable, "storage_unavailable")
		assertProblem(t, upload, http.StatusServiceUnavailable, "storage_unavailable")
		assert.Equal(t, http.StatusOK, get.Code)
		assert.NotContains(t, get.Body.String(), `"logo_version":""`)
		assert.Equal(t, http.StatusOK, update.Code)
	})

	t.Run("answers not modified without the storage", func(t *testing.T) {
		testutil.CaptureLogs(t)
		require.NoError(t, reset(t, db).SaveLogo(t.Context(), "image/png", pngImage(t, side, side)))
		broken, _ := httpapi.New("test", company.NewService(db, unreachableStore(t)).Register)
		etag := `"` + strings.TrimPrefix(logoKey(pngImage(t, side, side)), "company-logo/") + `"`
		conditional := func(value string) *httptest.ResponseRecorder {
			request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, logoPath, nil)
			request.Header.Set("If-None-Match", value)
			response := httptest.NewRecorder()
			broken.ServeHTTP(response, request)
			return response
		}

		exact := conditional(etag)
		weak := conditional("W/" + etag)
		listed := conditional(`"other", ` + etag)
		star := conditional("*")
		other := conditional(`"other"`)

		assert.Equal(t, http.StatusNotModified, exact.Code)
		assert.Empty(t, exact.Body.Bytes())
		assert.Equal(t, etag, exact.Header().Get("ETag"))
		assert.Equal(t, "private, no-cache", exact.Header().Get("Cache-Control"))
		assert.Equal(t, http.StatusNotModified, weak.Code)
		assert.Equal(t, http.StatusNotModified, listed.Code)
		assert.Equal(t, http.StatusNotModified, star.Code)
		assertProblem(t, other, http.StatusServiceUnavailable, "storage_unavailable")
	})

	t.Run("answers a problem when the database is gone", func(t *testing.T) {
		testutil.CaptureLogs(t)
		closed := testdb.New(t)
		broken, _ := httpapi.New("test", reset(t, closed).Register)
		require.NoError(t, closed.Close())

		get := send(t, broken, http.MethodGet, companyPath, "", nil)
		update := putCompany(t, broken, validInput)
		logo := send(t, broken, http.MethodGet, logoPath, "", nil)
		upload := putLogo(t, broken, "image/png", pngImage(t, side, side))
		deleted := send(t, broken, http.MethodDelete, logoPath, "", nil)

		assert.Equal(t, http.StatusInternalServerError, get.Code)
		assert.Equal(t, http.StatusInternalServerError, update.Code)
		assert.Equal(t, http.StatusInternalServerError, logo.Code)
		assert.Equal(t, http.StatusInternalServerError, upload.Code)
		assert.Equal(t, http.StatusInternalServerError, deleted.Code)
	})
}
