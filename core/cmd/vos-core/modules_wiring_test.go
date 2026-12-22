package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/auth"
	"vereinos.org/vereinos/core/internal/ingress"
	"vereinos.org/vereinos/core/internal/manifest"
	"vereinos.org/vereinos/core/internal/modules"
	"vereinos.org/vereinos/core/internal/oidc"
	"vereinos.org/vereinos/core/internal/store/storetest"
)

// supervisorSocket serves body as the answer of vos-supervisor serve on a
// unix socket in a directory with a short path and returns the path.
func supervisorSocket(t *testing.T, body string) string {
	t.Helper()
	base := ""
	if runtime.GOOS != "windows" {
		base = "/tmp"
	}
	dir, err := os.MkdirTemp(base, "vc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "s.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Skipf("no unix sockets here: %v", err)
	}
	srv := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/modules" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, body)
	})}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return path
}

// The module overview through the real handler, roles and ingress: it
// needs core.system.read; without supervisor_socket it lists the modules
// registered in the core, with it those of the supervisor as well.
func TestModulesWiring(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	m := surfaceManifest()
	m.Name = map[string]string{"de": "Imkerei", "en": "Beekeeping"}
	if _, err := oidc.SetClient(ctx, st, log, cliActor, m, []string{wiredRedirect}, time.Now()); err != nil {
		t.Fatal(err)
	}
	label, err := ingress.Set(ctx, st, log, cliActor, "imkerei", "http://imkerei:3000", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	c, h, code := newWiredCore(t, st)
	t.Cleanup(c.ingress.Close)

	anon := newBrowser(t, h)
	anon.want(anon.do("GET", modules.Prefix, nil), http.StatusUnauthorized)

	admin := newBrowser(t, h)
	adminID := admin.setup(code)
	r := admin.want(admin.do("GET", modules.Prefix, nil), http.StatusOK)
	mods, _ := r.body["modules"].([]any)
	if r.str("supervisor") != modules.SupervisorOff || len(mods) != 1 {
		t.Fatalf("without supervisor: %v", r.body)
	}
	e, _ := mods[0].(map[string]any)
	if e["id"] != "imkerei" || e["managed"] != false || e["sign_in"] != true || e["state"] != modules.StateUnknown ||
		e["url"] != "http://"+label+".localhost:8300/" || e["disturbed"] != false || e["version"] != "2026.10.0" {
		t.Fatalf("imkerei: %v", e)
	}

	member, accountID, _ := invited(t, h, admin, "Klaus")
	by := audit.Actor{Type: audit.ActorUser, ID: adminID}
	if _, err := c.roles.CreateRole(ctx, by, "vorstand", "Vorstand", []access.Right{access.ClubWrite}); err != nil {
		t.Fatal(err)
	}
	if err := c.roles.AssignAs(ctx, by, accountID, "vorstand"); err != nil {
		t.Fatal(err)
	}
	member.want(member.do("GET", modules.Prefix, nil), http.StatusForbidden)
	admin.want(admin.do("POST", modules.Prefix, map[string]any{}), http.StatusMethodNotAllowed)

	// With supervisor_socket: managed modules with state and resources.
	c.supervisorSocket = supervisorSocket(t, `{"modules":[
		{"id":"imkerei","name":{"de":"Imkerei","en":"Beekeeping"},"version":"2026.10.0","installed_at":"2026-10-23T10:00:00Z",
		 "database":"","state":"running","health":"","db_state":"","db_health":"",
		 "resources":{"memory_limit_mb":64,"cpu_limit":0.5,"memory_used_bytes":1048576,"cpu_percent":0.5}},
		{"id":"kasse","name":{"en":"Till"},"version":"2026.10.1","installed_at":"2026-10-24T10:00:00Z",
		 "database":"postgres","state":"exited","health":"","db_state":"exited","db_health":"",
		 "resources":{"memory_limit_mb":384,"cpu_limit":1.5,"memory_used_bytes":0,"cpu_percent":0}}]}`)
	if admin.h, _, err = newHandler(c); err != nil {
		t.Fatal(err)
	}
	r = admin.want(admin.do("GET", modules.Prefix, nil), http.StatusOK)
	mods, _ = r.body["modules"].([]any)
	if r.str("supervisor") != modules.SupervisorOK || len(mods) != 2 {
		t.Fatalf("with supervisor: %v", r.body)
	}
	imk, _ := mods[0].(map[string]any)
	kasse, _ := mods[1].(map[string]any)
	if imk["managed"] != true || imk["state"] != modules.StateRunning || imk["sign_in"] != true || imk["resources"] == nil {
		t.Fatalf("imkerei: %v", imk)
	}
	if kasse["id"] != "kasse" || kasse["managed"] != true || kasse["state"] != modules.StateStopped || kasse["sign_in"] != false || kasse["url"] != nil {
		t.Fatalf("kasse: %v", kasse)
	}

	// A socket nobody listens on: unavailable, not an error.
	c.supervisorSocket = filepath.Join(filepath.Dir(c.supervisorSocket), "gone.sock")
	if admin.h, _, err = newHandler(c); err != nil {
		t.Fatal(err)
	}
	if r = admin.want(admin.do("GET", modules.Prefix, nil), http.StatusOK); r.str("supervisor") != modules.SupervisorUnavailable {
		t.Fatalf("socket gone: %v", r.body)
	}
}

// catalogManifest is the catalog manifest of imkerei the fake serves,
// without the whitespace around it, as vos-supervisor serves it.
func catalogManifest(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../internal/supervisor/testdata/imkerei-postgres.json")
	if err != nil {
		t.Fatal(err)
	}
	return bytes.TrimSpace(raw)
}

// imkereiBinding is the body of an install or update of imkerei as the
// catalog of the fake shows it.
func imkereiBinding(t *testing.T) map[string]any {
	t.Helper()
	raw := catalogManifest(t)
	m, err := manifest.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return map[string]any{"version": m.Version, "manifest_sha256": modules.ManifestSHA256(raw), "publisher": modules.PublisherVereinOS}
}

// fakeJobSupervisor answers the catalog, jobs and modules of
// vos-supervisor serve: POST /v1/jobs starts a running job (or answers 409
// while busy), done ends it as failed. installed are the modules
// GET /v1/modules lists; bodies are the bodies of POST /v1/jobs.
type fakeJobSupervisor struct {
	mu        sync.Mutex
	jobs      []map[string]any
	bodies    []map[string]any
	installed []string
	busy      bool
	// manifest is the catalog entry of imkerei, nil for the real one; it
	// may change while the fake serves.
	manifest []byte
	// dir is the directory of the socket; ingress/ is next to it.
	dir string
	// version is the installed version of the modules, "" for
	// 2026.10.0; rollback their way back (nil for none) and previous the
	// manifest of GET /v1/modules/imkerei/previous (nil: 404 no_rollback).
	version  string
	rollback map[string]any
	previous []byte
	// origin is where the installed modules come from ("": not stored).
	origin string
	// digest is the image digest of the installed modules.
	digest string
	// slow delays the answer of GET /v1/modules, as docker stats does.
	slow time.Duration
}

func (f *fakeJobSupervisor) done(code string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.jobs[0]["state"], f.jobs[0]["code"], f.jobs[0]["finished_at"] = "failed", code, "2026-10-26T09:01:00Z"
}

// succeed ends the newest job as succeeded.
func (f *fakeJobSupervisor) succeed() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.jobs[0]["state"], f.jobs[0]["finished_at"] = "succeeded", "2026-10-26T09:01:00Z"
}

func (f *fakeJobSupervisor) set(fn func(f *fakeJobSupervisor)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

// lastBody returns the body of the last POST /v1/jobs.
func (f *fakeJobSupervisor) lastBody() map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.bodies) == 0 {
		return nil
	}
	return f.bodies[len(f.bodies)-1]
}

func (f *fakeJobSupervisor) serve(t *testing.T) string {
	t.Helper()
	base := ""
	if runtime.GOOS != "windows" {
		base = "/tmp"
	}
	dir, err := os.MkdirTemp(base, "vj")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	f.dir = dir
	real := catalogManifest(t)
	path := filepath.Join(dir, "s.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Skipf("no unix sockets here: %v", err)
	}
	srv := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		slow := f.slow
		f.mu.Unlock()
		if r.URL.Path == "/v1/modules" {
			time.Sleep(slow)
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		manifestJSON := f.manifest
		if manifestJSON == nil {
			manifestJSON = real
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/catalog":
			fmt.Fprintf(w, `{"modules":[{"id":"imkerei","name":{"en":"Beekeeping"},"version":"2026.10.0","database":"sqlite","egress":false,
				"ingress":true,"resources":{"memory_mb":384,"cpu":1},"permissions":["core.members.read"],"installed":false,
				"publisher":"vereinos","manifest_sha256":%q,"installed_version":"","update_available":false,"consent":[],
				"image":"ghcr.io/vereinos/vereinos-imkerei","ingress_path":"/","unsupported":[],"previous":null}]}`, modules.ManifestSHA256(manifestJSON))
		case "GET /v1/catalog/imkerei":
			fmt.Fprintf(w, `{"manifest":%s}`, manifestJSON)
		case "GET /v1/jobs":
			_ = json.NewEncoder(w).Encode(map[string]any{"jobs": f.jobs})
		case "GET /v1/modules":
			mods := []map[string]any{}
			version := f.version
			if version == "" {
				version = "2026.10.0"
			}
			for _, id := range f.installed {
				mods = append(mods, map[string]any{"id": id, "name": map[string]string{"en": "Beekeeping"}, "version": version,
					"installed_at": "2026-10-26T09:00:00Z", "database": "", "state": "running", "health": "", "db_state": "", "db_health": "",
					"resources": map[string]any{"memory_limit_mb": 416, "cpu_limit": 1.25, "memory_used_bytes": nil, "cpu_percent": nil},
					"rollback":  f.rollback, "publisher": modules.PublisherVereinOS, "origin": f.origin, "digest": f.digest})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"modules": mods})
		case "GET /v1/modules/imkerei/previous":
			if f.previous == nil {
				w.WriteHeader(http.StatusNotFound)
				fmt.Fprint(w, `{"error":"no_rollback"}`)
				return
			}
			fmt.Fprintf(w, `{"manifest":%s}`, f.previous)
		case "POST /v1/jobs":
			var in map[string]any
			_ = json.NewDecoder(r.Body).Decode(&in)
			f.bodies = append(f.bodies, in)
			if f.busy {
				w.WriteHeader(http.StatusConflict)
				fmt.Fprint(w, `{"error":"busy"}`)
				return
			}
			purge, _ := in["purge"].(bool)
			j := map[string]any{"id": fmt.Sprintf("%032x", len(f.jobs)+1), "action": in["action"], "module": in["module"], "purge": purge,
				"state": "running", "code": "", "started_at": "2026-10-26T09:00:00Z", "finished_at": nil}
			f.jobs = append([]map[string]any{j}, f.jobs...)
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(map[string]any{"job": j})
		default:
			http.NotFound(w, r)
		}
	})}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return path
}

// Installing and removing through the real handler, roles, sessions and
// audit log: core.modules.manage, a fresh confirmation, the entries.
func TestModulesManageWiring(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	c, h, code := newWiredCore(t, st)
	t.Cleanup(c.ingress.Close)
	admin := newBrowser(t, h)
	adminID := admin.setup(code)

	// Without supervisor_socket.
	if r := admin.do("POST", modules.Prefix+"/imkerei/install", imkereiBinding(t)); r.status != http.StatusServiceUnavailable || r.str("error") != "supervisor_off" {
		t.Fatalf("supervisor off: %d %v", r.status, r.body)
	}

	sup := &fakeJobSupervisor{}
	c.supervisorSocket = sup.serve(t)
	var err error
	if h, _, err = newHandler(c); err != nil {
		t.Fatal(err)
	}
	admin.h = h

	// core.system.read shows the modules but does not manage them.
	viewer, viewerID, _ := invited(t, h, admin, "Klaus")
	by := audit.Actor{Type: audit.ActorUser, ID: adminID}
	if _, err := c.roles.CreateRole(ctx, by, "technik", "Technik", []access.Right{access.SystemRead}); err != nil {
		t.Fatal(err)
	}
	if err := c.roles.AssignAs(ctx, by, viewerID, "technik"); err != nil {
		t.Fatal(err)
	}
	viewer.want(viewer.do("GET", modules.Prefix, nil), http.StatusOK)
	for _, path := range []string{modules.CatalogPath, modules.JobsPath} {
		viewer.want(viewer.do("GET", path, nil), http.StatusForbidden)
	}
	viewer.want(viewer.do("POST", modules.Prefix+"/imkerei/install", imkereiBinding(t)), http.StatusForbidden)

	r := admin.want(admin.do("GET", modules.CatalogPath, nil), http.StatusOK)
	if mods, _ := r.body["modules"].([]any); len(mods) != 1 {
		t.Fatalf("catalog: %v", r.body)
	}

	// A stale session needs to confirm first.
	if _, err := c.st.DB().Exec(`UPDATE sessions SET verified_at = ? WHERE account_id = ?`,
		time.Now().Add(-auth.ReauthWindow-time.Minute).UTC().Format(time.RFC3339), adminID); err != nil {
		t.Fatal(err)
	}
	if r := admin.do("POST", modules.Prefix+"/imkerei/install", imkereiBinding(t)); r.status != http.StatusForbidden || r.str("error") != "reauth_required" {
		t.Fatalf("stale: %d %v", r.status, r.body)
	}
	admin.want(admin.ceremony("reauth", nil), http.StatusOK)
	r = admin.want(admin.do("POST", modules.Prefix+"/imkerei/install", imkereiBinding(t)), http.StatusAccepted)
	job, _ := r.body["job"].(map[string]any)
	jobID, _ := job["id"].(string)

	entries := func(action string) []audit.Record {
		t.Helper()
		es, err := c.audit.List(ctx, audit.Filter{Action: action})
		if err != nil {
			t.Fatal(err)
		}
		return es
	}
	if es := entries(modules.ActionInstallRequested); len(es) != 1 || es[0].Actor.ID != adminID || es[0].Target.ID != "imkerei" ||
		es[0].Target.Type != "module" || es[0].Details["purge"] != "false" {
		t.Fatalf("install_requested: %+v", es)
	}
	requested := entries(modules.ActionInstallRequested)[0].Seq
	if es := entries(modules.ActionJobStarted); len(es) != 1 || es[0].Actor.ID != adminID || es[0].Target.ID != "imkerei" ||
		es[0].Details["job"] != jobID || es[0].Details["action"] != "install" || es[0].Details["request"] != strconv.FormatInt(requested, 10) {
		t.Fatalf("job_started: %+v", es)
	}

	admin.want(admin.do("GET", modules.JobsPath, nil), http.StatusOK)
	if es := entries(modules.ActionJobFinished); len(es) != 0 {
		t.Fatalf("job_finished while running: %+v", es)
	}
	sup.done("pull_failed")
	for range 3 {
		admin.want(admin.do("GET", modules.JobsPath, nil), http.StatusOK)
	}
	if es := entries(modules.ActionJobFinished); len(es) != 1 || es[0].Details["result"] != "failed" || es[0].Details["code"] != "pull_failed" ||
		es[0].Details["job"] != jobID || es[0].Actor != by || es[0].Details["reported_by"] != "system" || es[0].Details["requested_by"] != "" {
		t.Fatalf("job_finished: %+v", es)
	}
	// An access request of the account (Art. 15 GDPR) finds the whole job.
	subject, err := c.audit.ListBySubject(ctx, adminID, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{modules.ActionInstallRequested, modules.ActionJobStarted, modules.ActionJobFinished} {
		if !slices.ContainsFunc(subject, func(r audit.Record) bool { return r.Action == action && r.Target.ID == "imkerei" }) {
			t.Fatalf("ListBySubject lacks %s: %+v", action, subject)
		}
	}

	if r := admin.do("POST", modules.Prefix+"/imkerei/remove", map[string]any{"purge": true, "confirm": "Imkerei"}); r.status != http.StatusBadRequest || r.str("error") != "confirm_mismatch" {
		t.Fatalf("wrong confirmation: %d %v", r.status, r.body)
	}
	admin.want(admin.do("POST", modules.Prefix+"/imkerei/remove", map[string]any{"purge": true, "confirm": "imkerei"}), http.StatusAccepted)
	if es := entries(modules.ActionRemoveRequested); len(es) != 1 || es[0].Details["purge"] != "true" {
		t.Fatalf("remove_requested: %+v", es)
	}
}

// The suggested roles are taken over from the manifest the core stores
// for the module; a module without client is not installed for them.
func TestInstalledManifest(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	m := surfaceManifest()
	m.Provides.RoleHints = []manifest.RoleHint{{Role: "imker", Name: map[string]string{"de": "Imker", "en": "Beekeeper"}, Rights: m.Provides.Rights[:1]}}
	if _, err := oidc.SetClient(ctx, st, log, cliActor, m, []string{wiredRedirect}, time.Now()); err != nil {
		t.Fatal(err)
	}
	c, _, _ := newWiredCore(t, st)
	t.Cleanup(c.ingress.Close)
	got, err := installedManifest(ctx, c, "imkerei")
	if err != nil {
		t.Fatal(err)
	}
	if h, ok := got.RoleHint("imker"); !ok || h.Name["en"] != "Beekeeper" {
		t.Fatalf("role hints %+v", got.Provides.RoleHints)
	}
	if _, err := installedManifest(ctx, c, "kasse"); !errors.Is(err, modules.ErrNotInstalled) {
		t.Fatalf("kasse: %v", err)
	}
}
