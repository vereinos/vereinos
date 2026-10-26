package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/ingress"
	"codeberg.org/oerm/vereinos/core/internal/modules"
	"codeberg.org/oerm/vereinos/core/internal/oidc"
	"codeberg.org/oerm/vereinos/core/internal/store/storetest"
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
	if admin.h, err = newHandler(c); err != nil {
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
	if admin.h, err = newHandler(c); err != nil {
		t.Fatal(err)
	}
	if r = admin.want(admin.do("GET", modules.Prefix, nil), http.StatusOK); r.str("supervisor") != modules.SupervisorUnavailable {
		t.Fatalf("socket gone: %v", r.body)
	}
}
