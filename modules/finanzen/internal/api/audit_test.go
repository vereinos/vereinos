package api

import (
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// newAuditBooks is closingBooks with 2025 closed by sub-kasse; today is
// 2026-01-02.
func newAuditBooks(t *testing.T) closingBooks {
	t.Helper()
	b := newClosingBooks(t)
	c := b.checklist()
	mustStatus(t, b.do(b.kasse, "POST", "/api/years/2025/close", b.closeBody(c.ChecklistSHA256, 30_000)), http.StatusOK)
	return b
}

type auditBody struct {
	store.AuditPage
	Me auditMe `json:"me"`
}

func (b closingBooks) auditPage(cookie *http.Cookie) auditBody {
	b.t.Helper()
	w := b.do(cookie, "GET", "/api/years/2025/audit", nil)
	mustStatus(b.t, w, http.StatusOK)
	return decodeBody[auditBody](b.t, w)
}

func draftBody(sha string) map[string]any {
	return map[string]any{"confirm": true, "facts_sha256": sha, "audited_on": "2026-01-02", "result": "FINDINGS",
		"findings": "Beleg B1-2025-0001 ohne Unterschrift", "discharge": "YES", "auditors_expected": 2}
}

// TestAuditFlow: the page with me, the refusals of a draft, two
// signatures that write the note, the refusals after it, both reports
// and the note on the cash report; no name, finding, amount or document
// number in the log (AK 3–8, 11).
func TestAuditFlow(t *testing.T) {
	b := newAuditBooks(t)
	pruefer := b.signIn("sub-pruefer", RightRead, RightAudit)
	pruefer2 := b.signIn("sub-pruefer-2", RightRead, RightAudit, RightBook)
	wantError(t, b.do(pruefer, "GET", "/api/years/2025/audit/report", nil), http.StatusNotFound, "not_found")

	page := b.auditPage(pruefer)
	if page.Me.Conflict || page.Me.Signed || len(page.Me.HeldRights) != 0 || page.Draft != nil || page.Audit != nil || page.Closing == nil {
		t.Fatalf("%+v", page)
	}
	if me := b.auditPage(pruefer2).Me; me.Conflict || !slices.Equal(me.HeldRights, []string{RightBook}) {
		t.Fatalf("%+v", me)
	}
	if me := b.auditPage(b.kasse).Me; !me.Conflict {
		t.Fatalf("%+v", me)
	}
	with := func(k string, v any) map[string]any {
		body := draftBody(page.FactsSHA256)
		if v == nil {
			delete(body, k)
		} else {
			body[k] = v
		}
		return body
	}
	for _, tc := range []struct {
		name   string
		cookie *http.Cookie
		year   string
		body   any
		status int
		code   string
	}{
		{"without confirm", pruefer, "2025", with("confirm", nil), 400, "unconfirmed"},
		{"without facts", pruefer, "2025", with("facts_sha256", nil), 400, "invalid"},
		{"findings without text", pruefer, "2025", with("findings", nil), 400, "invalid"},
		{"in the future", pruefer, "2025", with("audited_on", "2026-01-03"), 400, "invalid"},
		{"before the closing", pruefer, "2025", with("audited_on", "2025-12-31"), 400, "invalid"},
		{"unknown field", pruefer, "2025", with("sample", []any{}), 400, "invalid"},
		{"open year", pruefer, "2026", draftBody(page.FactsSHA256), 409, "year_open"},
		{"no fiscal year", pruefer, "2030", draftBody(page.FactsSHA256), 404, "year_not_found"},
		{"old facts", pruefer, "2025", with("facts_sha256", strings.Repeat("0", 64)), 409, "facts_changed"},
		{"bookkeeper", b.kasse, "2025", draftBody(page.FactsSHA256), 409, "auditor_is_bookkeeper"},
	} {
		w := b.do(tc.cookie, "POST", "/api/years/"+tc.year+"/audit/drafts", tc.body)
		if w.Code != tc.status {
			t.Fatalf("%s: %d %s", tc.name, w.Code, w.Body.String())
		}
		wantError(t, w, tc.status, tc.code)
	}
	w := b.do(pruefer, "POST", "/api/years/2025/audit/drafts", draftBody(page.FactsSHA256))
	mustStatus(t, w, http.StatusCreated)
	draft := decodeBody[store.AuditDraft](t, w)
	if draft.State != "OPEN" || len(draft.Sample) != 2 || strings.Contains(w.Body.String(), "sub-") {
		t.Fatalf("%s", w.Body.String())
	}
	wantError(t, b.do(pruefer2, "POST", "/api/years/2025/audit/drafts", draftBody(page.FactsSHA256)), http.StatusConflict, "draft_open")

	sign := "/api/audit-drafts/" + draft.ID + "/sign"
	wantError(t, b.do(pruefer, "POST", sign, map[string]any{"display_name": "Erika Muster"}), http.StatusBadRequest, "unconfirmed")
	wantError(t, b.do(pruefer, "POST", sign, map[string]any{"confirm": true}), http.StatusBadRequest, "invalid")
	wantError(t, b.do(b.kasse, "POST", sign, map[string]any{"confirm": true, "display_name": "Karl Kasse"}), http.StatusConflict, "auditor_is_bookkeeper")
	wantError(t, b.do(pruefer, "POST", "/api/audit-drafts/"+store.NewUUID()+"/sign", map[string]any{"confirm": true, "display_name": "Erika Muster"}),
		http.StatusNotFound, "not_found")
	w = b.do(pruefer, "POST", sign, map[string]any{"confirm": true, "display_name": "Erika Muster"})
	mustStatus(t, w, http.StatusOK)
	if got := decodeBody[signedView](t, w); got.Audit != nil || len(got.Draft.Signatures) != 1 || strings.Contains(w.Body.String(), "sub-") {
		t.Fatalf("%s", w.Body.String())
	}
	wantError(t, b.do(pruefer, "POST", sign, map[string]any{"confirm": true, "display_name": "Erika Muster"}), http.StatusConflict, "already_signed")
	if p := b.auditPage(pruefer); !p.Me.Signed || p.Draft == nil || len(p.Draft.Signatures) != 1 {
		t.Fatalf("%+v", p)
	}
	if p := b.auditPage(pruefer2); p.Me.Signed {
		t.Fatalf("%+v", p.Me)
	}
	w = b.do(pruefer, "GET", "/api/audit-drafts/"+draft.ID+"/report", nil)
	mustStatus(t, w, http.StatusOK)
	if s := w.Body.String(); !strings.Contains(s, `<p class="draft">Entwurf</p>`) || !strings.Contains(s, "Erika Muster") || w.Header().Get("Content-Security-Policy") == "" {
		t.Fatalf("%s", s)
	}

	w = b.do(pruefer2, "POST", sign, map[string]any{"confirm": true, "display_name": "Max Beispiel"})
	mustStatus(t, w, http.StatusOK)
	signed := decodeBody[signedView](t, w)
	if signed.Audit == nil || len(signed.Audit.Auditors) != 2 || !slices.Equal(signed.Audit.Auditors[1].HeldRights, []string{RightBook}) || signed.Draft.State != "SIGNED" {
		t.Fatalf("%s", w.Body.String())
	}
	wantError(t, b.do(b.signIn("sub-pruefer-3", RightRead, RightAudit), "POST", sign, map[string]any{"confirm": true, "display_name": "Dritte"}),
		http.StatusConflict, "draft_closed")
	wantError(t, b.do(pruefer, "POST", "/api/audit-drafts/"+draft.ID+"/discard", map[string]any{"confirm": true}), http.StatusConflict, "audited")
	wantError(t, b.do(pruefer, "POST", "/api/years/2025/audit/drafts", draftBody(b.auditPage(pruefer).FactsSHA256)), http.StatusConflict, "audited")

	reader := b.signIn("sub-reader", RightRead)
	w = b.do(reader, "GET", "/api/years/2025/audit/report", nil)
	mustStatus(t, w, http.StatusOK)
	if s := w.Body.String(); strings.Contains(s, "Entwurf") || !strings.Contains(s, "Max Beispiel") || !strings.Contains(s, "Beleg B1-2025-0001 ohne Unterschrift") ||
		strings.Contains(s, "sub-") || strings.Contains(s, "Spende") {
		t.Fatalf("%s", s)
	}
	w = b.do(reader, "GET", "/api/years/2025/report", nil)
	mustStatus(t, w, http.StatusOK)
	if s := w.Body.String(); !strings.Contains(s, "Geprüft von der Kassenprüfung am 02.01.2026; Ergebnis: mit Feststellungen (siehe Prüfbericht).") || strings.Contains(s, "Entwurf") {
		t.Fatalf("%s", s)
	}

	logs := b.logs.String()
	for _, s := range []string{"Erika", "Max Beispiel", "Karl Kasse", "ohne Unterschrift", "B1-2025", "K1-2025", "30000", "sub-pruefer", draft.ID} {
		if strings.Contains(logs, s) {
			t.Errorf("log holds %q", s)
		}
	}
}

// TestAuditDiscard: discarding needs confirm and no bookkeeper (AK 4),
// keeps the signature and makes room for a new draft (AK 6).
func TestAuditDiscard(t *testing.T) {
	b := newAuditBooks(t)
	pruefer := b.signIn("sub-pruefer", RightRead, RightAudit)
	w := b.do(pruefer, "POST", "/api/years/2025/audit/drafts", draftBody(b.auditPage(pruefer).FactsSHA256))
	mustStatus(t, w, http.StatusCreated)
	draft := decodeBody[store.AuditDraft](t, w)
	mustStatus(t, b.do(pruefer, "POST", "/api/audit-drafts/"+draft.ID+"/sign", map[string]any{"confirm": true, "display_name": "Erika Muster"}), http.StatusOK)
	discard := "/api/audit-drafts/" + draft.ID + "/discard"
	wantError(t, b.do(pruefer, "POST", discard, map[string]any{}), http.StatusBadRequest, "unconfirmed")
	wantError(t, b.do(b.kasse, "POST", discard, map[string]any{"confirm": true}), http.StatusConflict, "auditor_is_bookkeeper")
	w = b.do(pruefer, "POST", discard, map[string]any{"confirm": true})
	mustStatus(t, w, http.StatusOK)
	if d := decodeBody[store.AuditDraft](t, w); d.State != "DISCARDED" || len(d.Signatures) != 1 {
		t.Fatalf("%+v", d)
	}
	wantError(t, b.do(pruefer, "POST", discard, map[string]any{"confirm": true}), http.StatusConflict, "draft_closed")
	wantError(t, b.do(pruefer, "POST", "/api/audit-drafts/"+draft.ID+"/sign", map[string]any{"confirm": true, "display_name": "Erika Muster"}),
		http.StatusConflict, "draft_closed")
	mustStatus(t, b.do(pruefer, "POST", "/api/years/2025/audit/drafts", draftBody(b.auditPage(pruefer).FactsSHA256)), http.StatusCreated)

	// A pending restore locks drafts and signatures.
	if err := os.WriteFile(b.marker, []byte("2026-01-02T03:00:00Z\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	p := b.auditPage(pruefer)
	wantError(t, b.do(pruefer, "POST", "/api/audit-drafts/"+p.Draft.ID+"/sign", map[string]any{"confirm": true, "display_name": "Erika Muster"}),
		http.StatusConflict, "restore_unconfirmed")
	mustStatus(t, b.do(pruefer, "POST", "/api/audit-drafts/"+p.Draft.ID+"/discard", map[string]any{"confirm": true}), http.StatusOK)
	wantError(t, b.do(pruefer, "POST", "/api/years/2025/audit/drafts", draftBody(p.FactsSHA256)), http.StatusConflict, "restore_unconfirmed")
}

// TestAuditRights: the page, a draft, signing, discarding and the draft
// report only with finanzen.pruefen; the report of the note with
// finanzen.lesen; a sub cash box alone gets 403 everywhere (AK 9).
func TestAuditRights(t *testing.T) {
	b := newAuditBooks(t)
	pruefer := b.signIn("sub-pruefer", RightRead, RightAudit)
	w := b.do(pruefer, "POST", "/api/years/2025/audit/drafts", draftBody(b.auditPage(pruefer).FactsSHA256))
	mustStatus(t, w, http.StatusCreated)
	draft := decodeBody[store.AuditDraft](t, w)
	routes := []struct {
		method, target string
		body           any
		right          string
	}{
		{"GET", "/api/years/2025/audit", nil, RightAudit},
		{"POST", "/api/years/2025/audit/drafts", draftBody(draft.SnapshotSHA256), RightAudit},
		{"POST", "/api/audit-drafts/" + draft.ID + "/sign", map[string]any{"confirm": true, "display_name": "X"}, RightAudit},
		{"POST", "/api/audit-drafts/" + draft.ID + "/discard", map[string]any{"confirm": true}, RightAudit},
		{"GET", "/api/audit-drafts/" + draft.ID + "/report", nil, RightAudit},
		{"GET", "/api/years/2025/audit/report", nil, RightRead},
	}
	subCash := b.signIn("sub-teilkasse", RightSubCash)
	for _, rt := range routes {
		for _, right := range []string{RightRead, RightBook, RightClose, RightConfirm, RightSetup} {
			if right == rt.right {
				continue
			}
			wantError(t, b.do(b.signIn("sub-"+right, right), rt.method, rt.target, rt.body), http.StatusForbidden, "forbidden")
		}
		wantError(t, b.do(subCash, rt.method, rt.target, rt.body), http.StatusForbidden, "forbidden")
	}
	// lesen reaches the report of the note: 404 while there is none.
	wantError(t, b.do(b.signIn("sub-reader", RightRead), "GET", "/api/years/2025/audit/report", nil), http.StatusNotFound, "not_found")
	mustStatus(t, b.do(pruefer, "GET", "/api/audit-drafts/"+draft.ID+"/report", nil), http.StatusOK)
	wantError(t, b.do(pruefer, "GET", "/api/audit-drafts/"+store.NewUUID()+"/report", nil), http.StatusNotFound, "not_found")
	wantError(t, b.do(pruefer, "GET", "/api/years/x/audit", nil), http.StatusNotFound, "year_not_found")
}

// TestAuditSubject: /vos/export shows the own signatures and drafts,
// /vos/erase keeps them as retained and clears only created_by_sub
// (AK 10).
func TestAuditSubject(t *testing.T) {
	b := newAuditBooks(t)
	pruefer := b.signIn("sub-pruefer", RightRead, RightAudit)
	w := b.do(pruefer, "POST", "/api/years/2025/audit/drafts", draftBody(b.auditPage(pruefer).FactsSHA256))
	mustStatus(t, w, http.StatusCreated)
	draft := decodeBody[store.AuditDraft](t, w)
	mustStatus(t, b.do(pruefer, "POST", "/api/audit-drafts/"+draft.ID+"/sign", map[string]any{"confirm": true, "display_name": "Erika Muster"}), http.StatusOK)

	w = b.vosCall("GET", "/vos/export?subject=sub-pruefer")
	mustStatus(t, w, http.StatusOK)
	exp := decodeBody[struct {
		Data store.AccountExport `json:"data"`
	}](t, w)
	if len(exp.Data.AuditSignatures) != 1 || exp.Data.AuditSignatures[0].DisplayName != "Erika Muster" || len(exp.Data.AuditDrafts) != 1 {
		t.Fatalf("%s", w.Body.String())
	}
	w = b.vosCall("POST", "/vos/erase?subject=sub-pruefer")
	mustStatus(t, w, http.StatusOK)
	erased := decodeBody[struct {
		Retained []string `json:"retained"`
	}](t, w)
	for _, want := range []string{recordAuditSignatures, recordAudits, recordAuditLog} {
		if !slices.Contains(erased.Retained, want) {
			t.Errorf("retained %v lacks %s", erased.Retained, want)
		}
	}
	if n := b.query(`SELECT count(*) FROM audit_drafts WHERE created_by_sub IS NULL`); n != int64(1) {
		t.Fatalf("%v", n)
	}
	if n := b.query(`SELECT count(*) FROM audit_signatures WHERE sub = 'sub-pruefer'`); n != int64(1) {
		t.Fatalf("%v", n)
	}
	w = b.vosCall("GET", "/vos/records")
	if !strings.Contains(w.Body.String(), "Prüfvermerk") {
		t.Fatal("records lack Prüfvermerk")
	}
}

// TestAuditorRights: the rights a signature records are those of the
// module named in R13-c.
func TestAuditorRights(t *testing.T) {
	if !slices.Equal(store.AuditorRights, []string{RightBook, RightClose, RightConfirm, RightSetup}) {
		t.Fatal(store.AuditorRights)
	}
}
