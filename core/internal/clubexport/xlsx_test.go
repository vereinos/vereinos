package clubexport

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"testing"

	"vereinos.org/vereinos/core/internal/members"
	"vereinos.org/vereinos/core/internal/xlsx"
)

// xlsxEntries are the parts of every XLSX file, in their order.
var xlsxEntries = []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/_rels/workbook.xml.rels", "xl/worksheets/sheet1.xml"}

// unzip opens an XLSX file with archive/zip, checks that it holds exactly
// xlsxEntries, deflated and dated 1980-01-01, and that every part is
// well-formed XML. It returns the parts by name.
func unzip(t *testing.T, raw []byte) map[string][]byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("not a zip file: %v", err)
	}
	parts := map[string][]byte{}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
		if f.Method != zip.Deflate || !f.Modified.Equal(xlsx.ZipTime) {
			t.Errorf("%s: method %d, modified %v", f.Name, f.Method, f.Modified)
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		dec := xml.NewDecoder(bytes.NewReader(b))
		for {
			if _, err := dec.Token(); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				t.Fatalf("%s is not well-formed: %v", f.Name, err)
			}
		}
		parts[f.Name] = b
	}
	if !slices.Equal(names, xlsxEntries) {
		t.Fatalf("entries = %q, want %q", names, xlsxEntries)
	}
	return parts
}

type sheetCell struct {
	Ref     string    `xml:"r,attr"`
	Type    string    `xml:"t,attr"`
	Text    string    `xml:"is>t"`
	Formula *struct{} `xml:"f"`
	Value   *struct{} `xml:"v"`
}

// cells parses a sheet into its rows of texts; every cell must be an
// inline string without a formula or value, with the right reference.
func cells(t *testing.T, sheet string) [][]string {
	t.Helper()
	var doc struct {
		XMLName xml.Name `xml:"http://schemas.openxmlformats.org/spreadsheetml/2006/main worksheet"`
		Rows    []struct {
			Ref   string      `xml:"r,attr"`
			Cells []sheetCell `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := xml.Unmarshal([]byte(sheet), &doc); err != nil {
		t.Fatalf("%v in %s", err, sheet)
	}
	var out [][]string
	for i, r := range doc.Rows {
		var texts []string
		for j, c := range r.Cells {
			if c.Type != "inlineStr" || c.Formula != nil || c.Value != nil || c.Ref != xlsx.ColumnRef(j)+r.Ref || r.Ref != strconv.Itoa(i+1) {
				t.Fatalf("row %d cell %d = %+v", i, j, c)
			}
			texts = append(texts, c.Text)
		}
		out = append(out, texts)
	}
	return out
}

func TestXLSXStructure(t *testing.T) {
	list := []members.Member{
		{ID: idA, GivenName: "Jürgen", FamilyName: "Äbel", JoinedOn: "2020-01-01"},
		{ID: idB, GivenName: "Bert", FamilyName: "Becker", JoinedOn: "2019-02-03", LeftOn: "2025-12-31"},
	}
	s := newFakeService(t, list, 1)
	raw := exportRaw(t, s, Request{Format: FormatXLSX, Columns: []string{"family_name", "left_on", "given_name"}, Status: members.StatusAll})
	parts := unzip(t, raw)

	got := cells(t, string(parts[xlsx.SheetPart]))
	want := [][]string{{"family_name", "left_on", "given_name"}, {"Äbel", "", "Jürgen"}, {"Becker", "2025-12-31", "Bert"}}
	if !slices.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("rows = %q, want %q", got, want)
	}
	for name, part := range parts {
		if !bytes.HasPrefix(part, []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)) {
			t.Errorf("%s without XML declaration", name)
		}
	}

	// The content types name the workbook and the sheet, the relations
	// lead from the package to the workbook and from there to the sheet.
	var types struct {
		Defaults []struct {
			Ext  string `xml:"Extension,attr"`
			Type string `xml:"ContentType,attr"`
		} `xml:"Default"`
		Overrides []struct {
			Part string `xml:"PartName,attr"`
			Type string `xml:"ContentType,attr"`
		} `xml:"Override"`
	}
	if err := xml.Unmarshal(parts["[Content_Types].xml"], &types); err != nil {
		t.Fatal(err)
	}
	overrides := map[string]string{}
	for _, o := range types.Overrides {
		overrides[o.Part] = o.Type
	}
	if overrides["/xl/workbook.xml"] != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml" ||
		overrides["/xl/worksheets/sheet1.xml"] != "application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml" ||
		len(types.Defaults) != 2 || len(overrides) != 2 {
		t.Fatalf("content types = %+v", types)
	}

	type rels struct {
		Rels []struct {
			ID     string `xml:"Id,attr"`
			Type   string `xml:"Type,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	var pkg, book rels
	if err := xml.Unmarshal(parts["_rels/.rels"], &pkg); err != nil {
		t.Fatal(err)
	}
	if err := xml.Unmarshal(parts["xl/_rels/workbook.xml.rels"], &book); err != nil {
		t.Fatal(err)
	}
	if len(pkg.Rels) != 1 || pkg.Rels[0].Target != "xl/workbook.xml" || !strings.HasSuffix(pkg.Rels[0].Type, "/officeDocument") {
		t.Fatalf("package relations = %+v", pkg)
	}
	if len(book.Rels) != 1 || book.Rels[0].Target != "worksheets/sheet1.xml" || !strings.HasSuffix(book.Rels[0].Type, "/worksheet") {
		t.Fatalf("workbook relations = %+v", book)
	}
	var wb struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
			ID   string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := xml.Unmarshal(parts["xl/workbook.xml"], &wb); err != nil {
		t.Fatal(err)
	}
	if len(wb.Sheets) != 1 || wb.Sheets[0].Name != "members" || wb.Sheets[0].ID != book.Rels[0].ID {
		t.Fatalf("workbook = %+v", wb)
	}

	// An empty list still has its header.
	empty := export(t, newFakeService(t, nil, 10), Request{Format: FormatXLSX, Columns: []string{"id"}, Status: members.StatusAll})
	if got := cells(t, empty); len(got) != 1 || got[0][0] != "id" {
		t.Fatalf("empty list = %q", got)
	}
}

// Formulas stay text: no apostrophe, no <f>, no numbers; characters XML
// does not allow become U+FFFD.
func TestXLSXFormulasStayText(t *testing.T) {
	names := []string{`=HYPERLINK("x")`, "-1+1", "@SUM(A1)", "+49", "1e5", "A<&\">B\x01C", "Zeile\nzwei\tTab"}
	var list []members.Member
	for _, n := range names {
		list = append(list, members.Member{ID: idA, GivenName: n, FamilyName: "X", JoinedOn: "2020-01-01"})
	}
	sheet := export(t, newFakeService(t, list, 2), Request{Format: FormatXLSX, Columns: []string{"given_name", "joined_on"}, Status: members.StatusAll})
	rows := cells(t, sheet)
	for i, n := range names {
		want := strings.ReplaceAll(n, "\x01", "�")
		if rows[i+1][0] != want || rows[i+1][1] != "2020-01-01" {
			t.Errorf("row %d = %q, want %q", i+1, rows[i+1], want)
		}
	}
	if strings.Contains(sheet, "<f") || strings.Contains(sheet, "<v>") || strings.Contains(sheet, `t="n"`) || strings.Contains(sheet, "\x01") {
		t.Fatalf("sheet holds a formula, value or control character:\n%s", sheet)
	}
	if c, s := strings.Count(sheet, "<c "), strings.Count(sheet, `t="inlineStr"`); c != s || c != 2*(len(names)+1) {
		t.Fatalf("%d cells, %d inline strings", c, s)
	}
}

// The bytes of an export file, taken before the writer moved to package
// xlsx: they must not change without a reason.
func TestXLSXBytesStay(t *testing.T) {
	s := newFakeService(t, []members.Member{{ID: idA, GivenName: "Jürgen", FamilyName: "=1+1 <Äbel>", JoinedOn: "2020-01-01"}}, 1)
	raw := exportRaw(t, s, Request{Format: FormatXLSX, Columns: []string{"family_name", "given_name", "joined_on"}, Status: members.StatusAll})
	const want = "5bb56f08c43cf47813bc900aad01f160cfee331511c6ed3846e3960efb53b468"
	if got := fmt.Sprintf("%x", sha256.Sum256(raw)); got != want {
		t.Errorf("sha256 %s, want %s", got, want)
	}
}
