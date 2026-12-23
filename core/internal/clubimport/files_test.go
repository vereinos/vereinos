package clubimport

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// The files here are only as complete as vostable needs them; its own
// tests cover the formats.

func zipFile(t testing.TB, parts ...[2]string) string {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, p := range parts {
		w, err := zw.Create(p[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(p[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

var escape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace

// sheet is a named sheet of rows: the inside of sheetData in XLSX, of
// table:table in ODS.
type sheet struct{ name, rows string }

// xlsxFile is a workbook of sheets; cell style 1 is a date.
func xlsxFile(t testing.TB, sheets ...sheet) string {
	t.Helper()
	const (
		main = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
		typ  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
	)
	var names, rels strings.Builder
	parts := [][2]string{{"xl/styles.xml", `<styleSheet ` + main + `><cellXfs count="2"><xf numFmtId="0"/><xf numFmtId="14"/></cellXfs></styleSheet>`}}
	for i, s := range sheets {
		fmt.Fprintf(&names, `<sheet name="%s" sheetId="%d" r:id="r%d"/>`, s.name, i+1, i+1)
		fmt.Fprintf(&rels, `<Relationship Id="r%d" Type="%sworksheet" Target="worksheets/sheet%d.xml"/>`, i+1, typ, i+1)
		parts = append(parts, [2]string{fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1), `<worksheet ` + main + `><sheetData>` + s.rows + `</sheetData></worksheet>`})
	}
	return zipFile(t, append(parts,
		[2]string{"xl/workbook.xml", `<workbook ` + main + `><sheets>` + names.String() + `</sheets></workbook>`},
		[2]string{"xl/_rels/workbook.xml.rels", `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="s" Type="` + typ + `styles" Target="styles.xml"/>` + rels.String() + `</Relationships>`})...)
}

// num is a number cell of xlsxRow, as Excel stores 01067 typed into it.
type num string

// xlsxRow is a row of cells: a num is a number cell, the rest text.
func xlsxRow(cells ...any) string {
	var b strings.Builder
	b.WriteString("<row>")
	for _, c := range cells {
		if n, ok := c.(num); ok {
			b.WriteString("<c><v>" + string(n) + "</v></c>")
			continue
		}
		b.WriteString(`<c t="inlineStr"><is><t>` + escape(fmt.Sprint(c)) + `</t></is></c>`)
	}
	return b.String() + "</row>"
}

// odsFile is a spreadsheet of sheets.
func odsFile(t testing.TB, sheets ...sheet) string {
	t.Helper()
	var b strings.Builder
	for _, s := range sheets {
		b.WriteString(`<table:table table:name="` + s.name + `">` + s.rows + `</table:table>`)
	}
	return zipFile(t, [2]string{"mimetype", "application/vnd.oasis.opendocument.spreadsheet"},
		[2]string{"content.xml", `<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:calcext="urn:org:documentfoundation:names:experimental:calc:xmlns:calcext:1.0"><office:body><office:spreadsheet>` +
			b.String() + `</office:spreadsheet></office:body></office:document-content>`})
}

// odsRow is a row of cells, each a num or text.
func odsRow(cells ...any) string {
	var b strings.Builder
	for _, c := range cells {
		if n, ok := c.(num); ok {
			b.WriteString(`<table:table-cell office:value-type="float" office:value="` + string(n) + `"/>`)
			continue
		}
		b.WriteString(odsStr(fmt.Sprint(c)))
	}
	return `<table:table-row>` + b.String() + `</table:table-row>`
}

func odsStr(s string) string {
	return `<table:table-cell office:value-type="string"><text:p>` + escape(s) + `</text:p></table:table-cell>`
}
