package api

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// pairOf is pair_account_id of e, "" for null.
func pairOf(e store.Entry) string {
	if e.PairAccountID == nil {
		return ""
	}
	return *e.PairAccountID
}

// halfOn returns the half of the transfer pair on account.
func halfOn(t *testing.T, pair []store.Entry, account string) store.Entry {
	t.Helper()
	for _, e := range pair {
		if e.AccountID == account {
			return e
		}
	}
	t.Fatalf("no half on %s", account)
	return store.Entry{}
}

// TestPairAccountScope: pair_account_id names the account of the other
// half where the session may see it: always with finanzen.lesen, for a
// sub cash box alone only its own accounts; the ID of B1 never shows to
// it. Reversing K1↔K3 answers with own accounts, K1↔B1 stays 404
// (F3c-iv AK 2).
func TestPairAccountScope(t *testing.T) {
	for _, tc := range []struct {
		name   string
		rights []string
		// wantB1 tells whether the half of K1↔B1 names B1; reverseB1 is
		// the status of reversing it.
		wantB1    bool
		reverseB1 int
	}{
		{"lesen + buchen", []string{RightRead, RightBook}, true, http.StatusCreated},
		{"lesen + teilkasse", []string{RightRead, RightSubCash}, true, http.StatusNotFound},
		{"teilkasse", []string{RightSubCash}, false, http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newSubCash(t)
			who := b.signIn("sub-teil", tc.rights...)
			own := halfOn(t, b.book(b.transfer(b.cash.ID, b.k3.ID, "2026-11-24", 100)), b.cash.ID)
			foreign := halfOn(t, b.book(b.transfer(b.bank.ID, b.cash.ID, "2026-11-24", 200)), b.cash.ID)
			wantForeign := ""
			if tc.wantB1 {
				wantForeign = b.bank.ID
			}
			var bodies []string

			w := b.do(who, "GET", "/api/entries?account_id="+b.cash.ID+"&year=2026", nil)
			mustStatus(t, w, http.StatusOK)
			bodies = append(bodies, w.Body.String())
			got := map[string]string{}
			for _, e := range decodeBody[listView](t, w).Entries {
				got[e.ID] = pairOf(e)
			}
			if got[own.ID] != b.k3.ID || got[foreign.ID] != wantForeign {
				t.Fatalf("list: own %q, foreign %q, want %q", got[own.ID], got[foreign.ID], wantForeign)
			}
			for id, want := range map[string]string{own.ID: b.k3.ID, foreign.ID: wantForeign} {
				w := b.do(who, "GET", "/api/entries/"+id, nil)
				mustStatus(t, w, http.StatusOK)
				bodies = append(bodies, w.Body.String())
				if p := pairOf(decodeBody[store.Entry](t, w)); p != want {
					t.Fatalf("get %s: %q, want %q", id, p, want)
				}
			}

			w = b.do(who, "POST", "/api/entries/"+own.ID+"/reverse", map[string]any{"booked_on": "2026-11-25", "reason": "Irrtum"})
			mustStatus(t, w, http.StatusCreated)
			bodies = append(bodies, w.Body.String())
			rev := decodeBody[entriesView](t, w).Entries
			if len(rev) != 2 || pairOf(halfOn(t, rev, b.cash.ID)) != b.k3.ID || pairOf(halfOn(t, rev, b.k3.ID)) != b.cash.ID {
				t.Fatalf("reversal %+v", rev)
			}
			w = b.do(who, "POST", "/api/entries/"+foreign.ID+"/reverse", map[string]any{"booked_on": "2026-11-25", "reason": "Irrtum"})
			mustStatus(t, w, tc.reverseB1)

			if !tc.wantB1 {
				for _, body := range bodies {
					if strings.Contains(body, b.bank.ID) {
						t.Fatalf("answer shows B1: %s", body)
					}
				}
			}
		})
	}
}

// TestPairAccountNoLeak: no route open to a sub cash box alone shows the
// ID of B1, though entries of K1 have their other half there (fail
// closed for every answer with entries, F3c-iv).
func TestPairAccountNoLeak(t *testing.T) {
	b := newSubCash(t)
	inK1 := halfOn(t, b.book(b.transfer(b.bank.ID, b.cash.ID, "2026-11-20", 300)), b.cash.ID)
	b.book(b.transfer(b.cash.ID, b.bank.ID, "2026-11-20", 100))
	ownPair := halfOn(t, b.book(b.transfer(b.cash.ID, b.k3.ID, "2026-11-20", 100)), b.cash.ID)
	draft := b.draft(b.cash.ID)
	count := b.count(b.cash.ID, "2026-11-21", b.preview(b.cash.ID, "2026-11-21").BookCents)
	ctx := context.Background()
	own, err := b.store.RequestReverse(ctx, ownPair.ID, "2026-11-25", "Irrtum", "sub-teil")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.store.RequestReverse(ctx, inK1.ID, "2026-11-25", "Irrtum", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	routes := 0
	for _, rt := range b.srv.routes() {
		if rt.partial == partialDeny {
			continue
		}
		routes++
		method, target := fill(rt.pattern, b.cash.ID, count.ID)
		var body any
		switch rt.pattern {
		case "GET /api/entries":
			target += "?account_id=" + b.cash.ID + "&year=2026"
		case "GET /api/entries/{id}":
			target = "/api/entries/" + inK1.ID
		case "POST /api/entries/{id}/reverse":
			target = "/api/entries/" + ownPair.ID + "/reverse"
			body = map[string]any{"booked_on": "2026-11-25", "reason": "Irrtum"}
		case "POST /api/entries":
			body = b.transfer(b.k3.ID, b.cash.ID, "2026-11-25", 100)
		case "GET /api/drafts/{id}", "PUT /api/drafts/{id}", "DELETE /api/drafts/{id}":
			target = strings.Replace(target, b.cash.ID, draft, 1)
			if method == "PUT" {
				body = map[string]any{"account_id": b.cash.ID, "payload": map[string]any{}}
			}
		case "POST /api/drafts":
			body = map[string]any{"account_id": b.cash.ID, "payload": map[string]any{}}
		case "GET /api/approvals/{id}":
			target = "/api/approvals/" + own.ID
		case "POST /api/approvals/{id}/cancel":
			target, body = "/api/approvals/"+own.ID+"/cancel", confirmed
		case "GET /api/accounts/{id}/count":
			target += "?day=2026-11-25"
		case "GET /api/accounts/{id}/counts":
			target += "?year=2026"
		case "POST /api/accounts/{id}/counts":
			book := b.preview(b.cash.ID, "2026-11-25").BookCents
			body = b.countBody("2026-11-25", book, book, 0)
		}
		w := b.do(b.teil, method, target, body)
		if w.Code >= 300 {
			t.Errorf("%s: %d %s", rt.pattern, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), b.bank.ID) {
			t.Errorf("%s shows B1: %s", rt.pattern, w.Body.String())
		}
	}
	if routes < 20 {
		t.Fatalf("%d routes open to a sub cash box", routes)
	}
}
