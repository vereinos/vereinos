package oidc

import (
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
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
			authorizeError(rec, r, http.StatusBadRequest, tc.code)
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
