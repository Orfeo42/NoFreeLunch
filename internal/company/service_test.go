package company_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"sync"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/check"
	"github.com/Orfeo42/NoFreeLunch/internal/company"
	"github.com/Orfeo42/NoFreeLunch/internal/config"
	"github.com/Orfeo42/NoFreeLunch/internal/storage"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
	"github.com/Orfeo42/NoFreeLunch/internal/testdb/testserver"
	"github.com/Orfeo42/NoFreeLunch/internal/testutil"
	"github.com/Orfeo42/NoFreeLunch/internal/testutil/testparty"
)

const (
	side              = 8
	signatureLength   = 8
	tooManyPixels     = 2001
	hugeSide          = 100000
	concurrentUpdates = 2
)

func reset(t *testing.T, db *sqlx.DB) *company.Service {
	t.Helper()
	_, err := db.ExecContext(t.Context(), "TRUNCATE company_profile, company_logo")
	require.NoError(t, err)
	return company.NewService(db, storage.New(testserver.NewBucket(t)))
}

func unreachableStore(t *testing.T) *storage.Store {
	t.Helper()
	return storage.New(config.S3{
		Host: testutil.Loopback, Port: testutil.FreePort(t), Region: "garage",
		AccessKeyID: "id", SecretAccessKey: "secret", Bucket: "bucket",
	})
}

func logoKey(content []byte) string {
	sum := sha256.Sum256(content)
	return "company-logo/" + hex.EncodeToString(sum[:])
}

func profile() company.Profile {
	return testparty.Company("Example")
}

func assertRefused(t *testing.T, service *company.Service, typed company.Profile, field apperr.FieldError) {
	t.Helper()
	err := service.Update(t.Context(), typed, 0)

	var invalid *apperr.ValidationError
	require.ErrorAs(t, err, &invalid)
	assert.Equal(t, []apperr.FieldError{field}, invalid.Fields)
}

func pngImage(t *testing.T, width, height int) []byte {
	t.Helper()
	buffer := &bytes.Buffer{}
	require.NoError(t, png.Encode(buffer, image.NewRGBA(image.Rect(0, 0, width, height))))
	return buffer.Bytes()
}

func jpegImage(t *testing.T) []byte {
	t.Helper()
	buffer := &bytes.Buffer{}
	require.NoError(t, jpeg.Encode(buffer, image.NewRGBA(image.Rect(0, 0, side, side)), nil))
	return buffer.Bytes()
}

func hugeHeader() []byte {
	chunk := []byte("IHDR")
	chunk = binary.BigEndian.AppendUint32(chunk, hugeSide)
	chunk = binary.BigEndian.AppendUint32(chunk, hugeSide)
	chunk = append(chunk, 8, 6, 0, 0, 0)
	content := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0d")
	content = append(content, chunk...)
	return binary.BigEndian.AppendUint32(content, crc32.ChecksumIEEE(chunk))
}

func assertLogoRefused(t *testing.T, service *company.Service, mediaType string, content []byte, code apperr.CodeError) {
	t.Helper()
	require.ErrorIs(t, service.SaveLogo(t.Context(), mediaType, content), code)
	_, err := service.Logo(t.Context())
	require.ErrorIs(t, err, apperr.ErrNotFound)
}

func concurrentResults(t *testing.T, service *company.Service, version int64) []error {
	t.Helper()
	var wg sync.WaitGroup
	results := make([]error, concurrentUpdates)
	for index := range concurrentUpdates {
		wg.Go(func() { results[index] = service.Update(t.Context(), profile(), version) })
	}
	wg.Wait()
	return results
}

func assertOneWins(t *testing.T, results []error) {
	t.Helper()
	first, second := results[0], results[1]
	if first != nil {
		first, second = second, first
	}
	require.NoError(t, first)
	require.ErrorIs(t, second, apperr.ErrOutdated)
}

func TestGet(t *testing.T) {
	db := testdb.New(t)

	t.Run("answers an empty Italian company before any save", func(t *testing.T) {
		got, err := reset(t, db).Get(t.Context())

		require.NoError(t, err)
		assert.Equal(t, company.Company{Profile: company.Profile{Address: check.Address{Country: "IT"}}}, got)
	})

	t.Run("fails without a database", func(t *testing.T) {
		closed := testdb.New(t)
		require.NoError(t, closed.Close())

		_, err := company.NewService(closed, nil).Get(t.Context())

		require.Error(t, err)
	})
}

func TestUpdate(t *testing.T) {
	db := testdb.New(t)

	t.Run("saves every field normalised and raises the version", func(t *testing.T) {
		service := reset(t, db)
		typed := company.Profile{
			Name: " Example ", VATNumber: "it 12345678903", TaxCode: "rssmra80a01h501u",
			Address: check.Address{
				Street: " Via Inventata 1 ", PostalCode: "00100", City: "Roma", Province: "rm", Country: "IT",
			},
			Email: " info@example.com ", CertifiedEmail: "pec@example.com", Phone: " 000 ",
			Website: " https://example.com/x ", BankName: " Bank ", IBAN: "it60 x054 2811 1010 0000 0123 456",
		}
		stored := company.Profile{
			Name: "Example", VATNumber: "12345678903", TaxCode: "RSSMRA80A01H501U",
			Address: check.Address{
				Street: "Via Inventata 1", PostalCode: "00100", City: "Roma", Province: "RM", Country: "IT",
			},
			Email: "info@example.com", CertifiedEmail: "pec@example.com", Phone: "000",
			Website: "https://example.com/x", BankName: "Bank", IBAN: "IT60X0542811101000000123456",
		}

		require.NoError(t, service.Update(t.Context(), typed, 0))
		first, err := service.Get(t.Context())
		require.NoError(t, err)
		assert.Equal(t, company.Company{Profile: stored, Version: 1}, first)

		require.NoError(t, service.Update(t.Context(), profile(), 1))
		second, err := service.Get(t.Context())
		require.NoError(t, err)
		assert.Equal(t, company.Company{Profile: profile(), Version: 2}, second)
	})

	t.Run("version of a profile never saved", func(t *testing.T) {
		require.ErrorIs(t, reset(t, db).Update(t.Context(), profile(), 1), apperr.ErrOutdated)
	})

	t.Run("old version", func(t *testing.T) {
		service := reset(t, db)
		require.NoError(t, service.Update(t.Context(), profile(), 0))

		require.ErrorIs(t, service.Update(t.Context(), profile(), 0), apperr.ErrOutdated)
	})

	t.Run("two first saves at once", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		assertOneWins(t, concurrentResults(t, reset(t, db), 0))
	})

	t.Run("two later saves at once", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		require.NoError(t, service.Update(t.Context(), profile(), 0))

		assertOneWins(t, concurrentResults(t, service, 1))
	})

	t.Run("reports every problem together and stores nothing", func(t *testing.T) {
		service := reset(t, db)

		err := service.Update(t.Context(), company.Profile{
			Name: "  ", VATNumber: "12345678904", TaxCode: "x",
			Address: check.Address{PostalCode: "1", Country: "IT"},
			Email:   "x", CertifiedEmail: "y", Website: "ftp://example.com", IBAN: "DE88370400440532013000",
		}, 0)

		var invalid *apperr.ValidationError
		require.ErrorAs(t, err, &invalid)
		assert.Equal(t, []apperr.FieldError{
			{Location: "body.address.postal_code", Code: apperr.FieldInvalid},
			{Location: "body.vat_number", Code: apperr.FieldWrongCheckDigit},
			{Location: "body.tax_code", Code: apperr.FieldInvalid},
			{Location: "body.email", Code: apperr.FieldInvalid},
			{Location: "body.certified_email", Code: apperr.FieldInvalid},
			{Location: "body.website", Code: apperr.FieldInvalid},
			{Location: "body.iban", Code: apperr.FieldWrongCheckDigit},
			{Location: "body.name", Code: apperr.FieldRequired},
			{Location: "body.address.street", Code: apperr.FieldRequired},
			{Location: "body.address.city", Code: apperr.FieldRequired},
		}, invalid.Fields)
		got, err := service.Get(t.Context())
		require.NoError(t, err)
		assert.Zero(t, got.Version)
	})

	t.Run("without a name", func(t *testing.T) {
		typed := profile()
		typed.Name = " "

		assertRefused(t, reset(t, db), typed, apperr.FieldError{Location: "body.name", Code: apperr.FieldRequired})
	})

	t.Run("without a VAT number", func(t *testing.T) {
		typed := profile()
		typed.VATNumber = ""

		assertRefused(t, reset(t, db), typed, apperr.FieldError{Location: "body.vat_number", Code: apperr.FieldRequired})
	})

	t.Run("without a street", func(t *testing.T) {
		typed := profile()
		typed.Address.Street = ""

		assertRefused(t, reset(t, db), typed, apperr.FieldError{Location: "body.address.street", Code: apperr.FieldRequired})
	})

	t.Run("without a postal code", func(t *testing.T) {
		typed := profile()
		typed.Address.PostalCode = ""

		assertRefused(t, reset(t, db), typed, apperr.FieldError{Location: "body.address.postal_code", Code: apperr.FieldRequired})
	})

	t.Run("without a city", func(t *testing.T) {
		typed := profile()
		typed.Address.City = ""

		assertRefused(t, reset(t, db), typed, apperr.FieldError{Location: "body.address.city", Code: apperr.FieldRequired})
	})

	t.Run("without a country", func(t *testing.T) {
		typed := profile()
		typed.Address.Country = ""

		assertRefused(t, reset(t, db), typed, apperr.FieldError{Location: "body.address.country", Code: apperr.FieldRequired})
	})

	t.Run("reports an invalid VAT number once", func(t *testing.T) {
		typed := profile()
		typed.VATNumber = "IT"

		assertRefused(t, reset(t, db), typed, apperr.FieldError{Location: "body.vat_number", Code: apperr.FieldInvalid})
	})

	t.Run("website without a host", func(t *testing.T) {
		typed := profile()
		typed.Website = "https:///path"

		require.ErrorIs(t, reset(t, db).Update(t.Context(), typed, 0), apperr.ErrValidation)
	})

	t.Run("website without a scheme gets https", func(t *testing.T) {
		service := reset(t, db)
		typed := profile()
		typed.Website = "www.example.com"

		require.NoError(t, service.Update(t.Context(), typed, 0))

		got, err := service.Get(t.Context())
		require.NoError(t, err)
		assert.Equal(t, "https://www.example.com", got.Website)
	})

	t.Run("foreign company", func(t *testing.T) {
		typed := profile()
		typed.Address.Country = "DE"
		typed.VATNumber = "DE123456789"

		require.NoError(t, reset(t, db).Update(t.Context(), typed, 0))
	})
}

func TestSaveLogo(t *testing.T) {
	db := testdb.New(t)

	t.Run("stores a png as sent and leaves the version", func(t *testing.T) {
		service := reset(t, db)
		content := pngImage(t, side, side)

		require.NoError(t, service.SaveLogo(t.Context(), "image/png", content))

		logo, err := service.Logo(t.Context())
		require.NoError(t, err)
		assert.Equal(t, content, logo.Content)
		assert.Equal(t, "image/png", logo.MediaType)
		got, err := service.Get(t.Context())
		require.NoError(t, err)
		assert.Equal(t, logo.SHA256, got.LogoVersion)
		assert.Len(t, got.LogoVersion, hex.EncodedLen(sha256.Size))
		assert.Zero(t, got.Version)
	})

	t.Run("replaces with a jpeg", func(t *testing.T) {
		service := reset(t, db)
		require.NoError(t, service.SaveLogo(t.Context(), "image/png", pngImage(t, side, side)))

		require.NoError(t, service.SaveLogo(t.Context(), "image/jpeg", jpegImage(t)))

		logo, err := service.Logo(t.Context())
		require.NoError(t, err)
		assert.Equal(t, "image/jpeg", logo.MediaType)
	})

	t.Run("largest side", func(t *testing.T) {
		require.NoError(t, reset(t, db).SaveLogo(t.Context(), "image/png", pngImage(t, tooManyPixels-1, 1)))
	})

	t.Run("too wide", func(t *testing.T) {
		assertLogoRefused(t, reset(t, db), "image/png", pngImage(t, tooManyPixels, 1), apperr.ErrPayloadTooLarge)
	})

	t.Run("too tall", func(t *testing.T) {
		assertLogoRefused(t, reset(t, db), "image/png", pngImage(t, 1, tooManyPixels), apperr.ErrPayloadTooLarge)
	})

	t.Run("small file declaring huge dimensions", func(t *testing.T) {
		assertLogoRefused(t, reset(t, db), "image/png", hugeHeader(), apperr.ErrPayloadTooLarge)
	})

	t.Run("other type", func(t *testing.T) {
		assertLogoRefused(t, reset(t, db), "image/gif", pngImage(t, side, side), apperr.ErrUnsupportedMediaType)
	})

	t.Run("content of another type", func(t *testing.T) {
		assertLogoRefused(t, reset(t, db), "image/jpeg", pngImage(t, side, side), apperr.ErrUnsupportedMediaType)
	})

	t.Run("not an image", func(t *testing.T) {
		assertLogoRefused(t, reset(t, db), "image/png", []byte("text"), apperr.ErrUnsupportedMediaType)
	})

	t.Run("same content twice", func(t *testing.T) {
		service := reset(t, db)
		content := pngImage(t, side, side)
		require.NoError(t, service.SaveLogo(t.Context(), "image/png", content))
		first, err := service.Logo(t.Context())
		require.NoError(t, err)

		require.NoError(t, service.SaveLogo(t.Context(), "image/png", content))

		second, err := service.Logo(t.Context())
		require.NoError(t, err)
		assert.Equal(t, first, second)
		assert.Equal(t, logoKey(content), second.ObjectKey)
	})

	t.Run("replace keeps the old object", func(t *testing.T) {
		reset(t, db)
		store := storage.New(testserver.NewBucket(t))
		service := company.NewService(db, store)
		first := pngImage(t, side, side)
		require.NoError(t, service.SaveLogo(t.Context(), "image/png", first))

		require.NoError(t, service.SaveLogo(t.Context(), "image/jpeg", jpegImage(t)))

		kept, err := store.Get(t.Context(), logoKey(first))
		require.NoError(t, err)
		assert.Equal(t, first, kept)
	})

	t.Run("failed upload keeps the previous logo", func(t *testing.T) {
		service := reset(t, db)
		content := pngImage(t, side, side)
		require.NoError(t, service.SaveLogo(t.Context(), "image/png", content))

		err := company.NewService(db, unreachableStore(t)).SaveLogo(t.Context(), "image/jpeg", jpegImage(t))

		require.ErrorIs(t, err, apperr.ErrStorageUnavailable)
		logo, err := service.Logo(t.Context())
		require.NoError(t, err)
		assert.Equal(t, content, logo.Content)
		assert.Equal(t, "image/png", logo.MediaType)
	})

	t.Run("two uploads at once", func(t *testing.T) {
		testdb.AllowParallel(t, db)
		service := reset(t, db)
		first, second := pngImage(t, side, side), pngImage(t, side, 1)
		var wg sync.WaitGroup
		var firstErr, secondErr error
		wg.Go(func() { firstErr = service.SaveLogo(t.Context(), "image/png", first) })
		wg.Go(func() { secondErr = service.SaveLogo(t.Context(), "image/png", second) })
		wg.Wait()

		require.NoError(t, firstErr)
		require.NoError(t, secondErr)
		logo, err := service.Logo(t.Context())
		require.NoError(t, err)
		assert.Contains(t, [][]byte{first, second}, logo.Content)
		assert.Equal(t, logoKey(logo.Content), logo.ObjectKey)
	})

	t.Run("reads nothing after the header", func(t *testing.T) {
		service := reset(t, db)
		content := pngImage(t, side, side)
		damaged := content[:len(content)/2]

		require.NoError(t, service.SaveLogo(t.Context(), "image/png", damaged))
	})

	t.Run("png without its header", func(t *testing.T) {
		content := pngImage(t, side, side)

		assertLogoRefused(t, reset(t, db), "image/png", content[:signatureLength], apperr.ErrUnsupportedMediaType)
	})

	t.Run("jpeg without its header", func(t *testing.T) {
		content := jpegImage(t)

		assertLogoRefused(t, reset(t, db), "image/jpeg", content[:signatureLength], apperr.ErrUnsupportedMediaType)
	})
}

func TestLogo(t *testing.T) {
	db := testdb.New(t)

	t.Run("unreachable storage", func(t *testing.T) {
		require.NoError(t, reset(t, db).SaveLogo(t.Context(), "image/png", pngImage(t, side, side)))

		_, err := company.NewService(db, unreachableStore(t)).Logo(t.Context())

		require.ErrorIs(t, err, apperr.ErrStorageUnavailable)
	})

	t.Run("object missing from the storage", func(t *testing.T) {
		require.NoError(t, reset(t, db).SaveLogo(t.Context(), "image/png", pngImage(t, side, side)))

		_, err := company.NewService(db, storage.New(testserver.NewBucket(t))).Logo(t.Context())

		require.ErrorIs(t, err, apperr.ErrInternal)
		require.NotErrorIs(t, err, apperr.ErrStorageUnavailable)
		require.NotErrorIs(t, err, apperr.ErrNotFound)
	})
}

func TestDeleteLogo(t *testing.T) {
	db := testdb.New(t)

	t.Run("removes the logo", func(t *testing.T) {
		service := reset(t, db)
		require.NoError(t, service.SaveLogo(t.Context(), "image/png", pngImage(t, side, side)))

		require.NoError(t, service.DeleteLogo(t.Context()))

		_, err := service.Logo(t.Context())
		require.ErrorIs(t, err, apperr.ErrNotFound)
	})

	t.Run("keeps the object and needs no storage", func(t *testing.T) {
		reset(t, db)
		store := storage.New(testserver.NewBucket(t))
		content := pngImage(t, side, side)
		require.NoError(t, company.NewService(db, store).SaveLogo(t.Context(), "image/png", content))

		require.NoError(t, company.NewService(db, unreachableStore(t)).DeleteLogo(t.Context()))

		kept, err := store.Get(t.Context(), logoKey(content))
		require.NoError(t, err)
		assert.Equal(t, content, kept)
	})

	t.Run("without a logo", func(t *testing.T) {
		require.NoError(t, reset(t, db).DeleteLogo(t.Context()))
	})
}

func TestMissingForInvoice(t *testing.T) {
	missing := func(locations ...string) []apperr.FieldError {
		fields := make([]apperr.FieldError, 0, len(locations))
		for _, location := range locations {
			fields = append(fields, apperr.FieldError{Location: location, Code: apperr.FieldRequired})
		}
		return fields
	}
	complete := company.Company{
		Profile: company.Profile{
			Name: "Example Seller", VATNumber: "12345678903",
			Address: check.Address{Street: "Via Esempio 1", PostalCode: "00100", City: "Roma", Country: "IT"},
		},
		Version: 1,
	}

	t.Run("complete", func(t *testing.T) {
		assert.Empty(t, complete.MissingForInvoice())
	})

	t.Run("never saved", func(t *testing.T) {
		unsaved := company.Company{Profile: company.Profile{Address: check.Address{Country: "IT"}}}

		assert.Equal(t, missing("company.name", "company.vat_number", "company.address.street",
			"company.address.postal_code", "company.address.city", "company.address.country"),
			unsaved.MissingForInvoice())
	})

	t.Run("saved without VAT number and city", func(t *testing.T) {
		partial := complete
		partial.VATNumber, partial.Address.City = "", ""

		assert.Equal(t, missing("company.vat_number", "company.address.city"), partial.MissingForInvoice())
	})
}
