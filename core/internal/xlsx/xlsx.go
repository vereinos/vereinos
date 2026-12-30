// Package xlsx writes minimal SpreadsheetML workbooks (ECMA-376) with one
// sheet: the exports (package clubexport) and the templates of import lists
// (package clubimport). Package vostable reads them.
package xlsx

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"strconv"
	"strings"
	"time"
)

// ContentType is the media type of a workbook.
const ContentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// SheetPart is the path of the sheet in the file.
const SheetPart = "xl/worksheets/sheet1.xml"

// ZipTime is the modification time of every entry, so the same data gives
// the same bytes.
var ZipTime = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)

const (
	xmlHeader = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
	stylePart = "xl/styles.xml"
	// typesEnd and relsEnd close the parts a style part is added to.
	typesEnd = `</Types>`
	relsEnd  = `</Relationships>`
)

// parts are the fixed parts of the workbook before the sheet, in the
// order they are written; {sheet} is the name of the sheet.
var parts = []struct{ name, body string }{
	{"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>` +
		`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
		`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` +
		typesEnd},
	{"_rels/.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>` +
		relsEnd},
	{"xl/workbook.xml", `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
		`<sheets><sheet name="{sheet}" sheetId="1" r:id="rId1"/></sheets></workbook>`},
	{"xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>` +
		relsEnd},
}

// Style 1 of textStyles is the number format 49 ("@", text).
const (
	textStyles = `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
		`<fonts count="1"><font><sz val="11"/><name val="Calibri"/></font></fonts>` +
		`<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>` +
		`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
		`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
		`<cellXfs count="2"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>` +
		`<xf numFmtId="49" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/></cellXfs>` +
		`<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles></styleSheet>`
	styleType = `<Override PartName="/` + stylePart + `" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>`
	styleRel  = `<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`
)

// Writer writes a workbook: Begin once with the header, Row per row, End
// once. Every cell is an inline string, never a formula, number or date, so
// a value such as "=HYPERLINK(…)" stays text without an apostrophe. There
// are no document properties (docProps) and no time stamps: the same data
// gives the same bytes. The sheet goes into its zip entry row by row.
type Writer struct {
	// TextColumns gives the columns of the header the format "text", so a
	// spreadsheet program keeps leading zeros a person types.
	TextColumns bool

	zw    *zip.Writer
	sheet io.Writer
	name  string
	refs  []string // column letters
	rows  int
}

// NewWriter writes to w. sheet is the name of the sheet: at most 31
// characters, ASCII and nothing XML would escape.
func NewWriter(w io.Writer, sheet string) *Writer {
	return &Writer{zw: zip.NewWriter(w), name: sheet}
}

func (x *Writer) part(name, body string) (io.Writer, error) {
	f, err := x.zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: ZipTime})
	if err != nil {
		return nil, err
	}
	_, err = io.WriteString(f, xmlHeader+body)
	return f, err
}

// Begin writes the fixed parts and header as the first row.
func (x *Writer) Begin(header []string) error {
	for _, p := range parts {
		body := strings.Replace(p.body, "{sheet}", x.name, 1)
		if x.TextColumns {
			switch p.name {
			case "[Content_Types].xml":
				body = strings.Replace(body, typesEnd, styleType+typesEnd, 1)
			case "xl/_rels/workbook.xml.rels":
				body = strings.Replace(body, relsEnd, styleRel+relsEnd, 1)
			}
		}
		if _, err := x.part(p.name, body); err != nil {
			return err
		}
	}
	cols := ""
	if x.TextColumns {
		if _, err := x.part(stylePart, textStyles); err != nil {
			return err
		}
		cols = `<cols><col min="1" max="` + strconv.Itoa(len(header)) + `" width="24" style="1" customWidth="1"/></cols>`
	}
	f, err := x.part(SheetPart, `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`+cols+`<sheetData>`)
	if err != nil {
		return err
	}
	x.sheet = f
	x.refs = make([]string, len(header))
	for i := range header {
		x.refs[i] = ColumnRef(i)
	}
	return x.Row(header)
}

// Row writes one row of inline strings, at most as many as the header has. xml.EscapeText escapes <, &, "
// and line breaks and replaces characters XML does not allow, such as
// U+0001, with U+FFFD.
func (x *Writer) Row(cells []string) error {
	x.rows++
	n := strconv.Itoa(x.rows)
	style := ""
	if x.TextColumns {
		style = ` s="1"`
	}
	if _, err := io.WriteString(x.sheet, `<row r="`+n+`">`); err != nil {
		return err
	}
	for i, v := range cells {
		if _, err := io.WriteString(x.sheet, `<c r="`+x.refs[i]+n+`"`+style+` t="inlineStr"><is><t xml:space="preserve">`); err != nil {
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

// End closes the sheet and the file, not the writer below.
func (x *Writer) End() error {
	if _, err := io.WriteString(x.sheet, `</sheetData></worksheet>`); err != nil {
		return err
	}
	return x.zw.Close()
}

// ColumnRef is the letter of the column with index i: A … Z, AA, AB, …
func ColumnRef(i int) string {
	var b []byte
	for i++; i > 0; i = (i - 1) / 26 {
		b = append([]byte{byte('A' + (i-1)%26)}, b...)
	}
	return string(b)
}
