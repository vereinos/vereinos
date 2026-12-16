package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/coredir"
	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// subCashBooks is books with the cash box K3 beside K1, both assigned to
// the role festkasse, whose holder is sub-teil; B1 is no sub cash box.
// teil is a session of sub-teil with finanzen.teilkasse only, norole one
// of sub-ohne (no role) with the same right.
type subCashBooks struct {
	books
	k3           store.Account
	teil, norole *http.Cookie
}

func newSubCash(t *testing.T) subCashBooks {
	t.Helper()
	b := subCashBooks{books: newBooks(t)}
	b.k3 = b.createAccount(b.kasse, map[string]any{"code": "K3", "name": "Festkasse", "kind": "CASH", "cash_mode": "LEDGER"})
	mustStatus(t, b.do(b.kasse, "PUT", "/api/accounts/"+b.k3.ID+"/opening/2026", map[string]any{"amount_cents": cashOpening}), http.StatusOK)
	b.core.SetRoles("festkasse", "kassenwart", "vorstand")
	b.core.SetMembers("festkasse", "sub-teil")
	for _, id := range []string{b.cash.ID, b.k3.ID} {
		mustStatus(t, b.do(b.kasse, "PUT", "/api/accounts/"+id+"/sub-cash", map[string]any{"role_ids": []string{"festkasse"}}), http.StatusOK)
	}
	b.teil = b.signIn("sub-teil", RightSubCash)
	b.norole = b.signIn("sub-ohne", RightSubCash)
	return b
}

// coreDown makes the role directory fail and lets the cache expire.
func (b subCashBooks) coreDown() {
	b.core.SetRolesStatus(http.StatusInternalServerError)
	b.now = b.now.Add(coredir.MaxAge)
}

// draft saves a draft on account as kasse and returns its ID.
func (b subCashBooks) draft(account string) string {
	b.t.Helper()
	w := b.do(b.kasse, "POST", "/api/drafts", map[string]any{"account_id": account, "payload": map[string]any{"text": "Wechselgeld"}})
	mustStatus(b.t, w, http.StatusCreated)
	return decodeBody[store.Draft](b.t, w).ID
}

// fill replaces {id}, {year} and {count} in the pattern of a route.
func fill(pattern, id, count string) (method, target string) {
	method, target, _ = strings.Cut(pattern, " ")
	target = strings.NewReplacer("{id}", id, "{year}", "2026", "{count}", count).Replace(target)
	return method, target
}

// TestPartialDefault: a route without partial is closed to a sub cash
// box, whatever its right (AK 4).
func TestPartialDefault(t *testing.T) {
	b := newSubCash(t)
	called := false
	probe := b.srv.api(route{pattern: "GET /api/probe", right: RightRead, handler: func(w http.ResponseWriter, _ *http.Request, _ *session.Session, _ scope) {
		called = true
		w.WriteHeader(http.StatusOK)
	}})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/probe", probe)
	b.handler = mux
	wantError(t, b.do(b.teil, "GET", "/api/probe", nil), http.StatusForbidden, "forbidden")
	if called {
		t.Fatal("probe ran")
	}
	mustStatus(t, b.do(b.kasse, "GET", "/api/probe", nil), http.StatusOK)
}

// TestPartialTable: the routes open to a sub cash box are exactly those
// of the table in the spec (AK 4).
func TestPartialTable(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	want := map[string]partialAccess{
		"GET /api/me": partialAllow, "GET /api/years": partialAllow, "GET /api/categories": partialAllow, "GET /api/cost-centers": partialAllow,
		"GET /api/accounts": partialFiltered, "GET /api/entries": partialFiltered, "GET /api/entries/{id}": partialFiltered,
		"POST /api/entries": partialFiltered, "POST /api/entries/{id}/reverse": partialFiltered,
		"GET /api/drafts": partialFiltered, "POST /api/drafts": partialFiltered, "GET /api/drafts/{id}": partialFiltered,
		"PUT /api/drafts/{id}": partialFiltered, "DELETE /api/drafts/{id}": partialFiltered, "GET /api/restore": partialFiltered,
		"GET /api/accounts/{id}/count": partialFiltered, "POST /api/accounts/{id}/counts": partialFiltered,
		"GET /api/accounts/{id}/counts": partialFiltered, "GET /api/accounts/{id}/counts/{count}": partialFiltered,
		"GET /api/accounts/{id}/counts/{count}/report": partialFiltered,
		"GET /api/approvals":                           partialFiltered, "GET /api/approvals/{id}": partialFiltered, "POST /api/approvals/{id}/cancel": partialFiltered,
	}
	got := map[string]partialAccess{}
	for _, rt := range e.srv.routes() {
		if rt.partial != partialDeny {
			got[rt.pattern] = rt.partial
		}
	}
	for p, a := range want {
		if got[p] != a {
			t.Errorf("%s: %d, want %d", p, got[p], a)
		}
		delete(got, p)
	}
	for p := range got {
		t.Errorf("%s is open to a sub cash box", p)
	}
}

// TestSubCashEmptyScope: with finanzen.teilkasse and no role every route
// closed to it answers 403, and no route shows anything of an account
// (AK 3).
func TestSubCashEmptyScope(t *testing.T) {
	b := newSubCash(t)
	entry := b.book(b.income(b.cash.ID, "2026-11-20", 1_000))[0]
	draft := b.draft(b.cash.ID)
	count := b.count(b.cash.ID, "2026-11-21", b.preview(b.cash.ID, "2026-11-21").BookCents)
	secrets := []string{b.cash.ID, b.bank.ID, b.k3.ID, entry.ID, draft, count.ID, "Barkasse", "Girokonto", "Festkasse", "Spende Sommerfest"}
	for _, rt := range b.srv.routes() {
		method, target := fill(rt.pattern, b.cash.ID, count.ID)
		switch {
		case strings.HasPrefix(target, "/api/entries/"):
			target = strings.Replace(target, b.cash.ID, entry.ID, 1)
		case strings.HasPrefix(target, "/api/drafts/"):
			target = strings.Replace(target, b.cash.ID, draft, 1)
		case target == "/api/entries":
			target += "?account_id=" + b.cash.ID + "&year=2026"
		case strings.HasSuffix(target, "/count"):
			target += "?day=2026-11-21"
		case strings.HasSuffix(target, "/counts") && method == "GET":
			target += "?year=2026"
		}
		var body any
		if method != "GET" && method != "DELETE" {
			body = map[string]any{}
			switch rt.pattern {
			case "POST /api/entries":
				body = b.income(b.cash.ID, "2026-11-22", 100)
			case "POST /api/drafts", "PUT /api/drafts/{id}":
				body = map[string]any{"account_id": b.cash.ID, "payload": map[string]any{}}
			}
		}
		w := b.do(b.norole, method, target, body)
		if rt.partial == partialDeny && w.Code != http.StatusForbidden {
			t.Errorf("%s: %d, want 403", rt.pattern, w.Code)
		}
		for _, s := range secrets {
			if strings.Contains(w.Body.String(), s) {
				t.Errorf("%s shows %q: %s", rt.pattern, s, w.Body.String())
			}
		}
	}
}

// matrixCase is one route of TestSubCashMatrix: own builds the request
// on an account of the sub cash box (or the club for club), foreign on
// B1; want are the statuses for the sessions club (every right), own,
// foreign, norole (teilkasse without a role, own request) and down
// (teilkasse, own request, role directory failing).
type matrixCase struct {
	pattern                          string
	req                              func(b subCashBooks, account string) (target string, body any)
	club, own, foreign, norole, down int
}

// TestSubCashMatrix runs every route open to a sub cash box, and some
// closed ones, for the five kinds of session (AK 5–10).
func TestSubCashMatrix(t *testing.T) {
	plain := func(target string) func(subCashBooks, string) (string, any) {
		return func(subCashBooks, string) (string, any) { return target, nil }
	}
	entryOn := func(b subCashBooks, account string) string {
		return b.book(b.income(account, "2026-11-20", 1_000))[0].ID
	}
	countOn := func(b subCashBooks, account string) string {
		if account == b.bank.ID {
			return store.NewUUID()
		}
		day := map[string]string{b.cash.ID: "2026-11-21", b.k3.ID: "2026-11-22"}[account]
		var list struct {
			Counts []store.Count `json:"counts"`
		}
		w := b.do(b.kasse, "GET", "/api/accounts/"+account+"/counts?year=2026", nil)
		mustStatus(b.t, w, http.StatusOK)
		list = decodeBody[struct {
			Counts []store.Count `json:"counts"`
		}](b.t, w)
		if len(list.Counts) > 0 {
			return list.Counts[0].ID
		}
		return b.count(account, day, b.preview(account, day).BookCents).ID
	}
	cases := []matrixCase{
		{"GET /api/me", plain("/api/me"), 200, 200, 200, 200, 200},
		{"GET /api/years", plain("/api/years"), 200, 200, 200, 200, 200},
		{"GET /api/categories", plain("/api/categories"), 200, 200, 200, 200, 200},
		{"GET /api/cost-centers", plain("/api/cost-centers"), 200, 200, 200, 200, 200},
		{"GET /api/accounts", plain("/api/accounts"), 200, 200, 200, 200, 503},
		{"GET /api/entries", func(_ subCashBooks, a string) (string, any) {
			return "/api/entries?account_id=" + a + "&year=2026", nil
		}, 200, 200, 403, 403, 503},
		{"GET /api/entries/{id}", func(b subCashBooks, a string) (string, any) { return "/api/entries/" + entryOn(b, a), nil }, 200, 200, 404, 404, 503},
		{"POST /api/entries", func(b subCashBooks, a string) (string, any) { return "/api/entries", b.income(a, "2026-11-24", 500) }, 201, 201, 403, 403, 503},
		{"POST /api/entries transfer", func(b subCashBooks, a string) (string, any) {
			from := b.cash.ID
			if a == b.cash.ID {
				from = b.k3.ID
			}
			return "/api/entries", b.transfer(from, a, "2026-11-24", 100)
		}, 201, 201, 403, 403, 503},
		{"POST /api/entries/{id}/reverse", func(b subCashBooks, a string) (string, any) {
			return "/api/entries/" + entryOn(b, a) + "/reverse", map[string]any{"booked_on": "2026-11-25", "reason": "Irrtum"}
		}, 201, 201, 404, 404, 503},
		{"GET /api/drafts", plain("/api/drafts"), 200, 200, 200, 200, 503},
		{"POST /api/drafts", func(_ subCashBooks, a string) (string, any) {
			return "/api/drafts", map[string]any{"account_id": a, "payload": map[string]any{}}
		}, 201, 201, 403, 403, 503},
		{"GET /api/drafts/{id}", func(b subCashBooks, a string) (string, any) { return "/api/drafts/" + b.draft(a), nil }, 200, 200, 404, 404, 503},
		{"PUT /api/drafts/{id}", func(b subCashBooks, a string) (string, any) {
			return "/api/drafts/" + b.draft(a), map[string]any{"account_id": a, "payload": map[string]any{}}
		}, 200, 200, 404, 404, 503},
		{"DELETE /api/drafts/{id}", func(b subCashBooks, a string) (string, any) { return "/api/drafts/" + b.draft(a), nil }, 204, 204, 404, 404, 503},
		{"GET /api/restore", plain("/api/restore"), 200, 200, 200, 200, 503},
		{"GET /api/accounts/{id}/count", func(_ subCashBooks, a string) (string, any) {
			return "/api/accounts/" + a + "/count?day=2026-11-25", nil
		}, 200, 200, 404, 404, 503},
		{"POST /api/accounts/{id}/counts", func(b subCashBooks, a string) (string, any) {
			if a == b.bank.ID {
				return "/api/accounts/" + a + "/counts", b.countBody("2026-11-25", 0, 0, 0)
			}
			book := b.preview(a, "2026-11-25").BookCents
			return "/api/accounts/" + a + "/counts", b.countBody("2026-11-25", book, book, 0)
		}, 201, 201, 404, 404, 503},
		{"GET /api/accounts/{id}/counts", func(_ subCashBooks, a string) (string, any) { return "/api/accounts/" + a + "/counts?year=2026", nil }, 200, 200, 404, 404, 503},
		{"GET /api/accounts/{id}/counts/{count}", func(b subCashBooks, a string) (string, any) {
			return "/api/accounts/" + a + "/counts/" + countOn(b, a), nil
		}, 200, 200, 404, 404, 503},
		{"GET /api/accounts/{id}/counts/{count}/report", func(b subCashBooks, a string) (string, any) {
			return "/api/accounts/" + a + "/counts/" + countOn(b, a) + "/report", nil
		}, 200, 200, 404, 404, 503},
		{"GET /api/years/{year}/overview", plain("/api/years/2026/overview"), 200, 403, 403, 403, 403},
		{"GET /api/years/{year}/overview.csv", plain("/api/years/2026/overview.csv"), 200, 403, 403, 403, 403},
		{"GET /api/years/{year}/overview.html", plain("/api/years/2026/overview.html"), 200, 403, 403, 403, 403},
		{"GET /api/years/{year}/report", plain("/api/years/2026/report"), 200, 403, 403, 403, 403},
		{"GET /api/years/{year}/chain", plain("/api/years/2026/chain"), 200, 403, 403, 403, 403},
		{"GET /api/settings", plain("/api/settings"), 200, 403, 403, 403, 403},
		{"GET /api/sub-cash", plain("/api/sub-cash"), 200, 403, 403, 403, 403},
	}
	for _, tc := range cases {
		t.Run(strings.ReplaceAll(tc.pattern, "/", "_"), func(t *testing.T) {
			b := newSubCash(t)
			method, _, _ := strings.Cut(tc.pattern, " ")
			for _, run := range []struct {
				name    string
				cookie  *http.Cookie
				account string
				want    int
			}{
				{"club", b.kasse, b.cash.ID, tc.club},
				{"own", b.teil, b.k3.ID, tc.own},
				{"foreign", b.teil, b.bank.ID, tc.foreign},
				{"norole", b.norole, b.cash.ID, tc.norole},
				{"down", b.teil, b.cash.ID, tc.down},
			} {
				target, body := tc.req(b, run.account)
				if run.name == "down" {
					b.coreDown()
				}
				w := b.do(run.cookie, method, target, body)
				if w.Code != run.want {
					t.Errorf("%s: %d, want %d: %s", run.name, w.Code, run.want, w.Body.String())
				}
				if run.want == http.StatusServiceUnavailable {
					wantError(t, w, run.want, "core_unavailable")
				}
			}
		})
	}
}

// TestSubCashViews: the lists of a sub cash box show only its accounts,
// drafts and next numbers; /api/me names its accounts (AK 5, 7).
func TestSubCashViews(t *testing.T) {
	b := newSubCash(t)
	b.draft(b.cash.ID)
	b.draft(b.bank.ID)
	w := b.do(b.teil, "GET", "/api/accounts?year=2026", nil)
	mustStatus(t, w, http.StatusOK)
	var ids []string
	for _, a := range decodeBody[accountsView](t, w).Accounts {
		ids = append(ids, a.ID)
	}
	want := slices.Sorted(slices.Values([]string{b.cash.ID, b.k3.ID}))
	if slices.Sort(ids); !slices.Equal(ids, want) {
		t.Fatalf("accounts %v, want %v", ids, want)
	}
	drafts := decodeBody[draftsView](t, b.do(b.teil, "GET", "/api/drafts", nil)).Drafts
	if len(drafts) != 1 || drafts[0].AccountID != b.cash.ID {
		t.Fatalf("drafts %+v", drafts)
	}
	if n := len(decodeBody[draftsView](t, b.do(b.kasse, "GET", "/api/drafts", nil)).Drafts); n != 2 {
		t.Fatalf("club drafts %d", n)
	}
	me := decodeBody[struct {
		Rights  []string `json:"rights"`
		SubCash *struct {
			AccountIDs []string `json:"account_ids"`
		} `json:"sub_cash"`
	}](t, b.do(b.teil, "GET", "/api/me", nil))
	if me.SubCash == nil || !slices.Equal(me.SubCash.AccountIDs, want) || !slices.Equal(me.Rights, []string{RightSubCash}) {
		t.Fatalf("me %+v", me)
	}
	if body := b.do(b.kasse, "GET", "/api/me", nil).Body.String(); strings.Contains(body, "sub_cash") {
		t.Fatalf("me of the club %s", body)
	}
	// A draft of B1 is no draft for a booking either.
	foreign := b.draft(b.bank.ID)
	in := b.income(b.cash.ID, "2026-11-24", 100)
	in["draft_id"] = foreign
	wantError(t, b.do(b.teil, "POST", "/api/entries", in), http.StatusNotFound, "draft_not_found")
	own := b.draft(b.cash.ID)
	in["draft_id"] = own
	mustStatus(t, b.do(b.teil, "POST", "/api/entries", in), http.StatusCreated)
	// Moving an own draft to B1 is 403.
	d := b.draft(b.k3.ID)
	wantError(t, b.do(b.teil, "PUT", "/api/drafts/"+d, map[string]any{"account_id": b.bank.ID, "payload": map[string]any{}}), http.StatusForbidden, "forbidden")
}

// movingStore moves the draft id to the account to just before the store
// changes, deletes or books a draft, as a club-wide session could between
// the check of a handler and the action.
type movingStore struct {
	Store
	id, to string
}

func (m movingStore) move(ctx context.Context) {
	d, err := m.Store.Draft(ctx, m.id)
	if err == nil {
		_, err = m.Store.UpdateDraft(ctx, m.id, m.to, d.Payload, store.AnyAccount)
	}
	if err != nil {
		panic(err)
	}
}

func (m movingStore) UpdateDraft(ctx context.Context, id, accountID string, payload json.RawMessage, within func(string) bool) (store.Draft, error) {
	m.move(ctx)
	return m.Store.UpdateDraft(ctx, id, accountID, payload, within)
}

func (m movingStore) DeleteDraft(ctx context.Context, id string, within func(string) bool) error {
	m.move(ctx)
	return m.Store.DeleteDraft(ctx, id, within)
}

func (m movingStore) BookDraft(ctx context.Context, id string, in store.NewEntry, sub string, within func(string) bool) ([]store.Entry, error) {
	m.move(ctx)
	return m.Store.BookDraft(ctx, id, in, sub, within)
}

// TestSubCashDraftMoved: a draft moved to B1 between the check of the
// handler and the action is not changed, deleted or booked by a sub cash
// box of K1 (404 draft_not_found); it stays on B1 as it was.
func TestSubCashDraftMoved(t *testing.T) {
	b := newSubCash(t)
	in := b.income(b.cash.ID, "2026-11-24", 100)
	for _, tc := range []struct {
		name, method, path string
		body               func(id string) any
	}{
		{"update", "PUT", "/api/drafts/", func(string) any {
			return map[string]any{"account_id": b.cash.ID, "payload": map[string]any{"text": "zurück"}}
		}},
		{"delete", "DELETE", "/api/drafts/", func(string) any { return nil }},
		{"book", "POST", "/api/entries", func(id string) any { in["draft_id"] = id; return in }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := b.draft(b.cash.ID)
			b.srv.Store = movingStore{Store: b.store, id: id, to: b.bank.ID}
			defer func() { b.srv.Store = b.store }()
			path := tc.path
			if tc.method != "POST" {
				path += id
			}
			wantError(t, b.do(b.teil, tc.method, path, tc.body(id)), http.StatusNotFound, "draft_not_found")
			d, err := b.store.Draft(context.Background(), id)
			if err != nil || d.AccountID != b.bank.ID || string(d.Payload) != `{"text":"Wechselgeld"}` {
				t.Fatalf("draft %+v %v", d, err)
			}
		})
	}
	if n := len(decodeBody[entriesView](t, b.do(b.kasse, "GET", "/api/entries?account_id="+b.cash.ID+"&year=2026", nil)).Entries); n != 0 {
		t.Fatalf("%d entries booked", n)
	}
}

// TestSubCashBooking: a transfer with B1 is 403 either way, a reversal
// of a transfer with a half on B1 404; the restore lock holds (AK 6).
func TestSubCashBooking(t *testing.T) {
	b := newSubCash(t)
	wantError(t, b.do(b.teil, "POST", "/api/entries", b.transfer(b.bank.ID, b.cash.ID, "2026-11-24", 100)), http.StatusForbidden, "forbidden")
	pair := b.book(b.transfer(b.bank.ID, b.cash.ID, "2026-11-24", 100))
	for _, e := range pair {
		wantError(t, b.do(b.teil, "POST", "/api/entries/"+e.ID+"/reverse", map[string]any{"booked_on": "2026-11-25", "reason": "Irrtum"}),
			http.StatusNotFound, "not_found")
	}
	mustStatus(t, b.do(b.teil, "GET", "/api/entries/"+pair[1].ID, nil), http.StatusOK)
	wantError(t, b.do(b.teil, "GET", "/api/entries/"+store.NewUUID(), nil), http.StatusNotFound, "not_found")
	wantError(t, b.do(b.teil, "POST", "/api/entries/"+store.NewUUID()+"/reverse", map[string]any{"booked_on": "2026-11-25", "reason": "x"}),
		http.StatusNotFound, "not_found")
}

// TestSubCashRestoreLock: booking and reversing on an own account answer
// 409 restore_unconfirmed while a restore waits (AK 6).
func TestSubCashRestoreLock(t *testing.T) {
	b, marker := restoreBooks(t)
	entry := b.book(b.income(b.bank.ID, "2026-11-20", 100))[0]
	b.core.SetRoles("festkasse")
	b.core.SetMembers("festkasse", "sub-teil")
	mustStatus(t, b.do(b.kasse, "PUT", "/api/accounts/"+b.bank.ID+"/sub-cash", map[string]any{"role_ids": []string{"festkasse"}}), http.StatusOK)
	teil := b.signIn("sub-teil", RightSubCash)
	if err := os.WriteFile(marker, []byte("2026-11-24T03:00:00Z\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantError(t, b.do(teil, "POST", "/api/entries", b.income(b.bank.ID, "2026-11-21", 100)), http.StatusConflict, "restore_unconfirmed")
	wantError(t, b.do(teil, "POST", "/api/entries/"+entry.ID+"/reverse", map[string]any{"booked_on": "2026-11-25", "reason": "Irrtum"}),
		http.StatusConflict, "restore_unconfirmed")
}

// TestSubCashExpiry: a holder removed from the role loses the account
// within coredir.MaxAge (AK 9).
func TestSubCashExpiry(t *testing.T) {
	b := newSubCash(t)
	accounts := func() int {
		w := b.do(b.teil, "GET", "/api/accounts", nil)
		mustStatus(t, w, http.StatusOK)
		return len(decodeBody[accountsView](t, w).Accounts)
	}
	if n := accounts(); n != 2 {
		t.Fatalf("%d accounts", n)
	}
	b.core.SetMembers("festkasse", "sub-other")
	b.now = b.now.Add(coredir.MaxAge - time.Second)
	if n := accounts(); n != 2 {
		t.Fatalf("%d accounts within MaxAge", n)
	}
	b.now = b.now.Add(time.Second)
	if n := accounts(); n != 0 {
		t.Fatalf("%d accounts after MaxAge", n)
	}
	// A role deleted at the core counts for nothing either.
	b.core.SetMembers("festkasse", "sub-teil")
	b.core.SetRoles("kassenwart", "vorstand")
	b.now = b.now.Add(coredir.MaxAge)
	if n := accounts(); n != 0 {
		t.Fatalf("%d accounts of a deleted role", n)
	}
	// /api/me without sub_cash when the core fails, still 200.
	b.coreDown()
	w := b.do(b.teil, "GET", "/api/me", nil)
	mustStatus(t, w, http.StatusOK)
	if strings.Contains(w.Body.String(), "sub_cash") {
		t.Fatalf("me %s", w.Body.String())
	}
	b.core.SetRolesStatus(http.StatusForbidden)
	wantError(t, b.do(b.teil, "GET", "/api/accounts", nil), http.StatusServiceUnavailable, "core_unavailable")
}

// TestSubCashWithRead: lesen + teilkasse reads every account as before
// and books on its own only; buchen never asks the role directory
// (AK 10). The UI of F3c-iii relies on this contract: /api/me names the
// own accounts, drafts, reversals and the count preview stay on them,
// the list of counts is club-wide.
func TestSubCashWithRead(t *testing.T) {
	b := newSubCash(t)
	both := b.signIn("sub-teil", RightRead, RightSubCash)
	w := b.do(both, "GET", "/api/accounts", nil)
	mustStatus(t, w, http.StatusOK)
	if n := len(decodeBody[accountsView](t, w).Accounts); n != 3 {
		t.Fatalf("%d accounts", n)
	}
	mustStatus(t, b.do(both, "GET", "/api/years/2026/overview", nil), http.StatusOK)
	mustStatus(t, b.do(both, "POST", "/api/entries", b.income(b.cash.ID, "2026-11-24", 100)), http.StatusCreated)
	wantError(t, b.do(both, "POST", "/api/entries", b.income(b.bank.ID, "2026-11-24", 100)), http.StatusForbidden, "forbidden")

	me := decodeBody[struct {
		SubCash *struct {
			AccountIDs []string `json:"account_ids"`
		} `json:"sub_cash"`
	}](t, b.do(both, "GET", "/api/me", nil))
	own := slices.Sorted(slices.Values([]string{b.cash.ID, b.k3.ID}))
	if me.SubCash == nil || !slices.Equal(me.SubCash.AccountIDs, own) {
		t.Fatalf("me %+v, want %v", me.SubCash, own)
	}
	b.draft(b.cash.ID)
	b.draft(b.bank.ID)
	if drafts := decodeBody[draftsView](t, b.do(both, "GET", "/api/drafts", nil)).Drafts; len(drafts) != 1 || drafts[0].AccountID != b.cash.ID {
		t.Fatalf("drafts %+v", drafts)
	}
	bankEntry := b.book(b.income(b.bank.ID, "2026-11-20", 1_000))[0]
	wantError(t, b.do(both, "POST", "/api/entries/"+bankEntry.ID+"/reverse", map[string]any{"booked_on": "2026-11-25", "reason": "Irrtum"}),
		http.StatusNotFound, "not_found")
	mustStatus(t, b.do(both, "GET", "/api/entries/"+bankEntry.ID, nil), http.StatusOK)
	wantError(t, b.do(both, "GET", "/api/accounts/"+b.bank.ID+"/count?day=2026-11-25", nil), http.StatusNotFound, "not_found")
	// A cash box of the club outside the scope: its counts are read
	// club-wide, its count preview is closed like the bank's.
	k4 := b.createAccount(b.kasse, map[string]any{"code": "K4", "name": "Jugendkasse", "kind": "CASH", "cash_mode": "LEDGER"})
	mustStatus(t, b.do(b.kasse, "PUT", "/api/accounts/"+k4.ID+"/opening/2026", map[string]any{"amount_cents": cashOpening}), http.StatusOK)
	b.count(k4.ID, "2026-11-21", cashOpening)
	w = b.do(both, "GET", "/api/accounts/"+k4.ID+"/counts?year=2026", nil)
	mustStatus(t, w, http.StatusOK)
	if n := len(decodeBody[struct {
		Counts []store.Count `json:"counts"`
	}](t, w).Counts); n != 1 {
		t.Fatalf("%d counts of K4", n)
	}
	wantError(t, b.do(both, "GET", "/api/accounts/"+k4.ID+"/count?day=2026-11-25", nil), http.StatusNotFound, "not_found")
	mustStatus(t, b.do(both, "GET", "/api/accounts/"+b.cash.ID+"/count?day=2026-11-25", nil), http.StatusOK)

	booker := b.signIn("sub-buchen", RightRead, RightBook)
	b.coreDown()
	before, _ := b.core.RoleCalls()
	for _, tc := range []struct {
		method, target string
		body           any
		want           int
	}{
		{"GET", "/api/me", nil, 200},
		{"GET", "/api/accounts", nil, 200},
		{"POST", "/api/entries", b.income(b.bank.ID, "2026-11-24", 100), 201},
		{"GET", "/api/drafts", nil, 200},
	} {
		mustStatus(t, b.do(booker, tc.method, tc.target, tc.body), tc.want)
	}
	if after, _ := b.core.RoleCalls(); after != before {
		t.Fatalf("role directory asked for finanzen.buchen: %d → %d", before, after)
	}
}

// TestSubCashSetup: GET and PUT of the assignments; roles checked at the
// core, SCOPE_CHANGED without names, finanzen.scope to notify_role, and
// the assignment stays when the notification fails (AK 2, 11, 12).
func TestSubCashSetup(t *testing.T) {
	b := newBooks(t)
	b.core.SetRoles("festkasse", "jugend", "kassenwart", "vorstand")
	target := "/api/accounts/" + b.cash.ID + "/sub-cash"
	w := b.do(b.kasse, "PUT", target, map[string]any{"role_ids": []string{"jugend", "festkasse"}})
	mustStatus(t, w, http.StatusOK)
	if got := decodeBody[store.SubCash](t, w); got.AccountID != b.cash.ID || !slices.Equal(got.RoleIDs, []string{"festkasse", "jugend"}) {
		t.Fatalf("%+v", got)
	}
	w = b.do(b.kasse, "GET", "/api/sub-cash", nil)
	mustStatus(t, w, http.StatusOK)
	if got := decodeBody[subCashView](t, w).Assignments; len(got) != 1 || got[0].AccountID != b.cash.ID || len(got[0].RoleIDs) != 2 {
		t.Fatalf("%+v", got)
	}
	notes := b.core.Notifications()
	if len(notes) != 1 || notes[0].Kind != ScopeKind || notes[0].To.Role != "vorstand" || !strings.Contains(notes[0].Text["de"], "„Barkasse“") ||
		strings.Contains(notes[0].Key, "sub-") || notes[0].Title["en"] == "" {
		t.Fatalf("%+v", notes)
	}
	if n := b.query(`SELECT count(*) FROM audit_log WHERE action = 'SCOPE_CHANGED' AND object_id = ? AND detail = 'UPDATED'`, b.cash.ID); n != int64(1) {
		t.Fatalf("audit %v", n)
	}
	// The same roles again change nothing and tell nobody.
	mustStatus(t, b.do(b.kasse, "PUT", target, map[string]any{"role_ids": []string{"festkasse", "jugend"}}), http.StatusOK)
	if len(b.core.Notifications()) != 1 {
		t.Fatal("notified without a change")
	}
	b.core.SetNotifyStatus(http.StatusInternalServerError)
	mustStatus(t, b.do(b.kasse, "PUT", target, map[string]any{"role_ids": []string{"festkasse"}}), http.StatusOK)
	if got := decodeBody[subCashView](t, b.do(b.kasse, "GET", "/api/sub-cash", nil)).Assignments; len(got) != 1 || !slices.Equal(got[0].RoleIDs, []string{"festkasse"}) {
		t.Fatalf("after a failed notification %+v", got)
	}
	nine := []string{"a1", "a2", "a3", "a4", "a5", "a6", "a7", "a8", "a9"}
	for _, tc := range []struct {
		name   string
		target string
		body   any
		status int
		code   string
	}{
		{"unknown role", target, map[string]any{"role_ids": []string{"jugendwart"}}, 422, "unknown_role"},
		{"bad role", target, map[string]any{"role_ids": []string{"Jugend"}}, 400, "invalid"},
		{"twice", target, map[string]any{"role_ids": []string{"jugend", "jugend"}}, 400, "invalid"},
		{"no list", target, map[string]any{}, 400, "invalid"},
		{"null", target, map[string]any{"role_ids": nil}, 400, "invalid"},
		{"other field", target, map[string]any{"role_ids": []string{}, "x": 1}, 400, "invalid"},
		{"nine", target, map[string]any{"role_ids": nine}, 409, "too_many_roles"},
		{"unknown account", "/api/accounts/" + store.NewUUID() + "/sub-cash", map[string]any{"role_ids": []string{"jugend"}}, 404, "not_found"},
	} {
		w := b.do(b.kasse, "PUT", tc.target, tc.body)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), `"`+tc.code+`"`) {
			t.Errorf("%s: %d %s", tc.name, w.Code, w.Body.String())
		}
	}
	b.core.SetRolesStatus(http.StatusBadGateway)
	wantError(t, b.do(b.kasse, "PUT", target, map[string]any{"role_ids": []string{"jugend"}}), http.StatusServiceUnavailable, "core_unavailable")
	b.core.SetRolesStatus(0)
	reader := b.signIn("sub-lesen", RightRead, RightBook)
	wantError(t, b.do(reader, "PUT", target, map[string]any{"role_ids": []string{}}), http.StatusForbidden, "forbidden")
	wantError(t, b.do(reader, "GET", "/api/sub-cash", nil), http.StatusForbidden, "forbidden")

	logs := b.logs.String()
	for _, s := range []string{"sub-kasse", "sub-teil", "holder-of", "festkasse", "jugend", "Barkasse", b.cash.ID} {
		if strings.Contains(logs, s) {
			t.Errorf("log holds %q", s)
		}
	}
}

// TestSubCashLogs: the requests of a sub cash box log no subject, holder,
// amount or text (AK 12).
func TestSubCashLogs(t *testing.T) {
	b := newSubCash(t)
	mustStatus(t, b.do(b.teil, "POST", "/api/entries", b.income(b.cash.ID, "2026-11-24", 4711)), http.StatusCreated)
	mustStatus(t, b.do(b.teil, "GET", "/api/me", nil), http.StatusOK)
	b.coreDown()
	wantError(t, b.do(b.teil, "GET", "/api/accounts", nil), http.StatusServiceUnavailable, "core_unavailable")
	mustStatus(t, b.do(b.teil, "GET", "/api/me", nil), http.StatusOK)
	logs := b.logs.String()
	for _, s := range []string{"sub-teil", "sub-kasse", "festkasse", "4711", "Spende Sommerfest", b.cash.ID, b.k3.ID} {
		if strings.Contains(logs, s) {
			t.Errorf("log holds %q", s)
		}
	}
	if !strings.Contains(logs, "core unavailable") {
		t.Error("no line for the failing core")
	}
}

// TestRoles: GET /api/roles needs finanzen.einrichten (403 also with
// finanzen.teilkasse); it hands on exactly id and name of each role of
// the core, never its holders; a failing core is 503 core_unavailable,
// and neither the audit log nor the log names a role or holder (AK 1).
func TestRoles(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	e.core.SetRoles("abteilungskasse", "kassenwart")
	e.core.SetMembers("abteilungskasse", "sub-kai")
	type role struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	tests := []struct {
		name   string
		cookie *http.Cookie
		status int // of the roles at the core, 0 is normal
		want   int
		code   string
	}{
		{"no session", nil, 0, http.StatusUnauthorized, "unauthorized"},
		{"read only", e.signIn("sub-read", RightRead), 0, http.StatusForbidden, "forbidden"},
		{"sub cash box", e.signIn("sub-kai", RightSubCash), 0, http.StatusForbidden, "forbidden"},
		{"read and sub cash box", e.signIn("sub-kai2", RightRead, RightBook, RightSubCash), 0, http.StatusForbidden, "forbidden"},
		{"setup", e.signIn("sub-setup", RightRead, RightSetup), 0, http.StatusOK, ""},
		{"core fails", e.signIn("sub-setup2", RightRead, RightSetup), http.StatusInternalServerError, http.StatusServiceUnavailable, "core_unavailable"},
		{"core refuses", e.signIn("sub-setup3", RightRead, RightSetup), http.StatusForbidden, http.StatusServiceUnavailable, "core_unavailable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e.core.SetRolesStatus(tt.status)
			defer e.core.SetRolesStatus(0)
			w := e.do(tt.cookie, "GET", "/api/roles", nil)
			if tt.want != http.StatusOK {
				wantError(t, w, tt.want, tt.code)
				return
			}
			mustStatus(t, w, http.StatusOK)
			if strings.Contains(w.Body.String(), "members") || strings.Contains(w.Body.String(), "sub-kai") {
				t.Fatalf("holders in the answer: %s", w.Body.String())
			}
			var raw map[string][]map[string]any
			if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil || len(raw) != 1 {
				t.Fatalf("%s: %v", w.Body.String(), err)
			}
			for _, r := range raw["roles"] {
				if len(r) != 2 {
					t.Fatalf("more than id and name: %v", r)
				}
			}
			got := decodeBody[struct{ Roles []role }](t, w).Roles
			want := []role{{"abteilungskasse", "Rolle abteilungskasse"}, {"kassenwart", "Rolle kassenwart"}}
			if !slices.Equal(got, want) {
				t.Fatalf("%v", got)
			}
		})
	}
	if n := e.query(`SELECT count(*) FROM audit_log`); n != int64(0) {
		t.Fatalf("listing the roles wrote %v audit lines", n)
	}
	logs := e.logs.String()
	for _, s := range []string{"Rolle ", "abteilungskasse", "sub-kai\""} {
		if strings.Contains(logs, s) {
			t.Errorf("log names %q: %s", s, logs)
		}
	}
	if !strings.Contains(logs, `"route":"/api/roles"`) {
		t.Errorf("no request line: %s", logs)
	}
}

// TestSubCashCoreHangs: with a role directory that hangs, a sub cash box
// gets 503 core_unavailable after at most the limit and GET /api/me
// without sub_cash, while a session with the right of the route gets its
// answer at once without asking for roles; GET /api/roles and GET
// /api/departments answer 503 after at most the limit (g, h, AK 5, 6).
func TestSubCashCoreHangs(t *testing.T) {
	const limit, slack = 200 * time.Millisecond, time.Second
	b := newSubCash(t)
	e := b.env
	b.srv.Directory = coredir.New(coredir.Config{CoreURL: e.core.URL(), ClientID: moduleID, ClientSecret: secret,
		Client: &http.Client{Timeout: 15 * time.Second}, Timeout: limit,
		Now: func() time.Time { return e.now }, Logger: e.log})
	defer b.core.HoldRoles()()
	defer b.core.HoldDepartments()()
	setup := b.signIn("sub-setup", RightRead, RightSetup)
	// Read for the whole club beside the sub cash box: the route needs no
	// roles.
	reader := b.signIn("sub-leser", RightRead, RightSubCash)
	for _, tc := range []struct {
		name    string
		advance time.Duration // of the clock before the request
		cookie  *http.Cookie
		target  string
		status  int
		max     time.Duration
		asks    bool // the role directory
	}{
		{"club, filtered route", 0, b.kasse, "/api/accounts", http.StatusOK, 500 * time.Millisecond, false},
		{"read and sub cash box, filtered route", 0, reader, "/api/accounts", http.StatusOK, 500 * time.Millisecond, false},
		{"sub cash box, filtered route", 0, b.teil, "/api/accounts", http.StatusServiceUnavailable, limit + slack, true},
		{"sub cash box, within RetryAfter", 0, b.teil, "/api/accounts", http.StatusServiceUnavailable, 500 * time.Millisecond, false},
		{"sub cash box, me within RetryAfter", 0, b.teil, "/api/me", http.StatusOK, 500 * time.Millisecond, false},
		{"sub cash box, me", coredir.RetryAfter, b.teil, "/api/me", http.StatusOK, limit + slack, true},
		{"club, me", 0, b.kasse, "/api/me", http.StatusOK, 500 * time.Millisecond, false},
		{"roles", 0, setup, "/api/roles", http.StatusServiceUnavailable, limit + slack, true},
		{"departments", 0, setup, "/api/departments", http.StatusServiceUnavailable, limit + slack, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e.now = e.now.Add(tc.advance)
			before, _ := b.core.RoleCalls()
			start := time.Now()
			w := b.do(tc.cookie, "GET", tc.target, nil)
			if d := time.Since(start); d > tc.max {
				t.Fatalf("took %v, want at most %v", d, tc.max)
			}
			if tc.status == http.StatusServiceUnavailable {
				wantError(t, w, tc.status, "core_unavailable")
			} else {
				mustStatus(t, w, tc.status)
			}
			if tc.target == "/api/me" && strings.Contains(w.Body.String(), "sub_cash") {
				t.Fatalf("sub_cash without the core: %s", w.Body.String())
			}
			if after, _ := b.core.RoleCalls(); (after != before) != tc.asks {
				t.Fatalf("%d requests to the role directory", after-before)
			}
		})
	}
}
