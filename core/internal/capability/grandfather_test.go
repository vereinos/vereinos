package capability

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/manifest"
	"vereinos.org/vereinos/core/internal/store"
)

var testKey = make([]byte, audit.KeySize)

// The digests of the project; foreign is one it never published.
const (
	beitraegeDigest = "sha256:d7d5ba348441fcd87923f2c358acc8a03608da3fc92d9fa3cb4157dc82125865"
	finanzenDigest  = "sha256:53b0ef9961785edcc0832069a9dfd5b02697e8e0d39b1a65e82a1bb2d5c8ef46"
	imkereiDigest   = "sha256:6a02e6330dec197f4feedffcf0cc4956fdf111fa7a573693dcc3ebcf2d0bf83c"
	imkereiOld      = "sha256:2d98cf6f00ce36d51a3a47f36fc34d48ed2dfaa5153df3e84732b449d79daa52"
	spendenDigest   = "sha256:c24697b334d89ce37d2f774216a30c43c7ba7ec5f95b4bdefcd526c022d68405"
	foreignDigest   = "sha256:9999999999999999999999999999999999999999999999999999999999999999"
)

// The file holds valid, distinct sha256 values, at least one per module,
// and every digest of the four modules pinned in module-images.json.
func TestPublishedDigests(t *testing.T) {
	pub, err := published(t)
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for id := range legacyOffline {
		if len(pub[id]) == 0 {
			t.Errorf("%s: no digest", id)
		}
		total += len(pub[id])
	}
	if len(pub) != len(legacyOffline) {
		t.Errorf("modules %v", pub)
	}
	// 18 when the spec was written; the list only grows.
	if total < 18 {
		t.Errorf("%d digests, want at least 18", total)
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "packaging", "module-images.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pins map[string]struct{ Digest string }
	if err := json.Unmarshal(raw, &pins); err != nil {
		t.Fatal(err)
	}
	for id, p := range pins {
		if LegacyID(id) && !pub[id][p.Digest] {
			t.Errorf("%s: pinned digest %s is not in published-module-digests.json", id, p.Digest)
		}
	}
	for _, bad := range []string{
		`{"modules":{"chat":[{"digest":"` + imkereiDigest + `"}]}}`,
		`{"modules":{"imkerei":[{"digest":"sha256:12"}]}}`,
		`{"modules":{"imkerei":[{"digest":"` + imkereiDigest + `"},{"digest":"` + imkereiDigest + `"}]}}`,
	} {
		if _, err := ParsePublished([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

type env struct {
	st    *store.Store
	log   *audit.Log
	clk   *clock
	sup   []Installed
	down  bool
	calls int
}

func newEnv(t *testing.T, st *store.Store) *env {
	t.Helper()
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	return &env{st: st, log: log, clk: &clock{time.Date(2027, 1, 10, 8, 0, 0, 0, time.UTC)}}
}

// published reads the file vos-core embeds.
func published(t *testing.T) (map[string]map[string]bool, error) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "packaging", "published-module-digests.json"))
	if err != nil {
		return nil, err
	}
	return ParsePublished(raw)
}

func (e *env) takeover(t *testing.T) *Takeover {
	pub, err := published(t)
	if err != nil {
		t.Fatal(err)
	}
	return &Takeover{Store: e.st, Audit: e.log, CoreVersion: "2027.4.0", Published: pub, Now: e.clk.now,
		Modules: func(context.Context) ([]Installed, error) {
			e.calls++
			if e.down {
				return nil, errors.New("supervisor down")
			}
			return e.sup, nil
		}}
}

func openStore(t *testing.T, path string, fsys fs.FS) *store.Store {
	t.Helper()
	st, err := store.OpenMigrations(context.Background(), path, fsys)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func addClient(t *testing.T, st *store.Store, id string, contract int) {
	t.Helper()
	m := map[string]any{"id": id, "version": "2026.12.0", "name": map[string]string{"en": id}, "image": "ghcr.io/vereinos/vereinos-" + id,
		"permissions": []string{}, "provides": map[string]any{}, "database": "", "resources": map[string]any{"memory_mb": 64, "cpu": 0.5}, "egress": false}
	if contract > 1 {
		m["contract"] = contract
	}
	raw, _ := json.Marshal(m)
	if _, err := st.DB().Exec(`INSERT INTO oidc_clients (id, manifest, redirect_uris, secret_sha256, created_at, updated_at)
		VALUES (?, ?, '["https://x.verein.example/callback"]', zeroblob(32), '2026-12-01T09:00:00Z', '2026-12-01T09:00:00Z')`, id, string(raw)); err != nil {
		t.Fatal(err)
	}
}

func (e *env) actions(t *testing.T, action string) []audit.Record {
	t.Helper()
	recs, err := e.log.List(context.Background(), audit.Filter{Action: action})
	if err != nil {
		t.Fatal(err)
	}
	return recs
}

func (e *env) grants(t *testing.T) map[string]map[string]Grant {
	t.Helper()
	g, err := Grants(context.Background(), e.st.DB())
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func (e *env) grace(t *testing.T) Grace {
	t.Helper()
	g, err := ReadGrace(context.Background(), e.st.DB())
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// The four modules of the project catalog, as a core of 2026.12.5 or
// 2026.12.6 has them, and an imkerei installed by hand on another
// installation (foreign digest).
var catalogFour = []Installed{
	{ID: "beitraege", Publisher: "vereinos", Digest: beitraegeDigest},
	{ID: "finanzen", Publisher: "vereinos", Digest: finanzenDigest},
	{ID: "imkerei", Publisher: "vereinos", Digest: imkereiOld},
	{ID: "spenden", Publisher: "vereinos", Digest: spendenDigest},
}

// migrations returns the embedded migrations up to and including last,
// plus extra.
func migrations(t *testing.T, last int, extra map[string]string) fs.FS {
	t.Helper()
	all := store.Migrations()
	entries, err := fs.ReadDir(all, ".")
	if err != nil {
		t.Fatal(err)
	}
	out := fstest.MapFS{}
	for _, e := range entries {
		var n int
		if _, err := fmt.Sscanf(e.Name(), "%04d_", &n); err != nil || n > last {
			continue
		}
		data, err := fs.ReadFile(all, e.Name())
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = &fstest.MapFile{Data: data}
	}
	for name, sql := range extra {
		out[name] = &fstest.MapFile{Data: []byte(sql)}
	}
	return out
}

// Criterion 7, 10 and 14 (a): a database of 2026.12.5 or 2026.12.6
// (both releases end at migration 0056, so both start from the same
// schema) with the four modules of the catalog migrates
// to HEAD, also with two later migrations after 0057 (a core that skipped
// the release with the takeover), and the takeover then grants offline to
// the four, records it, asks nothing; an imkerei installed by hand keeps
// no offline mode.
func TestTakeoverAfterMigration(t *testing.T) {
	later := map[string]string{
		fmt.Sprintf("%04d_test_later_one.sql", store.Latest()+1): "CREATE TABLE test_later_one (id INTEGER PRIMARY KEY) STRICT;",
		fmt.Sprintf("%04d_test_later_two.sql", store.Latest()+2): "CREATE TABLE test_later_two (id INTEGER PRIMARY KEY) STRICT;",
	}
	for _, tc := range []struct {
		name  string
		extra map[string]string
		sup   []Installed
		want  []string
	}{
		{"2026.12.5 to HEAD", nil, catalogFour, []string{"beitraege", "finanzen", "imkerei", "spenden"}},
		{"2026.12.6 to HEAD", nil, catalogFour, []string{"beitraege", "finanzen", "imkerei", "spenden"}},
		{"2026.12.6 over the takeover release to a later one", later, catalogFour, []string{"beitraege", "finanzen", "imkerei", "spenden"}},
		{"2026.12.5 over the takeover release to a later one", later, catalogFour, []string{"beitraege", "finanzen", "imkerei", "spenden"}},
		{"imkerei by hand", nil, []Installed{catalogFour[0], {ID: "imkerei", Publisher: "vereinos", Digest: foreignDigest}},
			[]string{"beitraege"}},
		{"imkerei of another publisher", later, []Installed{{ID: "imkerei", Publisher: "acme", Digest: imkereiDigest}}, []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			path := filepath.Join(t.TempDir(), "core.db")
			old, err := store.OpenMigrations(ctx, path, migrations(t, 56, nil))
			if err != nil {
				t.Fatal(err)
			}
			for _, id := range []string{"beitraege", "finanzen", "imkerei", "spenden"} {
				addClient(t, old, id, 1)
			}
			old.Close()

			fsys := migrations(t, 9999, nil)
			if tc.extra != nil {
				fsys = migrations(t, 9999, tc.extra)
			}
			st := openStore(t, path, fsys)
			if v, err := st.SchemaVersion(ctx); err != nil || v != store.Latest()+len(tc.extra) {
				t.Fatalf("schema %d, %v", v, err)
			}
			e := newEnv(t, st)
			e.sup = tc.sup
			tk := e.takeover(t)
			if err := tk.Start(ctx); err != nil {
				t.Fatal(err)
			}
			if changed, err := tk.Step(ctx); err != nil || !changed {
				t.Fatalf("step: %v %v", changed, err)
			}
			got := []string{}
			for id, g := range e.grants(t) {
				if gr, ok := g["offline"]; ok && gr.Source == SourceGrandfathered && gr.Publisher == "vereinos" && gr.GrantedBy == "" {
					got = append(got, id)
				}
			}
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("taken over %v, want %v", got, tc.want)
			}
			recs := e.actions(t, ActionGrandfathered)
			if len(recs) != len(tc.want) {
				t.Fatalf("audit %+v", recs)
			}
			for _, r := range recs {
				if r.Actor.Type != audit.ActorSystem || r.Target.Type != "module" || !slices.Contains(tc.want, r.Target.ID) ||
					len(r.Details) != 3 || r.Details["capability"] != "offline" || r.Details["publisher"] != "vereinos" || r.Details["core_version"] != "2027.4.0" {
					t.Fatalf("audit entry %+v", r)
				}
			}
			if g := e.grace(t); g.Done.IsZero() || !slices.Equal(g.Modules, tc.want) {
				t.Fatalf("mark %+v", g)
			}
			// Nothing to consent to: no consent rows, no granted actions.
			if recs := e.actions(t, ActionGranted); len(recs) != 0 {
				t.Fatalf("granted %+v", recs)
			}
			// Effective: the taken over imkerei works offline; the one by hand not.
			m := &manifest.Manifest{ID: "imkerei"}
			eff := Effective(m, e.grants(t)["imkerei"], e.grace(t), e.clk.now())
			if Has(eff, "offline") != slices.Contains(tc.want, "imkerei") {
				t.Fatalf("effective %v", eff)
			}
		})
	}
}

// Migration 0057 on an empty database, and the trigger: the grants go
// with the OIDC client of the module.
func TestMigrationEmptyAndTrigger(t *testing.T) {
	st := openStore(t, filepath.Join(t.TempDir(), "core.db"), store.Migrations())
	addClient(t, st, "acme-lager", 2)
	if _, err := st.DB().Exec(`INSERT INTO module_capability_grants (module_id, capability, publisher, source, granted_at, granted_by)
		VALUES ('acme-lager', 'wasm', 'acme', 'consent', '2027-01-10T08:00:00Z', 'u1')`); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		`INSERT INTO module_capability_grants (module_id, capability, publisher, source, granted_at, granted_by) VALUES ('x', 'camera', 'acme', 'consent', '2027-01-10T08:00:00Z', 'u1')`,
		`INSERT INTO module_capability_grants (module_id, capability, publisher, source, granted_at) VALUES ('x', 'offline', 'acme', 'consent', '2027-01-10T08:00:00Z')`,
		`INSERT INTO module_capability_grants (module_id, capability, publisher, source, granted_at, granted_by) VALUES ('x', 'offline', 'acme', 'grandfathered', '2027-01-10T08:00:00Z', 'u1')`,
		`INSERT INTO capability_grandfathering (id, first_seen_at, grace_until, core_version) VALUES (2, '2027-01-10T08:00:00Z', '2027-01-11T08:00:00Z', 'x')`,
	} {
		if _, err := st.DB().Exec(bad); err == nil {
			t.Errorf("accepted: %s", bad)
		}
	}
	if _, err := st.DB().Exec(`DELETE FROM oidc_clients WHERE id = 'acme-lager'`); err != nil {
		t.Fatal(err)
	}
	e := newEnv(t, st)
	if g := e.grants(t); len(g) != 0 {
		t.Fatalf("grants after the client went: %+v", g)
	}
}

// Criterion 12: the grace period with an artificial clock and a
// supervisor that does not answer.
func TestGracePeriod(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "core.db")
	st := openStore(t, path, store.Migrations())
	for _, id := range []string{"beitraege", "finanzen", "imkerei", "spenden", "chat"} {
		addClient(t, st, id, 1)
	}
	e := newEnv(t, st)
	e.down = true
	tk := e.takeover(t)
	start := e.clk.t

	// (a) First start: the mark with +24 h and grace_started; a restart
	// does not move it.
	if err := tk.Start(ctx); err != nil {
		t.Fatal(err)
	}
	e.clk.t = start.Add(3 * time.Hour)
	if err := e.takeover(t).Start(ctx); err != nil {
		t.Fatal(err)
	}
	g := e.grace(t)
	if !g.FirstSeen.Equal(start) || !g.Until.Equal(start.Add(24*time.Hour)) {
		t.Fatalf("mark %+v", g)
	}
	recs := e.actions(t, ActionGraceStarted)
	if len(recs) != 1 || len(recs[0].Details) != 2 || recs[0].Details["core_version"] != "2027.4.0" || recs[0].Details["grace_until"] != "2027-01-11T08:00:00Z" {
		t.Fatalf("grace_started %+v", recs)
	}

	// (b) Within the period the four keep offline, a fifth not.
	for _, id := range []string{"imkerei", "chat"} {
		eff := Effective(&manifest.Manifest{ID: id}, nil, e.grace(t), e.clk.now())
		if Has(eff, "offline") != (id == "imkerei") {
			t.Fatalf("%s within the period: %v", id, eff)
		}
	}
	if changed, err := tk.Step(ctx); err != nil || changed {
		t.Fatalf("step while down: %v %v", changed, err)
	}

	// (c) After the period without an answer: locked, expired once.
	e.clk.t = start.Add(24 * time.Hour)
	if changed, err := tk.Step(ctx); err != nil || !changed {
		t.Fatalf("step at expiry: %v %v", changed, err)
	}
	e.clk.t = start.Add(26 * time.Hour)
	if changed, err := tk.Step(ctx); err != nil || changed {
		t.Fatalf("step after expiry: %v %v", changed, err)
	}
	if recs := e.actions(t, ActionGraceExpired); len(recs) != 1 || len(recs[0].Details) != 1 || recs[0].Details["grace_until"] != "2027-01-11T08:00:00Z" {
		t.Fatalf("grace_expired %+v", recs)
	}
	g = e.grace(t)
	if !g.Lapsed(e.clk.now()) || g.Expired.IsZero() {
		t.Fatalf("mark %+v", g)
	}
	if eff := Effective(&manifest.Manifest{ID: "imkerei"}, nil, g, e.clk.now()); len(eff) != 0 {
		t.Fatalf("effective after expiry: %v", eff)
	}
	// The clock set back after the expiry (a restored snapshot) does not
	// bring the grace period back, and the expiry is not written again.
	e.clk.t = start.Add(time.Hour)
	if eff := Effective(&manifest.Manifest{ID: "imkerei"}, nil, e.grace(t), e.clk.now()); len(eff) != 0 {
		t.Fatalf("effective with the clock set back: %v", eff)
	}
	if changed, err := tk.Step(ctx); err != nil || changed {
		t.Fatalf("step with the clock set back: %v %v", changed, err)
	}
	e.clk.t = start.Add(26 * time.Hour)

	// (d) The supervisor answers later: catalog modules are taken over,
	// one with a foreign digest stays locked.
	e.down = false
	e.sup = []Installed{catalogFour[0], catalogFour[1], {ID: "imkerei", Publisher: "vereinos", Digest: foreignDigest}, catalogFour[3]}
	if changed, err := tk.Step(ctx); err != nil || !changed {
		t.Fatalf("step when back: %v %v", changed, err)
	}
	g = e.grace(t)
	if g.Lapsed(e.clk.now()) || g.Active(e.clk.now()) || !slices.Equal(g.Modules, []string{"beitraege", "finanzen", "spenden"}) {
		t.Fatalf("mark after the takeover %+v", g)
	}
	grants := e.grants(t)
	if _, ok := grants["imkerei"]["offline"]; ok {
		t.Fatal("imkerei with a foreign digest got offline")
	}
	if eff := Effective(&manifest.Manifest{ID: "spenden"}, grants["spenden"], g, e.clk.now()); !Has(eff, "offline") {
		t.Fatalf("spenden: %v", eff)
	}
	if recs := e.actions(t, ActionGrandfathered); len(recs) != 3 {
		t.Fatalf("grandfathered %+v", recs)
	}
	if recs := e.actions(t, ActionGraceExpired); len(recs) != 1 {
		t.Fatalf("grace_expired again: %+v", recs)
	}
	// Done: no more calls.
	calls := e.calls
	if changed, err := tk.Step(ctx); err != nil || changed || e.calls != calls {
		t.Fatalf("step after done: %v %v, calls %d→%d", changed, err, calls, e.calls)
	}
}

// (e) Answering within the period: no expiry, no hint.
func TestGraceAnsweredInTime(t *testing.T) {
	ctx := context.Background()
	st := openStore(t, filepath.Join(t.TempDir(), "core.db"), store.Migrations())
	addClient(t, st, "imkerei", 1)
	e := newEnv(t, st)
	e.down = true
	tk := e.takeover(t)
	if err := tk.Start(ctx); err != nil {
		t.Fatal(err)
	}
	e.clk.t = e.clk.t.Add(5 * time.Hour)
	_, _ = tk.Step(ctx)
	e.down = false
	e.sup = []Installed{{ID: "imkerei", Publisher: "vereinos", Digest: imkereiDigest}}
	if changed, err := tk.Step(ctx); err != nil || !changed {
		t.Fatalf("step: %v %v", changed, err)
	}
	e.clk.t = e.clk.t.Add(48 * time.Hour)
	if _, err := tk.Step(ctx); err != nil {
		t.Fatal(err)
	}
	if recs := e.actions(t, ActionGraceExpired); len(recs) != 0 {
		t.Fatalf("expired %+v", recs)
	}
	if g := e.grace(t); g.Lapsed(e.clk.now()) || g.Active(e.clk.now()) {
		t.Fatalf("mark %+v", g)
	}
}

// Criterion 14 (a): nothing ties the takeover to a version of the core or
// a number of a migration; it depends only on the state.
func TestTakeoverNotTiedToVersions(t *testing.T) {
	files := []string{"grandfather.go", "grants.go", "capability.go"}
	version := regexp.MustCompile(`20\d\d\.\d{1,2}\.\d+|\b00\d\d\b|SchemaVersion|schema_migrations|version\.Core|CoreVersion\s*[<>=!]=?`)
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(raw), "\n") {
			code, _, _ := strings.Cut(line, "//")
			if version.MatchString(code) {
				t.Errorf("%s:%d ties to a version or migration: %s", f, i+1, strings.TrimSpace(line))
			}
		}
	}
}
