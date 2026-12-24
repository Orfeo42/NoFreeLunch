package company_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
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
	"github.com/Orfeo42/NoFreeLunch/internal/testdb"
)

const (
	side              = 8
	tooManyPixels     = 2001
	hugeSide          = 100000
	concurrentUpdates = 2
)

func reset(t *testing.T, db *sqlx.DB) *company.Service {
	t.Helper()
	_, err := db.ExecContext(t.Context(), "TRUNCATE company_profile, company_logo")
	require.NoError(t, err)
	return company.NewService(db)
}

func profile() company.Profile {
	return company.Profile{Name: "Example", Address: check.Address{Country: "IT"}}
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

func progressiveJPEG(side int) []byte {
	const blockSide, components = 8, 3
	high, low := byte(side>>8), byte(side&0xff)
	content := []byte{0xff, 0xd8, 0xff, 0xdb, 0, 67, 0}
	content = append(content, bytes.Repeat([]byte{1}, blockSide*blockSide)...)
	content = append(content, 0xff, 0xc2, 0, 17, 8, high, low, high, low, components, 1, 0x11, 0, 2, 0x11, 0, 3, 0x11, 0)
	content = append(content, 0xff, 0xc4, 0, 20, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	content = append(content, 0xff, 0xda, 0, 12, components, 1, 0, 2, 0, 3, 0, 0, 0, 0)
	blocks := (side + blockSide - 1) / blockSide
	content = append(content, make([]byte, (blocks*blocks*components+blockSide-1)/blockSide)...)
	return append(content, 0xff, 0xd9)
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

		_, err := company.NewService(closed).Get(t.Context())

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
		assertOneWins(t, concurrentResults(t, reset(t, db), 0))
	})

	t.Run("two later saves at once", func(t *testing.T) {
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
			{Location: "body.name", Code: apperr.FieldRequired},
			{Location: "body.vat_number", Code: apperr.FieldWrongCheckDigit},
			{Location: "body.tax_code", Code: apperr.FieldInvalid},
			{Location: "body.email", Code: apperr.FieldInvalid},
			{Location: "body.certified_email", Code: apperr.FieldInvalid},
			{Location: "body.website", Code: apperr.FieldInvalid},
			{Location: "body.iban", Code: apperr.FieldWrongCheckDigit},
		}, invalid.Fields)
		got, err := service.Get(t.Context())
		require.NoError(t, err)
		assert.Zero(t, got.Version)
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
		assert.Len(t, got.LogoVersion, 64)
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

	t.Run("progressive jpeg of the largest size", func(t *testing.T) {
		service := reset(t, db)

		require.NoError(t, service.SaveLogo(t.Context(), "image/jpeg", progressiveJPEG(tooManyPixels-1)))
	})

	t.Run("uploads at once all succeed", func(t *testing.T) {
		service := reset(t, db)
		content := progressiveJPEG(tooManyPixels - 1)
		var wg sync.WaitGroup
		results := make([]error, concurrentUpdates)
		for index := range concurrentUpdates {
			wg.Go(func() { results[index] = service.SaveLogo(t.Context(), "image/jpeg", content) })
		}
		wg.Wait()

		require.NoError(t, errors.Join(results...))
	})

	t.Run("request that has ended", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		err := reset(t, db).SaveLogo(ctx, "image/png", pngImage(t, side, side))

		require.ErrorIs(t, err, apperr.ErrRequestTimeout)
		require.ErrorIs(t, err, context.Canceled)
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

	t.Run("truncated png", func(t *testing.T) {
		content := pngImage(t, side, side)

		assertLogoRefused(t, reset(t, db), "image/png", content[:len(content)/2], apperr.ErrUnsupportedMediaType)
	})

	t.Run("truncated jpeg", func(t *testing.T) {
		content := jpegImage(t)

		assertLogoRefused(t, reset(t, db), "image/jpeg", content[:len(content)-side], apperr.ErrUnsupportedMediaType)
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

	t.Run("without a logo", func(t *testing.T) {
		require.NoError(t, reset(t, db).DeleteLogo(t.Context()))
	})
}
