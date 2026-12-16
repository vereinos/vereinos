package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/club"
	"github.com/vereinos/vereinos/core/internal/dataexport"
	"github.com/vereinos/vereinos/core/internal/guests"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/routes"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// guestEnv is vos-core with an admin who is a member and a guest of it,
// signed in through the real handler.
type guestEnv struct {
	c      *core
	h      http.Handler
	admin  *browser
	guest  *browser
	member string
}

func newGuestEnv(t *testing.T) *guestEnv {
	t.Helper()
	c, h, code := newWiredCore(t, storetest.New(t))
	e := &guestEnv{c: c, h: h, admin: newBrowser(t, h), guest: newBrowser(t, h)}
	e.admin.setup(code)
	e.member = e.admin.want(e.admin.do("POST", members.Prefix+"/self", map[string]string{"given_name": "Erika", "family_name": "Vorstand", "joined_on": "2020-01-01"}), http.StatusCreated).str("id")
	// Off by default.
	if r := e.admin.do("POST", guests.HelpersPrefix+"/invites", map[string]string{}); r.status != http.StatusConflict || r.str("error") != "guests_disabled" {
		t.Fatalf("invite with guests off: %d %v", r.status, r.body)
	}
	e.admin.want(e.admin.do("PUT", club.Prefix, map[string]any{"guests_enabled": true}), http.StatusOK)
	link := e.admin.want(e.admin.do("POST", guests.HelpersPrefix+"/invites", map[string]string{"label": "Schwager Tom"}), http.StatusCreated).str("link")
	token, ok := strings.CutPrefix(link, e.admin.origin+guests.PagePath+"#")
	if !ok {
		t.Fatalf("link %q", link)
	}
	r := e.guest.want(e.guest.do("POST", auth.Prefix+"/guest-link/accept", map[string]string{"token": token, "display_name": "Tom"}), http.StatusOK)
	if acc, _ := r.body["account"].(map[string]any); acc["kind"] != "guest" || e.guest.cookie == nil {
		t.Fatalf("accept: %v", r.body)
	}
	return e
}

// requestPath turns a mux pattern into a path (see auth.pathOf).
func requestPath(pattern string) string {
	var out []string
	for _, seg := range strings.Split(pattern, "/") {
		switch {
		case seg == "{$}":
			continue
		case strings.HasPrefix(seg, "{"):
			seg = "00000000-0000-4000-8000-000000000001"
		}
		out = append(out, seg)
	}
	p := strings.Join(out, "/")
	if strings.HasSuffix(p, "/") {
		p += "x"
	}
	return p
}

// guestAllowlist returns the entry of auth.GuestRoutes a request with
// method and path reaches, "" for none: a mount without method (prefix/)
// leads to the routes of its handler.
func guestAllowlist() func(method, path string) string {
	mux := http.NewServeMux()
	for _, r := range auth.GuestRoutes {
		mux.Handle(r, http.NotFoundHandler())
	}
	return func(method, path string) string {
		_, pattern := mux.Handler(httptest.NewRequest(method, path, nil))
		return pattern
	}
}

// Acceptance 10: the cases come from the routes every mux of vos-core
// registered (API, OIDC, terminal, MCP, back channel). Off the allowlist
// (auth.GuestRoutes) a guest gets what a request without session gets, or
// 401/403; on it its session counts. The sign-in API, whose POST requests
// are rate-limited, has its own test of the same kind
// (auth.TestGuestRoutesSignInAPI).
func TestGuestRoutes(t *testing.T) {
	e := newGuestEnv(t)
	anon := newBrowser(t, e.h)
	onList := guestAllowlist()
	checked, allowed := 0, map[string]bool{}
	for _, p := range routes.Patterns() {
		method, path, ok := strings.Cut(p, " ")
		if !ok {
			method, path = "", p
		}
		if strings.HasPrefix(path, auth.Prefix+"/") || path == auth.Prefix || strings.HasPrefix(path, "/routes-test") {
			continue
		}
		methods := []string{method}
		if method == "" {
			methods = []string{"GET", "POST", "PUT", "PATCH", "DELETE"}
		}
		for _, m := range methods {
			var body any
			if m == http.MethodPost || m == http.MethodPut || m == http.MethodPatch {
				body = map[string]any{}
			}
			target := requestPath(path)
			if route := onList(m, target); route != "" {
				allowed[route] = true
				if m == http.MethodGet {
					// Reading must work; the changing ones are covered below.
					got := e.guest.do(m, target, nil)
					if got.status == http.StatusUnauthorized || got.status == http.StatusForbidden {
						t.Errorf("%s %s on the allowlist: guest got %d %v", m, target, got.status, got.body)
					}
				}
				continue
			}
			checked++
			want := anon.do(m, target, body)
			got := e.guest.do(m, target, body)
			if got.status != want.status && got.status != http.StatusUnauthorized && got.status != http.StatusForbidden {
				t.Errorf("%s %s: guest %d %v, without session %d", m, target, got.status, got.body, want.status)
			}
			if e.guest.cookie == nil {
				t.Fatalf("%s %s ended the guest's session", m, target)
			}
		}
	}
	if checked < 100 {
		t.Fatalf("only %d cases: are the routes recorded?", checked)
	}
	for _, r := range auth.GuestRoutes {
		if !strings.Contains(r, auth.Prefix+"/") && !allowed[r] && !slices.Contains(routes.Patterns(), r) {
			t.Errorf("%s on the allowlist but not registered", r)
		}
	}
	// The guest still works on its own routes.
	if r := e.guest.want(e.guest.do("GET", auth.MePath, nil), http.StatusOK); r.str("kind") != "guest" {
		t.Fatalf("me: %v", r.body)
	}
	e.guest.want(e.guest.do("PUT", auth.LanguagePath, map[string]any{"language": "en"}), http.StatusNoContent)
	if r := e.guest.want(e.guest.do("GET", guests.HostsPrefix, nil), http.StatusOK); len(r.body["hosts"].([]any)) != 1 {
		t.Fatalf("hosts: %v", r.body)
	}
}

// A guest is no member and gets none, sees no module and no counters in
// the top bar, and the access reports of guest and host hold
// core/helpers.json; the account says its kind.
func TestGuestWiring(t *testing.T) {
	ctx := context.Background()
	e := newGuestEnv(t)
	e.guest.want(e.guest.do("POST", members.Prefix+"/self", map[string]string{"given_name": "Tom", "family_name": "X", "joined_on": "2020-01-01"}), http.StatusUnauthorized)
	r := e.guest.want(e.guest.do("GET", "/api/v1/topbar", nil), http.StatusOK)
	if mods, _ := r.body["modules"].([]any); len(mods) != 0 || r.body["admin"] != nil {
		t.Fatalf("top bar of a guest: %v", r.body)
	}
	if r := e.admin.want(e.admin.do("GET", guests.HelpersPrefix, nil), http.StatusOK); len(r.body["helpers"].([]any)) != 1 {
		t.Fatalf("helpers: %v", r.body)
	}
	r = e.admin.want(e.admin.do("GET", auth.AccountsPrefix, nil), http.StatusOK)
	ids := map[string]string{}
	for _, a := range r.body["accounts"].([]any) {
		m := a.(map[string]any)
		ids[m["kind"].(string)] = m["id"].(string)
	}
	guestID, adminID := ids["guest"], ids["regular"]
	if guestID == "" || adminID == "" {
		t.Fatalf("kinds %v", ids)
	}
	var helpers dataexport.Section
	for _, s := range exportSections(e.c.st, e.c.inbox, e.c.departments, e.c.groups) {
		if s.Name == "helpers" {
			helpers = s
		}
	}
	if helpers.Collect == nil {
		t.Fatal("no section helpers")
	}
	for _, p := range []dataexport.Person{{AccountID: guestID}, {AccountID: adminID, MemberID: e.member}} {
		data, _, err := helpers.Collect(ctx, p)
		x, ok := data.(*guests.Export)
		if err != nil || !ok || len(x.Helpers)+len(x.Hosts) != 1 {
			t.Fatalf("helpers of %+v: %v %v", p, data, err)
		}
	}
	core, err := exportDirectory{a: e.c.auth, m: e.c.members, r: e.c.roles}.CoreData(ctx, dataexport.Person{AccountID: guestID})
	if err != nil || core.Account == nil || core.Account.Kind != "guest" {
		t.Fatalf("core data of the guest: %+v %v", core, err)
	}

	// GET /gast never uses a link up: the token stays in the fragment.
	link := e.admin.want(e.admin.do("POST", guests.HelpersPrefix+"/invites", map[string]string{}), http.StatusCreated).str("link")
	_, token, _ := strings.Cut(link, "#")
	page := newBrowser(t, e.h)
	page.do("GET", guests.PagePath, nil)
	page.do("GET", guests.PagePath+"?"+token, nil)
	page.want(page.do("POST", auth.Prefix+"/guest-link/peek", map[string]string{"token": token}), http.StatusOK)
}
