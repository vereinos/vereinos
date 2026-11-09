package clubimport

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestReadCSV(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		sep     rune
		wantSep rune
		header  []string
		rows    string
	}{
		{"semicolon", "Vorname;Nachname;Eintritt\nErika;Muster;01.02.2020\n", 0, ';', []string{"Vorname", "Nachname", "Eintritt"},
			"[{2 [Erika Muster 01.02.2020]}]"},
		{"comma", "given_name,family_name\r\nErika,Muster\r\n", 0, ',', []string{"given_name", "family_name"}, "[{2 [Erika Muster]}]"},
		{"tab", "Vorname\tNachname\nErika\tMuster, Dr.\n", 0, '\t', []string{"Vorname", "Nachname"}, "[{2 [Erika Muster, Dr.]}]"},
		{"separator inside quotes does not count", "\"a,b,c\";x\n1;2\n", 0, ';', []string{"a,b,c", "x"}, "[{2 [1 2]}]"},
		{"given separator", "a;b,c\n1;2,3\n", ',', ',', []string{"a;b", "c"}, "[{2 [1;2 3]}]"},
		{"one column", "Name\nErika\n", 0, ';', []string{"Name"}, "[{2 [Erika]}]"},
		{"byte order mark", "\ufeffgiven_name;family_name\nErika;Muster\n", 0, ';', []string{"given_name", "family_name"}, "[{2 [Erika Muster]}]"},
		{"Windows-1252", "Vorname;Nachname\nJ\xfcrgen;M\xfcller \x80\n", 0, ';', []string{"Vorname", "Nachname"}, "[{2 [Jürgen Müller €]}]"},
		{"line break in quotes", "Vorname;Nachname\n\"Erika\nAnna\";Muster\nMax;Muster\n", 0, ';', []string{"Vorname", "Nachname"},
			"[{2 [Erika\nAnna Muster]} {4 [Max Muster]}]"},
		{"empty rows are left out", "Vorname;Nachname\n\nErika;Muster\n;\n  ; \n\nMax;Muster", 0, ';', []string{"Vorname", "Nachname"},
			"[{3 [Erika Muster]} {7 [Max Muster]}]"},
		{"header trimmed, short and long rows", " Vorname ;Nachname;\nErika\nMax;Muster;x;y\n", 0, ';', []string{"Vorname", "Nachname", ""},
			"[{2 [Erika]} {3 [Max Muster x y]}]"},
		{"header only", "Vorname;Nachname\n", 0, ';', []string{"Vorname", "Nachname"}, "[]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tab, err := ReadCSV([]byte(tt.data), tt.sep)
			if err != nil {
				t.Fatal(err)
			}
			if tab.Sep != tt.wantSep || fmt.Sprintf("%q", tab.Header) != fmt.Sprintf("%q", tt.header) {
				t.Fatalf("sep %q header %q, want %q %q", tab.Sep, tab.Header, tt.wantSep, tt.header)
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

func TestReadCSVRefuses(t *testing.T) {
	many := func(n int) string { return "Vorname;Nachname\n" + strings.Repeat("Erika;Muster\n", n) }
	tests := []struct {
		name string
		data string
		code string
		line int
	}{
		{"empty", "", CodeEmptyFile, 0},
		{"only byte order mark", "\ufeff", CodeEmptyFile, 0},
		{"too many rows", many(MaxRows + 1), CodeTooManyRows, 0},
		{"too many columns", strings.Repeat("a;", MaxColumns) + "b\n", CodeTooManyColumns, 1},
		{"too many cells in a row", "a;b\n" + strings.Repeat("x;", MaxColumns) + "y\n", CodeTooManyColumns, 2},
		{"header too long", strings.Repeat("ä", MaxHeader+1) + ";b\n", CodeHeaderTooLong, 1},
		{"header twice", "Name;Vorname;Name\n", CodeDuplicateHeader, 1},
		{"bare quote", "a;b\nx;\"y\"z\n", CodeInvalidCSV, 2},
		{"open quote", "a;b\nx;\"y\n", CodeInvalidCSV, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ReadCSV([]byte(tt.data), 0)
			var ferr *FileError
			if !errors.As(err, &ferr) || ferr.Code != tt.code || ferr.Line != tt.line {
				t.Fatalf("err = %v, want %s in line %d", err, tt.code, tt.line)
			}
		})
	}
	if _, err := ReadCSV([]byte(many(MaxRows)), 0); err != nil {
		t.Fatalf("%d rows refused: %v", MaxRows, err)
	}
}
