package ingress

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

var update = flag.Bool("update", false, "write the golden files of the proxy pages to testdata")

// goldenHome has & and " so that the golden files also show the escaping
// of the link.
const goldenHome = `https://verein.example/?a=1&b="2"`

// goldenCSP is the policy with the hash of pageStyle; it changes only
// with the style.
const goldenCSP = "default-src 'none'; style-src 'sha256-YneXq2IiG7g++n0iet0x/UM/vAhKgUwezkwCMbstTzY='; frame-ancestors 'none'"

// TestPageGolden keeps the pages of the proxy byte for byte as they are;
// the files in testdata were written before the texts moved to the locale
// files.
func TestPageGolden(t *testing.T) {
	for _, tc := range []struct {
		name string
		text pageText
	}{
		{"no_module", pageNoModule},
		{"not_found", pageNotFound},
		{"bad_request", pageBadRequest},
		{"unreachable", pageUnreachable},
		{"timeout", pageTimeout},
		{"open", pageOpen},
		{"too_large", pageTooLarge},
		{"upgrade", pageUpgrade},
		{"busy", pageBusy},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			writePage(rec, httptest.NewRequest("GET", "/", nil), http.StatusNotFound, tc.text, goldenHome)
			if got, want := rec.Header().Get("Content-Security-Policy"), goldenCSP; got != want {
				t.Errorf("Content-Security-Policy = %q, want %q", got, want)
			}
			got := rec.Body.String()
			path := filepath.Join("testdata", "page-"+tc.name+".golden.html")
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
				t.Errorf("page differs from %s:\n%s", path, got)
			}
		})
	}
	t.Run("head", func(t *testing.T) {
		rec := httptest.NewRecorder()
		writePage(rec, httptest.NewRequest("HEAD", "/", nil), http.StatusNotFound, pageNoModule, goldenHome)
		if rec.Code != http.StatusNotFound || rec.Body.Len() != 0 {
			t.Errorf("HEAD: status %d, body %q", rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Content-Security-Policy"); got != goldenCSP {
			t.Errorf("Content-Security-Policy = %q, want %q", got, goldenCSP)
		}
	})
}

// TestPageTextsExist checks every key of the proxy pages in German and
// English, without fallback, and that no built text is empty or keeps a
// placeholder.
func TestPageTextsExist(t *testing.T) {
	keys := []string{"ingress.page.home", "ingress.page.no_module.admin"}
	for _, name := range []string{"no_module", "not_found", "bad_request", "unreachable", "timeout", "open", "too_large", "upgrade", "busy"} {
		keys = append(keys, "ingress.page."+name+".title", "ingress.page."+name+".text")
	}
	for _, key := range keys {
		for _, lang := range []string{"de", "en"} {
			if !i18n.Has(lang, key) {
				t.Errorf("%s.json misses %s", lang, key)
			}
		}
	}
	texts := []string{pageHomeDe, pageHomeEn, pageNoModule.AdminDe, pageNoModule.AdminEn}
	for _, p := range []pageText{pageNoModule, pageNotFound, pageBadRequest, pageUnreachable, pageTimeout, pageOpen, pageTooLarge, pageUpgrade, pageBusy} {
		texts = append(texts, p.TitleDe, p.De, p.TitleEn, p.En)
	}
	for _, s := range texts {
		if s == "" || strings.Contains(s, "{{") {
			t.Errorf("text %q is empty or keeps a placeholder", s)
		}
	}
}
