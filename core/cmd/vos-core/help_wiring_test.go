package main

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/i18n"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
	"github.com/vereinos/vereinos/docs/hilfe"
)

// The built-in help through the full handler: readable without sign-in,
// with the security headers and CSP of the core on every answer.
func TestHelpThroughHandler(t *testing.T) {
	_, h, _ := newWiredCore(t, storetest.New(t))
	anon := newBrowser(t, h)

	for _, lang := range []string{"de", "en"} {
		r := anon.want(anon.do("GET", hilfe.Prefix+"/domain?lang="+lang, nil), http.StatusOK)
		if r.str("lang") != lang || r.str("title") == "" || !strings.Contains(r.str("html"), `id="zertifikat"`) {
			t.Errorf("%s: %v", lang, r.body)
		}
	}
	anon.want(anon.do("GET", hilfe.Prefix+"?lang=en", nil), http.StatusOK)

	// A language without the page gets the English one.
	if r := anon.want(anon.do("GET", hilfe.Prefix+"/domain?lang=fr", nil), http.StatusOK); r.str("lang") != "en" {
		t.Errorf("fr: %v", r.body)
	}

	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", hilfe.Prefix + "/domain", http.StatusOK},
		{"GET", hilfe.Prefix + "/gibtsnicht", http.StatusNotFound},
		{"GET", hilfe.Prefix + "/..%2Fx", http.StatusNotFound},
		{"GET", hilfe.Prefix + "/domain?lang=xx", http.StatusBadRequest},
		{"POST", hilfe.Prefix + "/domain", http.StatusMethodNotAllowed},
	} {
		r := anon.do(tc.method, tc.path, nil)
		if r.status != tc.status {
			t.Errorf("%s %s: status %d, want %d", tc.method, tc.path, r.status, tc.status)
		}
		if csp := r.header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") {
			t.Errorf("%s %s: CSP %q", tc.method, tc.path, csp)
		}
		if r.header.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s %s: security headers missing", tc.method, tc.path)
		}
	}
}

// docs/hilfe may not import core/internal, so it keeps its own copy.
func TestHelpLanguagesMatchCodes(t *testing.T) {
	if !slices.Equal(hilfe.Languages, i18n.Codes) {
		t.Errorf("hilfe.Languages = %v, want i18n.Codes %v", hilfe.Languages, i18n.Codes)
	}
}
