package clubimport

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

const odsNS = `xmlns:office="` + nsOffice + `" xmlns:table="` + nsTable + `" xmlns:text="` + nsText + `" xmlns:calcext="` + nsCalcExt + `"`

// odsDoc holds the parts of a test ODS file; empty parts are left out.
type odsDoc struct {
	mimetype, manifest, content string
	extra                       []part
}

const testManifest = `<manifest:manifest xmlns:manifest="` + nsManifest + `"><manifest:file-entry manifest:full-path="/" manifest:media-type="` + odsMediaType + `"/>` +
	`<manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/></manifest:manifest>`

// odsOf is a spreadsheet of the tables given (see odsTable).
func odsOf(tables ...string) odsDoc {
	return odsDoc{
		mimetype: odsMediaType,
		manifest: testManifest,
		content: `<?xml version="1.0" encoding="UTF-8"?><office:document-content ` + odsNS + `><office:body><office:spreadsheet>` +
			strings.Join(tables, "") + `</office:spreadsheet></office:body></office:document-content>`,
	}
}

func (d odsDoc) bytes(t testing.TB) []byte {
	t.Helper()
	var parts []part
	for _, p := range []part{{odsMimetypePart, d.mimetype}, {odsContentPart, d.content}, {odsManifestPart, d.manifest}} {
		if p.body != "" {
			parts = append(parts, p)
		}
	}
	return zipOf(t, append(parts, d.extra...)...)
}

func odsTable(name string, rows ...string) string {
	return `<table:table table:name="` + name + `">` + strings.Join(rows, "") + `</table:table>`
}

func odsRow(cells ...string) string {
	return `<table:table-row>` + strings.Join(cells, "") + `</table:table-row>`
}

// odsStr is a text cell.
func odsStr(s string) string {
	return `<table:table-cell office:value-type="string" calcext:value-type="string"><text:p>` + s + `</text:p></table:table-cell>`
}

func TestReadODS(t *testing.T) {
	head := odsRow(odsStr("Wert"))
	one := func(cells ...string) odsDoc { return odsOf(odsTable("Mitglieder", head, odsRow(cells...))) }
	cell := func(attrs, body string) string {
		return `<table:table-cell ` + attrs + `>` + body + `</table:table-cell>`
	}

	tests := []struct {
		name   string
		doc    odsDoc
		header []string
		rows   string
	}{
		{"text", one(odsStr("Jürgen")), []string{"Wert"}, "[{2 [Jürgen]}]"},
		{"shortest form", one(cell(`office:value-type="float" office:value="1.0"`, `<text:p>1,0</text:p>`), cell(`office:value-type="float" office:value="1E+21"`, ""),
			cell(`office:value-type="float" office:value="-0.25"`, `<text:p>-0,25</text:p>`)), []string{"Wert"}, "[{2 [1 1000000000000000000000 -0.25]}]"},
		{"percentage and currency", one(cell(`office:value-type="percentage" office:value="0.5"`, `<text:p>50 %</text:p>`),
			cell(`office:value-type="currency" office:currency="EUR" office:value="12.5"`, `<text:p>12,50 €</text:p>`)), []string{"Wert"}, "[{2 [0.5 12.5]}]"},
		{"date and date with time", one(cell(`office:value-type="date" office:date-value="2024-02-29"`, `<text:p>29.02.24</text:p>`),
			cell(`office:value-type="date" office:date-value="2025-01-01T13:45:00"`, `<text:p>01.01.25 13:45</text:p>`)), []string{"Wert"}, "[{2 [2024-02-29 2025-01-01]}]"},
		{"truth values", one(cell(`office:value-type="boolean" office:boolean-value="true"`, `<text:p>WAHR</text:p>`),
			cell(`office:value-type="boolean" office:boolean-value="false"`, `<text:p>FALSCH</text:p>`)), []string{"Wert"}, "[{2 [TRUE FALSE]}]"},
		{"time stays text", one(cell(`office:value-type="time" office:time-value="PT13H45M00S"`, `<text:p>13:45</text:p>`)), []string{"Wert"}, "[{2 [13:45]}]"},
		{"formula with value", one(cell(`table:formula="of:=1+1" office:value-type="float" office:value="2"`, `<text:p>2</text:p>`)), []string{"Wert"}, "[{2 [2]}]"},
		{"error cell is empty", one(cell(`table:formula="of:=1/0" office:value-type="string" office:string-value="" calcext:value-type="error"`, `<text:p>#DIV/0!</text:p>`), odsStr("x")),
			[]string{"Wert"}, "[{2 [ x]}]"},
		{"string value before the text", one(cell(`office:value-type="string" office:string-value="echt"`, `<text:p>angezeigt</text:p>`)), []string{"Wert"}, "[{2 [echt]}]"},
		{"paragraphs", one(cell(`office:value-type="string"`, `<text:p>Zeile 1</text:p><text:p>Zeile 2</text:p>`)), []string{"Wert"}, "[{2 [Zeile 1\nZeile 2]}]"},
		{"white space", one(cell(`office:value-type="string"`, "<text:p>  a  \n b<text:s text:c=\"2\"/>c<text:tab/>d<text:line-break/>e<text:s/> </text:p>")), []string{"Wert"}, "[{2 [a b  c\td\ne ]}]"},
		{"spans and links", one(cell(`office:value-type="string"`, `<text:p>Mül<text:span text:style-name="T1">ler</text:span> <text:a>Link</text:a></text:p>`)), []string{"Wert"}, "[{2 [Müller Link]}]"},
		{"comment and note left out", one(cell(`office:value-type="string"`, `<office:annotation><text:p>Notiz</text:p></office:annotation><text:p>Wert<text:note><text:note-body><text:p>Fuß</text:p></text:note-body></text:note></text:p>`)),
			[]string{"Wert"}, "[{2 [Wert]}]"},
		{"covered cell", one(cell(`table:number-columns-spanned="2" office:value-type="string"`, `<text:p>a</text:p>`), `<table:covered-table-cell/>`, odsStr("c")), []string{"Wert"}, "[{2 [a  c]}]"},
		{"repeated cell", one(cell(`table:number-columns-repeated="3" office:value-type="string"`, `<text:p>x</text:p>`)), []string{"Wert"}, "[{2 [x x x]}]"},
		{"repeated empty cells", one(`<table:table-cell table:number-columns-repeated="2"/>`, odsStr("c")), []string{"Wert"}, "[{2 [  c]}]"},
		{"repeated row", odsOf(odsTable("M", head, `<table:table-row table:number-rows-repeated="2">`+odsStr("a")+`</table:table-row>`)), []string{"Wert"}, "[{2 [a]} {3 [a]}]"},
		{"empty rows keep the numbers", odsOf(odsTable("M", `<table:table-row table:number-rows-repeated="2"><table:table-cell/></table:table-row>`, head,
			`<table:table-row table:number-rows-repeated="3"><table:table-cell table:number-columns-repeated="1024"/></table:table-row>`, odsRow(odsStr("a")))),
			[]string{"Wert"}, "[{7 [a]}]"},
		{"empty rest of the sheet", odsOf(odsTable("M", head, odsRow(odsStr("a"), `<table:table-cell table:number-columns-repeated="16000"/>`),
			`<table:table-row table:number-rows-repeated="1048570"><table:table-cell table:number-columns-repeated="1024"/></table:table-row>`)),
			[]string{"Wert"}, "[{2 [a]}]"},
		{"header rows, row groups, columns and forms", odsOf(odsTable("M", `<office:forms/><table:table-column table:number-columns-repeated="1024"/>`,
			`<table:table-header-rows>`+head+`</table:table-header-rows><table:table-row-group><table:table-rows>`+odsRow(odsStr("a"))+`</table:table-rows></table:table-row-group>`)),
			[]string{"Wert"}, "[{2 [a]}]"},
		{"header only", odsOf(odsTable("M", head)), []string{"Wert"}, "[]"},
		{"without manifest", func() odsDoc { d := one(odsStr("a")); d.manifest = ""; return d }(), []string{"Wert"}, "[{2 [a]}]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tab, err := ReadFile(tt.doc.bytes(t), ';', 0)
			if err != nil {
				t.Fatal(err)
			}
			if tab.Format != FormatODS || tab.Sep != 0 || fmt.Sprintf("%q", tab.Header) != fmt.Sprintf("%q", tt.header) {
				t.Fatalf("format %s sep %q header %q, want ods 0 %q", tab.Format, tab.Sep, tab.Header, tt.header)
			}
			rows := tab.Rows
			if rows == nil {
				rows = []Row{}
			}
			if got := fmt.Sprint(rows); got != tt.rows {
				t.Fatalf("rows = %q, want %q", got, tt.rows)
			}
		})
	}
}

func TestReadODSRefuses(t *testing.T) {
	head := odsRow(odsStr("Name"))
	sheet := func(rows ...string) odsDoc { return odsOf(odsTable("M", append([]string{head}, rows...)...)) }
	with := func(f func(*odsDoc)) []byte {
		d := sheet(odsRow(odsStr("a")))
		f(&d)
		return d.bytes(t)
	}
	nested := func(depth int) []byte {
		// document-content, body, spreadsheet, table, row, cell, p: 7 levels.
		return odsOf(odsTable("M", odsRow(`<table:table-cell><text:p>`+strings.Repeat("<text:span>", depth-7)+"Name"+strings.Repeat("</text:span>", depth-7)+`</text:p></table:table-cell>`))).bytes(t)
	}
	long := strings.Repeat("a", MaxXLSXCell)
	rows := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = odsRow(odsStr(fmt.Sprint(i)))
		}
		return out
	}
	tables := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = odsTable(fmt.Sprint(i), head)
		}
		return out
	}

	tests := []struct {
		name string
		data []byte
		code string
		line int
	}{
		{"DOCTYPE with entity", with(func(d *odsDoc) {
			d.content = `<?xml version="1.0"?><!DOCTYPE x [<!ENTITY e "Bombe">]>` + strings.TrimPrefix(d.content, `<?xml version="1.0" encoding="UTF-8"?>`)
		}), CodeInvalidODS, 0},
		{"nesting too deep", nested(MaxXMLDepth + 1), CodeInvalidODS, 0},
		{"encrypted", with(func(d *odsDoc) {
			d.manifest = strings.Replace(d.manifest, `media-type="text/xml"/>`, `media-type="text/xml"><manifest:encryption-data manifest:checksum-type="SHA1/1K" manifest:checksum="x"/></manifest:file-entry>`, 1)
			d.content = "\x8b\x12 verschlüsselt"
		}), CodeInvalidODS, 0},
		{"encrypted with readable content", with(func(d *odsDoc) {
			d.manifest = strings.Replace(d.manifest, `media-type="text/xml"/>`, `media-type="text/xml"><manifest:encryption-data/></manifest:file-entry>`, 1)
		}), CodeInvalidODS, 0},
		{"no content.xml", with(func(d *odsDoc) { d.content = "" }), CodeInvalidODS, 0},
		{"broken XML", with(func(d *odsDoc) { d.content = strings.Replace(d.content, "</table:table-row>", "", 1) }), CodeInvalidODS, 0},
		{"no table", odsOf().bytes(t), CodeInvalidODS, 0},
		{"repetition zero", sheet(`<table:table-row table:number-rows-repeated="0"><table:table-cell/></table:table-row>`).bytes(t), CodeInvalidODS, 0},
		{"repetition no number", sheet(odsRow(`<table:table-cell table:number-columns-repeated="-1"/>`)).bytes(t), CodeInvalidODS, 0},
		{"repetition too large", sheet(odsRow(`<table:table-cell table:number-columns-repeated="99999999999"/>`)).bytes(t), CodeInvalidODS, 0},
		{"number without value", sheet(odsRow(`<table:table-cell office:value-type="float"><text:p>1</text:p></table:table-cell>`)).bytes(t), CodeInvalidODS, 0},
		{"date without date", sheet(odsRow(`<table:table-cell office:value-type="date" office:date-value="gestern"/>`)).bytes(t), CodeInvalidODS, 0},
		{"wrong media type is XLSX", with(func(d *odsDoc) { d.mimetype = "application/vnd.oasis.opendocument.text" }), CodeInvalidXLSX, 0},
		{"media type not first is XLSX", with(func(d *odsDoc) { d.extra = []part{{odsMimetypePart, d.mimetype}}; d.mimetype = "" }), CodeInvalidXLSX, 0},
		{"part over the limit", with(func(d *odsDoc) {
			d.content = strings.Replace(d.content, "<office:body>", "<office:body>"+strings.Repeat(" ", MaxXLSXPart), 1)
		}), CodeODSTooLarge, 0},
		{"repeated cell beyond the columns", sheet(odsRow(`<table:table-cell table:number-columns-repeated="51" office:value-type="string"><text:p>x</text:p></table:table-cell>`)).bytes(t), CodeODSTooLarge, 0},
		{"repeated row beyond the rows", sheet(`<table:table-row table:number-rows-repeated="5001">` + odsStr("x") + `</table:table-row>`).bytes(t), CodeODSTooLarge, 0},
		{"repeated cells over 2 MiB", sheet(`<table:table-row table:number-rows-repeated="2"><table:table-cell table:number-columns-repeated="40" office:value-type="string"><text:p>` + long + `</text:p></table:table-cell></table:table-row>`).bytes(t), CodeODSTooLarge, 0},
		{"one cell over the limit", sheet(odsRow(odsStr(long + "a"))).bytes(t), CodeODSTooLarge, 0},
		{"spaces over the limit", sheet(odsRow(odsStr(`<text:s text:c="40000"/>`))).bytes(t), CodeODSTooLarge, 0},
		{"rows beyond the sheet", sheet(`<table:table-row table:number-rows-repeated="16777216"><table:table-cell/></table:table-row>`).bytes(t), CodeODSTooLarge, 0},
		{"too many sheets", odsOf(tables(MaxSheets + 1)...).bytes(t), CodeODSTooLarge, 0},
		{"empty sheet", odsOf(odsTable("M", `<table:table-row table:number-rows-repeated="1048576"><table:table-cell/></table:table-row>`)).bytes(t), CodeEmptyFile, 0},
		{"too many rows", sheet(rows(MaxRows + 1)...).bytes(t), CodeTooManyRows, 0},
		{"too many columns", sheet(odsRow(`<table:table-cell table:number-columns-repeated="50"/>`, odsStr("x"))).bytes(t), CodeTooManyColumns, 2},
		{"header twice", odsOf(odsTable("M", odsRow(odsStr("Name"), odsStr("Name ")))).bytes(t), CodeDuplicateHeader, 1},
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
	if _, err := ReadODS(nested(MaxXMLDepth)); err != nil {
		t.Fatalf("depth %d refused: %v", MaxXMLDepth, err)
	}
	if _, err := ReadODS(sheet(rows(MaxRows)...).bytes(t)); err != nil {
		t.Fatalf("%d rows refused: %v", MaxRows, err)
	}
	if _, err := ReadODS(odsOf(tables(MaxSheets)...).bytes(t)); err != nil {
		t.Fatalf("%d sheets refused: %v", MaxSheets, err)
	}
	atLimit := sheet(`<table:table-row table:number-rows-repeated="` + fmt.Sprint(MaxXLSXCells/MaxXLSXCell-1) + `">` + odsStr(long) + `</table:table-row>`)
	if _, err := ReadODS(atLimit.bytes(t)); err != nil {
		t.Fatalf("cells at the limit refused: %v", err)
	}
}

// LibreOffice fills a sheet up to its last row and column with empty
// repetitions; reading them costs nothing (acceptance 3).
func TestReadODSEmptyRepetitionsAreCheap(t *testing.T) {
	doc := odsOf(odsTable("M", odsRow(odsStr("Name"), `<table:table-cell table:number-columns-repeated="1024"/>`),
		odsRow(odsStr("Erika"), `<table:table-cell table:number-columns-repeated="1024"/>`),
		`<table:table-row table:number-rows-repeated="1048000"><table:table-cell table:number-columns-repeated="1024"/></table:table-row>`))
	data := doc.bytes(t)
	start := time.Now()
	tab, err := ReadODS(data)
	if err != nil || len(tab.Rows) != 1 {
		t.Fatalf("%+v %v", tab, err)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("took %v", d)
	}
}

// The limit counts what is read and stops one byte after it.
func TestReadODSReadsNoMoreThanTheLimit(t *testing.T) {
	d := odsOf(odsTable("M", strings.Repeat(" ", 3*MaxXLSXPart)))
	_, n, err := readODS(d.bytes(t), 0)
	var ferr *FileError
	if !errors.As(err, &ferr) || ferr.Code != CodeODSTooLarge {
		t.Fatalf("err = %v", err)
	}
	if before := int64(len(d.mimetype) + len(d.manifest)); n > before+MaxXLSXPart+1 {
		t.Fatalf("read %d bytes, want at most %d", n, before+MaxXLSXPart+1)
	}
}

// The XLSX file of testdata saved again as ODS by LibreOffice (soffice
// --convert-to ods) reads the same: dates are date cells there, the rest
// of the sheet is empty repetitions (acceptance 2).
func TestReadODSLibreOffice(t *testing.T) {
	data, err := os.ReadFile("testdata/mitglieder-libreoffice.ods")
	if err != nil {
		t.Fatal(err)
	}
	tab, err := ReadFile(data, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if tab.Format != FormatODS || fmt.Sprint(tab.Sheets) != "[mitglieder-libreoffice]" {
		t.Fatalf("format %s sheets %q", tab.Format, tab.Sheets)
	}
	if got, want := fmt.Sprintf("%q", tab.Header), fmt.Sprintf("%q", libreOfficeHeader); got != want {
		t.Fatalf("header = %s, want %s", got, want)
	}
	if got, want := fmt.Sprintf("%+v", tab.Rows), fmt.Sprintf("%+v", libreOfficeRows); got != want {
		t.Fatalf("rows = %s\nwant %s", got, want)
	}
}

// threeSheets is a workbook with the sheets Aktive, a chart sheet,
// Ausgetreten and a third with a name of control characters and more than
// MaxHeader characters.
func threeSheets() book {
	sheetXML := func(rows string) string {
		return `<worksheet ` + nsMain + `><sheetData>` + rows + `</sheetData></worksheet>`
	}
	inline := func(r int, v string) string {
		return fmt.Sprintf(`<row r="%d"><c t="inlineStr"><is><t>%s</t></is></c></row>`, r, v)
	}
	b := sheetBook(inline(1, "Name") + inline(2, "Erika"))
	b.workbook = `<workbook ` + nsMain + `><sheets><sheet name="Aktive" sheetId="1" r:id="rId1"/><sheet name="Diagramm" sheetId="4" r:id="rId7"/>` +
		`<sheet name="Ausgetreten" sheetId="2" r:id="rId5"/><sheet name="&#9;Blatt&#x202e;` + strings.Repeat("x", MaxHeader) + `" sheetId="3" r:id="rId6"/></sheets></workbook>`
	b.rels = strings.Replace(b.rels, `</Relationships>`, `<Relationship Id="rId5" Type="`+relWS+`" Target="worksheets/sheet2.xml"/>`+
		`<Relationship Id="rId6" Type="`+relWS+`" Target="/xl/worksheets/sheet3.xml"/>`+
		`<Relationship Id="rId7" Type="`+relTypePrefix+`chartsheet" Target="chartsheets/sheet1.xml"/></Relationships>`, 1)
	b.extra = []part{
		{"xl/worksheets/sheet2.xml", sheetXML(inline(1, "Nachname") + inline(3, "Muster"))},
		{"xl/worksheets/sheet3.xml", sheetXML(inline(2, "Ort") + inline(4, "Görlitz") + inline(5, "Zwönitz"))},
		{"xl/chartsheets/sheet1.xml", `<chartsheet ` + nsMain + `/>`},
	}
	return b
}

// threeTables is threeSheets as ODS.
func threeTables() odsDoc {
	return odsOf(odsTable("Aktive", odsRow(odsStr("Name")), odsRow(odsStr("Erika"))),
		odsTable("Ausgetreten", odsRow(odsStr("Nachname")), `<table:table-row/>`, odsRow(odsStr("Muster"))),
		odsTable("&#9;Blatt&#x202e;"+strings.Repeat("x", MaxHeader), `<table:table-row/>`, odsRow(odsStr("Ort")), `<table:table-row/>`, odsRow(odsStr("Görlitz")), odsRow(odsStr("Zwönitz"))))
}

// Every sheet can be chosen; only the chosen one is read, the names of all
// come along (acceptance 1).
func TestReadFileSheet(t *testing.T) {
	names := fmt.Sprintf("%q", []string{"Aktive", "Ausgetreten", "Blatt" + strings.Repeat("x", MaxHeader-5)})
	for _, f := range []struct {
		format string
		data   []byte
	}{{FormatXLSX, threeSheets().bytes(t)}, {FormatODS, threeTables().bytes(t)}} {
		t.Run(f.format, func(t *testing.T) {
			for i, want := range []string{"[Name] [{2 [Erika]}]", "[Nachname] [{3 [Muster]}]", "[Ort] [{4 [Görlitz]} {5 [Zwönitz]}]"} {
				tab, err := ReadFile(f.data, 0, i)
				if err != nil {
					t.Fatalf("sheet %d: %v", i, err)
				}
				if tab.Format != f.format || tab.Sheet != i || fmt.Sprintf("%q", tab.Sheets) != names {
					t.Fatalf("sheet %d: format %s sheet %d sheets %q", i, tab.Format, tab.Sheet, tab.Sheets)
				}
				if got := fmt.Sprint(tab.Header, " ", tab.Rows); got != want {
					t.Fatalf("sheet %d: %s, want %s", i, got, want)
				}
			}
			for sheet, code := range map[int]string{3: CodeUnknown, 64: CodeUnknown, -1: CodeInvalid} {
				var serr *SheetError
				if _, err := ReadFile(f.data, 0, sheet); !errors.As(err, &serr) || serr.Code != code {
					t.Fatalf("sheet %d: %v, want %s", sheet, err, code)
				}
			}
		})
	}
	tab, err := ReadFile([]byte("Name\nErika\n"), 0, 0)
	if err != nil || tab.Format != FormatCSV || len(tab.Sheets) != 0 || tab.Sheet != 0 {
		t.Fatalf("csv: %+v %v", tab, err)
	}
	var serr *SheetError
	if _, err := ReadFile([]byte("Name\nErika\n"), 0, 1); !errors.As(err, &serr) || serr.Code != CodeUnknown {
		t.Fatalf("csv sheet 1: %v", err)
	}

	// A sheet that is not read may be broken; one that is read may not.
	b := threeSheets()
	b.extra[0].body = "<kaputt"
	if _, err := ReadFile(b.bytes(t), 0, 0); err != nil {
		t.Fatalf("broken other sheet: %v", err)
	}
	var ferr *FileError
	if _, err := ReadFile(b.bytes(t), 0, 1); !errors.As(err, &ferr) || ferr.Code != CodeInvalidXLSX {
		t.Fatalf("broken sheet: %v", err)
	}
	// Only chart sheets: no worksheet.
	b = sheetBook(`<row r="1"><c t="inlineStr"><is><t>a</t></is></c></row>`)
	b.rels = strings.Replace(b.rels, relWS, relTypePrefix+"chartsheet", 1)
	if _, err := ReadFile(b.bytes(t), 0, 0); !errors.As(err, &ferr) || ferr.Code != CodeInvalidXLSX {
		t.Fatalf("chart sheet only: %v", err)
	}
	// Too many sheets.
	b = sheetBook(`<row r="1"><c t="inlineStr"><is><t>a</t></is></c></row>`)
	b.workbook = `<workbook ` + nsMain + `><sheets>` + strings.Repeat(`<sheet name="M" sheetId="1" r:id="rId1"/>`, MaxSheets+1) + `</sheets></workbook>`
	if _, err := ReadFile(b.bytes(t), 0, 0); !errors.As(err, &ferr) || ferr.Code != CodeXLSXTooLarge {
		t.Fatalf("too many sheets: %v", err)
	}
}

func FuzzReadODS(f *testing.F) {
	f.Add(odsOf(odsTable("M", odsRow(odsStr("Vorname"), `<table:table-cell office:value-type="date" office:date-value="2025-01-01"/>`),
		`<table:table-row table:number-rows-repeated="2">`+odsStr("a<text:s/>b")+`<table:table-cell table:number-columns-repeated="3"/></table:table-row>`)).bytes(f), uint8(0))
	f.Add(threeTables().bytes(f), uint8(1))
	f.Add(threeTables().bytes(f), uint8(3))
	if data, err := os.ReadFile("testdata/mitglieder-libreoffice.ods"); err == nil {
		f.Add(data, uint8(0))
	}
	f.Fuzz(func(t *testing.T, data []byte, sheet uint8) {
		// Up to MaxSheets+1, so unknown indices are fuzzed as well.
		index := int(sheet) % (MaxSheets + 2)
		tab, n, err := readODS(data, index)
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
			t.Fatalf("table over the limits: %d columns, %d rows, %d sheets", len(tab.Header), len(tab.Rows), len(tab.Sheets))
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
