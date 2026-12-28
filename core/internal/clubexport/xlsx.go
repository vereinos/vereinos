package clubexport

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"strconv"
	"strings"
	"time"
)

// zipTime is the modification time of every entry of an XLSX file, so the
// same data gives the same bytes.
var zipTime = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)

const xmlHeader = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"

// xlsxParts are the fixed parts of the workbook before the sheet, in the
// order they are written; {sheet} is the name of the sheet.
var xlsxParts = []struct{ name, body string }{
	{"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>` +
		`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
		`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` +
		`</Types>`},
	{"_rels/.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>` +
		`</Relationships>`},
	{"xl/workbook.xml", `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
		`<sheets><sheet name="{sheet}" sheetId="1" r:id="rId1"/></sheets></workbook>`},
	{"xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>` +
		`</Relationships>`},
}

const sheetPart = "xl/worksheets/sheet1.xml"

// xlsxWriter writes a minimal SpreadsheetML workbook (ECMA-376) with one
// sheet: header as first row, then a row per row. Every cell is
// an inline string, never a formula, number or date, so a value such as
// "=HYPERLINK(…)" stays text without an apostrophe. There are no styles,
// no document properties (docProps) and no time stamps: the same data
// gives the same bytes. The sheet goes into its zip entry row by row.
type xlsxWriter struct {
	zw     *zip.Writer
	sheet  io.Writer
	name   string
	cols   []string
	header []string
	refs   []string // column letters
	rows   int
}

func newXLSXWriter(w io.Writer, sheetName string, cols, header []string) *xlsxWriter {
	refs := make([]string, len(cols))
	for i := range cols {
		refs[i] = columnRef(i)
	}
	return &xlsxWriter{zw: zip.NewWriter(w), name: sheetName, cols: cols, header: header, refs: refs}
}

func (x *xlsxWriter) create(name string) (io.Writer, error) {
	return x.zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: zipTime})
}

func (x *xlsxWriter) begin() error {
	for _, p := range xlsxParts {
		f, err := x.create(p.name)
		if err != nil {
			return err
		}
		// The name is the key of a kind: nothing to escape.
		body := strings.Replace(p.body, "{sheet}", x.name, 1)
		if _, err := io.WriteString(f, xmlHeader+body); err != nil {
			return err
		}
	}
	f, err := x.create(sheetPart)
	if err != nil {
		return err
	}
	x.sheet = f
	if _, err := io.WriteString(f, xmlHeader+`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`); err != nil {
		return err
	}
	return x.line(x.header)
}

func (x *xlsxWriter) row(r row) error {
	cells := make([]string, len(x.cols))
	for i, col := range x.cols {
		cells[i] = r.text(col)
	}
	return x.line(cells)
}

// line writes one row of inline strings. xml.EscapeText escapes <, &, "
// and line breaks and replaces characters XML does not allow, such as
// U+0001, with U+FFFD.
func (x *xlsxWriter) line(cells []string) error {
	x.rows++
	n := strconv.Itoa(x.rows)
	if _, err := io.WriteString(x.sheet, `<row r="`+n+`">`); err != nil {
		return err
	}
	for i, v := range cells {
		if _, err := io.WriteString(x.sheet, `<c r="`+x.refs[i]+n+`" t="inlineStr"><is><t xml:space="preserve">`); err != nil {
			return err
		}
		if err := xml.EscapeText(x.sheet, []byte(v)); err != nil {
			return err
		}
		if _, err := io.WriteString(x.sheet, `</t></is></c>`); err != nil {
			return err
		}
	}
	_, err := io.WriteString(x.sheet, `</row>`)
	return err
}

func (x *xlsxWriter) end() error {
	if _, err := io.WriteString(x.sheet, `</sheetData></worksheet>`); err != nil {
		return err
	}
	return x.zw.Close()
}

// columnRef is the letter of the column with index i: A … Z, AA, AB, …
func columnRef(i int) string {
	var b []byte
	for i++; i > 0; i = (i - 1) / 26 {
		b = append([]byte{byte('A' + (i-1)%26)}, b...)
	}
	return string(b)
}
