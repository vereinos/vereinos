package ui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLang(t *testing.T) {
	for _, tc := range []struct{ header, want string }{
		{"", "de"},
		{"de-DE,de;q=0.9,en;q=0.8", "de"},
		{"en-US,en;q=0.9", "en"},
		{"fr-FR,en;q=0.5,de;q=0.4", "en"},
		{"fr", "de"},
		{"en;q=0,de;q=0.1", "de"},
		{"EN", "en"},
		{"en;q=abc,de;q=0.5", "de"},
		{"de;q=0.5, en;q=0.6", "en"},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		if tc.header != "" {
			r.Header.Set("Accept-Language", tc.header)
		}
		if got := Lang(r); got != tc.want {
			t.Errorf("%q: %s, want %s", tc.header, got, tc.want)
		}
	}
}

// Every page has its texts in every language.
func TestCatalog(t *testing.T) {
	pages := []Page{PageHome, PageSignedOut, PageSignInFailed, PageNotConfigured}
	for _, lang := range Languages {
		for _, p := range pages {
			tx, ok := catalog[lang][p]
			if !ok || tx.Title == "" || tx.Body == "" {
				t.Errorf("%s/%s: missing texts", lang, p)
			}
			if (tx.SignIn == "") != (catalog[Languages[0]][p].SignIn == "") || (tx.SignOut == "") != (catalog[Languages[0]][p].SignOut == "") {
				t.Errorf("%s/%s: buttons differ from %s", lang, p, Languages[0])
			}
		}
		if len(catalog[lang]) != len(pages) {
			t.Errorf("%s: %d pages, want %d", lang, len(catalog[lang]), len(pages))
		}
	}
}

func TestRender(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	Render(w, r, http.StatusOK, PageHome, `<b>Anna</b>`, "")
	body := w.Body.String()
	if !strings.Contains(body, "&lt;b&gt;Anna&lt;/b&gt;") || strings.Contains(body, "<b>Anna") {
		t.Fatalf("name not escaped: %s", body)
	}
	if strings.Contains(body, "<script") || strings.Contains(body, "style") {
		t.Fatalf("page has scripts or styles: %s", body)
	}
	h := w.Header()
	if h.Get("Content-Security-Policy") != "default-src 'self'" || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("headers %v", h)
	}
}
