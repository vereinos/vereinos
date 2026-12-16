package main

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/ingress"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
	"github.com/vereinos/vereinos/core/internal/topbar"
)

// gridIDs returns the module IDs of a top bar answer.
func gridIDs(r reply) []string {
	ids := []string{}
	mods, _ := r.body["modules"].([]any)
	for _, m := range mods {
		e, _ := m.(map[string]any)
		id, _ := e["id"].(string)
		ids = append(ids, id)
	}
	return ids
}

// With the real auth, roles and ingress: the app grid holds the modules
// the ingress serves and the account may see, and only the top bar API
// answers CORS requests of module hosts.
func TestTopbarWiring(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	imkerei := surfaceManifest()
	imkerei.Name = map[string]string{"de": "Imkerei", "en": "Beekeeping"}
	brett := imkereiManifest()
	brett.ID, brett.Name, brett.Provides = "brett", map[string]string{"en": "Notice board"}, manifest.Provides{}
	brett.Ingress = &manifest.Ingress{Port: 3000, Path: "/"}
	// Registered, but without an ingress entry: never in the grid.
	ohne := imkereiManifest()
	ohne.ID, ohne.Provides = "ohne", manifest.Provides{}
	ohne.Ingress = &manifest.Ingress{Port: 3000, Path: "/"}
	for _, m := range []*manifest.Manifest{imkerei, brett, ohne} {
		if _, err := oidc.SetClient(ctx, st, log, cliActor, m, []string{wiredRedirect}, now); err != nil {
			t.Fatal(err)
		}
	}
	labels := map[string]string{}
	for _, id := range []string{"imkerei", "brett"} {
		if labels[id], err = ingress.Set(ctx, st, log, cliActor, id, "http://"+id+":3000", now); err != nil {
			t.Fatal(err)
		}
	}
	c, h, code := newWiredCore(t, st)
	t.Cleanup(c.ingress.Close)

	anon := newBrowser(t, h)
	anon.want(anon.do("GET", topbar.Prefix, nil), http.StatusUnauthorized)

	admin := newBrowser(t, h)
	adminID := admin.setup(code)
	klaus, klausID, _ := invited(t, h, admin, "Klaus")

	r := admin.want(admin.do("GET", topbar.Prefix, nil), http.StatusOK)
	acc, _ := r.body["account"].(map[string]any)
	if acc["displayName"] != "Vorstand" || r.str("coreUrl") != "http://localhost:8300" || r.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("admin answer: %v %v", r.body, r.header)
	}
	// The bell (notify_wiring.go) and the inbox (inbox_wiring.go).
	if counters, ok := r.body["counters"].(map[string]any); !ok || len(counters) != 2 || counters["notifications"] == nil || counters["inbox"] == nil {
		t.Fatalf("counters = %v", r.body["counters"])
	}
	// Sorted by German name: "Imkerei" before "Notice board".
	if ids := gridIDs(r); !slices.Equal(ids, []string{"imkerei", "brett"}) {
		t.Fatalf("admin grid = %v", ids)
	}
	mods, _ := r.body["modules"].([]any)
	if e, _ := mods[0].(map[string]any); e["url"] != "http://"+labels["imkerei"]+".localhost:8300/" {
		t.Fatalf("imkerei entry = %v", e)
	}
	if ids := gridIDs(klaus.want(klaus.do("GET", topbar.Prefix, nil), http.StatusOK)); !slices.Equal(ids, []string{"brett"}) {
		t.Fatalf("grid without module right = %v", ids)
	}
	// The tile "Verwaltung": admin yes, an account without roles no.
	if a, _ := r.body["admin"].(map[string]any); a["url"] != "http://localhost:8300/verwaltung" {
		t.Fatalf("admin tile = %v", r.body["admin"])
	}
	if r := klaus.want(klaus.do("GET", topbar.Prefix, nil), http.StatusOK); r.body["admin"] != nil {
		t.Fatalf("admin tile without rights: %v", r.body["admin"])
	}
	by := audit.Actor{Type: audit.ActorUser, ID: adminID}
	if _, err := c.roles.CreateRole(ctx, by, "imker", "Imker", []access.Right{"imkerei.staende.lesen"}); err != nil {
		t.Fatal(err)
	}
	if err := c.roles.AssignAs(ctx, by, klausID, "imker"); err != nil {
		t.Fatal(err)
	}
	if ids := gridIDs(klaus.want(klaus.do("GET", topbar.Prefix, nil), http.StatusOK)); !slices.Equal(ids, []string{"imkerei", "brett"}) {
		t.Fatalf("grid with module right = %v", ids)
	}
	// A module right opens no administration.
	if r := klaus.want(klaus.do("GET", topbar.Prefix, nil), http.StatusOK); r.body["admin"] != nil {
		t.Fatalf("admin tile with a module right: %v", r.body["admin"])
	}
	me := klaus.want(klaus.do("GET", roles.MeRightsPath, nil), http.StatusOK)
	if me.body["admin"] != false || len(me.body["rights"].([]any)) != 0 {
		t.Fatalf("own rights with a module right: %v", me.body)
	}
	if _, err := c.roles.CreateRole(ctx, by, "leser", "Leser", []access.Right{access.MembersRead}); err != nil {
		t.Fatal(err)
	}
	if err := c.roles.AssignAs(ctx, by, klausID, "leser"); err != nil {
		t.Fatal(err)
	}
	if r := klaus.want(klaus.do("GET", topbar.Prefix, nil), http.StatusOK); r.body["admin"] == nil {
		t.Fatalf("no admin tile with core.members.read: %v", r.body)
	}
	me = klaus.want(klaus.do("GET", roles.MeRightsPath, nil), http.StatusOK)
	if rs, _ := me.body["rights"].([]any); me.body["admin"] != false || len(rs) != 1 || rs[0] != "core.members.read" || me.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("own rights with core.members.read: %v %v", me.body, me.header)
	}
	// Admin holds every core right except core.mcp.use, which only a role
	// that lists it gives.
	if me := admin.want(admin.do("GET", roles.MeRightsPath, nil), http.StatusOK); me.body["admin"] != true || len(me.body["rights"].([]any)) != len(access.CoreRights())-1 ||
		slices.Contains(me.body["rights"].([]any), any(string(access.MCPUse))) {
		t.Fatalf("own rights of admin: %v", me.body)
	}
	anon.want(anon.do("GET", roles.MeRightsPath, nil), http.StatusUnauthorized)

	moduleOrigin := "http://" + labels["imkerei"] + ".localhost:8300"
	fromModule := func(r *http.Request) { r.Header.Set("Origin", moduleOrigin) }
	r = admin.do("GET", topbar.Prefix, nil, fromModule)
	if r.status != http.StatusOK || r.header.Get("Access-Control-Allow-Origin") != moduleOrigin || r.header.Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("topbar from module: %d %v", r.status, r.header)
	}
	if r.body["admin"] == nil {
		t.Fatalf("no admin tile from a module origin: %v", r.body)
	}
	for _, path := range []string{members.Prefix, "/api/v1/auth/status", "/api/v1/roles", roles.MeRightsPath} {
		for _, method := range []string{"GET", "OPTIONS"} {
			r := admin.do(method, path, nil, fromModule, func(r *http.Request) { r.Header.Set("Access-Control-Request-Method", "GET") })
			for k := range r.header {
				if strings.HasPrefix(k, "Access-Control-") {
					t.Errorf("%s %s from a module origin: header %s", method, path, k)
				}
			}
		}
	}
	admin.want(admin.do("POST", topbar.Prefix, nil), http.StatusMethodNotAllowed)
}

// With the real auth: the top bar from a module (foreign Origin,
// Sec-Fetch-Site same-site) answers with CORS headers but does not extend
// the core session; the core's own request (same-origin) does.
func TestTopbarActivity(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	m := imkereiManifest()
	m.Ingress = &manifest.Ingress{Port: 3000, Path: "/"}
	if _, err := oidc.SetClient(ctx, st, log, cliActor, m, []string{wiredRedirect}, now); err != nil {
		t.Fatal(err)
	}
	label, err := ingress.Set(ctx, st, log, cliActor, "imkerei", "http://imkerei:3000", now)
	if err != nil {
		t.Fatal(err)
	}
	c, h, code := newWiredCore(t, st)
	t.Cleanup(c.ingress.Close)
	admin := newBrowser(t, h)
	adminID := admin.setup(code)

	// Half an hour without activity: the next activity moves last_seen_at.
	earlier := now.Add(-30 * time.Minute).UTC().Format(time.RFC3339)
	if _, err := st.DB().ExecContext(ctx, `UPDATE sessions SET last_seen_at = ? WHERE account_id = ?`, earlier, adminID); err != nil {
		t.Fatal(err)
	}
	lastSeen := func() string {
		t.Helper()
		var s string
		if err := st.DB().QueryRowContext(ctx, `SELECT last_seen_at FROM sessions WHERE account_id = ?`, adminID).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	moduleOrigin := "http://" + label + ".localhost:8300"
	r := admin.do("GET", topbar.Prefix, nil, func(r *http.Request) {
		r.Header.Set("Origin", moduleOrigin)
		r.Header.Set("Sec-Fetch-Site", "same-site")
	})
	if r.status != http.StatusOK || r.header.Get("Access-Control-Allow-Origin") != moduleOrigin {
		t.Fatalf("topbar from module: %d %v", r.status, r.header)
	}
	if got := lastSeen(); got != earlier {
		t.Fatalf("topbar from module moved last_seen_at from %s to %s", earlier, got)
	}
	admin.want(admin.do("GET", topbar.Prefix, nil, func(r *http.Request) {
		r.Header.Del("Origin")
		r.Header.Set("Sec-Fetch-Site", "same-origin")
	}), http.StatusOK)
	if got := lastSeen(); got == earlier {
		t.Fatal("topbar from the core left last_seen_at")
	}
}
