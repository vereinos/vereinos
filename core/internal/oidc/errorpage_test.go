package oidc

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A browser that cannot go back to the module gets a readable page, not
// JSON, and is not redirected; other clients keep the JSON error.
func TestAuthorizeErrorPage(t *testing.T) {
	e := newEnv(t)
	for _, tc := range []struct {
		name, accept, client, redirect string
		html                           bool
		code, text                     string
	}{
		{"browser, unknown client", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.8", "fremd", imkereiRedirect, true, "invalid_client", "nicht richtig eingerichtet"},
		{"browser, foreign redirect_uri", "text/html", "imkerei", "https://evil.example/cb", true, "invalid_redirect_uri", "not set up correctly"},
		{"api client", "application/json", "fremd", imkereiRedirect, false, "invalid_client", ""},
		{"no accept", "", "fremd", imkereiRedirect, false, "invalid_client", ""},
		{"wildcard only", "*/*", "fremd", imkereiRedirect, false, "invalid_client", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := authParams("imkerei")
			q.Set("client_id", tc.client)
			q.Set("redirect_uri", tc.redirect)
			r := httptest.NewRequest("GET", AuthorizePath+"?"+q.Encode(), nil)
			r.Header.Set("X-Test-Account", accMember)
			if tc.accept != "" {
				r.Header.Set("Accept", tc.accept)
			}
			rec := e.serve(r)
			if rec.Code != http.StatusBadRequest || rec.Header().Get("Location") != "" {
				t.Fatalf("authorize: %d, Location %q", rec.Code, rec.Header().Get("Location"))
			}
			body := rec.Body.String()
			if !tc.html {
				if body := decodeJSON(t, rec.Body); body["error"] != tc.code {
					t.Fatalf("error = %v, want %s", body["error"], tc.code)
				}
				return
			}
			h := rec.Header()
			if !strings.HasPrefix(h.Get("Content-Type"), "text/html") || !strings.Contains(h.Get("Content-Security-Policy"), "default-src 'self'") {
				t.Fatalf("headers = %v", h)
			}
			for _, want := range []string{tc.text, "<code>" + tc.code + "</code>", `lang="de"`, `lang="en"`} {
				if !strings.Contains(body, want) {
					t.Errorf("page lacks %q:\n%s", want, body)
				}
			}
			for _, bad := range []string{"style", "<script", "evil.example"} {
				if strings.Contains(body, bad) {
					t.Errorf("page contains %q", bad)
				}
			}
		})
	}
}
