package importcsv

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

var today = time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC)

func sample(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// categories maps the categories of the sample files to fake IDs; the
// returned out is the expense category for line 27.
func sampleCategories() map[string]Target {
	m := map[string]Target{}
	for name, id := range map[string]string{
		"Mitgliedsbeiträge": "c-beitrag", "Spenden": "c-spende", "Zuschüsse": "c-zuschuss", "Sommerfest Einnahmen": "c-fest-ein",
		"Miete": "c-miete", "Bürobedarf": "c-buero", "Kontoführung": "c-konto", "Versicherung": "c-vers",
		"Sommerfest Ausgaben": "c-fest-aus", "Übungsleiter": "c-uebung", "Veranstaltungen": "c-veranst",
	} {
		m[name] = Target{CategoryID: id}
	}
	m["Umbuchung"] = Target{Transfer: &Transfer{}}
	return m
}

// SampleMapping is the mapping of kassenbuch-2025.csv: Windows-1252, the
// header on line 2, income and expense, the sum (line 72) skipped and the
// returned debit (line 27) on an expense category.
func sampleMapping() Mapping {
	return Mapping{HeaderLine: 2, Decimal: ",",
		Columns:    Columns{Date: "Datum", Text: "Text", Income: "Einnahme", Expense: "Ausgabe", Account: "Konto", Category: "Kategorie", DocNo: "Beleg-Nr."},
		Accounts:   map[string]string{"Kasse": "acc-k", "Bank": "acc-b"},
		Categories: sampleCategories(),
		Lines:      []LineTarget{{Lines: []int{72}, Target: Target{Skip: true}}, {Lines: []int{27}, Target: Target{CategoryID: "c-ruecklast"}}},
	}
}

// utf8Mapping is the same for kassenbuch-2025-utf8.csv: header on line 1,
// amount with sign and decimal point, so every line is one less.
func utf8Mapping() Mapping {
	return Mapping{HeaderLine: 1, Decimal: ".",
		Columns:    Columns{Date: "Datum", Text: "Buchungstext", Amount: "Betrag", Account: "Konto", Category: "Kategorie", DocNo: "Beleg"},
		Accounts:   map[string]string{"Kasse": "acc-k", "Bank": "acc-b"},
		Categories: sampleCategories(),
		Lines:      []LineTarget{{Lines: []int{70}, Target: Target{Skip: true}}, {Lines: []int{26}, Target: Target{CategoryID: "c-ruecklast"}}},
	}
}

func apply(t *testing.T, data []byte, m Mapping) Result {
	t.Helper()
	if err := m.Normalize(); err != nil {
		t.Fatal(err)
	}
	tab, err := Read(data, m.HeaderLine)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Apply(tab, m, 2025, today)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// TestSamples: both sample files give the same items word for word, with
// three pairs of transfers, the rows without amount skipped (AK 2, 6).
func TestSamples(t *testing.T) {
	a := apply(t, sample(t, "kassenbuch-2025.csv"), sampleMapping())
	b := apply(t, sample(t, "kassenbuch-2025-utf8.csv"), utf8Mapping())
	if len(a.Errors) != 0 || len(b.Errors) != 0 {
		t.Fatalf("errors %+v %+v", a.Errors, b.Errors)
	}
	if len(a.Items) != 53 {
		t.Fatalf("%d items", len(a.Items))
	}
	for i := range b.Items {
		b.Items[i].Line++
		if b.Items[i].PairLine > 0 {
			b.Items[i].PairLine++
		}
	}
	if !reflect.DeepEqual(a.Items, b.Items) {
		for i := range a.Items {
			if i < len(b.Items) && !reflect.DeepEqual(a.Items[i], b.Items[i]) {
				t.Errorf("item %d:\n%+v\n%+v", i, a.Items[i], b.Items[i])
			}
		}
		t.Fatal("items differ")
	}
	pairs := 0
	for _, it := range a.Items {
		if it.Kind == KindTransferOut {
			pairs++
			if it.PairLine == 0 || it.CounterAccountID == "" {
				t.Errorf("unpaired %+v", it)
			}
		}
	}
	if pairs != 3 {
		t.Fatalf("%d pairs", pairs)
	}
	first := a.Items[0]
	if first.Line != 7 || first.BookedOn != "2025-01-08" || first.Kind != KindIn || first.AccountID != "acc-b" || first.AmountCents != 186000 ||
		first.Text != "Beiträge 1. Quartal (Sammellastschrift) (Beleg alt 2025-001)" || first.CategoryID != "c-beitrag" || first.Rule != RuleCategory {
		t.Fatalf("first %+v", first)
	}
	var umlauts string
	for _, it := range a.Items {
		umlauts += it.Text
	}
	for _, want := range []string{"Umschläge", "Rücklastschrift", "Übungsleiterpauschale", "Erlös", "Bäckerei (Überweisung)"} {
		if !strings.Contains(umlauts, want) {
			t.Errorf("no %q", want)
		}
	}
	if got := fmt.Sprint(a.Skipped); got != "[{3 no_amount} {4 no_amount} {6 no_amount} {12 no_amount} {19 no_amount} {24 no_amount} {29 no_amount} {33 no_amount} {45 no_amount} {49 no_amount} {53 no_amount} {57 no_amount} {62 no_amount} {66 no_amount} {72 skip}]" {
		t.Fatalf("skipped %s", got)
	}
	if a.Rows != 68 || !reflect.DeepEqual(a.Columns[:3], []string{"Datum", "Beleg-Nr.", "Text"}) {
		t.Fatalf("rows %d columns %v", a.Rows, a.Columns)
	}
	if len(a.Values.Accounts) != 2 || a.Values.Accounts[0] != (Value{"Bank", 40}) || a.Values.Accounts[1] != (Value{"Kasse", 15}) {
		t.Fatalf("accounts %+v", a.Values.Accounts)
	}
	// Without the line target, line 27 goes to its category.
	m := sampleMapping()
	m.Lines = m.Lines[:1]
	c := apply(t, sample(t, "kassenbuch-2025.csv"), m)
	for _, it := range c.Items {
		if it.Line == 27 && (it.CategoryID != "c-beitrag" || it.Kind != KindOut || it.Rule != RuleCategory) {
			t.Fatalf("line 27 %+v", it)
		}
	}
	// Without the skip of the sum, line 72 is date_missing and nothing else.
	m.Lines = nil
	c = apply(t, sample(t, "kassenbuch-2025.csv"), m)
	if fmt.Sprint(c.Errors) != "[{72 date date_missing }]" {
		t.Fatalf("errors %v", c.Errors)
	}
}

// TestErrorFile: kassenbuch-fehler.csv gives exactly one error on each of
// lines 3 to 10 and the items of lines 2 and 11 (AK 4).
func TestErrorFile(t *testing.T) {
	m := Mapping{Decimal: ",",
		Columns:    Columns{Date: "Datum", Text: "Text", Income: "Einnahme", Expense: "Ausgabe", Account: "Konto", Category: "Kategorie", DocNo: "Beleg-Nr."},
		Accounts:   map[string]string{"Kasse": "acc-k", "Bank": "acc-b"},
		Categories: map[string]Target{"Spenden": {CategoryID: "c-spende"}, "Miete": {CategoryID: "c-miete"}, "Bürobedarf": {CategoryID: "c-buero"}, "Zinsen": {CategoryID: "c-zins"}},
	}
	res := apply(t, sample(t, "kassenbuch-fehler.csv"), m)
	want := "[{3 date date_missing } {4 date wrong_year } {5 expense invalid_amount } {6 amount both_amounts } {7 account unknown_account } {8 text formula } {9 target unmapped } {10 date date_missing }]"
	if got := fmt.Sprint(res.Errors); got != want {
		t.Fatalf("errors\n%s\n%s", got, want)
	}
	if len(res.Items) != 2 || res.Items[0].Line != 2 || res.Items[1].Line != 11 || res.Items[1].Text != "Nachtrag nach der Summe (Beleg alt F-09)" {
		t.Fatalf("items %+v", res.Items)
	}
}

// TestRead: encoding, BOM, separators, a cell with a line break and the
// limits of a file (AK 2).
func TestRead(t *testing.T) {
	for _, tc := range []struct {
		name, data string
		header     int
		code       string
		lines      []int
		text       string
	}{
		{"bom and semicolon", "\ufeffDatum;Text;Betrag\n1.1.2025;A;1\n", 1, "", []int{2}, "A"},
		{"comma", "Datum,Text,Betrag\n1.1.2025,\"A, B\",1\n", 1, "", []int{2}, "A, B"},
		{"tab", "Datum\tText\tBetrag\r\n1.1.2025\tA;B\t1\r\n", 1, "", []int{2}, "A;B"},
		{"line break in cell", "Datum;Text;Betrag\n1.1.2025;\"A\nB\";1\n2.1.2025;C;2\n", 1, "", []int{2, 4}, "A\nB"},
		{"title above", "Titel ohne Trenner\nDatum,Text,Betrag\n1.1.2025,A,1\n", 2, "", []int{3}, "A"},
		{"windows-1252", "Datum;Text;Betrag\n1.1.2025;Gr\xfc\xdfe \x96 \x80;1\n", 1, "", []int{2}, "Grüße – €"},
		{"empty", "", 1, CodeFileEmpty, nil, ""},
		{"blank", " \r\n\n", 1, CodeFileEmpty, nil, ""},
		{"no header", "Datum;Text\n", 3, CodeHeaderMissing, nil, ""},
		{"blank header", "x\n;;\nDatum\n", 2, CodeHeaderMissing, nil, ""},
		{"bad quotes", "Datum;Text\n1.1.2025;\"A\"B\n", 1, CodeBadQuotes, nil, ""},
		{"31 columns", "a" + strings.Repeat(";", 30) + "\n", 1, CodeTooManyColumns, nil, ""},
		{"201 characters", "Datum;Text\n1.1.2025;" + strings.Repeat("ä", 201) + "\n", 1, CodeCellTooLong, nil, ""},
		{"200 characters", "Datum;Text\n1.1.2025;" + strings.Repeat("ä", 200) + "\n", 1, "", []int{2}, strings.Repeat("ä", 200)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tab, err := Read([]byte(tc.data), tc.header)
			var fe *FileError
			if tc.code != "" {
				if !errors.As(err, &fe) || fe.Code != tc.code {
					t.Fatalf("err %v, want %s", err, tc.code)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var lines []int
			for _, r := range tab.Rows {
				lines = append(lines, r.Line)
			}
			if !reflect.DeepEqual(lines, tc.lines) || tab.Rows[0].Cells[1] != tc.text || tab.Header[0] != "Datum" {
				t.Fatalf("lines %v cells %q header %q", lines, tab.Rows[0].Cells, tab.Header)
			}
		})
	}
	big := bytes.Repeat([]byte("a"), MaxBytes+1)
	if _, err := Read(big, 1); !isCode(err, CodeFileTooLarge) {
		t.Fatalf("1 MiB + 1: %v", err)
	}
	if _, err := Read(big[:MaxBytes], 1); isCode(err, CodeFileTooLarge) {
		t.Fatalf("1 MiB: %v", err)
	}
	rows := func(n int) []byte {
		var b bytes.Buffer
		b.WriteString("Datum;Text;Betrag\n")
		for i := 0; i < n; i++ {
			b.WriteString("1.1.2025;A;1\n;;\n")
		}
		return b.Bytes()
	}
	if _, err := Read(rows(MaxRows+1), 1); !isCode(err, CodeTooManyRows) {
		t.Fatalf("5001 rows: %v", err)
	}
	if tab, err := Read(rows(MaxRows), 1); err != nil || len(tab.Rows) != MaxRows {
		t.Fatalf("5000 rows: %v", err)
	}
}

func isCode(err error, code string) bool {
	var fe *FileError
	return errors.As(err, &fe) && fe.Code == code
}

// TestColumns: a column of the mapping missing or twice in the header is
// a file error naming the field (AK 2).
func TestColumns(t *testing.T) {
	m := Mapping{Decimal: ",", AccountID: "acc-k", Columns: Columns{Date: "datum ", Text: "TEXT", Amount: "Betrag"}}
	if err := m.Normalize(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ header, code, field string }{
		{"Datum;Text;Betrag", "", ""},
		{"Datum;Text;Summe", CodeColumnMissing, FieldAmount},
		{"Datum;Text;Betrag;text", CodeColumnDuplicate, FieldText},
		{"Datum;Text;Betrag;Betrag;Bestand;Bestand", CodeColumnDuplicate, FieldAmount},
		{"Datum;Text;Betrag;Bestand;Bestand", "", ""},
	} {
		tab, err := Read([]byte(tc.header+"\n1.1.2025;A;1\n"), 1)
		if err != nil {
			t.Fatal(err)
		}
		_, err = Apply(tab, m, 2025, today)
		var fe *FileError
		if tc.code == "" {
			if err != nil {
				t.Errorf("%s: %v", tc.header, err)
			}
			continue
		}
		if !errors.As(err, &fe) || fe.Code != tc.code || fe.Field != tc.field {
			t.Errorf("%s: %v", tc.header, err)
		}
	}
}

// TestDates: the four formats, a day the calendar lacks, two digits of
// another year, the future (AK 3).
func TestDates(t *testing.T) {
	for _, tc := range []struct{ in, want, code string }{
		{"08.01.2025", "2025-01-08", ""},
		{"8.1.2025", "2025-01-08", ""},
		{"2025-01-08", "2025-01-08", ""},
		{"08.01.25", "2025-01-08", ""},
		{" 31.12.2025 ", "2025-12-31", ""},
		{"31.02.2025", "", CodeInvalidDate},
		{"2025-1-8", "", CodeInvalidDate},
		{"08/01/2025", "", CodeInvalidDate},
		{"08.01.025", "", CodeInvalidDate},
		{"0x.01.2025", "", CodeInvalidDate},
		{"01.01.24", "", CodeWrongYear},
		{"01.01.2024", "", CodeWrongYear},
		{"", "", CodeDateMissing},
		{"=HEUTE()", "", CodeFormula},
	} {
		d, code := ParseDate(tc.in, 2025, today)
		got := ""
		if !d.IsZero() {
			got = d.Format(time.DateOnly)
		}
		if got != tc.want || code != tc.code {
			t.Errorf("%q: %q %q", tc.in, got, code)
		}
	}
	if _, code := ParseDate("26.11.2026", 2026, today); code != CodeFutureDate {
		t.Errorf("future: %q", code)
	}
	if _, code := ParseDate("25.11.2026", 2026, today); code != "" {
		t.Errorf("today: %q", code)
	}
}

// TestAmounts: both decimal separators, groups of three, sign, zero,
// formulas and the limit (AK 3).
func TestAmounts(t *testing.T) {
	for _, tc := range []struct {
		in   string
		dec  byte
		want int64
		code string
	}{
		{"1.234,56", ',', 123456, ""},
		{"1234,56", ',', 123456, ""},
		{"-12,50", ',', -1250, ""},
		{"12,5", ',', 1250, ""},
		{"12,5o", ',', 0, CodeInvalidAmount},
		{"1.23,4", ',', 0, CodeInvalidAmount},
		{"1.234", ',', 123400, ""},
		{"12,345", ',', 0, CodeInvalidAmount},
		{"0", ',', 0, ""},
		{"0,00", ',', 0, ""},
		{"", ',', 0, ""},
		{"1 234,56 €", ',', 123456, ""},
		{"EUR 5", ',', 500, ""},
		{"- 12,50 €", ',', -1250, ""},
		{"1\u00a0234,56", ',', 123456, ""},
		{"1 234 567", ',', 123456700, ""},
		{"12 50", ',', 0, CodeInvalidAmount},
		{"12, 50", ',', 0, CodeInvalidAmount},
		{"1 23,4", ',', 0, CodeInvalidAmount},
		{"0.500", ',', 0, CodeInvalidAmount},
		{"0 500", ',', 0, CodeInvalidAmount},
		{"0,500", ',', 0, CodeInvalidAmount},
		{"0,50", ',', 50, ""},
		{"0,500", '.', 0, CodeInvalidAmount},
		{"1 234.5", '.', 123450, ""},
		{"1,234.56", '.', 123456, ""},
		{"1234.56", '.', 123456, ""},
		{"-12.50", '.', -1250, ""},
		{"1.234,56", '.', 0, CodeInvalidAmount},
		{"1.234", '.', 0, CodeInvalidAmount},
		{"12.", '.', 0, CodeInvalidAmount},
		{",50", ',', 0, CodeInvalidAmount},
		{"--5", ',', 0, CodeInvalidAmount},
		{"1000000000,00", ',', 100_000_000_000, ""},
		{"1000000000,01", ',', 0, CodeAmountTooLarge},
		{"99999999999999999999", ',', 0, CodeAmountTooLarge},
		{"=1+1", ',', 0, CodeFormula},
		{"+5", ',', 0, CodeFormula},
		{"@5", ',', 0, CodeFormula},
		{" \t5", ',', 0, CodeFormula},
	} {
		got, code := ParseAmount(tc.in, tc.dec)
		if got != tc.want || code != tc.code {
			t.Errorf("%q %c: %d %q", tc.in, tc.dec, got, code)
		}
	}
}

// TestRowChecks: formulas in text, account, category and old document
// number, control and format characters, the length of the text with
// its addition, signs of income and expense (AK 3).
func TestRowChecks(t *testing.T) {
	m := Mapping{Decimal: ",", Columns: Columns{Date: "Datum", Text: "Text", Income: "Ein", Expense: "Aus", Account: "Konto", Category: "Kat", DocNo: "Beleg"},
		Accounts: map[string]string{"Kasse": "acc-k", "=Kasse": "acc-x"}, Categories: map[string]Target{"Spenden": {CategoryID: "c-spende"}, "-Spenden": {CategoryID: "c-x"}}}
	row := func(text, account, category, doc, in, out string) string {
		cells := []string{"01.02.2025", text, account, category, doc, in, out}
		for i, c := range cells {
			cells[i] = `"` + strings.ReplaceAll(c, `"`, `""`) + `"`
		}
		return strings.Join(cells, ";")
	}
	long := strings.Repeat("x", 140-len(" (Beleg alt 12)"))
	for _, tc := range []struct {
		name, row string
		want      string
	}{
		{"ok", row("Spende", "Kasse", "Spenden", "12", "5,00", ""), ""},
		{"formula text", row("=SUMME(A1)", "Kasse", "Spenden", "", "5,00", ""), "text formula"},
		{"plus text", row(" +49 Spende", "Kasse", "Spenden", "", "5,00", ""), "text formula"},
		{"minus text", row("-Rabatt", "Kasse", "Spenden", "", "5,00", ""), "text formula"},
		{"at text", row("@Spende", "Kasse", "Spenden", "", "5,00", ""), "text formula"},
		{"tab text", row("\tSpende", "Kasse", "Spenden", "", "5,00", ""), "text formula"},
		{"cr text", row(" \rSpende", "Kasse", "Spenden", "", "5,00", ""), "text formula"},
		{"formula account", row("Spende", "=Kasse", "Spenden", "", "5,00", ""), "account formula"},
		{"formula category", row("Spende", "Kasse", "-Spenden", "", "5,00", ""), "category formula"},
		{"formula doc", row("Spende", "Kasse", "Spenden", "=1", "5,00", ""), "doc_no formula"},
		{"bidi", row("Spende\u202e", "Kasse", "Spenden", "", "5,00", ""), "text invalid_text"},
		{"control", row("Spen\x07de", "Kasse", "Spenden", "", "5,00", ""), "text invalid_text"},
		{"undefined byte", row("Spende \x81", "Kasse", "Spenden", "", "5,00", ""), "text invalid_text"},
		{"140 with doc", row(long, "Kasse", "Spenden", "12", "5,00", ""), ""},
		{"141 with doc", row(long+"y", "Kasse", "Spenden", "12", "5,00", ""), "text text_too_long"},
		{"no text", row(" ", "Kasse", "Spenden", "", "5,00", ""), "text text_missing"},
		{"negative income", row("Spende", "Kasse", "Spenden", "", "-5,00", ""), "income negative_amount"},
		{"both", row("Spende", "Kasse", "Spenden", "", "5,00", "1,00"), "amount both_amounts"},
		{"unknown account", row("Spende", "Sparbuch", "Spenden", "", "5,00", ""), "account unknown_account"},
		{"unmapped", row("Spende", "Kasse", "Sonstiges", "", "5,00", ""), "target unmapped"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := "Datum;Text;Konto;Kat;Beleg;Ein;Aus\n" + tc.row + "\n"
			res := apply(t, []byte(data), m)
			got := ""
			for _, e := range res.Errors {
				got += e.Field + " " + e.Code
			}
			if got != tc.want {
				t.Fatalf("errors %q, want %q", got, tc.want)
			}
			if tc.want == "" && (len(res.Items) != 1 || len([]rune(res.Items[0].Text)) > MaxText) {
				t.Fatalf("items %+v", res.Items)
			}
		})
	}
}

// TestPrecedence: lines before patterns (the first that matches) before
// categories, visible in rule; area of the target (AK 5).
func TestPrecedence(t *testing.T) {
	m := Mapping{Decimal: ",", AccountID: "acc-k", Columns: Columns{Date: "Datum", Text: "Text", Amount: "Betrag", Category: "Kat"},
		Categories: map[string]Target{"Fest": {CategoryID: "c-fest"}, "Weg": {Skip: true}},
		Patterns: []Pattern{{Contains: "GETRÄNKE", Target: Target{CategoryID: "c-getraenke", Area: "ZB"}},
			{Contains: "getränke kalt", Target: Target{CategoryID: "c-never"}}, {Contains: "pfand", Target: Target{Skip: true}}},
		Lines: []LineTarget{{Lines: []int{2}, Target: Target{CategoryID: "c-line", CostCenterID: "cc-1"}}},
	}
	data := "Datum;Text;Betrag;Kat\n" +
		"1.2.2025;Getränke kalt;5;Fest\n" + // 2: lines
		"1.2.2025;Getränke kalt;5;Fest\n" + // 3: first pattern
		"1.2.2025;Kuchen;5;fest\n" + // 4: category
		"1.2.2025;Pfand;5;Fest\n" + // 5: pattern skip
		"1.2.2025;Kuchen;5;Weg\n" // 6: category skip
	res := apply(t, []byte(data), m)
	var got []string
	for _, it := range res.Items {
		s := fmt.Sprintf("%d %s %s %s %s", it.Line, it.Rule, it.CategoryID, it.Area, it.CostCenterID)
		if it.PatternIndex != nil {
			s += fmt.Sprintf(" #%d", *it.PatternIndex)
		}
		got = append(got, s)
	}
	want := []string{"2 lines c-line  cc-1", "3 pattern c-getraenke ZB  #0", "4 category c-fest  "}
	if !reflect.DeepEqual(got, want) || fmt.Sprint(res.Skipped) != "[{5 skip} {6 skip}]" {
		t.Fatalf("items %q skipped %v", got, res.Skipped)
	}
}

// TestTransfers: a single row needs its counter account; the same
// account, ambiguous pairs and pairs on different days (AK 6).
func TestTransfers(t *testing.T) {
	base := Mapping{Decimal: ",", Columns: Columns{Date: "Datum", Text: "Text", Amount: "Betrag", Account: "Konto", Category: "Kat"},
		Accounts: map[string]string{"Kasse": "acc-k", "Bank": "acc-b", "Sparbuch": "acc-s"}}
	// mixed maps U without a counter account and UB, US, UF with Bank,
	// Sparbuch and Festgeld.
	mixed := base
	mixed.Categories = map[string]Target{"U": {Transfer: &Transfer{}}, "UB": {Transfer: &Transfer{CounterAccountID: "acc-b"}},
		"US": {Transfer: &Transfer{CounterAccountID: "acc-s"}}, "UF": {Transfer: &Transfer{CounterAccountID: "acc-f"}}}
	with := func(counter string) Mapping {
		m := base
		m.Categories = map[string]Target{"U": {Transfer: &Transfer{CounterAccountID: counter}}}
		return m
	}
	for _, tc := range []struct {
		name    string
		m       Mapping
		rows    string
		items   string
		errors  string
		skipped int
	}{
		{"unpaired", with(""), "1.2.2025;Einzahlung;-50;Kasse;U\n", "[]", "[{2 target transfer_unpaired }]", 0},
		{"counter out", with("acc-b"), "1.2.2025;Einzahlung;-50;Kasse;U\n", "[2 TRANSFER_OUT acc-k acc-b 0 5000]", "[]", 0},
		{"counter in", with("acc-k"), "1.2.2025;Einzahlung;50;Bank;U\n", "[2 TRANSFER_IN acc-b acc-k 0 5000]", "[]", 0},
		{"counter same", with("acc-k"), "1.2.2025;Einzahlung;-50;Kasse;U\n", "[]", "[{2 target transfer_same_account }]", 0},
		{"pair in first", with(""), "1.2.2025;Ein;50;Bank;U\n1.2.2025;Aus;-50;Kasse;U\n",
			"[2 TRANSFER_IN acc-b acc-k 3 5000 3 TRANSFER_OUT acc-k acc-b 2 5000]", "[]", 0},
		{"pair same account", with(""), "1.2.2025;Ein;50;Kasse;U\n1.2.2025;Aus;-50;Kasse;U\n", "[]",
			"[{2 target transfer_same_account } {3 target transfer_same_account }]", 0},
		{"different days", with(""), "1.2.2025;Ein;50;Bank;U\n2.2.2025;Aus;-50;Kasse;U\n", "[]",
			"[{2 target transfer_unpaired } {3 target transfer_unpaired }]", 0},
		{"two pairs in file order", with(""), "1.2.2025;A;-50;Kasse;U\n1.2.2025;B;-50;Kasse;U\n1.2.2025;C;50;Bank;U\n1.2.2025;D;50;Bank;U\n",
			"[2 TRANSFER_OUT acc-k acc-b 4 5000 3 TRANSFER_OUT acc-k acc-b 5 5000 4 TRANSFER_IN acc-b acc-k 2 5000 5 TRANSFER_IN acc-b acc-k 3 5000]", "[]", 0},
		{"pair and rest", with(""), "1.2.2025;A;-50;Kasse;U\n1.2.2025;B;-50;Kasse;U\n1.2.2025;C;50;Bank;U\n",
			"[2 TRANSFER_OUT acc-k acc-b 4 5000 4 TRANSFER_IN acc-b acc-k 2 5000]", "[{3 target transfer_unpaired }]", 0},
		{"pair and rest with counter", mixed, "1.2.2025;A;-50;Kasse;U\n1.2.2025;B;-50;Kasse;UB\n1.2.2025;C;50;Bank;U\n",
			"[2 TRANSFER_OUT acc-k acc-b 4 5000 3 TRANSFER_OUT acc-k acc-b 0 5000 4 TRANSFER_IN acc-b acc-k 2 5000]", "[]", 0},
		{"ambiguous", with(""), "1.2.2025;A;-50;Kasse;U\n1.2.2025;B;-50;Sparbuch;U\n1.2.2025;C;50;Bank;U\n", "[]",
			"[{2 target transfer_ambiguous } {3 target transfer_ambiguous } {4 target transfer_ambiguous }]", 0},
		{"counter decides", mixed, "1.2.2025;A;-50;Kasse;UB\n1.2.2025;B;-50;Sparbuch;UF\n1.2.2025;C;50;Bank;U\n",
			"[2 TRANSFER_OUT acc-k acc-b 4 5000 3 TRANSFER_OUT acc-s acc-f 0 5000 4 TRANSFER_IN acc-b acc-k 2 5000]", "[]", 0},
		// One file per account: a withdrawal and a deposit on the same
		// cash box are two transfers with Bank, not a pair.
		{"same account with counter", mixed, "1.2.2025;Abhebung;100;Kasse;UB\n1.2.2025;Einzahlung;-100;Kasse;UB\n",
			"[2 TRANSFER_IN acc-k acc-b 0 10000 3 TRANSFER_OUT acc-k acc-b 0 10000]", "[]", 0},
		// Counter accounts that do not fit the other row are kept, never
		// replaced by a pair Kasse to Bank.
		{"counters not fitting", mixed, "1.2.2025;A;-50;Kasse;US\n1.2.2025;B;50;Bank;UF\n",
			"[2 TRANSFER_OUT acc-k acc-s 0 5000 3 TRANSFER_IN acc-b acc-f 0 5000]", "[]", 0},
		{"one counter not fitting", mixed, "1.2.2025;A;-50;Kasse;US\n1.2.2025;B;50;Bank;U\n",
			"[2 TRANSFER_OUT acc-k acc-s 0 5000]", "[{3 target transfer_unpaired }]", 0},
		{"counter fitting", mixed, "1.2.2025;A;-50;Kasse;UB\n1.2.2025;B;50;Bank;U\n",
			"[2 TRANSFER_OUT acc-k acc-b 3 5000 3 TRANSFER_IN acc-b acc-k 2 5000]", "[]", 0},
		{"two alone with counter", with("acc-b"), "1.2.2025;A;-50;Kasse;U\n1.2.2025;B;-50;Kasse;U\n",
			"[2 TRANSFER_OUT acc-k acc-b 0 5000 3 TRANSFER_OUT acc-k acc-b 0 5000]", "[]", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := apply(t, []byte("Datum;Text;Betrag;Konto;Kat\n"+tc.rows), tc.m)
			var items []string
			for _, it := range res.Items {
				items = append(items, fmt.Sprintf("%d %s %s %s %d %d", it.Line, it.Kind, it.AccountID, it.CounterAccountID, it.PairLine, it.AmountCents))
			}
			if got := "[" + strings.Join(items, " ") + "]"; got != tc.items || fmt.Sprint(res.Errors) != tc.errors {
				t.Fatalf("items %s errors %v", got, res.Errors)
			}
		})
	}
	// A pair books the text of the expense row on both halves.
	res := apply(t, []byte("Datum;Text;Betrag;Konto;Kat\n1.2.2025;Ein;50;Bank;U\n1.2.2025;Aus;-50;Kasse;U\n"), with(""))
	if res.Items[0].Text != "Aus" || res.Items[1].Text != "Aus" {
		t.Fatalf("texts %+v", res.Items)
	}
}

// TestMappingRules: unknown fields are an error of the decoder (the API),
// the rules of Normalize, and the canonical form.
func TestMappingRules(t *testing.T) {
	ok := func() Mapping {
		return Mapping{Decimal: ",", AccountID: "acc-k", Columns: Columns{Date: "D", Text: "T", Amount: "A"}}
	}
	for _, tc := range []struct {
		name string
		edit func(*Mapping)
	}{
		{"decimal", func(m *Mapping) { m.Decimal = ";" }},
		{"no date", func(m *Mapping) { m.Columns.Date = "" }},
		{"amount and income", func(m *Mapping) { m.Columns.Income, m.Columns.Expense = "E", "X" }},
		{"income only", func(m *Mapping) { m.Columns.Amount, m.Columns.Income = "", "E" }},
		{"same column", func(m *Mapping) { m.Columns.Text = " d" }},
		{"no account", func(m *Mapping) { m.AccountID = "" }},
		{"account and column", func(m *Mapping) { m.Columns.Account = "K"; m.Accounts = map[string]string{"x": "y"} }},
		{"column without map", func(m *Mapping) { m.Columns.Account, m.AccountID = "K", "" }},
		{"keys twice", func(m *Mapping) {
			m.Columns.Account, m.AccountID = "K", ""
			m.Accounts = map[string]string{"Kasse": "a", " kasse": "b"}
		}},
		{"categories without column", func(m *Mapping) { m.Categories = map[string]Target{"x": {Skip: true}} }},
		{"two targets", func(m *Mapping) {
			m.Columns.Category = "C"
			m.Categories = map[string]Target{"x": {Skip: true, CategoryID: "c"}}
		}},
		{"no target", func(m *Mapping) { m.Patterns = []Pattern{{Contains: "x"}} }},
		{"area", func(m *Mapping) {
			m.Patterns = []Pattern{{Contains: "x", Target: Target{CategoryID: "c", Area: "SPORT"}}}
		}},
		{"area on transfer", func(m *Mapping) {
			m.Patterns = []Pattern{{Contains: "x", Target: Target{Transfer: &Transfer{}, Area: "VV"}}}
		}},
		{"empty pattern", func(m *Mapping) { m.Patterns = []Pattern{{Contains: " ", Target: Target{Skip: true}}} }},
		{"long pattern", func(m *Mapping) {
			m.Patterns = []Pattern{{Contains: strings.Repeat("x", 61), Target: Target{Skip: true}}}
		}},
		{"101 patterns", func(m *Mapping) {
			for i := 0; i <= MaxPatterns; i++ {
				m.Patterns = append(m.Patterns, Pattern{Contains: "x", Target: Target{Skip: true}})
			}
		}},
		{"line twice", func(m *Mapping) {
			m.Lines = []LineTarget{{Lines: []int{2}, Target: Target{Skip: true}}, {Lines: []int{2}, Target: Target{Skip: true}}}
		}},
		{"line 0", func(m *Mapping) { m.Lines = []LineTarget{{Lines: []int{0}, Target: Target{Skip: true}}} }},
		{"header line", func(m *Mapping) { m.HeaderLine = MaxHeaderLine + 1 }},
	} {
		m := ok()
		tc.edit(&m)
		if err := m.Normalize(); !errors.Is(err, ErrInvalidMapping) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	m := ok()
	m.Patterns = []Pattern{{Contains: strings.Repeat("ä", 60), Target: Target{Skip: true}}}
	if err := m.Normalize(); err != nil || m.HeaderLine != 1 {
		t.Fatalf("%v %d", err, m.HeaderLine)
	}
	raw, _ := json.Marshal(ok())
	var back Mapping
	extra := string(raw[:len(raw)-1]) + `,"extra":1}`
	dec := json.NewDecoder(strings.NewReader(extra))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&back); err == nil {
		t.Fatal("unknown field accepted")
	}
	if string(raw) != `{"header_line":0,"columns":{"date":"D","text":"T","amount":"A"},"decimal":",","account_id":"acc-k"}` {
		t.Fatalf("canonical %s", raw)
	}
}
