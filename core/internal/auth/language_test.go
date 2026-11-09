package auth

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestLanguageAPI(t *testing.T) {
	e := newEnv(t)
	cookie, id := e.setup()
	h := NewLanguageHandler(e.svc)
	put := func(body string, mods ...func(*http.Request)) response {
		t.Helper()
		return e.send(h, http.MethodPut, LanguagePath, body, append([]func(*http.Request){withCookie(cookie), jsonBody}, mods...)...)
	}
	get := func() any {
		t.Helper()
		r := e.send(h, http.MethodGet, LanguagePath, nil, withCookie(cookie))
		wantStatus(t, r, http.StatusOK, "")
		if r.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("Cache-Control %q", r.Header().Get("Cache-Control"))
		}
		v, ok := r.body["language"]
		if !ok {
			t.Fatalf("no language in %s", r.Body)
		}
		return v
	}

	if got := get(); got != nil {
		t.Fatalf("new account: language %v, want null", got)
	}
	for _, tc := range []struct {
		name   string
		body   string
		status int
		code   string
		want   any
	}{
		{"de", `{"language":"de"}`, http.StatusNoContent, "", "de"},
		{"zh-Hans", `{"language":"zh-Hans"}`, http.StatusNoContent, "", "zh-Hans"},
		{"null", `{"language":null}`, http.StatusNoContent, "", nil},
		{"en", `{"language":"en"}`, http.StatusNoContent, "", "en"},
		{"unknown code", `{"language":"xx"}`, http.StatusBadRequest, "invalid", "en"},
		{"upper case", `{"language":"DE"}`, http.StatusBadRequest, "invalid", "en"},
		{"region", `{"language":"de-DE"}`, http.StatusBadRequest, "invalid", "en"},
		{"empty string", `{"language":""}`, http.StatusBadRequest, "invalid_body", "en"},
		{"number", `{"language":1}`, http.StatusBadRequest, "invalid_body", "en"},
		{"array", `{"language":["de"]}`, http.StatusBadRequest, "invalid_body", "en"},
		{"missing field", `{}`, http.StatusBadRequest, "invalid_body", "en"},
		{"empty body", ``, http.StatusBadRequest, "invalid_body", "en"},
		{"unknown field", `{"language":"de","x":1}`, http.StatusBadRequest, "invalid_body", "en"},
		{"two objects", `{"language":"de"}{"language":"fr"}`, http.StatusBadRequest, "invalid_body", "en"},
		{"not an object", `"de"`, http.StatusBadRequest, "invalid_body", "en"},
		{"over 1 KiB", `{"language":"de"}` + strings.Repeat(" ", 1024), http.StatusBadRequest, "invalid_body", "en"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := put(tc.body)
			wantStatus(t, r, tc.status, tc.code)
			if got := get(); got != tc.want {
				t.Fatalf("language %v, want %v", got, tc.want)
			}
		})
	}
	// Exactly 1 KiB is still fine.
	body := `{"language":"fr"}`
	wantStatus(t, put(body+strings.Repeat(" ", 1024-len(body))), http.StatusNoContent, "")
	if got := get(); got != "fr" {
		t.Fatalf("language %v, want fr", got)
	}

	t.Run("without session", func(t *testing.T) {
		wantStatus(t, e.send(h, http.MethodGet, LanguagePath, nil), http.StatusUnauthorized, "unauthenticated")
		wantStatus(t, e.send(h, http.MethodPut, LanguagePath, `{"language":"de"}`, jsonBody), http.StatusUnauthorized, "unauthenticated")
	})
	t.Run("foreign origin", func(t *testing.T) {
		foreign := func(r *http.Request) { r.Header.Set("Origin", "https://imkerei-k7m2qx9a.verein.example") }
		r := put(`{"language":"de"}`, foreign)
		wantStatus(t, r, http.StatusForbidden, "forbidden_origin")
		if r.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatal("CORS header on a foreign origin")
		}
		crossSite := func(r *http.Request) {
			r.Header.Del("Origin")
			r.Header.Set("Sec-Fetch-Site", "same-site")
		}
		wantStatus(t, put(`{"language":"de"}`, crossSite), http.StatusForbidden, "forbidden_origin")
		if got := get(); got != "fr" {
			t.Fatalf("language %v after refused writes, want fr", got)
		}
	})
	t.Run("not JSON", func(t *testing.T) {
		text := func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }
		wantStatus(t, put(`{"language":"de"}`, text), http.StatusUnsupportedMediaType, "unsupported_media_type")
	})
	t.Run("other method", func(t *testing.T) {
		r := e.send(h, http.MethodDelete, LanguagePath, nil, withCookie(cookie))
		wantStatus(t, r, http.StatusMethodNotAllowed, "")
		if r.Header().Get("Allow") != "GET, HEAD, PUT" {
			t.Fatalf("Allow %q", r.Header().Get("Allow"))
		}
	})
	t.Run("other path", func(t *testing.T) {
		wantStatus(t, e.send(h, http.MethodGet, LanguagePath+"/x", nil, withCookie(cookie)), http.StatusNotFound, "not_found")
	})

	acc, err := e.svc.Account(context.Background(), id)
	if err != nil || acc.Language != "fr" {
		t.Fatalf("Account: %q, %v", acc.Language, err)
	}
	// A personal setting: no audit entry, nothing in the log.
	for _, a := range e.actions() {
		if strings.Contains(a, "language") {
			t.Errorf("audit entry %q", a)
		}
	}
	if strings.Contains(e.logs.String(), "zh-Hans") {
		t.Errorf("log names a language: %s", e.logs)
	}
}

func TestSetLanguage(t *testing.T) {
	e := newEnv(t)
	_, id := e.setup()
	ctx := context.Background()
	for _, tc := range []struct {
		code string
		want error
	}{
		{"de", nil},
		{"", nil},
		{"xx", ErrInvalidLanguage},
		{"De", ErrInvalidLanguage},
	} {
		if err := e.svc.SetLanguage(ctx, id, tc.code); err != tc.want {
			t.Errorf("SetLanguage(%q) = %v, want %v", tc.code, err, tc.want)
		}
	}
	if err := e.svc.SetLanguage(ctx, "00000000-0000-4000-8000-000000000099", "de"); err != ErrNotFound {
		t.Fatalf("unknown account: %v", err)
	}
}

func jsonBody(r *http.Request) { r.Header.Set("Content-Type", "application/json") }
