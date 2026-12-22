package ingress

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/manifest"
	"vereinos.org/vereinos/core/internal/store"
	"vereinos.org/vereinos/core/internal/store/storetest"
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
		VALUES (?, ?, '["https://x.verein.example/callback"]', zeroblob(32), '2026-10-24T09:00:00Z', '2026-10-24T09:00:00Z')`, m.ID, string(raw)); err != nil {
		t.Fatal(err)
	}
}

func testManifest(id string, ingress *manifest.Ingress) *manifest.Manifest {
	return &manifest.Manifest{
		ID: id, Version: "2026.10.0", Name: map[string]string{"en": id}, Image: "ghcr.io/vereinos/vereinos-" + id,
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
	imk := testManifest("imkerei", &manifest.Ingress{Port: 3000, Path: "/app/"})
	imk.Name = map[string]string{"de": "Imkerei", "en": "Beekeeping"}
	imk.Provides.Rights = []string{"imkerei.voelker.lesen", "imkerei.helfen"}
	imk.Provides.GuestRights = []string{"imkerei.helfen"}
	group := &manifest.GroupProvides{ID: "finanzen", Pages: []manifest.GroupPage{{Path: "/kasse", Label: manifest.GroupLabel{DE: "Kasse", EN: "Cash"}, Icon: "list", Order: 1}}}
	imk.Provides.Group = group
	self := &manifest.SelfService{Path: "/mine", Name: manifest.SelfServiceName{DE: "Meine Völker", EN: "My colonies"}}
	imk.Provides.SelfService = self
	addClient(t, st, imk)
	addClient(t, st, testManifest("kasse", nil))
	now := time.Date(2026, 10, 24, 9, 0, 0, 0, time.UTC)

	if _, err := Set(ctx, st, log, cli, "nope", "http://nope:1", now); !errors.Is(err, ErrUnknownClient) {
		t.Fatalf("unknown client: %v", err)
	}
	if _, err := Set(ctx, st, log, cli, "kasse", "http://kasse:1", now); !errors.Is(err, ErrNoIngress) {
		t.Fatalf("no ingress: %v", err)
	}
	if _, err := Set(ctx, st, log, cli, "imkerei", "http://imkerei", now); !errors.Is(err, ErrInvalidUpstream) {
		t.Fatalf("bad upstream: %v", err)
	}
	// Refused calls make no address.
	for _, id := range []string{"nope", "kasse", "imkerei"} {
		if _, err := Address(ctx, st, id); !errors.Is(err, ErrNoAddress) {
			t.Fatalf("address of %s after a refused set: %v", id, err)
		}
	}
	label, err := Set(ctx, st, log, cli, "imkerei", "http://imkerei:3000", now)
	if err != nil || !ValidAddress("imkerei", label) {
		t.Fatalf("set: %q, %v", label, err)
	}
	later := now.Add(time.Hour)
	if again, err := Set(ctx, st, log, cli, "imkerei", "unix:/run/vereinos/ingress/imkerei.sock", later); err != nil || again != label {
		t.Fatalf("second set: %q, %v; want %q", again, err, label)
	}
	routes, err := List(ctx, st)
	if err != nil || len(routes) != 1 || routes[0].Upstream != "unix:/run/vereinos/ingress/imkerei.sock" || routes[0].Label != label ||
		!routes[0].CreatedAt.Equal(now) || !routes[0].UpdatedAt.Equal(later) {
		t.Fatalf("list: %+v, %v", routes, err)
	}
	if err := st.Tx(ctx, func(tx *sql.Tx) error {
		inTx, err := ListTx(ctx, tx)
		if err == nil && !reflect.DeepEqual(inTx, routes) {
			t.Errorf("ListTx = %+v, want %+v", inTx, routes)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	mods, err := Load(ctx, st, quiet)
	want := Module{ID: "imkerei", Label: label, Upstream: "unix:/run/vereinos/ingress/imkerei.sock", Path: "/app/",
		Name: map[string]string{"de": "Imkerei", "en": "Beekeeping"}, Rights: []string{"imkerei.voelker.lesen", "imkerei.helfen"}, GuestRights: []string{"imkerei.helfen"}, Group: group, SelfService: self}
	if err != nil || len(mods) != 1 || !reflect.DeepEqual(mods[0], want) {
		t.Fatalf("load: %+v, %v", mods, err)
	}
	recs, err := log.List(ctx, audit.Filter{Action: ActionSet})
	if err != nil || len(recs) != 2 || recs[0].Actor != cli || recs[0].Target != (audit.Target{Type: TargetModule, ID: "imkerei"}) {
		t.Fatalf("audit: %+v, %v", recs, err)
	}
	for _, r := range recs {
		if len(r.Details) != 1 || r.Details["host"] != label {
			t.Fatalf("audit details: %+v, want host %s", r.Details, label)
		}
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
	// ingress remove ends the routing only; the address stays for the next
	// set.
	if got, err := Address(ctx, st, "imkerei"); err != nil || got != label {
		t.Fatalf("address after remove: %q, %v; want %q", got, err, label)
	}
	if again, err := Set(ctx, st, log, cli, "imkerei", "http://imkerei:3000", later); err != nil || again != label {
		t.Fatalf("set after remove: %q, %v; want %q", again, err, label)
	}
}

// An entry from before migration 0016 has no address: Load leaves it out
// with a warning without personal data, and the next Set makes one.
func TestLoadWithoutAddress(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	addClient(t, st, testManifest("imkerei", &manifest.Ingress{Port: 3000, Path: "/"}))
	if _, err := st.DB().Exec(`INSERT INTO module_ingress (module_id, upstream, created_at, updated_at)
		VALUES ('imkerei', 'http://imkerei:3000', '2026-10-24T09:00:00Z', '2026-10-24T09:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	routes, err := List(ctx, st)
	if err != nil || len(routes) != 1 || routes[0].Label != "" {
		t.Fatalf("list: %+v, %v", routes, err)
	}
	var warnings bytes.Buffer
	mods, err := Load(ctx, st, slog.New(slog.NewTextHandler(&warnings, nil)))
	if err != nil || len(mods) != 0 {
		t.Fatalf("load: %+v, %v", mods, err)
	}
	w := warnings.String()
	if !strings.Contains(w, "module=imkerei") || !strings.Contains(w, "vos-core ingress set` again") || strings.Contains(w, "imkerei:3000") {
		t.Fatalf("warning:\n%s", w)
	}
	label, err := Set(ctx, st, log, cli, "imkerei", "http://imkerei:3000", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if mods, err := Load(ctx, st, quiet); err != nil || len(mods) != 1 || mods[0].Label != label {
		t.Fatalf("load after set: %+v, %v", mods, err)
	}
}

// A stored label that does not belong to the module is not served.
func TestLoadSkipsForeignLabel(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	addClient(t, st, testManifest("imkerei", &manifest.Ingress{Port: 3000, Path: "/"}))
	for _, q := range []string{
		`INSERT INTO module_ingress (module_id, upstream, created_at, updated_at) VALUES ('imkerei', 'http://imkerei:3000', 'x', 'x')`,
		`INSERT INTO module_addresses (module_id, label, created_at) VALUES ('imkerei', 'kasse-k7m2qx9a', 'x')`,
	} {
		if _, err := st.DB().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if mods, err := Load(ctx, st, quiet); err != nil || len(mods) != 0 {
		t.Fatalf("load: %+v, %v", mods, err)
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
		if _, err := Set(ctx, st, log, cli, id, "http://"+id+":3000", time.Now()); err != nil {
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

// Load makes a capability effective only when the stored manifest asks
// for it and it is allowed; offline of the four modules of the old list
// of names (contract 1) also while the grace period of the takeover runs,
// and never for another module.
func TestLoadCapabilities(t *testing.T) {
	ctx := context.Background()
	first := time.Date(2027, 1, 10, 8, 0, 0, 0, time.UTC)
	type want struct{ offline, wasm bool }
	contract2 := func(id string, caps ...string) *manifest.Manifest {
		m := testManifest(id, &manifest.Ingress{Port: 3000, Path: "/app/"})
		m.Contract = 2
		m.Capabilities = caps
		return m
	}
	legacy := func(id string) *manifest.Manifest {
		return testManifest(id, &manifest.Ingress{Port: 3000, Path: "/app/"})
	}
	for _, tc := range []struct {
		name   string
		m      *manifest.Manifest
		grants []string
		grace  string // "", "running", "done"
		at     time.Time
		want   want
	}{
		{"asked, not allowed", contract2("acme-lager", "offline", "wasm"), nil, "", first, want{}},
		{"asked and allowed", contract2("acme-lager", "offline", "wasm"), []string{"offline", "wasm"}, "", first, want{true, true}},
		{"allowed, not asked", contract2("acme-lager"), []string{"offline", "wasm"}, "", first, want{}},
		{"only wasm allowed", contract2("acme-lager", "offline", "wasm"), []string{"wasm"}, "", first, want{false, true}},
		{"legacy without grace or grant", legacy("imkerei"), nil, "", first, want{}},
		{"legacy within the grace period", legacy("imkerei"), nil, "running", first.Add(23 * time.Hour), want{offline: true}},
		{"legacy after the grace period", legacy("imkerei"), nil, "running", first.Add(24 * time.Hour), want{}},
		{"legacy after the takeover without grant", legacy("imkerei"), nil, "done", first.Add(time.Hour), want{}},
		{"legacy with grant", legacy("imkerei"), []string{"offline"}, "done", first.Add(48 * time.Hour), want{offline: true}},
		{"fifth module within the grace period", legacy("chat"), nil, "running", first.Add(time.Hour), want{}},
		{"contract 2 of a legacy ID within the grace period", contract2("imkerei", "offline"), nil, "running", first.Add(time.Hour), want{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := storetest.New(t)
			log, err := audit.New(st, audit.Options{Key: testKey})
			if err != nil {
				t.Fatal(err)
			}
			addClient(t, st, tc.m)
			if _, err := Set(ctx, st, log, cli, tc.m.ID, "http://"+tc.m.ID+":3000", first); err != nil {
				t.Fatal(err)
			}
			for _, c := range tc.grants {
				if _, err := st.DB().Exec(`INSERT INTO module_capability_grants (module_id, capability, publisher, source, origin, granted_at, granted_by)
					VALUES (?, ?, 'vereinos', 'consent', 'project', '2027-01-10T08:00:00Z', 'u1')`, tc.m.ID, c); err != nil {
					t.Fatal(err)
				}
			}
			if tc.grace != "" {
				done := any(nil)
				if tc.grace == "done" {
					done = "2027-01-10T08:30:00Z"
				}
				if _, err := st.DB().Exec(`INSERT INTO capability_grandfathering (id, first_seen_at, grace_until, core_version, done_at)
					VALUES (1, '2027-01-10T08:00:00Z', '2027-01-11T08:00:00Z', 'test', ?)`, done); err != nil {
					t.Fatal(err)
				}
			}
			mods, err := LoadAt(ctx, st, quiet, tc.at)
			if err != nil || len(mods) != 1 {
				t.Fatalf("load: %+v, %v", mods, err)
			}
			if got := (want{mods[0].Offline, mods[0].Wasm}); got != tc.want {
				t.Fatalf("offline %v wasm %v, want %+v", got.offline, got.wasm, tc.want)
			}
		})
	}
}
