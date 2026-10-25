package inbox

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"codeberg.org/oerm/vereinos/core/internal/pace"
	"codeberg.org/oerm/vereinos/core/internal/pace/pacetest"
)

// Acceptance 1: the ways per member, and who may deliver at all.
func TestModuleDeliverWays(t *testing.T) {
	e := newEnv(t)
	digital, digitalAcc := e.person(true)
	noConsent, _ := e.person(false)
	noAccount := e.member("")
	locked, lockedAcc := e.person(true)
	e.lock(lockedAcc)
	left, _ := e.person(true)
	e.exec(`UPDATE members SET left_on = '2026-06-30' WHERE id = ?`, left)
	leaving, _ := e.person(true)
	e.exec(`UPDATE members SET left_on = '2026-12-31' WHERE id = ?`, leaving)
	_ = e.account("") // an account without member gets nothing

	r := do(t, e.moduleHandler(), uploadReq(t, meta(nil), pdf("Einladung"), moduleAuth))
	if r.status != http.StatusAccepted || len(r.body) != 1 || len(r.str("id")) != 36 || r.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("deliver: %d %s %v", r.status, r.raw, r.header)
	}
	doc := r.str("id")
	want := map[string][2]string{
		digital: {WayDigital, ""}, noConsent: {WayPrint, ReasonNoConsent}, noAccount: {WayPrint, ReasonNoAccount},
		locked: {WayPrint, ReasonNoAccount}, leaving: {WayDigital, ""},
	}
	rows, err := e.st.DB().Query(`SELECT member_id, way, reason FROM inbox_deliveries WHERE document_id = ?`, doc)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][2]string{}
	for rows.Next() {
		var m, way, reason string
		if err := rows.Scan(&m, &way, &reason); err != nil {
			t.Fatal(err)
		}
		got[m] = [2]string{way, reason}
	}
	rows.Close()
	if len(got) != len(want) {
		t.Fatalf("deliveries = %v, want %v", got, want)
	}
	for m, w := range want {
		if got[m] != w {
			t.Errorf("member %s: %v, want %v", m, got[m], w)
		}
	}
	// Print deliveries are on the print list at once; digital ones wait
	// for their hint in the outbox.
	if n := e.count(`SELECT count(*) FROM inbox_outbox`); n != 2 {
		t.Fatalf("outbox rows = %d, want 2", n)
	}
	if n := e.count(`SELECT count(*) FROM inbox_events WHERE event = 'print_listed'`); n != 3 {
		t.Fatalf("print_listed events = %d, want 3", n)
	}
	if n := e.count(`SELECT count(*) FROM inbox_deliveries WHERE print_listed_at IS NOT NULL`); n != 3 {
		t.Fatalf("listed deliveries = %d", n)
	}
	if files := e.files(); len(files) != 1 || !finalName.MatchString(files[0]) {
		t.Fatalf("files = %v", files)
	}
	// The log has counts and the module, never IDs of members.
	if logs := e.logs.String(); !strings.Contains(logs, "digital=2 print=3") || strings.Contains(logs, digital) || strings.Contains(logs, "Einladung") {
		t.Fatalf("logs: %s", logs)
	}
	// The member sees it, with the counter.
	if n, err := e.s.UnopenedCount(t.Context(), digitalAcc); err != nil || n != 1 {
		t.Fatalf("unopened = %d, %v", n, err)
	}

	// Without the permission 403, with a wrong secret 401, nothing new.
	r = do(t, e.moduleHandler(), uploadReq(t, meta(map[string]any{"key": "other"}), pdf("x"), basic("still", "secret-still")))
	if r.status != http.StatusForbidden || r.str("error") != "forbidden" {
		t.Fatalf("without permission: %d %s", r.status, r.raw)
	}
	for _, auth := range []func(*http.Request){basic("verwaltung", "falsch"), basic("unbekannt", "secret-unbekannt"), nil} {
		r = do(t, e.moduleHandler(), uploadReq(t, meta(map[string]any{"key": "other"}), pdf("x"), auth))
		if r.status != http.StatusUnauthorized || r.header.Get("WWW-Authenticate") == "" {
			t.Fatalf("wrong secret: %d %s", r.status, r.raw)
		}
	}
	if n := e.count(`SELECT count(*) FROM inbox_documents`); n != 1 {
		t.Fatalf("documents = %d", n)
	}
}

// A subject names one account: its member gets the document. An unknown
// subject gets the same answer and reaches nobody.
func TestModuleDeliverSubject(t *testing.T) {
	e := newEnv(t)
	member, account := e.person(true)
	other, _ := e.person(true)
	doc := e.deliver(map[string]any{"to": map[string]any{"subject": subject("verwaltung", account)}, "key": "k1"}, pdf("Bescheid"))
	if n := e.count(`SELECT count(*) FROM inbox_deliveries WHERE document_id = ?`, doc); n != 1 {
		t.Fatalf("deliveries = %d", n)
	}
	e.deliveryOf(doc, member)
	if n := e.count(`SELECT count(*) FROM inbox_deliveries WHERE member_id = ?`, other); n != 0 {
		t.Fatalf("other member got %d", n)
	}
	// A subject of another module names nobody here.
	nobody := e.deliver(map[string]any{"to": map[string]any{"subject": subject("still", account)}, "key": "k2"}, pdf("Bescheid 2"))
	if n := e.count(`SELECT count(*) FROM inbox_deliveries WHERE document_id = ?`, nobody); n != 0 {
		t.Fatalf("deliveries for unknown subject = %d", n)
	}
}

func TestModuleValidation(t *testing.T) {
	e := newEnv(t)
	for _, tc := range []struct {
		name   string
		meta   any
		file   []byte
		status int
		code   string
		field  string
	}{
		{"no meta", nil, pdf("x"), 400, "invalid_body", "meta"},
		{"meta not JSON", "{", pdf("x"), 400, "invalid_body", ""},
		{"unknown field", meta(map[string]any{"extra": 1}), pdf("x"), 400, "invalid_body", ""},
		{"no to", meta(map[string]any{"to": nil}), pdf("x"), 400, "invalid", "to"},
		{"both to", meta(map[string]any{"to": map[string]any{"members": "active", "subject": strings.Repeat("a", 43)}}), pdf("x"), 400, "invalid", "to"},
		{"members not active", meta(map[string]any{"to": map[string]any{"members": "all"}}), pdf("x"), 400, "invalid", "to.members"},
		{"bad subject", meta(map[string]any{"to": map[string]any{"subject": "x"}}), pdf("x"), 400, "invalid", "to.subject"},
		{"no key", meta(map[string]any{"key": nil}), pdf("x"), 400, "invalid", "key"},
		{"key not ASCII", meta(map[string]any{"key": "mv-ä"}), pdf("x"), 400, "invalid", "key"},
		{"no kind", meta(map[string]any{"kind": nil}), pdf("x"), 400, "invalid", "kind"},
		{"bad kind", meta(map[string]any{"kind": "Einladung!"}), pdf("x"), 400, "invalid", "kind"},
		{"no title", meta(map[string]any{"title": nil}), pdf("x"), 400, "invalid", "title"},
		{"long title", meta(map[string]any{"title": map[string]any{"de": strings.Repeat("x", 121)}}), pdf("x"), 400, "invalid", "title"},
		{"no filename", meta(map[string]any{"filename": nil}), pdf("x"), 400, "invalid", "filename"},
		{"filename with path", meta(map[string]any{"filename": "../x.pdf"}), pdf("x"), 400, "invalid", "filename"},
		{"retain 2", meta(map[string]any{"retain_years": 2}), pdf("x"), 400, "invalid", "retain_years"},
		{"retain 0", meta(map[string]any{"retain_years": 0}), pdf("x"), 400, "invalid", "retain_years"},
		{"retain 11", meta(map[string]any{"retain_years": 11}), pdf("x"), 400, "invalid", "retain_years"},
		{"print 31", meta(map[string]any{"print_after_days": 31}), pdf("x"), 400, "invalid", "print_after_days"},
		{"print -1", meta(map[string]any{"print_after_days": -1}), pdf("x"), 400, "invalid", "print_after_days"},
		{"no file", meta(nil), nil, 400, "invalid_body", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := do(t, e.moduleHandler(), uploadReq(t, tc.meta, tc.file, moduleAuth))
			fields, _ := r.body["fields"].(map[string]any)
			if r.status != tc.status || r.str("error") != tc.code || (tc.field != "" && fields[tc.field] == nil) {
				t.Fatalf("%d %s, want %d %s %s", r.status, r.raw, tc.status, tc.code, tc.field)
			}
		})
	}
	if e.count(`SELECT count(*) FROM inbox_documents`) != 0 || len(e.files()) != 0 {
		t.Fatalf("something stayed: %v", e.files())
	}
	// Wrong method and content type.
	req := uploadReq(t, meta(nil), pdf("x"), moduleAuth)
	req.Method = http.MethodPut
	if r := do(t, e.moduleHandler(), req); r.status != http.StatusMethodNotAllowed {
		t.Fatalf("PUT: %d", r.status)
	}
	req = uploadReq(t, meta(nil), pdf("x"), moduleAuth)
	req.Header.Set("Content-Type", "application/json")
	if r := do(t, e.moduleHandler(), req); r.status != http.StatusUnsupportedMediaType {
		t.Fatalf("JSON: %d", r.status)
	}
}

// Acceptance 2: idempotency by key and hash.
func TestModuleIdempotent(t *testing.T) {
	e := newEnv(t)
	e.person(true)
	e.person(false)
	first := e.deliver(nil, pdf("Einladung"))
	counts := func() [4]int {
		return [4]int{e.count(`SELECT count(*) FROM inbox_documents`), e.count(`SELECT count(*) FROM inbox_deliveries`),
			e.count(`SELECT count(*) FROM inbox_events`), e.count(`SELECT count(*) FROM inbox_outbox`)}
	}
	before := counts()
	if again := e.deliver(nil, pdf("Einladung")); again != first {
		t.Fatalf("repeat gave %s, want %s", again, first)
	}
	if after := counts(); after != before {
		t.Fatalf("repeat stored something: %v → %v", before, after)
	}
	r := do(t, e.moduleHandler(), uploadReq(t, meta(nil), pdf("Andere Einladung"), moduleAuth))
	if r.status != http.StatusConflict || r.str("error") != "key_conflict" {
		t.Fatalf("other file: %d %s", r.status, r.raw)
	}
	if len(e.files()) != 1 || counts() != before {
		t.Fatalf("conflict left something: %v", e.files())
	}
	// The same content under another key is a new document, but one file.
	if other := e.deliver(map[string]any{"key": "mv-2027-b"}, pdf("Einladung")); other == first {
		t.Fatal("new key gave the old ID")
	}
	if len(e.files()) != 1 {
		t.Fatalf("files = %v, want one per content", e.files())
	}
	// Another module may use the same key.
	if _, err := e.s.Deliver(t.Context(), Input{Source: "core.test", Kind: "x", Title: map[string]string{"de": "x"}, Filename: "x.pdf",
		Key: "mv-2027", AllActive: true}, bytes.NewReader(pdf("Anders"))); err != nil {
		t.Fatalf("same key of another source: %v", err)
	}
}

// Acceptance 3: not a PDF, too large, over the quota; nothing stays.
func TestModuleRejectsFiles(t *testing.T) {
	e := newEnv(t)
	e.quotaMB = 1
	e.restart()
	e.person(true)

	r := do(t, e.moduleHandler(), uploadReq(t, meta(nil), []byte("<html>%PDF-</html>"), moduleAuth))
	if r.status != http.StatusBadRequest || r.str("error") != "not_pdf" {
		t.Fatalf("not a PDF: %d %s", r.status, r.raw)
	}
	big := append(pdf(""), bytes.Repeat([]byte("x"), MaxFileSize)...)
	r = do(t, e.moduleHandler(), uploadReq(t, meta(nil), big, moduleAuth))
	if r.status != http.StatusRequestEntityTooLarge || r.str("error") != "too_large" {
		t.Fatalf("too large: %d %s", r.status, r.raw)
	}
	if len(e.files()) != 0 {
		t.Fatalf("files after refusals: %v", e.files())
	}
	// 600 KiB fit into 1 MiB once; the second, other content does not.
	half := append(pdf(""), bytes.Repeat([]byte("a"), 600<<10)...)
	e.deliver(map[string]any{"key": "a"}, half)
	other := append(pdf(""), bytes.Repeat([]byte("b"), 600<<10)...)
	r = do(t, e.moduleHandler(), uploadReq(t, meta(map[string]any{"key": "b"}), other, moduleAuth))
	if r.status != http.StatusInsufficientStorage || r.str("error") != "quota_exceeded" {
		t.Fatalf("over quota: %d %s", r.status, r.raw)
	}
	if files := e.files(); len(files) != 1 {
		t.Fatalf("files after the quota: %v", files)
	}
	// The same content again needs no room.
	e.deliver(map[string]any{"key": "c"}, half)
	if e.count(`SELECT count(*) FROM inbox_documents`) != 2 {
		t.Fatal("same content refused by the quota")
	}
}

// The tests of this package run without the floor; TestModuleFloor puts
// in a recording one.
func init() {
	newFloor = func(*slog.Logger) *pace.Floor { return pacetest.None() }
}

// Acceptance 4 and 5: after the module is known, every answer waits for
// the floor once before its first byte, whatever happened to the subject;
// a wrong secret does not wait.
func TestModuleFloor(t *testing.T) {
	e := newEnv(t)
	_, hit := e.person(true)
	_, locked := e.person(true)
	e.lock(locked)
	h, err := NewModuleHandler(e.s, fakeClients{e})
	if err != nil {
		t.Fatal(err)
	}
	rec := &pacetest.Recorder{}
	h.floor = rec.Floor()
	to := func(sub string, key string) map[string]any {
		return meta(map[string]any{"to": map[string]any{"subject": sub}, "key": key})
	}
	for _, tc := range []struct {
		name   string
		meta   any
		file   []byte
		auth   func(*http.Request)
		status int
	}{
		{"hit", to(subject("verwaltung", hit), "k1"), pdf("a"), moduleAuth, 202},
		{"unknown subject", to(strings.Repeat("A", 43), "k2"), pdf("b"), moduleAuth, 202},
		{"locked account", to(subject("verwaltung", locked), "k3"), pdf("c"), moduleAuth, 202},
		{"invalid body", "{", pdf("x"), moduleAuth, 400},
		{"invalid field", meta(map[string]any{"title": nil}), pdf("x"), moduleAuth, 400},
		{"not a PDF", to(subject("verwaltung", hit), "k4"), []byte("<html>"), moduleAuth, 400},
		{"key conflict", to(subject("verwaltung", hit), "k1"), pdf("other"), moduleAuth, 409},
		{"forbidden", to(subject("verwaltung", hit), "k5"), pdf("x"), basic("still", "secret-still"), 403},
		{"wrong secret", to(subject("verwaltung", hit), "k6"), pdf("x"), basic("verwaltung", "falsch"), 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec.Reset()
			r := do(t, rec.Wrap(h), uploadReq(t, tc.meta, tc.file, tc.auth))
			if r.status != tc.status {
				t.Fatalf("%d %s", r.status, r.raw)
			}
			check := rec.CheckOnce
			if tc.status == http.StatusUnauthorized {
				check = rec.CheckNone
			}
			if err := check(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
