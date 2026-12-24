package spreadsheet

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"log/slog"
	"path"
	"slices"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
)

const workbookRelations = "xl/_rels/workbook.xml.rels"

type cellKind struct {
	notNumber bool
	computed  bool
}

type scannedRow struct {
	cells []string
	kinds map[int]cellKind
}

type kindReader struct {
	decoder *xml.Decoder
	held    xmlRow
	line    int
}

type xmlRow struct {
	Line  int       `xml:"r,attr"`
	Cells []xmlCell `xml:"c"`
}

type xmlCell struct {
	Name    string    `xml:"r,attr"`
	Type    string    `xml:"t,attr"`
	Formula *struct{} `xml:"f"`
}

type xmlRelations struct {
	Items []xmlRelation `xml:"Relationship"`
}

type xmlRelation struct {
	ID     string `xml:"Id,attr"`
	Target string `xml:"Target,attr"`
}

func openKinds(opened *excelize.File, name string) (*kindReader, error) {
	listed, found := opened.Pkg.Load(workbookRelations)
	content, isBytes := listed.([]byte)
	if !found || !isBytes {
		return nil, apperr.New(apperr.ErrValidation, "workbook has no relations")
	}
	var relations xmlRelations
	if err := xml.Unmarshal(content, &relations); err != nil {
		return nil, apperr.Wrap(err, "decode workbook relations")
	}
	sheets := opened.WorkBook.Sheets.Sheet
	at := slices.Index(opened.GetSheetList(), name)
	related := slices.IndexFunc(relations.Items, func(relation xmlRelation) bool {
		return at >= 0 && relation.ID == sheets[at].ID
	})
	part := ""
	if related >= 0 {
		target := relations.Items[related].Target
		part = path.Join("xl", target)
		if absolute, rooted := strings.CutPrefix(target, "/"); rooted {
			part = absolute
		}
	}
	stored, found := opened.Pkg.Load(part)
	content, isBytes = stored.([]byte)
	if !found || !isBytes {
		return nil, apperr.New(apperr.ErrValidation, "workbook is missing a sheet", slog.String("sheet", name))
	}
	return &kindReader{decoder: xml.NewDecoder(bytes.NewReader(content))}, nil
}

func (k *kindReader) scan(rows *excelize.Rows, line int) (scannedRow, error) {
	cells, err := rows.Columns()
	if err != nil {
		return scannedRow{}, apperr.Wrap(err, "read cells")
	}
	kinds, err := k.row(line)
	if err != nil {
		return scannedRow{}, err
	}
	return scannedRow{cells: cells, kinds: kinds}, nil
}

func (k *kindReader) finish() error {
	inData := k.line > 0
	for {
		token, err := k.decoder.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return apperr.Wrap(err, "decode sheet")
		}
		switch element := token.(type) {
		case xml.StartElement:
			if inData && element.Name.Local == "row" {
				return apperr.New(apperr.ErrValidation, "sheet has rows after its end")
			}
			inData = inData || element.Name.Local == "sheetData"
		case xml.EndElement:
			inData = inData && element.Name.Local != "sheetData"
		}
	}
}

func (k *kindReader) row(line int) (map[int]cellKind, error) {
	for k.line < line {
		token, err := k.decoder.Token()
		if errors.Is(err, io.EOF) {
			return map[int]cellKind{}, nil
		}
		if err != nil {
			return nil, apperr.Wrap(err, "decode sheet")
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "row" {
			continue
		}
		k.held = xmlRow{}
		if err := k.decoder.DecodeElement(&k.held, &start); err != nil {
			return nil, apperr.Wrap(err, "decode sheet row")
		}
		if k.held.Line == 0 {
			k.held.Line = k.line + 1
		}
		k.line = k.held.Line
	}
	if k.line != line {
		return map[int]cellKind{}, nil
	}
	return k.held.kinds()
}

func (r xmlRow) kinds() (map[int]cellKind, error) {
	kinds := make(map[int]cellKind, len(r.Cells))
	column := 0
	for _, cell := range r.Cells {
		column++
		if cell.Name != "" {
			var err error
			column, _, err = excelize.CellNameToCoordinates(cell.Name)
			if err != nil {
				return nil, apperr.Wrap(err, "read cell name")
			}
		}
		notNumber := cell.Type != "" && cell.Type != "n"
		kinds[column-1] = cellKind{notNumber: notNumber, computed: cell.Formula != nil || cell.Type == "e"}
	}
	return kinds, nil
}
