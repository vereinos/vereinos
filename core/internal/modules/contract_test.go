package modules

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"vereinos.org/vereinos/core/internal/audit"
)

// too_new comes through checked; a supervisor before 2026.12.6 sends none.
func TestClientCatalogTooNew(t *testing.T) {
	for _, tc := range []struct {
		name, tooNew string
		want         []TooNewModule
	}{
		{name: "older supervisor", want: []TooNewModule{}},
		{name: "entries", tooNew: `,"too_new":[{"id":"zukunft","version":"2027.4.0","publisher":"acme"},` +
			`{"id":"Bad","version":"2027.4.0","publisher":"acme"},{"id":"alt","version":"x","publisher":"acme"},` +
			`{"id":"neu","version":"2027.4.0","publisher":"vereinos-x"},{"id":"noch","version":"2027.4.0","publisher":"vereinos"},"x"]`,
			want: []TooNewModule{{ID: "zukunft", Version: "2027.4.0", Publisher: "acme"}, {ID: "noch", Version: "2027.4.0", Publisher: "vereinos"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logger, logs := newLogger()
			body := `{"modules":[` + catalogEntry + `]` + tc.tooNew + `}`
			c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"GET /v1/catalog": fixed(200, body)})), logger)
			mods, tooNew, err := c.CatalogWithTooNew(context.Background())
			if err != nil || len(mods) != 1 || !reflect.DeepEqual(tooNew, tc.want) {
				t.Fatalf("mods %+v too new %+v err %v; log:\n%s", mods, tooNew, err, logs)
			}
		})
	}
}

// replacement_fingerprint of GET /v1/publishers and the answer of a
// rotation of POST /v1/catalogs/{p}.
func TestClientPublisherReplacement(t *testing.T) {
	_, fp := testKeyLine(t)
	_, fp2 := testKeyLine(t)
	logger, _ := newLogger()
	list := `{"publishers":[{"publisher":"acme","source":"browser","fingerprint":"` + fp + `","issued":"","replacement_fingerprint":"` + fp2 + `"},` +
		`{"publisher":"beta","source":"server","fingerprint":"` + fp + `","issued":""},` +
		`{"publisher":"gamma","source":"browser","fingerprint":"` + fp + `","issued":"","replacement_fingerprint":"x"}]}`
	c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){
		"GET /v1/publishers":      fixed(200, list),
		"POST /v1/catalogs/acme":  fixed(200, `{"publisher":"acme","issued":"2026-12-07T09:00:00Z","modules":1,"rotated":true,"fingerprint":"`+fp2+`"}`),
		"POST /v1/catalogs/beta":  fixed(200, `{"publisher":"beta","issued":"2026-12-07T09:00:00Z","modules":1}`),
		"POST /v1/catalogs/gamma": fixed(200, `{"publisher":"gamma","issued":"2026-12-07T09:00:00Z","modules":1,"rotated":true,"fingerprint":""}`),
	})), logger)
	ctx := context.Background()
	got, err := c.Publishers(ctx)
	if err != nil || len(got) != 2 || got[0].ReplacementFingerprint != fp2 || got[1].ReplacementFingerprint != "" {
		t.Fatalf("publishers %+v %v", got, err)
	}
	if res, err := c.ImportCatalog(ctx, "acme", []byte("{}"), []byte("sig")); err != nil || res != (CatalogImported{Rotated: true, Fingerprint: fp2}) {
		t.Fatalf("acme: %+v %v", res, err)
	}
	if res, err := c.ImportCatalog(ctx, "beta", []byte("{}"), []byte("sig")); err != nil || res.Rotated {
		t.Fatalf("beta: %+v %v", res, err)
	}
	if _, err := c.ImportCatalog(ctx, "gamma", []byte("{}"), []byte("sig")); !errors.Is(err, ErrInvalid) {
		t.Fatalf("gamma: %v", err)
	}
}

// Acceptance 7: the supervisor changed the key of a publisher to its
// replacement key: the fingerprint of the subscription, the audit log and
// a notification in de and en; no new migration is needed.
func TestFetchKeyRotated(t *testing.T) {
	e := newPubEnv(t)
	ctx := context.Background()
	_, oldFP := testKeyLine(t)
	_, newFP := testKeyLine(t)
	if _, err := e.h.opts.Store.DB().ExecContext(ctx, `INSERT INTO module_publishers (publisher, url, fingerprint, created_at) VALUES ('acme', ?, ?, '2026-12-07T09:00:00Z')`,
		e.url("/catalog.json"), oldFP); err != nil {
		t.Fatal(err)
	}
	e.pubs.mu.Lock()
	e.pubs.importRes = CatalogImported{Rotated: true, Fingerprint: newFP}
	e.pubs.known["acme"] = SupervisorPublisher{Publisher: "acme", Source: SourceBrowser, Fingerprint: newFP}
	e.pubs.mu.Unlock()
	if code := e.h.fetchOne(ctx, "acme", e.url("/catalog.json"), 0); code != FetchOK {
		t.Fatalf("fetch: %q", code)
	}
	s, ok, err := e.h.subscription(ctx, "acme")
	if err != nil || !ok || s.Fingerprint != newFP {
		t.Fatalf("subscription %+v %v %v", s, ok, err)
	}
	entries := e.audit.all()
	if len(entries) != 1 {
		t.Fatalf("audit %+v", entries)
	}
	if a := entries[0]; a.Action != ActionPublisherKeyRotated || a.Actor.Type != audit.ActorSystem || a.Target != (audit.Target{Type: "publisher", ID: "acme"}) ||
		!reflect.DeepEqual(a.Details, map[string]string{"old_fingerprint": oldFP, "fingerprint": newFP}) {
		t.Fatalf("audit %+v", a)
	}
	sent := e.notify.all()
	if len(sent) != 2 || sent[0].To.AccountID != "a" || sent[1].To.AccountID != "m" {
		t.Fatalf("notifications %+v", sent)
	}
	n := sent[0]
	if n.Title["de"] != "Anbieter acme hat seinen Schlüssel gewechselt" || n.Title["en"] != "Publisher acme changed its key" ||
		!strings.Contains(n.Text["de"], newFP) || !strings.Contains(n.Text["en"], newFP) || !strings.Contains(n.Text["de"], "am Telefon nennt") ||
		n.URL != publishersPage || n.Key == "" || !strings.Contains(n.Key, "key_rotated") {
		t.Fatalf("notification %+v", n)
	}

	// The next fetch without rotation changes nothing more.
	if code := e.h.fetchOne(ctx, "acme", e.url("/catalog.json"), 0); code != FetchOK || len(e.audit.all()) != 1 || len(e.notify.all()) != 2 {
		t.Fatalf("second fetch: %q, audit %d, notifications %d", code, len(e.audit.all()), len(e.notify.all()))
	}

	// GET lists the new key with the replacement the supervisor reports.
	e.pubs.mu.Lock()
	e.pubs.known["acme"] = SupervisorPublisher{Publisher: "acme", Source: SourceBrowser, Fingerprint: newFP, ReplacementFingerprint: oldFP}
	e.pubs.mu.Unlock()
	rec := do(t, e.h, "admin", http.MethodGet, PublishersPath, "")
	var list struct{ Publishers []publisherJSON }
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &list) != nil || len(list.Publishers) != 1 ||
		list.Publishers[0].Fingerprint != newFP || list.Publishers[0].ReplacementFingerprint != oldFP ||
		!strings.Contains(rec.Body.String(), `"replacement_fingerprint":"`+oldFP+`"`) {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
}

// The core learns a key change from the state of the supervisor, not only
// from the answer of its own import: a lost answer, a rotation by
// "vos-supervisor catalog import" (the next fetch is not_newer or the
// publisher is unreachable) and an import answer without rotated all end
// in exactly one audit entry and one notification per manager.
func TestFetchKeyRotatedFromState(t *testing.T) {
	for _, tc := range []struct {
		name string
		// first is the import of the first fetch; path the address.
		first error
		path  string
	}{
		{name: "answer lost", first: errors.New("socket gone"), path: "/catalog.json"},
		{name: "catalog import on the server, next fetch not newer", first: &CatalogRefused{Code: "not_newer"}, path: "/catalog.json"},
		{name: "catalog import on the server, publisher unreachable", path: "/missing.json"},
		{name: "answer without rotated", path: "/catalog.json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newPubEnv(t)
			ctx := context.Background()
			_, oldFP := testKeyLine(t)
			_, newFP := testKeyLine(t)
			if _, err := e.h.opts.Store.DB().ExecContext(ctx, `INSERT INTO module_publishers (publisher, url, fingerprint, created_at) VALUES ('acme', ?, ?, '2026-12-07T09:00:00Z')`,
				e.url(tc.path), oldFP); err != nil {
				t.Fatal(err)
			}
			e.pubs.mu.Lock()
			e.pubs.importErr = tc.first
			e.pubs.known["acme"] = SupervisorPublisher{Publisher: "acme", Source: SourceBrowser, Fingerprint: newFP}
			e.pubs.mu.Unlock()
			e.h.fetchOne(ctx, "acme", e.url(tc.path), 0)
			e.pubs.mu.Lock()
			e.pubs.importErr = &CatalogRefused{Code: "not_newer"}
			e.pubs.mu.Unlock()
			e.h.fetchOne(ctx, "acme", e.url(tc.path), 0)

			if s, ok, err := e.h.subscription(ctx, "acme"); err != nil || !ok || s.Fingerprint != newFP {
				t.Fatalf("subscription %+v %v %v", s, ok, err)
			}
			entries := e.audit.all()
			if len(entries) != 1 || entries[0].Action != ActionPublisherKeyRotated ||
				!reflect.DeepEqual(entries[0].Details, map[string]string{"old_fingerprint": oldFP, "fingerprint": newFP}) {
				t.Fatalf("audit %+v", entries)
			}
			if sent := e.notify.all(); len(sent) != 2 {
				t.Fatalf("notifications %+v", sent)
			}
		})
	}
}

// A publisher the supervisor holds from /etc, or no longer holds, never
// changes the fingerprint of the subscription.
func TestFetchKeyNotRotated(t *testing.T) {
	for _, tc := range []struct {
		name  string
		known *SupervisorPublisher
	}{
		{name: "server publisher", known: &SupervisorPublisher{Publisher: "acme", Source: "server"}},
		{name: "unknown to the supervisor"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newPubEnv(t)
			ctx := context.Background()
			_, oldFP := testKeyLine(t)
			_, otherFP := testKeyLine(t)
			if _, err := e.h.opts.Store.DB().ExecContext(ctx, `INSERT INTO module_publishers (publisher, url, fingerprint, created_at) VALUES ('acme', ?, ?, '2026-12-07T09:00:00Z')`,
				e.url("/catalog.json"), oldFP); err != nil {
				t.Fatal(err)
			}
			if tc.known != nil {
				k := *tc.known
				k.Fingerprint = otherFP
				e.pubs.known["acme"] = k
			}
			e.h.fetchOne(ctx, "acme", e.url("/catalog.json"), 0)
			if s, _, _ := e.h.subscription(ctx, "acme"); s.Fingerprint != oldFP || len(e.audit.all()) != 0 || len(e.notify.all()) != 0 {
				t.Fatalf("subscription %+v audit %+v", s, e.audit.all())
			}
		})
	}
}
