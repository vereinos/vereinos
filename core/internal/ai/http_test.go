package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
)

// rightsAuth grants the rights in rights to its principal; err, if set,
// comes first.
type rightsAuth struct {
	err       error
	rights    []access.Right
	principal access.Principal
}

func (a *rightsAuth) Authorize(_ *http.Request, right access.Right) (access.Principal, error) {
	if a.err != nil {
		return access.Principal{}, a.err
	}
	if !slices.Contains(a.rights, right) {
		return access.Principal{}, access.ErrForbidden
	}
	return a.principal, nil
}

type httpFixture struct {
	*fixture
	auth *rightsAuth
	h    http.Handler
}

func newHTTPFixture(t *testing.T) *httpFixture {
	t.Helper()
	f := &httpFixture{fixture: newFixture(t, Options{}),
		auth: &rightsAuth{rights: []access.Right{access.AIManage}, principal: access.Principal{ID: testActor.ID, Fresh: true}}}
	h, err := NewHandler(f.svc, f.auth)
	if err != nil {
		t.Fatal(err)
	}
	f.h = h
	return f
}

// readMarker is a body that notes whether anyone read it.
type readMarker struct {
	r    io.Reader
	read *atomic.Bool
}

func (m readMarker) Read(p []byte) (int, error) {
	m.read.Store(true)
	return m.r.Read(p)
}

func (f *httpFixture) doBody(method, path string, body io.Reader) *httptest.ResponseRecorder {
	f.t.Helper()
	req := httptest.NewRequest(method, path, body)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	return rec
}

func (f *httpFixture) do(method, path, body string) *httptest.ResponseRecorder {
	f.t.Helper()
	if body == "" {
		return f.doBody(method, path, nil)
	}
	return f.doBody(method, path, strings.NewReader(body))
}

// putBody is a valid setup at baseURL (country local); apiKey is left out
// when it is nil and sent as JSON null when it is "null".
func putBody(baseURL string, apiKey *string) string {
	m := map[string]any{"base_url": baseURL, "model": "test-model", "tasks": []string{TaskImportMapping}, "country": CountryLocal}
	if apiKey != nil {
		if *apiKey == "null" {
			m["api_key"] = nil
		} else {
			m["api_key"] = *apiKey
		}
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func ptr(s string) *string { return &s }

func errorOf(t *testing.T, rec *httptest.ResponseRecorder) (string, map[string]string) {
	t.Helper()
	var e struct {
		Error  string            `json:"error"`
		Fields map[string]string `json:"fields"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil {
		t.Fatalf("body %q: %v", rec.Body, err)
	}
	return e.Error, e.Fields
}

// sealedRow is the stored api_key_enc, nil without a key or a row.
func (f *httpFixture) sealedRow() []byte {
	f.t.Helper()
	var b []byte
	_ = f.st.DB().QueryRow(`SELECT api_key_enc FROM ai_settings WHERE id = 1`).Scan(&b)
	return b
}

func (f *httpFixture) row() string {
	f.t.Helper()
	var base, model string
	var sealed []byte
	if err := f.st.DB().QueryRow(`SELECT base_url, model, api_key_enc FROM ai_settings WHERE id = 1`).Scan(&base, &model, &sealed); err != nil {
		f.t.Fatal(err)
	}
	return base + "|" + model + "|" + hex.EncodeToString(sealed)
}

// Criterion 1: 401 signed out, 403 without core.ai.manage (core.club.write
// is not enough), 403 reauth_required for changes and tests without a
// fresh session; all before the body is read.
func TestHTTPAccess(t *testing.T) {
	requests := []struct{ method, path, body string }{
		{http.MethodGet, Prefix, ""},
		{http.MethodPut, Prefix, putBody("http://llm.lan:8080/v1", ptr(testAPIKey))},
		{http.MethodDelete, Prefix, ""},
		{http.MethodPost, TestPath, "{}"},
	}
	for _, tc := range []struct {
		name   string
		err    error
		rights []access.Right
		fresh  bool
		status int
		code   string
		getOK  bool
	}{
		{name: "signed out", err: access.ErrUnauthenticated, status: http.StatusUnauthorized, code: "unauthenticated"},
		{name: "no right", status: http.StatusForbidden, code: "forbidden", fresh: true},
		{name: "club.write only", rights: []access.Right{access.ClubWrite, access.SystemRead}, fresh: true, status: http.StatusForbidden, code: "forbidden"},
		{name: "not fresh", rights: []access.Right{access.AIManage}, status: http.StatusForbidden, code: "reauth_required", getOK: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newHTTPFixture(t)
			f.auth.err, f.auth.rights, f.auth.principal.Fresh = tc.err, tc.rights, tc.fresh
			for _, r := range requests {
				var read atomic.Bool
				var body io.Reader
				if r.body != "" {
					body = readMarker{strings.NewReader(r.body), &read}
				}
				rec := f.doBody(r.method, r.path, body)
				if rec.Header().Get("Cache-Control") != "no-store" {
					t.Errorf("%s %s: Cache-Control %q", r.method, r.path, rec.Header().Get("Cache-Control"))
				}
				if tc.getOK && r.method == http.MethodGet {
					if rec.Code != http.StatusOK {
						t.Errorf("GET: %d", rec.Code)
					}
					continue
				}
				if rec.Code != tc.status {
					t.Errorf("%s %s: %d, want %d", r.method, r.path, rec.Code, tc.status)
					continue
				}
				if code, _ := errorOf(t, rec); code != tc.code {
					t.Errorf("%s %s: %q, want %q", r.method, r.path, code, tc.code)
				}
				if read.Load() {
					t.Errorf("%s %s: body read before the check", r.method, r.path)
				}
			}
			if _, ok, _ := f.svc.Get(context.Background()); ok {
				t.Error("something was stored")
			}
			if n := f.dials.Load(); n != 0 {
				t.Errorf("%d connections", n)
			}
		})
	}
}

func TestHTTPGetEmpty(t *testing.T) {
	f := newHTTPFixture(t)
	rec := f.do(http.MethodGet, Prefix, "")
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("GET: %d %s", rec.Code, rec.Body)
	}
	if got["configured"] != false || len(got) != 3 {
		t.Errorf("GET = %v", got)
	}
	var lists listsJSON
	_ = json.Unmarshal(rec.Body.Bytes(), &lists)
	if !slices.Equal(lists.AvailableTasks, []string{TaskImportMapping}) {
		t.Errorf("available_tasks = %v", lists.AvailableTasks)
	}
	if !slices.Contains(lists.EEACountries, "DE") || !slices.Contains(lists.EEACountries, "NO") || slices.Contains(lists.EEACountries, "US") ||
		len(lists.EEACountries) != 30 {
		t.Errorf("eea_countries = %v", lists.EEACountries)
	}
}

// Criterion 2 and 7: no answer carries key or seal; api_key_set is right;
// PUT and DELETE are audited with the account.
func TestHTTPSettings(t *testing.T) {
	f := newHTTPFixture(t)
	rec := f.do(http.MethodPut, Prefix, putBody("http://llm.lan:8080/v1/", ptr(testAPIKey)))
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT: %d %s", rec.Code, rec.Body)
	}
	sealed := f.sealedRow()
	if sealed == nil {
		t.Fatal("no key stored")
	}
	bad := f.do(http.MethodPut, Prefix, `{"base_url":"http://203.0.113.7/v1","model":"m","tasks":["import.mapping"],"country":"local","api_key":"`+testAPIKey+`"}`)
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("invalid PUT: %d %s", bad.Code, bad.Body)
	}
	tooLarge := f.do(http.MethodPut, Prefix, `{"api_key":"`+testAPIKey+strings.Repeat("x", maxBody)+`"}`)
	if tooLarge.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("large PUT: %d", tooLarge.Code)
	}
	badJSON := f.do(http.MethodPut, Prefix, `{"api_key":"`+testAPIKey+`",}`)
	if badJSON.Code != http.StatusBadRequest {
		t.Fatalf("bad JSON: %d", badJSON.Code)
	}
	get := f.do(http.MethodGet, Prefix, "")
	for name, r := range map[string]*httptest.ResponseRecorder{"put": rec, "get": get, "invalid": bad, "too large": tooLarge, "bad json": badJSON} {
		body := r.Body.String()
		for _, secret := range []string{testAPIKey, base64.StdEncoding.EncodeToString(sealed), hex.EncodeToString(sealed), `"api_key"`, "api_key_enc"} {
			if strings.Contains(body, secret) {
				t.Errorf("%s answer carries %q: %s", name, secret, body)
			}
		}
	}
	var got settingsJSON
	if err := json.Unmarshal(get.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !got.Configured || !got.APIKeySet || got.KeyUnreadable || got.BaseURL != "http://llm.lan:8080/v1" || got.Kind != KindOpenAI ||
		got.Country != CountryLocal || !slices.Equal(got.Tasks, []string{TaskImportMapping}) || got.UpdatedAt.IsZero() ||
		!slices.Equal(got.AvailableTasks, TaskIDs()) || len(got.EEACountries) == 0 {
		t.Errorf("GET = %+v", got)
	}

	if rec := f.do(http.MethodDelete, Prefix, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE: %d %s", rec.Code, rec.Body)
	}
	if rec := f.do(http.MethodDelete, Prefix, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE again: %d %s", rec.Code, rec.Body)
	}
	for action, want := range map[string]int{ActionSettingsSet: 1, ActionSettingsRemove: 1} {
		recs, err := f.log.List(context.Background(), audit.Filter{Action: action})
		if err != nil {
			t.Fatal(err)
		}
		if len(recs) != want {
			t.Fatalf("%s: %d entries", action, len(recs))
		}
		for _, r := range recs {
			if r.Actor != testActor {
				t.Errorf("%s: actor %+v", action, r.Actor)
			}
			for k, v := range r.Details {
				if strings.Contains(v, testAPIKey) {
					t.Errorf("%s: detail %s carries the key", action, k)
				}
			}
		}
	}
}

// Criterion 3: missing api_key keeps the key, a text replaces it, null
// removes it.
func TestHTTPAPIKey(t *testing.T) {
	f := newHTTPFixture(t)
	const base = "http://llm.lan:8080/v1"
	put := func(key *string) settingsJSON {
		t.Helper()
		rec := f.do(http.MethodPut, Prefix, putBody(base, key))
		if rec.Code != http.StatusOK {
			t.Fatalf("PUT: %d %s", rec.Code, rec.Body)
		}
		var s settingsJSON
		if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	keySet := func() bool {
		t.Helper()
		s, _, err := f.svc.Get(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return s.APIKeySet
	}
	stored := func() string {
		t.Helper()
		r, err := load(context.Background(), f.st.DB())
		if err != nil {
			t.Fatal(err)
		}
		k, ok := f.svc.apiKey(context.Background(), r)
		if !ok {
			t.Fatal("key unreadable")
		}
		return k
	}

	if s := put(nil); s.APIKeySet || keySet() || f.sealedRow() != nil {
		t.Fatal("missing key on a new setup stored one")
	}
	if s := put(ptr(testAPIKey)); !s.APIKeySet || !keySet() || stored() != testAPIKey {
		t.Fatal("text did not set the key")
	}
	sealed := f.sealedRow()
	if s := put(nil); !s.APIKeySet || !keySet() || !bytes.Equal(f.sealedRow(), sealed) || stored() != testAPIKey {
		t.Fatal("missing key did not keep it")
	}
	if s := put(ptr("test-only-other-key")); !s.APIKeySet || stored() != "test-only-other-key" {
		t.Fatal("text did not replace the key")
	}
	if s := put(ptr("null")); s.APIKeySet || keySet() || f.sealedRow() != nil {
		t.Fatal("null did not remove the key")
	}
	if rec := f.do(http.MethodPut, Prefix, `{"base_url":"`+base+`","model":"m","tasks":["import.mapping"],"country":"local","api_key":5}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("number as key: %d", rec.Code)
	} else if _, fields := errorOf(t, rec); fields["api_key"] != CodeInvalid {
		t.Fatalf("number as key: %v", fields)
	}
}

// Criterion 4: another scheme, host or port without a new key is 400
// rehost and changes nothing; with a new key or null it works. The same
// origin under another path keeps the key. A host that is not ASCII is
// refused as invalid_chars, whatever it folds to: the transport would dial
// its punycode, another name.
func TestHTTPRehost(t *testing.T) {
	const llm = "http://llm.lan:8080/v1"
	for name, tc := range map[string]struct {
		base, url string
		// field is the field of the 400, "" for 200.
		field, code string
	}{
		"other host":          {llm, "http://localhost:8080/v1", "api_key", CodeRehost},
		"other port":          {llm, "http://llm.lan:8081/v1", "api_key", CodeRehost},
		"other scheme":        {llm, "https://llm.lan:8080/v1", "api_key", CodeRehost},
		"default port":        {llm, "http://llm.lan/v1", "api_key", CodeRehost},
		"trailing dot":        {llm, "http://llm.lan.:8080/v1", "api_key", CodeRehost},
		"other path":          {llm, "http://llm.lan:8080/api/v1", "", ""},
		"trailing slashes":    {llm, "http://llm.lan:8080/v1//", "", ""},
		"capital host":        {llm, "http://LLM.Lan:8080/v1", "", ""},
		"capital scheme":      {llm, "HTTP://llm.lan:8080/v1", "", ""},
		"explicit port":       {"http://llm.lan/v1", "http://llm.lan:80/v1", "", ""},
		"dotted capital I":    {"http://ki.lan:8080/v1", "http://k\u0130.lan:8080/v1", "base_url", CodeInvalidChars},
		"escaped capital I":   {"http://ki.lan:8080/v1", "http://k%C4%B0.lan:8080/v1", "base_url", CodeInvalidChars},
		"unicode of punycode": {"http://xn--bcher-kva.lan:8080/v1", "http://b\u00fccher.lan:8080/v1", "base_url", CodeInvalidChars},
	} {
		t.Run(name, func(t *testing.T) {
			f := newHTTPFixture(t)
			if rec := f.do(http.MethodPut, Prefix, putBody(tc.base, ptr(testAPIKey))); rec.Code != http.StatusOK {
				t.Fatalf("PUT: %d %s", rec.Code, rec.Body)
			}
			before := f.row()
			rec := f.do(http.MethodPut, Prefix, putBody(tc.url, nil))
			if tc.field == "" {
				if rec.Code != http.StatusOK || f.sealedRow() == nil {
					t.Fatalf("same origin: %d %s", rec.Code, rec.Body)
				}
				return
			}
			if code, fields := errorOf(t, rec); rec.Code != http.StatusBadRequest || code != "invalid" || fields[tc.field] != tc.code {
				t.Fatalf("PUT without key: %d %s", rec.Code, rec.Body)
			}
			if f.row() != before {
				t.Fatal("row changed")
			}
			if strings.Contains(rec.Body.String(), testAPIKey) {
				t.Fatal("answer carries the key")
			}
			if tc.field != "api_key" {
				if rec := f.do(http.MethodPut, Prefix, putBody(tc.url, ptr("test-only-new-key"))); rec.Code != http.StatusBadRequest || f.row() != before {
					t.Fatalf("PUT with new key: %d %s", rec.Code, rec.Body)
				}
				return
			}
			if rec := f.do(http.MethodPut, Prefix, putBody(tc.url, ptr("null"))); rec.Code != http.StatusOK || f.sealedRow() != nil {
				t.Fatalf("PUT with null: %d %s", rec.Code, rec.Body)
			}
			if rec := f.do(http.MethodPut, Prefix, putBody(tc.base, ptr(testAPIKey))); rec.Code != http.StatusOK {
				t.Fatalf("PUT back: %d", rec.Code)
			}
			if rec := f.do(http.MethodPut, Prefix, putBody(tc.url, ptr("test-only-new-key"))); rec.Code != http.StatusOK || f.sealedRow() == nil {
				t.Fatalf("PUT with new key: %d %s", rec.Code, rec.Body)
			}
		})
	}
}

// A setup stored before the ASCII rule (by the CLI) with a host that is
// not ASCII is not used: the test sends nothing and answers 409
// base_url_invalid, and keeping its key for any new address is rehost.
func TestHTTPStoredHostNotASCII(t *testing.T) {
	f := newHTTPFixture(t)
	if rec := f.do(http.MethodPut, Prefix, putBody("http://xn--bcher-kva.lan:8080/v1", ptr(testAPIKey))); rec.Code != http.StatusOK {
		t.Fatalf("PUT: %d %s", rec.Code, rec.Body)
	}
	if _, err := f.st.DB().Exec(`UPDATE ai_settings SET base_url = ? WHERE id = 1`, "http://b\u00fccher.lan:8080/v1"); err != nil {
		t.Fatal(err)
	}
	rec := f.do(http.MethodPost, Prefix+"/test", "")
	if code, _ := errorOf(t, rec); rec.Code != http.StatusConflict || code != "base_url_invalid" {
		t.Fatalf("test: %d %s", rec.Code, rec.Body)
	}
	if f.dials.Load() != 0 || len(f.calls()) != 0 {
		t.Fatal("the test dialed or was audited")
	}
	if _, err := f.svc.Run(context.Background(), testActor, TaskImportMapping, nil); !errors.Is(err, ErrHostNotASCII) || !errors.Is(err, ErrDisabled) {
		t.Fatalf("Run: %v", err)
	}
	before := f.row()
	for _, u := range []string{"http://xn--bcher-kva.lan:8080/v1", "http://llm.lan:8080/v1"} {
		if _, fields := errorOf(t, f.do(http.MethodPut, Prefix, putBody(u, nil))); fields["api_key"] != CodeRehost || f.row() != before {
			t.Fatalf("PUT %s without key: %v", u, fields)
		}
	}
	if rec := f.do(http.MethodPut, Prefix, putBody("http://xn--bcher-kva.lan:8080/v1", ptr(testAPIKey))); rec.Code != http.StatusOK {
		t.Fatalf("PUT with key: %d %s", rec.Code, rec.Body)
	}
}

func TestOrigin(t *testing.T) {
	for raw, want := range map[string]string{
		"https://api.example/v1":        "https://api.example:443",
		"https://API.example:443":       "https://api.example:443",
		"http://llm.lan":                "http://llm.lan:80",
		"http://[fd00::5]:8080/v1":      "http://[fd00::5]:8080",
		"http://127.0.0.1:11434/a/b/":   "http://127.0.0.1:11434",
		"HTTPS://Api.Example.:443/v1":   "https://api.example.:443",
		"https://ap\u0130.example/v1":   "",
		"https://b\u00fccher.example":   "",
		"https://xn--bcher-kva.example": "https://xn--bcher-kva.example:443",
	} {
		if got := origin(raw); got != want {
			t.Errorf("origin(%q) = %q, want %q", raw, got, want)
		}
	}
}

// Criterion 5: the codes of the CLI, at the field.
func TestHTTPValidation(t *testing.T) {
	for name, tc := range map[string]struct {
		body        map[string]any
		field, code string
	}{
		"third country":     {map[string]any{"base_url": "https://api.example/v1", "country": "US"}, "safeguard", CodeNeedSafeguard},
		"plain http public": {map[string]any{"base_url": "http://203.0.113.7/v1", "country": "FR"}, "base_url", CodePlainHTTP},
		"local public":      {map[string]any{"base_url": "https://api.example/v1", "country": "local"}, "country", CodeLocalPublic},
		"no model":          {map[string]any{"base_url": "https://api.example/v1", "country": "FR", "model": ""}, "model", CodeRequired},
		"no tasks":          {map[string]any{"base_url": "https://api.example/v1", "country": "FR", "tasks": []string{}}, "tasks", CodeRequired},
	} {
		t.Run(name, func(t *testing.T) {
			f := newHTTPFixture(t)
			body := map[string]any{"model": "m", "tasks": []string{TaskImportMapping}, "api_key": testAPIKey}
			for k, v := range tc.body {
				body[k] = v
			}
			b, _ := json.Marshal(body)
			rec := f.do(http.MethodPut, Prefix, string(b))
			code, fields := errorOf(t, rec)
			if rec.Code != http.StatusBadRequest || code != "invalid" || fields[tc.field] != tc.code {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			if strings.Contains(rec.Body.String(), testAPIKey) {
				t.Fatal("answer carries the key")
			}
		})
	}
	f := newHTTPFixture(t)
	if rec := f.do(http.MethodPut, Prefix, `{"base_url":"x","unknown":1}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field: %d", rec.Code)
	}
	req := httptest.NewRequest(http.MethodPut, Prefix, strings.NewReader(putBody("http://llm.lan/v1", nil)))
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain: %d", rec.Code)
	}
}

// Criterion 6: the test of the stored setup, audited once with the account.
func TestHTTPTest(t *testing.T) {
	t.Run("ok", func(t *testing.T) {
		f := newHTTPFixture(t)
		fk := newFake(t, fixed(`{"ok": true}`))
		f.set(fk.URL+"/v1", testAPIKey)
		rec := f.do(http.MethodPost, TestPath, "")
		var got struct {
			OK         bool   `json:"ok"`
			Model      string `json:"model"`
			DurationMS *int64 `json:"duration_ms"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || !got.OK || got.Model != "fake-model-1" || got.DurationMS == nil {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		if strings.Contains(rec.Body.String(), testAPIKey) {
			t.Fatal("answer carries the key")
		}
		f.oneCall(t, OutcomeOK)
	})
	t.Run("provider error", func(t *testing.T) {
		f := newHTTPFixture(t)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "internal error "+testAPIKey, http.StatusInternalServerError)
		}))
		t.Cleanup(srv.Close)
		f.set(srv.URL, testAPIKey)
		rec := f.do(http.MethodPost, TestPath, "")
		if code, _ := errorOf(t, rec); rec.Code != http.StatusBadGateway || code != OutcomeProviderError {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		if strings.Contains(rec.Body.String(), testAPIKey) || strings.Contains(rec.Body.String(), "internal error") {
			t.Fatal("answer passes the provider's message on")
		}
		f.oneCall(t, OutcomeProviderError)
	})
	t.Run("not configured", func(t *testing.T) {
		f := newHTTPFixture(t)
		rec := f.do(http.MethodPost, TestPath, "")
		if code, _ := errorOf(t, rec); rec.Code != http.StatusConflict || code != "not_configured" {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		if n := len(f.calls()); n != 0 {
			t.Fatalf("%d audit entries", n)
		}
	})
	t.Run("key unreadable", func(t *testing.T) {
		f := newHTTPFixture(t)
		fk := newFake(t, fixed(`{"ok": true}`))
		f.set(fk.URL+"/v1", testAPIKey)
		f.svc = f.service(Options{}, testKey(2))
		h, err := NewHandler(f.svc, f.auth)
		if err != nil {
			t.Fatal(err)
		}
		f.h = h
		rec := f.do(http.MethodPost, TestPath, "")
		if code, _ := errorOf(t, rec); rec.Code != http.StatusConflict || code != "key_unreadable" {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		if fk.requests.Load() != 0 {
			t.Fatal("request sent")
		}
		var got settingsJSON
		_ = json.Unmarshal(f.do(http.MethodGet, Prefix, "").Body.Bytes(), &got)
		if !got.APIKeySet || !got.KeyUnreadable {
			t.Fatalf("GET = %+v", got)
		}
		// Keeping the unreadable key keeps the warning.
		var put settingsJSON
		_ = json.Unmarshal(f.do(http.MethodPut, Prefix, putBody(fk.URL+"/v1", nil)).Body.Bytes(), &put)
		if !put.APIKeySet || !put.KeyUnreadable {
			t.Fatalf("PUT = %+v", put)
		}
	})
}

func (f *httpFixture) oneCall(t *testing.T, outcome string) {
	t.Helper()
	recs := f.calls()
	if len(recs) != 1 || recs[0].Actor != testActor || recs[0].Details["task"] != "test" || recs[0].Details["outcome"] != outcome {
		t.Fatalf("audit %+v", recs)
	}
}
