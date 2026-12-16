package backchannel

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/oidc"
)

// echo answers with the module of the context and the headers it got.
var echo = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	id, _ := oidc.ModuleFrom(r.Context())
	w.Header().Set("X-Module", id)
	for k := range r.Header {
		w.Header().Add("X-Got", k)
	}
	n, err := io.Copy(io.Discard, r.Body)
	if err != nil {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}
	w.Header().Set("X-Body", strings.Repeat("x", int(min(n, 3))))
})

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func TestGuardHeadersAndModule(t *testing.T) {
	c := &clock{time.Unix(1000, 0)}
	g := newGuard("imkerei", echo, slog.New(slog.DiscardHandler), c.now)
	r := httptest.NewRequest("POST", "/oidc/token", strings.NewReader("abc"))
	for k, v := range map[string]string{
		"Cookie": "vos_session=abc", "Forwarded": "for=1.2.3.4", "X-Forwarded-For": "1.2.3.4", "X-Forwarded-Host": "evil.example",
		"X-Forwarded-Proto": "https", "X-Real-IP": "1.2.3.4", "Authorization": "Basic eDp5", "Content-Type": "application/x-www-form-urlencoded",
	} {
		r.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	g.ServeHTTP(rec, r)
	got := rec.Header().Values("X-Got")
	if rec.Header().Get("X-Module") != "imkerei" || rec.Header().Get("X-Body") != "xxx" {
		t.Fatalf("module %q body %q", rec.Header().Get("X-Module"), rec.Header().Get("X-Body"))
	}
	if strings.Join(got, ",") != "Authorization,Content-Type" && strings.Join(got, ",") != "Content-Type,Authorization" {
		t.Fatalf("headers that reached the handler: %v", got)
	}
}

func TestGuardBodyLimit(t *testing.T) {
	g := newGuard("imkerei", echo, slog.New(slog.DiscardHandler), time.Now)
	big := bytes.Repeat([]byte("a"), MaxBody+1)
	// With Content-Length: refused before the handler.
	rec := httptest.NewRecorder()
	g.ServeHTTP(rec, httptest.NewRequest("POST", "/api/v1/module/inbox/documents", bytes.NewReader(big)))
	if rec.Code != http.StatusRequestEntityTooLarge || rec.Header().Get("X-Module") != "" || !strings.Contains(rec.Body.String(), `"too_large"`) {
		t.Fatalf("with length: %d %s", rec.Code, rec.Body)
	}
	// Without: the handler cannot read more than MaxBody.
	r := httptest.NewRequest("POST", "/api/v1/module/inbox/documents", io.MultiReader(bytes.NewReader(big)))
	r.ContentLength = -1
	rec = httptest.NewRecorder()
	g.ServeHTTP(rec, r)
	if rec.Code != http.StatusRequestEntityTooLarge || rec.Header().Get("X-Module") != "imkerei" {
		t.Fatalf("chunked: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	g.ServeHTTP(rec, httptest.NewRequest("POST", "/x", bytes.NewReader(big[:MaxBody])))
	if rec.Code != http.StatusOK {
		t.Fatalf("exactly the limit: %d", rec.Code)
	}
}

func TestGuardRateLimit(t *testing.T) {
	c := &clock{time.Unix(1000, 0)}
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	a, b := newGuard("imkerei", echo, log, c.now), newGuard("kasse", echo, log, c.now)
	call := func(g *guard) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		g.ServeHTTP(rec, httptest.NewRequest("GET", "/oidc/jwks?secret=x", nil))
		return rec
	}
	for i := range Burst {
		if rec := call(a); rec.Code != http.StatusOK {
			t.Fatalf("request %d: %d", i, rec.Code)
		}
	}
	for range 3 {
		rec := call(a)
		if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "1" || !strings.Contains(rec.Body.String(), `"rate_limited"`) {
			t.Fatalf("after the burst: %d %v %s", rec.Code, rec.Header(), rec.Body)
		}
	}
	// Another module is not affected.
	if rec := call(b); rec.Code != http.StatusOK {
		t.Fatalf("other module: %d", rec.Code)
	}
	// One warning per minute and module, without path or query.
	if n := strings.Count(logs.String(), "rate limit"); n != 1 || !strings.Contains(logs.String(), "module=imkerei") || strings.Contains(logs.String(), "jwks") || strings.Contains(logs.String(), "secret") {
		t.Fatalf("log: %s", logs.String())
	}
	// 20 per second come back.
	c.t = c.t.Add(time.Second)
	for i := range Rate {
		if rec := call(a); rec.Code != http.StatusOK {
			t.Fatalf("after a second, request %d: %d", i, rec.Code)
		}
	}
	if rec := call(a); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("21st after a second: %d", rec.Code)
	}
	c.t = c.t.Add(time.Minute)
	for range Burst + 1 {
		call(a)
	}
	if n := strings.Count(logs.String(), "rate limit"); n != 2 {
		t.Fatalf("warnings after a minute: %d", n)
	}
}

func TestNotFound(t *testing.T) {
	rec := httptest.NewRecorder()
	NotFound(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != http.StatusNotFound || strings.TrimSpace(rec.Body.String()) != `{"error":"not_found"}` || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}
