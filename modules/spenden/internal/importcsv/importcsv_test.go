package importcsv

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const header = "Name;Straße;PLZ;Ort;Datum;Betrag;Zahlart\n"

func fileCode(err error) (string, int) {
	var fe *FileError
	if errors.As(err, &fe) {
		return fe.Code, fe.Line
	}
	return "", 0
}

// TestRead: encodings, separators, line ends, empty rows and line breaks
// in cells (AK 2).
func TestRead(t *testing.T) {
	for _, tc := range []struct {
		name  string
		data  string
		names []string
		lines []int
	}{
		{"semicolon", header + "Hans Müller;Weg 1;09111;Chemnitz;01.02.2026;50;bar\n", []string{"Hans Müller"}, []int{2}},
		{"BOM", "\ufeff" + header + "Hans Müller;Weg 1;09111;Chemnitz;01.02.2026;50;bar\n", []string{"Hans Müller"}, []int{2}},
		{"windows-1252", "Name;Datum;Betrag;Zahlart\nM\xfcller;01.02.2026;50;bar\n", []string{"Müller"}, []int{2}},
		{"comma", "name,date,amount,method\nErika,2026-02-01,\"1.234,56\",cash\n", []string{"Erika"}, []int{2}},
		{"tab", "Name\tDatum\tBetrag\tZahlart\nErika\t01.02.2026\t5\tbar\n", []string{"Erika"}, []int{2}},
		{"CRLF and empty rows", "Name;Datum;Betrag;Zahlart\r\n\r\n;;;\r\nA;01.02.2026;5;bar\r\n\r\nB;01.02.2026;5;bar\r\n", []string{"A", "B"}, []int{4, 6}},
		{"line break in a cell", "Name;Zweck;Datum;Betrag;Zahlart\nA;\"zwei\nZeilen\";01.02.2026;5;bar\nB;;01.02.2026;5;bar\n", []string{"A", "B"}, []int{2, 4}},
		{"header case and English", "NAME;DATE;Amount;method\nA;01.02.2026;5;bar\n", []string{"A"}, []int{2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows, err := Parse([]byte(tc.data))
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			var lines []int
			for _, r := range rows {
				names, lines = append(names, r.Name), append(lines, r.Line)
			}
			if !reflect.DeepEqual(names, tc.names) || !reflect.DeepEqual(lines, tc.lines) {
				t.Fatalf("names %q lines %v", names, lines)
			}
		})
	}
}

// TestFileErrors: every error of a file as a whole (AK 2).
func TestFileErrors(t *testing.T) {
	var many strings.Builder
	many.WriteString("Datum;Betrag;Zahlart\n")
	for range MaxRows + 1 {
		many.WriteString("01.02.2026;5;bar\n")
	}
	var exact strings.Builder
	exact.WriteString("Datum;Betrag;Zahlart\n")
	for range MaxRows {
		exact.WriteString("01.02.2026;5;bar\n")
	}
	for _, tc := range []struct {
		name string
		data string
		code string
		line int
	}{
		{"empty", "", CodeEmptyFile, 0},
		{"blank lines only", "\n\n;;\n", CodeEmptyFile, 0},
		{"header only", "Datum;Betrag;Zahlart\n", CodeNoRows, 0},
		{"unknown column", "Datum;Betrag;Zahlart;Steuer-ID\n01.02.2026;5;bar;1\n", CodeUnknownColumn, 1},
		{"duplicate column", "Datum;Betrag;Zahlart;date\n01.02.2026;5;bar;1\n", CodeDuplicateColumn, 1},
		{"Name and name", "Name;Datum;Betrag;Zahlart;name\nA;01.02.2026;5;bar;B\n", CodeDuplicateColumn, 1},
		{"missing required column", "Name;Datum;Betrag\nA;01.02.2026;5\n", CodeMissingColumn, 1},
		{"cell without header", "Datum;Betrag;Zahlart\n01.02.2026;5;bar;mehr\n", CodeUnknownColumn, 2},
		{"too many rows", many.String(), CodeTooManyRows, MaxRows + 2},
		{"too large", "Datum;Betrag;Zahlart\n" + strings.Repeat("01.02.2026;5;bar\n", MaxBytes/17+1), CodeFileTooLarge, 0},
		{"too many columns", strings.Repeat("a;", MaxColumns) + "a\n", CodeTooManyColumns, 1},
		{"cell too long", "Name;Datum;Betrag;Zahlart\n" + strings.Repeat("x", MaxCell+1) + ";01.02.2026;5;bar\n", CodeCellTooLong, 2},
		{"bad quotes", "Name;Datum;Betrag;Zahlart\n\"A\"x;01.02.2026;5;bar\n", CodeInvalidCSV, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse([]byte(tc.data))
			if code, line := fileCode(err); code != tc.code || line != tc.line {
				t.Fatalf("got %v, want %s line %d", err, tc.code, tc.line)
			}
		})
	}
	rows, err := Parse([]byte(exact.String()))
	if err != nil || len(rows) != MaxRows {
		t.Fatalf("%d rows: %v", len(rows), err)
	}
}

// TestDate (AK 3).
func TestDate(t *testing.T) {
	for _, tc := range []struct {
		in, want, code string
	}{
		{"01.02.2026", "2026-02-01", ""},
		{"1.2.2026", "2026-02-01", ""},
		{"2026-02-01", "2026-02-01", ""},
		{" 28.02.2026 ", "2026-02-28", ""},
		{"31.02.2026", "", CodeInvalid},
		{"29.02.2026", "", CodeInvalid},
		{"29.02.2028", "2028-02-29", ""},
		{"01.02.26", "", CodeInvalid},
		{"2026-2-1", "", CodeInvalid},
		{"01/02/2026", "", CodeInvalid},
		{"13.13.2026", "", CodeInvalid},
		{"", "", CodeRequired},
	} {
		got, code := ParseDate(tc.in)
		if code != tc.code || (code == "" && got.Format(time.DateOnly) != tc.want) {
			t.Errorf("%q: %v %q, want %s %q", tc.in, got, code, tc.want, tc.code)
		}
	}
}

// TestAmount (AK 3).
func TestAmount(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want int64
		code string
	}{
		{"1.234,56", 123456, ""},
		{"1234,56", 123456, ""},
		{"1234.56", 123456, ""},
		{"1,234.56", 123456, ""},
		{"1.234.567,8", 123456780, ""},
		{"1.234.567", 123456700, ""},
		{"50", 5000, ""},
		{"50 €", 5000, ""},
		{"€50", 5000, ""},
		{"50 EUR", 5000, ""},
		{"50,5 eur", 5050, ""},
		{"0,01", 1, ""},
		{"1 234,56", 123456, ""},
		{"0", 0, CodeInvalidAmount},
		{"0,00", 0, CodeInvalidAmount},
		{"-5", 0, CodeInvalidAmount},
		{"+5", 0, CodeInvalidAmount},
		{"1,234", 0, CodeInvalidAmount},
		{"12,345", 0, CodeInvalidAmount},
		{"1,2345", 0, CodeInvalidAmount},
		{"1.234", 0, CodeAmbiguousAmount},
		{"12.345", 0, CodeAmbiguousAmount},
		{"1234.567", 0, CodeInvalidAmount},
		{"0.123", 0, CodeInvalidAmount},
		{"1.23.4", 0, CodeInvalidAmount},
		{"1,234,56", 0, CodeInvalidAmount},
		{"1.234.56", 0, CodeInvalidAmount},
		{"50,", 0, CodeInvalidAmount},
		{"fünfzig", 0, CodeInvalidAmount},
		{"=1+1", 0, CodeInvalidAmount},
		{"€", 0, CodeInvalidAmount},
		{"9999999999999", 0, CodeInvalidAmount},
		{"", 0, CodeRequired},
	} {
		got, code := ParseAmount(tc.in)
		if got != tc.want || code != tc.code {
			t.Errorf("%q: %d %q, want %d %q", tc.in, got, code, tc.want, tc.code)
		}
	}
}

// TestMethodYesNo (AK 3).
func TestMethodYesNo(t *testing.T) {
	for in, want := range map[string]string{"Überweisung": "TRANSFER", "transfer": "TRANSFER", "Lastschrift": "DEBIT", "DEBIT": "DEBIT",
		"bar": "CASH", "Cash": "CASH", "sonstige": "OTHER", "other": "OTHER",
		"Bareinzahlung": "BANK_DEPOSIT", "bank deposit": "BANK_DEPOSIT", "Scheck": "!invalid", "": "!required"} {
		got, code := ParseMethod(in)
		if (code == "" && got != want) || (code != "" && "!"+code != want) {
			t.Errorf("%q: %q %q, want %q", in, got, code, want)
		}
	}
	for in, want := range map[string]string{"ja": "true", "Yes": "true", "x": "true", "X": "true", "nein": "false", "NO": "false",
		"": "nil", " ": "nil", "vielleicht": "invalid", "1": "invalid"} {
		got, code := ParseYesNo(in)
		s := code
		if code == "" {
			s = "nil"
			if got != nil {
				s = fmt.Sprint(*got)
			}
		}
		if s != want {
			t.Errorf("%q: %s, want %s", in, s, want)
		}
	}
}

// TestCells: formulas, control characters, lengths and the errors of a
// row (AK 3).
func TestCells(t *testing.T) {
	for _, tc := range []struct {
		name, row string
		errs      []CellError
	}{
		{"valid", "Erika;Weg 1;09111;Chemnitz;de;Jugend;01.02.2026;5;bar;nein;", nil},
		{"hyperlink", "\"=HYPERLINK(\"\"x\"\")\";;;;;;01.02.2026;5;bar;;", []CellError{{FieldName, CodeFormula}}},
		{"plus", "+1;;;;;;01.02.2026;5;bar;;", []CellError{{FieldName, CodeFormula}}},
		{"at", "Erika;@x;;;;;01.02.2026;5;bar;;", []CellError{{FieldStreet, CodeFormula}}},
		{"space before =", "Erika;;;;; =x;01.02.2026;5;bar;;", []CellError{{FieldEarmark, CodeFormula}}},
		{"minus", "Erika;;;;;-x;01.02.2026;5;bar;;", []CellError{{FieldEarmark, CodeFormula}}},
		{"tab", "Erika;;;;;\"\tx\";01.02.2026;5;bar;;", []CellError{{FieldEarmark, CodeFormula}}},
		{"CR", "Erika;;;;;\"\rx\";01.02.2026;5;bar;;", []CellError{{FieldEarmark, CodeFormula}}},
		{"no-break space before =", "\u00a0=x;;;;;;01.02.2026;5;bar;;", []CellError{{FieldName, CodeFormula}}},
		{"line feed before =", "\"\n=x\";;;;;;01.02.2026;5;bar;;", []CellError{{FieldName, CodeFormula}}},
		{"line feed before hyperlink", "\"\n=HYPERLINK(\"\"x\"\")\";;;;;;01.02.2026;5;bar;;", []CellError{{FieldName, CodeFormula}}},
		{"vertical tab before @", "Erika;\v@x;;;;;01.02.2026;5;bar;;", []CellError{{FieldStreet, CodeFormula}}},
		{"form feed before +", "Erika;;;\f+x;;;01.02.2026;5;bar;;", []CellError{{FieldCity, CodeFormula}}},
		{"next line before -", "Erika;;;;;\u0085-x;01.02.2026;5;bar;;", []CellError{{FieldEarmark, CodeFormula}}},
		{"ideographic space before @", "\u3000@x;;;;;;01.02.2026;5;bar;;", []CellError{{FieldName, CodeFormula}}},
		{"bidi control", "Er‮ika;;;;;;01.02.2026;5;bar;;", []CellError{{FieldName, CodeInvalid}}},
		{"line break", "\"Er\nika\";;;;;;01.02.2026;5;bar;;", []CellError{{FieldName, CodeInvalid}}},
		{"name too long", strings.Repeat("x", 101) + ";;;;;;01.02.2026;5;bar;;", []CellError{{FieldName, CodeTooLong}}},
		{"postcode too long", "Erika;Weg;12345678901;Ort;;;01.02.2026;5;bar;;", []CellError{{FieldPostcode, CodeTooLong}}},
		{"country", "Erika;Weg;1;Ort;D1;;01.02.2026;5;bar;;", []CellError{{FieldCountry, CodeInvalid}}},
		{"all wrong", "Erika;;;;;;31.02.2026;1.234;Scheck;vielleicht;x", []CellError{{FieldDate, CodeInvalid}, {FieldAmount, CodeAmbiguousAmount},
			{FieldMethod, CodeInvalid}, {FieldConsideration, CodeInvalid}}},
		{"missing", "Erika;;;;;;;;;;", []CellError{{FieldDate, CodeRequired}, {FieldAmount, CodeRequired}, {FieldMethod, CodeRequired}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows, err := Parse([]byte("Name;Straße;PLZ;Ort;Land;Zweck;Datum;Betrag;Zahlart;Gegenleistung;Pflichtzahlung\n" + tc.row + "\n"))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(rows[0].Errors, tc.errs) {
				t.Fatalf("errors %v, want %v", rows[0].Errors, tc.errs)
			}
		})
	}
	rows, _ := Parse([]byte("Name;Straße;PLZ;Ort;Land;Zweck;Datum;Betrag;Zahlart;Gegenleistung;Pflichtzahlung\n Erika ;Weg 1;09111;Chemnitz;at;Jugend;01.02.2026;5;bar;nein;x\n"))
	r := rows[0]
	if r.Name != "Erika" || r.Country != "AT" || r.Earmark != "Jugend" || *r.Consideration || !*r.MemberObligation || r.Method != "CASH" ||
		r.AmountCents != 500 || !r.HasAddress() {
		t.Fatalf("%+v", r)
	}
}

func TestDigest(t *testing.T) {
	if d := Digest([]byte("abc")); d != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatal(d)
	}
}

// TestExample: the example file of the README reads without errors.
func TestExample(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "import-beispiel.csv"))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 6 {
		t.Fatalf("%d rows", len(rows))
	}
	for _, r := range rows {
		if len(r.Errors) > 0 {
			t.Errorf("line %d: %v", r.Line, r.Errors)
		}
	}
	if rows[2].AmountCents != 125000 || rows[5].Country != "AT" || !*rows[5].Consideration {
		t.Fatalf("%+v %+v", rows[2], rows[5])
	}
}
