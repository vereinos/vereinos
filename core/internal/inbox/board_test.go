package inbox

import (
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
)

// boardMetaFor returns valid board meta to all active members; over
// replaces or, with nil, removes fields.
func boardMetaFor(over map[string]any) map[string]any {
	m := map[string]any{
		"to":       map[string]any{"members": "active"},
		"kind":     "invitation",
		"title":    map[string]any{"de": "Einladung zur Mitgliederversammlung"},
		"filename": "Einladung.pdf",
		"key":      "6f1c1d7e-3b0a-4c55-9a43-1b2a3c4d5e6f",
	}
	for k, v := range over {
		if v == nil {
			delete(m, k)
		} else {
			m[k] = v
		}
	}
	return m
}

// boardUpload posts meta and file to the board API as account; stale
// makes the session not freshly confirmed.
func (e *env) boardUpload(account string, meta any, file []byte, stale bool, rights ...string) resp {
	e.t.Helper()
	req := uploadReq(e.t, meta, file, nil)
	req.URL.Path, req.RequestURI = AdminPrefix+"/documents", AdminPrefix+"/documents"
	req.Header.Set("X-Test-Account", account)
	req.Header.Set("X-Test-Rights", strings.Join(rights, ","))
	if stale {
		req.Header.Set("X-Test-Stale", "1")
	}
	return do(e.t, e.handler(), req)
}

func num(r resp, k string) int { n, _ := r.body[k].(float64); return int(n) }

// Acceptance 2: the preview counts as the delivery after it decides.
func TestBoardRecipientsMatchDelivery(t *testing.T) {
	e := newEnv(t)
	board := e.account("")
	e.person(true)
	e.person(true)
	e.person(false)
	e.member("")           // no account
	locked := e.member("") // a locked account counts as none
	e.lock(e.account(locked))
	e.member("2026-01-31")       // left: not counted
	_, leftAcc := e.person(true) // a consent of one who left does not count either
	e.exec(`UPDATE members SET left_on = '2026-09-30' WHERE id = (SELECT member_id FROM accounts WHERE id = ?)`, leftAcc)
	leaving := e.member("2027-03-31") // leaves later: still active

	r := e.call("POST", AdminPrefix+"/recipients", board, map[string]any{"members": "active"}, string(Manage))
	if r.status != http.StatusOK || num(r, "digital") != 2 || num(r, "noAccount") != 3 || num(r, "noConsent") != 1 || len(r.body) != 3 {
		t.Fatalf("preview: %d %s", r.status, r.raw)
	}
	d := e.boardUpload(board, boardMetaFor(nil), pdf("alle"), false, string(Manage))
	if d.status != http.StatusCreated || num(d, "digital") != 2 || num(d, "print") != 4 {
		t.Fatalf("deliver: %d %s", d.status, d.raw)
	}
	doc := d.str("id")
	for reason, want := range map[string]int{ReasonNoAccount: 3, ReasonNoConsent: 1} {
		if n := e.count(`SELECT count(*) FROM inbox_deliveries WHERE document_id = ? AND reason = ?`, doc, reason); n != want {
			t.Errorf("%s: %d deliveries, want %d", reason, n, want)
		}
	}

	one := e.call("POST", AdminPrefix+"/recipients", board, map[string]any{"member": leaving}, string(Manage))
	if one.status != http.StatusOK || num(one, "noAccount") != 1 || num(one, "digital")+num(one, "noConsent") != 0 {
		t.Fatalf("one member: %d %s", one.status, one.raw)
	}
	for _, body := range []map[string]any{{}, {"members": "all"}, {"members": "active", "member": leaving}, {"member": ""}} {
		if r := e.call("POST", AdminPrefix+"/recipients", board, body, string(Manage)); r.status != http.StatusBadRequest {
			t.Errorf("%v: %d", body, r.status)
		}
	}
	if r := e.call("POST", AdminPrefix+"/recipients", board, map[string]any{"members": "active"}); r.status != http.StatusForbidden {
		t.Errorf("without right: %d", r.status)
	}
}

// Acceptance 3.
func TestBoardDeliver(t *testing.T) {
	e := newEnv(t)
	board := e.account("")
	member, _ := e.person(true)
	e.person(false)

	if r := e.boardUpload(board, boardMetaFor(nil), pdf("x"), false); r.status != http.StatusForbidden || r.str("error") != "forbidden" {
		t.Fatalf("without right: %d %s", r.status, r.raw)
	}
	if r := e.boardUpload(board, boardMetaFor(nil), pdf("x"), true, string(Manage)); r.status != http.StatusForbidden || r.str("error") != "reauth_required" {
		t.Fatalf("stale session: %d %s", r.status, r.raw)
	}
	if n := e.count(`SELECT count(*) FROM inbox_documents`); n != 0 || len(e.files()) != 0 {
		t.Fatalf("refused uploads left %d documents, files %v", n, e.files())
	}

	r := e.boardUpload(board, boardMetaFor(map[string]any{"retain_years": 6, "print_after_days": 3}), pdf("Einladung"), false, string(Manage))
	if r.status != http.StatusCreated || num(r, "digital") != 1 || num(r, "print") != 1 {
		t.Fatalf("deliver: %d %s", r.status, r.raw)
	}
	doc := r.str("id")
	var source, retain string
	var printAfter int
	if err := e.st.DB().QueryRow(`SELECT source, retain_until, print_after_days FROM inbox_documents WHERE id = ?`, doc).Scan(&source, &retain, &printAfter); err != nil {
		t.Fatal(err)
	}
	if source != BoardSource || retain != "2032-12-31" || printAfter != 3 {
		t.Fatalf("document: %s %s %d", source, retain, printAfter)
	}
	if n := e.count(`SELECT count(*) FROM inbox_deliveries WHERE document_id = ?`, doc); n != 2 {
		t.Fatalf("deliveries: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM inbox_outbox WHERE delivery_id = ?`, e.deliveryOf(doc, member)); n != 1 {
		t.Fatalf("outbox: %d", n)
	}
	recs, err := e.log.List(t.Context(), audit.Filter{Action: ActionBoardDelivered})
	if err != nil || len(recs) != 1 {
		t.Fatalf("audit = %+v, %v", recs, err)
	}
	rec := recs[0]
	if rec.Actor.ID != board || rec.Target != (audit.Target{Type: TargetDocument, ID: doc}) ||
		!maps.Equal(rec.Details, map[string]string{"digital": "1", "print": "1"}) {
		t.Fatalf("audit entry = %+v", rec)
	}
	if strings.Contains(e.logs.String(), "Einladung") || strings.Contains(e.logs.String(), "Erika") {
		t.Fatalf("title or name in the log: %s", e.logs)
	}

	// Again with the same key and file: the same document, nothing new.
	again := e.boardUpload(board, boardMetaFor(map[string]any{"retain_years": 6, "print_after_days": 3}), pdf("Einladung"), false, string(Manage))
	if again.status != http.StatusCreated || again.str("id") != doc || num(again, "digital") != 1 {
		t.Fatalf("again: %d %s", again.status, again.raw)
	}
	if n := e.count(`SELECT count(*) FROM inbox_documents`); n != 1 {
		t.Fatalf("documents after repeat: %d", n)
	}
	if recs, _ := e.log.List(t.Context(), audit.Filter{Action: ActionBoardDelivered}); len(recs) != 1 {
		t.Fatalf("audit entries after repeat: %d", len(recs))
	}
	if r := e.boardUpload(board, boardMetaFor(nil), pdf("andere Datei"), false, string(Manage)); r.status != http.StatusConflict || r.str("error") != "key_conflict" {
		t.Fatalf("other file: %d %s", r.status, r.raw)
	}
	// Module keys live elsewhere: the same key from a module is a new document.
	if id := e.deliver(map[string]any{"key": "6f1c1d7e-3b0a-4c55-9a43-1b2a3c4d5e6f"}, pdf("Modul")); id == doc {
		t.Fatal("module key hit the board key")
	}

	files := e.files()
	if r := e.boardUpload(board, boardMetaFor(map[string]any{"key": "neu"}), []byte("kein PDF"), false, string(Manage)); r.status != http.StatusBadRequest || r.str("error") != "not_pdf" {
		t.Fatalf("not a PDF: %d %s", r.status, r.raw)
	}
	if !slices.Equal(e.files(), files) {
		t.Fatalf("files after not_pdf: %v, before %v", e.files(), files)
	}
	if rep := e.verify(); rep.Break != nil {
		t.Fatalf("verify: %+v", rep.Break)
	}
}

func TestBoardDeliverInvalid(t *testing.T) {
	e := newEnv(t)
	board := e.account("")
	e.person(true)
	for name, tc := range map[string]struct {
		over  map[string]any
		field string
	}{
		"no to":         {map[string]any{"to": nil}, "to"},
		"two targets":   {map[string]any{"to": map[string]any{"members": "active", "member": "x"}}, "to"},
		"module kind":   {map[string]any{"kind": "fee-notice"}, "kind"},
		"no title":      {map[string]any{"title": nil}, "title"},
		"retain 4":      {map[string]any{"retain_years": 4}, "retain_years"},
		"print 31 days": {map[string]any{"print_after_days": 31}, "print_after_days"},
		"no key":        {map[string]any{"key": nil}, "key"},
	} {
		r := e.boardUpload(board, boardMetaFor(tc.over), pdf("x"), false, string(Manage))
		if r.status != http.StatusBadRequest || r.str("error") != "invalid" {
			t.Errorf("%s: %d %s", name, r.status, r.raw)
			continue
		}
		if f, _ := r.body["fields"].(map[string]any); f[tc.field] == nil {
			t.Errorf("%s: fields %v", name, f)
		}
	}
	unknown := e.boardUpload(board, boardMetaFor(map[string]any{"to": map[string]any{"member": "00000000-0000-4000-8000-999999999999"}}),
		pdf("x"), false, string(Manage))
	if unknown.status != http.StatusConflict || unknown.str("error") != "no_recipients" {
		t.Fatalf("unknown member: %d %s", unknown.status, unknown.raw)
	}
	if n := e.count(`SELECT count(*) FROM inbox_documents`); n != 0 || len(e.files()) != 0 {
		t.Fatalf("left behind: %d documents, files %v", n, e.files())
	}
}

// Acceptance 4.
func TestBoardDocuments(t *testing.T) {
	e := newEnv(t)
	board := e.account("")
	member, account := e.person(true)
	noConsent, _ := e.person(false)
	e.member("")
	first := e.deliver(map[string]any{"key": "alt"}, pdf("alt"))
	e.now = e.now.Add(time.Minute)
	doc := e.deliver(nil, pdf("neu"))
	e.get(Prefix+"/"+e.deliveryOf(doc, member)+"/file", account)
	if r := e.call("POST", AdminPrefix+"/deliveries/"+e.deliveryOf(doc, noConsent)+"/postal", board, nil, string(Manage)); r.status != http.StatusOK {
		t.Fatalf("postal: %d", r.status)
	}

	r := e.get(AdminPrefix+"/documents", board, string(Manage))
	if r.status != http.StatusOK {
		t.Fatalf("documents: %d %s", r.status, r.raw)
	}
	items, _ := r.body["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("items: %s", r.raw)
	}
	got := items[0].(map[string]any)
	if got["id"] != doc || items[1].(map[string]any)["id"] != first || got["source"] != "verwaltung" || got["kind"] != "invitation" ||
		got["createdAt"] == nil || got["title"].(map[string]any)["de"] == nil {
		t.Fatalf("newest first with its data: %s", r.raw)
	}
	for k, want := range map[string]float64{"recipients": 3, "digital": 1, "print": 2, "opened": 1, "postalOpen": 1} {
		if got[k] != want {
			t.Errorf("%s = %v, want %v", k, got[k], want)
		}
	}
	if old := items[1].(map[string]any); old["opened"] != 0.0 || old["postalOpen"] != 2.0 {
		t.Errorf("older document: %v", old)
	}
	if r := e.get(AdminPrefix+"/documents", board); r.status != http.StatusForbidden {
		t.Errorf("without right: %d", r.status)
	}
}

func TestBoardMemberConsentState(t *testing.T) {
	e := newEnv(t)
	board := e.account("")
	member, _ := e.person(false)
	path := AdminPrefix + "/members/" + member + "/consent"
	if r := e.get(path, board, string(Manage)); r.status != http.StatusOK || r.body["given"] != false || r.body["since"] != nil {
		t.Fatalf("before: %d %s", r.status, r.raw)
	}
	e.call("PUT", path, board, map[string]any{"given": true}, string(Manage))
	r := e.get(path, board, string(Manage))
	if r.status != http.StatusOK || r.body["given"] != true || r.str("by") != RecordedAdmin || r.str("since") != "2026-10-25T08:00:00Z" {
		t.Fatalf("after: %d %s", r.status, r.raw)
	}
	if r := e.get(AdminPrefix+"/members/00000000-0000-4000-8000-999999999999/consent", board, string(Manage)); r.status != http.StatusNotFound {
		t.Errorf("unknown: %d", r.status)
	}
	if r := e.get(path, board); r.status != http.StatusForbidden {
		t.Errorf("without right: %d", r.status)
	}
}
