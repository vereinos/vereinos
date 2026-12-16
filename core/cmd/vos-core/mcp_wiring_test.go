package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/config"
	"github.com/vereinos/vereinos/core/internal/inbox"
	"github.com/vereinos/vereinos/core/internal/ingress"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/mcp"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// moduleAccessToken runs the OIDC flow of the imkerei module for b and
// returns its access token.
func moduleAccessToken(t *testing.T, h http.Handler, b *browser, secret string) string {
	t.Helper()
	verifier := strings.Repeat("v", 43)
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"response_type": {"code"}, "client_id": {"imkerei"}, "redirect_uri": {wiredRedirect}, "scope": {"openid"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
	}
	req := httptest.NewRequest("GET", oidc.AuthorizePath+"?"+q.Encode(), nil)
	req.AddCookie(b.cookie)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	loc, _ := url.Parse(rec.Header().Get("Location"))
	form := url.Values{"grant_type": {"authorization_code"}, "code": {loc.Query().Get("code")}, "redirect_uri": {wiredRedirect}, "code_verifier": {verifier}}
	req = httptest.NewRequest("POST", oidc.TokenPath, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth("imkerei", secret)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var tr struct {
		AccessToken string `json:"access_token"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &tr) != nil || tr.AccessToken == "" {
		t.Fatalf("module token: %d %s", rec.Code, rec.Body)
	}
	return tr.AccessToken
}

// The gateway behind the real handler: metadata under .well-known, /mcp
// outside the UI, and neither the session cookie, the session as bearer
// (CLI) nor a token of the module OIDC opens /mcp.
func TestMCPWiring(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	secret, err := oidc.SetClient(ctx, st, log, cliActor, imkereiManifest(), []string{wiredRedirect}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	c, h, code := newWiredCore(t, st)
	admin := newBrowser(t, h)
	admin.setup(code)
	public := strings.TrimSuffix(config.Defaults().PublicURL, "/")

	r := admin.want(admin.do("GET", mcp.ResourceMetadataPath, nil), http.StatusOK)
	if r.str("resource") != public+mcp.Path || r.header.Get("Content-Security-Policy") == "" {
		t.Fatalf("PRM: %v", r.body)
	}
	r = admin.want(admin.do("GET", mcp.AuthServerMetadataPath, nil), http.StatusOK)
	if r.str("issuer") != public+mcp.OAuthPrefix || r.body["client_id_metadata_document_supported"] != true {
		t.Fatalf("AS metadata: %v", r.body)
	}
	if r := admin.want(admin.do("GET", mcp.ConnectionsPrefix, nil), http.StatusOK); r.body["connections"] == nil {
		t.Fatalf("connections: %v", r.body)
	}
	anon := newBrowser(t, h)
	anon.want(anon.do("GET", mcp.ConnectionsPrefix, nil), http.StatusUnauthorized)

	rpc := func(b *browser, mods ...func(*http.Request)) reply {
		return b.do("POST", mcp.Path, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}, append([]func(*http.Request){func(r *http.Request) {
			r.Header.Set("Accept", "application/json, text/event-stream")
		}}, mods...)...)
	}
	moduleToken := moduleAccessToken(t, h, admin, secret)
	for _, tc := range []struct {
		name string
		b    *browser
		mods []func(*http.Request)
	}{
		{"no token", anon, nil},
		{"session cookie", admin, nil},
		{"session as bearer", anon, []func(*http.Request){func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+admin.cookie.Value) }}},
		{"module OIDC token", anon, []func(*http.Request){func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+moduleToken) }}},
	} {
		r := rpc(tc.b, tc.mods...)
		if r.status != http.StatusUnauthorized || !strings.Contains(r.header.Get("WWW-Authenticate"), `resource_metadata="`+public+mcp.ResourceMetadataPath+`"`) {
			t.Errorf("%s: %d %q", tc.name, r.status, r.header.Get("WWW-Authenticate"))
		}
	}
	// The OAuth paths and the endpoint never fall back to the UI.
	for _, path := range []string{"/mcp/", "/mcp/oauth", "/mcp/unknown"} {
		if r := anon.do("GET", path, nil); r.status != http.StatusNotFound {
			t.Errorf("GET %s: %d", path, r.status)
		}
	}
	if err := mcpPurgeJob(c.mcp).run(ctx); err != nil {
		t.Fatal(err)
	}
}

// The gateway learns the tools of the registered modules with
// provides.tools; a module without a route has no upstream, so its tools
// stay hidden.
func TestMCPModulesWiring(t *testing.T) {
	ctx := context.Background()
	c, _, _ := newWiredCore(t, storetest.New(t))
	if mods, err := mcpModules(ctx, c.st); err != nil || len(mods) != 0 {
		t.Fatalf("no module: %v, %v", mods, err)
	}
	m := surfaceManifest()
	if _, err := oidc.SetClient(ctx, c.st, c.audit, cliActor, m, []string{redirectOf("imkerei")}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if mods, err := mcpModules(ctx, c.st); err != nil || len(mods) != 0 {
		t.Fatalf("module without tools: %v, %v", mods, err)
	}
	m.Provides.Tools = []manifest.Tool{{
		Name: "count_hives", Title: map[string]string{"de": "Völker zählen", "en": "Count hives"},
		Description: map[string]string{"de": "Zahl der Völker.", "en": "Number of hives."},
		Right:       "imkerei.staende.lesen", Input: manifest.ToolInput{Type: "object", AdditionalProperties: new(false)},
	}}
	if _, err := oidc.SetClient(ctx, c.st, c.audit, cliActor, m, []string{redirectOf("imkerei")}, time.Now()); err != nil {
		t.Fatal(err)
	}
	mods, err := mcpModules(ctx, c.st)
	if err != nil || len(mods) != 1 || mods[0].ID != "imkerei" || mods[0].Upstream != "" || mods[0].Name["en"] != "Beekeeping" ||
		len(mods[0].Tools) != 1 || mods[0].Tools[0].Name != "count_hives" {
		t.Fatalf("module without route: %+v, %v", mods, err)
	}
	if _, err := ingress.Set(ctx, c.st, c.audit, cliActor, "imkerei", "http://127.0.0.1:9", time.Now()); err != nil {
		t.Fatal(err)
	}
	if mods, err := mcpModules(ctx, c.st); err != nil || len(mods) != 1 || mods[0].Upstream != "http://127.0.0.1:9" {
		t.Fatalf("active module: %+v, %v", mods, err)
	}
}

// The gateway gets the calendar and counts unread notifications and
// unopened documents of the own account only: read and opened ones do not
// count, an account without a member has no documents.
func TestMCPUnreadWiring(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	c, h, code := newWiredCore(t, st)
	t.Cleanup(c.ingress.Close)
	if c.calendar == nil {
		t.Fatal("no calendar for the gateway")
	}
	admin := newBrowser(t, h)
	admin.setup(code)
	klaus, klausID, _ := invited(t, h, admin, "Klaus")
	klaus.want(klaus.do("PUT", inbox.ConsentPath, map[string]any{"given": true}), http.StatusOK)
	c.inbox = mustInbox(t, c)
	u := mcpUnread{c.notify, c.inbox}

	notes, err := u.UnreadNotifications(ctx, klausID)
	if err != nil {
		t.Fatal(err)
	}
	for i, readAt := range []any{nil, "2026-11-02T08:00:00Z"} {
		if _, err := st.DB().Exec(`INSERT INTO notifications (id, account_id, source, kind, importance, title, url, created_at, read_at)
			VALUES (?, ?, 'core.test', 'test', 'normal', '{"de":"Geheim"}', '', '2026-11-01T08:00:00Z', ?)`,
			fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1), klausID, readAt); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range []string{"k1", "k2"} {
		if _, err := c.inbox.Deliver(ctx, inbox.Input{Source: "core.test", Kind: "invitation", Title: map[string]string{"de": "Einladung"},
			Filename: "e.pdf", Key: key, AllActive: true}, bytes.NewReader(testPDF(key))); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.DB().Exec(`UPDATE inbox_deliveries SET opened_at = '2026-11-02T08:00:00Z'
		WHERE id = (SELECT d.id FROM inbox_deliveries d JOIN inbox_documents x ON x.id = d.document_id WHERE x.sha256 = ?)`,
		fmt.Sprintf("%x", sha256.Sum256(testPDF("k1")))); err != nil {
		t.Fatal(err)
	}
	n, err := u.UnreadNotifications(ctx, klausID)
	if err != nil || n != notes+1 {
		t.Fatalf("notifications = %d, %v; want %d", n, err, notes+1)
	}
	if d, err := u.UnopenedDocuments(ctx, klausID); err != nil || d != 1 {
		t.Fatalf("documents = %d, %v", d, err)
	}
	const lone = "00000000-0000-4000-8000-0000000000ff"
	if _, err := st.DB().Exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, 'Ohne Mitglied', '2026-01-01T00:00:00Z')`, lone); err != nil {
		t.Fatal(err)
	}
	if d, err := u.UnopenedDocuments(ctx, lone); err != nil || d != 0 {
		t.Fatalf("documents without member = %d, %v", d, err)
	}
}
