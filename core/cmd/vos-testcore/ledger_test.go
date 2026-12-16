package main

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/sdk/vosconform"
)

// TestLedger: the sources and the feed of the ledger inbox behind the
// client secret: the list fits vos-ledger-sources.v1, every page of
// spenden passes vosconform.ValidateLedger whatever after and limit,
// ehrenamt too, beitraege answers 503 and an unknown source 404 (F8-iii
// AK 11, F8-ii-b).
func TestLedger(t *testing.T) {
	now := time.Date(2026, 12, 1, 23, 30, 0, 0, time.UTC) // 2 December in Berlin
	core := newCoreFrom(t, newFakeModule(t), "", func(c *Config) { c.Now = func() time.Time { return now } })
	h := core.Handler()
	get := func(path, secret string) (*http.Response, []byte) {
		resp := do(t, h, http.MethodGet, "http://127.0.0.1:8399/api/v1/module/"+path, nil, func(r *http.Request) { r.SetBasicAuth("imkerei", secret) })
		body, _ := io.ReadAll(resp.Body)
		return resp, body
	}
	for _, path := range []string{"ledger", "ledger/spenden?after=0&limit=200", "ledger/beitraege?after=0&limit=200"} {
		if resp, _ := get(path, "wrong"); resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s with a wrong secret: %d", path, resp.StatusCode)
		}
	}
	resp, body := get("ledger", testSecret)
	if resp.StatusCode != http.StatusOK || vosconform.Validate(vosconform.LedgerSources, body) != nil {
		t.Fatalf("sources: %d %s", resp.StatusCode, body)
	}
	var list struct {
		Sources []ledgerSource `json:"sources"`
	}
	if err := json.Unmarshal(body, &list); err != nil || len(list.Sources) != 3 || list.Sources[2].Module != LedgerSpenden || !list.Sources[2].Reachable ||
		list.Sources[0].Reachable || list.Sources[1].Module != LedgerEhrenamt || !list.Sources[1].Reachable {
		t.Fatalf("%+v %v", list, err)
	}

	all := LedgerEntries(now)
	if len(all) != 1+LedgerSlots*LedgerPerSlot {
		t.Fatalf("%d entries", len(all))
	}
	for _, tc := range []struct {
		after int64
		limit int
		n     int
	}{{0, 200, len(all)}, {0, 5, 5}, {5, 200, len(all) - 5}, {int64(len(all)), 200, 0}} {
		resp, body := get("ledger/spenden?after="+strconv.FormatInt(tc.after, 10)+"&limit="+strconv.Itoa(tc.limit), testSecret)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("after %d: %d", tc.after, resp.StatusCode)
		}
		if err := vosconform.ValidateLedger(body, LedgerSpenden, []string{LedgerKind}, tc.after, tc.limit); err != nil {
			t.Fatalf("after %d limit %d: %v", tc.after, tc.limit, err)
		}
		var p ledgerPage
		if err := json.Unmarshal(body, &p); err != nil || len(p.Entries) != tc.n || p.Head != int64(len(all)) || p.Epoch != ledgerEpoch {
			t.Fatalf("after %d: %+v %v", tc.after, p, err)
		}
	}
	for _, path := range []string{"ledger/spenden?after=-1&limit=10", "ledger/spenden?after=0&limit=201", "ledger/spenden"} {
		if resp, _ := get(path, testSecret); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: %d", path, resp.StatusCode)
		}
	}
	resp, body = get("ledger/ehrenamt?after=0&limit=200", testSecret)
	if err := vosconform.ValidateLedger(body, LedgerEhrenamt, []string{EhrenamtKind}, 0, 200); resp.StatusCode != http.StatusOK || err != nil {
		t.Fatalf("ehrenamt: %d %v", resp.StatusCode, err)
	}
	var p ledgerPage
	if err := json.Unmarshal(body, &p); err != nil || len(p.Entries) != 2 || p.Epoch != ehrenamtEpoch || p.Module != LedgerEhrenamt {
		t.Fatalf("ehrenamt: %+v %v", p, err)
	}
	if resp, _ := get("ledger/beitraege?after=0&limit=200", testSecret); resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("beitraege: %d", resp.StatusCode)
	}
	if resp, _ := get("ledger/fremd?after=0&limit=200", testSecret); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown: %d", resp.StatusCode)
	}
}

// TestLedgerEntries: the days of the slots lie in the year of today in
// Berlin, never after today, the old entry two years back; every amount
// and text is its own and names no person.
func TestLedgerEntries(t *testing.T) {
	for _, tc := range []struct {
		name string
		now  time.Time
	}{
		{"late in the year", time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)},
		{"new year in Berlin", time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC)},
		{"January 2nd", time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			today := tc.now.In(berlin).Format(time.DateOnly)
			year := today[:4]
			cents, texts := map[int64]bool{}, map[string]bool{}
			for i, e := range LedgerEntries(tc.now) {
				if i == 0 {
					if e.Text != LedgerOldText || e.Date[:4] == year {
						t.Fatalf("old entry %+v", e)
					}
					continue
				}
				if e.Date[:4] != year || e.Date > today || cents[e.AmountCents] || texts[e.Text] {
					t.Fatalf("today %s: %+v", today, e)
				}
				cents[e.AmountCents], texts[e.Text] = true, true
			}
		})
	}
	for _, now := range []time.Time{time.Date(2026, 1, 3, 9, 0, 0, 0, time.UTC), time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)} {
		year := now.Format("2006")
		for _, e := range EhrenamtEntries(now) {
			if e.Date[:4] != year || e.Date >= year+"-12-31" {
				t.Fatalf("%s: %+v", now, e)
			}
		}
	}
	if LedgerSlotText(1, 2) != "Spenden-Tagessumme Sammelbox B3" || LedgerSlotCents(1, 2) != 32_229 {
		t.Fatal(LedgerSlotText(1, 2), LedgerSlotCents(1, 2))
	}
}

// TestLedgerAdvance: POST /testcore/ledger/advance appends the rows of a
// slot in the order of the calls (step 2 with the second revision of L,
// F8-ii-e), step 2 only after step 1, again
// nothing; seq stays without gaps and every page passes ValidateLedger;
// invalid steps are refused (F8-iii-b AK 9).
func TestLedgerAdvance(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	core := newCoreFrom(t, newFakeModule(t), "", func(c *Config) { c.Now = func() time.Time { return now } })
	h := core.Handler()
	advance := func(body string) (int, map[string]any) {
		resp := do(t, h, http.MethodPost, "http://127.0.0.1:8399/testcore/ledger/advance", strings.NewReader(body), nil)
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
	feed := func() ledgerPage {
		resp := do(t, h, http.MethodGet, "http://127.0.0.1:8399/api/v1/module/ledger/spenden?after=0&limit=200", nil,
			func(r *http.Request) { r.SetBasicAuth("imkerei", testSecret) })
		body, _ := io.ReadAll(resp.Body)
		if err := vosconform.ValidateLedger(body, LedgerSpenden, []string{LedgerKind}, 0, 200); resp.StatusCode != http.StatusOK || err != nil {
			t.Fatalf("feed: %d %v", resp.StatusCode, err)
		}
		var p ledgerPage
		if err := json.Unmarshal(body, &p); err != nil {
			t.Fatal(err)
		}
		for i, e := range p.Entries {
			if e.Seq != int64(i+1) {
				t.Fatalf("seq %d at %d", e.Seq, i)
			}
		}
		return p
	}
	base := len(LedgerEntries(now))
	for _, body := range []string{`{"slot":0,"step":3}`, `{"slot":4,"step":1}`, `{"slot":-1,"step":1}`, `{"slot":0}`, `{"slot":0,"step":1,"x":1}`, `x`} {
		if code, _ := advance(body); code != http.StatusBadRequest {
			t.Errorf("%s: %d", body, code)
		}
	}
	if code, out := advance(`{"slot":1,"step":2}`); code != http.StatusConflict || out["error"] != "step_1_first" {
		t.Fatalf("step 2 first: %d %v", code, out)
	}
	for _, tc := range []struct {
		body string
		head int
	}{
		{`{"slot":1,"step":1}`, base + 4},
		{`{"slot":1,"step":1}`, base + 4},
		{`{"slot":0,"step":1}`, base + 8},
		{`{"slot":1,"step":2}`, base + 11},
		{`{"slot":1,"step":2}`, base + 11},
	} {
		code, out := advance(tc.body)
		if code != http.StatusOK || out["head"] != float64(tc.head) {
			t.Fatalf("%s: %d %v", tc.body, code, out)
		}
		if p := feed(); p.Head != int64(tc.head) || len(p.Entries) != tc.head {
			t.Fatalf("%s: head %d, %d entries", tc.body, p.Head, len(p.Entries))
		}
	}
	p := feed()
	var texts []string
	for _, e := range p.Entries[base:] {
		texts = append(texts, e.Text)
	}
	want := []string{"Spenden-Abgleich BG", "Spenden-Abgleich BR", "Spenden-Abgleich BL", "Spenden-Abgleich BS",
		"Spenden-Abgleich AG", "Spenden-Abgleich AR", "Spenden-Abgleich AL", "Spenden-Abgleich AS", "Spenden-Abgleich BG neu", "Spenden-Abgleich BR Storno",
		"Spenden-Abgleich BL neu"}
	if !slices.Equal(texts, want) {
		t.Fatalf("%v", texts)
	}
	g, r, storno := p.Entries[base], p.Entries[base+1], p.Entries[base+9]
	if changed := p.Entries[base+8]; changed.ID != g.ID || changed.Rev != 2 || changed.AmountCents != LedgerChangedCents(1) || changed.AmountCents == g.AmountCents {
		t.Fatalf("%+v", changed)
	}
	if storno.Reverses != r.ID || storno.ID == r.ID || storno.Direction != "OUT" || storno.AmountCents != r.AmountCents {
		t.Fatalf("%+v", storno)
	}
	if l, near := p.Entries[base+10], p.Entries[base+2]; l.ID != near.ID || l.Rev != 2 || l.AmountCents != near.AmountCents || l.Date != near.Date {
		t.Fatalf("%+v", l)
	}
	// Days: S 20 days before the others, all in the year, none after today.
	if l, s := p.Entries[base+2], p.Entries[base+3]; l.Date != "2026-11-28" || s.Date != "2026-11-09" || g.Date != "2026-11-29" {
		t.Fatalf("%s %s %s", g.Date, l.Date, s.Date)
	}
	cents := map[int64]bool{}
	for s := range LedgerSlots {
		for i := range LedgerPerSlot {
			cents[LedgerSlotCents(s, i)] = true
		}
		for _, row := range []byte{LedgerChanged, LedgerReversed, LedgerNear, LedgerSearch} {
			c := LedgerMatchCents(s, row)
			if cents[c] || cents[LedgerChangedCents(s)] {
				t.Fatalf("slot %d row %c: %d twice", s, row, c)
			}
			cents[c] = true
		}
		cents[LedgerChangedCents(s)] = true
	}
}
