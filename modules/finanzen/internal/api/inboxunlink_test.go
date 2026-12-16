package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// matchRow links the row n with entryID.
func (k *korb) matchRow(n int64, entryID string) {
	k.t.Helper()
	p := k.proposal(n)
	mustStatus(k.t, k.decide(n, "match", map[string]any{"payload_sha256": p.PayloadSHA256, "entry_id": entryID}), http.StatusOK)
}

// TestInboxUnlinkAPI: GET /api/inbox/{n} says whether a link can be taken
// back; taking it back makes the row open again without the account that
// linked it (also in /vos/export), writes INBOX_DECIDED/UNLINKED, leaves
// the entry as it was and frees the cutoff; refusals answer their code
// with why; two at once give one 200 and one not_matched; the log holds
// nothing of the row (F8-ii-e AK 7).
func TestInboxUnlinkAPI(t *testing.T) {
	k := newKorb(t)
	k.deliver(item(1, 1, "2026-03-02", 100), item(2, 1, "2026-03-02", 200))
	n := k.n(1, 1)
	if p := k.proposal(n); p.Unlink != nil || !strings.Contains(k.do(k.kasse, "GET", fmt.Sprintf("/api/inbox/%d", n), nil).Body.String(), `"unlink":null`) {
		t.Fatal("unlink on an open row")
	}
	wantError(t, k.decide(n, "unlink", nil), http.StatusConflict, "not_matched")
	e := k.book(k.income(k.bank.ID, "2026-03-03", 100))[0]
	entry := func() any {
		return k.query(`SELECT id || doc_no || booked_on || amount_cents || text || coalesce(line_key, '') || retain_until FROM entries WHERE id = ?`, e.ID)
	}
	before := entry()
	k.matchRow(n, e.ID)
	if !k.sourceFixed() {
		t.Fatal("not fixed after the link")
	}
	if p := k.proposal(n); p.Unlink == nil || *p.Unlink != "ok" || !strings.Contains(k.do(k.kasse, "GET", fmt.Sprintf("/api/inbox/%d", n), nil).Body.String(), `"unlink":"ok"`) {
		t.Fatalf("%v", p.Unlink)
	}
	if body := k.vosCall("GET", "/vos/export?subject=sub-kasse").Body.String(); !strings.Contains(body, korbID(1)+`/1","state":"MATCHED"`) {
		t.Fatalf("%s", body)
	}

	codes := make(chan int, 2)
	for range 2 {
		go func() { codes <- k.decide(n, "unlink", nil).Code }()
	}
	got := []int{<-codes, <-codes}
	if got[0]+got[1] != http.StatusOK+http.StatusConflict {
		t.Fatalf("%v", got)
	}
	it := k.proposal(n)
	if it.State != "NEW" || it.Reason != nil || it.DecidedAt != nil || it.EntryID != nil || it.RetainUntil != "2036-12-31" || it.Unlink != nil {
		t.Fatalf("%+v", it.InboxItem)
	}
	if got := k.query(`SELECT count(*) FROM ledger_inbox WHERE decided_by_sub IS NOT NULL`); got != int64(0) {
		t.Fatalf("%v subs", got)
	}
	if body := k.vosCall("GET", "/vos/export?subject=sub-kasse").Body.String(); strings.Contains(body, korbID(1)+`/1","state"`) {
		t.Fatalf("export still names the decision: %s", body)
	}
	if n := k.query(`SELECT count(*) FROM audit_log WHERE action = 'INBOX_DECIDED' AND detail = 'UNLINKED' AND object_id = ? AND sub = 'sub-kasse'`,
		"beitraege/"+korbID(1)+"/1"); n != int64(1) {
		t.Fatalf("%v UNLINKED", n)
	}
	if entry() != before {
		t.Fatal("entry changed")
	}
	if k.sourceFixed() {
		t.Fatal("still fixed after the unlink")
	}
	mustStatus(t, k.cutoff("2026-01-01", true), http.StatusOK)
	// The entry is free again, for this row or another.
	k.matchRow(n, e.ID)

	// A higher revision since: not_unlinkable with why, nothing changes.
	k.deliver(item(1, 2, "2026-03-04", 100))
	if p := k.proposal(n); p.Unlink == nil || *p.Unlink != "newer_rev" {
		t.Fatalf("%v", p.Unlink)
	}
	w := k.decide(n, "unlink", nil)
	wantError(t, w, http.StatusConflict, "not_unlinkable")
	if !strings.Contains(w.Body.String(), `"why":"newer_rev"`) {
		t.Fatal(w.Body.String())
	}
	if s := k.query(`SELECT state FROM ledger_inbox WHERE n = ?`, n); s != "MATCHED" {
		t.Fatalf("state %v", s)
	}
	wantError(t, k.decide(999, "unlink", nil), http.StatusNotFound, "not_found")
	wantError(t, k.do(k.kasse, "POST", "/api/inbox/abc/unlink", map[string]any{}), http.StatusNotFound, "not_found")
	for _, secret := range []string{korbText, e.ID, e.DocNo} {
		if strings.Contains(k.logs.String(), secret) {
			t.Errorf("log holds %q", secret)
		}
	}
}

// TestInboxUnlinkFail: every refusal of taking back a link has its code,
// none is a 500 (F8-ii-e AK 7).
func TestInboxUnlinkFail(t *testing.T) {
	k := newKorb(t)
	for _, tc := range []struct {
		err    error
		status int
		body   string
	}{
		{&store.UnlinkError{Err: store.ErrNotMatched}, 409, `{"error":"not_matched"}`},
		{fmt.Errorf("tx: %w", &store.UnlinkError{Err: store.ErrNotMatched}), 409, `{"error":"not_matched"}`},
		{&store.UnlinkError{Err: store.ErrNotUnlinkable, Why: store.UnlinkNewerRev}, 409, `{"error":"not_unlinkable","why":"newer_rev"}`},
		{&store.UnlinkError{Err: store.ErrNotUnlinkable, Why: store.UnlinkReversed}, 409, `{"error":"not_unlinkable","why":"reversed"}`},
		{&store.UnlinkError{Err: store.ErrNotUnlinkable, Why: store.UnlinkClosedYear}, 409, `{"error":"not_unlinkable","why":"closed_year"}`},
		{store.ErrNotFound, 404, `{"error":"not_found"}`},
		{store.ErrRestoreUnconfirmed, 409, `{"error":"restore_unconfirmed"}`},
		{errors.New("other"), 500, `{"error":"internal"}`},
	} {
		w := httptest.NewRecorder()
		k.srv.unlinkFail(w, httptest.NewRequest("POST", "/api/inbox/1/unlink", nil), tc.err)
		if w.Code != tc.status || strings.TrimSpace(w.Body.String()) != tc.body {
			t.Errorf("%v: %d %s", tc.err, w.Code, w.Body.String())
		}
	}
}

// TestUnlinkRecordsDocumented: /vos/records and docs/datenschutz/finanzen.md
// both say that removing a link clears decided_by_sub (F8-ii-e).
func TestUnlinkRecordsDocumented(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	w := e.vosCall("GET", "/vos/records")
	mustStatus(t, w, http.StatusOK)
	for _, want := range []string{"beim Lösen einer Verknüpfung wird das Feld sofort geleert", "taking back an ignore or a link clears the field at once"} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("/vos/records lacks %q", want)
		}
	}
	text, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "docs", "datenschutz", "finanzen.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"beim Lösen einer Verknüpfung (F8-ii-e) wird `decided_by_sub` ebenso sofort geleert", "`INBOX_DECIDED`/`UNLINKED`"} {
		if !strings.Contains(string(text), want) {
			t.Errorf("docs/datenschutz/finanzen.md lacks %q", want)
		}
	}
}
