package api

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
)

// roleCase is a route of /api with a request that succeeds with the right.
type roleCase struct {
	method, pattern string
	// prepare creates what the request needs and returns its target and
	// body.
	prepare func(e *env, admin *http.Cookie) (target string, body any)
	want    int
}

func create(e *env, admin *http.Cookie, target string, body any) map[string]any {
	e.t.Helper()
	w := e.do(admin, "POST", target, body)
	mustStatus(e.t, w, http.StatusCreated)
	return decodeBody[map[string]any](e.t, w)
}

func roleCases() []roleCase {
	static := func(target string, body any) func(*env, *http.Cookie) (string, any) {
		return func(*env, *http.Cookie) (string, any) { return target, body }
	}
	reduction := map[string]any{"name": "Schüler", "kind": "PERCENT", "value": 50, "needs_proof": true}
	return append([]roleCase{
		{"GET", "/api/me", static("/api/me", nil), 200},
		{"GET", "/api/fee-types", static("/api/fee-types", nil), 200},
		{"GET", "/api/members", static("/api/members", nil), 200},
		{"GET", "/api/settings", static("/api/settings", nil), 200},
		{"PUT", "/api/settings", static("/api/settings", map[string]any{"proration": "FULL", "lead_days": 3, "prenotice_days": 14, "mandate_prefix": nil}), 200},
		{"GET", "/api/settings/core-club", static("/api/settings/core-club", nil), 200},
		{"GET", "/api/fee-rates", static("/api/fee-rates", nil), 200},
		{"POST", "/api/fee-rates", static("/api/fee-rates", feeRate(feeA, "2027-01-01", 12000)), 201},
		{"PUT", "/api/fee-rates/{id}", func(e *env, admin *http.Cookie) (string, any) {
			r := create(e, admin, "/api/fee-rates", feeRate(feeB, "2027-01-01", 100))
			return "/api/fee-rates/" + r["id"].(string), feeRate(feeB, "2027-01-01", 200)
		}, 200},
		{"DELETE", "/api/fee-rates/{id}", func(e *env, admin *http.Cookie) (string, any) {
			r := create(e, admin, "/api/fee-rates", feeRate(feeB, "2028-01-01", 100))
			return "/api/fee-rates/" + r["id"].(string), nil
		}, 204},
		{"GET", "/api/reductions", static("/api/reductions", nil), 200},
		{"POST", "/api/reductions", static("/api/reductions", reduction), 201},
		{"PUT", "/api/reductions/{id}", func(e *env, admin *http.Cookie) (string, any) {
			r := create(e, admin, "/api/reductions", reduction)
			return "/api/reductions/" + r["id"].(string), map[string]any{"name": "Azubi", "kind": "FIXED", "value": 500}
		}, 200},
		{"DELETE", "/api/reductions/{id}", func(e *env, admin *http.Cookie) (string, any) {
			r := create(e, admin, "/api/reductions", reduction)
			return "/api/reductions/" + r["id"].(string), nil
		}, 204},
		{"GET", "/api/member-reductions", static("/api/member-reductions?member="+anna, nil), 200},
		{"POST", "/api/member-reductions", func(e *env, admin *http.Cookie) (string, any) {
			r := create(e, admin, "/api/reductions", reduction)
			return "/api/member-reductions", map[string]any{"member": anna, "reduction_id": r["id"], "valid_from": "2027-01-01", "valid_to": "2027-01-31"}
		}, 201},
		{"PUT", "/api/member-reductions/{id}", func(e *env, admin *http.Cookie) (string, any) {
			r := create(e, admin, "/api/reductions", reduction)
			m := create(e, admin, "/api/member-reductions", map[string]any{"member": ben, "reduction_id": r["id"], "valid_from": "2027-01-01", "valid_to": "2027-01-31"})
			return "/api/member-reductions/" + m["id"].(string), map[string]any{"member": ben, "reduction_id": r["id"], "valid_from": "2027-01-01", "proof_checked_on": "2026-12-01"}
		}, 200},
		{"DELETE", "/api/member-reductions/{id}", func(e *env, admin *http.Cookie) (string, any) {
			r := create(e, admin, "/api/reductions", reduction)
			m := create(e, admin, "/api/member-reductions", map[string]any{"member": cleo, "reduction_id": r["id"], "valid_from": "2027-01-01", "valid_to": "2027-01-31"})
			return "/api/member-reductions/" + m["id"].(string), nil
		}, 204},
		{"GET", "/api/payers", static("/api/payers", nil), 200},
		{"PUT", "/api/payers/{member}", static("/api/payers/"+dora, map[string]any{"method": "TRANSFER"}), 200},
		{"DELETE", "/api/payers/{member}", func(e *env, admin *http.Cookie) (string, any) {
			mustStatus(e.t, e.do(admin, "PUT", "/api/payers/"+cleo, map[string]any{"method": "DEBIT"}), 200)
			return "/api/payers/" + cleo, nil
		}, 204},
	}, append(append(append(append(chargeRoleCases(), historyRoleCases()...), mandateRoleCases()...), setupRoleCases()...), append(append(collectionRoleCases(), prenoticeRoleCases()...), reportRoleCases()...)...)...)
}

// TestRoles goes over every route of /api: 401 without a session, 403
// without the right, 2xx with it; writes need the Origin of the module
// and refuse a body over 64 KiB.
func TestRoles(t *testing.T) {
	cases := roleCases()
	var patterns []string
	for _, rt := range (&server{}).routes() {
		patterns = append(patterns, rt.pattern)
	}
	for _, tc := range cases {
		patterns = slices.DeleteFunc(patterns, func(p string) bool { return p == tc.method+" "+tc.pattern })
	}
	if len(patterns) > 0 {
		t.Fatalf("routes without a case: %v", patterns)
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.pattern, func(t *testing.T) {
			e := newEnv(t)
			admin := e.signIn("sub-admin", allRights...)
			target, body := tc.prepare(e, admin)
			need := RightRead
			switch {
			case strings.HasPrefix(tc.pattern, "/api/settings") && tc.method == "PUT", tc.pattern == "/api/setup", tc.pattern == "/api/settings/core-club":
				need = RightSetup
			case strings.HasPrefix(tc.pattern, "/api/mandates") && tc.method != "GET":
				need = RightCollect
			case strings.HasPrefix(tc.pattern, "/api/collections") && (tc.method != "GET" || strings.HasSuffix(tc.pattern, "/preview")),
				strings.HasPrefix(tc.pattern, "/api/collection-items"), strings.HasPrefix(tc.pattern, "/api/prenotices"):
				need = RightCollect
			case tc.method != "GET":
				need = RightManage
			}
			others := slices.DeleteFunc(slices.Clone(allRights), func(r string) bool { return r == need })

			wantError(t, e.do(nil, tc.method, target, body), http.StatusUnauthorized, "unauthorized")
			wantError(t, e.do(e.signIn("sub-other", others...), tc.method, target, body), http.StatusForbidden, "forbidden")
			wantError(t, e.do(e.signIn("sub-none"), tc.method, target, body), http.StatusForbidden, "forbidden")
			allowed := e.signIn("sub-right", need)
			if tc.method != "GET" {
				for _, origin := range []string{"", "https://evil.example", "https://verein.example"} {
					wantError(t, e.doOrigin(allowed, origin, tc.method, target, body), http.StatusForbidden, "forbidden")
				}
			}
			if tc.method == "POST" || tc.method == "PUT" || tc.method == "PATCH" {
				big := `{"name":"` + strings.Repeat("a", MaxBody) + `"}`
				wantError(t, e.do(allowed, tc.method, target, big), http.StatusRequestEntityTooLarge, "too_large")
			}
			if w := e.do(allowed, tc.method, target, body); w.Code != tc.want {
				t.Fatalf("with right: %d %s, want %d", w.Code, w.Body.String(), tc.want)
			}
		})
	}
}

func TestNotFound(t *testing.T) {
	e := newEnv(t)
	admin := e.signIn("sub-admin", allRights...)
	for _, target := range []string{"/index.html", "/assets/x.js", "/api/unknown", "/api", "/login/x"} {
		wantError(t, e.do(admin, "GET", target, nil), http.StatusNotFound, "not_found")
	}
	// The UI is not built in the tests (newEnv): app routes say so.
	for _, target := range []string{"/", "/rates", "/payers"} {
		wantError(t, e.do(admin, "GET", target, nil), http.StatusNotFound, "ui_not_built")
	}
	wantError(t, e.do(admin, "PUT", "/api/fee-rates/none", feeRate(feeA, "2027-01-01", 1)), http.StatusNotFound, "not_found")
	wantError(t, e.do(admin, "DELETE", "/api/reductions/none", nil), http.StatusNotFound, "not_found")
	wantError(t, e.do(admin, "POST", "/api/reductions", "{}"), http.StatusBadRequest, "invalid")
}

func TestSettings(t *testing.T) {
	e := newEnv(t)
	admin := e.signIn("sub-admin", allRights...)
	w := e.do(admin, "GET", "/api/settings", nil)
	mustStatus(t, w, http.StatusOK)
	if got := strings.TrimSpace(w.Body.String()); got != `{"proration":"MONTHS","lead_days":2,"prenotice_days":14,"mandate_prefix":null,"creditor":null,`+
		`"restore":{"restored_at":null,"acknowledged_at":null,"locked":false}}` {
		t.Fatalf("defaults %s", got)
	}
	good := map[string]any{"proration": "NEXT", "lead_days": 5, "prenotice_days": 30, "mandate_prefix": "VFL"}
	mustStatus(t, e.do(admin, "PUT", "/api/settings", good), http.StatusOK)
	for _, tc := range []struct {
		field string
		value any
	}{
		{"proration", "HALF"}, {"proration", nil}, {"proration", 1},
		{"lead_days", 0}, {"lead_days", 11}, {"lead_days", 2.5}, {"lead_days", "2"},
		{"prenotice_days", 0}, {"prenotice_days", 61}, {"prenotice_days", nil},
		{"mandate_prefix", ""}, {"mandate_prefix", "vfl"}, {"mandate_prefix", "ABCDEFGHIJK"}, {"mandate_prefix", "A-1"}, {"mandate_prefix", 7},
	} {
		body := map[string]any{}
		for k, v := range good {
			body[k] = v
		}
		body[tc.field] = tc.value
		wantError(t, e.do(admin, "PUT", "/api/settings", body), http.StatusBadRequest, "invalid")
		delete(body, tc.field)
		wantError(t, e.do(admin, "PUT", "/api/settings", body), http.StatusBadRequest, "invalid")
	}
	wantError(t, e.do(admin, "PUT", "/api/settings", map[string]any{"proration": "NEXT", "lead_days": 5, "prenotice_days": 30, "mandate_prefix": nil, "creditor_id": "x"}), http.StatusBadRequest, "invalid")
	got := decodeBody[store.Settings](t, e.do(admin, "GET", "/api/settings", nil))
	if got.Proration != "NEXT" || got.LeadDays != 5 || got.PrenoticeDays != 30 || got.MandatePrefix == nil || *got.MandatePrefix != "VFL" {
		t.Fatalf("invalid PUTs changed the settings: %+v", got)
	}
	good["mandate_prefix"] = nil
	mustStatus(t, e.do(admin, "PUT", "/api/settings", good), http.StatusOK)
	if got := decodeBody[store.Settings](t, e.do(admin, "GET", "/api/settings", nil)); got.MandatePrefix != nil {
		t.Fatalf("mandate_prefix %v", *got.MandatePrefix)
	}
	wantError(t, e.do(admin, "PUT", "/api/settings", nil), http.StatusUnsupportedMediaType, "unsupported_media_type")
}

func TestFeeRates(t *testing.T) {
	e := newEnv(t)
	admin := e.signIn("sub-admin", allRights...)
	wantError(t, e.do(admin, "POST", "/api/fee-rates", feeRate("unknown-fee-type", "2027-01-01", 100)), http.StatusUnprocessableEntity, "unknown_fee_type")
	create(e, admin, "/api/fee-rates", feeRate(feeB, "2027-01-01", 100))
	create(e, admin, "/api/fee-rates", feeRate(feeA, "2028-01-01", 100))
	a := create(e, admin, "/api/fee-rates", feeRate(feeA, "2027-01-01", 100))
	wantError(t, e.do(admin, "POST", "/api/fee-rates", feeRate(feeA, "2027-01-01", 5)), http.StatusConflict, "conflict")
	wantError(t, e.do(admin, "PUT", "/api/fee-rates/"+a["id"].(string), feeRate(feeA, "2028-01-01", 5)), http.StatusConflict, "conflict")
	for name, body := range map[string]map[string]any{
		"negative":        feeRate(feeA, "2029-01-01", -1),
		"too much":        feeRate(feeA, "2029-01-01", 10_000_001),
		"not the first":   feeRate(feeA, "2029-01-15", 100),
		"not a date":      feeRate(feeA, "01.01.2029", 100),
		"fraction":        feeRate(feeA, "2029-01-01", 0),
		"offset of month": {"fee_type_id": feeA, "valid_from": "2029-01-01", "amount_cents": 1, "period_kind": "MONTH", "due_offset_days": 28},
		"offset of year":  {"fee_type_id": feeA, "valid_from": "2029-01-01", "amount_cents": 1, "period_kind": "YEAR", "due_offset_days": 365},
		"kind":            {"fee_type_id": feeA, "valid_from": "2029-01-01", "amount_cents": 1, "period_kind": "WEEK", "due_offset_days": 0},
		"missing":         {"fee_type_id": feeA, "valid_from": "2029-01-01", "period_kind": "YEAR", "due_offset_days": 0},
	} {
		if name == "fraction" {
			body["amount_cents"] = 1.5
		}
		if w := e.do(admin, "POST", "/api/fee-rates", body); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, w.Code, w.Body.String())
		}
	}
	w := e.do(admin, "POST", "/api/fee-rates", feeRate(feeA, "2029-01-01", 10_000_000))
	mustStatus(t, w, http.StatusCreated)
	list := decodeBody[[]store.FeeRate](t, e.do(admin, "GET", "/api/fee-rates", nil))
	var order []string
	for _, r := range list {
		order = append(order, r.FeeTypeID[len(r.FeeTypeID)-1:]+r.ValidFrom[:4])
	}
	if strings.Join(order, " ") != "a2027 a2028 a2029 b2027" {
		t.Fatalf("order %v", order)
	}
}

func TestReductions(t *testing.T) {
	e := newEnv(t)
	admin := e.signIn("sub-admin", allRights...)
	for name, body := range map[string]map[string]any{
		"no name":       {"name": "", "kind": "PERCENT", "value": 10},
		"long name":     {"name": strings.Repeat("ß", 65), "kind": "PERCENT", "value": 10},
		"percent 0":     {"name": "x", "kind": "PERCENT", "value": 0},
		"percent 101":   {"name": "x", "kind": "PERCENT", "value": 101},
		"fixed 0":       {"name": "x", "kind": "FIXED", "value": 0},
		"fixed too big": {"name": "x", "kind": "FIXED", "value": 10_000_001},
		"kind":          {"name": "x", "kind": "HALF", "value": 1},
		"no value":      {"name": "x", "kind": "FIXED"},
	} {
		if w := e.do(admin, "POST", "/api/reductions", body); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, w.Code, w.Body.String())
		}
	}
	r := create(e, admin, "/api/reductions", map[string]any{"name": strings.Repeat("ß", 64), "kind": "FIXED", "value": 10_000_000})
	m := create(e, admin, "/api/member-reductions", map[string]any{"member": anna, "reduction_id": r["id"], "valid_from": "2027-01-01"})
	wantError(t, e.do(admin, "DELETE", "/api/reductions/"+r["id"].(string), nil), http.StatusConflict, "in_use")
	mustStatus(t, e.do(admin, "DELETE", "/api/member-reductions/"+m["id"].(string), nil), http.StatusNoContent)
	mustStatus(t, e.do(admin, "DELETE", "/api/reductions/"+r["id"].(string), nil), http.StatusNoContent)
}

func TestMemberReductions(t *testing.T) {
	e := newEnv(t)
	admin := e.signIn("sub-admin", allRights...)
	proof := create(e, admin, "/api/reductions", map[string]any{"name": "Schüler", "kind": "PERCENT", "value": 50, "needs_proof": true})
	plain := create(e, admin, "/api/reductions", map[string]any{"name": "Ehrenamt", "kind": "FIXED", "value": 1000})
	mr := func(member string, red map[string]any, from string, extra map[string]any) map[string]any {
		b := map[string]any{"member": member, "reduction_id": red["id"], "valid_from": from}
		for k, v := range extra {
			b[k] = v
		}
		return b
	}
	wantError(t, e.do(admin, "POST", "/api/member-reductions", mr(stranger, plain, "2027-01-01", nil)), http.StatusUnprocessableEntity, "unknown_member")
	wantError(t, e.do(admin, "POST", "/api/member-reductions", mr(anna, plain, "2027-01-01", map[string]any{"valid_to": "2026-12-31"})), http.StatusBadRequest, "invalid")
	wantError(t, e.do(admin, "POST", "/api/member-reductions", mr("not a pseudonym!", plain, "2027-01-01", nil)), http.StatusBadRequest, "invalid")
	wantError(t, e.do(admin, "POST", "/api/member-reductions", mr(anna, map[string]any{"id": "none"}, "2027-01-01", nil)), http.StatusUnprocessableEntity, "unknown_reduction")
	// proof_checked_on only with needs_proof.
	wantError(t, e.do(admin, "POST", "/api/member-reductions", mr(anna, plain, "2027-01-01", map[string]any{"proof_checked_on": "2026-12-01"})), http.StatusBadRequest, "invalid")
	first := create(e, admin, "/api/member-reductions", mr(anna, proof, "2027-01-01", map[string]any{"valid_to": "2027-12-31", "proof_checked_on": "2026-12-01"}))
	wantError(t, e.do(admin, "POST", "/api/member-reductions", mr(anna, plain, "2027-06-01", nil)), http.StatusConflict, "overlap")
	create(e, admin, "/api/member-reductions", mr(anna, plain, "2028-01-01", nil))
	create(e, admin, "/api/member-reductions", mr(ben, plain, "2027-06-01", nil))
	// Moving the first into the second is an overlap, too.
	wantError(t, e.do(admin, "PUT", "/api/member-reductions/"+first["id"].(string), mr(anna, proof, "2027-01-01", nil)), http.StatusConflict, "overlap")
	list := decodeBody[[]store.MemberReduction](t, e.do(admin, "GET", "/api/member-reductions?member="+anna, nil))
	if len(list) != 2 || list[0].ValidFrom != "2027-01-01" || list[1].ValidFrom != "2028-01-01" {
		t.Fatalf("%+v", list)
	}
	if all := decodeBody[[]store.MemberReduction](t, e.do(admin, "GET", "/api/member-reductions", nil)); len(all) != 3 {
		t.Fatalf("all %+v", all)
	}
	wantError(t, e.do(admin, "GET", "/api/member-reductions?member=a&member=b", nil), http.StatusBadRequest, "invalid")
}

func TestPayers(t *testing.T) {
	e := newEnv(t)
	admin := e.signIn("sub-kasse", allRights...)
	w := e.do(admin, "PUT", "/api/payers/"+anna, map[string]any{"method": "DEBIT"})
	mustStatus(t, w, http.StatusOK)
	if p := decodeBody[store.Payer](t, w); p.PayerMember != nil || p.UpdatedBySub == nil || *p.UpdatedBySub != "sub-kasse" {
		t.Fatalf("%+v", p)
	}
	mustStatus(t, e.do(admin, "PUT", "/api/payers/"+ben, map[string]any{"method": "DEBIT", "payer_member": anna}), http.StatusOK)
	wantError(t, e.do(admin, "PUT", "/api/payers/"+cleo, map[string]any{"method": "DEBIT", "payer_member": cleo}), http.StatusBadRequest, "invalid")
	wantError(t, e.do(admin, "PUT", "/api/payers/"+cleo, map[string]any{"method": "CASH"}), http.StatusBadRequest, "invalid")
	wantError(t, e.do(admin, "PUT", "/api/payers/"+cleo, map[string]any{"payer_member": anna}), http.StatusBadRequest, "invalid")
	wantError(t, e.do(admin, "PUT", "/api/payers/"+stranger, map[string]any{"method": "DEBIT"}), http.StatusUnprocessableEntity, "unknown_member")
	wantError(t, e.do(admin, "PUT", "/api/payers/"+cleo, map[string]any{"method": "DEBIT", "payer_member": stranger}), http.StatusUnprocessableEntity, "unknown_member")
	// The payer has a payer, or the member pays for others.
	wantError(t, e.do(admin, "PUT", "/api/payers/"+cleo, map[string]any{"method": "DEBIT", "payer_member": ben}), http.StatusConflict, "payer_chain")
	wantError(t, e.do(admin, "PUT", "/api/payers/"+anna, map[string]any{"method": "DEBIT", "payer_member": dora}), http.StatusConflict, "payer_chain")
	other := e.signIn("sub-other", RightRead, RightManage)
	mustStatus(t, e.do(other, "PUT", "/api/payers/"+cleo, map[string]any{"method": "TRANSFER", "payer_member": nil}), http.StatusOK)
	list := decodeBody[[]store.Payer](t, e.do(admin, "GET", "/api/payers", nil))
	if len(list) != 3 || *list[2].UpdatedBySub != "sub-other" || list[2].Member != cleo {
		t.Fatalf("%+v", list)
	}
	if one := decodeBody[[]store.Payer](t, e.do(admin, "GET", "/api/payers?member="+ben, nil)); len(one) != 1 || *one[0].PayerMember != anna {
		t.Fatalf("%+v", one)
	}
	wantError(t, e.do(admin, "DELETE", "/api/payers/"+dora, nil), http.StatusNotFound, "not_found")
}

// TestCoreUnavailable: writes that check against the back channel answer
// 503 and write nothing; reading and other writes go on.
func TestCoreUnavailable(t *testing.T) {
	for _, status := range []int{http.StatusInternalServerError, http.StatusBadGateway, 0} {
		e := newEnv(t)
		admin := e.signIn("sub-admin", allRights...)
		red := create(e, admin, "/api/reductions", map[string]any{"name": "x", "kind": "FIXED", "value": 1})
		if status == 0 {
			e.core.Server.Close()
		} else {
			e.core.SetStatus(status)
		}
		for _, req := range []struct {
			method, target string
			body           any
		}{
			{"POST", "/api/fee-rates", feeRate(feeA, "2027-01-01", 100)},
			{"POST", "/api/member-reductions", map[string]any{"member": anna, "reduction_id": red["id"], "valid_from": "2027-01-01"}},
			{"PUT", "/api/payers/" + anna, map[string]any{"method": "DEBIT"}},
		} {
			wantError(t, e.do(admin, req.method, req.target, req.body), http.StatusServiceUnavailable, "core_unavailable")
		}
		for _, target := range []string{"/api/fee-rates", "/api/member-reductions", "/api/payers"} {
			w := e.do(admin, "GET", target, nil)
			if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != "[]" {
				t.Fatalf("%d: GET %s: %d %s", status, target, w.Code, w.Body.String())
			}
		}
		mustStatus(t, e.do(admin, "GET", "/api/settings", nil), http.StatusOK)
		create(e, admin, "/api/reductions", map[string]any{"name": "y", "kind": "FIXED", "value": 1})
	}
}

func TestNotConfigured(t *testing.T) {
	h := New(Config{ModuleID: moduleID})
	for _, target := range []string{"/login", "/api/settings"} {
		w := (&env{t: t, handler: h}).serve(httptest.NewRequest("GET", target, nil))
		wantError(t, w, http.StatusServiceUnavailable, "not_configured")
	}
}
