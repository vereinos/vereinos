package inbox

import (
	"bytes"
	"database/sql"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
)

func printList(t *testing.T, e *env, board string) []map[string]any {
	t.Helper()
	r := e.get(AdminPrefix+"/print-list", board, string(Manage))
	if r.status != http.StatusOK {
		t.Fatalf("print list: %d %s", r.status, r.raw)
	}
	var out []map[string]any
	for _, it := range r.body["items"].([]any) {
		out = append(out, it.(map[string]any))
	}
	return out
}

// Acceptance 8: unopened after print_after_days comes with reason
// unopened; after postal_sent it is no longer open.
func TestPrintList(t *testing.T) {
	e := newEnv(t)
	board := e.account("")
	member, _ := e.person(true)
	noConsent, _ := e.person(false)
	doc := e.deliver(map[string]any{"print_after_days": 7}, pdf("Einladung"))
	d := e.deliveryOf(doc, member)

	list := printList(t, e, board)
	if len(list) != 1 || list[0]["memberId"] != noConsent || list[0]["reason"] != ReasonNoConsent || list[0]["givenName"] != "Erika" ||
		list[0]["documentId"] != doc {
		t.Fatalf("print list now = %v", list)
	}
	e.now = e.now.Add(7*24*time.Hour - time.Second)
	if list := printList(t, e, board); len(list) != 1 {
		t.Fatalf("before the 7 days = %v", list)
	}
	e.now = e.now.Add(time.Second)
	list = printList(t, e, board)
	if len(list) != 2 || list[1]["id"] != d || list[1]["reason"] != ReasonUnopened {
		t.Fatalf("after the 7 days = %v", list)
	}
	if e.events(d, EventPrintListed) != 1 {
		t.Fatal("no print_listed")
	}
	printList(t, e, board)
	if e.events(d, EventPrintListed) != 1 {
		t.Fatal("print_listed twice")
	}

	r := e.call("POST", AdminPrefix+"/deliveries/"+d+"/postal", board, nil, string(Manage))
	if r.status != http.StatusOK || r.body["postalAt"] == nil {
		t.Fatalf("postal: %d %s", r.status, r.raw)
	}
	if list := printList(t, e, board); len(list) != 1 || list[0]["memberId"] != noConsent {
		t.Fatalf("after postal = %v", list)
	}
	// Twice changes nothing; one not on the list and an unknown one fail.
	e.call("POST", AdminPrefix+"/deliveries/"+d+"/postal", board, nil, string(Manage))
	if e.events(d, EventPostalSent) != 1 {
		t.Fatal("postal_sent twice")
	}
	other, _ := e.person(true)
	fresh := e.deliveryOf(e.deliver(map[string]any{"key": "neu"}, pdf("neu")), other)
	if r := e.call("POST", AdminPrefix+"/deliveries/"+fresh+"/postal", board, nil, string(Manage)); r.status != http.StatusConflict {
		t.Fatalf("not listed: %d", r.status)
	}
	if r := e.call("POST", AdminPrefix+"/deliveries/00000000-0000-4000-8000-999999999999/postal", board, nil, string(Manage)); r.status != http.StatusNotFound {
		t.Fatalf("unknown: %d", r.status)
	}
	recs, err := e.log.List(t.Context(), audit.Filter{Action: ActionPostalSent})
	if err != nil || len(recs) != 1 || recs[0].Target.ID != d || recs[0].Actor.ID != board {
		t.Fatalf("audit = %+v, %v", recs, err)
	}
	if rep := e.verify(); rep.Break != nil {
		t.Fatalf("verify: %+v", rep.Break)
	}
}

// Opening a digital document before postal takes it off the list; a
// print delivery stays (no consent: it goes by post).
func TestPrintListOpened(t *testing.T) {
	e := newEnv(t)
	board := e.account("")
	member, account := e.person(true)
	_, noConsentAcc := e.person(false)
	doc := e.deliver(map[string]any{"print_after_days": 0}, pdf("x"))
	if list := printList(t, e, board); len(list) != 2 {
		t.Fatalf("with 0 days = %v", list)
	}
	e.get(Prefix+"/"+e.deliveryOf(doc, member)+"/file", account)
	list := printList(t, e, board)
	if len(list) != 1 || list[0]["reason"] != ReasonNoConsent {
		t.Fatalf("after opening = %v", list)
	}
	// The member without consent sees the document in the portal too.
	r := e.get(Prefix, noConsentAcc)
	if items, _ := r.body["items"].([]any); len(items) != 1 || items[0].(map[string]any)["way"] != WayPrint {
		t.Fatalf("list without consent: %s", r.raw)
	}
}

func TestBoardAPIRights(t *testing.T) {
	e := newEnv(t)
	member, _ := e.person(true)
	doc := e.deliver(nil, pdf("x"))
	d := e.deliveryOf(doc, member)
	account := e.account("")
	for _, tc := range []struct{ method, path string }{
		{"GET", AdminPrefix + "/print-list"},
		{"POST", AdminPrefix + "/deliveries/" + d + "/postal"},
		{"GET", AdminPrefix + "/documents/" + doc + "/protocol"},
		{"GET", AdminPrefix + "/documents/" + doc + "/file"},
		{"PUT", AdminPrefix + "/members/" + member + "/consent"},
	} {
		if r := e.call(tc.method, tc.path, account, map[string]any{"given": false}); r.status != http.StatusForbidden {
			t.Errorf("%s %s without right: %d", tc.method, tc.path, r.status)
		}
		if r := e.call(tc.method, tc.path, "", map[string]any{"given": false}); r.status != http.StatusUnauthorized {
			t.Errorf("%s %s without session: %d", tc.method, tc.path, r.status)
		}
	}
	if n, _ := e.log.List(t.Context(), audit.Filter{Action: ActionDocumentRead}); len(n) != 0 {
		t.Fatal("audit entry without right")
	}
}

func TestDocumentProtocol(t *testing.T) {
	e := newEnv(t)
	board := e.account("")
	member, _ := e.person(true)
	e.person(false)
	doc := e.deliver(map[string]any{"retain_years": 10}, pdf("x"))
	r := e.get(AdminPrefix+"/documents/"+doc+"/protocol", board, string(Manage))
	info, _ := r.body["document"].(map[string]any)
	deliveries, _ := r.body["deliveries"].([]any)
	if r.status != http.StatusOK || info["retainUntil"] != "2036-12-31" || info["sha256"] == "" || len(deliveries) != 2 {
		t.Fatalf("protocol: %s", r.raw)
	}
	found := false
	for _, dv := range deliveries {
		m := dv.(map[string]any)
		if m["memberId"] == member {
			found = m["way"] == WayDigital && m["familyName"] != ""
		}
	}
	if !found {
		t.Fatalf("deliveries: %v", deliveries)
	}
	if r := e.get(AdminPrefix+"/documents/00000000-0000-4000-8000-999999999999/protocol", board, string(Manage)); r.status != http.StatusNotFound {
		t.Fatalf("unknown: %d", r.status)
	}
}

func TestBoardConsent(t *testing.T) {
	e := newEnv(t)
	board := e.account("")
	member := e.member("")
	r := e.call("PUT", AdminPrefix+"/members/"+member+"/consent", board, map[string]any{"given": true}, string(Manage))
	if r.status != http.StatusOK || r.body["given"] != true || r.str("by") != RecordedAdmin {
		t.Fatalf("give: %d %s", r.status, r.raw)
	}
	recs, err := e.log.List(t.Context(), audit.Filter{Action: ActionConsentSet})
	if err != nil || len(recs) != 1 || recs[0].Target.ID != member || recs[0].Details["consent"] != "given" {
		t.Fatalf("audit = %+v, %v", recs, err)
	}
	// Without account the member still gets print: the way needs both.
	doc := e.deliver(nil, pdf("x"))
	var reason string
	_ = e.st.DB().QueryRow(`SELECT reason FROM inbox_deliveries WHERE document_id = ?`, doc).Scan(&reason)
	if reason != ReasonNoAccount {
		t.Fatalf("reason = %s", reason)
	}
	r = e.call("PUT", AdminPrefix+"/members/"+member+"/consent", board, map[string]any{"given": false}, string(Manage))
	if r.status != http.StatusOK || r.body["given"] != false {
		t.Fatalf("withdraw: %s", r.raw)
	}
	left := e.member("2026-01-31")
	for _, path := range []string{left, "00000000-0000-4000-8000-999999999999"} {
		if r := e.call("PUT", AdminPrefix+"/members/"+path+"/consent", board, map[string]any{"given": true}, string(Manage)); r.status != http.StatusNotFound {
			t.Fatalf("give to %s: %d", path, r.status)
		}
	}
	if r := e.call("PUT", AdminPrefix+"/members/"+member+"/consent", board, map[string]any{}, string(Manage)); r.status != http.StatusBadRequest {
		t.Fatalf("empty body: %d", r.status)
	}
}

// Acceptance 9: everything stays until 31 December of the year of
// delivery + retain_years, even after the member is erased; then the
// purge removes it with an anchor in the chain. The consent goes with the
// member.
func TestRetention(t *testing.T) {
	e := newEnv(t)
	// Deliveries in the past, so the delete triggers (real date) agree.
	e.now = time.Date(2015, 3, 1, 9, 0, 0, 0, time.UTC)
	member, _ := e.person(true)
	keep, _ := e.person(true)
	old := e.deliver(map[string]any{"key": "alt"}, pdf("alt"))
	long := e.deliver(map[string]any{"key": "lang", "retain_years": 10}, pdf("lang"))
	if _, err := e.s.SendHints(t.Context()); err != nil {
		t.Fatal(err)
	}

	// The member is erased: the consent goes, the deliveries stay.
	err := e.st.Tx(t.Context(), func(tx *sql.Tx) error {
		if err := e.s.MemberErasedTx(t.Context(), tx, member); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM members WHERE id = ?`, member)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if e.count(`SELECT count(*) FROM inbox_consents WHERE member_id = ?`, member) != 0 ||
		e.count(`SELECT count(*) FROM inbox_deliveries WHERE member_id = ?`, member) != 2 {
		t.Fatal("erasure: consent or deliveries wrong")
	}
	// Without the hook the member cannot go while it has a consent.
	if _, err := e.st.DB().Exec(`DELETE FROM members WHERE id = ?`, keep); err == nil {
		t.Fatal("member with consent deleted without the hook")
	}

	// Until 2018-12-31 nothing goes.
	e.now = time.Date(2018, 12, 31, 23, 0, 0, 0, time.UTC)
	if n, err := e.s.Purge(t.Context()); err != nil || n != 0 {
		t.Fatalf("purge before the end = %d, %v", n, err)
	}
	files := e.files()
	if len(files) != 2 {
		t.Fatalf("files = %v", files)
	}
	// The files are older than the grace by the moved clock.
	for _, f := range files {
		past := time.Date(2018, 1, 1, 0, 0, 0, 0, time.UTC)
		if err := os.Chtimes(filepath.Join(e.dir, f), past, past); err != nil {
			t.Fatal(err)
		}
	}
	e.now = time.Date(2019, 1, 1, 1, 0, 0, 0, time.UTC)
	events := e.count(`SELECT count(*) FROM inbox_events WHERE document_id = ?`, old)
	n, err := e.s.Purge(t.Context())
	if err != nil || n != 1+events {
		t.Fatalf("purge = %d, %v; want 1 document and %d events", n, err, events)
	}
	for table, want := range map[string]int{
		`inbox_documents`: 1, `inbox_deliveries`: 2, `inbox_keys`: 1,
		`inbox_events WHERE document_id = '` + old + `'`:  0,
		`inbox_events WHERE document_id = '` + long + `'`: 4,
		`inbox_events WHERE event = 'purge'`:              1,
		`inbox_events WHERE event = 'consent_given'`:      2,
	} {
		if got := e.count(`SELECT count(*) FROM ` + table); got != want {
			t.Errorf("%s: %d, want %d", table, got, want)
		}
	}
	if files := e.files(); len(files) != 1 {
		t.Fatalf("files after the purge = %v", files)
	}
	if rep := e.verify(); rep.Break != nil || rep.Documents != 1 {
		t.Fatalf("verify after the purge: %+v %+v", rep, rep.Break)
	}
	// The key went with the document: it may be used again.
	e.deliver(map[string]any{"key": "alt"}, pdf("wieder"))
	if rep := e.verify(); rep.Break != nil {
		t.Fatalf("verify after a new delivery: %+v", rep.Break)
	}
	// A second purge has nothing to do and writes no event.
	if n, err := e.s.Purge(t.Context()); err != nil || n != 0 || e.count(`SELECT count(*) FROM inbox_events WHERE event = 'purge'`) != 1 {
		t.Fatalf("second purge = %d, %v", n, err)
	}
}

// A file without document goes only after the grace, so an upload whose
// transaction is still open keeps its file.
func TestOrphanFiles(t *testing.T) {
	e := newEnv(t)
	if err := os.MkdirAll(e.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	orphan := filepath.Join(e.dir, strings.Repeat("a", 64)+".pdf")
	upload := filepath.Join(e.dir, tempPrefix+"123")
	other := filepath.Join(e.dir, "README")
	for _, p := range []string{orphan, upload, other} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.s.Purge(t.Context()); err != nil || len(e.files()) != 3 {
		t.Fatalf("young files removed: %v, %v", e.files(), err)
	}
	e.now = time.Now().Add(2 * time.Hour)
	if _, err := e.s.Purge(t.Context()); err != nil {
		t.Fatal(err)
	}
	if files := e.files(); len(files) != 1 || files[0] != "README" {
		t.Fatalf("files = %v", files)
	}
}

func TestDeliverDirectly(t *testing.T) {
	e := newEnv(t)
	member, _ := e.person(true)
	days := 3
	id, err := e.s.Deliver(t.Context(), Input{Source: "core.test", Kind: "notice", Title: map[string]string{"de": "Hinweis"}, Filename: "h.pdf",
		Key: "k", RetainYears: 5, PrintAfterDays: &days, Members: []string{member, member, "unknown"}}, bytes.NewReader(pdf("h")))
	if err != nil {
		t.Fatal(err)
	}
	if e.count(`SELECT count(*) FROM inbox_deliveries WHERE document_id = ?`, id) != 1 ||
		e.count(`SELECT count(*) FROM inbox_documents WHERE id = ? AND retain_until = '2031-12-31' AND print_after_days = 3`, id) != 1 {
		t.Fatal("direct delivery")
	}
}
