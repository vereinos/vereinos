package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/modules/spenden/internal/coredir"
	"vereinos.org/vereinos/modules/spenden/internal/printout"
	"vereinos.org/vereinos/modules/spenden/internal/store"
)

// The accounts of the fake core: member i of the register has the
// subject sub-member-<i> (readyClub: memberA, memberB, memberC).
const (
	subA = "sub-member-0"
	subB = "sub-member-1"
	subC = "sub-member-2"
)

// mine is the data of TestMine and its neighbours: memberA with a valid
// receipt, a plain donation, a cancelled one and a revoked receipt that
// was replaced; memberB with one receipt; memberC in the register without
// donor.
type mine struct {
	kasse                       *http.Cookie
	validA, revokedA, replaceA  string
	receiptB                    string
	donationA, plainA, cancelA  string
	cancellation, receiptedLate string
}

func (e *env) mine() mine {
	e.t.Helper()
	m := mine{kasse: e.readyClub()}
	a := e.donor(m.kasse, map[string]any{"member": memberA}).ID
	b := e.donor(m.kasse, map[string]any{"member": memberB}).ID
	m.donationA = e.give(m.kasse, a, true, "2026-03-01", 12000, "TRANSFER")
	m.validA = e.issueManual(m.kasse, m.donationA, nil)
	m.plainA = e.give(m.kasse, a, true, "2026-05-01", 2500, "TRANSFER")
	m.cancelA = e.give(m.kasse, a, true, "2026-06-01", 4200, "TRANSFER")
	w := e.do(m.kasse, "POST", "/api/donations/"+m.cancelA+"/cancel", map[string]any{"reason": "ENTRY_ERROR"})
	mustStatus(e.t, w, http.StatusCreated)
	m.cancellation = decodeBody[store.Donation](e.t, w).ID
	m.receiptedLate = e.give(m.kasse, a, true, "2026-07-01", 3000, "TRANSFER")
	m.revokedA = e.issueManual(m.kasse, m.receiptedLate, nil)
	mustStatus(e.t, e.do(m.kasse, "POST", "/api/receipts/"+m.revokedA+"/revoke", map[string]any{"reason": "Betrag falsch", "confirm": true}), http.StatusOK)
	m.replaceA = e.issueManual(m.kasse, m.receiptedLate, map[string]any{"replaces_id": m.revokedA})
	m.receiptB = e.issueManual(m.kasse, e.give(m.kasse, b, true, "2026-04-01", 9900, "TRANSFER"), nil)
	return m
}

type myBody struct {
	Donations []map[string]any `json:"donations"`
	Receipts  []map[string]any `json:"receipts"`
}

func (e *env) copyOf(cookie *http.Cookie, id string) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.do(cookie, "POST", "/api/my/receipts/"+id+"/copy", map[string]any{})
}

// TestMineRoutes: GET /api/me, GET /api/my and the copy for every kind
// of session; the core down without a cache is 503, and a session with a
// right keeps its /api/me (S5-i AK 1–4, AK 8).
func TestMineRoutes(t *testing.T) {
	e := newEnv(t, "2026-12-10")
	m := e.mine()
	type want struct {
		me     int
		self   bool
		rights []string
		my     int
		lists  int
		copy   int
	}
	for _, tc := range []struct {
		name   string
		cookie func() *http.Cookie
		want   want
	}{
		{"without session", func() *http.Cookie { return nil }, want{me: 401, my: 401, copy: 401}},
		{"member without donor", func() *http.Cookie { return e.signIn(subC) }, want{me: 200, rights: []string{}, my: 200, copy: 404}},
		{"account without member", func() *http.Cookie { return e.signIn("sub-unknown") }, want{me: 200, rights: []string{}, my: 200, copy: 404}},
		{"member with donor", func() *http.Cookie { return e.signIn(subA) }, want{me: 200, self: true, rights: []string{}, my: 200, lists: 6, copy: 200}},
		{"other member", func() *http.Cookie { return e.signIn(subB) }, want{me: 200, self: true, rights: []string{}, my: 200, lists: 2, copy: 404}},
		{"spenden.lesen", func() *http.Cookie { return e.signIn("sub-reader", RightRead) }, want{me: 200, rights: []string{RightRead}, my: 200, copy: 404}},
		{"spenden.lesen and member", func() *http.Cookie { return e.signIn(subA, RightRead) }, want{me: 200, self: true, rights: []string{RightRead}, my: 200, lists: 6, copy: 200}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := tc.cookie()
			w := e.do(c, "GET", "/api/me", nil)
			mustStatus(t, w, tc.want.me)
			if tc.want.me == 200 {
				got := decodeBody[map[string]any](t, w)
				rights, _ := got["rights"].([]any)
				if len(got) != 4 || got["self"] != tc.want.self || len(rights) != len(tc.want.rights) || got["today"] != "2026-12-10" {
					t.Fatalf("me %v", got)
				}
			}
			w = e.do(c, "GET", "/api/my", nil)
			mustStatus(t, w, tc.want.my)
			if tc.want.my == 200 {
				got := decodeBody[myBody](t, w)
				if got.Donations == nil || got.Receipts == nil || len(got.Donations)+len(got.Receipts) != tc.want.lists {
					t.Fatalf("my %s", w.Body.String())
				}
			}
			mustStatus(t, e.copyOf(c, m.validA), tc.want.copy)
		})
	}

	// The core down and nothing cached.
	down := newEnv(t, "2026-12-10")
	down.core.SetRegisterStatus(http.StatusInternalServerError)
	member := down.signIn(subA)
	wantError(t, down.do(member, "GET", "/api/me", nil), http.StatusServiceUnavailable, "core_unavailable")
	wantError(t, down.do(member, "GET", "/api/my", nil), http.StatusServiceUnavailable, "core_unavailable")
	wantError(t, down.copyOf(member, m.validA), http.StatusServiceUnavailable, "core_unavailable")
	w := down.do(down.signIn("sub-reader", RightRead), "GET", "/api/me", nil)
	mustStatus(t, w, http.StatusOK)
	if got := decodeBody[map[string]any](t, w); got["self"] != false || len(got) != 4 {
		t.Fatalf("me of a reader with the core down: %v", got)
	}
	// Without sign-in configured for the register.
	down.withDirectory(nil)
	wantError(t, down.do(member, "GET", "/api/my", nil), http.StatusServiceUnavailable, "core_unavailable")
}

// TestMineOtherRoutes: a member without a right of the module gets 403
// on every other route (S5-i AK 1).
func TestMineOtherRoutes(t *testing.T) {
	e := newEnv(t, "2026-12-10")
	m := e.mine()
	member := e.signIn(subA)
	id := regexp.MustCompile(`\{[a-z_]+\}`)
	var sessionOnly []string
	for _, rt := range (&server{}).routes() {
		if rt.right == "" {
			sessionOnly = append(sessionOnly, rt.pattern)
		}
	}
	// A typo or an empty constant must not make a route "session only".
	if want := []string{"GET /api/me", "GET /api/my", "POST /api/my/receipts/{id}/copy"}; !slices.Equal(sessionOnly, want) {
		t.Fatalf("routes without a right %q, want %q", sessionOnly, want)
	}
	for _, rt := range (&server{}).routes() {
		method, path, _ := strings.Cut(rt.pattern, " ")
		target := id.ReplaceAllString(path, m.validA)
		var body any
		if method == "POST" || method == "PUT" {
			body = map[string]any{}
		}
		w := e.do(member, method, target, body)
		if rt.right == "" {
			if w.Code == http.StatusForbidden {
				t.Errorf("%s: 403 for a member", rt.pattern)
			}
			continue
		}
		if w.Code != http.StatusForbidden {
			t.Errorf("%s: %d, want 403", rt.pattern, w.Code)
		}
	}
}

// amountInIDs lets every 16 random bytes end in 0x9900, so every random
// UUID holds the digits of memberB's amount.
type amountInIDs struct{ io.Reader }

func (r amountInIDs) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if n == 16 {
		p[14], p[15] = 0x99, 0x00
	}
	return n, err
}

// TestMyLists: exactly the donations and receipts of memberA, newest
// first, without cancellations, with what covers them; nothing of
// memberB, no pseudonym, donor or address (S5-i AK 2). Also when the
// digits of memberB's amount happen to stand in the ids.
func TestMyLists(t *testing.T) {
	t.Run("random ids", testMyLists)
	t.Run("ids with the amount", func(t *testing.T) {
		orig := rand.Reader
		rand.Reader = amountInIDs{orig}
		t.Cleanup(func() { rand.Reader = orig })
		if id := store.NewUUID(); !strings.HasSuffix(id, "9900") {
			t.Fatalf("id %s without the amount", id)
		}
		testMyLists(t)
	})
}

func testMyLists(t *testing.T) {
	e := newEnv(t, "2026-12-10")
	m := e.mine()
	w := e.do(e.signIn(subA), "GET", "/api/my", nil)
	mustStatus(t, w, http.StatusOK)
	got := decodeBody[myBody](t, w)
	var donations []string
	for _, d := range got.Donations {
		donations = append(donations, d["id"].(string))
	}
	if strings.Join(donations, ",") != strings.Join([]string{m.receiptedLate, m.plainA, m.donationA}, ",") {
		t.Fatalf("donations %s", w.Body.String())
	}
	first := got.Donations[0]
	if len(first) != 7 || first["description"] != nil || first["received_on"] != "2026-07-01" || first["kind"] != "MONEY" || first["amount_cents"] != float64(3000) ||
		first["earmark"] != nil {
		t.Fatalf("donation %v", first)
	}
	if cov := first["covered"].(map[string]any); cov["kind"] != "receipt" || cov["number"] != "2026-0003" || len(cov) != 2 {
		t.Fatalf("covered %v", cov)
	}
	if got.Donations[1]["covered"] != nil {
		t.Fatalf("plain %v", got.Donations[1])
	}
	var receipts []string
	for _, r := range got.Receipts {
		receipts = append(receipts, r["number"].(string)+" "+r["state"].(string))
	}
	if strings.Join(receipts, ",") != "2026-0003 ISSUED,2026-0002 REVOKED,2026-0001 ISSUED" {
		t.Fatalf("receipts %s", w.Body.String())
	}
	if r := got.Receipts[1]; len(r) != 7 || r["replaced_by_number"] != "2026-0003" || r["id"] != m.revokedA || r["total_cents"] != float64(3000) ||
		r["kind"] != "SINGLE_MONEY" || r["issued_on"] != "2026-12-10" {
		t.Fatalf("revoked %v", r)
	}
	if got.Receipts[0]["replaced_by_number"] != nil {
		t.Fatalf("%v", got.Receipts[0])
	}
	var amounts, totals []any
	for _, d := range got.Donations {
		amounts = append(amounts, d["amount_cents"])
	}
	for _, r := range got.Receipts {
		totals = append(totals, r["total_cents"])
	}
	if !slices.Equal(amounts, []any{3000.0, 2500.0, 12000.0}) || !slices.Equal(totals, []any{3000.0, 3000.0, 12000.0}) {
		t.Errorf("amounts %v, totals %v: %s", amounts, totals, w.Body.String())
	}
	// The rest of the answer without memberA's own ids: they are random and
	// may hold any digits.
	body := strings.NewReplacer(m.receiptedLate, "", m.plainA, "", m.donationA, "", m.replaceA, "", m.revokedA, "", m.validA, "").Replace(w.Body.String())
	for _, absent := range []string{m.receiptB, m.cancelA, m.cancellation, "2026-0004", "9900", memberA, memberB, "donor", "Lindenallee", "sha256",
		"Nachname"} {
		if strings.Contains(body, absent) {
			t.Errorf("my holds %q: %s", absent, w.Body.String())
		}
	}
	w = e.do(e.signIn(subB), "GET", "/api/my", nil)
	if body := w.Body.String(); !strings.Contains(body, "2026-0004") || strings.Contains(body, "2026-0001") || strings.Contains(body, m.plainA) {
		t.Fatalf("memberB %s", body)
	}
}

// TestMyCopy: the copy is the stored page with the footer of a copy; a
// receipt of someone else, an unknown and a revoked one answer the same
// 404. A copy writes RECEIPT_SELF_VIEWED once and is no print: the next
// print by the treasurer is still the original (S5-i AK 4–6, AK 9).
func TestMyCopy(t *testing.T) {
	e := newEnv(t, "2026-12-10")
	m := e.mine()
	member := e.signIn(subA)
	var bodies []string
	for _, id := range []string{m.receiptB, store.NewUUID(), m.revokedA, "x"} {
		w := e.copyOf(member, id)
		wantError(t, w, http.StatusNotFound, "not_found")
		bodies = append(bodies, w.Body.String())
	}
	for _, b := range bodies[1:] {
		if b != bodies[0] {
			t.Fatalf("404 bodies differ: %q", bodies)
		}
	}
	wantError(t, e.doOrigin(member, "https://evil.example", "POST", "/api/my/receipts/"+m.validA+"/copy", map[string]any{}), http.StatusForbidden, "forbidden")
	wantError(t, e.doOrigin(member, "", "POST", "/api/my/receipts/"+m.validA+"/copy", map[string]any{}), http.StatusForbidden, "forbidden")
	wantError(t, e.copyOf(member, m.validA+"?x"), http.StatusNotFound, "not_found")
	wantError(t, e.do(member, "POST", "/api/my/receipts/"+m.validA+"/copy", map[string]any{"original": true}), http.StatusBadRequest, "invalid")

	w := e.copyOf(member, m.validA)
	mustStatus(t, w, http.StatusOK)
	h := w.Header()
	if h.Get("Content-Security-Policy") != printout.CSP || h.Get("Cache-Control") != "no-store" || h.Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("headers %v", h)
	}
	body := w.Body.String()
	sum := sha256.Sum256([]byte(footerless(t, body)))
	if hex.EncodeToString(sum[:]) != e.query(`SELECT html_sha256 FROM receipts WHERE id = ?`, m.validA) {
		t.Fatal("the page differs from the stored copy")
	}
	if !strings.Contains(body, "<footer><p>Abschrift für deine Unterlagen – keine Zuwendungsbestätigung · Nr. 2026-0001 · Prüfwert ") ||
		strings.Contains(body, "Zweitschrift") || strings.Contains(body, "Vorschau") {
		t.Fatalf("footer %s", body[strings.Index(body, "<footer>"):])
	}
	// Issued with its page, so printed once.
	if e.query(`SELECT count(*) FROM audit WHERE action = 'RECEIPT_SELF_VIEWED' AND object_id = ? AND sub = ? AND detail IS NULL`, m.validA, subA) != int64(1) ||
		e.query(`SELECT count(*) FROM receipt_prints WHERE receipt_id = ?`, m.validA) != int64(1) {
		t.Fatal("audit or prints")
	}
	// A receipt of a run is not printed yet: after a copy the first print
	// is still the original.
	donorA := e.donor(m.kasse, map[string]any{"member": memberA}).ID
	mustStatus(t, e.do(m.kasse, "POST", "/api/receipts/runs", map[string]any{"year": 2026, "confirm": true, "liability_ack": true,
		"manual": map[string]any{donorA: manualAddress}}), http.StatusOK)
	run := e.query(`SELECT id FROM receipts WHERE number = '2026-0005'`).(string)
	mustStatus(t, e.copyOf(member, run), http.StatusOK)
	if e.query(`SELECT count(*) FROM receipt_prints WHERE receipt_id = ?`, run) != int64(0) {
		t.Fatal("a copy counted as print")
	}
	w = e.do(m.kasse, "POST", "/api/receipts/print", map[string]any{"ids": []string{run}, "confirm": true})
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), "<footer><p>Nr. 2026-0005 · Prüfwert ") || strings.Contains(w.Body.String(), "Zweitschrift") {
		t.Fatal("the print after a copy is no original")
	}
	if w := e.do(member, "GET", "/api/my", nil); w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("my is cached")
	}
	logs := e.logs.String()
	if !strings.Contains(logs, `"route":"/api/my/receipts/{id}/copy"`) || !strings.Contains(logs, `"route":"/api/my"`) {
		t.Fatalf("log lacks the routes:\n%s", logs)
	}
	for _, secret := range []string{subA, subB, memberA, m.validA, m.receiptB, "12000", "120,00", "2026-0001"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q", secret)
		}
	}
	if e.query(`SELECT count(*) FROM audit WHERE action = 'RECEIPT_SELF_VIEWED'`) != int64(2) {
		t.Fatal("refused copies wrote the audit")
	}
}

// TestMyCopyKey: without a usable data key the copy answers like the
// print, GET /api/my still works (S5-i AK 7).
func TestMyCopyKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spenden.db")
	first := newEnvAt(t, path, "2026-12-10", store.Options{Key: dataKey(t, 1)})
	m := first.mine()
	first.store.Close()
	for _, tc := range []struct {
		opts   store.Options
		status int
		code   string
	}{
		{store.Options{}, http.StatusServiceUnavailable, "key_unavailable"},
		{store.Options{Key: dataKey(t, 2)}, http.StatusConflict, "key_changed"},
	} {
		e := newEnvAt(t, path, "2026-12-10", tc.opts)
		e.core.SetMembers(1000, memberA, memberB, memberC)
		member := e.signIn(subA)
		wantError(t, e.copyOf(member, m.validA), tc.status, tc.code)
		wantError(t, e.do(e.signIn(subA, RightRead, RightConfirm), "POST", "/api/receipts/print", map[string]any{"ids": []string{m.validA}, "confirm": true}),
			tc.status, tc.code)
		w := e.do(member, "GET", "/api/my", nil)
		mustStatus(t, w, http.StatusOK)
		if got := decodeBody[myBody](t, w); len(got.Receipts) != 3 {
			t.Fatalf("my without key %s", w.Body.String())
		}
		if e.query(`SELECT count(*) FROM audit WHERE action = 'RECEIPT_SELF_VIEWED'`) != int64(0) {
			t.Fatal("audit without a copy")
		}
		e.store.Close()
	}
}

// TestMineStale: own data only with a fresh register. Once it is older
// than FreshFor and the core is down, /api/my and the copy answer 503,
// while GET /api/members still answers from the cache up to StaleFor
// (S5-i AK 8 as changed by S5-ii AK 8).
func TestMineStale(t *testing.T) {
	e := newEnv(t, "2026-12-10")
	m := e.mine()
	now := time.Now()
	e.withDirectory(coredir.New(coredir.Config{CoreURL: e.core.URL(), ClientID: moduleID, ClientSecret: secret,
		Client: &http.Client{Timeout: 5 * time.Second}, Now: func() time.Time { return now }}))
	member := e.signIn(subA)
	kasse := e.signIn("sub-kasse", allRights...)
	mustStatus(t, e.do(member, "GET", "/api/my", nil), http.StatusOK)
	e.core.SetRegisterStatus(http.StatusServiceUnavailable)
	now = now.Add(coredir.FreshFor - time.Second)
	w := e.do(member, "GET", "/api/my", nil)
	mustStatus(t, w, http.StatusOK)
	if got := decodeBody[myBody](t, w); len(got.Receipts) != 3 {
		t.Fatalf("fresh %s", w.Body.String())
	}
	now = now.Add(time.Second)
	wantError(t, e.do(member, "GET", "/api/my", nil), http.StatusServiceUnavailable, "core_unavailable")
	wantError(t, e.copyOf(member, m.validA), http.StatusServiceUnavailable, "core_unavailable")
	if n := e.query(`SELECT count(*) FROM audit WHERE action = 'RECEIPT_SELF_VIEWED'`); n != int64(0) {
		t.Fatalf("copy given out: %v", n)
	}
	mustStatus(t, e.do(kasse, "GET", "/api/members", nil), http.StatusOK)
	now = now.Add(coredir.StaleFor)
	wantError(t, e.do(kasse, "GET", "/api/members", nil), http.StatusServiceUnavailable, "core_unavailable")
	e.core.SetRegisterStatus(0)
	// Within FailRetryAfter of the failed fetch the core is not asked.
	wantError(t, e.do(member, "GET", "/api/my", nil), http.StatusServiceUnavailable, "core_unavailable")
	now = now.Add(coredir.FailRetryAfter)
	mustStatus(t, e.do(member, "GET", "/api/my", nil), http.StatusOK)
}

// TestMineErased: a member erased by the core sees nothing, even while
// the donor is kept blocked.
func TestMineErased(t *testing.T) {
	e := newEnv(t, "2026-12-10")
	m := e.mine()
	member := e.signIn(subA)
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject="+memberA+"&subject_kind=member"), http.StatusOK)
	e.core.SetMembers(1000, memberA, memberB, memberC)
	w := e.do(member, "GET", "/api/my", nil)
	mustStatus(t, w, http.StatusOK)
	if got := decodeBody[myBody](t, w); len(got.Donations)+len(got.Receipts) != 0 {
		t.Fatalf("blocked donor shown: %s", w.Body.String())
	}
	wantError(t, e.copyOf(member, m.validA), http.StatusNotFound, "not_found")
	if got := decodeBody[map[string]any](t, e.do(member, "GET", "/api/me", nil)); got["self"] != false {
		t.Fatalf("me %v", got)
	}
}

// TestMyInKind: a gift in kind shows its description to its own member
// only, without the details of the valuation; the copy of its receipt
// works like one of money; without the data key the list stays, without
// the description.
func TestMyInKind(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spenden.db")
	e := newEnvAt(t, path, "2026-12-10", store.Options{Key: dataKey(t, 1)})
	kasse := e.readyClub()
	a := e.donor(kasse, map[string]any{"member": memberA}).ID
	b := e.donor(kasse, map[string]any{"member": memberB}).ID
	g := e.giveInKind(kasse, inKindBody(a))
	other := e.giveInKind(kasse, merge(inKindBody(b), map[string]any{"in_kind": merge(inKindDetails(), map[string]any{"description": "Rasenmäher Nachbar"})}))
	w := e.do(kasse, "POST", "/api/receipts", inKindIssue(g.ID))
	mustStatus(t, w, http.StatusCreated)
	receipt := w.Header().Get("X-Receipt-Id")
	member := e.signIn(subA)

	w = e.do(member, "GET", "/api/my", nil)
	mustStatus(t, w, http.StatusOK)
	got := decodeBody[myBody](t, w)
	if len(got.Donations) != 1 || got.Donations[0]["kind"] != "IN_KIND" || got.Donations[0]["description"] != "Pflegebett Marke Sonnenschein" ||
		got.Donations[0]["amount_cents"] != float64(432100) {
		t.Fatalf("donations %s", w.Body.String())
	}
	if cov, _ := got.Donations[0]["covered"].(map[string]any); cov["number"] != "2026-0001" {
		t.Fatalf("covered %v", got.Donations[0])
	}
	if len(got.Receipts) != 1 || got.Receipts[0]["kind"] != "SINGLE_IN_KIND" || got.Receipts[0]["state"] != "ISSUED" {
		t.Fatalf("receipts %s", w.Body.String())
	}
	for _, absent := range []string{"Rasenmäher", other.ID, "3 Jahre", "gut, gebraucht", "Quellenstraße", "200000", "INVOICE"} {
		if strings.Contains(w.Body.String(), absent) {
			t.Errorf("my holds %q", absent)
		}
	}
	if body := e.do(e.signIn(subB), "GET", "/api/my", nil).Body.String(); strings.Contains(body, "Pflegebett") || !strings.Contains(body, "Rasenmäher Nachbar") {
		t.Fatalf("memberB %s", body)
	}

	w = e.copyOf(member, receipt)
	mustStatus(t, w, http.StatusOK)
	page := w.Body.String()
	if !strings.Contains(page, "Bestätigung über Sachzuwendungen") || !strings.Contains(page, "Pflegebett Marke Sonnenschein") ||
		!strings.Contains(page, "<footer><p>Abschrift für deine Unterlagen – keine Zuwendungsbestätigung · Nr. 2026-0001 · Prüfwert ") ||
		strings.Contains(page, "Zweitschrift") {
		t.Fatalf("copy %s", page)
	}
	if e.query(`SELECT count(*) FROM audit WHERE action = 'RECEIPT_SELF_VIEWED' AND object_id = ?`, receipt) != int64(1) {
		t.Fatal("audit")
	}
	wantError(t, e.copyOf(e.signIn(subB), receipt), http.StatusNotFound, "not_found")
	e.store.Close()

	without := newEnvAt(t, path, "2026-12-10", store.Options{})
	without.core.SetMembers(1000, memberA, memberB, memberC)
	w = without.do(without.signIn(subA), "GET", "/api/my", nil)
	mustStatus(t, w, http.StatusOK)
	if got := decodeBody[myBody](t, w); len(got.Donations) != 1 || got.Donations[0]["kind"] != "IN_KIND" || got.Donations[0]["description"] != nil {
		t.Fatalf("my without key %s", w.Body.String())
	}
}
