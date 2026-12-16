package club

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

// moduleClients knows the module imkerei with the secret "s3cret" and no
// permission at all.
type moduleClients struct{ err error }

func (m moduleClients) VerifyClient(_ context.Context, id, secret string) (oidc.Client, error) {
	if m.err != nil {
		return oidc.Client{}, m.err
	}
	if id != "imkerei" || secret != "s3cret" {
		return oidc.Client{}, fmt.Errorf("verify: %w", oidc.ErrInvalidClient)
	}
	return oidc.Client{ID: id, Manifest: &manifest.Manifest{ID: id}}, nil
}

func (moduleClients) Subject(clientID, accountID string) string { return clientID + ":" + accountID }

type moduleFixture struct {
	*fixture
	h    http.Handler
	logs *bytes.Buffer
}

func newModuleFixture(t *testing.T, clients Clients) *moduleFixture {
	t.Helper()
	f := newFixture(t)
	logs := &bytes.Buffer{}
	h, err := NewModuleHandler(f.svc, clients, slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	if err != nil {
		t.Fatal(err)
	}
	return &moduleFixture{fixture: f, h: h, logs: logs}
}

type moduleReq struct {
	method, target string
	backchannel    bool
	user, pass     string
	ifNoneMatch    string
}

func (f *moduleFixture) get(q moduleReq) *httptest.ResponseRecorder {
	f.t.Helper()
	r := httptest.NewRequest(q.method, q.target, nil)
	if q.backchannel {
		r = r.WithContext(oidc.WithModule(r.Context(), "imkerei"))
	}
	if q.user != "" {
		r.SetBasicAuth(q.user, q.pass)
	}
	if q.ifNoneMatch != "" {
		r.Header.Set("If-None-Match", q.ifNoneMatch)
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, r)
	return rec
}

func TestNewModuleHandler(t *testing.T) {
	f := newFixture(t)
	if h, err := NewModuleHandler(nil, moduleClients{}, nil); err == nil || h != nil {
		t.Fatalf("without service: %v %v", h, err)
	}
	if h, err := NewModuleHandler(f.svc, nil, nil); err == nil || h != nil {
		t.Fatalf("without clients: %v %v", h, err)
	}
}

// Acceptance 1 and 2: a module without any permission reads the name
// (vos-club.v1), "" while there is none; 304 on its ETag, a new ETag after
// a change; everything else is refused like at the directories.
func TestModuleHandler(t *testing.T) {
	f := newModuleFixture(t, moduleClients{})
	ok := moduleReq{method: http.MethodGet, target: ModulePath, backchannel: true, user: "imkerei", pass: "s3cret"}

	rec := f.get(ok)
	if rec.Code != http.StatusOK || rec.Body.String() != "{\"name\":\"\"}\n" {
		t.Fatalf("unnamed club: %d %q", rec.Code, rec.Body)
	}
	empty := rec.Header().Get("ETag")

	const name = `TSV <Muster> & "Co" e. V.`
	if _, err := f.svc.Update(context.Background(), audit.Actor{Type: audit.ActorUser, ID: "acc-1"}, Club{Name: name, Color: "#336699"}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.SetGuestsEnabled(context.Background(), audit.Actor{Type: audit.ActorUser, ID: "acc-1"}, true); err != nil {
		t.Fatal(err)
	}
	rec = f.get(ok)
	etag := rec.Header().Get("ETag")
	if rec.Code != http.StatusOK || etag == "" || etag == empty {
		t.Fatalf("named club: %d, ETag %q (before %q)", rec.Code, etag, empty)
	}
	if err := vosconform.Validate("vos-club.v1", rec.Body.Bytes()); err != nil {
		t.Fatalf("vos-club.v1: %v (%s)", err, rec.Body)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `TSV \u003cMuster\u003e \u0026 \"Co\" e. V.`) {
		t.Fatalf("body %s", body)
	}
	for _, s := range []string{"color", "336699", "guests", "wizard", "address"} {
		if strings.Contains(body, s) {
			t.Errorf("body holds %q: %s", s, body)
		}
	}
	for k, want := range map[string]string{"Cache-Control": "private, no-cache", "Content-Type": "application/json"} {
		if got := rec.Header().Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}

	nm := ok
	nm.ifNoneMatch = etag
	if rec := f.get(nm); rec.Code != http.StatusNotModified || rec.Body.Len() != 0 {
		t.Errorf("If-None-Match: %d %q", rec.Code, rec.Body)
	}
	nm.ifNoneMatch = empty
	if rec := f.get(nm); rec.Code != http.StatusOK {
		t.Errorf("If-None-Match with the old ETag: %d", rec.Code)
	}
	head := ok
	head.method = http.MethodHead
	if rec := f.get(head); rec.Code != http.StatusOK || rec.Body.Len() != 0 || rec.Header().Get("ETag") != etag {
		t.Errorf("HEAD: %d %q", rec.Code, rec.Body)
	}

	for _, tc := range []struct {
		name   string
		req    moduleReq
		status int
		code   string
		header string
	}{
		{"not over the back channel", moduleReq{method: "GET", target: ModulePath, user: "imkerei", pass: "s3cret"}, 404, "not_found", ""},
		{"other path", moduleReq{method: "GET", target: ModulePath + "/x", backchannel: true, user: "imkerei", pass: "s3cret"}, 404, "not_found", ""},
		{"no client", moduleReq{method: "GET", target: ModulePath, backchannel: true}, 401, "invalid_client", ""},
		{"wrong secret", moduleReq{method: "GET", target: ModulePath, backchannel: true, user: "imkerei", pass: "x"}, 401, "invalid_client", ""},
		{"other client", moduleReq{method: "GET", target: ModulePath, backchannel: true, user: "kasse", pass: "s3cret"}, 401, "invalid_client", ""},
		{"query", moduleReq{method: "GET", target: ModulePath + "?fields=color", backchannel: true, user: "imkerei", pass: "s3cret"}, 400, "invalid_request", ""},
		{"empty query", moduleReq{method: "GET", target: ModulePath + "?", backchannel: true, user: "imkerei", pass: "s3cret"}, 400, "invalid_request", ""},
		{"post", moduleReq{method: "POST", target: ModulePath, backchannel: true, user: "imkerei", pass: "s3cret"}, 405, "method_not_allowed", "GET, HEAD"},
		{"put", moduleReq{method: "PUT", target: ModulePath, backchannel: true, user: "imkerei", pass: "s3cret"}, 405, "method_not_allowed", "GET, HEAD"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := f.get(tc.req)
			if rec.Code != tc.status || strings.TrimSpace(rec.Body.String()) != `{"error":"`+tc.code+`"}` {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			if rec.Header().Get("Allow") != tc.header {
				t.Fatalf("Allow = %q", rec.Header().Get("Allow"))
			}
			if strings.Contains(rec.Body.String(), "Muster") {
				t.Fatalf("refusal holds the name: %s", rec.Body)
			}
		})
	}

	logs := f.logs.String()
	for _, s := range []string{"Muster", "s3cret"} {
		if strings.Contains(logs, s) {
			t.Errorf("log holds %q:\n%s", s, logs)
		}
	}
	// One line per refusal, none per read.
	if n := strings.Count(logs, "\n"); n != 8 || strings.Contains(logs, "served") {
		t.Errorf("%d log lines:\n%s", n, logs)
	}
}

// A failing client check is 500 and logged, without the secret.
func TestModuleHandlerClientCheckFails(t *testing.T) {
	f := newModuleFixture(t, moduleClients{err: errors.New("database is locked")})
	rec := f.get(moduleReq{method: "GET", target: ModulePath, backchannel: true, user: "imkerei", pass: "s3cret"})
	if rec.Code != http.StatusInternalServerError || strings.TrimSpace(rec.Body.String()) != `{"error":"internal"}` {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if logs := f.logs.String(); !strings.Contains(logs, "club: client check failed") || strings.Contains(logs, "s3cret") {
		t.Fatalf("log %s", logs)
	}
}
