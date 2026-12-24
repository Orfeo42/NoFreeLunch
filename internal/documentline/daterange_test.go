package documentline_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Orfeo42/NoFreeLunch/internal/documentline"
)

func TestDateRange(t *testing.T) {
	tests := map[string]struct {
		from, to    string
		first, last string
	}{
		"open":               {first: "1999-12-31", last: "9999-12-31"},
		"both given":         {from: "2026-01-01", to: "2026-03-31", first: "2026-01-01", last: "2026-03-31"},
		"before every date":  {from: "0000-01-01", to: "0000-01-02", first: "1999-12-31", last: "1999-12-31"},
		"only the first day": {from: "2026-01-01", first: "2026-01-01", last: "9999-12-31"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			first, last := documentline.DateRange(test.from, test.to)

			assert.Equal(t, test.first, first)
			assert.Equal(t, test.last, last)
		})
	}
}
