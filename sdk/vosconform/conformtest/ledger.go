package conformtest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/sdk/vosauth"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

// Paths of the optional endpoints of a module with provides.ledger.
const (
	LedgerPath    = "/vos/ledger"
	LedgerIDsPath = "/vos/ledger/ids"
)

// ledgerPageSize is the limit Ledger pages with: small, so a module with
// a few test entries has to keep it on more than one page.
const ledgerPageSize = 2

// maxLedgerPages ends the paging of a module that never reaches head.
const maxLedgerPages = 1000

// LedgerOptions describe a module with provides.ledger for Ledger.
type LedgerOptions struct {
	// ModuleID is the id of the manifest.
	ModuleID string
	// Kinds are the kinds of provides.ledger.
	Kinds []string
	// Year has at least one entry in the feed of the test data.
	Year int
	// Raw, if set, sends method and target with exactly authorization as
	// Authorization header; Ledger then also checks that the module
	// refuses calls without a token and with a forged one.
	Raw func(method, target, authorization string) *http.Response
	// Issuer, Kid and Now are those of the core and the module in the
	// test, as in Options: the forged token carries them, so that only its
	// signature is wrong.
	Issuer, Kid string
	Now         func() time.Time
}

// LedgerTarget returns the request target of a page of the feed as the
// core sends it.
func LedgerTarget(after int64, limit int) string {
	return fmt.Sprintf("%s?after=%d&limit=%d", LedgerPath, after, limit)
}

// LedgerIDsTarget returns the request target of a page of the IDs of
// year as the core sends it.
func LedgerIDsTarget(year int, after int64, limit int) string {
	return fmt.Sprintf("%s?year=%d&after=%d&limit=%d", LedgerIDsPath, year, after, limit)
}

// Ledger puts the optional endpoints GET /vos/ledger and
// GET /vos/ledger/ids of a module with provides.ledger through the checks
// of the contract (sdk/pflicht-endpunkte.md, vos-ledger.v1 and
// vos-ledger-ids.v1): the feed paged with a small limit up to head under
// one epoch with (id, rev) unique across pages, after=head empty, the
// IDs of Year paged to the last short page with exactly the (id, rev) of
// the entries of the feed in Year,
// 405 for POST, 400 invalid for wrong parameters and, with Raw, the
// refusal of calls without a token and with a forged one. It changes
// nothing.
func Ledger(t *testing.T, call Call, opts LedgerOptions) {
	t.Helper()
	var forge func(method, target string) string
	if opts.Raw != nil {
		forge = forger(t, Options{ModuleID: opts.ModuleID, Issuer: opts.Issuer, Kid: opts.Kid, Now: opts.Now})
	}
	ledger(t, call, opts, forge)
}

// ledgerPage is the part of a page of vos-ledger.v1 or vos-ledger-ids.v1
// Ledger compares.
type ledgerPage struct {
	Epoch   string      `json:"epoch"`
	Head    int64       `json:"head"`
	Entries []ledgerRow `json:"entries"`
	IDs     []ledgerRow `json:"ids"`
}

type ledgerRow struct {
	Seq  int64  `json:"seq"`
	ID   string `json:"id"`
	Rev  int    `json:"rev"`
	Date string `json:"date"`
}

func (r ledgerRow) key() string { return fmt.Sprintf("%s rev %d seq %d", r.ID, r.Rev, r.Seq) }

func ledger(t reporter, call Call, opts LedgerOptions, forge func(method, target string) string) {
	t.Helper()
	if opts.Raw != nil {
		for _, target := range []string{LedgerTarget(0, vosconform.MaxLedgerPage), LedgerIDsTarget(opts.Year, 0, vosconform.MaxLedgerIDsPage)} {
			for _, c := range []struct{ what, authorization string }{
				{"without a token", ""},
				{"with a forged token", "Bearer " + forge(http.MethodGet, target)},
			} {
				what := "GET " + target + " " + c.what
				a, ok := read(t, opts.Raw(http.MethodGet, target, c.authorization), what)
				if ok && (a.status != http.StatusUnauthorized || a.body != vosauth.RejectBody) {
					t.Errorf("%s: status %d, want 401 with %q", what, a.status, vosauth.RejectBody)
				}
			}
		}
	}

	feedPage := func(after int64, limit int) (ledgerPage, string, bool) {
		t.Helper()
		target := LedgerTarget(after, limit)
		what := "GET " + target
		a, ok := read(t, call(http.MethodGet, target), what)
		if !ok || !jsonAnswer(t, a, what, http.StatusOK, "") {
			return ledgerPage{}, "", false
		}
		if err := vosconform.ValidateLedger([]byte(a.body), opts.ModuleID, opts.Kinds, after, limit); err != nil {
			t.Errorf("%s: %v", what, err)
			return ledgerPage{}, "", false
		}
		var p ledgerPage
		_ = json.Unmarshal([]byte(a.body), &p)
		return p, a.body, true
	}

	first, firstBody, ok := feedPage(0, ledgerPageSize)
	if !ok {
		return
	}
	epoch, head := first.Epoch, first.Head
	feed := first.Entries
	for p, n := first, 1; len(feed) == 0 || feed[len(feed)-1].Seq < head; n++ {
		if n >= maxLedgerPages {
			t.Errorf("GET %s: more than %d pages below head", LedgerPath, maxLedgerPages)
			return
		}
		if len(p.Entries) == 0 {
			if head > 0 {
				t.Errorf("GET %s: an empty page below head", LedgerPath)
			}
			break
		}
		after := p.Entries[len(p.Entries)-1].Seq
		if p, _, ok = feedPage(after, ledgerPageSize); !ok {
			return
		}
		if p.Epoch != epoch {
			t.Errorf("GET %s: the epoch changed between pages", LedgerPath)
			return
		}
		feed = append(feed, p.Entries...)
	}
	if len(feed) == 0 {
		t.Errorf("GET %s: the feed of the test data has no entries", LedgerPath)
		return
	}
	seen := map[string]bool{}
	for _, e := range feed {
		k := fmt.Sprintf("%s rev %d", e.ID, e.Rev)
		if seen[k] {
			t.Errorf("GET %s: (id, rev) repeats across pages (%s)", LedgerPath, k)
		}
		seen[k] = true
	}
	if end, _, ok := feedPage(head, vosconform.MaxLedgerPage); ok && (len(end.Entries) != 0 || end.Epoch != epoch) {
		t.Errorf("GET %s: %d entries or another epoch after head, want none and the same epoch", LedgerTarget(head, vosconform.MaxLedgerPage), len(end.Entries))
	}

	want := map[string]bool{}
	prefix := fmt.Sprintf("%04d-", opts.Year)
	for _, e := range feed {
		if strings.HasPrefix(e.Date, prefix) {
			want[e.key()] = true
		}
	}
	if len(want) == 0 {
		t.Errorf("GET %s: no entry of the feed is in %d", LedgerPath, opts.Year)
	}
	got := map[string]bool{}
	var after int64
	for n := 0; ; n++ {
		if n >= maxLedgerPages {
			t.Errorf("GET %s: more than %d pages", LedgerIDsPath, maxLedgerPages)
			return
		}
		target := LedgerIDsTarget(opts.Year, after, ledgerPageSize)
		what := "GET " + target
		a, ok := read(t, call(http.MethodGet, target), what)
		if !ok || !jsonAnswer(t, a, what, http.StatusOK, "") {
			return
		}
		if err := vosconform.ValidateLedgerIDs([]byte(a.body), opts.ModuleID, opts.Year, after, ledgerPageSize); err != nil {
			t.Errorf("%s: %v", what, err)
			return
		}
		var p ledgerPage
		_ = json.Unmarshal([]byte(a.body), &p)
		if p.Epoch != epoch {
			t.Errorf("%s: another epoch than the feed", what)
			return
		}
		for _, r := range p.IDs {
			got[r.key()] = true
		}
		if len(p.IDs) < ledgerPageSize {
			break
		}
		after = p.IDs[len(p.IDs)-1].Seq
	}
	for k := range want {
		if !got[k] {
			t.Errorf("GET %s: misses an entry of the feed in %d (%s)", LedgerIDsPath, opts.Year, k)
		}
	}
	for k := range got {
		if !want[k] {
			t.Errorf("GET %s: names an entry that is not in the feed in %d (%s)", LedgerIDsPath, opts.Year, k)
		}
	}

	for _, c := range []struct {
		what, method, target string
		status               int
		code                 string
	}{
		{"POST " + LedgerPath, http.MethodPost, LedgerTarget(0, vosconform.MaxLedgerPage), http.StatusMethodNotAllowed, "method_not_allowed"},
		{"POST " + LedgerIDsPath, http.MethodPost, LedgerIDsTarget(opts.Year, 0, vosconform.MaxLedgerIDsPage), http.StatusMethodNotAllowed, "method_not_allowed"},
		{"feed with after -1", http.MethodGet, LedgerPath + "?after=-1&limit=200", http.StatusBadRequest, "invalid"},
		{"feed with after x", http.MethodGet, LedgerPath + "?after=x&limit=200", http.StatusBadRequest, "invalid"},
		{"feed with limit 0", http.MethodGet, LedgerTarget(0, 0), http.StatusBadRequest, "invalid"},
		{"feed with limit 201", http.MethodGet, LedgerTarget(0, vosconform.MaxLedgerPage+1), http.StatusBadRequest, "invalid"},
		{"IDs without year", http.MethodGet, LedgerIDsPath + "?after=0&limit=2000", http.StatusBadRequest, "invalid"},
		{"IDs of 1999", http.MethodGet, LedgerIDsTarget(1999, 0, vosconform.MaxLedgerIDsPage), http.StatusBadRequest, "invalid"},
		{"IDs with after -1", http.MethodGet, LedgerIDsPath + fmt.Sprintf("?year=%d&after=-1&limit=2000", opts.Year), http.StatusBadRequest, "invalid"},
		{"IDs with limit 0", http.MethodGet, LedgerIDsTarget(opts.Year, 0, 0), http.StatusBadRequest, "invalid"},
		{"IDs with limit 2001", http.MethodGet, LedgerIDsTarget(opts.Year, 0, vosconform.MaxLedgerIDsPage+1), http.StatusBadRequest, "invalid"},
	} {
		a, ok := read(t, call(c.method, c.target), c.what)
		if !ok || !jsonAnswer(t, a, c.what, c.status, vosconform.Error) {
			continue
		}
		var e struct {
			Error string `json:"error"`
		}
		if err := json.Unmarshal([]byte(a.body), &e); err != nil || e.Error != c.code {
			t.Errorf("%s: error %q, want %q", c.what, e.Error, c.code)
		}
		if c.status == http.StatusMethodNotAllowed && !strings.Contains(strings.Join(a.header.Values("Allow"), ","), http.MethodGet) {
			t.Errorf("%s: Allow %q, want GET in it", c.what, a.header.Values("Allow"))
		}
	}

	// Entries never change: the first page reads the same at the end.
	if _, again, ok := feedPage(0, ledgerPageSize); ok && again != firstBody {
		t.Errorf("GET %s: the first page changed during the run", LedgerTarget(0, ledgerPageSize))
	}
}
