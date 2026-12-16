package auth

import (
	"context"
	"database/sql"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/routes"
)

// guestSession adds a guest account with a device session (the way of
// guest-link/accept) and returns its cookie and ID.
func (e *env) guestSession(ua string) (*http.Cookie, string) {
	e.t.Helper()
	id := newID()
	var token string
	err := e.st.Tx(context.Background(), func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO accounts (id, display_name, created_at, kind) VALUES (?, 'Tom', ?, 'guest')`, id, formatTime(e.clock.now())); err != nil {
			return err
		}
		var err error
		token, _, err = e.svc.createDeviceSessionTx(context.Background(), tx, id, ua)
		return err
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return &http.Cookie{Name: sessionCookie, Value: token}, id
}

// pathOf turns a mux pattern into a request path: wildcards become an
// ID that exists nowhere, a trailing slash gets a segment.
func pathOf(pattern string) string {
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

// GuestCases are the requests derived from mux patterns: every method for
// a pattern without one. allowed reports whether a case is on
// GuestRoutes.
type guestCase struct {
	method, pattern, path string
	allowed               bool
}

func guestCases(patterns []string, keep func(string) bool) []guestCase {
	// A mount without method leads to the routes of its handler: a case
	// is on the list if GuestRoutes matches the request.
	allow := http.NewServeMux()
	for _, r := range GuestRoutes {
		allow.Handle(r, http.NotFoundHandler())
	}
	var out []guestCase
	for _, p := range patterns {
		method, path, ok := strings.Cut(p, " ")
		if !ok {
			method, path = "", p
		}
		if !keep(path) {
			continue
		}
		methods := []string{method}
		if method == "" {
			methods = []string{"GET", "POST", "PUT", "PATCH", "DELETE"}
		}
		for _, m := range methods {
			target := pathOf(path)
			_, route := allow.Handler(httptest.NewRequest(m, target, nil))
			out = append(out, guestCase{method: m, pattern: path, path: target, allowed: route != ""})
		}
	}
	return out
}

// Acceptance 10 for the sign-in API: the cases come from the routes its
// mux registered. A guest gets what a request without session gets (or
// 401/403) everywhere but on GuestRoutes, where its session counts.
func TestGuestRoutesSignInAPI(t *testing.T) {
	e := newEnv(t)
	var guest *http.Cookie
	cases := guestCases(routes.Patterns(), func(p string) bool { return strings.HasPrefix(p, Prefix+"/") })
	if len(cases) < 30 {
		t.Fatalf("only %d cases: the routes of the sign-in API are not recorded", len(cases))
	}
	allowed := 0
	for _, c := range cases {
		var body any
		if c.method == http.MethodPost || c.method == http.MethodPatch {
			body = map[string]any{}
		}
		// A fresh guest session per case: signing out ends the last one.
		guest, _ = e.guestSession("")
		anon := e.send(e.h, c.method, c.path, body)
		got := e.send(e.h, c.method, c.path, body, withCookie(guest))
		if c.allowed {
			allowed++
			// The session counts: no 401 unauthenticated, no 403 but a
			// missing confirmation; errors of the request itself stay.
			if got.str("error") == "unauthenticated" || got.Code == http.StatusForbidden && got.str("error") != "reauth_required" {
				t.Errorf("%s %s: guest refused with %d %s", c.method, c.path, got.Code, got.Body)
			}
			continue
		}
		if got.Code != anon.Code && got.Code != http.StatusUnauthorized && got.Code != http.StatusForbidden {
			t.Errorf("%s %s: guest %d, without session %d", c.method, c.path, got.Code, anon.Code)
		}
	}
	if allowed != 11 {
		t.Errorf("%d cases on the allowlist, want the 11 routes of the sign-in API", allowed)
	}
	// A route off the list did not end the session.
	guest, _ = e.guestSession("")
	wantStatus(t, e.send(e.h, "POST", Prefix+"/cli/code", map[string]any{}, withCookie(guest)), http.StatusUnauthorized, "")
	wantStatus(t, e.send(e.h, "GET", Prefix+"/sessions", nil, withCookie(guest)), http.StatusOK, "")
}

// A route without an entry is closed to guests: Identify and the handler
// helpers refuse a guest's session.
func TestGuestNewRouteClosed(t *testing.T) {
	e := newEnv(t)
	guest, id := e.guestSession("")
	mux := routes.NewMux()
	mux.HandleFunc("GET /api/v1/neu", func(w http.ResponseWriter, r *http.Request) {
		if _, err := e.svc.Identify(r); err != nil {
			writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	wantStatus(t, e.send(mux, "GET", "/api/v1/neu", nil, withCookie(guest)), http.StatusUnauthorized, "")
	r := guestReq(t, "GET", "/", guest)
	if _, err := e.svc.CurrentSession(r); err == nil {
		t.Fatal("CurrentSession accepted a guest")
	}
	p, err := e.svc.IdentifyGuest(guestReq(t, "GET", "/", guest))
	if err != nil || !p.Guest || p.ID != id || p.Fresh {
		t.Fatalf("IdentifyGuest = %+v, %v", p, err)
	}
}

func guestReq(t *testing.T, method, path string, c *http.Cookie) *http.Request {
	t.Helper()
	r, err := http.NewRequest(method, "http://localhost:8300"+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.AddCookie(c)
	return r
}

// CheckSession ends the terminal and module sessions of a guest.
func TestCheckSessionGuest(t *testing.T) {
	e := newEnv(t)
	guest, id := e.guestSession("")
	var sessionID string
	if err := e.st.DB().QueryRow(`SELECT id FROM sessions WHERE account_id = ?`, id).Scan(&sessionID); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.CheckSession(context.Background(), id, sessionID); err != ErrSessionEnded {
		t.Fatalf("CheckSession = %v, want ErrSessionEnded", err)
	}
	tok, err := e.svc.IssueTerminalToken(id, sessionID, "t1", e.clock.now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	r, _ := http.NewRequest("GET", "http://localhost:8300/api/v1/members", nil)
	r.Header.Set("Authorization", "Bearer "+tok)
	if _, err := e.svc.Identify(r.WithContext(WithTerminal(r.Context(), "t1"))); err == nil {
		t.Fatal("terminal session of a guest")
	}
	_ = guest
}

// A guest without factor is never restricted, whatever the counter says,
// and the external sign-in never counts for it.
func TestGuestNotRestricted(t *testing.T) {
	e := newEnv(t)
	guest, id := e.guestSession("")
	if _, err := e.st.DB().Exec(`UPDATE accounts SET factorless_logins = 50 WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	p, err := e.svc.IdentifyGuest(guestReq(t, "GET", "/", guest))
	if err != nil || !p.Guest {
		t.Fatalf("IdentifyGuest = %+v, %v", p, err)
	}
	f := factorState{none: true, logins: 50, guest: true}
	if f.restricted() || !(factorState{none: true, logins: 50}).restricted() {
		t.Fatal("restricted() wrong for a guest")
	}
}

// createDeviceSessionTx has guest-link/accept as its only caller, and
// issueDevice besides it only the passkey sign-in (docs/konzept-gastkonten.md,
// section 3).
func TestDeviceSessionCallers(t *testing.T) {
	callers := map[string][]string{}
	fset := token.NewFileSet()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					if sel, ok := call.Fun.(*ast.SelectorExpr); ok && (sel.Sel.Name == "createDeviceSessionTx" || sel.Sel.Name == "issueDevice") {
						callers[sel.Sel.Name] = append(callers[sel.Sel.Name], fn.Name.Name)
					}
				}
				return true
			})
		}
	}
	if got := callers["createDeviceSessionTx"]; !slices.Equal(got, []string{"AcceptGuestLink"}) {
		t.Errorf("createDeviceSessionTx called from %v", got)
	}
	got := callers["issueDevice"]
	slices.Sort(got)
	if !slices.Equal(got, []string{"LoginFinish", "createDeviceSessionTx"}) {
		t.Errorf("issueDevice called from %v", got)
	}
}

// Acceptance 4: peek reports browsers built into messengers.
func TestInAppBrowser(t *testing.T) {
	for ua, want := range map[string]bool{
		"Mozilla/5.0 (Linux; Android 14) Chrome/130.0 Mobile Safari/537.36 Telegram-Android/11.2": true,
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_0) Mobile/15E148 Instagram 350.0":                  true,
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_0) Mobile/15E148 [FBAN/FBIOS;FBAV/480.0]":          true,
		"Mozilla/5.0 (Linux; Android 14) Chrome/130.0 Mobile Safari/537.36":                       false,
		"": false,
	} {
		if got := inAppBrowser(ua); got != want {
			t.Errorf("inAppBrowser(%q) = %v", ua, got)
		}
	}
}
