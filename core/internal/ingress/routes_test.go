package ingress

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/manifest"
	"codeberg.org/oerm/vereinos/core/internal/store"
	"codeberg.org/oerm/vereinos/core/internal/store/storetest"
)

func TestParseUpstream(t *testing.T) {
	for _, tc := range []struct {
		raw    string
		ok     bool
		host   string
		socket string
	}{
		{"http://imkerei:3000", true, "imkerei:3000", ""},
		{"http://127.0.0.1:8080", true, "127.0.0.1:8080", ""},
		{"http://[::1]:8080", true, "[::1]:8080", ""},
		{"unix:/run/vereinos/ingress/imkerei.sock", true, "localhost", "/run/vereinos/ingress/imkerei.sock"},
		{"http://imkerei", false, "", ""},
		{"http://imkerei:0", false, "", ""},
		{"http://imkerei:70000", false, "", ""},
		{"http://imkerei:3000/", false, "", ""},
		{"http://imkerei:3000/app", false, "", ""},
		{"http://imkerei:3000?x=1", false, "", ""},
		{"http://imkerei:3000#x", false, "", ""},
		{"http://u:p@imkerei:3000", false, "", ""},
		{"https://imkerei:3000", false, "", ""},
		{"imkerei:3000", false, "", ""},
		{"http://:3000", false, "", ""},
		{"unix:relative.sock", false, "", ""},
		{"unix:/run/../etc/x.sock", false, "", ""},
		{"unix:/" + strings.Repeat("a", 200), false, "", ""},
		{"", false, "", ""},
	} {
		up, err := ParseUpstream(tc.raw)
		if (err == nil) != tc.ok {
			t.Errorf("%q: err %v, want ok=%v", tc.raw, err, tc.ok)
			continue
		}
		if !tc.ok {
			if !errors.Is(err, ErrInvalidUpstream) {
				t.Errorf("%q: %v does not wrap ErrInvalidUpstream", tc.raw, err)
			}
			continue
		}
		if up.URL.Scheme != "http" || up.URL.Host != tc.host || up.Socket != tc.socket {
			t.Errorf("%q: %+v %q", tc.raw, up.URL, up.Socket)
		}
	}
}

var testKey = bytes.Repeat([]byte{0x24}, 32)

var cli = audit.Actor{Type: audit.ActorSystem, ID: "cli"}

func addClient(t *testing.T, st *store.Store, m *manifest.Manifest) {
	t.Helper()
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`INSERT INTO oidc_clients (id, manifest, redirect_uris, secret_sha256, created_at, updated_at)
		VALUES (?, ?, '["https://verein.example/m/x/callback"]', zeroblob(32), '2026-10-24T09:00:00Z', '2026-10-24T09:00:00Z')`, m.ID, string(raw)); err != nil {
		t.Fatal(err)
	}
}

func testManifest(id string, ingress *manifest.Ingress) *manifest.Manifest {
	return &manifest.Manifest{
		ID: id, Version: "2026.10.0", Name: map[string]string{"en": id}, Image: "codeberg.org/oerm/vereinos-" + id,
		Ingress: ingress, Resources: manifest.Resources{MemoryMB: 64, CPU: 0.5},
	}
}

func TestSetListRemoveLoad(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	addClient(t, st, testManifest("imkerei", &manifest.Ingress{Port: 3000, Path: "/app/"}))
	addClient(t, st, testManifest("kasse", nil))
	now := time.Date(2026, 10, 24, 9, 0, 0, 0, time.UTC)

	if err := Set(ctx, st, log, cli, "nope", "http://nope:1", now); !errors.Is(err, ErrUnknownClient) {
		t.Fatalf("unknown client: %v", err)
	}
	if err := Set(ctx, st, log, cli, "kasse", "http://kasse:1", now); !errors.Is(err, ErrNoIngress) {
		t.Fatalf("no ingress: %v", err)
	}
	if err := Set(ctx, st, log, cli, "imkerei", "http://imkerei", now); !errors.Is(err, ErrInvalidUpstream) {
		t.Fatalf("bad upstream: %v", err)
	}
	if err := Set(ctx, st, log, cli, "imkerei", "http://imkerei:3000", now); err != nil {
		t.Fatal(err)
	}
	later := now.Add(time.Hour)
	if err := Set(ctx, st, log, cli, "imkerei", "unix:/run/vereinos/ingress/imkerei.sock", later); err != nil {
		t.Fatal(err)
	}
	routes, err := List(ctx, st)
	if err != nil || len(routes) != 1 || routes[0].Upstream != "unix:/run/vereinos/ingress/imkerei.sock" ||
		!routes[0].CreatedAt.Equal(now) || !routes[0].UpdatedAt.Equal(later) {
		t.Fatalf("list: %+v, %v", routes, err)
	}
	mods, err := Load(ctx, st, quiet)
	if err != nil || len(mods) != 1 || mods[0] != (Module{ID: "imkerei", Upstream: "unix:/run/vereinos/ingress/imkerei.sock", Path: "/app/"}) {
		t.Fatalf("load: %+v, %v", mods, err)
	}
	recs, err := log.List(ctx, audit.Filter{Action: ActionSet})
	if err != nil || len(recs) != 2 || recs[0].Actor != cli || recs[0].Target != (audit.Target{Type: TargetModule, ID: "imkerei"}) {
		t.Fatalf("audit: %+v, %v", recs, err)
	}
	for _, r := range recs {
		for _, v := range r.Details {
			if strings.Contains(v, "imkerei.sock") || strings.Contains(v, "3000") {
				t.Fatalf("upstream in the audit log: %+v", r.Details)
			}
		}
	}

	if err := Remove(ctx, st, log, cli, "imkerei"); err != nil {
		t.Fatal(err)
	}
	if err := Remove(ctx, st, log, cli, "imkerei"); !errors.Is(err, ErrNotSet) {
		t.Fatalf("second remove: %v", err)
	}
	if recs, _ := log.List(ctx, audit.Filter{Action: ActionRemove}); len(recs) != 1 || recs[0].Target.ID != "imkerei" {
		t.Fatalf("audit remove: %+v", recs)
	}
	if routes, _ := List(ctx, st); len(routes) != 0 {
		t.Fatalf("left: %+v", routes)
	}
}

// Entries whose manifest lost its ingress or became invalid are not
// served, with a warning; the others are.
func TestLoadSkipsBadEntries(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"aaa", "bbb", "ccc"} {
		addClient(t, st, testManifest(id, &manifest.Ingress{Port: 3000, Path: "/"}))
		if err := Set(ctx, st, log, cli, id, "http://"+id+":3000", time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	noIngress, _ := json.Marshal(testManifest("aaa", nil))
	if _, err := st.DB().Exec(`UPDATE oidc_clients SET manifest = ? WHERE id = 'aaa'`, string(noIngress)); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`UPDATE oidc_clients SET manifest = '{"id":"bbb"}' WHERE id = 'bbb'`); err != nil {
		t.Fatal(err)
	}
	var warnings bytes.Buffer
	mods, err := Load(ctx, st, slog.New(slog.NewTextHandler(&warnings, nil)))
	if err != nil || len(mods) != 1 || mods[0].ID != "ccc" {
		t.Fatalf("load: %+v, %v", mods, err)
	}
	if !strings.Contains(warnings.String(), "module=aaa") || !strings.Contains(warnings.String(), "module=bbb") {
		t.Fatalf("warnings:\n%s", warnings.String())
	}
}
