package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/sdk/vosconform"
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
