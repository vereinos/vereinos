package vostable

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	nsMain = `xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	nsRels = `xmlns="http://schemas.openxmlformats.org/package/2006/relationships"`
	relWS  = relTypePrefix + "worksheet"
)

// part is one entry of a test archive.
type part struct{ name, body string }

// zipOf packs the parts in their order.
func zipOf(t testing.TB, parts ...part) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, p := range parts {
		w, err := zw.Create(p.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(p.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// book holds the parts of a test workbook; empty parts are left out.
type book struct {
	workbook, rels, styles, shared, sheet string
	extra                                 []part
}

// sheetBook is a workbook with one sheet of the rows given (the inside of
// sheetData), with shared strings and styles if given.
func sheetBook(rows string) book {
	return book{
		workbook: `<workbook ` + nsMain + `><sheets><sheet name="Mitglieder" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		rels: `<Relationships ` + nsRels + `>` +
			`<Relationship Id="rId1" Type="` + relWS + `" Target="worksheets/sheet1.xml"/>` +
			`<Relationship Id="rId2" Type="` + relTypePrefix + `styles" Target="styles.xml"/>` +
			`<Relationship Id="rId3" Type="` + relTypePrefix + `sharedStrings" Target="sharedStrings.xml"/>` +
			`</Relationships>`,
		sheet: `<?xml version="1.0" encoding="UTF-8"?><worksheet ` + nsMain + `><sheetData>` + rows + `</sheetData></worksheet>`,
	}
}

func (b book) bytes(t testing.TB) []byte {
	t.Helper()
	parts := []part{{"[Content_Types].xml", `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`}}
	for _, p := range []part{
		{workbookPart, b.workbook}, {workbookRelsPart, b.rels}, {"xl/styles.xml", b.styles},
		{"xl/sharedStrings.xml", b.shared}, {"xl/worksheets/sheet1.xml", b.sheet},
	} {
		if p.body != "" {
			parts = append(parts, p)
		}
	}
	return zipOf(t, append(parts, b.extra...)...)
}

// styles with cell style 0 general, 1 date (14), 2 "0.00", 3 own date
// format, 4 own format without a date, 5 a time in brackets only.
const testStyles = `<styleSheet ` + nsMain + `><numFmts count="3">` +
	`<numFmt numFmtId="164" formatCode="dd\.mm\.yyyy"/>` +
	`<numFmt numFmtId="165" formatCode="&quot;Tag &quot;0;[Red]\-0"/>` +
	`<numFmt numFmtId="166" formatCode="[h]&quot; h&quot;"/>` +
	`</numFmts>` +
	`<cellStyleXfs count="1"><xf numFmtId="14"/></cellStyleXfs>` +
	`<cellXfs count="6"><xf numFmtId="0"/><xf numFmtId="14" applyNumberFormat="1"/><xf numFmtId="2"/><xf numFmtId="164"/><xf numFmtId="165"/><xf numFmtId="166"/></cellXfs>` +
	`</styleSheet>`

func TestReadXLSX(t *testing.T) {
	head := `<row r="1"><c r="A1" t="inlineStr"><is><t>Wert</t></is></c></row>`
	one := func(c string) book {
		b := sheetBook(head + `<row r="2">` + c + `</row>`)
		b.styles = testStyles
		return b
	}
	withShared := sheetBook(`<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c></row>` +
		`<row r="2"><c r="A2" t="s"><v>2</v></c><c r="B2" t="s"><v>3</v></c></row>`)
	withShared.shared = `<sst ` + nsMain + ` count="4" uniqueCount="4">` +
		`<si><t>Vorname</t></si><si><t xml:space="preserve"> Nachname </t></si>` +
		`<si><r><t>Er</t></r><r><rPr><b/></rPr><t>ika</t></r></si>` +
		`<si><t>Müller</t><rPh sb="0" eb="1"><t>ミュラー</t></rPh></si></sst>`
	date1904 := one(`<c r="A2" s="1"><v>44196</v></c>`)
	date1904.workbook = `<workbook ` + nsMain + `><workbookPr date1904="1"/><sheets><sheet name="M" sheetId="1" r:id="rId1"/></sheets></workbook>`
	noStyles := one(`<c r="A2" s="1"><v>45658</v></c>`)
	noStyles.styles = ""
	secondSheet := one(`<c r="A2" t="inlineStr"><is><t>erstes Blatt</t></is></c>`)
	secondSheet.workbook = `<workbook ` + nsMain + `><sheets><sheet name="Eins" sheetId="2" r:id="rId9"/><sheet name="Zwei" sheetId="1" r:id="rId1"/></sheets></workbook>`
	secondSheet.rels = strings.Replace(secondSheet.rels, `<Relationship Id="rId1"`, `<Relationship Id="rId9" Type="`+relWS+`" Target="/xl/worksheets/first.xml"/><Relationship Id="rId1"`, 1)
	secondSheet.extra = []part{{"xl/worksheets/first.xml", secondSheet.sheet}}
	secondSheet.sheet = strings.Replace(secondSheet.sheet, "erstes Blatt", "zweites Blatt", 1)
	external := one(`<c r="A2" t="inlineStr"><is><t>x</t></is></c>`)
	external.rels = strings.Replace(external.rels, `<Relationship Id="rId3"`, `<Relationship Id="rId4" Type="`+relTypePrefix+`sharedStrings" Target="https://example.org/s.xml" TargetMode="External"/><Relationship Id="rId3"`, 1)

	tests := []struct {
		name   string
		book   book
		header []string
		rows   string
	}{
		{"shared strings with rich text and phonetics", withShared, []string{"Vorname", "Nachname"}, "[{2 [Erika Müller]}]"},
		{"inline string with runs", one(`<c r="A2" t="inlineStr"><is><r><t>Jür</t></r><r><t>gen</t></r></is></c>`), []string{"Wert"}, "[{2 [Jürgen]}]"},
		{"integer", one(`<c r="A2"><v>42</v></c>`), []string{"Wert"}, "[{2 [42]}]"},
		{"decimal", one(`<c r="A2" t="n"><v>3.5</v></c>`), []string{"Wert"}, "[{2 [3.5]}]"},
		{"shortest form", one(`<c r="A2"><v>1.0</v></c><c r="B2"><v>1E+21</v></c><c r="C2"><v>-0.25</v></c>`), []string{"Wert"}, "[{2 [1 1000000000000000000000 -0.25]}]"},
		{"date with built-in format", one(`<c r="A2" s="1"><v>45658</v></c>`), []string{"Wert"}, "[{2 [2025-01-01]}]"},
		{"time of a date is cut", one(`<c r="A2" s="1"><v>45658.99</v></c>`), []string{"Wert"}, "[{2 [2025-01-01]}]"},
		{"date1904", date1904, []string{"Wert"}, "[{2 [2025-01-01]}]"},
		{"own date format", one(`<c r="A2" s="3"><v>43831</v></c>`), []string{"Wert"}, "[{2 [2020-01-01]}]"},
		{"own format without date stays a number", one(`<c r="A2" s="4"><v>43831</v></c><c r="B2" s="5"><v>2</v></c>`), []string{"Wert"}, "[{2 [43831 2]}]"},
		{"number format stays a number", one(`<c r="A2" s="2"><v>45658</v></c>`), []string{"Wert"}, "[{2 [45658]}]"},
		{"without styles numbers stay numbers", noStyles, []string{"Wert"}, "[{2 [45658]}]"},
		{"style beyond the table stays a number", one(`<c r="A2" s="99"><v>45658</v></c>`), []string{"Wert"}, "[{2 [45658]}]"},
		{"sparse cells", one(`<c r="A2" t="inlineStr"><is><t>a</t></is></c><c r="C2" t="inlineStr"><is><t>c</t></is></c>`), []string{"Wert"}, "[{2 [a  c]}]"},
		{"cells without reference follow each other", one(`<c t="inlineStr"><is><t>a</t></is></c><c/><c><v>3</v></c>`), []string{"Wert"}, "[{2 [a  3]}]"},
		{"formula with value", one(`<c r="A2" t="str"><f>A1&amp;"x"</f><v>Wertx</v></c><c r="B2"><f>1+1</f><v>2</v></c><c r="C2"><f>NOW()</f></c>`), []string{"Wert"}, "[{2 [Wertx 2]}]"},
		{"error cell is empty", one(`<c r="A2" t="e"><f>1/0</f><v>#DIV/0!</v></c><c r="B2"><v>1</v></c>`), []string{"Wert"}, "[{2 [ 1]}]"},
		{"truth values", one(`<c r="A2" t="b"><v>1</v></c><c r="B2" t="b"><v>0</v></c>`), []string{"Wert"}, "[{2 [TRUE FALSE]}]"},
		{"ISO date cell", one(`<c r="A2" t="d"><v>2024-02-29T00:00:00</v></c>`), []string{"Wert"}, "[{2 [2024-02-29]}]"},
		{"second sheet is ignored", secondSheet, []string{"Wert"}, "[{2 [erstes Blatt]}]"},
		{"external relationship is not followed", external, []string{"Wert"}, "[{2 [x]}]"},
		{"rows with gaps keep their numbers", sheetBook(`<row r="3"><c r="B3" t="inlineStr"><is><t> Name </t></is></c></row>` +
			`<row r="4"><c r="B4" s="0"/></row><row r="7"><c r="B7" t="inlineStr"><is><t>Erika</t></is></c></row><row><c r="B8"><v>8</v></c></row>`),
			[]string{"", "Name"}, "[{7 [ Erika]} {8 [ 8]}]"},
		{"empty cells beyond the column limit", one(`<c r="A2"><v>1</v></c><c r="AY2" s="1"/><c r="XFD2" t="inlineStr"><is><t></t></is></c>`), []string{"Wert"}, "[{2 [1]}]"},
		{"header only", sheetBook(head), []string{"Wert"}, "[]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tab, err := ReadXLSX(tt.book.bytes(t))
			if err != nil {
				t.Fatal(err)
			}
			if tab.Sep != 0 || fmt.Sprintf("%q", tab.Header) != fmt.Sprintf("%q", tt.header) {
				t.Fatalf("sep %q header %q, want 0 %q", tab.Sep, tab.Header, tt.header)
			}
			rows := plain(tab.Rows)
			if got := fmt.Sprint(rows); got != tt.rows {
				t.Fatalf("rows = %q, want %q", got, tt.rows)
			}
		})
	}
}

func TestIsDateFormat(t *testing.T) {
	for code, want := range map[string]bool{
		"dd.mm.yyyy": true, "DD.MM.YY": true, "mmm yyyy": true, `[$-407]d. mmmm yyyy`: true, "yyyy-mm-dd hh:mm": true,
		"0": false, "0.00": false, `"Tag "0`: false, "[Red]0": false, `#,##0 \d`: false, `0_m`: false, `0*y`: false, "General": false,
	} {
		if got := isDateFormat(code); got != want {
			t.Errorf("isDateFormat(%q) = %v, want %v", code, got, want)
		}
	}
}

func TestParseRef(t *testing.T) {
	tests := []struct {
		ref      string
		col, row int
		ok       bool
	}{
		{"A1", 0, 1, true}, {"C7", 2, 7, true}, {"Z10", 25, 10, true}, {"AA2", 26, 2, true}, {"XFD1048576", 16383, 1048576, true},
		{"", 0, 0, false}, {"1", 0, 0, false}, {"A", 0, 0, false}, {"a1", 0, 0, false}, {"A0", 0, 0, false},
		{"AAAA1", 0, 0, false}, {"A1x", 0, 0, false}, {"A1048577", 0, 0, false},
	}
	for _, tt := range tests {
		col, row, ok := parseRef(tt.ref)
		if ok != tt.ok || (ok && (col != tt.col || row != tt.row)) {
			t.Errorf("parseRef(%q) = %d, %d, %v, want %d, %d, %v", tt.ref, col, row, ok, tt.col, tt.row, tt.ok)
		}
	}
}

func TestReadXLSXRefuses(t *testing.T) {
	big := func(n int) string { return strings.Repeat(" ", n) }
	tooLargePart := sheetBook(big(MaxXLSXPart + 1))
	tooLargeTotal := sheetBook(`<row r="1"><c t="inlineStr"><is><t>a</t></is></c></row>`)
	tooLargeTotal.styles = `<styleSheet ` + nsMain + `>` + big(MaxXLSXPart-100) + `</styleSheet>`
	tooLargeTotal.shared = `<sst ` + nsMain + `>` + big(MaxXLSXPart-100) + `</sst>`
	tooLargeTotal.sheet = strings.Replace(tooLargeTotal.sheet, "<sheetData>", "<sheetData>"+big(1000), 1)
	manyEntries := sheetBook(`<row r="1"><c t="inlineStr"><is><t>a</t></is></c></row>`)
	for i := range MaxXLSXEntries + 1 - 4 {
		manyEntries.extra = append(manyEntries.extra, part{fmt.Sprintf("x/%d", i), ""})
	}
	nested := func(depth int) book {
		b := sheetBook(`<row r="1"><c t="inlineStr"><is><t>a</t></is></c></row>`)
		b.workbook = strings.Replace(b.workbook, "<sheets>", strings.Repeat("<x>", depth-1)+strings.Repeat("</x>", depth-1)+"<sheets>", 1)
		return b
	}
	doctype := sheetBook(`<row r="1"><c t="inlineStr"><is><t>&x;</t></is></c></row>`)
	doctype.sheet = `<?xml version="1.0"?><!DOCTYPE worksheet [<!ENTITY x "Bombe">]>` + strings.TrimPrefix(doctype.sheet, `<?xml version="1.0" encoding="UTF-8"?>`)
	noWorkbook := sheetBook(`<row r="1"><c t="inlineStr"><is><t>a</t></is></c></row>`)
	noWorkbook.workbook = ""
	noSheet := sheetBook("")
	noSheet.sheet = ""
	escaping := sheetBook(`<row r="1"><c t="inlineStr"><is><t>a</t></is></c></row>`)
	escaping.rels = strings.Replace(escaping.rels, "worksheets/sheet1.xml", strings.Repeat("../", 2)+"worksheets/sheet1.xml", 1)
	externalSheet := sheetBook(`<row r="1"><c t="inlineStr"><is><t>a</t></is></c></row>`)
	externalSheet.rels = strings.Replace(externalSheet.rels, `Target="worksheets/sheet1.xml"`, `Target="https://example.org/s.xml" TargetMode="External"`, 1)
	sharedOut := sheetBook(`<row r="1"><c t="s"><v>1</v></c></row>`)
	sharedOut.shared = `<sst ` + nsMain + `><si><t>a</t></si></sst>`
	manyStrings := sheetBook(`<row r="1"><c t="s"><v>0</v></c></row>`)
	manyStrings.shared = `<sst ` + nsMain + `>` + strings.Repeat("<si/>", MaxSharedStrings+1) + `</sst>`
	rows := func(n int) string {
		var b strings.Builder
		b.WriteString(`<row r="1"><c t="inlineStr"><is><t>Name</t></is></c></row>`)
		for i := range n {
			fmt.Fprintf(&b, `<row r="%d"><c><v>%d</v></c></row>`, i+2, i)
		}
		return b.String()
	}

	tests := []struct {
		name string
		data []byte
		code string
		line int
	}{
		{"part over the limit", tooLargePart.bytes(t), CodeXLSXTooLarge, 0},
		{"parts together over the limit", tooLargeTotal.bytes(t), CodeXLSXTooLarge, 0},
		{"too many entries", manyEntries.bytes(t), CodeXLSXTooLarge, 0},
		{"nesting too deep", nested(MaxXMLDepth + 1).bytes(t), CodeXLSXTooLarge, 0},
		{"too many shared strings", manyStrings.bytes(t), CodeXLSXTooLarge, 0},
		{"DOCTYPE with entity", doctype.bytes(t), CodeInvalidXLSX, 0},
		{"no workbook", noWorkbook.bytes(t), CodeInvalidXLSX, 0},
		{"no sheet", noSheet.bytes(t), CodeInvalidXLSX, 0},
		{"sheet outside the archive", escaping.bytes(t), CodeInvalidXLSX, 0},
		{"external sheet", externalSheet.bytes(t), CodeInvalidXLSX, 0},
		{"broken XML", sheetBook(`<row r="1"><c><v>1</c></row>`).bytes(t), CodeInvalidXLSX, 0},
		{"shared string out of range", sharedOut.bytes(t), CodeInvalidXLSX, 0},
		{"no number", sheetBook(`<row r="1"><c><v>abc</v></c></row>`).bytes(t), CodeInvalidXLSX, 0},
		{"unknown cell type", sheetBook(`<row r="1"><c t="x"><v>1</v></c></row>`).bytes(t), CodeInvalidXLSX, 0},
		{"rows out of order", sheetBook(`<row r="2"><c><v>1</v></c></row><row r="1"><c><v>1</v></c></row>`).bytes(t), CodeInvalidXLSX, 0},
		{"cell of another row", sheetBook(`<row r="1"><c r="A2"><v>1</v></c></row>`).bytes(t), CodeInvalidXLSX, 0},
		{"broken zip", zipOf(t, part{"a", "b"})[:30], CodeInvalidXLSX, 0},
		{"no zip after all", []byte("PK\x03\x04Vorname;Nachname\n"), CodeInvalidXLSX, 0},
		{"empty sheet", sheetBook(`<row r="1"><c r="A1" s="1"/></row>`).bytes(t), CodeEmptyFile, 0},
		{"too many rows", sheetBook(rows(MaxRows + 1)).bytes(t), CodeTooManyRows, 0},
		{"too many columns", sheetBook(`<row r="1"><c r="A1"><v>1</v></c></row><row r="3"><c r="AY3"><v>1</v></c></row>`).bytes(t), CodeTooManyColumns, 3},
		{"header twice", sheetBook(`<row r="2"><c t="inlineStr"><is><t>Name</t></is></c><c t="inlineStr"><is><t>Name </t></is></c></row>`).bytes(t), CodeDuplicateHeader, 2},
		{"header too long", sheetBook(`<row r="1"><c t="inlineStr"><is><t>` + strings.Repeat("ä", MaxHeader+1) + `</t></is></c></row>`).bytes(t), CodeHeaderTooLong, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ReadFile(tt.data, ';', 0)
			var ferr *FileError
			if !errors.As(err, &ferr) || ferr.Code != tt.code || ferr.Line != tt.line {
				t.Fatalf("err = %v, want %s in line %d", err, tt.code, tt.line)
			}
		})
	}
	if _, err := ReadXLSX(nested(MaxXMLDepth).bytes(t)); err != nil {
		t.Fatalf("depth %d refused: %v", MaxXMLDepth, err)
	}
	if _, err := ReadXLSX(sheetBook(rows(MaxRows)).bytes(t)); err != nil {
		t.Fatalf("%d rows refused: %v", MaxRows, err)
	}
}

// A small file whose cells all refer to one long shared string must not
// grow into a large table: every reference counts the full length.
func TestReadXLSXSharedStringAmplification(t *testing.T) {
	// refs is a header row and rows of cols cells referring to string 0.
	refs := func(rows, cols int) string {
		var b strings.Builder
		b.WriteString(`<row r="1"><c t="inlineStr"><is><t>Name</t></is></c></row>`)
		for r := range rows {
			fmt.Fprintf(&b, `<row r="%d">`, r+2)
			for range cols {
				b.WriteString(`<c t="s"><v>0</v></c>`)
			}
			b.WriteString(`</row>`)
		}
		return b.String()
	}
	shared := func(s string) string { return `<sst ` + nsMain + `><si><t>` + s + `</t></si></sst>` }

	bomb := sheetBook(refs(100, MaxColumns))
	bomb.shared = shared(strings.Repeat("ä", 7<<20))
	longCell := sheetBook(refs(1, 1))
	longCell.shared = shared(strings.Repeat("a", MaxXLSXCell+1))
	// Cells at the cell limit, 65 of them are over the total.
	many := sheetBook(refs(65, 1))
	many.shared = shared(strings.Repeat("a", MaxXLSXCell))

	for _, tt := range []struct {
		name string
		b    book
	}{
		{"many references to a long string", bomb},
		{"one cell over the limit", longCell},
		{"cells together over the limit", many},
	} {
		t.Run(tt.name, func(t *testing.T) {
			data := tt.b.bytes(t)
			start := time.Now()
			_, err := ReadFile(data, 0, 0)
			var ferr *FileError
			if !errors.As(err, &ferr) || ferr.Code != CodeXLSXTooLarge {
				t.Fatalf("err = %v, want %s", err, CodeXLSXTooLarge)
			}
			if d := time.Since(start); d > 5*time.Second {
				t.Fatalf("took %v", d)
			}
		})
	}

	// At the limits the file is read.
	atLimit := sheetBook(refs(MaxXLSXCells/MaxXLSXCell-1, 1))
	atLimit.shared = shared(strings.Repeat("a", MaxXLSXCell))
	tab, err := ReadXLSX(atLimit.bytes(t))
	if err != nil || len(tab.Rows) != MaxXLSXCells/MaxXLSXCell-1 {
		t.Fatalf("at the limit: %v", err)
	}
}

// The limit counts what is read, not what the zip header says, and stops
// one byte after it.
func TestReadXLSXReadsNoMoreThanTheLimit(t *testing.T) {
	b := sheetBook(strings.Repeat(" ", 3*MaxXLSXPart))
	_, n, err := readXLSX(b.bytes(t), 0)
	var ferr *FileError
	if !errors.As(err, &ferr) || ferr.Code != CodeXLSXTooLarge {
		t.Fatalf("err = %v", err)
	}
	if before := int64(len(b.workbook) + len(b.rels)); n > before+MaxXLSXPart+1 {
		t.Fatalf("read %d bytes, want at most %d", n, before+MaxXLSXPart+1)
	}
}

// Not a zip file: the CSV reader takes it. An .xls or encrypted file is
// refused.
func TestReadFile(t *testing.T) {
	tab, err := ReadFile([]byte("Vorname,Nachname\nErika,Muster\n"), 0, 0)
	if err != nil || tab.Sep != ',' || len(tab.Rows) != 1 {
		t.Fatalf("csv: %+v %v", tab, err)
	}
	tab, err = ReadFile([]byte("P;K\n1;2\n"), ',', 0)
	if err != nil || tab.Sep != ',' || fmt.Sprint(tab.Header) != "[P;K]" {
		t.Fatalf("csv with sep: %+v %v", tab, err)
	}
	b := sheetBook(`<row r="1"><c t="inlineStr"><is><t>a</t></is></c></row>`)
	if tab, err := ReadFile(b.bytes(t), ',', 0); err != nil || tab.Sep != 0 || fmt.Sprint(tab.Header) != "[a]" {
		t.Fatalf("xlsx: %+v %v", tab, err)
	}
	var ferr *FileError
	if _, err := ReadFile(append(slices.Clone(cfbMagic), make([]byte, 512)...), 0, 0); !errors.As(err, &ferr) || ferr.Code != CodeInvalidXLSX {
		t.Fatalf("xls: %v", err)
	}
}

// A file LibreOffice saved from a CSV of invented members (testdata,
// made with soffice --convert-to xlsx): shared strings, dates in the
// German format, numbers, umlauts.
func TestReadXLSXLibreOffice(t *testing.T) {
	data, err := os.ReadFile("testdata/mitglieder-libreoffice.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	tab, err := ReadXLSX(data)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := fmt.Sprintf("%q", tab.Header), fmt.Sprintf("%q", libreOfficeHeader); got != want {
		t.Fatalf("header = %s, want %s", got, want)
	}
	if got, want := fmt.Sprintf("%+v", tab.Rows), fmt.Sprintf("%+v", libreOfficeRows); got != want {
		t.Fatalf("rows = %s\nwant %s", got, want)
	}
}

var (
	libreOfficeHeader = []string{"Mitgliedsnummer", "Vorname", "Nachname", "Eintritt", "Austritt", "Beitrag", "Ort"}
	libreOfficeRows   = []Row{
		{2, []string{"1", "Jürgen", "Müller-Lüdenscheidt", "2019-02-01", "", "12.5", "Görlitz"}, 1<<0 | 1<<5},
		{3, []string{"2", "Änne", "Straßburger", "2020-03-15", "2023-12-31", "24", "Zwönitz"}, 1<<0 | 1<<5},
		{5, []string{"3", "Zoë", "Öztürk", "2021-11-07", "", "0.5", "Ölsnitz"}, 1<<0 | 1<<5},
	}
)

func FuzzReadXLSX(f *testing.F) {
	full := sheetBook(`<row r="1"><c t="s"><v>0</v></c><c r="C1" s="1"><v>45658</v></c></row><row r="2"><c t="inlineStr"><is><t>a</t></is></c></row>`)
	full.styles = testStyles
	full.shared = `<sst ` + nsMain + `><si><r><t>Vor</t></r><r><t>name</t></r></si></sst>`
	f.Add(full.bytes(f), uint8(0))
	f.Add(sheetBook(`<row><c><v>1</v></c></row>`).bytes(f), uint8(1))
	f.Add(threeSheets().bytes(f), uint8(2))
	if data, err := os.ReadFile("testdata/mitglieder-libreoffice.xlsx"); err == nil {
		f.Add(data, uint8(0))
	}
	f.Fuzz(func(t *testing.T, data []byte, sheet uint8) {
		// Up to MaxSheets+1, so unknown indices are fuzzed as well.
		index := int(sheet) % (MaxSheets + 2)
		tab, n, err := readXLSX(data, index)
		if n > MaxXLSXTotal+1 {
			t.Fatalf("read %d bytes", n)
		}
		if err != nil {
			if !errors.As(err, new(*FileError)) && !errors.As(err, new(*SheetError)) {
				t.Fatalf("error without code: %v", err)
			}
			return
		}
		if tab.Sheet != index || index >= len(tab.Sheets) {
			t.Fatalf("read sheet %d of %d, want %d", tab.Sheet, len(tab.Sheets), index)
		}
		if len(tab.Header) > MaxColumns || len(tab.Rows) > MaxRows || len(tab.Sheets) > MaxSheets {
			t.Fatalf("table over the limits: %d columns, %d rows", len(tab.Header), len(tab.Rows))
		}
		size := 0
		for _, c := range tab.Header {
			size += len(c)
		}
		for _, r := range tab.Rows {
			if len(r.Cells) > MaxColumns || r.Line < 2 {
				t.Fatalf("row over the limits: %d cells in line %d", len(r.Cells), r.Line)
			}
			for _, c := range r.Cells {
				if len(c) > MaxXLSXCell {
					t.Fatalf("cell of %d bytes in line %d", len(c), r.Line)
				}
				size += len(c)
			}
		}
		if size > MaxXLSXCells {
			t.Fatalf("cells of %d bytes", size)
		}
	})
}
