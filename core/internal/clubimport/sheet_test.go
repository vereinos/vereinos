package clubimport

import (
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"

	"vereinos.org/vereinos/sdk/vostable"
)

// The preview names format and sheets and reads the sheet asked for; an
// import of another sheet than the preview fails on the digest
// (acceptance 1, 5).
func TestSheetUpload(t *testing.T) {
	e := newEnv(t)
	three := func(file func(testing.TB, ...sheet) string, row func(...any) string) string {
		return file(t, sheet{"Aktive", row("Name") + row("Erika")}, sheet{"Ausgetreten", row("Nachname") + row("Muster")},
			sheet{"Dritte", row("Ort") + row("Görlitz") + row("Zwönitz")})
	}
	for _, f := range []struct {
		format string
		file   string
	}{{vostable.FormatXLSX, three(xlsxFile, xlsxRow)}, {vostable.FormatODS, three(odsFile, odsRow)}} {
		t.Run(f.format, func(t *testing.T) {
			rec := e.post(previewPath, form{file: f.file})
			if rec.Code != 200 {
				t.Fatalf("preview: %d %s", rec.Code, rec.Body)
			}
			body := rec.Body.String()
			want := `"format":"` + f.format + `","sheets":["Aktive","Ausgetreten","Dritte"],"sheet":0,"sep":"","header":["Name"]`
			if !strings.Contains(body, want) {
				t.Fatalf("preview: %s\nwant %s", body, want)
			}
			p := e.preview(form{file: f.file, extra: map[string]string{"sheet": "2"}})
			if fmt.Sprint(p.Header, p.Sample) != "[Ort] [[Görlitz] [Zwönitz]]" || p.Rows != 2 {
				t.Fatalf("sheet 2: %+v", p)
			}
			first := e.preview(form{file: f.file, mapping: `{"given_name":"Name"}`})
			second := e.preview(form{file: f.file, mapping: `{"given_name":"Name"}`, extra: map[string]string{"sheet": "0"}})
			if first.Digest != second.Digest {
				t.Fatal("sheet 0 and no sheet differ")
			}
		})
	}

	// The same header and rows on another sheet: the digest differs.
	rows := odsRow("Vorname", "Nachname", "Eintritt") + odsRow("Erika", "Muster", "2020-01-01")
	file := odsFile(t, sheet{"A", rows}, sheet{"B", rows})
	p0 := e.preview(form{file: file})
	p1 := e.preview(form{file: file, extra: map[string]string{"sheet": "1"}})
	if p0.Digest == p1.Digest || p0.New != 1 || p1.New != 1 {
		t.Fatalf("digests %s %s", p0.Digest, p1.Digest)
	}
	if rec := e.post(importPath, form{file: file, digest: p0.Digest, extra: map[string]string{"sheet": "1"}}); rec.Code != http.StatusConflict || errorCode(t, rec) != "digest_mismatch" {
		t.Fatalf("import of another sheet: %d %s", rec.Code, rec.Body)
	}
	if got := e.register(); len(got) != 0 {
		t.Fatalf("register: %q", got)
	}

	// A sheet that is no number, below 0, beyond the sheets or of a CSV
	// file is 422 with fields.sheet, on every endpoint that reads the file.
	xlsx := three(xlsxFile, xlsxRow)
	csv := "Vorname;Nachname;Eintritt\nErika;Muster;2020-01-01\n"
	for _, tt := range []struct {
		file, sheet, code string
	}{
		{xlsx, "3", CodeUnknown}, {xlsx, "63", CodeUnknown}, {xlsx, "-1", CodeInvalid}, {xlsx, "x", CodeInvalid}, {xlsx, "", CodeInvalid},
		{xlsx, "+1", CodeInvalid}, {xlsx, " 1", CodeInvalid}, {xlsx, "1e1", CodeInvalid}, {xlsx, "1000", CodeInvalid},
		{csv, "1", CodeUnknown}, {csv, "x", CodeInvalid},
	} {
		for _, path := range []string{previewPath, importPath, Prefix + "/members/suggestion"} {
			rec := e.post(path, form{file: tt.file, extra: map[string]string{"sheet": tt.sheet}})
			want := `{"error":"invalid_sheet","fields":{"sheet":"` + tt.code + `"}}`
			if rec.Code != http.StatusUnprocessableEntity || strings.TrimSpace(rec.Body.String()) != want {
				t.Errorf("%s sheet %q: %d %s, want 422 %s", path, tt.sheet, rec.Code, rec.Body, want)
			}
		}
	}
	if p := e.preview(form{file: csv, extra: map[string]string{"sheet": "0"}}); p.New != 1 {
		t.Fatalf("csv sheet 0: %+v", p)
	}
	if rec := e.post(previewPath, form{file: csv}); !strings.Contains(rec.Body.String(), `"format":"csv","sheets":[],"sheet":0,"sep":";"`) {
		t.Fatalf("csv preview: %s", rec.Body)
	}
}

// An ODS file of LibreOffice previews like the same list as XLSX; the own
// export saved as ODS imports back without a change (acceptance 2).
func TestODSUpload(t *testing.T) {
	e := newEnv(t)
	previews := map[string]previewJSON{}
	for _, name := range []string{"xlsx", "ods"} {
		data, err := os.ReadFile("../../../sdk/vostable/testdata/mitglieder-libreoffice." + name)
		if err != nil {
			t.Fatal(err)
		}
		previews[name] = e.preview(form{file: string(data)})
	}
	x, o := previews["xlsx"], previews["ods"]
	x.Digest, o.Digest = "", ""
	if fmt.Sprintf("%+v", x) != fmt.Sprintf("%+v", o) || x.New != 3 {
		t.Fatalf("xlsx %+v\nods  %+v", x, o)
	}

	e.add("Erika", "Muster", "2020-01-01", "")
	e.add("Jürgen", "Müller-Lüdenscheidt", "2019-05-17", year(-1)+"-06-30")
	e.add("-Anna", "=Formel", "2021-02-03", year(1)+"-03-31")
	tab, err := vostable.ReadXLSX([]byte(e.export("xlsx")))
	if err != nil {
		t.Fatal(err)
	}
	file := odsOfTable(t, tab)
	p := e.preview(form{file: file})
	if p.Unchanged != 3 || p.New != 0 || p.Updated != 0 || p.Invalid != 0 || p.Mapping[FieldID] != "id" {
		t.Fatalf("preview: %+v", p)
	}
	if rec := e.importFile(form{file: file}); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"created":0,"updated":0,"skipped":3}` {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	if d := e.entries(ActionMembers)[0].Details; d["format"] != vostable.FormatODS || d["sheet"] != "0" {
		t.Fatalf("import.members: %v", d)
	}

	// Broken files name only their code.
	for _, tt := range []struct {
		name, file, code string
	}{
		{"broken", odsFile(t, sheet{"M", "<table:table-row>"}), vostable.CodeInvalidODS},
		{"too large", odsFile(t, sheet{"M", odsRow("Name") + `<table:table-row table:number-rows-repeated="6000">` + odsStr("Erika") + `</table:table-row>`}), vostable.CodeODSTooLarge},
	} {
		if rec := e.post(previewPath, form{file: tt.file}); rec.Code != 422 || strings.TrimSpace(rec.Body.String()) != `{"error":"`+tt.code+`"}` {
			t.Fatalf("%s: %d %s", tt.name, rec.Code, rec.Body)
		}
	}
}

// odsOfTable writes t as ODS the way LibreOffice saves it: dates as date
// cells, numbers as numbers, the rest as text, the rest of the sheet as
// empty repetitions.
func odsOfTable(t *testing.T, tab *vostable.Table) string {
	t.Helper()
	date := regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	number := regexp.MustCompile(`^-?\d+(\.\d+)?$`)
	row := func(cells []string) string {
		var b strings.Builder
		b.WriteString("<table:table-row>")
		for _, c := range cells {
			switch {
			case c == "":
				b.WriteString("<table:table-cell/>")
			case date.MatchString(c):
				fmt.Fprintf(&b, `<table:table-cell office:value-type="date" office:date-value="%s" calcext:value-type="date"><text:p>%s</text:p></table:table-cell>`, c, c)
			case number.MatchString(c):
				fmt.Fprintf(&b, `<table:table-cell office:value-type="float" office:value="%s" calcext:value-type="float"><text:p>%s</text:p></table:table-cell>`, c, c)
			default:
				b.WriteString(odsStr(c))
			}
		}
		b.WriteString(`<table:table-cell table:number-columns-repeated="1000"/></table:table-row>`)
		return b.String()
	}
	rows := []string{row(tab.Header)}
	for _, r := range tab.Rows {
		rows = append(rows, row(r.Cells))
	}
	rows = append(rows, `<table:table-row table:number-rows-repeated="1048000"><table:table-cell table:number-columns-repeated="1024"/></table:table-row>`)
	return odsFile(t, sheet{"Mitglieder", strings.Join(rows, "")})
}
