package mail

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
)

func (f *fixture) do(method, path, body string) *httptest.ResponseRecorder {
	f.t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	return rec
}

func putBody(port int, sec Security, password *string) string {
	m := map[string]any{"host": "127.0.0.1", "port": port, "security": sec, "username": testUser,
		"sender_address": "vorstand@verein.example", "sender_name": "Vorstand"}
	if password != nil {
		m["password"] = *password
	}
	b, _ := json.Marshal(m)
	return string(b)
}

// putPace is putBody without password and with the fields of the pace.
func putPace(fields string) string {
	b := putBody(587, StartTLS, nil)
	return strings.TrimSuffix(b, "}") + "," + fields + "}"
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) (string, map[string]string) {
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

func TestHTTPAccess(t *testing.T) {
	requests := []struct{ method, path, body string }{
		{http.MethodGet, Prefix, ""},
		{http.MethodPut, Prefix, putBody(587, StartTLS, ptr(testPassword))},
		{http.MethodDelete, Prefix, ""},
		{http.MethodPost, TestPath, `{"to":"` + testRecipient + `"}`},
	}
	for _, tc := range []struct {
		name   string
		err    error
		fresh  bool
		status int
		code   string
		getOK  bool // GET passes, the others not
	}{
		{name: "signed out", err: access.ErrUnauthenticated, status: http.StatusUnauthorized, code: "unauthenticated"},
		{name: "without right", err: access.ErrForbidden, status: http.StatusForbidden, code: "forbidden"},
		{name: "not fresh", status: http.StatusForbidden, code: "reauth_required", getOK: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.auth.err = tc.err
			f.auth.principal.Fresh = tc.fresh
			for _, r := range requests {
				rec := f.do(r.method, r.path, r.body)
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
				if code, _ := errorCode(t, rec); code != tc.code {
					t.Errorf("%s %s: %q, want %q", r.method, r.path, code, tc.code)
				}
			}
			if _, err := f.svc.Get(t.Context()); err != ErrNotConfigured {
				t.Errorf("something was stored: %v", err)
			}
		})
	}
}

func TestHTTPSettings(t *testing.T) {
	f := newFixture(t)
	rec := f.do(http.MethodGet, Prefix, "")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"configured":false,"per_hour":0,"per_minute":20}` {
		t.Fatalf("GET empty: %d %s", rec.Code, rec.Body)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q", cc)
	}

	rec = f.do(http.MethodPut, Prefix, putBody(587, StartTLS, ptr(testPassword)))
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT: %d %s", rec.Code, rec.Body)
	}
	for _, rec := range []*httptest.ResponseRecorder{rec, f.do(http.MethodGet, Prefix, "")} {
		body := rec.Body.String()
		if strings.Contains(body, testPassword) || strings.Contains(body, "password_enc") || strings.Contains(body, `"password"`) {
			t.Errorf("answer carries the password: %s", body)
		}
		var got settingsJSON
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if !got.Configured || !got.PasswordSet || got.Host != "127.0.0.1" || got.Port != 587 || got.Security != StartTLS ||
			got.Username != testUser || got.SenderAddress != "vorstand@verein.example" || got.SenderName != "Vorstand" ||
			got.PerMinute != DefaultPerMinute || got.PerHour != DefaultPerHour {
			t.Errorf("settings = %+v", got)
		}
	}

	// AC 3: the pace is kept when a PUT leaves it out.
	if rec := f.do(http.MethodPut, Prefix, putPace(`"per_minute":5,"per_hour":12`)); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"per_minute":5,"per_hour":12`) {
		t.Fatalf("PUT pace: %d %s", rec.Code, rec.Body)
	}
	if l := f.svc.Limits(t.Context()); l != (Limits{PerMinute: 5, PerHour: 12}) {
		t.Fatalf("limits = %+v", l)
	}
	if rec := f.do(http.MethodPut, Prefix, putBody(587, StartTLS, nil)); !strings.Contains(rec.Body.String(), `"per_minute":5,"per_hour":12`) {
		t.Fatalf("PUT without pace: %d %s", rec.Code, rec.Body)
	}
	if !slices.ContainsFunc(f.entries(ActionUpdate), func(e audit.Record) bool { return e.Details["fields"] == "per_minute,per_hour" }) {
		t.Fatal("no audit entry of the pace")
	}

	// Without password: unchanged.
	if rec := f.do(http.MethodPut, Prefix, putBody(465, TLS, nil)); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"password_set":true`) {
		t.Errorf("PUT without password: %d %s", rec.Code, rec.Body)
	}

	if rec := f.do(http.MethodDelete, Prefix, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE: %d", rec.Code)
	}
	if rec := f.do(http.MethodGet, Prefix, ""); !strings.Contains(rec.Body.String(), `"configured":false`) {
		t.Errorf("after DELETE: %s", rec.Body)
	}
}

func TestHTTPInvalid(t *testing.T) {
	f := newFixture(t)
	for _, tc := range []struct {
		name, body string
		status     int
		code       string
		fields     map[string]string
	}{
		{"empty password", putBody(587, StartTLS, ptr("")), 400, "invalid", map[string]string{"password": CodeRequired}},
		{"missing fields", `{"username":"x"}`, 400, "invalid",
			map[string]string{"host": CodeRequired, "port": CodeRequired, "security": CodeRequired, "sender_address": CodeRequired}},
		{"bad values", `{"host":"a b","port":70000,"security":"plain","sender_address":"x\r\ny@example.org","sender_name":"a\nb","username":"u","password":"p"}`, 400, "invalid",
			map[string]string{"host": CodeInvalid, "port": CodeInvalid, "security": CodeInvalid, "sender_address": CodeInvalidChars, "sender_name": CodeInvalidChars}},
		{"unknown field", `{"host":"x","password_enc":"y"}`, 400, "invalid_body", nil},
		{"two objects", `{} {}`, 400, "invalid_body", nil},
		{"too large", `{"password":"` + strings.Repeat("p", 5000) + `"}`, 413, "too_large", nil},
		{"per minute 0", putPace(`"per_minute":0`), 400, "invalid", map[string]string{"per_minute": CodeInvalid}},
		{"per minute 61", putPace(`"per_minute":61`), 400, "invalid", map[string]string{"per_minute": CodeInvalid}},
		{"per hour", putPace(`"per_hour":-1`), 400, "invalid", map[string]string{"per_hour": CodeInvalid}},
		{"per hour 3601", putPace(`"per_hour":3601`), 400, "invalid", map[string]string{"per_hour": CodeInvalid}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := f.do(http.MethodPut, Prefix, tc.body)
			if rec.Code != tc.status {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			code, fields := errorCode(t, rec)
			if code != tc.code || len(fields) != len(tc.fields) {
				t.Fatalf("%q %v", code, fields)
			}
			for k, v := range tc.fields {
				if fields[k] != v {
					t.Errorf("%s = %q, want %q", k, fields[k], v)
				}
			}
		})
	}
	req := httptest.NewRequest(http.MethodPut, Prefix, strings.NewReader(putBody(587, StartTLS, nil)))
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("text/plain: %d", rec.Code)
	}
}

func TestHTTPTestMail(t *testing.T) {
	var defaultLogs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&syncWriter{w: &defaultLogs}, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	f := newFixture(t)
	body := `{"to":"` + testRecipient + `"}`
	if rec := f.do(http.MethodPost, TestPath, body); rec.Code != http.StatusConflict {
		t.Fatalf("not configured: %d %s", rec.Code, rec.Body)
	}

	srv := f.server()
	port := srv.start()
	if rec := f.do(http.MethodPut, Prefix, putBody(port, StartTLS, ptr(testPassword))); rec.Code != http.StatusOK {
		t.Fatal(rec.Body)
	}
	if rec := f.do(http.MethodPost, TestPath, `{"to":"x\r\nBcc: y@example.org"}`); rec.Code != http.StatusBadRequest {
		t.Errorf("injection: %d", rec.Code)
	}
	if rec := f.do(http.MethodPost, TestPath+"?lang=en", body); rec.Code != http.StatusNoContent {
		t.Fatalf("test: %d %s", rec.Code, rec.Body)
	}
	srv.mu.Lock()
	data := srv.data
	srv.mu.Unlock()
	if !strings.Contains(data, "Subject: VereinOS: test email") || !strings.Contains(data, "confirms that VereinOS") {
		t.Errorf("English test mail:\n%s", data)
	}
	if rec := f.do(http.MethodPost, TestPath, body); rec.Code != http.StatusNoContent {
		t.Fatalf("test de: %d", rec.Code)
	}
	srv.mu.Lock()
	data = srv.data
	srv.mu.Unlock()
	if !strings.Contains(data, "Subject: VereinOS: Test-Mail") || !strings.Contains(data, "best=C3=A4tigt") {
		t.Errorf("German test mail:\n%s", data)
	}

	// The server refuses the recipient: 502 with the code only.
	srv.rcptCode = 550
	rec := f.do(http.MethodPost, TestPath, body)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("rejected: %d", rec.Code)
	}
	if code, _ := errorCode(t, rec); code != CodeRecipientRejected || strings.Contains(rec.Body.String(), testRecipient) {
		t.Errorf("rejected: %s", rec.Body)
	}

	// Two of five left; the server is gone, so they fail fast.
	srv.ln.Close()
	for i := range 2 {
		rec := f.do(http.MethodPost, TestPath, body)
		if code, _ := errorCode(t, rec); rec.Code != http.StatusBadGateway || code != CodeUnreachable {
			t.Fatalf("test %d: %d %s", i+4, rec.Code, rec.Body)
		}
	}
	rec = f.do(http.MethodPost, TestPath, body)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("sixth: %d %s", rec.Code, rec.Body)
	}
	if ra, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || ra < 1 {
		t.Errorf("Retry-After = %q", rec.Header().Get("Retry-After"))
	}
	// Another account has its own five.
	f.auth.principal.ID = "acc-2"
	if rec := f.do(http.MethodPost, TestPath, body); rec.Code != http.StatusBadGateway {
		t.Errorf("other account: %d", rec.Code)
	}

	recs := f.entries(ActionTest)
	if len(recs) != 6 {
		t.Fatalf("%d test entries, want 6", len(recs))
	}
	results := map[string]int{}
	for _, r := range recs {
		if len(r.Details) != 1 {
			t.Errorf("details = %v", r.Details)
		}
		results[r.Details["result"]]++
	}
	if results["ok"] != 2 || results[CodeRecipientRejected] != 1 || results[CodeUnreachable] != 3 {
		t.Errorf("results = %v", results)
	}

	// Neither the audit log nor any log holds the password or the recipient.
	all, err := f.log.List(t.Context(), audit.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	dump, _ := json.Marshal(all)
	logs := f.logs.String() + defaultLogs.String()
	for _, secret := range []string{testPassword, testRecipient, "empfaenger"} {
		if strings.Contains(string(dump), secret) {
			t.Errorf("audit log holds %q", secret)
		}
		if strings.Contains(logs, secret) {
			t.Errorf("logs hold %q:\n%s", secret, logs)
		}
	}
	if !strings.Contains(f.logs.String(), "code="+CodeUnreachable) {
		t.Errorf("failure not logged:\n%s", f.logs)
	}
}

// A user name with a password the core cannot decrypt (core.key replaced)
// stops before anything connects: 409 password_missing, no rate limit
// token used, no audit entry.
func TestHTTPTestMailPasswordMissing(t *testing.T) {
	f := newFixture(t)
	srv := f.server()
	f.configure(srv.start(), StartTLS)
	other, err := New(f.svc.st, f.log, Options{Key: testKey(2), Logger: f.svc.logger})
	if err != nil {
		t.Fatal(err)
	}
	other.rootCAs = f.pool
	if err := other.Send(t.Context(), Message{To: testRecipient, Subject: "x", Text: "x"}); !errors.Is(err, ErrPasswordMissing) {
		t.Fatalf("Send: %v", err)
	}
	f.h, err = NewHandler(other, f.auth)
	if err != nil {
		t.Fatal(err)
	}
	for range 6 {
		rec := f.do(http.MethodPost, TestPath, `{"to":"`+testRecipient+`"}`)
		if code, _ := errorCode(t, rec); rec.Code != http.StatusConflict || code != "password_missing" {
			t.Fatalf("test: %d %s", rec.Code, rec.Body)
		}
	}
	srv.mu.Lock()
	conns := srv.conns
	srv.mu.Unlock()
	if conns != 0 {
		t.Errorf("%d connections, want none", conns)
	}
	if n := len(f.entries(ActionTest)); n != 0 {
		t.Errorf("%d test entries, want none", n)
	}
}
