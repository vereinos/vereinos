package main

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestCorePage(t *testing.T) {
	mod := newFakeModule(t)
	h := newCore(t, mod, "").Handler()
	for _, path := range []string{"/", "/konto/sicherheit", "/konto/meine-daten", "/anmelden", "/verwaltung/loeschungen"} {
		for _, tc := range []struct {
			accept, lang, text string
		}{
			{"", "de", "Testumgebung: Hier wäre der Kern des Vereins"},
			{"de-DE,de;q=0.9", "de", "Zurück zum Modul"},
			{"en", "en", "Test environment: the association&#39;s core would be here"},
			{"fr, en-GB;q=0.8, de;q=0.5", "en", "Back to the module"},
			{"fr", "de", "Zurück zum Modul"},
		} {
			resp := do(t, h, http.MethodGet, PublicURL+path, nil, func(r *http.Request) {
				if tc.accept != "" {
					r.Header.Set("Accept-Language", tc.accept)
				}
			})
			body, _ := io.ReadAll(resp.Body)
			page := string(body)
			if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "text/html; charset=utf-8" {
				t.Fatalf("%s: %d %q", path, resp.StatusCode, resp.Header.Get("Content-Type"))
			}
			if got := resp.Header.Get("Content-Security-Policy"); got != corePageCSP {
				t.Errorf("%s: CSP %q", path, got)
			}
			for _, want := range []string{`<html lang="` + tc.lang + `">`, `<a href="` + moduleURL + `/">`, tc.text} {
				if !strings.Contains(page, want) {
					t.Errorf("%s, Accept-Language %q: page lacks %s:\n%s", path, tc.accept, want, page)
				}
			}
			for _, banned := range []string{"<script", "style"} {
				if strings.Contains(page, banned) {
					t.Errorf("%s: page has %s", path, banned)
				}
			}
		}
	}
	if n := mod.calls.Load(); n != 0 {
		t.Fatalf("the module got %d requests", n)
	}
}

// Only the paths the top bar links to get the page; other paths on the core
// host and unknown module hosts keep their 404.
func TestCorePageOnlyForBarLinks(t *testing.T) {
	h := newCore(t, newFakeModule(t), "").Handler()
	for _, target := range []string{
		PublicURL + "/gibtsnicht",
		PublicURL + "/kontox",
		PublicURL + "/anmelden/weiter",
		PublicURL + "/api/v1/unknown",
		"http://kasse-test2345.localhost:8399/",
		"http://kasse-test2345.localhost:8399/konto/sicherheit",
	} {
		if resp := do(t, h, http.MethodGet, target, nil, nil); resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", target, resp.StatusCode)
		}
	}
	if resp := do(t, h, http.MethodPost, PublicURL+"/anmelden", nil, nil); resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST /anmelden: %d, want 405", resp.StatusCode)
	}
}

func TestPageLanguage(t *testing.T) {
	for header, want := range map[string]string{
		"":                        "de",
		"en":                      "en",
		"EN-us":                   "en",
		"de":                      "de",
		"en;q=0.5, de":            "de",
		"de;q=0.4, en;q=0.6":      "en",
		"en;q=0":                  "de",
		"en;q=abc":                "de",
		"en;q=2":                  "de",
		"fr, it":                  "de",
		"*":                       "de",
		"en, de":                  "en",
		" en-GB ; q=0.9 ,de;q=.8": "en",
	} {
		if got := pageLanguage(header); got != want {
			t.Errorf("pageLanguage(%q) = %q, want %q", header, got, want)
		}
	}
}
