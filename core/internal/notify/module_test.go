package notify

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"codeberg.org/oerm/vereinos/core/internal/access"
)

func (e *env) moduleHandler() http.Handler {
	e.t.Helper()
	h, err := NewModuleHandler(e.s, fakeClients{e})
	if err != nil {
		e.t.Fatal(err)
	}
	return h
}

func basic(id, secret string) func(*http.Request) {
	return func(r *http.Request) { r.SetBasicAuth(url.QueryEscape(id), url.QueryEscape(secret)) }
}

func moduleBody(over map[string]any) map[string]any {
	b := map[string]any{
		"to":    map[string]any{"role": "imker"},
		"kind":  "varroa.check",
		"title": map[string]any{"de": "Varroa kontrollieren", "en": "Check for varroa"},
		"text":  map[string]any{"de": "Stand 3"},
		"url":   moduleURL + "staende/3",
		"key":   "varroa-2026-10-25",
	}
	for k, v := range over {
		if v == nil {
			delete(b, k)
		} else {
			b[k] = v
		}
	}
	return b
}

// Acceptance 3: right secret, permission and declared kind → 202; wrong
// secret 401; manifest without the permission 403; unknown kind, too long
// title, javascript: or a foreign host in the link → 400, nothing stored.
func TestModuleEndpoint(t *testing.T) {
	e := newEnv(t)
	h := e.moduleHandler()
	imker, _ := e.account(false)
	blind, _ := e.account(false)
	e.rights[imker] = []access.Right{"imkerei.staende.lesen"}
	e.role("imker", imker, blind)
	auth := basic("imkerei", "secret-imkerei")

	r := serve(t, h, "POST", ModulePath, "", moduleBody(nil), auth)
	if r.status != http.StatusAccepted || len(r.body) != 0 || r.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("send: %d %v", r.status, r.body)
	}
	// Only the account that may see the module gets it.
	if e.count(imker) != 1 || e.count(blind) != 0 {
		t.Fatalf("rows: %d %d", e.count(imker), e.count(blind))
	}
	for k, v := range r.header {
		if strings.HasPrefix(k, "Access-Control-") {
			t.Errorf("CORS header %s: %v", k, v)
		}
	}

	stored := e.count("")
	for _, tc := range []struct {
		name   string
		body   any
		mods   []func(*http.Request)
		status int
		code   string
		field  string
	}{
		{"wrong secret", moduleBody(nil), []func(*http.Request){basic("imkerei", "secret-brett")}, 401, "invalid_client", ""},
		{"unknown client", moduleBody(nil), []func(*http.Request){basic("gibt-es", "secret-gibt-es")}, 401, "invalid_client", ""},
		{"no credentials", moduleBody(nil), nil, 401, "invalid_client", ""},
		{"bearer instead of basic", moduleBody(nil), []func(*http.Request){func(r *http.Request) { r.Header.Set("Authorization", "Bearer x") }}, 401, "invalid_client", ""},
		{"without permission", moduleBody(nil), []func(*http.Request){basic("still", "secret-still")}, 403, "forbidden", ""},
		{"kind of another module", moduleBody(map[string]any{"kind": "posted"}), []func(*http.Request){auth}, 400, "invalid", "kind"},
		{"invalid kind", moduleBody(map[string]any{"kind": "Posted"}), []func(*http.Request){auth}, 400, "invalid", "kind"},
		{"too long title", moduleBody(map[string]any{"title": map[string]any{"de": strings.Repeat("x", 121)}}), []func(*http.Request){auth}, 400, "invalid", "title"},
		{"no title", moduleBody(map[string]any{"title": nil}), []func(*http.Request){auth}, 400, "invalid", "title"},
		{"javascript link", moduleBody(map[string]any{"url": "javascript:alert(1)"}), []func(*http.Request){auth}, 400, "invalid", "url"},
		{"foreign host", moduleBody(map[string]any{"url": "https://evil.example/"}), []func(*http.Request){auth}, 400, "invalid", "url"},
		{"other module host", moduleBody(map[string]any{"url": "https://brett-a1b2c3d4.verein.example/"}), []func(*http.Request){auth}, 400, "invalid", "url"},
		{"no key", moduleBody(map[string]any{"key": nil}), []func(*http.Request){auth}, 400, "invalid", "key"},
		{"no recipient", moduleBody(map[string]any{"to": nil}), []func(*http.Request){auth}, 400, "invalid", "to"},
		{"empty recipient", moduleBody(map[string]any{"to": map[string]any{}}), []func(*http.Request){auth}, 400, "invalid", "to"},
		{"two recipients", moduleBody(map[string]any{"to": map[string]any{"role": "imker", "subject": subject("imkerei", imker)}}), []func(*http.Request){auth}, 400, "invalid", "to"},
		{"account ID as recipient", moduleBody(map[string]any{"to": map[string]any{"account": imker}}), []func(*http.Request){auth}, 400, "invalid_body", ""},
		{"bad subject", moduleBody(map[string]any{"to": map[string]any{"subject": imker}}), []func(*http.Request){auth}, 400, "invalid", "to.subject"},
		{"bad role", moduleBody(map[string]any{"to": map[string]any{"role": "Imker"}}), []func(*http.Request){auth}, 400, "invalid", "to.role"},
		{"source in the body", moduleBody(map[string]any{"source": "brett"}), []func(*http.Request){auth}, 400, "invalid_body", ""},
		{"no json", "kaputt", []func(*http.Request){auth}, 400, "invalid_body", ""},
		{"too large", moduleBody(map[string]any{"key": strings.Repeat("k", 17<<10)}), []func(*http.Request){auth}, 413, "too_large", ""},
		{"not json", moduleBody(nil), []func(*http.Request){auth, func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }}, 415, "unsupported_media_type", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := serve(t, h, "POST", ModulePath, "", tc.body, tc.mods...)
			fields, _ := r.body["fields"].(map[string]any)
			if r.status != tc.status || r.body["error"] != tc.code || (tc.field != "" && fields[tc.field] == nil) {
				t.Fatalf("%d %v", r.status, r.body)
			}
			if tc.status == 401 && r.header.Get("WWW-Authenticate") == "" {
				t.Fatal("401 without WWW-Authenticate")
			}
		})
	}
	if e.count("") != stored {
		t.Fatalf("refused requests stored %d rows", e.count("")-stored)
	}
	// A session cookie does not count.
	r = serve(t, h, "POST", ModulePath, imker, moduleBody(nil), func(r *http.Request) { r.AddCookie(&http.Cookie{Name: "vos_session", Value: "x"}) })
	if r.status != http.StatusUnauthorized {
		t.Fatalf("with a cookie instead of credentials: %d", r.status)
	}
	for _, m := range []string{"GET", "OPTIONS", "PUT"} {
		if r := serve(t, h, m, ModulePath, "", nil, auth); r.status != http.StatusMethodNotAllowed {
			t.Errorf("%s: %d", m, r.status)
		}
	}
	// The logs name the client, never the secret or the content.
	logs := e.logs.String()
	for _, s := range []string{"secret-", "Varroa kontrollieren", imker, "evil.example"} {
		if strings.Contains(logs, s) {
			t.Errorf("logs contain %q:\n%s", s, logs)
		}
	}
	if !strings.Contains(logs, "client=gibt-es") {
		t.Errorf("failed client not logged:\n%s", logs)
	}
}

// Acceptance 4 through the endpoint: the same key twice answers 202 both
// times and stores one row; after 7 days it is new.
func TestModuleIdempotency(t *testing.T) {
	e := newEnv(t)
	h := e.moduleHandler()
	a, _ := e.account(false)
	e.rights[a] = []access.Right{"imkerei.staende.lesen"}
	body := moduleBody(map[string]any{"to": map[string]any{"subject": subject("imkerei", a)}})
	auth := basic("imkerei", "secret-imkerei")
	for range 2 {
		if r := serve(t, h, "POST", ModulePath, "", body, auth); r.status != http.StatusAccepted {
			t.Fatalf("%d %v", r.status, r.body)
		}
	}
	if e.count(a) != 1 {
		t.Fatalf("%d rows after repeat", e.count(a))
	}
	e.now = e.now.Add(KeyTTL)
	if r := serve(t, h, "POST", ModulePath, "", body, auth); r.status != http.StatusAccepted || e.count(a) != 2 {
		t.Fatalf("after 7 days: %d, %d rows", r.status, e.count(a))
	}
}

// Acceptance 5: the subject of another module or of an account that may
// not see the module answers 202 and stores nothing; so do a muted
// account, a locked account and an unknown role.
func TestModuleRecipients(t *testing.T) {
	e := newEnv(t)
	h := e.moduleHandler()
	auth := basic("imkerei", "secret-imkerei")
	seeing, _ := e.account(false)
	blind, _ := e.account(false)
	muted, _ := e.account(false)
	locked, _ := e.account(false)
	for _, a := range []string{seeing, muted, locked} {
		e.rights[a] = []access.Right{"imkerei.staende.lesen"}
	}
	e.mute(muted, "imkerei", "varroa.check")
	e.lock(locked)
	i := 0
	send := func(to map[string]any) {
		t.Helper()
		i++
		r := serve(t, h, "POST", ModulePath, "", moduleBody(map[string]any{"to": to, "key": strings.Repeat("k", i)}), auth)
		if r.status != http.StatusAccepted || len(r.body) != 0 {
			t.Fatalf("%v: %d %v", to, r.status, r.body)
		}
	}
	send(map[string]any{"subject": subject("brett", seeing)})
	send(map[string]any{"subject": subject("imkerei", blind)})
	send(map[string]any{"subject": subject("imkerei", muted)})
	send(map[string]any{"subject": subject("imkerei", locked)})
	send(map[string]any{"subject": strings.Repeat("A", 43)})
	send(map[string]any{"role": "gibt-es-nicht"})
	if e.count("") != 0 || e.keys() != 0 {
		t.Fatalf("%d rows and %d keys stored", e.count(""), e.keys())
	}
	send(map[string]any{"subject": subject("imkerei", seeing)})
	if e.count(seeing) != 1 {
		t.Fatal("the own subject of a seeing account got nothing")
	}

	// A module without provides.rights is seen by everyone.
	e.role("alle", seeing, blind)
	r := serve(t, h, "POST", ModulePath, "", map[string]any{
		"to": map[string]any{"role": "alle"}, "kind": "posted", "title": map[string]any{"de": "Neu"}, "key": "x",
	}, basic("brett", "secret-brett"))
	if r.status != http.StatusAccepted || e.count(blind) != 1 || e.count(seeing) != 2 {
		t.Fatalf("brett: %d, rows %d %d", r.status, e.count(blind), e.count(seeing))
	}
	var source string
	if err := e.st.DB().QueryRow(`SELECT source FROM notifications WHERE account_id = ?`, blind).Scan(&source); err != nil || source != "brett" {
		t.Fatalf("source = %q (%v), want the authenticated module", source, err)
	}
}
