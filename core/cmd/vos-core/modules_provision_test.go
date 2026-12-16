package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/ingress"
	"github.com/vereinos/vereinos/core/internal/modules"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// provisionFixture is a wired core with a fake supervisor and a signed-in
// admin with a fresh session.
type provisionFixture struct {
	t       *testing.T
	c       *core
	sup     *fakeJobSupervisor
	admin   *browser
	adminID string
}

func newProvisionFixture(t *testing.T) *provisionFixture {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the relay sockets are for Linux servers")
	}
	c, h, code := newWiredCore(t, storetest.New(t))
	t.Cleanup(c.ingress.Close)
	admin := newBrowser(t, h)
	adminID := admin.setup(code)
	f := &provisionFixture{t: t, c: c, sup: &fakeJobSupervisor{}, admin: admin, adminID: adminID}
	c.supervisorSocket = f.sup.serve(t)
	f.rebuild()
	return f
}

func (f *provisionFixture) rebuild() {
	f.t.Helper()
	h, _, err := newHandler(f.c)
	if err != nil {
		f.t.Fatal(err)
	}
	f.admin.h = h
}

func (f *provisionFixture) install() reply {
	f.t.Helper()
	return f.admin.do("POST", modules.Prefix+"/imkerei/install", imkereiBinding(f.t))
}

// socketPath is where the core expects the relay of imkerei.
func (f *provisionFixture) socketPath() string {
	return filepath.Join(f.sup.dir, "ingress", "imkerei", "http.sock")
}

// relay serves the module behind the socket of its relay.
func (f *provisionFixture) relay(h http.HandlerFunc) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(f.socketPath()), 0o700); err != nil {
		f.t.Fatal(err)
	}
	ln, err := net.Listen("unix", f.socketPath())
	if err != nil {
		f.t.Fatal(err)
	}
	srv := &http.Server{Handler: h, ReadHeaderTimeout: time.Second}
	go func() { _ = srv.Serve(ln) }()
	f.t.Cleanup(func() { _ = srv.Close() })
}

// moduleGet sends GET path to the module host through the handler.
func (f *provisionFixture) moduleGet(host, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	f.admin.h.ServeHTTP(rec, httptest.NewRequest("GET", "http://"+host+path, nil))
	return rec
}

func (f *provisionFixture) entries(action string) []audit.Record {
	f.t.Helper()
	es, err := f.c.audit.List(context.Background(), audit.Filter{Action: action})
	if err != nil {
		f.t.Fatal(err)
	}
	slices.SortFunc(es, func(a, b audit.Record) int { return int(a.Seq - b.Seq) })
	return es
}

func (f *provisionFixture) overview() map[string]any {
	f.t.Helper()
	r := f.admin.want(f.admin.do("GET", modules.Prefix, nil), http.StatusOK)
	mods, _ := r.body["modules"].([]any)
	for _, m := range mods {
		if e, _ := m.(map[string]any); e["id"] == "imkerei" {
			return e
		}
	}
	return nil
}

var moduleURLPattern = regexp.MustCompile(`^http://(imkerei-[a-z0-9]{8})\.localhost:8300$`)

// Acceptance 5, 6 and 9: install sets up client, address and upstream at
// once, the overview and the module host see it without a restart, and
// remove takes them away again.
func TestModulesInstallReachable(t *testing.T) {
	ctx := context.Background()
	f := newProvisionFixture(t)

	// Busy: neither client nor address.
	f.sup.set(func(s *fakeJobSupervisor) { s.busy = true })
	if r := f.install(); r.status != http.StatusConflict || r.str("error") != "busy" {
		t.Fatalf("busy: %d %v", r.status, r.body)
	}
	if _, err := ingress.Address(ctx, f.c.st, "imkerei"); !errors.Is(err, ingress.ErrNoAddress) {
		t.Fatalf("address after busy: %v", err)
	}
	if clients, err := oidc.ListClients(ctx, f.c.st); err != nil || len(clients) != 0 {
		t.Fatalf("clients after busy: %v %v", clients, err)
	}
	f.sup.set(func(s *fakeJobSupervisor) { s.busy = false })

	r := f.admin.want(f.install(), http.StatusAccepted)
	if _, ok := r.body["sign_in_failed"]; ok {
		t.Fatalf("answer: %v", r.body)
	}
	body := f.sup.lastBody()
	moduleURL, _ := body["module_url"].(string)
	secret, _ := body["client_secret"].(string)
	m := moduleURLPattern.FindStringSubmatch(moduleURL)
	if m == nil || body["issuer"] != "http://localhost:8300" || len(secret) != 43 {
		t.Fatalf("job body: %v", body)
	}
	label := m[1]

	clients, err := oidc.ListClients(ctx, f.c.st)
	if err != nil || len(clients) != 1 || !slices.Equal(clients[0].RedirectURIs, []string{moduleURL + "/callback"}) {
		t.Fatalf("clients: %+v %v", clients, err)
	}
	routes, err := ingress.List(ctx, f.c.st)
	if err != nil || len(routes) != 1 || routes[0].Upstream != "unix:"+f.socketPath() || routes[0].Label != label {
		t.Fatalf("routes: %+v %v", routes, err)
	}

	// Without a restart: the overview, the module host and the rights.
	f.sup.set(func(s *fakeJobSupervisor) { s.installed = []string{"imkerei"} })
	if e := f.overview(); e["url"] != moduleURL+"/" || e["sign_in"] != true || e["managed"] != true {
		t.Fatalf("overview: %v", e)
	}
	f.relay(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "hello "+r.Host) })
	if rec := f.moduleGet(label+".localhost:8300", "/"); rec.Code != http.StatusOK || rec.Body.String() != "hello "+label+".localhost:8300" {
		t.Fatalf("module host: %d %s", rec.Code, rec.Body)
	}
	if claims := signInModuleAt(t, f.admin.h, f.admin, secret, moduleURL+"/callback"); claims["sub"] == nil {
		t.Fatalf("sign-in with the secret of the job: %v", claims)
	}
	by := audit.Actor{Type: audit.ActorUser, ID: f.adminID}
	if _, err := f.c.roles.CreateRole(ctx, by, "imker", "Imker", []access.Right{"imkerei.staende.lesen"}); err != nil {
		t.Fatalf("module right right after install: %v", err)
	}

	// The audit log: request (the busy one came first), job, then client
	// and upstream by the account.
	var seqs []int64
	for _, action := range []string{modules.ActionInstallRequested, modules.ActionJobStarted, oidc.ActionClientSet, ingress.ActionSet} {
		es := f.entries(action)
		want := 1
		if action == modules.ActionInstallRequested {
			want = 2
		}
		if len(es) != want || es[want-1].Actor.ID != f.adminID || es[want-1].Actor.Type != audit.ActorUser {
			t.Fatalf("%s: %+v", action, es)
		}
		seqs = append(seqs, es[want-1].Seq)
	}
	if !slices.IsSorted(seqs) {
		t.Fatalf("order of the entries: %v", seqs)
	}

	// Busy again: the stored secret stays the one the module has.
	f.sup.set(func(s *fakeJobSupervisor) { s.busy = true })
	f.admin.want(f.install(), http.StatusConflict)
	f.sup.set(func(s *fakeJobSupervisor) { s.busy = false })
	signInModuleAt(t, f.admin.h, f.admin, secret, moduleURL+"/callback")
	if a, err := ingress.Address(ctx, f.c.st, "imkerei"); err != nil || a != label {
		t.Fatalf("address after busy: %q %v", a, err)
	}

	f.admin.want(f.admin.do("POST", modules.Prefix+"/imkerei/remove", map[string]any{"purge": false}), http.StatusAccepted)
	if clients, err := oidc.ListClients(ctx, f.c.st); err != nil || len(clients) != 0 {
		t.Fatalf("clients after remove: %+v %v", clients, err)
	}
	if routes, err := ingress.List(ctx, f.c.st); err != nil || len(routes) != 0 {
		t.Fatalf("routes after remove: %+v %v", routes, err)
	}
	if _, err := ingress.Address(ctx, f.c.st, "imkerei"); !errors.Is(err, ingress.ErrNoAddress) {
		t.Fatalf("address after remove: %v", err)
	}
	if rec := f.moduleGet(label+".localhost:8300", "/"); rec.Code != http.StatusNotFound {
		t.Fatalf("module host after remove: %d", rec.Code)
	}
	if es := f.entries(oidc.ActionClientRemove); len(es) != 1 || es[0].Actor.ID != f.adminID {
		t.Fatalf("client_remove: %+v", es)
	}
	if ok, err := f.c.roles.HasRight(ctx, f.adminID, "imkerei.staende.lesen"); err != nil || ok {
		t.Fatalf("right of the removed module: %v %v", ok, err)
	}
	f.sup.set(func(s *fakeJobSupervisor) { s.installed = nil })
	if e := f.overview(); e != nil {
		t.Fatalf("overview after remove: %v", e)
	}

	// A new installation has a new address.
	f.admin.want(f.install(), http.StatusAccepted)
	again := moduleURLPattern.FindStringSubmatch(f.sup.lastBody()["module_url"].(string))
	if again == nil || again[1] == label {
		t.Fatalf("new address %v, old %s", again, label)
	}

	// No entry and no log line holds a secret.
	all, err := f.c.audit.List(ctx, audit.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	newSecret := f.sup.lastBody()["client_secret"].(string)
	for _, e := range all {
		for k, v := range e.Details {
			if strings.Contains(v, secret) || strings.Contains(v, newSecret) {
				t.Fatalf("%s %s holds the secret", e.Action, k)
			}
		}
	}
}

// Acceptance 8: a transaction that fails after 202 answers sign_in_failed
// and leaves neither client nor address.
func TestModulesRegisterFails(t *testing.T) {
	ctx := context.Background()
	f := newProvisionFixture(t)
	if _, err := f.c.st.DB().Exec(`CREATE TRIGGER test_fail BEFORE INSERT ON module_ingress BEGIN SELECT RAISE(ABORT, 'test'); END`); err != nil {
		t.Fatal(err)
	}
	r := f.admin.want(f.install(), http.StatusAccepted)
	if r.body["sign_in_failed"] != true {
		t.Fatalf("answer: %v", r.body)
	}
	if clients, err := oidc.ListClients(ctx, f.c.st); err != nil || len(clients) != 0 {
		t.Fatalf("clients: %+v %v", clients, err)
	}
	if _, err := ingress.Address(ctx, f.c.st, "imkerei"); !errors.Is(err, ingress.ErrNoAddress) {
		t.Fatalf("address: %v", err)
	}
	// Installing again sets it up.
	if _, err := f.c.st.DB().Exec(`DROP TRIGGER test_fail`); err != nil {
		t.Fatal(err)
	}
	if r := f.admin.want(f.install(), http.StatusAccepted); r.body["sign_in_failed"] != nil {
		t.Fatalf("again: %v", r.body)
	}
	if routes, err := ingress.List(ctx, f.c.st); err != nil || len(routes) != 1 {
		t.Fatalf("routes: %+v %v", routes, err)
	}
}

// Acceptance 8: a failed install of a module the supervisor does not run
// takes client and address away exactly once, for the account that asked,
// reported by the system; so does one that gave a running module a new
// secret.
func TestModulesFailedInstallCleansUp(t *testing.T) {
	ctx := context.Background()
	f := newProvisionFixture(t)
	f.admin.want(f.install(), http.StatusAccepted)
	label, err := ingress.Address(ctx, f.c.st, "imkerei")
	if err != nil {
		t.Fatal(err)
	}
	f.sup.done("pull_failed")
	for range 3 {
		f.admin.want(f.admin.do("GET", modules.JobsPath, nil), http.StatusOK)
	}
	es := f.entries(oidc.ActionClientRemove)
	if len(es) != 1 || es[0].Actor != (audit.Actor{Type: audit.ActorUser, ID: f.adminID}) || es[0].Details["reported_by"] != "system" ||
		es[0].Details["job"] == "" || es[0].Details["requested_by"] != "" {
		t.Fatalf("client_remove: %+v", es)
	}
	if fin := f.entries(modules.ActionJobFinished); len(fin) != 1 || fin[0].Seq > es[0].Seq || fin[0].Details["job"] != es[0].Details["job"] {
		t.Fatalf("job_finished: %+v", fin)
	}
	if _, err := ingress.Address(ctx, f.c.st, "imkerei"); !errors.Is(err, ingress.ErrNoAddress) {
		t.Fatalf("address: %v", err)
	}
	if rec := f.moduleGet(label+".localhost:8300", "/"); rec.Code != http.StatusNotFound {
		t.Fatalf("module host: %d", rec.Code)
	}

	// Installed before, in the same version ("Set up" on the card): the
	// job gave the module a new secret and failed, so nobody knows which
	// one it has. The core keeps no client with a secret the module may
	// lack; the card says "not set up" and offers "Set up" again.
	f.admin.want(f.install(), http.StatusAccepted)
	f.sup.set(func(s *fakeJobSupervisor) { s.installed = []string{"imkerei"} })
	if e := f.overview(); e["sign_in"] != true {
		t.Fatalf("before the end of the job: %v", e)
	}
	f.sup.done("update_not_supported")
	f.admin.want(f.admin.do("GET", modules.JobsPath, nil), http.StatusOK)
	if es := f.entries(oidc.ActionClientRemove); len(es) != 2 || es[1].Actor.ID != f.adminID || es[1].Details["reported_by"] != "system" {
		t.Fatalf("client_remove for an installed module: %+v", es)
	}
	if clients, err := oidc.ListClients(ctx, f.c.st); err != nil || len(clients) != 0 {
		t.Fatalf("clients: %+v %v", clients, err)
	}
	if e := f.overview(); e["managed"] != true || e["sign_in"] != false || e["url"] != nil {
		t.Fatalf("overview: %v", e)
	}
}

// Acceptance 7: requests to the proxy go on while the modules reload; an
// unchanged module keeps its breaker. A reload that fails keeps the old
// state, rights and routes alike.
func TestReloadModules(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := oidc.SetClient(ctx, st, log, cliActor, surfaceManifest(), []string{wiredRedirect}, time.Now()); err != nil {
		t.Fatal(err)
	}
	// Nobody listens: every request fails and trips the breaker.
	dead, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	deadURL := "http://" + dead.Addr().String()
	_ = dead.Close()
	label, err := ingress.Set(ctx, st, log, cliActor, "imkerei", deadURL, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	c, h, _ := newWiredCore(t, st)
	t.Cleanup(c.ingress.Close)
	get := func(host string) int {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "http://"+host+".localhost:8300/", nil))
		return rec.Code
	}
	for range 5 {
		get(label)
	}
	if !c.ingress.Disturbed("imkerei") {
		t.Fatal("breaker not open")
	}

	// A second module arrives while requests run.
	var served atomic.Int32
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { served.Add(1) }))
	t.Cleanup(up.Close)
	kasse := surfaceManifest()
	kasse.ID, kasse.Provides.Rights = "kasse", []string{"kasse.buchen"}
	if _, err := oidc.SetClient(ctx, st, log, cliActor, kasse, []string{"https://kasse.verein.example/cb"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	kasseLabel, err := ingress.Set(ctx, st, log, cliActor, "kasse", up.URL, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	stop := make(chan struct{})
	var bad atomic.Int32
	for range 8 {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				switch get(label) {
				case http.StatusServiceUnavailable, http.StatusBadGateway:
				default:
					bad.Add(1)
				}
				switch get(kasseLabel) {
				case http.StatusOK, http.StatusNotFound:
				default:
					bad.Add(1)
				}
			}
		})
	}
	for range 20 {
		if err := c.reloadModules(ctx); err != nil {
			t.Error(err)
		}
	}
	close(stop)
	wg.Wait()
	if bad.Load() != 0 {
		t.Fatalf("%d unexpected answers during the reloads", bad.Load())
	}
	if !c.ingress.Disturbed("imkerei") {
		t.Fatal("the unchanged module lost its breaker")
	}
	if get(kasseLabel) != http.StatusOK || served.Load() == 0 {
		t.Fatal("new module not served")
	}
	if !c.roles.Catalog().Has("kasse.buchen") {
		t.Fatal("rights of the new module missing")
	}

	// Loading fails: the old state stays.
	if _, err := st.DB().Exec(`ALTER TABLE module_ingress RENAME TO module_ingress_away`); err != nil {
		t.Fatal(err)
	}
	if err := oidc.RemoveClient(ctx, st, log, cliActor, "kasse"); err != nil {
		t.Fatal(err)
	}
	if err := c.reloadModules(ctx); err == nil {
		t.Fatal("reload without the ingress table succeeded")
	}
	if get(kasseLabel) != http.StatusOK || !c.roles.Catalog().Has("kasse.buchen") || c.mods.urls()["kasse"] == "" {
		t.Fatal("a failed reload changed the state")
	}
	if _, err := st.DB().Exec(`ALTER TABLE module_ingress_away RENAME TO module_ingress`); err != nil {
		t.Fatal(err)
	}
	if err := c.reloadModules(ctx); err != nil {
		t.Fatal(err)
	}
	if get(kasseLabel) != http.StatusNotFound || c.roles.Catalog().Has("kasse.buchen") || c.mods.urls()["kasse"] != "" {
		t.Fatal("the removed module is still served")
	}

	// A broken entry is left out, the others are served.
	if _, err := oidc.SetClient(ctx, st, log, cliActor, kasse, []string{"https://kasse.verein.example/cb"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if kasseLabel, err = ingress.Set(ctx, st, log, cliActor, "kasse", up.URL, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`UPDATE oidc_clients SET manifest = '{}' WHERE id = 'imkerei'`); err != nil {
		t.Fatal(err)
	}
	if err := c.reloadModules(ctx); err != nil {
		t.Fatal(err)
	}
	if get(label) != http.StatusNotFound || c.roles.Catalog().Has("imkerei.staende.lesen") || get(kasseLabel) != http.StatusOK || !c.roles.Catalog().Has("kasse.buchen") {
		t.Fatal("reload with a broken entry")
	}
}

// An update with consent through the real handler: the client keeps its
// secret and redirect URIs and gets the new manifest only once the job
// succeeded, recorded as the account that asked.
func TestModulesUpdateWithConsent(t *testing.T) {
	ctx := context.Background()
	f := newProvisionFixture(t)
	f.admin.want(f.install(), http.StatusAccepted)
	f.sup.succeed()
	f.admin.want(f.admin.do("GET", modules.JobsPath, nil), http.StatusOK)
	before, err := oidc.ListClients(ctx, f.c.st)
	if err != nil || len(before) != 1 {
		t.Fatalf("clients: %+v %v", before, err)
	}

	updated := bytes.Replace(bytes.Replace(catalogManifest(t), []byte(`"2026.10.0"`), []byte(`"2026.11.0"`), 1),
		[]byte(`"core.ai.use"`), []byte(`"core.mail.send"`), 1)
	f.sup.set(func(s *fakeJobSupervisor) { s.manifest, s.installed = updated, []string{"imkerei"} })
	body := map[string]any{"version": "2026.11.0", "manifest_sha256": modules.ManifestSHA256(updated), "publisher": "vereinos", "consent": []string{"permissions"}}
	f.admin.want(f.admin.do("POST", modules.Prefix+"/imkerei/update", body), http.StatusAccepted)
	if got := f.sup.lastBody()["consent"]; !reflect.DeepEqual(got, []any{"permissions"}) {
		t.Fatalf("job body: %v", f.sup.lastBody())
	}
	if es := f.entries(modules.ActionUpdateConsented); len(es) != 1 || es[0].Actor.ID != f.adminID || es[0].Details["changes"] != "permissions" {
		t.Fatalf("consented: %+v", es)
	}
	// Running: the client keeps the old manifest.
	f.admin.want(f.admin.do("GET", modules.JobsPath, nil), http.StatusOK)
	if cs, _ := oidc.ListClients(ctx, f.c.st); cs[0].Manifest.Version != "2026.10.0" {
		t.Fatalf("applied while running: %+v", cs[0].Manifest)
	}
	f.sup.succeed()
	f.admin.want(f.admin.do("GET", modules.JobsPath, nil), http.StatusOK)
	after, err := oidc.ListClients(ctx, f.c.st)
	if err != nil || len(after) != 1 {
		t.Fatalf("clients: %+v %v", after, err)
	}
	c := after[0]
	if c.Manifest.Version != "2026.11.0" || !slices.Contains(c.Manifest.Permissions, "core.mail.send") ||
		!slices.Equal(c.RedirectURIs, before[0].RedirectURIs) {
		t.Fatalf("client after the update: %+v", c)
	}
	sets := f.entries(oidc.ActionClientSet)
	if len(sets) != 2 || sets[1].Actor.ID != f.adminID || !strings.Contains(sets[1].Details["permissions"], "core.mail.send") {
		t.Fatalf("client_set: %+v", sets)
	}
	var n int
	if err := f.c.st.DB().QueryRow(`SELECT COUNT(*) FROM module_update_consents`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows %d %v", n, err)
	}
	// A module without client: nothing to take over, no error.
	p := provisioner{c: f.c, ingressDir: ingressDirOf(f.c.supervisorSocket)}
	m := c.Manifest
	m.ID, m.Provides.Rights = "ohne", nil
	if err := p.UpdateManifest(ctx, audit.Actor{Type: audit.ActorUser, ID: f.adminID}, m); err != nil {
		t.Fatal(err)
	}
}
