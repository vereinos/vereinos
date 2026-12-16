package api

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/importcsv"
)

// TestImportUIProbes pins the two answers the import wizard of the UI
// (F2b-ii) builds on, against the real handler and the sample file: a
// first preview with columns the file lacks answers 422 column_missing
// with the header of the file, for every header line (field names one
// of the missing columns, which one is not fixed); a preview with the
// account column and only a placeholder for its texts ({"": <account>},
// which matches only an empty cell, never a text of values) answers 200
// with the texts of the columns account and category. Neither writes.
func TestImportUIProbes(t *testing.T) {
	b := newImportBooks(t)
	b.openings()
	file := sampleFile(t, "kassenbuch-2025.csv")
	before := b.tables()

	probe := importcsv.Mapping{HeaderLine: 2, Decimal: ",", AccountID: b.cash.ID,
		Columns: importcsv.Columns{Date: "vos:date", Text: "vos:text", Amount: "vos:amount"}}
	for _, tc := range []struct {
		line  int
		first string
		n     int
	}{{1, "Kassenbuch 2025 – Musterverein e. V.", 8}, {2, "Datum", 8}} {
		probe.HeaderLine = tc.line
		w := b.previewAt(b.kasse, 2025, file, probe, nil)
		wantError(t, w, http.StatusUnprocessableEntity, "invalid_file")
		var got struct {
			Code    string   `json:"code"`
			Field   string   `json:"field"`
			Columns []string `json:"columns"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if got.Code != "column_missing" || got.Field == "" || len(got.Columns) != tc.n || got.Columns[0] != tc.first {
			t.Fatalf("header line %d: %+v", tc.line, got)
		}
	}

	interim := importcsv.Mapping{HeaderLine: 2, Decimal: ",",
		Columns:  importcsv.Columns{Date: "Datum", Text: "Text", Income: "Einnahme", Expense: "Ausgabe", Account: "Konto", Category: "Kategorie"},
		Accounts: map[string]string{"": b.cash.ID}}
	p := b.preview(file, interim, nil)
	var accounts []string
	for _, v := range p.Values.Accounts {
		accounts = append(accounts, v.Value)
	}
	if !slices.Equal(accounts, []string{"Bank", "Kasse"}) || len(p.Values.Categories) != 12 || p.Ready || p.ErrorCount == 0 || len(p.Columns) != 8 {
		t.Fatalf("interim preview %+v", p.Values)
	}
	if after := b.tables(); after != before {
		t.Fatal("a probe wrote")
	}
}
