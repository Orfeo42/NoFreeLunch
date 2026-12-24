package testserver_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Orfeo42/NoFreeLunch/internal/testdb/testserver"
)

func TestNewBucket(t *testing.T) {
	t.Run("gives every caller its own bucket on the same server", func(t *testing.T) {
		first := testserver.NewBucket(t)
		second := testserver.NewBucket(t)

		assert.NotEqual(t, first.Bucket, second.Bucket)
		assert.Equal(t, first.Port, second.Port)
		assert.Equal(t, first.AccessKeyID, second.AccessKeyID)
	})
}
