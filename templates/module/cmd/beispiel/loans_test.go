package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	beispiel "example.org/vereinos-beispiel"
	"vereinos.org/vereinos/sdk/vosauth/vosauthtest"
	"vereinos.org/vereinos/sdk/vosconform"
	"vereinos.org/vereinos/sdk/vosconform/conformtest"
)

const loansRight = "beispiel.leihgaben.pflegen"

// day is the present of the tests that do not use a server.
var day = time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)

// loanRow is a row for loansRequest; an empty cell is sent as null.
func loanRow(no, item, member, lentOn string) []string { return []string{no, item, member, lentOn} }

func loansRequest(state string, rows ...[]string) *vosconform.ImportRequest {
	req := &vosconform.ImportRequest{
		Contract: vosconform.ImportRows, Kind: loansKind, Rights: []string{loansRight},
		Columns: []string{fieldItemNo, fieldItem, fieldBorrower, fieldLentOn}, State: state,
	}
	for i, cells := range rows {
		row := vosconform.ImportRow{Row: i + 2}
		for _, c := range cells {
			if c == "" {
				row.Cells = append(row.Cells, nil)
			} else {
				row.Cells = append(row.Cells, &c)
			}
		}
		req.Rows = append(req.Rows, row)
	}
	return req
}

// checkLoans is a check of rows that must have no error.
func checkLoans(t *testing.T, s *loanStore, rows ...[]string) vosconform.ImportCheckAnswer {
	t.Helper()
	a, err := s.Check(loansRequest("", rows...), day)
	if err != nil {
		t.Fatal(err)
	}
	if a.State == nil {
		t.Fatalf("check: %d rows failed", a.Failed)
	}
	return a
}

func saveLoans(t *testing.T, s *loanStore, rows ...[]string) {
	t.Helper()
	a, err := s.Save(context.Background(), loansRequest(*checkLoans(t, s, rows...).State, rows...), day)
	if err != nil {
		t.Fatal(err)
	}
	if a.Status != vosconform.ImportSaved {
		t.Fatalf("save: status %q", a.Status)
	}
}

func openTestLoans(t *testing.T, dir string) *loanStore {
	t.Helper()
	s, err := openLoans(dir)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestImportConformance puts the list through the contract of an import.
func TestImportConformance(t *testing.T) {
	key := vosauthtest.NewKey(t, "k1")
	mod, s := newTestModule(t, key)
	send := func(ctx context.Context, method, target, token string, body []byte) *http.Response {
		req, err := http.NewRequestWithContext(ctx, method, mod.URL+target, bytes.NewReader(body))
		if err != nil {
			t.Error(err)
			return nil
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := mod.Client().Do(req)
		if err != nil {
			return nil
		}
		return resp
	}
	token := func(method, target string, body []byte) string {
		if body == nil {
			return key.CallToken(t, testIssuer, testModule, method, target, time.Now())
		}
		return key.CallTokenBody(t, testIssuer, testModule, method, target, body, time.Now())
	}
	n := 0
	conformtest.Import(t, func(ctx context.Context, method, target string, body []byte) *http.Response {
		return send(ctx, method, target, token(method, target, body), body)
	}, conformtest.ImportOptions{
		Manifest: beispiel.Manifest, Kind: loansKind, Subject: "pairwise-ada", Rights: []string{loansRight},
		NewRow: func() map[string]string {
			n++
			return map[string]string{
				fieldItemNo: fmt.Sprintf("INV-%d", n), fieldItem: fmt.Sprintf("Zelt %d", n),
				fieldBorrower: fmt.Sprintf("pseudonym-%d", n), fieldLentOn: "2026-05-01",
			}
		},
		InvalidRow: map[string]string{fieldItemNo: "INV 1", fieldItem: "Zelt", fieldBorrower: "pseudonym-invalid"},
		Count: func() int {
			s.loans.mu.Lock()
			defer s.loans.mu.Unlock()
			return len(s.loans.loans)
		},
		Stored: func(row map[string]string) string {
			s.loans.mu.Lock()
			defer s.loans.mu.Unlock()
			l, ok := s.loans.loans[row[fieldItemNo]]
			if !ok {
				return ""
			}
			return fmt.Sprintf("%+v", l)
		},
		Raw: func(method, target string, signed, sent []byte) *http.Response {
			return send(context.Background(), method, target, token(method, target, signed), sent)
		},
	})
}

// TestLoanLimits: the limits of the program are those of module.json.
func TestLoanLimits(t *testing.T) {
	var m struct {
		Provides struct {
			Imports []struct {
				Fields []struct {
					Key       string `json:"key"`
					MaxLength int    `json:"max_length"`
				} `json:"fields"`
			} `json:"imports"`
		} `json:"provides"`
	}
	if err := json.Unmarshal(beispiel.Manifest, &m); err != nil {
		t.Fatal(err)
	}
	want := map[string]int{fieldItemNo: maxItemNoLen, fieldItem: maxItemLen, fieldBorrower: 0, fieldLentOn: 0}
	fields := m.Provides.Imports[0].Fields
	if len(fields) != len(want) {
		t.Fatalf("%d fields, want %d", len(fields), len(want))
	}
	for _, f := range fields {
		if max, ok := want[f.Key]; !ok || max != f.MaxLength {
			t.Errorf("field %q has max_length %d in module.json, %d in the program (known: %v)", f.Key, f.MaxLength, max, ok)
		}
	}
}

func TestLoanRows(t *testing.T) {
	const member = "pseudonym-anna"
	good := loanRow("INV-1", "Zelt", member, "2026-12-30")
	for _, tc := range []struct {
		name  string
		row   []string
		field string // of the only error, "" for none
		de    string
	}{
		{"complete", good, "", ""},
		{"without a day", loanRow("INV-1", "Zelt", member, ""), "", ""},
		{"longest values", loanRow(strings.Repeat("9", maxItemNoLen), strings.Repeat("ß", maxItemLen), member, ""), "", ""},
		{"already tomorrow in the Pacific", loanRow("INV-1", "Zelt", member, "2026-12-31"), fieldLentOn, "Zukunft"},
		{"no number", loanRow("", "Zelt", member, ""), fieldItemNo, "fehlt"},
		{"space in the number", loanRow("INV 1", "Zelt", member, ""), fieldItemNo, "nur Buchstaben"},
		{"umlaut in the number", loanRow("GERÄT-1", "Zelt", member, ""), fieldItemNo, "nur Buchstaben"},
		{"number too long", loanRow(strings.Repeat("9", maxItemNoLen+1), "Zelt", member, ""), fieldItemNo, "zu lang"},
		{"no item", loanRow("INV-1", "", member, ""), fieldItem, "fehlt"},
		{"item too long", loanRow("INV-1", strings.Repeat("ß", maxItemLen+1), member, ""), fieldItem, "zu lang"},
		{"no member", loanRow("INV-1", "Zelt", "", ""), fieldBorrower, "fehlt"},
		{"impossible day", loanRow("INV-1", "Zelt", member, "2026-02-30"), fieldLentOn, "kein gültiges Datum"},
		{"day in the future", loanRow("INV-1", "Zelt", member, "2027-01-15"), fieldLentOn, "Zukunft"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := loansRequest("", tc.row)
			a, err := openTestLoans(t, t.TempDir()).Check(req, day)
			if err != nil {
				t.Fatal(err)
			}
			body, err := json.Marshal(a)
			if err != nil {
				t.Fatal(err)
			}
			body = bytes.Replace(body, []byte(`"module":""`), []byte(`"module":"beispiel"`), 1)
			if _, err := vosconform.ValidateImportCheck(body, testModule, req); err != nil {
				t.Error(err)
			}
			if tc.field == "" {
				if a.New != 1 || len(a.Errors) != 0 {
					t.Fatalf("new %d, errors %v, want a valid row", a.New, a.Errors)
				}
				return
			}
			if len(a.Errors) != 1 || *a.Errors[0].Column != tc.field || !strings.Contains(a.Errors[0].Message["de"], tc.de) {
				t.Fatalf("errors %+v, want one of %s with %q", a.Errors, tc.field, tc.de)
			}
			if strings.Contains(string(body), member) {
				t.Error("the answer names the member")
			}
		})
	}
	// 14 hours ahead of UTC it is already the next day.
	if a, err := openTestLoans(t, t.TempDir()).Check(loansRequest("", loanRow("INV-1", "Zelt", member, "2026-12-31")), day.Add(time.Hour)); err != nil || a.New != 1 {
		t.Errorf("today in the eastmost time zone: new %d, err %v", a.New, err)
	}
}

// TestImportErrorList: the list of errors ends at the limit, the count of
// failed rows does not.
func TestImportErrorList(t *testing.T) {
	rows := make([][]string, vosconform.MaxImportErrors+10)
	for i := range rows {
		rows[i] = loanRow(fmt.Sprintf("INV %d", i), "", "m", "")
	}
	a, err := openTestLoans(t, t.TempDir()).Check(loansRequest("", rows...), day)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Errors) != vosconform.MaxImportErrors || a.Failed != len(rows) {
		t.Errorf("%d errors, %d failed, want %d and %d", len(a.Errors), a.Failed, vosconform.MaxImportErrors, len(rows))
	}
}

// TestEraseMember: only the loans of the member go, and that is on disk.
func TestEraseMember(t *testing.T) {
	dir := t.TempDir()
	s := openTestLoans(t, dir)
	saveLoans(t, s,
		loanRow("INV-1", "Zelt", "pseudonym-anna", "2026-05-01"),
		loanRow("INV-2", "Beamer", "pseudonym-bert", ""),
		loanRow("INV-3", "Leiter", "pseudonym-anna", ""))
	if err := s.EraseMember("pseudonym-anna"); err != nil {
		t.Fatal(err)
	}
	if err := s.EraseMember("pseudonym-nobody"); err != nil {
		t.Fatal(err)
	}
	for name, s := range map[string]*loanStore{"running": s, "after a restart": openTestLoans(t, dir)} {
		if got := s.Of("pseudonym-anna"); len(got) != 0 {
			t.Errorf("%s: %d loans of the erased member", name, len(got))
		}
		if got := s.Of("pseudonym-bert"); len(got) != 1 || got[0] != (memberLoan{ItemNo: "INV-2", Item: "Beamer"}) {
			t.Errorf("%s: loans of the other member %+v", name, got)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte("pseudonym-anna")) {
			t.Errorf("%s still names the erased member", e.Name())
		}
	}
}

// TestLoansFailedSave: what could not be saved is not taken over (see
// TestStoreFailedSave).
func TestLoansFailedSave(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	s := openTestLoans(t, dir)
	saveLoans(t, s, loanRow("INV-1", "Zelt", "pseudonym-anna", ""))
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	row := loanRow("INV-2", "Beamer", "pseudonym-anna", "")
	state := *checkLoans(t, s, row).State
	for i := range 2 {
		if _, err := s.Save(context.Background(), loansRequest(state, row), day); err == nil {
			t.Errorf("Save %d: no error, want one while the store cannot be saved", i+1)
		}
		if err := s.EraseMember("pseudonym-anna"); err == nil {
			t.Errorf("EraseMember %d: no error, want one while the store cannot be saved", i+1)
		}
	}
	if got := s.Of("pseudonym-anna"); len(got) != 1 || got[0].ItemNo != "INV-1" {
		t.Errorf("loans %+v, want only the one on disk", got)
	}
}

// post sends an import with a valid call token.
func post(t *testing.T, url string, client *http.Client, key vosauthtest.Key, target string, req *vosconform.ImportRequest) (int, string) {
	t.Helper()
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	r, err := http.NewRequest(http.MethodPost, url+target, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Authorization", "Bearer "+key.CallTokenBody(t, testIssuer, testModule, http.MethodPost, target, body, time.Now()))
	resp, err := client.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var answer bytes.Buffer
	if _, err := answer.ReadFrom(resp.Body); err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, answer.String()
}

// TestSaveAfterTheLimit: a save that waited longer than a call may take
// stores nothing, neither before nor in the midst of writing.
func TestSaveAfterTheLimit(t *testing.T) {
	key := vosauthtest.NewKey(t, "k1")
	mod, s := newTestModule(t, key)
	row := loanRow("INV-1", "Zelt", "pseudonym-anna", "")
	req := loansRequest(*checkLoans(t, s.loans, row).State, row)
	// Loads the JWKS, so the limit below only measures the save.
	if status, _ := post(t, mod.URL, mod.Client(), key, "/vos/import/loans/check?subject=ada", loansRequest("", row)); status != http.StatusOK {
		t.Fatalf("check: status %d", status)
	}
	s.timeout = 200 * time.Millisecond
	s.loans.mu.Lock()
	release := time.AfterFunc(2*s.timeout, s.loans.mu.Unlock)
	defer release.Stop()
	status, body := post(t, mod.URL, mod.Client(), key, "/vos/import/loans/save?subject=ada", req)
	if status != http.StatusServiceUnavailable || !strings.Contains(body, "unavailable") {
		t.Errorf("save after the limit: %d %s, want 503 unavailable", status, body)
	}
	done, cancel := context.WithCancel(context.Background())
	cancel()
	s.loans.mu.Lock()
	err := s.loans.commitLocked(done, map[string]loan{"INV-1": {Item: "Zelt", Member: "pseudonym-anna"}})
	s.loans.mu.Unlock()
	if !errors.Is(err, context.Canceled) {
		t.Errorf("commit after the end: %v, want canceled", err)
	}
	if got := s.loans.Of("pseudonym-anna"); len(got) != 0 {
		t.Errorf("loans %+v, want none", got)
	}
	entries, err := os.ReadDir(filepath.Dir(s.loans.path))
	if err != nil || len(entries) != 0 {
		t.Errorf("files %v, err %v, want none", entries, err)
	}
}

// TestImportLogs: no cell, subject, pseudonym or state in the log, whether
// the calls succeed or not.
func TestImportLogs(t *testing.T) {
	var log bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(before) })

	key := vosauthtest.NewKey(t, "k1")
	mod, s := newTestModule(t, key)
	const subject, member = "pairwise-ada", "pseudonym-anna"
	row := loanRow("INV-4711", "Kreissäge", member, "2026-05-01")
	target := func(step string) string { return "/vos/import/loans/" + step + "?subject=" + url.QueryEscape(subject) }
	state := *checkLoans(t, s.loans, row).State
	noRight := loansRequest("", row)
	noRight.Rights = []string{}
	call := func(what, target string, req *vosconform.ImportRequest, want int) {
		t.Helper()
		if status, _ := post(t, mod.URL, mod.Client(), key, target, req); status != want {
			t.Errorf("%s: status %d, want %d", what, status, want)
		}
	}
	erase := "/vos/erase?subject=" + member + "&subject_kind=member"
	call("check", target("check"), loansRequest("", row), http.StatusOK)
	call("invalid row", target("check"), loansRequest("", loanRow("INV 4711", "Kreissäge", member, "")), http.StatusOK)
	call("no right", target("check"), noRight, http.StatusForbidden)
	call("no state", target("save"), loansRequest("", row), http.StatusBadRequest)
	call("save", target("save"), loansRequest(state, row), http.StatusOK)
	call("erase", erase, nil, http.StatusOK)
	// Now nothing can be saved any more, so the module logs an error.
	saveLoans(t, s.loans, loanRow("INV-4712", "Kreissäge", member, ""))
	if err := os.RemoveAll(filepath.Dir(s.loans.path)); err != nil {
		t.Fatal(err)
	}
	call("save without a directory", target("save"), loansRequest(*checkLoans(t, s.loans, row).State, row), http.StatusInternalServerError)
	call("erase without a directory", erase, nil, http.StatusInternalServerError)

	out := log.String()
	if !strings.Contains(out, "import failed") || !strings.Contains(out, "erase failed") {
		t.Fatalf("the log lacks the failures: %s", out)
	}
	for _, secret := range []string{subject, member, "4711", "4712", "Kreiss", "2026-05-01", state} {
		if strings.Contains(out, secret) {
			t.Errorf("the log holds %q", secret)
		}
	}
}
