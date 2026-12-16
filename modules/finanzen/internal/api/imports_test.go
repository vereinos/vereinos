package api

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/importcsv"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
	"github.com/vereinos/vereinos/sdk/vosconform/conformtest"
)

// The balances of the sample kassenbuch-2025.csv (F1c).
const (
	sampleCashOpening = 31_240
	sampleBankOpening = 487_015
	sampleCashEnd     = 58_596
	sampleBankEnd     = 967_305
)

// importBooks is a module with 2025 open, the cash box K and the bank
// account B with the openings of the sample, and its categories by name.
type importBooks struct {
	*env
	kasse      *http.Cookie
	cash, bank store.Account
	cats       map[string]string
}

func newImportBooks(t *testing.T) importBooks {
	t.Helper()
	return newImportBooksAt(t, newEnv(t, "2026-11-25"))
}

func newImportBooksAt(t *testing.T, e *env) importBooks {
	t.Helper()
	b := importBooks{env: e, kasse: e.signIn("sub-kasse", allRights...), cats: map[string]string{}}
	e.openYears(b.kasse, 2025, 2025)
	b.cash = e.createAccount(b.kasse, map[string]any{"code": "K", "name": "Barkasse", "kind": "CASH", "cash_mode": "LEDGER"})
	b.bank = e.createAccount(b.kasse, map[string]any{"code": "B", "name": "Girokonto", "kind": "BANK"})
	for i, c := range []struct{ name, dir, area string }{
		{"Mitgliedsbeiträge", "IN", "IDEELL"}, {"Spenden", "IN", "IDEELL"}, {"Zuschüsse", "IN", "IDEELL"}, {"Sommerfest Einnahmen", "IN", "ZB"},
		{"Miete", "OUT", "IDEELL"}, {"Bürobedarf", "OUT", "IDEELL"}, {"Kontoführung", "OUT", "IDEELL"}, {"Versicherung", "OUT", "IDEELL"},
		{"Sommerfest Ausgaben", "OUT", "ZB"}, {"Übungsleiter", "OUT", "IDEELL"}, {"Veranstaltungen", "OUT", "IDEELL"}, {"Rücklastschriften", "OUT", "IDEELL"},
	} {
		w := e.do(b.kasse, "POST", "/api/categories", map[string]any{"key": fmt.Sprintf("imp%d", i), "name_de": c.name, "direction": c.dir, "default_area": c.area})
		mustStatus(t, w, http.StatusCreated)
		b.cats[c.name] = decodeBody[store.Category](t, w).ID
	}
	return b
}

func (b importBooks) openings() {
	b.t.Helper()
	mustStatus(b.t, b.do(b.kasse, "PUT", "/api/accounts/"+b.cash.ID+"/opening/2025", map[string]any{"amount_cents": sampleCashOpening}), http.StatusOK)
	mustStatus(b.t, b.do(b.kasse, "PUT", "/api/accounts/"+b.bank.ID+"/opening/2025", map[string]any{"amount_cents": sampleBankOpening}), http.StatusOK)
}

func sampleFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "importcsv", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func (b importBooks) categories(transfer importcsv.Target) map[string]importcsv.Target {
	m := map[string]importcsv.Target{"Umbuchung": transfer}
	for name, id := range b.cats {
		if name != "Rücklastschriften" {
			m[name] = importcsv.Target{CategoryID: id}
		}
	}
	return m
}

// mapping is the mapping of kassenbuch-2025.csv: the sum skipped, the
// returned debit of line 27 on an expense category.
func (b importBooks) mapping() importcsv.Mapping {
	return importcsv.Mapping{HeaderLine: 2, Decimal: ",",
		Columns:    importcsv.Columns{Date: "Datum", Text: "Text", Income: "Einnahme", Expense: "Ausgabe", Account: "Konto", Category: "Kategorie", DocNo: "Beleg-Nr."},
		Accounts:   map[string]string{"Kasse": b.cash.ID, "Bank": b.bank.ID},
		Categories: b.categories(importcsv.Target{Transfer: &importcsv.Transfer{}}),
		Lines: []importcsv.LineTarget{{Lines: []int{72}, Target: importcsv.Target{Skip: true}},
			{Lines: []int{27}, Target: importcsv.Target{CategoryID: b.cats["Rücklastschriften"]}}},
	}
}

// utf8Mapping is the mapping of kassenbuch-2025-utf8.csv.
func (b importBooks) utf8Mapping() importcsv.Mapping {
	return importcsv.Mapping{Decimal: ".",
		Columns:    importcsv.Columns{Date: "Datum", Text: "Buchungstext", Amount: "Betrag", Account: "Konto", Category: "Kategorie", DocNo: "Beleg"},
		Accounts:   map[string]string{"Kasse": b.cash.ID, "Bank": b.bank.ID},
		Categories: b.categories(importcsv.Target{Transfer: &importcsv.Transfer{}}),
		Lines: []importcsv.LineTarget{{Lines: []int{70}, Target: importcsv.Target{Skip: true}},
			{Lines: []int{26}, Target: importcsv.Target{CategoryID: b.cats["Rücklastschriften"]}}},
	}
}

func (b importBooks) ends(cash, bank int64) map[string]int64 {
	return map[string]int64{b.cash.ID: cash, b.bank.ID: bank}
}

type previewBody struct {
	Digest          string                `json:"digest"`
	FileSHA256      string                `json:"file_sha256"`
	Columns         []string              `json:"columns"`
	Values          importcsv.Values      `json:"values"`
	Items           []importcsv.Item      `json:"items"`
	Skipped         []importcsv.Skipped   `json:"skipped"`
	Errors          []importcsv.RowError  `json:"errors"`
	ErrorCount      int                   `json:"error_count"`
	Accounts        []store.ImportAccount `json:"accounts"`
	AlreadyImported *store.ImportRef      `json:"already_imported"`
	Ready           bool                  `json:"ready"`
	Notice          string                `json:"notice"`
}

func (b importBooks) previewAt(cookie *http.Cookie, year int, file []byte, m importcsv.Mapping, ends map[string]int64) *httptest.ResponseRecorder {
	b.t.Helper()
	body := map[string]any{"file": file, "mapping": m}
	if ends != nil {
		body["end_balances"] = ends
	}
	return b.do(cookie, "POST", fmt.Sprintf("/api/years/%d/imports/preview", year), body)
}

// preview answers 200 or fails the test.
func (b importBooks) preview(file []byte, m importcsv.Mapping, ends map[string]int64) previewBody {
	b.t.Helper()
	w := b.previewAt(b.kasse, 2025, file, m, ends)
	mustStatus(b.t, w, http.StatusOK)
	return decodeBody[previewBody](b.t, w)
}

func (b importBooks) commitAt(cookie *http.Cookie, year int, file []byte, m importcsv.Mapping, ends map[string]int64, digest string) *httptest.ResponseRecorder {
	b.t.Helper()
	return b.do(cookie, "POST", fmt.Sprintf("/api/years/%d/imports", year),
		map[string]any{"file": file, "mapping": m, "end_balances": ends, "digest": digest})
}

func (b importBooks) commit(file []byte, m importcsv.Mapping, ends map[string]int64, digest string) *httptest.ResponseRecorder {
	b.t.Helper()
	return b.commitAt(b.kasse, 2025, file, m, ends, digest)
}

// count is a number of the database.
func (b importBooks) count(q string, args ...any) int64 {
	b.t.Helper()
	return b.query(q, args...).(int64)
}

// tables is every row of every table of the database as text, to prove
// that nothing changed.
func (e *env) tables() string {
	e.t.Helper()
	db, err := sql.Open("sqlite", e.path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		e.t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT name FROM sqlite_schema WHERE type = 'table' ORDER BY name`)
	if err != nil {
		e.t.Fatal(err)
	}
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			e.t.Fatal(err)
		}
		names = append(names, n)
	}
	rows.Close()
	h := sha256.New()
	for _, n := range names {
		r, err := db.Query(`SELECT * FROM "` + n + `" ORDER BY 1`)
		if err != nil {
			e.t.Fatal(err)
		}
		cols, _ := r.Columns()
		for r.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := r.Scan(ptrs...); err != nil {
				e.t.Fatal(err)
			}
			fmt.Fprintf(h, "%s %v\n", n, vals)
		}
		r.Close()
	}
	return hex.EncodeToString(h.Sum(nil))
}

func hasError(errs []importcsv.RowError, line int, field, code string) bool {
	for _, e := range errs {
		if e.Line == line && e.Field == field && e.Code == code {
			return true
		}
	}
	return false
}

// TestImportGolden: the sample with the openings and closing balances of
// the cash box and the bank: a preview writes nothing, the commit books
// 53 entries of one import in order of day, the chain holds, the audit
// has one IMPORT_DONE and 53 ENTRY_BOOKED/IMPORT; the same file again is
// already_imported, the UTF-8 file of the same data end_balance_mismatch
// (AK 2, 5, 7, 10).
func TestImportGolden(t *testing.T) {
	b := newImportBooks(t)
	b.openings()
	file := sampleFile(t, "kassenbuch-2025.csv")
	before := b.tables()
	p := b.preview(file, b.mapping(), b.ends(sampleCashEnd, sampleBankEnd))
	if after := b.tables(); after != before {
		t.Fatal("the preview wrote")
	}
	if !p.Ready || len(p.Items) != 53 || p.ErrorCount != 0 || len(p.Errors) != 0 || p.Notice != "r16" || p.AlreadyImported != nil ||
		len(p.Skipped) != 15 || p.Columns[7] != "Bestand" || len(p.Values.Categories) != 12 {
		t.Fatalf("preview %+v", p)
	}
	sum := sha256.Sum256(file)
	if p.FileSHA256 != hex.EncodeToString(sum[:]) || len(p.Digest) != 64 {
		t.Fatalf("digest %s %s", p.FileSHA256, p.Digest)
	}
	for _, a := range p.Accounts {
		want := map[string][2]int64{b.cash.ID: {sampleCashOpening, sampleCashEnd}, b.bank.ID: {sampleBankOpening, sampleBankEnd}}[a.AccountID]
		if a.OpeningCents == nil || *a.OpeningCents != want[0] || a.BalanceAfterCents != want[1] || a.DifferenceCents == nil || *a.DifferenceCents != 0 ||
			a.ExistingCount != 0 || !a.Required {
			t.Fatalf("account %+v", a)
		}
	}
	for _, it := range p.Items {
		switch {
		case it.Line == 27 && (it.Rule != importcsv.RuleLines || it.Area != "IDEELL" || it.Kind != "OUT"):
			t.Fatalf("line 27 %+v", it)
		case it.Line == 39 && it.Area != "ZB":
			t.Fatalf("default area %+v", it)
		}
	}
	audits := b.count(`SELECT count(*) FROM audit_log`)

	w := b.commit(file, b.mapping(), b.ends(sampleCashEnd, sampleBankEnd), p.Digest)
	mustStatus(t, w, http.StatusCreated)
	res := decodeBody[struct {
		ImportID  string `json:"import_id"`
		Entries   int    `json:"entries"`
		Transfers int    `json:"transfers"`
		Skipped   int    `json:"skipped"`
	}](t, w)
	if res.Entries != 53 || res.Transfers != 3 || res.Skipped != 15 || len(res.ImportID) != 36 {
		t.Fatalf("commit %+v", res)
	}
	if n := b.count(`SELECT count(*) FROM entries WHERE source = 'IMPORT' AND import_id = ? AND late = 0 AND year = 2025`, res.ImportID); n != 53 {
		t.Fatalf("%d entries", n)
	}
	if n := b.count(`SELECT count(*) FROM entries`); n != 53 {
		t.Fatalf("%d entries in all", n)
	}
	// Numbers without gaps per account, in order of day.
	for _, a := range []store.Account{b.cash, b.bank} {
		list := decodeBody[struct {
			Entries []store.Entry `json:"entries"`
		}](t, b.do(b.kasse, "GET", "/api/entries?account_id="+a.ID+"&year=2025&limit=500", nil)).Entries
		last := ""
		for i, e := range list {
			if e.Number != i+1 || e.BookedOn < last || e.Late || e.Source != store.SourceImport {
				t.Fatalf("%s entry %d: %+v", a.Code, i, e)
			}
			last = e.BookedOn
			if !regexp.MustCompile(`\(Beleg alt 2025-0[0-5][0-9]\)$`).MatchString(e.Text) {
				t.Fatalf("text %q", e.Text)
			}
		}
		if len(list) == 0 {
			t.Fatal("no entries")
		}
	}
	chain := decodeBody[store.ChainResult](t, b.do(b.kasse, "GET", "/api/years/2025/chain", nil))
	if chain.State != store.ChainComplete || chain.Count != 53 {
		t.Fatalf("chain %+v", chain)
	}
	if n := b.count(`SELECT count(*) FROM audit_log WHERE action = 'IMPORT_DONE' AND detail = 'IMPORT' AND object_id = ? AND sub = 'sub-kasse'`, res.ImportID); n != 1 {
		t.Fatalf("IMPORT_DONE %d", n)
	}
	if n := b.count(`SELECT count(*) FROM audit_log WHERE action = 'ENTRY_BOOKED' AND detail = 'IMPORT'`); n != 53 {
		t.Fatalf("ENTRY_BOOKED %d", n)
	}
	if n := b.count(`SELECT count(*) FROM audit_log`); n != audits+54 {
		t.Fatalf("audit rows %d after %d", n, audits)
	}
	if n := b.count(`SELECT count(*) FROM imports WHERE id = ? AND year = 2025 AND file_sha256 = ? AND row_count = 68 AND entry_count = 53
		AND skipped_count = 15 AND created_by_sub = 'sub-kasse' AND retain_until = '2035-12-31'`, res.ImportID, p.FileSHA256); n != 1 {
		t.Fatal("imports row")
	}

	// The same file again.
	again := b.preview(file, b.mapping(), b.ends(sampleCashEnd, sampleBankEnd))
	if again.Ready || again.AlreadyImported == nil || again.AlreadyImported.ImportID != res.ImportID {
		t.Fatalf("preview again %+v", again.AlreadyImported)
	}
	w = b.commit(file, b.mapping(), b.ends(sampleCashEnd, sampleBankEnd), p.Digest)
	wantError(t, w, http.StatusConflict, "already_imported")
	if !strings.Contains(w.Body.String(), res.ImportID) {
		t.Fatal(w.Body.String())
	}
	// The same data as UTF-8: the balances would double.
	utf := sampleFile(t, "kassenbuch-2025-utf8.csv")
	u := b.preview(utf, b.utf8Mapping(), b.ends(sampleCashEnd, sampleBankEnd))
	if u.Ready || len(u.Items) != 53 || u.ErrorCount != 0 {
		t.Fatalf("utf8 %+v", u)
	}
	w = b.commit(utf, b.utf8Mapping(), b.ends(sampleCashEnd, sampleBankEnd), u.Digest)
	wantError(t, w, http.StatusUnprocessableEntity, "end_balance_mismatch")
	if n := b.count(`SELECT count(*) FROM entries`); n != 53 || b.count(`SELECT count(*) FROM imports`) != 1 {
		t.Fatal("something added")
	}
	list := b.do(b.kasse, "GET", "/api/years/2025/imports", nil)
	mustStatus(t, list, http.StatusOK)
	if !strings.Contains(list.Body.String(), res.ImportID) || strings.Contains(list.Body.String(), "sub-kasse") {
		t.Fatal(list.Body.String())
	}
}

// TestImportSameItems: both sample files give the same items in the
// preview, and line 27 is category_direction until a line target moves
// it to an expense category (AK 2, 5).
func TestImportSameItems(t *testing.T) {
	b := newImportBooks(t)
	b.openings()
	a := b.preview(sampleFile(t, "kassenbuch-2025.csv"), b.mapping(), b.ends(sampleCashEnd, sampleBankEnd))
	u := b.preview(sampleFile(t, "kassenbuch-2025-utf8.csv"), b.utf8Mapping(), b.ends(sampleCashEnd, sampleBankEnd))
	for i := range u.Items {
		u.Items[i].Line++
		if u.Items[i].PairLine > 0 {
			u.Items[i].PairLine++
		}
	}
	if fmt.Sprint(a.Items) != fmt.Sprint(u.Items) || !u.Ready {
		t.Fatalf("items differ")
	}
	m := b.mapping()
	m.Lines = m.Lines[:1]
	p := b.preview(sampleFile(t, "kassenbuch-2025.csv"), m, b.ends(sampleCashEnd, sampleBankEnd))
	if p.Ready || fmt.Sprint(p.Errors) != "[{27 target category_direction }]" || len(p.Items) != 52 {
		t.Fatalf("errors %v", p.Errors)
	}
	wantError(t, b.commit(sampleFile(t, "kassenbuch-2025.csv"), m, b.ends(sampleCashEnd, sampleBankEnd), p.Digest),
		http.StatusUnprocessableEntity, "import_invalid")
}

// TestImportErrorFile: the preview of kassenbuch-fehler.csv names exactly
// the errors of lines 3 to 10, lists lines 2 and 11 and is not ready
// (AK 4).
func TestImportErrorFile(t *testing.T) {
	b := newImportBooks(t)
	b.openings()
	m := importcsv.Mapping{Decimal: ",",
		Columns:    importcsv.Columns{Date: "Datum", Text: "Text", Income: "Einnahme", Expense: "Ausgabe", Account: "Konto", Category: "Kategorie", DocNo: "Beleg-Nr."},
		Accounts:   map[string]string{"Kasse": b.cash.ID, "Bank": b.bank.ID},
		Categories: map[string]importcsv.Target{"Spenden": {CategoryID: b.cats["Spenden"]}, "Miete": {CategoryID: b.cats["Miete"]}, "Bürobedarf": {CategoryID: b.cats["Bürobedarf"]}, "Zinsen": {CategoryID: b.cats["Zuschüsse"]}},
	}
	p := b.preview(sampleFile(t, "kassenbuch-fehler.csv"), m, map[string]int64{b.cash.ID: sampleCashOpening + 2_700})
	want := "[{3 date date_missing } {4 date wrong_year } {5 expense invalid_amount } {6 amount both_amounts } {7 account unknown_account } {8 text formula } {9 target unmapped } {10 date date_missing }]"
	if got := fmt.Sprint(p.Errors); got != want || p.ErrorCount != 8 || p.Ready {
		t.Fatalf("errors\n%s\n%s", got, want)
	}
	if len(p.Items) != 2 || p.Items[0].Line != 2 || p.Items[1].Line != 11 {
		t.Fatalf("items %+v", p.Items)
	}
	w := b.commit(sampleFile(t, "kassenbuch-fehler.csv"), m, map[string]int64{b.cash.ID: sampleCashOpening + 2_700}, p.Digest)
	wantError(t, w, http.StatusUnprocessableEntity, "import_invalid")
	if !strings.Contains(w.Body.String(), `"error_count":8`) || b.count(`SELECT count(*) FROM entries`) != 0 {
		t.Fatal(w.Body.String())
	}
}

// TestImportBalances: one cent off is difference_cents 1 and
// end_balance_mismatch with nothing written; a missing opening or end
// balance is an error of the account (AK 8).
func TestImportBalances(t *testing.T) {
	b := newImportBooks(t)
	file := sampleFile(t, "kassenbuch-2025.csv")
	mustStatus(t, b.do(b.kasse, "PUT", "/api/accounts/"+b.bank.ID+"/opening/2025", map[string]any{"amount_cents": sampleBankOpening}), http.StatusOK)
	p := b.preview(file, b.mapping(), map[string]int64{b.bank.ID: sampleBankEnd})
	if p.Ready || !hasError(p.Errors, 0, "opening", "opening_missing") || !hasError(p.Errors, 0, "end_balance", "end_balance_missing") || len(p.Errors) != 2 {
		t.Fatalf("errors %+v", p.Errors)
	}
	for _, e := range p.Errors {
		if e.AccountID != b.cash.ID {
			t.Fatalf("account %+v", e)
		}
	}
	mustStatus(t, b.do(b.kasse, "PUT", "/api/accounts/"+b.cash.ID+"/opening/2025", map[string]any{"amount_cents": sampleCashOpening}), http.StatusOK)
	before := b.tables()
	p = b.preview(file, b.mapping(), b.ends(sampleCashEnd-1, sampleBankEnd))
	var diff int64 = -99
	for _, a := range p.Accounts {
		if a.AccountID == b.cash.ID && a.DifferenceCents != nil {
			diff = *a.DifferenceCents
		}
	}
	if p.Ready || diff != 1 || len(p.Errors) != 0 {
		t.Fatalf("preview %+v %d", p.Accounts, diff)
	}
	w := b.commit(file, b.mapping(), b.ends(sampleCashEnd-1, sampleBankEnd), p.Digest)
	wantError(t, w, http.StatusUnprocessableEntity, "end_balance_mismatch")
	if !strings.Contains(w.Body.String(), `"difference_cents":1`) || b.tables() != before {
		t.Fatalf("written: %s", w.Body.String())
	}
	// A stated balance of an account that does not exist.
	p = b.preview(file, b.mapping(), map[string]int64{b.cash.ID: sampleCashEnd, b.bank.ID: sampleBankEnd, "nope": 1})
	if !hasError(p.Errors, 0, "end_balance", "unknown_account") {
		t.Fatalf("errors %+v", p.Errors)
	}
}

// TestImportPerAccount: one file per account: the cash box with the bank
// as counter account of its transfers, then the bank with the other
// halves skipped; the balances of both hold (AK 6).
func TestImportPerAccount(t *testing.T) {
	b := newImportBooks(t)
	b.openings()
	split := func(account string) []byte {
		var out [][]byte
		for i, line := range bytes.SplitAfter(sampleFile(t, "kassenbuch-2025.csv"), []byte("\r\n")) {
			cells := bytes.Split(line, []byte(";"))
			if i < 2 || (len(cells) > 4 && string(cells[4]) == account) {
				out = append(out, line)
			}
		}
		return bytes.Join(out, nil)
	}
	m := b.mapping()
	m.Lines = nil
	m.Patterns = []importcsv.Pattern{{Contains: "Rücklastschrift", Target: importcsv.Target{CategoryID: b.cats["Rücklastschriften"]}}}
	m.Categories = b.categories(importcsv.Target{Transfer: &importcsv.Transfer{CounterAccountID: b.bank.ID}})
	cash := split("Kasse")
	unpaired := b.mapping()
	unpaired.Lines = nil
	p := b.preview(cash, unpaired, map[string]int64{b.cash.ID: sampleCashEnd})
	if p.Ready || len(p.Errors) != 3 {
		t.Fatalf("errors %+v", p.Errors)
	}
	for _, e := range p.Errors {
		if e.Code != "transfer_unpaired" {
			t.Fatalf("errors %+v", p.Errors)
		}
	}
	p = b.preview(cash, m, map[string]int64{b.cash.ID: sampleCashEnd})
	if !p.Ready {
		t.Fatalf("cash %+v %+v", p.Errors, p.Accounts)
	}
	mustStatus(t, b.commit(cash, m, map[string]int64{b.cash.ID: sampleCashEnd}, p.Digest), http.StatusCreated)
	m.Categories = b.categories(importcsv.Target{Skip: true})
	bank := split("Bank")
	p = b.preview(bank, m, map[string]int64{b.bank.ID: sampleBankEnd})
	if !p.Ready || len(p.Accounts) != 1 || p.Accounts[0].ExistingCount != 3 {
		t.Fatalf("bank %+v %+v", p.Errors, p.Accounts)
	}
	mustStatus(t, b.commit(bank, m, map[string]int64{b.bank.ID: sampleBankEnd}, p.Digest), http.StatusCreated)
	if n := b.count(`SELECT count(*) FROM entries`); n != 53 || b.count(`SELECT count(*) FROM imports`) != 2 {
		t.Fatalf("%d entries", n)
	}
	if n := b.count(`SELECT count(*) FROM entries WHERE kind IN ('TRANSFER_OUT', 'TRANSFER_IN')`); n != 6 {
		t.Fatalf("%d halves", n)
	}
}

// TestImportYearLocks: a closed year, a year that is no fiscal year and
// an unconfirmed restore refuse preview and commit with 409 (AK 9).
func TestImportYearLocks(t *testing.T) {
	b := newImportBooks(t)
	b.openings()
	file := sampleFile(t, "kassenbuch-2025.csv")
	ends := b.ends(sampleCashEnd, sampleBankEnd)
	p := b.preview(file, b.mapping(), ends)
	wantError(t, b.previewAt(b.kasse, 2024, file, b.mapping(), ends), http.StatusConflict, "year_not_open")
	b.exec(`UPDATE fiscal_years SET state = 'CLOSED' WHERE year = 2025`)
	wantError(t, b.previewAt(b.kasse, 2025, file, b.mapping(), ends), http.StatusConflict, "year_closed")
	wantError(t, b.commit(file, b.mapping(), ends, p.Digest), http.StatusConflict, "year_closed")
	if b.count(`SELECT count(*) FROM entries`) != 0 {
		t.Fatal("booked")
	}

	marker := filepath.Join(t.TempDir(), "restored")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	r := newImportBooksAt(t, newEnvAt(t, filepath.Join(t.TempDir(), "finanzen.db"), "2026-11-25", store.Options{Key: dataKey(t, 1), RestoredAtFile: marker}))
	r.openings()
	if err := os.WriteFile(marker, []byte("2026-11-24T03:00:00Z\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantError(t, r.previewAt(r.kasse, 2025, file, r.mapping(), r.ends(sampleCashEnd, sampleBankEnd)), http.StatusConflict, "restore_unconfirmed")
	w := r.commit(file, r.mapping(), r.ends(sampleCashEnd, sampleBankEnd), importDigestOf(t, file, r.mapping(), 2025, r.ends(sampleCashEnd, sampleBankEnd)))
	wantError(t, w, http.StatusConflict, "restore_unconfirmed")
}

func importDigestOf(t *testing.T, file []byte, m importcsv.Mapping, year int, ends map[string]int64) string {
	t.Helper()
	if err := m.Normalize(); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(file)
	return importDigest(hex.EncodeToString(sum[:]), m, year, ends)
}

// TestImportCashLocks: an inactive account, a closed cash box and a day
// before a count of an open till are errors of their rows; the sample
// with change of 150,00 instead of 600,00 leaves the cash box below 0 on
// the line of 13.06.; with four eyes on the import needs no approval and
// changes no opening, account or category (AK 9).
func TestImportCashLocks(t *testing.T) {
	b := newImportBooks(t)
	b.openings()
	file := sampleFile(t, "kassenbuch-2025.csv")
	low := bytes.ReplaceAll(file, []byte("600,00"), []byte("150,00"))
	p := b.preview(low, b.mapping(), b.ends(sampleCashEnd, sampleBankEnd))
	if p.Ready || fmt.Sprint(p.Errors) != "[{37 amount cash_negative }]" {
		t.Fatalf("errors %+v", p.Errors)
	}
	wantError(t, b.commit(low, b.mapping(), b.ends(sampleCashEnd, sampleBankEnd), p.Digest), http.StatusUnprocessableEntity, "import_invalid")

	// Four eyes on: no approval, nothing else changes.
	fe := books{env: b.env, kasse: b.kasse}
	fe.fourEyes(true)
	state := func() string {
		return fmt.Sprint(b.query(`SELECT group_concat(id || active, ',') FROM accounts`), b.query(`SELECT group_concat(amount_cents, ',') FROM opening_balances`),
			b.query(`SELECT count(*) FROM categories`), b.query(`SELECT count(*) FROM approvals`))
	}
	was := state()
	p = b.preview(file, b.mapping(), b.ends(sampleCashEnd, sampleBankEnd))
	mustStatus(t, b.commit(file, b.mapping(), b.ends(sampleCashEnd, sampleBankEnd), p.Digest), http.StatusCreated)
	if state() != was {
		t.Fatalf("changed: %s → %s", was, state())
	}

	// 2026: an open till counted on 10.11., a closed cash box, an
	// inactive account.
	c := newBooks(t)
	till := c.withTill()
	c.count(till.ID, "2026-11-10", tillOpening)
	fest := c.openFest("F1", 5_000, "2026-11-20")
	c.count(fest.Account.ID, "2026-11-20", 5_000)
	mustStatus(t, c.do(c.kasse, "POST", "/api/accounts/"+fest.Account.ID+"/close", map[string]any{"to_account_id": c.bank.ID, "day": "2026-11-20"}), http.StatusOK)
	old := c.createAccount(c.kasse, map[string]any{"code": "Z", "name": "Altes Konto", "kind": "BANK"})
	mustStatus(t, c.do(c.kasse, "PATCH", "/api/accounts/"+old.ID, map[string]any{"active": false}), http.StatusOK)
	data := []byte("Datum;Text;Betrag;Konto\n09.11.2026;Theke;5,00;T\n21.11.2026;Fest;5,00;F\n21.11.2026;Zins;5,00;Z\n21.11.2026;Spende;5,00;K\n")
	m := importcsv.Mapping{Decimal: ",", Columns: importcsv.Columns{Date: "Datum", Text: "Text", Amount: "Betrag", Account: "Konto"},
		Accounts: map[string]string{"T": till.ID, "F": fest.Account.ID, "Z": old.ID, "K": c.cash.ID},
		Patterns: []importcsv.Pattern{{Contains: "e", Target: importcsv.Target{CategoryID: c.cat.in}}, {Contains: "Zins", Target: importcsv.Target{CategoryID: c.cat.in}}}}
	ib := importBooks{env: c.env, kasse: c.kasse}
	q := ib.previewAt(c.kasse, 2026, data, m, map[string]int64{till.ID: 0, fest.Account.ID: 0, old.ID: 0, c.cash.ID: 0})
	mustStatus(t, q, http.StatusOK)
	pv := decodeBody[previewBody](t, q)
	for _, want := range []importcsv.RowError{{Line: 2, Field: "date", Code: "day_counted"}, {Line: 3, Field: "account", Code: "account_inactive"},
		{Line: 4, Field: "account", Code: "account_inactive"}} {
		if !hasError(pv.Errors, want.Line, want.Field, want.Code) {
			t.Errorf("no %+v in %+v", want, pv.Errors)
		}
	}
	if pv.Ready || len(pv.Items) != 1 || pv.Items[0].Line != 5 {
		t.Fatalf("items %+v", pv.Items)
	}
	wantError(t, ib.commitAt(c.kasse, 2026, data, m, map[string]int64{till.ID: 0, fest.Account.ID: 0, old.ID: 0, c.cash.ID: 0}, pv.Digest),
		http.StatusUnprocessableEntity, "import_invalid")
}

// TestImportStale: another file, mapping, balances or year than the
// preview is preview_stale; a commit needs digest and end_balances
// (AK 10).
func TestImportStale(t *testing.T) {
	b := newImportBooks(t)
	b.openings()
	file := sampleFile(t, "kassenbuch-2025.csv")
	ends := b.ends(sampleCashEnd, sampleBankEnd)
	p := b.preview(file, b.mapping(), ends)
	other := b.mapping()
	other.Patterns = []importcsv.Pattern{{Contains: "Hallenmiete", Target: importcsv.Target{CategoryID: b.cats["Miete"]}}}
	for name, w := range map[string]*httptest.ResponseRecorder{
		"file":     b.commit(append(append([]byte{}, file...), ' '), b.mapping(), ends, p.Digest),
		"mapping":  b.commit(file, other, ends, p.Digest),
		"balances": b.commit(file, b.mapping(), b.ends(sampleCashEnd, sampleBankEnd+1), p.Digest),
		"year":     b.commitAt(b.kasse, 2026, file, b.mapping(), ends, p.Digest),
	} {
		if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "preview_stale") {
			t.Errorf("%s: %d %s", name, w.Code, w.Body.String())
		}
	}
	wantError(t, b.do(b.kasse, "POST", "/api/years/2025/imports", map[string]any{"file": file, "mapping": b.mapping(), "end_balances": ends}),
		http.StatusBadRequest, "invalid")
	wantError(t, b.do(b.kasse, "POST", "/api/years/2025/imports", map[string]any{"file": file, "mapping": b.mapping(), "digest": p.Digest}),
		http.StatusBadRequest, "invalid")
	wantError(t, b.do(b.kasse, "POST", "/api/years/2025/imports/preview", map[string]any{"file": file, "mapping": b.mapping(), "digest": p.Digest}),
		http.StatusBadRequest, "invalid")
	wantError(t, b.do(b.kasse, "POST", "/api/years/2025/imports/preview", `{"file":"","mapping":{"columns":{"date":"D","text":"T","amount":"A"},"decimal":",","account_id":"x","extra":1}}`),
		http.StatusBadRequest, "invalid")
	if b.count(`SELECT count(*) FROM entries`) != 0 {
		t.Fatal("booked")
	}
}

// TestImportAtomic: a failure at the last booking and a timeout leave no
// entry, no row of imports and no audit row; of two commits at once
// exactly one books (AK 10).
func TestImportAtomic(t *testing.T) {
	b := newImportBooks(t)
	b.openings()
	file := sampleFile(t, "kassenbuch-2025.csv")
	ends := b.ends(sampleCashEnd, sampleBankEnd)
	p := b.preview(file, b.mapping(), ends)
	before := b.tables()
	b.exec(`CREATE TRIGGER fail_last BEFORE INSERT ON entries WHEN NEW.text LIKE '%(Beleg alt 2025-053)' BEGIN SELECT RAISE(ABORT, 'forced'); END`)
	failed := b.tables()
	wantError(t, b.commit(file, b.mapping(), ends, p.Digest), http.StatusInternalServerError, "internal")
	if b.tables() != failed {
		t.Fatal("written after a failure")
	}
	b.exec(`DROP TRIGGER fail_last`)
	if b.tables() != before {
		t.Fatal("state")
	}

	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = b.commit(file, b.mapping(), ends, p.Digest).Code
		}()
	}
	wg.Wait()
	// The second one is refused either as busy (both at once) or as
	// already imported (one after the other).
	slices.Sort(codes)
	if codes[0] != 201 || (codes[1] != 409 && codes[1] != 429) {
		t.Fatalf("codes %v", codes)
	}
	if b.count(`SELECT count(*) FROM entries`) != 53 || b.count(`SELECT count(*) FROM imports`) != 1 {
		t.Fatal("not exactly one import")
	}

	// A transaction that runs out of time.
	s := newImportBooksAt(t, newEnvAt(t, filepath.Join(t.TempDir(), "finanzen.db"), "2026-11-25", store.Options{Key: dataKey(t, 1), ImportTimeout: time.Nanosecond}))
	s.openings()
	before = s.tables()
	wantError(t, s.previewAt(s.kasse, 2025, file, s.mapping(), s.ends(sampleCashEnd, sampleBankEnd)), http.StatusServiceUnavailable, "import_timeout")
	wantError(t, s.commit(file, s.mapping(), s.ends(sampleCashEnd, sampleBankEnd), importDigestOf(t, file, s.mapping(), 2025, s.ends(sampleCashEnd, sampleBankEnd))),
		http.StatusServiceUnavailable, "import_timeout")
	if s.tables() != before {
		t.Fatal("written on a timeout")
	}
}

// TestImportBusy: one import runs at a time. A second preview while the
// first holds the transaction is 429 import_busy with Retry-After at
// once, and a read without a transaction gets the other connection of
// the pool without waiting (reads in an immediate transaction still wait
// for the write lock, as beside any booking).
func TestImportBusy(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unblock()
	var calls atomic.Int32
	hook := func() {
		if calls.Add(1) == 1 {
			close(entered)
			<-release
		}
	}
	b := newImportBooksAt(t, newEnvAt(t, filepath.Join(t.TempDir(), "finanzen.db"), "2026-11-25", store.Options{Key: dataKey(t, 1), ImportHook: hook}))
	b.openings()
	file := sampleFile(t, "kassenbuch-2025.csv")
	ends := b.ends(sampleCashEnd, sampleBankEnd)
	first := make(chan int)
	go func() { first <- b.previewAt(b.kasse, 2025, file, b.mapping(), ends).Code }()
	<-entered
	start := time.Now()
	w := b.previewAt(b.kasse, 2025, file, b.mapping(), ends)
	wantError(t, w, http.StatusTooManyRequests, "import_busy")
	if w.Header().Get("Retry-After") == "" {
		t.Fatal("no Retry-After")
	}
	mustStatus(t, b.do(b.kasse, "GET", "/api/years/2025/imports", nil), http.StatusOK)
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("waited %v beside an import", d)
	}
	unblock()
	if code := <-first; code != http.StatusOK {
		t.Fatalf("first preview %d", code)
	}
	if calls.Load() != 1 {
		t.Fatalf("imports run %d", calls.Load())
	}
	// Free again afterwards.
	if w := b.previewAt(b.kasse, 2025, file, b.mapping(), ends); w.Code != http.StatusOK {
		t.Fatalf("after: %d", w.Code)
	}
}

// TestImportRights: 401 without a session, 403 with only lesen, only
// buchen or only teilkasse and with a foreign Origin, 2xx with lesen and
// buchen; a body of 1.5 MiB + 1 is 413, a file of 1 MiB + 1 422
// file_too_large, other routes stay at 64 KiB (AK 11).
func TestImportRights(t *testing.T) {
	b := newImportBooks(t)
	b.openings()
	file := sampleFile(t, "kassenbuch-2025.csv")
	ends := b.ends(sampleCashEnd, sampleBankEnd)
	digest := importDigestOf(t, file, b.mapping(), 2025, ends)
	both := b.signIn("sub-both", RightRead, RightBook)
	for _, tc := range []struct {
		name   string
		cookie *http.Cookie
		status int
	}{
		{"none", nil, 401},
		{"lesen", b.signIn("sub-read", RightRead), 403},
		{"buchen", b.signIn("sub-book", RightBook), 403},
		{"teilkasse", b.signIn("sub-part", RightSubCash), 403},
		{"teilkasse buchen", b.signIn("sub-part-book", RightSubCash, RightBook), 403},
		{"lesen buchen", both, 200},
	} {
		if w := b.previewAt(tc.cookie, 2025, file, b.mapping(), ends); w.Code != tc.status {
			t.Errorf("%s preview: %d", tc.name, w.Code)
		}
		list := b.do(tc.cookie, "GET", "/api/years/2025/imports", nil)
		want := map[int]int{401: 401, 403: 403, 200: 200}[tc.status]
		if tc.name == "lesen" {
			want = 200
		}
		if list.Code != want {
			t.Errorf("%s list: %d", tc.name, list.Code)
		}
		if tc.status != 200 {
			if w := b.commitAt(tc.cookie, 2025, file, b.mapping(), ends, digest); w.Code != tc.status {
				t.Errorf("%s commit: %d", tc.name, w.Code)
			}
		}
	}
	body := map[string]any{"file": file, "mapping": b.mapping(), "end_balances": ends, "digest": digest}
	for _, target := range []string{"/api/years/2025/imports/preview", "/api/years/2025/imports"} {
		wantError(t, b.doOrigin(both, "https://evil.example", "POST", target, body), http.StatusForbidden, "forbidden")
		wantError(t, b.doOrigin(both, "", "POST", target, body), http.StatusForbidden, "forbidden")
		big := `{"file":"` + strings.Repeat("A", MaxImportBody) + `"}`
		wantError(t, b.do(both, "POST", target, big), http.StatusRequestEntityTooLarge, "too_large")
	}
	large := make([]byte, importcsv.MaxBytes+1)
	w := b.previewAt(both, 2025, large, b.mapping(), ends)
	if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), `"code":"file_too_large"`) {
		t.Fatalf("1 MiB + 1: %d %s", w.Code, w.Body.String())
	}
	if len(base64.StdEncoding.EncodeToString(large)) >= MaxImportBody {
		t.Fatal("the file limit lies beyond the body limit")
	}
	other := `{"text":"` + strings.Repeat("a", MaxBody) + `"}`
	wantError(t, b.do(both, "POST", "/api/entries", other), http.StatusRequestEntityTooLarge, "too_large")
	mustStatus(t, b.commitAt(both, 2025, file, b.mapping(), ends, digest), http.StatusCreated)
}

// TestImportFileErrors: errors of the whole file are 422 invalid_file
// with code, line and for a column the field and the header (AK 2).
func TestImportFileErrors(t *testing.T) {
	b := newImportBooks(t)
	b.openings()
	m := importcsv.Mapping{Decimal: ",", AccountID: b.cash.ID, Columns: importcsv.Columns{Date: "Datum", Text: "Text", Amount: "Betrag"}}
	for _, tc := range []struct {
		data, want string
	}{
		{"", `"code":"file_empty"`},
		{"Datum;Text\n1.1.2025;A\n", `"code":"column_missing","field":"amount","columns":["Datum","Text"]`},
		{"Datum;Text;Betrag;Text\n", `"code":"column_duplicate","field":"text"`},
		{"Datum;Text;Betrag\n1.1.2025;\"A\"B;1\n", `"code":"bad_quotes","line":2`},
		{"Datum;Text;Betrag\n1.1.2025;" + strings.Repeat("x", 201) + ";1\n", `"code":"cell_too_long","line":2`},
		{"Datum;Text;Betrag" + strings.Repeat(";", 28) + "\n", `"code":"too_many_columns","line":1`},
		{"Datum;Text;Betrag\n" + strings.Repeat("1.1.2025;A;1\n", importcsv.MaxRows+1), `"code":"too_many_rows","line":5002`},
	} {
		w := b.previewAt(b.kasse, 2025, []byte(tc.data), m, nil)
		if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), `"error":"invalid_file",`+tc.want) {
			t.Errorf("%q: %d %s", tc.data[:min(len(tc.data), 20)], w.Code, w.Body.String())
		}
	}
	// A mapping that breaks a rule is 400.
	bad := m
	bad.Decimal = ";"
	wantError(t, b.previewAt(b.kasse, 2025, []byte("x"), bad, nil), http.StatusBadRequest, "invalid")
}

// TestImportPrivacy: the file stays out of the database, TMPDIR and the
// log; /vos/records, /vos/export and /vos/erase know imports and pass
// conformtest; imports keeps created_by_sub after an erasure (AK 12).
func TestImportPrivacy(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	b := newImportBooks(t)
	b.openings()
	file := sampleFile(t, "kassenbuch-2025.csv")
	ends := b.ends(sampleCashEnd, sampleBankEnd)
	importer := b.signIn("sub-import", RightRead, RightBook)
	w := b.previewAt(importer, 2025, file, b.mapping(), ends)
	mustStatus(t, w, http.StatusOK)
	p := decodeBody[previewBody](t, w)
	mustStatus(t, b.commitAt(importer, 2025, file, b.mapping(), ends, p.Digest), http.StatusCreated)
	// A failing request logs nothing of the file either.
	b.commitAt(importer, 2025, file, b.mapping(), ends, p.Digest)

	entries, err := os.ReadDir(tmp)
	if err != nil || len(entries) != 0 {
		t.Fatalf("TMPDIR %v %v", entries, err)
	}
	raw, err := os.ReadFile(b.path)
	if err != nil {
		t.Fatal(err)
	}
	// Cells that are never booked: balances of the column Bestand, the
	// title, the base64 of the file.
	for _, s := range []string{"6.802,55", "10.259,01", "Musterverein", base64.StdEncoding.EncodeToString(file)[:40]} {
		if bytes.Contains(raw, []byte(s)) || strings.Contains(b.tables(), s) {
			t.Errorf("database holds %q", s)
		}
	}
	logs := b.logs.String()
	for _, s := range []string{"Hallenmiete", "Sommerfest", "Mitgliedsbeiträge", "Miete", "186000", "1.860,00", "Beleg alt", "Kasse", p.FileSHA256} {
		if strings.Contains(logs, s) {
			t.Errorf("log holds %q", s)
		}
	}

	records := b.vosCall("GET", "/vos/records").Body.String()
	for _, want := range []string{`"id":"imports"`, `"storage":"imports"`, `"id":"import_file"`, "keine Temp-Datei"} {
		if !strings.Contains(records, want) {
			t.Errorf("/vos/records lacks %q", want)
		}
	}
	export := b.vosCall("GET", "/vos/export?subject=sub-import").Body.String()
	if !strings.Contains(export, `"imports":[{"id":"`) || strings.Contains(export, p.FileSHA256) {
		t.Fatalf("export %s", export)
	}
	call := func(method, target string) *http.Response { return b.vosCall(method, target).Result() }
	raw2 := func(method, target, authorization string) *http.Response {
		r := httptest.NewRequest(method, target, nil)
		if authorization != "" {
			r.Header.Set("Authorization", authorization)
		}
		return b.serve(r).Result()
	}
	conformtest.Run(t, call, conformtest.Options{
		ModuleID: moduleID, Subject: "sub-import", UnknownSubject: "never-seen",
		Retained:         []string{"audit_log", "entries", "imports"},
		RetainedData:     map[string][]string{"audit_log": {"audit_log"}, "entries": {"entries_booked"}, "imports": {"imports"}},
		RequireRecordsV2: true, Raw: raw2, Issuer: issuer, Kid: b.core.Key().Kid,
	})
	if n := b.count(`SELECT count(*) FROM imports WHERE created_by_sub = 'sub-import'`); n != 1 {
		t.Fatalf("imports after erase %d", n)
	}
}
