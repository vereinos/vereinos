package api

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// The texts of a reserve in these tests; none may reach a log, the audit
// log or the export.
const (
	reserveName    = "Vereinsheim Hilde Muster"
	reservePurpose = "Dach des Vereinsheims, Angebot Firma Muster"
	reserveRef     = "TOP 7, Protokoll MV, Erika Muster"
	reserveReason  = "Tippfehler beim Betrag Erika"
)

func createReserve(e *env, cookie *http.Cookie, kind string) store.ReserveDetail {
	e.t.Helper()
	w := e.do(cookie, "POST", "/api/reserves", map[string]any{"kind": kind, "name": reserveName, "purpose": reservePurpose, "planned_year": 2028})
	mustStatus(e.t, w, http.StatusCreated)
	return decodeBody[store.ReserveDetail](e.t, w)
}

func moveBody(year int, kind string, cents int64, on string) map[string]any {
	return map[string]any{"confirm": true, "year": year, "kind": kind, "amount_cents": cents, "decided_on": on,
		"decided_body": "MEMBERS_MEETING", "decided_ref": reserveRef}
}

func recordMove(e *env, cookie *http.Cookie, id string, body map[string]any) store.ReserveDetail {
	e.t.Helper()
	w := e.do(cookie, "POST", "/api/reserves/"+id+"/moves", body)
	mustStatus(e.t, w, http.StatusCreated)
	return decodeBody[store.ReserveDetail](e.t, w)
}

func reverseMove(e *env, cookie *http.Cookie, id string) store.ReserveDetail {
	e.t.Helper()
	w := e.do(cookie, "POST", "/api/reserve-moves/"+id+"/reverse", map[string]any{"confirm": true, "reason": reserveReason})
	mustStatus(e.t, w, http.StatusCreated)
	return decodeBody[store.ReserveDetail](e.t, w)
}

// TestReserveFlow: creating with every refusal, deleting with and
// without a move, moves with every refusal, reversals and the list of a
// year (AK 2–6).
func TestReserveFlow(t *testing.T) {
	b := newBudgetBooks(t)
	e := b.env
	long := strings.Repeat("a", 81)
	for _, tc := range []struct {
		name string
		body any
	}{
		{"no kind", map[string]any{"name": "x"}},
		{"unknown kind", map[string]any{"kind": "CAPITAL", "name": "x"}},
		{"kind Nr. 4", map[string]any{"kind": "PARTICIPATION", "name": "x"}},
		{"no name", map[string]any{"kind": "FREE"}},
		{"blank name", map[string]any{"kind": "FREE", "name": "  "}},
		{"long name", map[string]any{"kind": "FREE", "name": long}},
		{"long purpose", map[string]any{"kind": "FREE", "name": "x", "purpose": strings.Repeat("a", 501)}},
		{"planned 1999", map[string]any{"kind": "FREE", "name": "x", "planned_year": 1999}},
		{"planned 2101", map[string]any{"kind": "FREE", "name": "x", "planned_year": 2101}},
		{"unknown field", map[string]any{"kind": "FREE", "name": "x", "amount_cents": 5}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantError(t, b.do(b.kasse, "POST", "/api/reserves", tc.body), http.StatusBadRequest, "invalid")
		})
	}
	if n := b.query(`SELECT count(*) FROM reserves`); n != int64(0) {
		t.Fatalf("refusals wrote %v reserves", n)
	}
	r := createReserve(e, b.kasse, "PURPOSE")
	if r.Name != reserveName || r.Purpose != reservePurpose || *r.PlannedYear != 2028 || r.CreatedYear != 2026 || r.HasMoves || len(r.Moves) != 0 {
		t.Fatalf("%+v", r)
	}
	empty := createReserve(e, b.kasse, "FREE")
	mustStatus(t, b.do(b.kasse, "DELETE", "/api/reserves/"+empty.ID, nil), http.StatusNoContent)
	wantError(t, b.do(b.kasse, "DELETE", "/api/reserves/"+empty.ID, nil), http.StatusNotFound, "not_found")
	wantError(t, b.do(b.kasse, "GET", "/api/reserves/"+empty.ID, nil), http.StatusNotFound, "not_found")

	moves := "/api/reserves/" + r.ID + "/moves"
	body := func(k string, v any) map[string]any {
		m := moveBody(2026, "ALLOCATE", 100_000, "2026-03-01")
		if v == nil {
			delete(m, k)
		} else {
			m[k] = v
		}
		return m
	}
	for _, tc := range []struct {
		name   string
		target string
		body   map[string]any
		status int
		code   string
	}{
		{"unknown year", moves, body("year", 2030), 404, "year_not_found"},
		{"unknown reserve", "/api/reserves/" + store.NewUUID() + "/moves", body("x", nil), 404, "not_found"},
		{"before January 1st of the year", moves, body("decided_on", "2025-12-31"), 400, "invalid"},
		{"after today", moves, body("decided_on", "2026-11-26"), 400, "invalid"},
		{"not a day", moves, body("decided_on", "1.3.2026"), 400, "invalid"},
		{"amount 0", moves, body("amount_cents", 0), 400, "invalid"},
		{"amount too large", moves, body("amount_cents", store.MaxReserveMoveCents+1), 400, "invalid"},
		{"unknown body", moves, body("decided_body", "CLUB"), 400, "invalid"},
		{"unknown kind", moves, body("kind", "TRANSFER"), 400, "invalid"},
		{"long reference", moves, body("decided_ref", strings.Repeat("a", 201)), 400, "invalid"},
		{"no year", moves, body("year", nil), 400, "invalid"},
		{"no confirm", moves, body("confirm", nil), 400, "unconfirmed"},
		{"confirm false", moves, body("confirm", false), 400, "unconfirmed"},
		{"release over the state", moves, body("kind", "RELEASE"), 409, "reserve_negative"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantError(t, b.do(b.kasse, "POST", tc.target, tc.body), tc.status, tc.code)
		})
	}
	if n := b.query(`SELECT count(*) FROM reserve_moves`); n != int64(0) {
		t.Fatalf("refusals wrote %v moves", n)
	}
	d := recordMove(e, b.kasse, r.ID, moveBody(2025, "ALLOCATE", 100_000, "2026-03-01"))
	alloc := d.Moves[0]
	if d.BalanceCents != 100_000 || !d.HasMoves || alloc.Year != 2025 || *alloc.DecidedRef != reserveRef || *alloc.DecidedBody != "MEMBERS_MEETING" {
		t.Fatalf("%+v", d)
	}
	wantError(t, b.do(b.kasse, "DELETE", "/api/reserves/"+r.ID, nil), http.StatusConflict, "reserve_has_moves")
	d = recordMove(e, b.kasse, r.ID, moveBody(2026, "RELEASE", 60_000, "2026-11-25"))
	release := d.Moves[1]
	// 2025 ends at 1.000 €, 2026 at 400 €: releasing 500 € in 2025 would
	// leave 2026 below 0, so would reversing the allocation.
	wantError(t, b.do(b.kasse, "POST", moves, moveBody(2025, "RELEASE", 50_000, "2026-03-01")), http.StatusConflict, "reserve_negative")
	rev := "/api/reserve-moves/" + alloc.ID + "/reverse"
	wantError(t, b.do(b.kasse, "POST", rev, map[string]any{"confirm": true, "reason": reserveReason}), http.StatusConflict, "reserve_negative")
	wantError(t, b.do(b.kasse, "POST", rev, map[string]any{"confirm": true}), http.StatusBadRequest, "invalid")
	wantError(t, b.do(b.kasse, "POST", rev, map[string]any{"confirm": true, "reason": " "}), http.StatusBadRequest, "invalid")
	wantError(t, b.do(b.kasse, "POST", rev, map[string]any{"reason": reserveReason}), http.StatusBadRequest, "unconfirmed")
	wantError(t, b.do(b.kasse, "POST", "/api/reserve-moves/"+store.NewUUID()+"/reverse", map[string]any{"confirm": true, "reason": "x"}),
		http.StatusNotFound, "not_found")

	d = reverseMove(e, b.kasse, release.ID)
	reversal := d.Moves[2]
	if d.BalanceCents != 100_000 || reversal.ReversesID == nil || *reversal.ReversesID != release.ID || *reversal.Reason != reserveReason ||
		reversal.Kind != "RELEASE" || reversal.Year != 2026 || reversal.AmountCents != 60_000 || reversal.DecidedOn != nil ||
		d.Moves[1].ReversedBy == nil || *d.Moves[1].ReversedBy != reversal.ID {
		t.Fatalf("%+v", d.Moves)
	}
	wantError(t, b.do(b.kasse, "POST", "/api/reserve-moves/"+release.ID+"/reverse", map[string]any{"confirm": true, "reason": "nochmal"}),
		http.StatusConflict, "move_reversed")
	wantError(t, b.do(b.kasse, "POST", "/api/reserve-moves/"+reversal.ID+"/reverse", map[string]any{"confirm": true, "reason": "nochmal"}),
		http.StatusConflict, "is_reversal")

	list := func(year int) store.ReserveYear {
		t.Helper()
		w := b.do(b.kasse, "GET", fmt.Sprintf("/api/years/%d/reserves", year), nil)
		mustStatus(t, w, http.StatusOK)
		return decodeBody[store.ReserveYear](t, w)
	}
	y25, y26 := list(2025), list(2026)
	if len(y25.Reserves) != 1 || y25.Reserves[0].ClosingCents != 100_000 || y25.Totals.AllocatedCents != 100_000 || len(y25.Reserves[0].Moves) != 1 {
		t.Fatalf("2025: %+v", y25)
	}
	if got := y26.Reserves[0]; got.OpeningCents != 100_000 || got.ReleasedCents != 0 || got.ClosingCents != 100_000 || len(got.Moves) != 2 {
		t.Fatalf("2026: %+v", y26)
	}
	if !slices.Equal(y26.Hints, []string{"timely_use_exempt", "exceeds_funds"}) || len(y26.Reserves[0].Hints) != 0 {
		t.Fatalf("hints %v %v", y26.Hints, y26.Reserves[0].Hints)
	}
	wantError(t, b.do(b.kasse, "GET", "/api/years/2030/reserves", nil), http.StatusNotFound, "year_not_found")
	wantError(t, b.do(b.kasse, "GET", "/api/years/abc/reserves", nil), http.StatusNotFound, "year_not_found")
	// The JSON of the overview is as before: reserves are not in it.
	w := b.do(b.kasse, "GET", "/api/years/2026/overview", nil)
	mustStatus(t, w, http.StatusOK)
	if strings.Contains(w.Body.String(), "reserve") {
		t.Fatal("overview names reserves")
	}
	// The cash report prints the section.
	w = b.do(b.kasse, "GET", "/api/years/2026/report", nil)
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), "<h2>Rücklagen (§ 62 AO)</h2>") || !strings.Contains(w.Body.String(), "Vereinsheim Hilde Muster") {
		t.Fatal("report lacks the reserves")
	}
}

// TestReserveClosedYear: a reserve takes moves and reversals in a closed
// and audited year; the chain, the closing with its proof, the audit
// page with facts_sha256 and the audit note stay as they were (AK 3,
// AK 10).
func TestReserveClosedYear(t *testing.T) {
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
			{cb.kasse, "/api/years/2025/audit/report"}, {cb.kasse, "/api/years/2026/chain"}, {cb.kasse, "/api/years/2025/overview"},
		} {
			w := cb.do(rq.cookie, "GET", rq.target, nil)
			mustStatus(t, w, http.StatusOK)
			out = append(out, w.Body.String())
		}
		for _, q := range []string{
			`SELECT group_concat(id || chain_head || entry_count || counts_sha256 || balances || checklist_sha256 || retain_until, ';') FROM year_closings`,
			`SELECT group_concat(id || chain_head || snapshot_sha256 || closing_id, ';') FROM audits`,
			`SELECT group_concat(hash, ';') FROM entries`,
			`SELECT group_concat(year || state, ';') FROM fiscal_years`,
		} {
			out = append(out, fmt.Sprint(cb.query(q)))
		}
		return out
	}
	before := snapshot()
	if !strings.Contains(before[2], `"facts_sha256":"`+page.FactsSHA256+`"`) {
		t.Fatal("audit page without facts_sha256")
	}
	r := createReserve(cb.env, cb.kasse, "REPLACEMENT")
	d := recordMove(cb.env, cb.kasse, r.ID, moveBody(2025, "ALLOCATE", 10_000, "2026-01-02"))
	recordMove(cb.env, cb.kasse, r.ID, moveBody(2025, "ALLOCATE", 5_000, "2025-12-01"))
	reverseMove(cb.env, cb.kasse, d.Moves[0].ID)
	if after := snapshot(); !slices.Equal(after, before) {
		t.Fatalf("the closed year changed:\n%v\n%v", before, after)
	}
	w = cb.do(cb.kasse, "GET", "/api/years/2025/report", nil)
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), "<h2>Rücklagen (§ 62 AO)</h2>") || !strings.Contains(w.Body.String(), "50,00 €") {
		t.Error("the report lacks the reserve")
	}
}

// TestReserveRights: every route without a session 401, without its
// right 403; lesen reads, abschliessen writes; a sub cash box alone, or
// lesen with teilkasse, never writes and the sub cash box alone never
// reads, without a question to the role directory; every write is
// refused while a restore is unconfirmed (AK 7).
func TestReserveRights(t *testing.T) {
	b := newBudgetBooks(t)
	r := createReserve(b.env, b.kasse, "FREE")
	d := recordMove(b.env, b.kasse, r.ID, moveBody(2026, "ALLOCATE", 5_000, "2026-02-01"))
	spare := createReserve(b.env, b.kasse, "FREE")
	type req struct {
		method, target string
		body           any
		status         int
	}
	reads := []req{{"GET", "/api/years/2026/reserves", nil, 200}, {"GET", "/api/years/2026/reserves.csv", nil, 200}, {"GET", "/api/reserves/" + r.ID, nil, 200},
		{"GET", "/api/reserves/" + r.ID + "/moves.csv", nil, 200}}
	writes := []req{
		{"POST", "/api/reserves", map[string]any{"kind": "FREE", "name": "x"}, 201},
		{"POST", "/api/reserves/" + r.ID + "/moves", moveBody(2026, "ALLOCATE", 1, "2026-02-02"), 201},
		{"POST", "/api/reserve-moves/" + d.Moves[0].ID + "/reverse", map[string]any{"confirm": true, "reason": "x"}, 201},
		{"DELETE", "/api/reserves/" + spare.ID, nil, 204},
	}
	routes := 0
	for _, rt := range b.srv.routes() {
		if strings.Contains(rt.pattern, "reserve") {
			routes++
		}
	}
	if routes != len(reads)+len(writes) {
		t.Fatalf("%d routes of the reserves", routes)
	}
	var others []string
	for _, r := range allRights {
		if r != RightRead && r != RightClose {
			others = append(others, r)
		}
	}
	anyone := b.signIn("sub-other", others...)
	reader := b.signIn("sub-reader", RightRead, RightAudit)
	teil := b.signIn("sub-teil", RightSubCash)
	mixed := b.signIn("sub-mixed", RightRead, RightSubCash)
	closer := b.signIn("sub-closer", RightRead, RightClose)
	calls, _ := b.core.RoleCalls()
	for _, rq := range append(slices.Clone(reads), writes...) {
		wantError(t, b.do(nil, rq.method, rq.target, rq.body), http.StatusUnauthorized, "unauthorized")
		for _, c := range []*http.Cookie{anyone, teil} {
			wantError(t, b.do(c, rq.method, rq.target, rq.body), http.StatusForbidden, "forbidden")
		}
	}
	for _, rq := range reads {
		for _, c := range []*http.Cookie{reader, mixed, closer} {
			mustStatus(t, b.do(c, rq.method, rq.target, rq.body), http.StatusOK)
		}
	}
	if got := b.do(reader, "GET", "/api/reserves/"+r.ID+"/moves.csv", nil).Header().Get("Content-Type"); got != "text/csv; charset=utf-8" {
		t.Errorf("moves.csv type %q", got)
	}
	for _, target := range []string{"/api/reserves/res-unknown/moves.csv", "/api/reserves/" + r.ID + "x/moves.csv"} {
		wantError(t, b.do(reader, "GET", target, nil), http.StatusNotFound, "not_found")
	}
	for _, rq := range writes {
		for _, c := range []*http.Cookie{reader, mixed} {
			wantError(t, b.do(c, rq.method, rq.target, rq.body), http.StatusForbidden, "forbidden")
		}
		if rq.method != "DELETE" {
			wantError(t, b.doOrigin(closer, "https://evil.example", rq.method, rq.target, rq.body), http.StatusForbidden, "forbidden")
		}
	}
	if now, _ := b.core.RoleCalls(); now != calls {
		t.Fatalf("the role directory was asked %d times", now-calls)
	}
	for _, target := range []string{"/api/years/2031/reserves.csv", "/api/years/abcd/reserves.csv"} {
		wantError(t, b.do(reader, "GET", target, nil), http.StatusNotFound, "year_not_found")
	}
	if err := os.WriteFile(b.marker, []byte("2026-11-24T03:00:00Z\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, rq := range writes {
		wantError(t, b.do(closer, rq.method, rq.target, rq.body), http.StatusConflict, "restore_unconfirmed")
	}
	for _, rq := range reads {
		mustStatus(t, b.do(closer, rq.method, rq.target, rq.body), http.StatusOK)
	}
	if n := b.query(`SELECT (SELECT count(*) FROM reserves) || '/' || (SELECT count(*) FROM reserve_moves)`); n != "2/1" {
		t.Fatalf("refused writes left %v", n)
	}
	if err := os.WriteFile(b.marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, rq := range writes {
		mustStatus(t, b.do(closer, rq.method, rq.target, rq.body), rq.status)
	}
}

// TestReserveAuditAndLogs: CREATED, MOVE_RECORDED, MOVE_REVERSED and
// DELETED each once with the reserve or the move as object; reading
// (detail, list, both CSV, overview page) writes none; neither audit_log nor
// the log of the requests holds a name, purpose, reference, reason or
// amount (AK 8, F6-iii AK 6, F6-iv AK 3).
func TestReserveAuditAndLogs(t *testing.T) {
	b := newBudgetBooks(t)
	r := createReserve(b.env, b.kasse, "PURPOSE")
	d := recordMove(b.env, b.kasse, r.ID, moveBody(2026, "ALLOCATE", 4_711_230, "2026-02-01"))
	wantError(t, b.do(b.kasse, "POST", "/api/reserves/"+r.ID+"/moves", moveBody(2026, "RELEASE", 9_876_543, "2026-02-02")),
		http.StatusConflict, "reserve_negative")
	rev := reverseMove(b.env, b.kasse, d.Moves[0].ID)
	gone := createReserve(b.env, b.kasse, "FREE")
	mustStatus(t, b.do(b.kasse, "DELETE", "/api/reserves/"+gone.ID, nil), http.StatusNoContent)

	// Reading the reserves, their CSV, the CSV of the moves and the
	// overview page writes nothing to the audit log (F6-iii, F6-iv).
	rows := b.query(`SELECT count(*) FROM audit_log`)
	for _, target := range []string{"/api/reserves/" + r.ID, "/api/reserves/" + r.ID + "/moves.csv", "/api/years/2026/reserves", "/api/years/2026/reserves.csv", "/api/years/2026/overview.html"} {
		mustStatus(t, b.do(b.kasse, "GET", target, nil), http.StatusOK)
	}
	if n := b.query(`SELECT count(*) FROM audit_log`); n != rows {
		t.Fatalf("reading wrote the audit log: %v, %v", rows, n)
	}

	got := fmt.Sprint(b.query(`SELECT group_concat(object_id || ':' || detail, ';') FROM (SELECT object_id, detail FROM audit_log
		WHERE action = 'RESERVE_CHANGED' ORDER BY at, rowid)`))
	want := strings.Join([]string{r.ID + ":CREATED", d.Moves[0].ID + ":MOVE_RECORDED", rev.Moves[1].ID + ":MOVE_REVERSED",
		gone.ID + ":CREATED", gone.ID + ":DELETED"}, ";")
	if got != want {
		t.Fatalf("audit %s, want %s", got, want)
	}
	audit := fmt.Sprint(b.query(`SELECT group_concat(id || at || coalesce(sub, '') || action || object_id || detail, ';') FROM audit_log`))
	logs := b.logs.String()
	for _, route := range []string{`"route":"/api/reserves/{id}/moves"`, `"route":"/api/years/{year}/reserves.csv"`, `"route":"/api/reserves/{id}"`,
		`"route":"/api/reserves/{id}/moves.csv"`} {
		if !strings.Contains(logs, route) {
			t.Fatalf("log lacks %s:\n%s", route, logs)
		}
	}
	if !strings.Contains(logs, `"route":"/api/reserves/{id}/moves"`) {
		t.Fatalf("log lacks the route:\n%s", logs)
	}
	for _, secret := range []string{"4711230", "47112,30", "9876543", reserveName, reservePurpose, reserveRef, reserveReason, "Hilde", "Erika", "TOP 7", "Dach"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q", secret)
		}
		if strings.Contains(audit, secret) {
			t.Errorf("audit_log holds %q", secret)
		}
	}
}

// TestReserveExportErase: export names the reserves an account created
// and the moves it recorded (id, year, kind) without amounts or texts;
// erase clears created_by_sub of every reserve, moves keep
// recorded_by_sub and retained names reserve_moves; records has both
// (AK 11).
func TestReserveExportErase(t *testing.T) {
	b := newBudgetBooks(t)
	creator := b.signIn("sub-creator", RightRead, RightClose)
	recorder := b.signIn("sub-recorder", RightRead, RightClose)
	idle := createReserve(b.env, creator, "FREE")
	r := createReserve(b.env, creator, "REPLACEMENT")
	d := recordMove(b.env, recorder, r.ID, moveBody(2025, "ALLOCATE", 4_711_230, "2025-12-01"))

	type data struct {
		Reserves     []store.ReserveRef     `json:"reserves"`
		ReserveMoves []store.ReserveMoveRef `json:"reserve_moves"`
	}
	export := func(sub string) data {
		t.Helper()
		w := b.vosCall("GET", "/vos/export?"+url.Values{"subject": {sub}}.Encode())
		mustStatus(t, w, http.StatusOK)
		for _, secret := range []string{"4711230", reserveName, reservePurpose, reserveRef} {
			if strings.Contains(w.Body.String(), secret) {
				t.Fatalf("export holds %q", secret)
			}
		}
		return decodeBody[struct {
			Data data `json:"data"`
		}](t, w).Data
	}
	// Both are created at the same time of the test clock, so by id.
	if got := export("sub-creator"); len(got.Reserves) != 2 || !slices.Contains(got.Reserves, store.ReserveRef{ID: idle.ID, Year: 2026, Kind: "FREE"}) ||
		!slices.Contains(got.Reserves, store.ReserveRef{ID: r.ID, Year: 2026, Kind: "REPLACEMENT"}) || len(got.ReserveMoves) != 0 {
		t.Fatalf("%+v", got)
	}
	if got := export("sub-recorder"); len(got.Reserves) != 0 ||
		!slices.Equal(got.ReserveMoves, []store.ReserveMoveRef{{ID: d.Moves[0].ID, Year: 2025, Kind: "ALLOCATE"}}) {
		t.Fatalf("%+v", got)
	}
	if got := export("sub-unknown"); got.Reserves == nil || got.ReserveMoves == nil || len(got.Reserves)+len(got.ReserveMoves) != 0 {
		t.Fatalf("%+v", got)
	}
	erase := func(sub string) []string {
		t.Helper()
		w := b.vosCall("POST", "/vos/erase?"+url.Values{"subject": {sub}}.Encode())
		mustStatus(t, w, http.StatusOK)
		return decodeBody[struct {
			Retained []string `json:"retained"`
		}](t, w).Retained
	}
	if got := erase("sub-creator"); slices.Contains(got, "reserves") || slices.Contains(got, "reserve_moves") {
		t.Fatalf("%v", got)
	}
	if n := b.query(`SELECT count(*) FROM reserves WHERE created_by_sub IS NOT NULL`); n != int64(0) {
		t.Fatalf("%v reserves keep a sub", n)
	}
	if got := export("sub-creator"); len(got.Reserves) != 0 {
		t.Fatalf("%+v", got)
	}
	if got := erase("sub-recorder"); !slices.Contains(got, "reserve_moves") {
		t.Fatalf("%v", got)
	}
	if n := b.query(`SELECT count(*) FROM reserve_moves WHERE recorded_by_sub = 'sub-recorder'`); n != int64(1) {
		t.Fatalf("the move lost its sub: %v", n)
	}
	if got := export("sub-recorder"); len(got.ReserveMoves) != 1 {
		t.Fatalf("%+v", got)
	}
	w := b.vosCall("GET", "/vos/records")
	mustStatus(t, w, http.StatusOK)
	for _, want := range []string{`"id":"reserves"`, `"storage":"reserves"`, `"id":"reserve_moves"`, `"storage":"reserve_moves"`, "§ 62 AO",
		"Solange die Rücklage besteht", "+ 10 Jahre", "lit. f"} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("records lack %q", want)
		}
	}
}

// TestReservesCSVRoute: reserves.csv is a download named ruecklagen-{year}.csv
// with the name of a reserve with a move but never its purpose, the
// reference or the reason; a year without a move has the head only
// (F6-iii AK 5).
func TestReservesCSVRoute(t *testing.T) {
	b := newBudgetBooks(t)
	r := createReserve(b.env, b.kasse, "PURPOSE")
	d := recordMove(b.env, b.kasse, r.ID, moveBody(2026, "ALLOCATE", 5_000, "2026-02-01"))
	reverseMove(b.env, b.kasse, d.Moves[0].ID)
	recordMove(b.env, b.kasse, r.ID, moveBody(2026, "ALLOCATE", 7_500, "2026-02-02"))
	w := b.do(b.kasse, "GET", "/api/years/2026/reserves.csv", nil)
	mustStatus(t, w, http.StatusOK)
	if got := w.Header().Get("Content-Disposition"); got != `attachment; filename=ruecklagen-2026.csv` {
		t.Errorf("disposition %q", got)
	}
	if got := w.Header().Get("Content-Type"); got != "text/csv; charset=utf-8" {
		t.Errorf("type %q", got)
	}
	body := w.Body.String()
	if !strings.Contains(body, reserveName+";2028;0,00;75,00;0,00;75,00;\r\n") {
		t.Errorf("row missing:\n%s", body)
	}
	for _, never := range []string{reservePurpose, reserveRef, reserveReason, "Dach", "TOP 7", "Tippfehler"} {
		if strings.Contains(body, never) {
			t.Errorf("csv holds %q", never)
		}
	}
	w = b.do(b.kasse, "GET", "/api/years/2025/reserves.csv", nil)
	mustStatus(t, w, http.StatusOK)
	if got := strings.Count(w.Body.String(), "\r\n"); got != 1 {
		t.Errorf("year without a move: %d lines", got)
	}
}

// TestReserveMovesCSVRoute: moves.csv is a download named
// ruecklage-<first 8 characters of the id>.csv with every move and the
// state, never the name, purpose, reference or reason; a reserve without
// a move has the head only (F6-iv AK 1-3).
func TestReserveMovesCSVRoute(t *testing.T) {
	b := newBudgetBooks(t)
	r := createReserve(b.env, b.kasse, "PURPOSE")
	d := recordMove(b.env, b.kasse, r.ID, moveBody(2026, "ALLOCATE", 5_000, "2026-02-01"))
	reverseMove(b.env, b.kasse, d.Moves[0].ID)
	recordMove(b.env, b.kasse, r.ID, moveBody(2026, "ALLOCATE", 7_500, "2026-02-02"))
	w := b.do(b.kasse, "GET", "/api/reserves/"+r.ID+"/moves.csv", nil)
	mustStatus(t, w, http.StatusOK)
	if got, want := w.Header().Get("Content-Disposition"), "attachment; filename=ruecklage-"+r.ID[:8]+".csv"; got != want {
		t.Errorf("disposition %q, want %q", got, want)
	}
	if got := w.Header().Get("Content-Type"); got != "text/csv; charset=utf-8" {
		t.Errorf("type %q", got)
	}
	want := "\uFEFFJahr;Art;Betrag;Beschlossen am;Gremium;Nach Prüfvermerk eingetragen\r\n" +
		"2026;Zuführung;50,00;01.02.2026;Mitgliederversammlung;\r\n" +
		"2026;Zuführung;75,00;02.02.2026;Mitgliederversammlung;\r\n" +
		"2026;Gegeneintrag Zuführung;50,00;;;\r\n" +
		";Stand;75,00;;;\r\n"
	if got := w.Body.String(); got != want {
		t.Errorf("%q\nwant %q", got, want)
	}
	for _, never := range []string{reserveName, reservePurpose, reserveRef, reserveReason, "Hilde", "Dach", "TOP 7", "Tippfehler"} {
		if strings.Contains(w.Body.String(), never) || strings.Contains(w.Header().Get("Content-Disposition"), never) {
			t.Errorf("csv holds %q", never)
		}
	}
	empty := createReserve(b.env, b.kasse, "FREE")
	w = b.do(b.kasse, "GET", "/api/reserves/"+empty.ID+"/moves.csv", nil)
	mustStatus(t, w, http.StatusOK)
	if got := strings.Count(w.Body.String(), "\r\n"); got != 1 {
		t.Errorf("reserve without a move: %d lines", got)
	}
}
