package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/sdk/vosconform"
)

// TestLedgerIDs: every answer of /ids passes vosconform.ValidateLedgerIDs
// whatever after and limit; spenden lists exactly the (id, rev) of its
// feed in the year, also after the feed grew by POST /testcore/ledger/advance, ehrenamt its own and one made-up ID with seq up to the
// head of its feed, beitraege 503, any other 404 (F8-iv AK 7).
func TestLedgerIDs(t *testing.T) {
	now := time.Date(2026, 12, 1, 23, 30, 0, 0, time.UTC) // 2 December in Berlin
	core := newCoreFrom(t, newFakeModule(t), "", func(c *Config) { c.Now = func() time.Time { return now } })
	h := core.Handler()
	type id struct {
		Seq int64  `json:"seq"`
		ID  string `json:"id"`
		Rev int    `json:"rev"`
	}
	type key struct {
		id  string
		rev int
	}
	get := func(module string, year int, after int64, limit int, secret string) (int, []byte) {
		target := "http://127.0.0.1:8399/api/v1/module/ledger/" + module + "/ids?year=" + strconv.Itoa(year) +
			"&after=" + strconv.FormatInt(after, 10) + "&limit=" + strconv.Itoa(limit)
		resp := do(t, h, http.MethodGet, target, nil, func(r *http.Request) { r.SetBasicAuth("imkerei", secret) })
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, body
	}
	// all reads every page of module in year with limit.
	all := func(module string, year, limit int) []id {
		var out []id
		after := int64(0)
		for range 100 {
			status, body := get(module, year, after, limit, testSecret)
			if status != http.StatusOK {
				t.Fatalf("%s after %d: %d", module, after, status)
			}
			if err := vosconform.ValidateLedgerIDs(body, module, year, after, limit); err != nil {
				t.Fatalf("%s after %d limit %d: %v", module, after, limit, err)
			}
			var p struct {
				Epoch string `json:"epoch"`
				IDs   []id   `json:"ids"`
			}
			if err := json.Unmarshal(body, &p); err != nil {
				t.Fatal(err)
			}
			if want := map[string]string{LedgerSpenden: ledgerEpoch, LedgerEhrenamt: ehrenamtEpoch}[module]; p.Epoch != want {
				t.Fatalf("%s epoch %q", module, p.Epoch)
			}
			out = append(out, p.IDs...)
			if len(p.IDs) < limit {
				return out
			}
			after = p.IDs[len(p.IDs)-1].Seq
		}
		t.Fatalf("%s: no end", module)
		return nil
	}

	if status, _ := get(LedgerSpenden, 2026, 0, 2000, "wrong"); status != http.StatusUnauthorized {
		t.Fatalf("wrong secret: %d", status)
	}
	for _, year := range []int{2024, 2026} {
		want := map[key]bool{}
		for _, e := range LedgerEntries(now) {
			if e.Date[:4] == strconv.Itoa(year) {
				want[key{e.ID, e.Rev}] = true
			}
		}
		if len(want) == 0 {
			t.Fatalf("%d: no entry in the feed", year)
		}
		for _, limit := range []int{2000, 4, 1} {
			got := all(LedgerSpenden, year, limit)
			if len(got) != len(want) {
				t.Fatalf("spenden %d limit %d: %d ids, want %d", year, limit, len(got), len(want))
			}
			for _, g := range got {
				if !want[key{g.ID, g.Rev}] {
					t.Errorf("spenden %d: %s not in the feed of the year", year, g.ID)
				}
			}
		}
	}
	if got := all(LedgerSpenden, 2025, 2000); len(got) != 0 {
		t.Errorf("spenden 2025: %v", got)
	}

	// After steps of POST /testcore/ledger/advance the feed is longer and
	// holds a second revision of an ID; /ids follows the feed of now.
	var steps []LedgerStep
	for _, st := range []LedgerStep{{Slot: 1, Step: 1}, {Slot: 1, Step: 2}, {Slot: 3, Step: 1}} {
		body := `{"slot":` + strconv.Itoa(st.Slot) + `,"step":` + strconv.Itoa(st.Step) + `}`
		resp := do(t, h, http.MethodPost, "http://127.0.0.1:8399/testcore/ledger/advance", strings.NewReader(body), nil)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("advance %+v: %d", st, resp.StatusCode)
		}
		steps = append(steps, st)
		want := map[id]bool{}
		for _, e := range LedgerFeed(now, steps) {
			if e.Date[:4] == "2026" {
				want[id{e.Seq, e.ID, e.Rev}] = true
			}
		}
		for _, limit := range []int{2000, 3} {
			got := all(LedgerSpenden, 2026, limit)
			if len(got) != len(want) {
				t.Fatalf("spenden after %+v limit %d: %d ids, want %d", steps, limit, len(got), len(want))
			}
			for _, g := range got {
				if !want[g] {
					t.Errorf("spenden after %+v: %+v not in the feed", steps, g)
				}
			}
		}
	}

	feed := EhrenamtEntries(now)
	head := feed[len(feed)-1].Seq
	for _, limit := range []int{2000, 1} {
		got := all(LedgerEhrenamt, 2026, limit)
		if len(got) != len(feed)+1 {
			t.Fatalf("ehrenamt limit %d: %v", limit, got)
		}
		extra := 0
		for _, g := range got {
			known := false
			for _, e := range feed {
				known = known || (e.ID == g.ID && e.Rev == g.Rev)
			}
			if !known {
				extra++
				if g.ID != EhrenamtMadeUpID || g.Seq > head {
					t.Errorf("made-up id %+v, head %d", g, head)
				}
			}
		}
		if extra != 1 {
			t.Errorf("ehrenamt: %d made-up ids", extra)
		}
	}
	if got := all(LedgerEhrenamt, 2025, 2000); len(got) != 0 {
		t.Errorf("ehrenamt 2025: %v", got)
	}

	if status, _ := get(LedgerBeitraege, 2026, 0, 2000, testSecret); status != http.StatusServiceUnavailable {
		t.Errorf("beitraege: %d", status)
	}
	if status, _ := get("imkerei", 2026, 0, 2000, testSecret); status != http.StatusNotFound {
		t.Errorf("unknown: %d", status)
	}
	for _, bad := range [][3]int{{1999, 0, 10}, {2026, -1, 10}, {2026, 0, 0}, {2026, 0, 2001}} {
		if status, _ := get(LedgerSpenden, bad[0], int64(bad[1]), bad[2], testSecret); status != http.StatusBadRequest {
			t.Errorf("%v: %d", bad, status)
		}
	}
}
