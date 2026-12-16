package api

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// actionStore hands out every approval as one of action and decides
// without an effect: the gate of the routes is what is under test, the
// effects have their own tests. A confirmation by the requesting account
// is ErrSamePerson as in the store.
type actionStore struct {
	Store
	action string
}

func (s actionStore) Approval(ctx context.Context, id string) (store.Approval, error) {
	a, err := s.Store.Approval(ctx, id)
	a.Action = s.action
	return a, err
}

func (s actionStore) Approvals(ctx context.Context, state string) ([]store.Approval, error) {
	list, err := s.Store.Approvals(ctx, state)
	for i := range list {
		list[i].Action = s.action
	}
	return list, err
}

func (s actionStore) ConfirmApproval(ctx context.Context, id, _, sub string) (store.Approval, error) {
	a, err := s.Approval(ctx, id)
	if err != nil {
		return a, err
	}
	if a.RequestedBy(sub) {
		return store.Approval{}, store.ErrSamePerson
	}
	a.State = store.ApprovalConfirmed
	return a, nil
}

func (s actionStore) CancelApproval(ctx context.Context, id, sub string) (store.Approval, error) {
	a, err := s.Approval(ctx, id)
	if err != nil {
		return a, err
	}
	a.State = store.ApprovalDeclined
	if a.RequestedBy(sub) {
		a.State = store.ApprovalWithdrawn
	}
	return a, nil
}

// decideCase is a case of testdata/may_decide.json.
type decideCase struct {
	Action string   `json:"action"`
	Rights []string `json:"rights"`
	Want   bool     `json:"want"`
	Code   string   `json:"code"`
}

func decideCases(t *testing.T) []decideCase {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "may_decide.json"))
	if err != nil {
		t.Fatal(err)
	}
	var table struct {
		Cases []decideCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &table); err != nil {
		t.Fatal(err)
	}
	return table.Cases
}

// TestDecideNeedsRead: every case of may_decide.json through the routes,
// for each of the eight actions: another account's approval is 200 on
// confirm and cancel only with a group and finanzen.lesen, 403
// read_required with the group alone, 403 forbidden without the group;
// it sees it (GET by ID and in the list) exactly when it may decide. A
// sub cash box without a right of the routes gets 404 on cancel (outside
// its scope). The requesting account with buchen only, no lesen, sees its
// own approval of every action, withdraws it (200 WITHDRAWN) and cannot
// confirm it (same_person).
func TestDecideNeedsRead(t *testing.T) {
	b := newSubCash(t)
	b.fourEyes(true)
	e := b.book(b.income(b.bank.ID, "2026-11-20", 100))[0]
	requester := b.signIn("sub-antrag", RightBook)
	a := b.requestReverse(requester, e.ID)
	cases := decideCases(t)
	for _, action := range []string{store.ActionReverse, store.ActionFourEyesOff, store.ActionCloseYear, store.ActionOpenCashBox,
		store.ActionCloseCashBox, store.ActionAccountChange, store.ActionCountDifference, store.ActionSettingChange} {
		if !slices.ContainsFunc(cases, func(c decideCase) bool { return c.Action == action && c.Want }) ||
			!slices.ContainsFunc(cases, func(c decideCase) bool { return c.Action == action && c.Code == "read_required" }) {
			t.Fatalf("may_decide.json lacks a case with and without lesen for %s", action)
		}
	}
	b.srv.Store = actionStore{Store: b.store}
	defer func() { b.srv.Store = b.store }()
	for i, tc := range cases {
		t.Run(fmt.Sprintf("%s %v", tc.Action, tc.Rights), func(t *testing.T) {
			b.srv.Store = actionStore{Store: b.store, action: tc.Action}
			cookie := b.signIn(fmt.Sprintf("sub-case-%d", i), tc.Rights...)
			routes := slices.ContainsFunc(approvalRights, func(r string) bool { return slices.Contains(tc.Rights, r) })
			partial := !routes && slices.Contains(tc.Rights, RightSubCash)
			confirm := b.do(cookie, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256))
			cancel := b.do(cookie, "POST", "/api/approvals/"+a.ID+"/cancel", confirmed)
			get := b.do(cookie, "GET", "/api/approvals/"+a.ID, nil)
			list := b.do(cookie, "GET", "/api/approvals", nil)
			switch {
			case tc.Want:
				if got := decodeBody[store.Approval](t, confirm); confirm.Code != http.StatusOK || got.State != store.ApprovalConfirmed {
					t.Fatalf("confirm %d %s", confirm.Code, confirm.Body.String())
				}
				if got := decodeBody[store.Approval](t, cancel); cancel.Code != http.StatusOK || got.State != store.ApprovalDeclined {
					t.Fatalf("cancel %d %s", cancel.Code, cancel.Body.String())
				}
				mustStatus(t, get, http.StatusOK)
				if l := decodeBody[approvalsView](t, list).Approvals; len(l) != 1 || l[0].ID != a.ID {
					t.Fatalf("list %s", list.Body.String())
				}
			case partial:
				wantError(t, confirm, http.StatusForbidden, "forbidden")
				wantError(t, cancel, http.StatusNotFound, "not_found")
				wantError(t, get, http.StatusNotFound, "not_found")
			case !routes:
				wantError(t, confirm, http.StatusForbidden, "forbidden")
				wantError(t, cancel, http.StatusForbidden, "forbidden")
				wantError(t, get, http.StatusForbidden, "forbidden")
			default:
				wantError(t, confirm, http.StatusForbidden, tc.Code)
				wantError(t, cancel, http.StatusForbidden, tc.Code)
				wantError(t, get, http.StatusNotFound, "not_found")
				if l := decodeBody[approvalsView](t, list).Approvals; len(l) != 0 {
					t.Fatalf("list %s", list.Body.String())
				}
			}
			if !tc.Want && strings.Contains(get.Body.String()+list.Body.String(), stornoReason) {
				t.Fatalf("content shown: %s %s", get.Body.String(), list.Body.String())
			}
		})
	}
	for _, action := range []string{store.ActionReverse, store.ActionFourEyesOff, store.ActionCloseYear, store.ActionOpenCashBox,
		store.ActionCloseCashBox, store.ActionAccountChange, store.ActionCountDifference, store.ActionSettingChange} {
		b.srv.Store = actionStore{Store: b.store, action: action}
		w := b.do(requester, "GET", "/api/approvals", nil)
		if l := decodeBody[approvalsView](t, w).Approvals; len(l) != 1 || !l[0].Mine {
			t.Fatalf("%s: own list %s", action, w.Body.String())
		}
		mustStatus(t, b.do(requester, "GET", "/api/approvals/"+a.ID, nil), http.StatusOK)
		wantError(t, b.do(requester, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusForbidden, "same_person")
		w = b.do(requester, "POST", "/api/approvals/"+a.ID+"/cancel", confirmed)
		if got := decodeBody[store.Approval](t, w); w.Code != http.StatusOK || got.State != store.ApprovalWithdrawn {
			t.Fatalf("%s: withdraw %d %s", action, w.Code, w.Body.String())
		}
	}
}

// TestDecideWithoutRead: on the real store, an account with buchen only
// sees and withdraws its own reversal but not another's (404, list without
// it), and neither confirms nor declines it (403 read_required); with
// lesen it does. Nothing of the content reaches it.
func TestDecideWithoutRead(t *testing.T) {
	b := newSubCash(t)
	b.fourEyes(true)
	e1 := b.book(b.income(b.bank.ID, "2026-11-20", 100))[0]
	e2 := b.book(b.income(b.bank.ID, "2026-11-20", 200))[0]
	booker := b.signIn("sub-booker", RightBook)
	own := b.requestReverse(booker, e1.ID)
	foreign := b.requestReverse(b.kasse, e2.ID)

	w := b.do(booker, "GET", "/api/approvals", nil)
	mustStatus(t, w, http.StatusOK)
	if l := decodeBody[approvalsView](t, w).Approvals; len(l) != 1 || l[0].ID != own.ID || strings.Contains(w.Body.String(), foreign.ID) {
		t.Fatalf("%s", w.Body.String())
	}
	wantError(t, b.do(booker, "GET", "/api/approvals/"+foreign.ID, nil), http.StatusNotFound, "not_found")
	wantError(t, b.do(booker, "POST", "/api/approvals/"+foreign.ID+"/confirm", confirmBody(foreign.PayloadSHA256)), http.StatusForbidden,
		"read_required")
	wantError(t, b.do(booker, "POST", "/api/approvals/"+foreign.ID+"/cancel", confirmed), http.StatusForbidden, "read_required")
	if s := b.query(`SELECT state FROM approvals WHERE id = ?`, foreign.ID); s != "PENDING" {
		t.Fatalf("state %v", s)
	}
	w = b.do(booker, "POST", "/api/approvals/"+own.ID+"/cancel", confirmed)
	mustStatus(t, w, http.StatusOK)
	if got := decodeBody[store.Approval](t, w); got.State != store.ApprovalWithdrawn {
		t.Fatalf("%s", w.Body.String())
	}
	mustStatus(t, b.do(b.signIn("sub-booker-reader", RightRead, RightBook), "POST", "/api/approvals/"+foreign.ID+"/confirm",
		confirmBody(foreign.PayloadSHA256)), http.StatusOK)
	if logs := b.logs.String(); strings.Contains(logs, stornoReason) {
		t.Fatalf("log: %s", logs)
	}
}

// TestSubCashConfirmGap: a sub cash box with bestaetigen but without
// lesen could confirm every approval, its own scope unchecked by
// confirmApproval; now it is 403 read_required and sees none but its own.
// A sub cash box with lesen still confirms and declines none (403
// forbidden), sees none outside its accounts (404) and counts none (403).
func TestSubCashConfirmGap(t *testing.T) {
	b := newSubCash(t)
	b.fourEyes(true)
	onBank := b.requestReverse(b.kasse, b.book(b.income(b.bank.ID, "2026-11-20", 100))[0].ID)
	onCash := b.requestReverse(b.kasse, b.book(b.income(b.cash.ID, "2026-11-20", 100))[0].ID)

	confirmer := b.signIn("sub-teil", RightSubCash, RightConfirm)
	for _, a := range []store.Approval{onBank, onCash} {
		wantError(t, b.do(confirmer, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusForbidden, "read_required")
		wantError(t, b.do(confirmer, "POST", "/api/approvals/"+a.ID+"/cancel", confirmed), http.StatusForbidden, "read_required")
		wantError(t, b.do(confirmer, "GET", "/api/approvals/"+a.ID, nil), http.StatusNotFound, "not_found")
	}
	w := b.do(confirmer, "GET", "/api/approvals", nil)
	mustStatus(t, w, http.StatusOK)
	if l := decodeBody[approvalsView](t, w).Approvals; len(l) != 0 {
		t.Fatalf("%s", w.Body.String())
	}

	reader := b.signIn("sub-teil", RightSubCash, RightRead)
	for _, a := range []store.Approval{onBank, onCash} {
		wantError(t, b.do(reader, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusForbidden, "forbidden")
	}
	wantError(t, b.do(reader, "POST", "/api/approvals/"+onCash.ID+"/cancel", confirmed), http.StatusForbidden, "forbidden")
	wantError(t, b.do(reader, "POST", "/api/approvals/"+onBank.ID+"/cancel", confirmed), http.StatusNotFound, "not_found")
	wantError(t, b.do(reader, "GET", "/api/approvals/"+onBank.ID, nil), http.StatusNotFound, "not_found")
	wantError(t, b.do(reader, "GET", "/api/approvals/waiting", nil), http.StatusForbidden, "forbidden")
	for _, a := range []store.Approval{onBank, onCash} {
		if s := b.query(`SELECT state FROM approvals WHERE id = ?`, a.ID); s != "PENDING" {
			t.Fatalf("state %v", s)
		}
	}
}

// TestWaitingApprovals: GET /api/approvals/waiting counts the PENDING
// approvals of other accounts by action that a group of the session
// could decide (without lesen), and its own as mine; expired, decided and
// undecidable ones do not count. The answer holds exactly waiting and
// mine, each entry exactly action and count: no ID, amount, account,
// name or sub. A sub cash box alone, lesen alone and pruefen alone get
// 403.
func TestWaitingApprovals(t *testing.T) {
	b := newSubCash(t)
	b.fourEyes(true)
	entries := make([]store.Entry, 5)
	for i := range entries {
		entries[i] = b.book(b.income(b.bank.ID, "2026-11-20", int64(100+i)))[0]
	}
	expired := b.requestReverse(b.kasse, entries[0].ID)
	b.now = b.now.AddDate(0, 0, 8)
	day := b.now.Format("2006-01-02")
	request := func(cookie *http.Cookie, id string) store.Approval {
		t.Helper()
		w := b.do(cookie, "POST", "/api/entries/"+id+"/reverse", map[string]any{"booked_on": day, "reason": stornoReason})
		mustStatus(t, w, http.StatusAccepted)
		return decodeBody[approvalView](t, w).Approval
	}
	booker := b.signIn("sub-booker", RightBook)
	declined := request(b.kasse, entries[1].ID)
	mustStatus(t, b.do(b.signIn("sub-decider", RightRead, RightConfirm), "POST", "/api/approvals/"+declined.ID+"/cancel", confirmed), http.StatusOK)
	request(b.kasse, entries[2].ID)
	request(b.kasse, entries[3].ID)
	mine := request(booker, entries[4].ID)
	w := b.do(b.kasse, "PUT", "/api/settings", map[string]any{"small_business": true, "four_eyes": false})
	mustStatus(t, w, http.StatusAccepted)
	off := decodeBody[settingsRequested](t, w).Approval

	type count = waitingCount
	for _, tc := range []struct {
		name    string
		cookie  *http.Cookie
		waiting []count
		mine    int
	}{
		{"bestaetigen", b.signIn("sub-confirm", RightConfirm), []count{{store.ActionFourEyesOff, 1}, {store.ActionReverse, 3}}, 0},
		{"buchen", booker, []count{{store.ActionReverse, 2}}, 1},
		{"einrichten", b.signIn("sub-setup2", RightSetup), []count{{store.ActionFourEyesOff, 1}}, 0},
		{"abschliessen", b.signIn("sub-close2", RightClose), []count{}, 0},
		{"lesen and bestaetigen", b.signIn("sub-board", RightRead, RightConfirm), []count{{store.ActionFourEyesOff, 1}, {store.ActionReverse, 3}}, 0},
		{"kasse", b.kasse, []count{{store.ActionReverse, 1}}, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := b.do(tc.cookie, "GET", "/api/approvals/waiting", nil)
			mustStatus(t, w, http.StatusOK)
			var raw map[string]json.RawMessage
			if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
				t.Fatal(err)
			}
			if keys := slices.Sorted(maps.Keys(raw)); !slices.Equal(keys, []string{"mine", "waiting"}) {
				t.Fatalf("keys %v", keys)
			}
			var items []map[string]json.RawMessage
			if err := json.Unmarshal(raw["waiting"], &items); err != nil {
				t.Fatal(err)
			}
			for _, item := range items {
				if keys := slices.Sorted(maps.Keys(item)); !slices.Equal(keys, []string{"action", "count"}) {
					t.Fatalf("keys %v", keys)
				}
			}
			got := decodeBody[waitingView](t, w)
			if !slices.Equal(got.Waiting, tc.waiting) || got.Mine != tc.mine {
				t.Fatalf("%s", w.Body.String())
			}
			body := w.Body.String()
			for _, s := range []string{expired.ID, declined.ID, mine.ID, off.ID, "sub-", stornoReason, b.bank.ID} {
				if strings.Contains(body, s) {
					t.Fatalf("%q in %s", s, body)
				}
			}
		})
	}
	for _, cookie := range []*http.Cookie{b.teil, b.signIn("sub-reader", RightRead), b.signIn("sub-audit", RightRead, RightAudit)} {
		wantError(t, b.do(cookie, "GET", "/api/approvals/waiting", nil), http.StatusForbidden, "forbidden")
	}
	if s := b.query(`SELECT state FROM approvals WHERE id = ?`, expired.ID); s != "EXPIRED" {
		t.Fatalf("state %v", s)
	}
}

// TestApprovalReadersNeedRead: /vos/records and docs/datenschutz/finanzen.md
// name finanzen.lesen as the condition to see an approval one did not
// request.
func TestApprovalReadersNeedRead(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	w := e.vosCall("GET", "/vos/records")
	mustStatus(t, w, http.StatusOK)
	doc, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "docs", "datenschutz", "finanzen.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		"Zugänge, die eine Freigabe entscheiden dürfen, jeweils mit finanzen.lesen",
		"Accounts that may decide an approval, each with finanzen.lesen",
		"Funktionsnamen sehen damit auch Zugänge mit finanzen.lesen und finanzen.bestaetigen",
		"oder (mit finanzen.lesen) entscheiden",
	} {
		if !strings.Contains(w.Body.String(), s) {
			t.Errorf("records lack %q", s)
		}
	}
	for _, s := range []string{"jeweils zusammen mit `finanzen.lesen`", "ohne `finanzen.lesen` nur die eigenen"} {
		if !strings.Contains(string(doc), s) {
			t.Errorf("docs lack %q", s)
		}
	}
}
