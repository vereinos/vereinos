package moduledir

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

	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
)

// fakeClients knows the module imkerei with the secret "s3cret".
type fakeClients struct {
	perms []string
	err   error
}

func (f fakeClients) VerifyClient(_ context.Context, id, secret string) (oidc.Client, error) {
	if f.err != nil {
		return oidc.Client{}, f.err
	}
	if id != "imkerei" || secret != "s3cret" {
		return oidc.Client{}, fmt.Errorf("verify: %w", oidc.ErrInvalidClient)
	}
	return oidc.Client{ID: id, Manifest: &manifest.Manifest{Permissions: f.perms}}, nil
}

func (fakeClients) Subject(clientID, accountID string) string { return clientID + ":" + accountID }

func TestAuthorize(t *testing.T) {
	granted := fakeClients{perms: []string{manifest.MembersRead}}
	type request struct {
		backchannel bool
		method      string
		user, pass  string
		target      string
	}
	ok := request{true, http.MethodGet, "imkerei", "s3cret", "/dir"}
	for _, tc := range []struct {
		name    string
		clients fakeClients
		req     request
		status  int
		header  string // "Name: value" the answer must carry
		log     string
	}{
		{"get", granted, ok, 0, "", ""},
		{"head", granted, request{true, http.MethodHead, "imkerei", "s3cret", "/dir"}, 0, "", ""},
		{"not over the back channel", granted, request{false, http.MethodGet, "imkerei", "s3cret", "/dir"}, 404, "", `msg="dir: refused" reason=not_backchannel`},
		{"method", granted, request{true, http.MethodPost, "imkerei", "s3cret", "/dir"}, 405, "Allow: GET, HEAD", `msg="dir: refused" module=imkerei reason=method`},
		{"no credentials", granted, request{true, http.MethodGet, "", "", "/dir"}, 401, `Www-Authenticate: Basic realm="vereinos"`, "client=invalid reason=invalid_client"},
		{"wrong secret", granted, request{true, http.MethodGet, "imkerei", "x", "/dir"}, 401, `Www-Authenticate: Basic realm="vereinos"`, "client=imkerei reason=invalid_client"},
		{"odd client ID", granted, request{true, http.MethodGet, "Bad ID\n", "x", "/dir"}, 401, "", "client=invalid reason=invalid_client"},
		{"check fails", fakeClients{err: errors.New("database is locked")}, ok, 500, "", `msg="dir: client check failed" module=imkerei`},
		{"no permission", fakeClients{perms: []string{manifest.RolesRead}}, ok, 403, "", `msg="dir: refused" module=imkerei reason=no_permission`},
		{"query", granted, request{true, http.MethodGet, "imkerei", "s3cret", "/dir?since=1"}, 400, "", `msg="dir: refused" module=imkerei reason=query`},
		{"empty query", granted, request{true, http.MethodGet, "imkerei", "s3cret", "/dir?"}, 400, "", "reason=query"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			log := slog.New(slog.NewTextHandler(&logs, nil))
			r := httptest.NewRequest(tc.req.method, tc.req.target, nil)
			if tc.req.backchannel {
				r = r.WithContext(oidc.WithModule(r.Context(), "imkerei"))
			}
			if tc.req.user != "" {
				r.SetBasicAuth(tc.req.user, tc.req.pass)
			}
			w := httptest.NewRecorder()
			c, allowed := Authorize(w, r, tc.clients, log, "dir", manifest.MembersRead)
			if tc.status == 0 {
				if !allowed || c.ID != "imkerei" || w.Body.Len() != 0 || logs.Len() != 0 {
					t.Fatalf("allowed %v, client %q, body %q, log %q", allowed, c.ID, w.Body, &logs)
				}
				return
			}
			if allowed || w.Code != tc.status || w.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("allowed %v, status %d, want %d", allowed, w.Code, tc.status)
			}
			if name, value, ok := strings.Cut(tc.header, ": "); ok && w.Header().Get(name) != value {
				t.Fatalf("%s = %q, want %q", name, w.Header().Get(name), value)
			}
			if !strings.Contains(logs.String(), tc.log) {
				t.Fatalf("log %q, want %q", &logs, tc.log)
			}
			if strings.Contains(logs.String(), "Bad ID") || strings.Contains(logs.String(), "s3cret") {
				t.Fatalf("log carries input: %q", &logs)
			}
		})
	}
}

// With a list of parameters, those are allowed once each; anything else
// is 400 as without a list.
func TestAuthorizeParams(t *testing.T) {
	granted := fakeClients{perms: []string{manifest.MembersRead}}
	for _, tc := range []struct {
		target string
		ok     bool
	}{
		{"/dir", true},
		{"/dir?", true},
		{"/dir?cursor=abc", true},
		{"/dir?cursor=abc&department=d1", true},
		{"/dir?cursor=", true},
		{"/dir?since=1", false},
		{"/dir?cursor=a&cursor=b", false},
		{"/dir?cursor=a&since=1", false},
		{"/dir?cursor=%zz", false},
		{"/dir?cursor=a;department=b", false},
	} {
		t.Run(tc.target, func(t *testing.T) {
			var logs bytes.Buffer
			r := httptest.NewRequest(http.MethodGet, tc.target, nil)
			r = r.WithContext(oidc.WithModule(r.Context(), "imkerei"))
			r.SetBasicAuth("imkerei", "s3cret")
			w := httptest.NewRecorder()
			_, allowed := Authorize(w, r, granted, slog.New(slog.NewTextHandler(&logs, nil)), "dir", manifest.MembersRead, "cursor", "department")
			if allowed != tc.ok {
				t.Fatalf("allowed %v, status %d", allowed, w.Code)
			}
			if !tc.ok && (w.Code != http.StatusBadRequest || !strings.Contains(logs.String(), "reason=query") || strings.Contains(logs.String(), "abc")) {
				t.Fatalf("status %d, log %q", w.Code, &logs)
			}
		})
	}
}

// AuthorizeGet refuses HEAD with Allow: GET and otherwise checks as
// Authorize does.
func TestAuthorizeGet(t *testing.T) {
	granted := fakeClients{perms: []string{manifest.MembersRead}}
	for _, tc := range []struct {
		method, target string
		status         int
	}{
		{http.MethodGet, "/dir?cursor=a", 0},
		{http.MethodHead, "/dir?cursor=a", 405},
		{http.MethodPost, "/dir", 405},
		{http.MethodGet, "/dir?since=1", 400},
	} {
		t.Run(tc.method+" "+tc.target, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.target, nil)
			r = r.WithContext(oidc.WithModule(r.Context(), "imkerei"))
			r.SetBasicAuth("imkerei", "s3cret")
			w := httptest.NewRecorder()
			_, allowed := AuthorizeGet(w, r, granted, slog.New(slog.DiscardHandler), "dir", manifest.MembersRead, "cursor")
			if allowed != (tc.status == 0) || (tc.status != 0 && w.Code != tc.status) {
				t.Fatalf("allowed %v, status %d, want %d", allowed, w.Code, tc.status)
			}
			if tc.status == 405 && w.Header().Get("Allow") != http.MethodGet {
				t.Fatalf("Allow %q", w.Header().Get("Allow"))
			}
		})
	}
}

func TestWriteJSON(t *testing.T) {
	body := []byte(`{"members":[]}` + "\n")
	// SHA-256 of body, first 16 bytes, base64url without padding.
	const etag = `"zlmR4ZssQGcQszV2vAvsgA"`
	for _, tc := range []struct {
		name, method, ifNoneMatch string
		status                    int
		body                      string
	}{
		{"get", http.MethodGet, "", 200, string(body)},
		{"head", http.MethodHead, "", 200, ""},
		{"not modified", http.MethodGet, etag, 304, ""},
		{"weak match", http.MethodGet, "W/" + etag, 304, ""},
		{"other tag", http.MethodGet, `"x"`, 200, string(body)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, "/dir", nil)
			if tc.ifNoneMatch != "" {
				r.Header.Set("If-None-Match", tc.ifNoneMatch)
			}
			w := httptest.NewRecorder()
			if got := WriteJSON(w, r, body); got != tc.status || w.Code != tc.status {
				t.Fatalf("WriteJSON = %d, recorded %d, want %d", got, w.Code, tc.status)
			}
			h := w.Header()
			if h.Get("ETag") != etag || h.Get("Cache-Control") != "private, no-cache" || w.Body.String() != tc.body {
				t.Fatalf("ETag %q, Cache-Control %q, body %q", h.Get("ETag"), h.Get("Cache-Control"), w.Body)
			}
			if tc.status == 200 && (h.Get("Content-Type") != "application/json" || h.Get("Content-Length") != fmt.Sprint(len(body))) {
				t.Fatalf("Content-Type %q, Content-Length %q", h.Get("Content-Type"), h.Get("Content-Length"))
			}
			if tc.status == 304 && (h.Get("Content-Type") != "" || h.Get("Content-Length") != "") {
				t.Fatalf("304 with Content-Type %q, Content-Length %q", h.Get("Content-Type"), h.Get("Content-Length"))
			}
		})
	}
}

func TestNoneMatch(t *testing.T) {
	const etag = `"abc"`
	for _, tc := range []struct {
		header string
		want   bool
	}{
		{"", false},
		{`"abc"`, true},
		{`W/"abc"`, true},
		{`"x", "abc"`, true},
		{`"x","abc"`, true},
		{"*", true},
		{`"abcd"`, false},
		{`abc`, false},
		{`"ABC"`, false},
	} {
		if got := noneMatch(tc.header, etag); got != tc.want {
			t.Errorf("noneMatch(%q) = %v", tc.header, got)
		}
	}
}

func TestClientForLog(t *testing.T) {
	for _, tc := range []struct{ id, want string }{
		{"imkerei", "imkerei"},
		{"", "invalid"},
		{"Imkerei", "invalid"},
		{"imkerei\nlevel=ERROR", "invalid"},
		{strings.Repeat("a", 200), "invalid"},
	} {
		if got := clientForLog(tc.id); got != tc.want {
			t.Errorf("clientForLog(%q) = %q, want %q", tc.id, got, tc.want)
		}
	}
}
