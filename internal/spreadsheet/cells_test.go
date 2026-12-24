package spreadsheet

import (
	"encoding/xml"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func kindsOf(sheet string) *kindReader {
	return &kindReader{decoder: xml.NewDecoder(strings.NewReader(sheet))}
}

func TestKindReader(t *testing.T) {
	t.Run("tells the types and the formulas of the cells", func(t *testing.T) {
		reader := kindsOf(`<sheetData><row r="2"><c r="A2"><v>1</v></c><c r="B2" t="n"><f>A2</f><v>1</v></c>` +
			`<c r="C2" t="s"><v>0</v></c><c r="D2" t="e"><f>1/0</f><v>#DIV/0!</v></c><c t="e"><v>#REF!</v></c>` +
			`<c r="G2" t="str"><f>A2</f><v>x</v></c><c r="H2" t="inlineStr"><is><t>x</t></is></c></row></sheetData>`)

		found, err := reader.row(2)

		require.NoError(t, err)
		assert.Equal(t, map[int]cellKind{
			0: {}, 1: {computed: true}, 2: {notNumber: true}, 3: {notNumber: true, computed: true},
			4: {notNumber: true, computed: true}, 6: {notNumber: true, computed: true}, 7: {notNumber: true},
		}, found)
	})

	t.Run("finds rows by their number, with or without it written", func(t *testing.T) {
		reader := kindsOf(`<sheetData><row><c t="s"/></row><row r="4"><c t="s"/></row><row><c t="b"/></row></sheetData>`)

		first, err := reader.row(1)
		require.NoError(t, err)
		missing, err := reader.row(3)
		require.NoError(t, err)
		fifth, err := reader.row(5)
		require.NoError(t, err)
		after, err := reader.row(6)
		require.NoError(t, err)

		assert.Len(t, first, 1)
		assert.Empty(t, missing)
		assert.Equal(t, map[int]cellKind{0: {notNumber: true}}, fifth)
		assert.Empty(t, after)
	})

	t.Run("refuses broken XML", func(t *testing.T) {
		_, err := kindsOf(`<sheetData><row r="1"><c>`).row(1)

		require.ErrorContains(t, err, "decode sheet row")
	})

	t.Run("refuses a broken cell name", func(t *testing.T) {
		_, err := kindsOf(`<sheetData><row r="1"><c r="1A"/></row></sheetData>`).row(1)

		require.ErrorContains(t, err, "read cell name")
	})
}
