package ropa

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
)

// testAuth reads the account from X-Test-Account; rights holds the rights
// per account.
type testAuth struct{ rights map[string][]access.Right }

func (a testAuth) Authorize(r *http.Request, right access.Right) (access.Principal, error) {
	id := r.Header.Get("X-Test-Account")
	if id == "" {
		return access.Principal{}, access.ErrUnauthenticated
	}
	for _, have := range a.rights[id] {
		if have == right {
			return access.Principal{ID: id}, nil
		}
	}
	return access.Principal{}, access.ErrForbidden
}

type fakeAudit struct {
	mu      sync.Mutex
	entries []audit.Entry
}

func (f *fakeAudit) Append(_ context.Context, e audit.Entry) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.entries = append(f.entries, e)
	return int64(len(f.entries)), nil
}

func (f *fakeAudit) all() []audit.Entry {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]audit.Entry(nil), f.entries...)
}

func TestHandler(t *testing.T) {
	alpha := newFakeModule(t, "alpha")
	b, _ := newBuilder(t, []Module{alpha.module(), {ID: "chat", Name: map[string]string{"de": "Chat"}}}, nil)
	log := &fakeAudit{}
	auth := testAuth{rights: map[string][]access.Right{"acc-admin": {access.PrivacyManage}, "acc-reader": {access.MembersRead, access.AccountsManage}}}
	h, err := NewHandler(b, auth, log)
	if err != nil {
		t.Fatal(err)
	}
	do := func(account, path string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, path, nil)
		if account != "" {
			r.Header.Set("X-Test-Account", account)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s without no-store", path)
		}
		return rec
	}
	want := func(rec *httptest.ResponseRecorder, status int, code string) {
		t.Helper()
		if rec.Code != status || (code != "" && !strings.Contains(rec.Body.String(), `"error":"`+code+`"`)) {
			t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body, status, code)
		}
	}
	view, download := Prefix+"?lang=de", Prefix+"/download?format=md&lang=de"

	for _, path := range []string{view, download} {
		want(do("", path), http.StatusUnauthorized, "unauthenticated")
		want(do("acc-reader", path), http.StatusForbidden, "forbidden")
	}
	if len(alpha.calls()) != 0 {
		t.Fatal("a module was asked without the right")
	}

	rec := do("acc-admin", view)
	want(rec, http.StatusOK, "")
	var reg struct {
		Lang    string `json:"lang"`
		Modules []struct{ ID, Status string }
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &reg); err != nil || reg.Lang != "de" || len(reg.Modules) != 2 {
		t.Fatalf("view: %v %s", err, rec.Body)
	}
	if rec := do("acc-admin", Prefix); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"lang":"de"`) {
		t.Fatalf("view without lang: %d %s", rec.Code, rec.Body)
	}
	if len(log.all()) != 0 {
		t.Fatalf("viewing wrote %+v", log.all())
	}

	want(do("acc-admin", Prefix+"/download?format=xml&lang=de"), http.StatusBadRequest, "invalid_format")
	want(do("acc-admin", Prefix+"/download?lang=de"), http.StatusBadRequest, "invalid_format")
	want(do("acc-admin", Prefix+"/download?format=md&lang=fr"), http.StatusBadRequest, "invalid_lang")
	want(do("acc-admin", Prefix+"?lang=fr"), http.StatusBadRequest, "invalid_lang")
	if len(log.all()) != 0 {
		t.Fatalf("refused downloads wrote %+v", log.all())
	}

	for _, c := range []struct{ path, name, contentType, body string }{
		{download, "verarbeitungsverzeichnis-2026-11-04.md", "text/markdown; charset=utf-8", "# Verzeichnis von Verarbeitungstätigkeiten"},
		{Prefix + "/download?format=json&lang=en", "record-of-processing-2026-11-04.json", "application/json", `"lang": "en"`},
	} {
		before := len(log.all())
		rec := do("acc-admin", c.path)
		want(rec, http.StatusOK, "")
		if got := rec.Header().Get("Content-Disposition"); got != `attachment; filename="`+c.name+`"` {
			t.Errorf("Content-Disposition = %q", got)
		}
		if rec.Header().Get("Content-Type") != c.contentType || rec.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(rec.Body.String(), c.body) {
			t.Errorf("%s: %v %s", c.path, rec.Header(), rec.Body)
		}
		entries := log.all()[before:]
		if len(entries) != 1 {
			t.Fatalf("%s wrote %d entries", c.path, len(entries))
		}
		format := c.name[strings.LastIndex(c.name, ".")+1:]
		e := entries[0]
		if e.Action != ActionDownload || e.Actor != (audit.Actor{Type: audit.ActorUser, ID: "acc-admin"}) || len(e.Details) != 1 || e.Details["format"] != format {
			t.Errorf("entry = %+v", e)
		}
	}
}

func TestNewHandlerNeedsItsParts(t *testing.T) {
	b, _ := newBuilder(t, nil, nil)
	if _, err := NewHandler(b, nil, &fakeAudit{}); err == nil {
		t.Error("handler without authorizer")
	}
	if _, err := NewHandler(b, access.DenyAll{}, nil); err == nil {
		t.Error("handler without audit log")
	}
}

func newControllerAPI(t *testing.T) (http.Handler, *ControllerService) {
	t.Helper()
	svc, _ := newControllerService(t)
	auth := testAuth{rights: map[string][]access.Right{"acc-admin": {access.PrivacyManage}, "acc-reader": {access.MembersRead, access.ClubWrite}}}
	h, err := NewControllerHandler(svc, auth, nil)
	if err != nil {
		t.Fatal(err)
	}
	return h, svc
}

func doController(t *testing.T, h http.Handler, method, account, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, ControllerPrefix, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if account != "" {
		r.Header.Set("X-Test-Account", account)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%s without no-store", method)
	}
	return rec
}

func TestControllerHandlerAccess(t *testing.T) {
	h, svc := newControllerAPI(t)
	body := `{"address":"Lindenweg 1","representation":"","contact":"","dpo_appointed":null,"dpo_contact":""}`
	for _, c := range []struct {
		method, account string
		status          int
		code            string
	}{
		{http.MethodGet, "", http.StatusUnauthorized, "unauthenticated"},
		{http.MethodPut, "", http.StatusUnauthorized, "unauthenticated"},
		{http.MethodGet, "acc-reader", http.StatusForbidden, "forbidden"},
		{http.MethodPut, "acc-reader", http.StatusForbidden, "forbidden"},
	} {
		rec := doController(t, h, c.method, c.account, body)
		if rec.Code != c.status || !strings.Contains(rec.Body.String(), `"error":"`+c.code+`"`) {
			t.Errorf("%s as %q: %d %s", c.method, c.account, rec.Code, rec.Body)
		}
	}
	if got, _ := svc.Get(t.Context()); got.Address != "" {
		t.Fatal("stored without the right")
	}

	rec := doController(t, h, http.MethodGet, "acc-admin", "")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"address":"","representation":"","contact":"","dpo_appointed":null,"dpo_contact":""}` {
		t.Fatalf("GET: %d %s", rec.Code, rec.Body)
	}
	rec = doController(t, h, http.MethodPut, "acc-admin", `{"address":" Lindenweg 1\n09111 Chemnitz ","representation":"Erika Muster","contact":"vorstand@example.org","dpo_appointed":false,"dpo_contact":"x"}`)
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"address":"Lindenweg 1\n09111 Chemnitz","representation":"Erika Muster","contact":"vorstand@example.org","dpo_appointed":false,"dpo_contact":""}` {
		t.Fatalf("PUT: %d %s", rec.Code, rec.Body)
	}
	rec = doController(t, h, http.MethodGet, "acc-admin", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"dpo_appointed":false`) || !strings.Contains(rec.Body.String(), "Erika Muster") {
		t.Fatalf("GET after PUT: %d %s", rec.Code, rec.Body)
	}
}

// Invalid input answers 400 with field codes and never echoes the values.
func TestControllerHandlerRejects(t *testing.T) {
	h, svc := newControllerAPI(t)
	const secret = "Geheimname"
	for _, c := range []struct {
		name, body string
		status     int
		code       string
		fields     map[string]string
	}{
		{"address too long", `{"address":"` + secret + strings.Repeat("x", 300) + `"}`, http.StatusBadRequest, "invalid", map[string]string{"address": CodeTooLong}},
		{"representation too long", `{"representation":"` + secret + strings.Repeat("x", 300) + `"}`, http.StatusBadRequest, "invalid", map[string]string{"representation": CodeTooLong}},
		{"contact too long", `{"contact":"` + secret + strings.Repeat("x", 200) + `"}`, http.StatusBadRequest, "invalid", map[string]string{"contact": CodeTooLong}},
		{"dpo contact too long", `{"dpo_appointed":true,"dpo_contact":"` + secret + strings.Repeat("x", 300) + `"}`, http.StatusBadRequest, "invalid", map[string]string{"dpo_contact": CodeTooLong}},
		{"control character", `{"address":"` + secret + `\u0007","contact":"` + secret + `\nx"}`, http.StatusBadRequest, "invalid", map[string]string{"address": CodeInvalidChars, "contact": CodeInvalidChars}},
		{"officer without contact", `{"address":"` + secret + `","dpo_appointed":true,"dpo_contact":""}`, http.StatusBadRequest, "invalid", map[string]string{"dpo_contact": CodeRequired}},
		{"officer without contact field", `{"dpo_appointed":true}`, http.StatusBadRequest, "invalid", map[string]string{"dpo_contact": CodeRequired}},
		{"unknown field", `{"address":"` + secret + `","name":"x"}`, http.StatusBadRequest, "invalid_body", nil},
		{"wrong type", `{"dpo_appointed":"` + secret + `"}`, http.StatusBadRequest, "invalid_body", nil},
		{"two objects", `{}{}`, http.StatusBadRequest, "invalid_body", nil},
		{"too large", `{"address":"` + strings.Repeat("x", 17<<10) + `"}`, http.StatusRequestEntityTooLarge, "too_large", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			rec := doController(t, h, http.MethodPut, "acc-admin", c.body)
			var got struct {
				Error  string            `json:"error"`
				Fields map[string]string `json:"fields"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != c.status || got.Error != c.code || !maps.Equal(got.Fields, c.fields) {
				t.Fatalf("got %d %s, want %d %s %v", rec.Code, rec.Body, c.status, c.code, c.fields)
			}
			if strings.Contains(rec.Body.String(), secret) {
				t.Fatalf("answer echoes the input: %s", rec.Body)
			}
		})
	}
	r := httptest.NewRequest(http.MethodPut, ControllerPrefix, strings.NewReader(`{}`))
	r.Header.Set("Content-Type", "text/plain")
	r.Header.Set("X-Test-Account", "acc-admin")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain: %d", rec.Code)
	}
	if got, _ := svc.Get(t.Context()); got != (ControllerSettings{}) {
		t.Fatalf("stored after refusals: %+v", got)
	}
}

func TestNewControllerHandlerNeedsItsParts(t *testing.T) {
	svc, _ := newControllerService(t)
	if _, err := NewControllerHandler(nil, access.DenyAll{}, nil); err == nil {
		t.Error("handler without service")
	}
	if _, err := NewControllerHandler(svc, nil, nil); err == nil {
		t.Error("handler without authorizer")
	}
}
