package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// budgetRef is the reference of the decision in these tests; it must
// never reach a log or the audit log.
const budgetRef = "TOP 5, Protokoll MV, Hilde Muster"

// budgetBooks is a club on 2026-11-25 with the years 2025 and 2026, the
// catalog, an empty restore marker and kasse with every right.
type budgetBooks struct {
	*env
	kasse  *http.Cookie
	cat    catalog
	marker string
}

func newBudgetBooks(t *testing.T) budgetBooks {
	t.Helper()
	marker := filepath.Join(t.TempDir(), "restored")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e := newEnvAt(t, filepath.Join(t.TempDir(), "finanzen.db"), "2026-11-25", store.Options{Key: dataKey(t, 1), RestoredAtFile: marker})
	b := budgetBooks{env: e, kasse: e.signIn("sub-kasse", allRights...), marker: marker}
	e.openYears(b.kasse, 2025, 2026)
	b.cat = e.seedCatalog(b.kasse)
	return b
}

func line(category, area, direction string, cents int64) map[string]any {
	return map[string]any{"category_id": category, "area": area, "direction": direction, "amount_cents": cents}
}

// lines are the lines of a plan with every direction, an inactive
// category and two areas.
func (b budgetBooks) lines() []map[string]any {
	return []map[string]any{
		line(b.cat.in, "IDEELL", "IN", 4_711_230), line(b.cat.out, "VV", "OUT", 1_200_000),
		line(b.cat.both, "ZB", "IN", 3_000), line(b.cat.both, "ZB", "OUT", 2_000), line(b.cat.inactive, "IDEELL", "IN", 700),
	}
}

// create opens a draft of year as cookie.
func (b budgetBooks) create(cookie *http.Cookie, year int) store.BudgetDetail {
	b.t.Helper()
	w := b.do(cookie, "POST", fmt.Sprintf("/api/years/%d/budgets", year), map[string]any{})
	mustStatus(b.t, w, http.StatusCreated)
	return decodeBody[store.BudgetDetail](b.t, w)
}

// setLines replaces the lines of id as cookie on the lines it has now.
func (b budgetBooks) setLines(cookie *http.Cookie, id string, lines []map[string]any) store.BudgetDetail {
	b.t.Helper()
	w := b.do(cookie, "GET", "/api/budgets/"+id, nil)
	mustStatus(b.t, w, http.StatusOK)
	seen := decodeBody[store.BudgetDetail](b.t, w).LinesSHA256
	w = b.do(cookie, "PUT", "/api/budgets/"+id+"/lines", linesBody(lines, seen))
	mustStatus(b.t, w, http.StatusOK)
	return decodeBody[store.BudgetDetail](b.t, w)
}

func linesBody(lines []map[string]any, sha any) map[string]any {
	return map[string]any{"lines": lines, "lines_sha256": sha}
}

func adoptBody(day, sha string) map[string]any {
	return map[string]any{"confirm": true, "adopted_on": day, "adopted_body": "MEMBERS_MEETING", "adopted_ref": budgetRef, "lines_sha256": sha}
}

func (b budgetBooks) adopt(cookie *http.Cookie, id, day, sha string) store.BudgetDetail {
	b.t.Helper()
	w := b.do(cookie, "POST", "/api/budgets/"+id+"/adopt", adoptBody(day, sha))
	mustStatus(b.t, w, http.StatusOK)
	return decodeBody[store.BudgetDetail](b.t, w)
}

func (b budgetBooks) list(year int) store.Budgets {
	b.t.Helper()
	w := b.do(b.kasse, "GET", fmt.Sprintf("/api/years/%d/budgets", year), nil)
	mustStatus(b.t, w, http.StatusOK)
	return decodeBody[store.Budgets](b.t, w)
}

// TestBudgetFlow: version 1 empty, its lines with every refusal, the
// decision with every refusal, version 2 as a copy, current, discarding
// and the 21st version (AK 2–6).
func TestBudgetFlow(t *testing.T) {
	b := newBudgetBooks(t)
	v1 := b.create(b.kasse, 2026)
	if v1.Version != 1 || v1.State != "DRAFT" || len(v1.Lines) != 0 || v1.InCents != 0 || len(v1.Areas) != 4 || v1.AdoptedOn != nil {
		t.Fatalf("%+v", v1)
	}
	for _, tc := range []struct {
		name, target string
		status       int
		code         string
	}{
		{"no fiscal year", "/api/years/2030/budgets", 404, "year_not_found"},
		{"not a year", "/api/years/abc/budgets", 404, "year_not_found"},
		{"second draft", "/api/years/2026/budgets", 409, "budget_draft_exists"},
	} {
		wantError(t, b.do(b.kasse, "POST", tc.target, map[string]any{}), tc.status, tc.code)
	}
	wantError(t, b.do(b.kasse, "POST", "/api/years/2025/budgets", map[string]any{"version": 3}), 400, "invalid")

	// Adopting an empty draft.
	wantError(t, b.do(b.kasse, "POST", "/api/budgets/"+v1.ID+"/adopt", adoptBody("2026-01-10", v1.LinesSHA256)), http.StatusConflict, "budget_empty")

	put := "/api/budgets/" + v1.ID + "/lines"
	many := make([]map[string]any, store.MaxBudgetLines+1)
	for i := range many {
		many[i] = line(b.cat.in, "IDEELL", "IN", int64(i+1))
	}
	with := func(i int, k string, v any) []map[string]any {
		lines := b.lines()
		if v == nil {
			delete(lines[i], k)
		} else {
			lines[i][k] = v
		}
		return lines
	}
	// The hash of an empty draft is SHA-256 of [] (AK 3).
	seen := v1.LinesSHA256
	if seen != "4f53cda18c2baa0c0354bb5f9a3ecbe5ed12ab4d8e11ba873c2f11161202b945" {
		t.Fatalf("lines_sha256 of an empty draft %s", seen)
	}
	for _, tc := range []struct {
		name   string
		id     string
		body   any
		status int
		code   string
	}{
		{"unknown category", v1.ID, linesBody(with(0, "category_id", store.NewUUID()), seen), 422, "unknown_category"},
		{"category of no form", v1.ID, linesBody(with(0, "category_id", "kaputt"), seen), 422, "unknown_category"},
		{"income on an expense", v1.ID, linesBody(with(1, "direction", "IN"), seen), 422, "direction_mismatch"},
		{"expense on an income", v1.ID, linesBody(with(4, "direction", "OUT"), seen), 422, "direction_mismatch"},
		{"area", v1.ID, linesBody(with(0, "area", "XX"), seen), 400, "invalid"},
		{"direction BOTH", v1.ID, linesBody(with(2, "direction", "BOTH"), seen), 400, "invalid"},
		{"amount 0", v1.ID, linesBody(with(0, "amount_cents", 0), seen), 400, "invalid"},
		{"amount negative", v1.ID, linesBody(with(0, "amount_cents", -5), seen), 400, "invalid"},
		{"amount too large", v1.ID, linesBody(with(0, "amount_cents", store.MaxBudgetLineCents+1), seen), 400, "invalid"},
		{"amount missing", v1.ID, linesBody(with(0, "amount_cents", nil), seen), 400, "invalid"},
		{"key twice", v1.ID, linesBody(append(b.lines(), line(b.cat.both, "ZB", "IN", 1)), seen), 400, "invalid"},
		{"301 lines", v1.ID, linesBody(many, seen), 400, "invalid"},
		{"no lines field", v1.ID, map[string]any{"lines_sha256": seen}, 400, "invalid"},
		{"unknown field", v1.ID, map[string]any{"lines": b.lines(), "lines_sha256": seen, "version": 2}, 400, "invalid"},
		{"without lines_sha256", v1.ID, map[string]any{"lines": b.lines()}, 400, "invalid"},
		{"lines_sha256 null", v1.ID, linesBody(b.lines(), nil), 400, "invalid"},
		{"lines_sha256 a number", v1.ID, map[string]any{"lines": b.lines(), "lines_sha256": 7}, 400, "invalid"},
		{"unknown budget without lines_sha256", store.NewUUID(), map[string]any{"lines": b.lines()}, 400, "invalid"},
		{"unknown budget", store.NewUUID(), linesBody(b.lines(), seen), 404, "not_found"},
		{"other lines_sha256", v1.ID, linesBody(b.lines(), strings.Repeat("0", 64)), 409, "budget_changed"},
		{"lines_sha256 of no form", v1.ID, linesBody(b.lines(), "kaputt"), 409, "budget_changed"},
		{"lines_sha256 in upper case", v1.ID, linesBody(b.lines(), strings.ToUpper(seen)), 409, "budget_changed"},
		{"other lines_sha256 and unknown category", v1.ID, linesBody(with(0, "category_id", store.NewUUID()), "kaputt"), 409, "budget_changed"},
	} {
		w := b.do(b.kasse, "PUT", "/api/budgets/"+tc.id+"/lines", tc.body)
		if w.Code != tc.status {
			t.Fatalf("%s: %d %s", tc.name, w.Code, w.Body.String())
		}
		wantError(t, w, tc.status, tc.code)
	}
	if n := b.query(`SELECT count(*) FROM budget_lines`); n != int64(0) {
		t.Fatalf("refusals wrote %v lines", n)
	}
	set := b.setLines(b.kasse, v1.ID, b.lines())
	if set.LinesSHA256 == v1.LinesSHA256 || len(set.Lines) != 5 || set.InCents != 4_711_230+3_000+700 || set.OutCents != 1_200_000+2_000 {
		t.Fatalf("%+v", set)
	}
	got := decodeBody[store.BudgetDetail](t, b.do(b.kasse, "GET", "/api/budgets/"+v1.ID, nil))
	if got.LinesSHA256 != set.LinesSHA256 || len(got.Lines) != 5 {
		t.Fatalf("%+v", got)
	}
	// The sums of every area are those of the lines.
	sums := map[string][2]int64{}
	for _, l := range got.Lines {
		s := sums[l.Area]
		if l.Direction == "IN" {
			s[0] += l.AmountCents
		} else {
			s[1] += l.AmountCents
		}
		sums[l.Area] = s
		if l.Key == "" || l.NameDe == "" {
			t.Fatalf("line without category: %+v", l)
		}
	}
	for _, a := range got.Areas {
		if s := sums[a.Area]; a.InCents != s[0] || a.OutCents != s[1] {
			t.Fatalf("%s: %+v, lines %v", a.Area, a, s)
		}
	}
	// A second PUT replaces every line.
	fewer := b.setLines(b.kasse, v1.ID, b.lines()[:2])
	if len(fewer.Lines) != 2 || fewer.LinesSHA256 == set.LinesSHA256 {
		t.Fatalf("%+v", fewer)
	}
	// A PUT on a stale hash changes neither lines nor audit log (AK 2).
	audit := b.query(`SELECT count(*) FROM audit_log`)
	for _, stale := range []string{v1.LinesSHA256, set.LinesSHA256} {
		wantError(t, b.do(b.kasse, "PUT", put, linesBody(b.lines()[:1], stale)), http.StatusConflict, "budget_changed")
	}
	if got := decodeBody[store.BudgetDetail](t, b.do(b.kasse, "GET", "/api/budgets/"+v1.ID, nil)); got.LinesSHA256 != fewer.LinesSHA256 || len(got.Lines) != 2 {
		t.Fatalf("a stale PUT changed %+v", got)
	}
	if n := b.query(`SELECT count(*) FROM audit_log`); n != audit {
		t.Fatalf("a stale PUT wrote audit: %v, was %v", n, audit)
	}
	set = b.setLines(b.kasse, v1.ID, b.lines())

	adopt := "/api/budgets/" + v1.ID + "/adopt"
	body := func(k string, v any) map[string]any {
		m := adoptBody("2025-01-01", set.LinesSHA256)
		if v == nil {
			delete(m, k)
		} else {
			m[k] = v
		}
		return m
	}
	for _, tc := range []struct {
		name   string
		body   any
		status int
		code   string
	}{
		{"without confirm", body("confirm", nil), 400, "unconfirmed"},
		{"confirm false", body("confirm", false), 400, "unconfirmed"},
		{"without day", body("adopted_on", nil), 400, "invalid"},
		{"without body", body("adopted_body", nil), 400, "invalid"},
		{"without lines_sha256", body("lines_sha256", nil), 400, "invalid"},
		{"other body", body("adopted_body", "COUNCIL"), 400, "invalid"},
		{"day of no form", body("adopted_on", "1.3.2026"), 400, "invalid"},
		{"in the future", body("adopted_on", "2026-11-26"), 400, "invalid"},
		{"before the year before", body("adopted_on", "2024-12-31"), 400, "invalid"},
		{"reference with a control character", body("adopted_ref", "TOP\u00075"), 400, "invalid"},
		{"reference too long", body("adopted_ref", strings.Repeat("a", store.MaxAdoptedRef+1)), 400, "invalid"},
		{"other lines", body("lines_sha256", fewer.LinesSHA256), 409, "budget_changed"},
		{"unknown budget", nil, 404, "not_found"},
	} {
		target := adopt
		if tc.body == nil {
			target, tc.body = "/api/budgets/"+store.NewUUID()+"/adopt", body("x", nil)
		}
		w := b.do(b.kasse, "POST", target, tc.body)
		if w.Code != tc.status {
			t.Fatalf("%s: %d %s", tc.name, w.Code, w.Body.String())
		}
		wantError(t, w, tc.status, tc.code)
	}
	if err := os.WriteFile(b.marker, []byte("2026-11-24T03:00:00Z\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantError(t, b.do(b.kasse, "POST", adopt, body("x", nil)), http.StatusConflict, "restore_unconfirmed")
	if err := os.WriteFile(b.marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if n := b.query(`SELECT count(*) FROM budgets WHERE state = 'ADOPTED'`); n != int64(0) {
		t.Fatalf("refusals adopted %v", n)
	}
	adopted := b.adopt(b.kasse, v1.ID, "2025-01-01", set.LinesSHA256)
	if adopted.State != "ADOPTED" || *adopted.AdoptedOn != "2025-01-01" || *adopted.AdoptedBody != "MEMBERS_MEETING" || *adopted.AdoptedRef != budgetRef ||
		adopted.AdoptedAt == nil || adopted.LinesSHA256 != set.LinesSHA256 {
		t.Fatalf("%+v", adopted)
	}
	if sub := b.query(`SELECT adopted_by_sub FROM budgets WHERE id = ?`, v1.ID); sub != "sub-kasse" {
		t.Fatalf("adopted_by_sub %v", sub)
	}
	wantError(t, b.do(b.kasse, "POST", adopt, body("x", nil)), http.StatusConflict, "budget_adopted")
	wantError(t, b.do(b.kasse, "PUT", put, linesBody(b.lines(), "kaputt")), http.StatusConflict, "budget_adopted")
	wantError(t, b.do(b.kasse, "DELETE", "/api/budgets/"+v1.ID, nil), http.StatusConflict, "budget_adopted")

	// Version 2 is a copy of version 1; adopted, it is current.
	v2 := b.create(b.kasse, 2026)
	if v2.Version != 2 || v2.State != "DRAFT" || v2.LinesSHA256 != set.LinesSHA256 || len(v2.Lines) != 5 {
		t.Fatalf("%+v", v2)
	}
	if l := b.list(2026); l.Current == nil || *l.Current != v1.ID || len(l.Budgets) != 2 {
		t.Fatalf("%+v", l)
	}
	v2 = b.setLines(b.kasse, v2.ID, append(b.lines(), line(b.cat.out, "WGB", "OUT", 500)))
	b.adopt(b.kasse, v2.ID, "2026-11-25", v2.LinesSHA256)
	l := b.list(2026)
	if l.Year != 2026 || l.Current == nil || *l.Current != v2.ID || len(l.Budgets) != 2 || l.Budgets[0].ID != v1.ID || l.Budgets[1].Version != 2 {
		t.Fatalf("%+v", l)
	}
	if l.Budgets[1].OutCents != v2.OutCents || l.Budgets[1].InCents != v2.InCents || l.Budgets[1].LinesSHA256 != v2.LinesSHA256 ||
		l.Budgets[0].LinesSHA256 != set.LinesSHA256 || *l.Budgets[0].AdoptedRef != budgetRef {
		t.Fatalf("%+v", l.Budgets)
	}
	if strings.Contains(b.do(b.kasse, "GET", "/api/years/2026/budgets", nil).Body.String(), "sub-kasse") {
		t.Fatal("the list shows a sub")
	}
	if l := b.list(2025); l.Current != nil || len(l.Budgets) != 0 {
		t.Fatalf("%+v", l)
	}
	wantError(t, b.do(b.kasse, "GET", "/api/years/2030/budgets", nil), http.StatusNotFound, "year_not_found")
	wantError(t, b.do(b.kasse, "GET", "/api/budgets/"+store.NewUUID(), nil), http.StatusNotFound, "not_found")

	// Discarding a draft with lines.
	v3 := b.create(b.kasse, 2026)
	mustStatus(t, b.do(b.kasse, "DELETE", "/api/budgets/"+v3.ID, nil), http.StatusNoContent)
	wantError(t, b.do(b.kasse, "GET", "/api/budgets/"+v3.ID, nil), http.StatusNotFound, "not_found")
	wantError(t, b.do(b.kasse, "DELETE", "/api/budgets/"+v3.ID, nil), http.StatusNotFound, "not_found")
	if n := b.query(`SELECT count(*) FROM budget_lines WHERE budget_id = ?`, v3.ID); n != int64(0) {
		t.Fatalf("%v lines left", n)
	}
	if v := b.create(b.kasse, 2026); v.Version != 3 {
		t.Fatalf("version %d after discarding", v.Version)
	}

	// The 21st version of a year.
	first := b.create(b.kasse, 2025)
	first = b.setLines(b.kasse, first.ID, b.lines()[:1])
	b.adopt(b.kasse, first.ID, "2025-01-01", first.LinesSHA256)
	for v := 2; v <= store.MaxBudgetVersions; v++ {
		d := b.create(b.kasse, 2025)
		b.adopt(b.kasse, d.ID, "2025-01-01", d.LinesSHA256)
	}
	wantError(t, b.do(b.kasse, "POST", "/api/years/2025/budgets", map[string]any{}), http.StatusConflict, "too_many_versions")
	if l := b.list(2025); len(l.Budgets) != store.MaxBudgetVersions || *l.Current != l.Budgets[store.MaxBudgetVersions-1].ID {
		t.Fatalf("%d versions", len(l.Budgets))
	}
}

// TestBudgetClosedYear: a budget may be drawn up, changed, adopted and
// discarded for a closed and audited year (decision of 2026-11-28) and
// copied into the next year (F5-iv); the chain, the closing, the audit
// page and the audit note of the year stay as they were.
func TestBudgetClosedYear(t *testing.T) {
	cb := newAuditBooks(t)
	pruefer := cb.signIn("sub-pruefer", RightRead, RightAudit)
	page := cb.auditPage(pruefer)
	body := draftBody(page.FactsSHA256)
	body["auditors_expected"] = 1
	w := cb.do(pruefer, "POST", "/api/years/2025/audit/drafts", body)
	mustStatus(t, w, http.StatusCreated)
	draft := decodeBody[store.AuditDraft](t, w)
	mustStatus(t, cb.do(pruefer, "POST", "/api/audit-drafts/"+draft.ID+"/sign", map[string]any{"confirm": true, "display_name": "Erika Muster"}), http.StatusOK)

	snapshot := func() []string {
		t.Helper()
		var out []string
		for _, rq := range []struct {
			cookie *http.Cookie
			target string
		}{
			{cb.kasse, "/api/years/2025/chain"}, {cb.kasse, "/api/years/2025/closing"}, {pruefer, "/api/years/2025/audit"},
			{cb.kasse, "/api/years/2025/audit/report"}, {cb.kasse, "/api/years/2026/chain"},
		} {
			w := cb.do(rq.cookie, "GET", rq.target, nil)
			mustStatus(t, w, http.StatusOK)
			out = append(out, w.Body.String())
		}
		for _, q := range []string{
			`SELECT group_concat(id || chain_head || entry_count || counts_sha256 || balances || checklist_sha256 || retain_until, ';') FROM year_closings`,
			`SELECT group_concat(id || chain_head || snapshot_sha256 || closing_id, ';') FROM audits`,
			`SELECT group_concat(hash, ';') FROM entries WHERE year = 2025`,
			`SELECT state FROM fiscal_years WHERE year = 2025`,
		} {
			out = append(out, fmt.Sprint(cb.query(q)))
		}
		return out
	}
	before := snapshot()
	b := budgetBooks{env: cb.env, kasse: cb.kasse, cat: cb.cat}
	v1 := b.create(b.kasse, 2025)
	v1 = b.setLines(b.kasse, v1.ID, []map[string]any{line(b.cat.in, "IDEELL", "IN", 30_000), line(b.cat.out, "IDEELL", "OUT", 1_000)})
	wantError(t, b.do(b.kasse, "POST", "/api/budgets/"+v1.ID+"/adopt", adoptBody("2023-12-31", v1.LinesSHA256)), http.StatusBadRequest, "invalid")
	b.adopt(b.kasse, v1.ID, "2024-01-01", v1.LinesSHA256)
	v2 := b.create(b.kasse, 2025)
	mustStatus(t, b.do(b.kasse, "DELETE", "/api/budgets/"+v2.ID, nil), http.StatusNoContent)
	v2 = b.create(b.kasse, 2025)
	b.adopt(b.kasse, v2.ID, "2026-01-02", v2.LinesSHA256)
	// Version 1 of 2026 as a copy of version 2 of the closed year (F5-iv).
	w = b.do(b.kasse, "POST", "/api/years/2026/budgets", map[string]any{"copy_from": v2.ID})
	mustStatus(t, w, http.StatusCreated)
	if c := decodeBody[store.BudgetDetail](t, w); c.Year != 2026 || c.Version != 1 || c.LinesSHA256 != v2.LinesSHA256 {
		t.Fatalf("%+v", c)
	}
	if after := snapshot(); !slices.Equal(after, before) {
		t.Fatalf("the closed year changed:\n%v\n%v", before, after)
	}
	// The cash report is written anew on every call: it compares with the
	// version adopted last, which came after the audit (F5-iii-b).
	w = cb.do(cb.kasse, "GET", "/api/years/2025/report", nil)
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), "Haushaltsplan Version 2, beschlossen am 02.01.2026 (Mitgliederversammlung).") {
		t.Error("the report does not compare with version 2")
	}
}

// TestBudgetAuditorNotBiased: drawing up and adopting a budget of the
// year, before and after its closing, does not bar an auditor from
// auditing it (R13-c) and does not change facts_sha256. Two accounts with
// lesen, pruefen and abschliessen: the first adopts version 1 before the
// closing, opens and signs the audit draft; the second adopts version 2
// in the closed year and signs too.
func TestBudgetAuditorNotBiased(t *testing.T) {
	cb := newClosingBooks(t)
	first := cb.signIn("sub-pruefer", RightRead, RightAudit, RightClose)
	second := cb.signIn("sub-pruefer-2", RightRead, RightAudit, RightClose)
	b := budgetBooks{env: cb.env, kasse: first, cat: cb.cat}
	cb.setToday("2025-12-31")
	v1 := b.create(first, 2025)
	v1 = b.setLines(first, v1.ID, []map[string]any{line(b.cat.in, "IDEELL", "IN", 30_000)})
	b.adopt(first, v1.ID, "2025-02-01", v1.LinesSHA256)
	cb.setToday("2026-01-02")
	mustStatus(t, cb.do(cb.kasse, "POST", "/api/years/2025/close", cb.closeBody(cb.checklist().ChecklistSHA256, 30_000)), http.StatusOK)
	facts := cb.auditPage(first).FactsSHA256
	for _, c := range []*http.Cookie{first, second} {
		if page := cb.auditPage(c); page.FactsSHA256 != facts || page.Me.Conflict {
			t.Fatalf("facts %s → %s, conflict %v", facts, page.FactsSHA256, page.Me.Conflict)
		}
	}
	w := cb.do(first, "POST", "/api/years/2025/audit/drafts", draftBody(facts))
	mustStatus(t, w, http.StatusCreated)
	draft := decodeBody[store.AuditDraft](t, w)
	sign := "/api/audit-drafts/" + draft.ID + "/sign"
	mustStatus(t, cb.do(first, "POST", sign, map[string]any{"confirm": true, "display_name": "Erika Muster"}), http.StatusOK)
	v2 := b.create(second, 2025)
	b.adopt(second, v2.ID, "2026-01-02", v2.LinesSHA256)
	if page := cb.auditPage(second); page.FactsSHA256 != facts || page.Me.Conflict {
		t.Fatalf("facts %s → %s, conflict %v", facts, page.FactsSHA256, page.Me.Conflict)
	}
	mustStatus(t, cb.do(second, "POST", sign, map[string]any{"confirm": true, "display_name": "Max Muster"}), http.StatusOK)
	if page := cb.auditPage(second); page.Audit == nil || page.FactsSHA256 != facts {
		t.Fatalf("%+v", page.AuditPage)
	}
}

// TestBudgetRights: every route of the budget without a session 401,
// without its right 403; lesen and pruefen read only; lesen and
// abschliessen do everything; a sub cash box alone gets 403 everywhere
// without a question to the role directory; lesen with teilkasse reads
// only (AK 7).
func TestBudgetRights(t *testing.T) {
	b := newBudgetBooks(t)
	v1 := b.create(b.kasse, 2026)
	v1 = b.setLines(b.kasse, v1.ID, b.lines())
	b.adopt(b.kasse, v1.ID, "2026-02-01", v1.LinesSHA256)
	draft := b.create(b.kasse, 2026)
	type req struct {
		method, target string
		body           any
	}
	reads := []req{{"GET", "/api/years/2026/budgets", nil}, {"GET", "/api/budgets/" + v1.ID, nil}}
	writes := []req{
		{"POST", "/api/years/2026/budgets", map[string]any{}},
		{"PUT", "/api/budgets/" + draft.ID + "/lines", linesBody(b.lines()[:1], draft.LinesSHA256)},
		{"POST", "/api/budgets/" + draft.ID + "/adopt", adoptBody("2026-03-01", draft.LinesSHA256)},
		{"DELETE", "/api/budgets/" + draft.ID, nil},
	}
	routes := 0
	for _, rt := range b.srv.routes() {
		if strings.Contains(rt.pattern, "budgets") {
			routes++
		}
	}
	if routes != len(reads)+len(writes) {
		t.Fatalf("%d routes of the budget", routes)
	}
	var others []string
	for _, r := range allRights {
		if r != RightRead && r != RightClose {
			others = append(others, r)
		}
	}
	anyone := b.signIn("sub-other", others...)
	auditor := b.signIn("sub-auditor", RightRead, RightAudit)
	teil := b.signIn("sub-teil", RightSubCash)
	mixed := b.signIn("sub-mixed", RightRead, RightSubCash)
	calls, _ := b.core.RoleCalls()
	for _, rq := range append(slices.Clone(reads), writes...) {
		wantError(t, b.do(nil, rq.method, rq.target, rq.body), http.StatusUnauthorized, "unauthorized")
		for _, c := range []*http.Cookie{anyone, teil} {
			wantError(t, b.do(c, rq.method, rq.target, rq.body), http.StatusForbidden, "forbidden")
		}
	}
	for _, rq := range reads {
		for _, c := range []*http.Cookie{auditor, mixed} {
			mustStatus(t, b.do(c, rq.method, rq.target, rq.body), http.StatusOK)
		}
	}
	for _, rq := range writes {
		for _, c := range []*http.Cookie{auditor, mixed} {
			wantError(t, b.do(c, rq.method, rq.target, rq.body), http.StatusForbidden, "forbidden")
		}
		if rq.method != "DELETE" {
			wantError(t, b.doOrigin(b.kasse, "https://evil.example", rq.method, rq.target, rq.body), http.StatusForbidden, "forbidden")
		}
	}
	if now, _ := b.core.RoleCalls(); now != calls {
		t.Fatalf("the role directory was asked %d times", now-calls)
	}
	if n := b.query(`SELECT count(*) FROM budgets`); n != int64(2) {
		t.Fatalf("refused writes left %v budgets", n)
	}
	closer := b.signIn("sub-closer", RightRead, RightClose)
	for _, rq := range reads {
		mustStatus(t, b.do(closer, rq.method, rq.target, rq.body), http.StatusOK)
	}
	wantError(t, b.do(closer, "POST", "/api/years/2026/budgets", map[string]any{}), http.StatusConflict, "budget_draft_exists")
	set := b.setLines(closer, draft.ID, b.lines()[:1])
	mustStatus(t, b.do(closer, "POST", "/api/budgets/"+draft.ID+"/adopt", adoptBody("2026-03-01", set.LinesSHA256)), http.StatusOK)
	next := b.create(closer, 2026)
	mustStatus(t, b.do(closer, "DELETE", "/api/budgets/"+next.ID, nil), http.StatusNoContent)
}

// TestBudgetAuditAndLogs: every change writes exactly one BUDGET_CHANGED
// with its detail and the version as object, a PUT without change none;
// neither audit_log nor the log of the requests holds an amount, the
// reference or a name of a category (AK 8).
func TestBudgetAuditAndLogs(t *testing.T) {
	b := newBudgetBooks(t)
	rows := func() []string {
		t.Helper()
		v := b.query(`SELECT coalesce(group_concat(object_id || ':' || detail, ';'), '') FROM (SELECT object_id, detail FROM audit_log
			WHERE action = 'BUDGET_CHANGED' ORDER BY at, rowid)`)
		if v == "" {
			return nil
		}
		return strings.Split(v.(string), ";")
	}
	var want []string
	step := func(id, detail string) {
		t.Helper()
		if detail != "" {
			want = append(want, id+":"+detail)
		}
		if got := rows(); !slices.Equal(got, want) {
			t.Fatalf("audit %v, want %v", got, want)
		}
	}
	v1 := b.create(b.kasse, 2026)
	step(v1.ID, "CREATED")
	v1 = b.setLines(b.kasse, v1.ID, b.lines())
	step(v1.ID, "LINES_SET")
	b.setLines(b.kasse, v1.ID, b.lines())
	step(v1.ID, "")
	wantError(t, b.do(b.kasse, "PUT", "/api/budgets/"+v1.ID+"/lines", linesBody([]map[string]any{line(b.cat.out, "VV", "IN", 9_876_543)}, v1.LinesSHA256)),
		http.StatusUnprocessableEntity, "direction_mismatch")
	step(v1.ID, "")
	b.adopt(b.kasse, v1.ID, "2026-01-20", v1.LinesSHA256)
	step(v1.ID, "ADOPTED")
	v2 := b.create(b.kasse, 2026)
	step(v2.ID, "CREATED")
	mustStatus(t, b.do(b.kasse, "DELETE", "/api/budgets/"+v2.ID+"", nil), http.StatusNoContent)
	step(v2.ID, "DISCARDED")
	if sub := b.query(`SELECT group_concat(DISTINCT sub) FROM audit_log WHERE action = 'BUDGET_CHANGED'`); sub != "sub-kasse" {
		t.Fatalf("sub %v", sub)
	}

	audit := fmt.Sprint(b.query(`SELECT group_concat(id || at || coalesce(sub, '') || action || object_id || detail, ';') FROM audit_log`))
	logs := b.logs.String()
	if !strings.Contains(logs, `"route":"/api/budgets/{id}/adopt"`) {
		t.Fatalf("log lacks the route:\n%s", logs)
	}
	for _, secret := range []string{"4711230", "47112,30", "1200000", "9876543", budgetRef, "Hilde", "TOP 5", "Kategorie", "donations", "insurance"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q", secret)
		}
		if strings.Contains(audit, secret) {
			t.Errorf("audit_log holds %q", secret)
		}
	}
}

// TestBudgetExportErase: export names the versions an account created or
// adopted; erase clears created_by_sub of a draft only and names budgets
// in retained for an adopted version; records has the budget (AK 9).
func TestBudgetExportErase(t *testing.T) {
	b := newBudgetBooks(t)
	other := b.signIn("sub-other", RightRead, RightClose)
	v1 := b.create(b.kasse, 2026)
	v1 = b.setLines(b.kasse, v1.ID, b.lines())
	b.adopt(other, v1.ID, "2026-01-20", v1.LinesSHA256)
	drafter := b.signIn("sub-drafter", RightRead, RightClose)
	v2 := b.create(drafter, 2026)

	export := func(sub string) []store.BudgetRef {
		t.Helper()
		w := b.vosCall("GET", "/vos/export?"+url.Values{"subject": {sub}}.Encode())
		mustStatus(t, w, http.StatusOK)
		for _, secret := range []string{"4711230", budgetRef} {
			if strings.Contains(w.Body.String(), secret) {
				t.Fatalf("export holds %q", secret)
			}
		}
		return decodeBody[struct {
			Data store.AccountExport `json:"data"`
		}](t, w).Data.Budgets
	}
	for _, tc := range []struct {
		sub  string
		want []store.BudgetRef
	}{
		{"sub-kasse", []store.BudgetRef{{ID: v1.ID, Year: 2026, Version: 1, State: "ADOPTED"}}},
		{"sub-other", []store.BudgetRef{{ID: v1.ID, Year: 2026, Version: 1, State: "ADOPTED"}}},
		{"sub-drafter", []store.BudgetRef{{ID: v2.ID, Year: 2026, Version: 2, State: "DRAFT"}}},
		{"sub-unknown", []store.BudgetRef{}},
	} {
		if got := export(tc.sub); !slices.Equal(got, tc.want) {
			t.Fatalf("%s: %+v", tc.sub, got)
		}
	}
	erase := func(sub string) []string {
		t.Helper()
		w := b.vosCall("POST", "/vos/erase?"+url.Values{"subject": {sub}}.Encode())
		mustStatus(t, w, http.StatusOK)
		return decodeBody[struct {
			Retained []string `json:"retained"`
		}](t, w).Retained
	}
	if r := erase("sub-drafter"); slices.Contains(r, "budgets") {
		t.Fatalf("%v", r)
	}
	if n := b.query(`SELECT count(*) FROM budgets WHERE created_by_sub IS NULL AND id = ?`, v2.ID); n != int64(1) {
		t.Fatalf("draft keeps its sub: %v", n)
	}
	if got := export("sub-drafter"); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
	for _, sub := range []string{"sub-kasse", "sub-other"} {
		if r := erase(sub); !slices.Contains(r, "budgets") {
			t.Fatalf("%s: %v", sub, r)
		}
	}
	if n := b.query(`SELECT count(*) FROM budgets WHERE id = ? AND created_by_sub = 'sub-kasse' AND adopted_by_sub = 'sub-other'`, v1.ID); n != int64(1) {
		t.Fatalf("the adopted version lost a sub: %v", n)
	}
	w := b.vosCall("GET", "/vos/records")
	mustStatus(t, w, http.StatusOK)
	for _, want := range []string{`"id":"budgets"`, `"storage":"budgets"`, "Haushaltsplan", "10 Jahre nach dem Planjahr", "lit. f"} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("records lack %q", want)
		}
	}
}

// TestBudgetCopyFromPrevious: POST with copy_from opens version 1 as a
// copy of the current version of the year before, an inactive category
// too, which adopts; every refusal leaves no budget; the audit log has
// exactly one CREATED_FROM_PREVIOUS without the source; the rights are
// those of POST {} (F5-iv, AK 1–4).
func TestBudgetCopyFromPrevious(t *testing.T) {
	b := newBudgetBooks(t)
	b.openYears(b.kasse, 2027, 2027)
	post := func(cookie *http.Cookie, year int, body any) *httptest.ResponseRecorder {
		return b.do(cookie, "POST", fmt.Sprintf("/api/years/%d/budgets", year), body)
	}
	from := func(id string) map[string]any { return map[string]any{"copy_from": id} }
	// 2024 is no fiscal year.
	wantError(t, post(b.kasse, 2025, from(store.NewUUID())), http.StatusConflict, "budget_changed")

	v1 := b.create(b.kasse, 2025)
	v1 = b.setLines(b.kasse, v1.ID, b.lines()[:2])
	b.adopt(b.kasse, v1.ID, "2025-01-10", v1.LinesSHA256)
	v2 := b.create(b.kasse, 2025)
	v2 = b.setLines(b.kasse, v2.ID, b.lines())
	v2 = b.adopt(b.kasse, v2.ID, "2025-06-01", v2.LinesSHA256)
	draft := b.create(b.kasse, 2025)
	other := b.create(b.kasse, 2027)
	other = b.setLines(b.kasse, other.ID, b.lines()[:1])
	other = b.adopt(b.kasse, other.ID, "2026-11-01", other.LinesSHA256)
	budgets := func() any { return b.query(`SELECT count(*) FROM budgets`) }
	before := budgets()

	for _, tc := range []struct {
		name   string
		year   int
		body   any
		status int
		code   string
	}{
		{"no longer current", 2026, from(v1.ID), 409, "budget_changed"},
		{"draft of the year before", 2026, from(draft.ID), 409, "budget_changed"},
		{"version of another year", 2026, from(other.ID), 409, "budget_changed"},
		{"unknown", 2026, from(store.NewUUID()), 409, "budget_changed"},
		{"no UUID", 2026, from("kaputt"), 400, "invalid"},
		{"empty", 2026, from(""), 400, "invalid"},
		{"not a string", 2026, map[string]any{"copy_from": 7}, 400, "invalid"},
		{"unknown field", 2026, map[string]any{"copy_from": v2.ID, "version": 1}, 400, "invalid"},
		{"year with versions", 2025, from(v2.ID), 409, "budget_exists"},
		{"no fiscal year", 2030, from(v2.ID), 404, "year_not_found"},
	} {
		w := post(b.kasse, tc.year, tc.body)
		if w.Code != tc.status {
			t.Fatalf("%s: %d %s", tc.name, w.Code, w.Body.String())
		}
		wantError(t, w, tc.status, tc.code)
	}
	if n := budgets(); n != before {
		t.Fatalf("refusals left %v budgets, before %v", n, before)
	}

	// Rights: those of POST {}; a sub cash box never gets there.
	teil := b.signIn("sub-teil", RightSubCash)
	reader := b.signIn("sub-reader", RightRead, RightAudit)
	wantError(t, post(nil, 2026, from(v2.ID)), http.StatusUnauthorized, "unauthorized")
	for _, c := range []*http.Cookie{teil, reader} {
		wantError(t, post(c, 2026, from(v2.ID)), http.StatusForbidden, "forbidden")
	}
	wantError(t, b.doOrigin(b.kasse, "https://evil.example", "POST", "/api/years/2026/budgets", from(v2.ID)), http.StatusForbidden, "forbidden")

	closer := b.signIn("sub-closer", RightRead, RightClose)
	w := post(closer, 2026, from(v2.ID))
	mustStatus(t, w, http.StatusCreated)
	c := decodeBody[store.BudgetDetail](t, w)
	if c.Year != 2026 || c.Version != 1 || c.State != "DRAFT" || c.LinesSHA256 != v2.LinesSHA256 || len(c.Lines) != 5 ||
		c.InCents != v2.InCents || c.OutCents != v2.OutCents || c.AdoptedOn != nil || c.AdoptedRef != nil || c.AdoptedBody != nil {
		t.Fatalf("%+v", c)
	}
	if !slices.ContainsFunc(c.Lines, func(l store.BudgetLine) bool { return l.CategoryID == b.cat.inactive }) {
		t.Fatal("the inactive category was not copied")
	}
	if sub := b.query(`SELECT created_by_sub FROM budgets WHERE id = ?`, c.ID); sub != "sub-closer" {
		t.Fatalf("created_by_sub %v", sub)
	}
	if got := decodeBody[store.BudgetDetail](t, b.do(b.kasse, "GET", "/api/budgets/"+v2.ID, nil)); got.LinesSHA256 != v2.LinesSHA256 ||
		got.State != "ADOPTED" || *got.AdoptedRef != budgetRef {
		t.Fatalf("source %+v", got)
	}
	if n := b.query(`SELECT count(*) FROM audit_log WHERE action = 'BUDGET_CHANGED' AND detail = 'CREATED_FROM_PREVIOUS' AND object_id = ?`, c.ID); n != int64(1) {
		t.Fatalf("audit %v", n)
	}
	if n := b.query(`SELECT count(*) FROM audit_log WHERE detail = 'CREATED_FROM_PREVIOUS'`); n != int64(1) {
		t.Fatalf("audit %v", n)
	}
	if n := b.query(`SELECT count(*) FROM audit_log WHERE object_id = ?`, v2.ID); n != int64(3) {
		t.Fatalf("the copy wrote to the source: %v audit rows", n)
	}

	wantError(t, post(b.kasse, 2026, from(v2.ID)), http.StatusConflict, "budget_exists")
	wantError(t, post(b.kasse, 2026, map[string]any{}), http.StatusConflict, "budget_draft_exists")
	b.adopt(b.kasse, c.ID, "2026-11-20", c.LinesSHA256)
	wantError(t, post(b.kasse, 2026, from(v2.ID)), http.StatusConflict, "budget_exists")
	if l := b.list(2026); len(l.Budgets) != 1 || l.Current == nil || *l.Current != c.ID {
		t.Fatalf("%+v", l)
	}
}
