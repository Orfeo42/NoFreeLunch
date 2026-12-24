package company

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

const patience = 50 * time.Millisecond

func TestDecodeLogo(t *testing.T) {
	content := &bytes.Buffer{}
	require.NoError(t, png.Encode(content, image.NewRGBA(image.Rect(0, 0, 1, 1))))

	t.Run("waits for the decode in progress until the request ends", func(t *testing.T) {
		service := NewService(nil)
		require.NoError(t, service.decoding.Acquire(t.Context(), 1))
		ctx, cancel := context.WithTimeout(t.Context(), patience)
		defer cancel()

		err := service.decodeLogo(ctx, content.Bytes())

		require.ErrorIs(t, err, apperr.ErrRequestTimeout)
		assert.ErrorIs(t, err, context.DeadlineExceeded)
	})

	t.Run("frees the decoder afterwards", func(t *testing.T) {
		service := NewService(nil)

		require.NoError(t, service.decodeLogo(t.Context(), content.Bytes()))
		require.Error(t, service.decodeLogo(t.Context(), []byte("text")))

		assert.True(t, service.decoding.TryAcquire(1))
	})
}
