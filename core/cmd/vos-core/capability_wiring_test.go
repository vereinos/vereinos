package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/auth"
	"vereinos.org/vereinos/core/internal/capability"
	"vereinos.org/vereinos/core/internal/config"
	"vereinos.org/vereinos/core/internal/ingress"
	"vereinos.org/vereinos/core/internal/modules"
	"vereinos.org/vereinos/core/internal/store"
	"vereinos.org/vereinos/packaging"
)

// originFixture is an imkerei installed by hand that a person updated from
// the catalog, allowing its offline mode in the calm dialog.
func originFixture(t *testing.T) (f *provisionFixture, serviceWorker func() string) {
	t.Helper()
	f = newProvisionFixture(t)
	// The takeover is over: imkerei has its offline mode only with a grant.
	if _, err := f.c.st.DB().Exec(`INSERT INTO capability_grandfathering (id, first_seen_at, grace_until, core_version, done_at)
		VALUES (1, '2026-01-10T08:00:00Z', '2026-01-11T08:00:00Z', 'test', '2026-01-10T08:30:00Z')
		ON CONFLICT (id) DO UPDATE SET done_at = excluded.done_at`); err != nil {
		t.Fatal(err)
	}
	f.admin.want(f.install(), http.StatusAccepted)
	f.sup.set(func(s *fakeJobSupervisor) { s.installed, s.origin = []string{"imkerei"}, modules.OriginManual })
	f.sup.succeed()
	f.admin.want(f.admin.do("GET", modules.JobsPath, nil), http.StatusOK)
	f.relay(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "worker of the module") })

	old := catalogManifest(t)
	next := bytes.Replace(old, []byte(`"2026.10.0"`), []byte(`"2026.11.0"`), 1)
	next = bytes.Replace(next, []byte(`{`), []byte(`{"contract": 2, "capabilities": ["offline"],`), 1)
	f.sup.set(func(s *fakeJobSupervisor) { s.manifest = next })
	f.admin.want(f.admin.do("POST", modules.Prefix+"/imkerei/update", map[string]any{"version": "2026.11.0", "manifest_sha256": modules.ManifestSHA256(next),
		"publisher": modules.PublisherVereinOS, "capability_consent": []string{"offline"}}), http.StatusAccepted)
	since := time.Now().UTC().Truncate(time.Second).Add(-time.Minute)
	f.sup.set(func(s *fakeJobSupervisor) {
		s.version, s.origin, s.previous = "2026.11.0", modules.OriginCatalog, old
		s.rollback = map[string]any{"kind": "completed", "version": "2026.10.0", "with_data": false,
			"since": since.Format(time.RFC3339), "until": since.Add(7 * 24 * time.Hour).Format(time.RFC3339)}
	})
	f.sup.succeed()
	f.admin.want(f.admin.do("GET", modules.JobsPath, nil), http.StatusOK)

	label, err := ingress.Address(context.Background(), f.c.st, "imkerei")
	if err != nil {
		t.Fatal(err)
	}
	return f, func() string {
		req := httptest.NewRequest("GET", "http://"+label+".localhost:8300/sw.js", nil)
		req.Header.Set("Service-Worker", "script")
		rec := httptest.NewRecorder()
		f.admin.h.ServeHTTP(rec, req)
		return rec.Body.String()
	}
}

func (f *provisionFixture) wantTakenBack(serviceWorker func() string) {
	f.t.Helper()
	if got := serviceWorker(); got == "worker of the module" {
		f.t.Fatal("the ingress still serves the service worker")
	}
	es := f.entries(capability.ActionRevoked)
	if len(es) != 1 || es[0].Details["reason"] != capability.ReasonOriginChanged || es[0].Details["capability"] != "offline" {
		f.t.Fatalf("revoked %+v", es)
	}
}

// "Back to the previous version" to a module installed by hand: what was
// allowed for the version of the catalog goes with the end of the job.
func TestCapabilityGoesWithRollbackToByHand(t *testing.T) {
	f, serviceWorker := originFixture(t)
	if got := serviceWorker(); got != "worker of the module" {
		t.Fatalf("offline mode not allowed after the update: %q", got)
	}
	f.admin.want(f.admin.do("POST", modules.Prefix+"/imkerei/rollback", map[string]any{"version": "2026.10.0"}), http.StatusAccepted)
	f.sup.set(func(s *fakeJobSupervisor) {
		s.version, s.origin, s.rollback, s.previous = "2026.10.0", modules.OriginManual, nil, nil
	})
	f.sup.succeed()
	f.admin.want(f.admin.do("GET", modules.JobsPath, nil), http.StatusOK)
	f.wantTakenBack(serviceWorker)
}

// Replaced by hand on the server while nobody looks: the loop takes the
// permission back and builds the ingress again, also on a server where the
// supervisor needs longer than the pages wait for it.
func TestCapabilityGoesWithinTheInterval(t *testing.T) {
	for _, tc := range []struct {
		name string
		slow time.Duration
	}{{"quick supervisor", 0}, {"slower than the limit of the pages", modules.Timeout + 300*time.Millisecond}} {
		t.Run(tc.name, func(t *testing.T) {
			f, serviceWorker := originFixture(t)
			f.sup.set(func(s *fakeJobSupervisor) { s.origin, s.slow = modules.OriginManual, tc.slow })
			if got := serviceWorker(); got != "worker of the module" {
				t.Fatalf("before the comparison: %q", got)
			}
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() {
				defer close(done)
				f.c.runOrigins(ctx, 10*time.Millisecond)
			}()
			for deadline := time.Now().Add(tc.slow + 5*time.Second); serviceWorker() == "worker of the module" && time.Now().Before(deadline); {
				time.Sleep(10 * time.Millisecond)
			}
			cancel()
			<-done
			f.wantTakenBack(serviceWorker)
		})
	}
}

// startCore runs a core with imkerei installed at the supervisor sup and
// seed in its database until the test ends, and returns its database at the
// first answer and how long that took.
func startCore(t *testing.T, sup *fakeJobSupervisor, seed string) (*store.Store, time.Duration) {
	t.Helper()
	sup.installed = []string{"imkerei"}
	cfg := config.Defaults()
	cfg.Addr, cfg.DataDir, cfg.SupervisorSocket = freeAddr(t), filepath.Join(t.TempDir(), "data"), sup.serve(t)
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(context.Background(), filepath.Join(cfg.DataDir, "core.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if _, err := st.DB().Exec(`INSERT INTO oidc_clients (id, manifest, redirect_uris, secret_sha256, created_at, updated_at) VALUES ('imkerei', '{}', '["http://imkerei.localhost/cb"]', zeroblob(32), '2026-01-10T08:00:00Z', '2026-01-10T08:00:00Z');` + seed); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	errc := make(chan error, 1)
	start := time.Now()
	go func() { errc <- run(ctx, cfg, testKey) }()
	t.Cleanup(func() {
		cancel()
		if err := <-errc; err != nil {
			t.Error(err)
		}
	})
	for ; ; time.Sleep(10 * time.Millisecond) {
		resp, err := http.Get("http://" + cfg.Addr + auth.Prefix + "/status")
		if err == nil {
			resp.Body.Close()
			return st, time.Since(start)
		}
		if time.Since(start) > 20*time.Second {
			t.Fatalf("server not reachable: %v", err)
		}
	}
}

// grantedByTakeover is what the takeover of an earlier start allowed.
const grantedByTakeover = `INSERT INTO module_capability_grants (module_id, capability, publisher, source, origin, granted_at) VALUES ('imkerei', 'offline', 'vereinos', 'grandfathered', 'project', '2026-01-10T08:00:00Z')`

// Replaced by hand while the core was down: the permission is gone when
// the core answers its first request, long before the loop would look.
func TestCapabilityGoesBeforeTheFirstRequest(t *testing.T) {
	st, _ := startCore(t, &fakeJobSupervisor{origin: modules.OriginManual}, grantedByTakeover)
	grants, err := capability.Grants(context.Background(), st.DB())
	if err != nil || len(grants) != 0 {
		t.Fatalf("still allowed at the first request: %+v (%v)", grants, err)
	}
}

// The takeover also succeeds where the supervisor needs longer than the
// pages wait for it, and the core answers requests meanwhile.
func TestTakeoverOnASlowServer(t *testing.T) {
	pub, err := capability.ParsePublished(packaging.PublishedModuleDigests)
	if err != nil {
		t.Fatal(err)
	}
	sup := &fakeJobSupervisor{origin: modules.OriginCatalog, slow: modules.Timeout + 300*time.Millisecond}
	for sup.digest = range pub["imkerei"] {
		break
	}
	st, _ := startCore(t, sup, "")
	ctx := context.Background()
	g, err := capability.ReadGrace(ctx, st.DB())
	if err != nil || !g.Present || !g.Done.IsZero() {
		t.Fatalf("the start waited for the takeover: %+v (%v)", g, err)
	}
	for deadline := time.Now().Add(sup.slow + 10*time.Second); g.Done.IsZero(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("no takeover from the slow supervisor")
		}
		if g, err = capability.ReadGrace(ctx, st.DB()); err != nil {
			t.Fatal(err)
		}
	}
	grants, err := capability.Grants(ctx, st.DB())
	if err != nil || grants["imkerei"]["offline"].Source != capability.SourceGrandfathered {
		t.Fatalf("grants %+v (%v)", grants, err)
	}
}

// With a permission to compare, the start waits modules.Timeout for the
// supervisor and not the longer limit of the takeover and the loop.
func TestStartDoesNotWaitForASlowSupervisor(t *testing.T) {
	slow := modules.Timeout + 7*time.Second
	st, took := startCore(t, &fakeJobSupervisor{origin: modules.OriginCatalog, slow: slow}, grantedByTakeover)
	if took >= slow {
		t.Fatalf("first answer after %v, the supervisor needs %v", took, slow)
	}
	if g, err := capability.ReadGrace(context.Background(), st.DB()); err != nil || !g.Present || !g.Done.IsZero() {
		t.Fatalf("the start waited for the takeover: %+v (%v)", g, err)
	}
}
