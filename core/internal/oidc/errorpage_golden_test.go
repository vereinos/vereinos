package oidc

import (
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/i18n"
)

var update = flag.Bool("update", false, "write the golden files of the error page to testdata")

// TestErrorPageGolden keeps the error page byte for byte as it is; the
// files in testdata were written before the texts moved to the locale
// files.
func TestErrorPageGolden(t *testing.T) {
	for _, tc := range []struct{ code, golden string }{
		{"invalid_request", "invalid_request"},
		{"invalid_client", "invalid_client"},
		{"invalid_redirect_uri", "invalid_redirect_uri"},
		{"server_error", "server_error"},
		{"no_such_code", "unknown"},
	} {
		t.Run(tc.golden, func(t *testing.T) {
			r := httptest.NewRequest("GET", AuthorizePath, nil)
			r.Header.Set("Accept", "text/html")
			rec := httptest.NewRecorder()
			AuthorizeError(rec, r, http.StatusBadRequest, tc.code)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d", rec.Code)
			}
			if got, want := rec.Header().Get("Content-Security-Policy"), "default-src 'self'; frame-ancestors 'none'"; got != want {
				t.Errorf("Content-Security-Policy = %q, want %q", got, want)
			}
			got := rec.Body.String()
			path := filepath.Join("testdata", "errorpage-"+tc.golden+".golden.html")
			if *update {
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("error page differs from %s:\n%s", path, got)
			}
		})
	}
}

// TestErrorPageTextsExist checks every key of the error page in German and
// English, without fallback, and that no built text is empty or keeps a
// placeholder.
func TestErrorPageTextsExist(t *testing.T) {
	keys := []string{"oidc.error_page.heading", "oidc.error_page.home", "oidc.error_page.code"}
	for _, key := range errorKeys {
		keys = append(keys, key)
	}
	for _, key := range keys {
		for _, lang := range []string{"de", "en"} {
			if !i18n.Has(lang, key) {
				t.Errorf("%s.json misses %s", lang, key)
			}
		}
	}
	texts := []errorText{errorPageLabels.Heading, errorPageLabels.Home, {De: errorPageLabels.Title, En: errorPageLabels.CodeLabel}}
	for code := range errorKeys {
		texts = append(texts, errorTexts[code])
	}
	for _, text := range texts {
		for _, s := range []string{text.De, text.En} {
			if s == "" || strings.Contains(s, "{{") {
				t.Errorf("text %q is empty or keeps a placeholder", s)
			}
		}
	}
}
