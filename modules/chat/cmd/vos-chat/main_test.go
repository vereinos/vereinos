package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/vereinos/vereinos/modules/chat/internal/config"
	"github.com/vereinos/vereinos/modules/chat/internal/fakecore"
	"github.com/vereinos/vereinos/modules/chat/internal/retention"
	"github.com/vereinos/vereinos/modules/chat/internal/webui"
)

const (
	issuer    = "https://verein.example"
	moduleURL = "https://chat-k7m2qx9a.verein.example"
	secret    = "client-secret-for-tests-XYZ"
)

// syncBuffer collects log output from several goroutines.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// captureLogs sends slog output to a buffer for the rest of the test.
func captureLogs(t *testing.T) *syncBuffer {
	t.Helper()
	buf := &syncBuffer{}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	return buf
}

type client struct {
	t    *testing.T
	base string
	hc   *http.Client
}

func (c *client) do(method, path string, body any, cookies []*http.Cookie, header ...string) *http.Response {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.base+path, rd)
	if err != nil {
		c.t.Fatal(err)
	}
	if body != nil || method == http.MethodDelete {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", moduleURL)
	}
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	for _, ck := range cookies {
		req.AddCookie(ck)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	return resp
}

func newClient(t *testing.T, base string) *client {
	return &client{t: t, base: base, hc: &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// TestFlowAndLogs runs sign-in, sending, export and erase against the
// running server and checks that no log line carries personal data or a
// secret, then that SIGTERM ends the server quickly.
func TestFlowAndLogs(t *testing.T) {
	logs := captureLogs(t)
	core := fakecore.New(t, issuer, "chat", secret)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{
		ModuleID: "chat", ModuleURL: moduleURL, Issuer: issuer, ClientID: "chat", ClientSecret: secret,
		CoreURL: core.URL(), DataDir: t.TempDir(), RetentionDays: 365,
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, cfg, options{client: core.Server.Client(), listener: ln, streamDuration: 200 * time.Millisecond})
	}()
	c := newClient(t, "http://"+ln.Addr().String())

	var leaks []string // values no log line may hold
	login := func(sub string) *http.Cookie {
		ck, secrets := signIn(t, c, core, sub)
		leaks = append(leaks, secrets...)
		return ck
	}
	ada := login("pairwise-ada-Qw3")
	adaPhone := login("pairwise-ada-Qw3") // a second browser
	bob := login("pairwise-bob-Zt8")

	resp := c.do("POST", "/api/v1/conversations/groups", map[string]any{"name": "Geheimrat", "members": []string{"pairwise-bob-Zt8"}}, []*http.Cookie{ada})
	var g struct {
		ID int64 `json:"id"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&g)
	resp.Body.Close()
	if resp.StatusCode != 201 {
		t.Fatalf("group: %d", resp.StatusCode)
	}
	const body = "Die Kasse ist leer, sagt Ada"
	resp = c.do("POST", fmt.Sprintf("/api/v1/conversations/%d/messages", g.ID), map[string]any{"body": body}, []*http.Cookie{ada})
	resp.Body.Close()
	if resp.StatusCode != 201 {
		t.Fatalf("message: %d", resp.StatusCode)
	}
	// A file: upload in two pieces (one with a wrong offset), send,
	// download, and failures around it.
	const fileName, fileBody = "Geheimplan-Kassenpruefung.pdf", "%PDF-1.7 Inhalt der Kassenpruefung"
	sum := sha256.Sum256([]byte(fileBody))
	leaks = append(leaks, hex.EncodeToString(sum[:]), hex.EncodeToString(sum[:])[:16])
	resp = c.do("POST", fmt.Sprintf("/api/v1/conversations/%d/uploads", g.ID), map[string]any{"name": fileName, "size": len(fileBody)}, []*http.Cookie{ada})
	var up struct {
		ID int64 `json:"id"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&up)
	resp.Body.Close()
	if resp.StatusCode != 201 {
		t.Fatalf("upload: %d", resp.StatusCode)
	}
	piece := func(offset int, data string, ck *http.Cookie) int {
		req, _ := http.NewRequest("PUT", fmt.Sprintf("%s/api/v1/uploads/%d?offset=%d", c.base, up.ID, offset), strings.NewReader(data))
		req.Header.Set("Origin", moduleURL)
		req.Header.Set("Content-Type", "application/octet-stream")
		req.AddCookie(ck)
		resp, err := c.hc.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		return resp.StatusCode
	}
	if piece(0, fileBody[:10], ada) != 200 || piece(3, fileBody[10:], ada) != 409 || piece(0, fileBody, bob) != 404 || piece(10, fileBody[10:], ada) != 200 {
		t.Fatal("upload pieces")
	}
	resp = c.do("POST", fmt.Sprintf("/api/v1/conversations/%d/messages", g.ID), map[string]any{"body": "", "attachments": []int64{up.ID}}, []*http.Cookie{ada})
	resp.Body.Close()
	if resp.StatusCode != 201 {
		t.Fatalf("message with file: %d", resp.StatusCode)
	}
	for _, ck := range []*http.Cookie{bob, ada} {
		resp = c.do("GET", fmt.Sprintf("/api/v1/files/%d", up.ID), nil, []*http.Cookie{ck})
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || string(raw) != fileBody {
			t.Fatalf("download: %d", resp.StatusCode)
		}
	}
	c.do("GET", fmt.Sprintf("/api/v1/files/%d/thumbnail", up.ID), nil, []*http.Cookie{bob}).Body.Close()
	c.do("DELETE", fmt.Sprintf("/api/v1/uploads/%d", up.ID), nil, []*http.Cookie{bob}).Body.Close()

	// Errors are logged too: a forged session, a wrong Origin, a refused
	// call token with the subject in the query.
	c.do("GET", "/api/v1/me", nil, []*http.Cookie{{Name: "__Host-chat_session", Value: "forged-cookie-value"}}).Body.Close()
	c.do("POST", fmt.Sprintf("/api/v1/conversations/%d/messages", g.ID), map[string]any{"body": body}, []*http.Cookie{bob}, "Origin", "https://evil.example").Body.Close()
	c.do("GET", "/vos/export?subject=pairwise-ada-Qw3", nil, nil, "Authorization", "Bearer forged.token.value").Body.Close()
	resp = c.do("GET", "/api/v1/events", nil, []*http.Cookie{bob})
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()

	for _, step := range []struct{ method, target string }{
		{"GET", "/vos/export?subject=pairwise-ada-Qw3"},
		{"GET", fmt.Sprintf("/vos/export/files/%d?subject=pairwise-ada-Qw3", up.ID)},
		{"POST", "/vos/erase?subject=pairwise-ada-Qw3"},
		{"GET", "/vos/health"},
	} {
		tok := core.CallToken(step.method, step.target, time.Now())
		leaks = append(leaks, tok)
		resp := c.do(step.method, step.target, nil, nil, "Authorization", "Bearer "+tok)
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("%s %s: %d %s", step.method, step.target, resp.StatusCode, raw)
		}
		if strings.HasPrefix(step.target, "/vos/export?") && (!strings.Contains(string(raw), body) || !strings.Contains(string(raw), fileName)) {
			t.Fatalf("export without the message: %s", raw)
		}
	}
	// Every session of the erased person is gone at once.
	for _, ck := range []*http.Cookie{ada, adaPhone} {
		resp := c.do("GET", "/api/v1/me", nil, []*http.Cookie{ck})
		resp.Body.Close()
		if resp.StatusCode != 401 {
			t.Fatalf("session after erase: %d", resp.StatusCode)
		}
	}
	if resp := c.do("GET", "/api/v1/me", nil, []*http.Cookie{bob}); resp.StatusCode != 200 {
		t.Fatalf("session of bob after erase: %d", resp.StatusCode)
	} else {
		resp.Body.Close()
	}

	// After the erase the file is gone.
	resp = c.do("GET", fmt.Sprintf("/api/v1/files/%d", up.ID), nil, []*http.Cookie{bob})
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Fatalf("file after erase: %d", resp.StatusCode)
	}

	start := time.Now()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no shutdown within 10 s")
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Fatalf("shutdown took %v", d)
	}

	out := logs.String()
	if testing.Verbose() {
		t.Log(out)
	}
	if !strings.Contains(out, "signed in") || !strings.Contains(out, "erase done") || !strings.Contains(out, "call token refused") {
		t.Fatalf("expected log lines missing:\n%s", out)
	}
	leaks = append(leaks, body, "Geheimrat", fileName, "Geheimplan", fileBody, secret, "forged-cookie-value", "forged.token.value", "subject=", "state=", "code=", "?")
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		for _, l := range leaks {
			if l != "" && strings.Contains(line, l) {
				t.Errorf("log line holds %.20q: %s", l, line)
			}
		}
	}
}

// signIn runs the sign-in of sub through the fake core and returns the
// session cookie and the values of the flow no log may hold.
func signIn(t *testing.T, c *client, core *fakecore.Core, sub string) (*http.Cookie, []string) {
	t.Helper()
	resp := c.do("GET", "/login", nil, nil)
	resp.Body.Close()
	loc, _ := url.Parse(resp.Header.Get("Location"))
	q := loc.Query()
	var binding *http.Cookie
	for _, ck := range resp.Cookies() {
		if ck.Name == "__Host-chat_login" {
			binding = ck
		}
	}
	idt := core.IDToken(core.IDClaims(sub, q.Get("nonce"), time.Now()))
	code := core.IssueCode(q.Get("code_challenge"), q.Get("redirect_uri"), idt)
	resp = c.do("GET", "/callback?"+url.Values{"code": {code}, "state": {q.Get("state")}, "iss": {issuer}}.Encode(), nil, []*http.Cookie{binding})
	resp.Body.Close()
	var session *http.Cookie
	for _, ck := range resp.Cookies() {
		if ck.Name == "__Host-chat_session" {
			session = ck
		}
	}
	if session == nil {
		t.Fatalf("no session for %s: %d", sub, resp.StatusCode)
	}
	return session, []string{sub, q.Get("state"), q.Get("nonce"), code, idt, binding.Value, session.Value}
}

// TestUIDirectoryLogout runs the parts of the web UI against the server:
// the shell without session, names from the core's directory, a direct
// conversation with an account that never opened the chat, and signing
// out. No log line holds a name or the secret.
func TestUIDirectoryLogout(t *testing.T) {
	logs := captureLogs(t)
	core := fakecore.New(t, issuer, "chat", secret)
	const ada, carl = "pairwise-ada-Qw3", "pairwise-carl-Hn5"
	core.SetMembers(fakecore.Member{Sub: ada, Name: "Ada Lovelace"}, fakecore.Member{Sub: carl, Name: "Carl Geheimname"})
	cfg := config.Config{
		ModuleID: "chat", ModuleURL: moduleURL, Issuer: issuer, ClientID: "chat", ClientSecret: secret,
		CoreURL: core.URL(), DataDir: t.TempDir(), RetentionDays: 365,
	}
	ui := webui.New(fstest.MapFS{
		"index.html":  {Data: []byte(`<!doctype html><div id="root"></div>`)},
		"assets/a.js": {Data: []byte("x")},
	})
	a, err := newApp(context.Background(), cfg, options{client: core.Server.Client(), ui: ui})
	if err != nil {
		t.Fatal(err)
	}
	defer a.close()
	c := newClient(t, newServer(t, a.handler))

	// The shell needs no session and is never cached.
	for _, p := range []string{"/", "/c/5", "/neu"} {
		resp := c.do("GET", p, nil, nil)
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || resp.Header.Get("Cache-Control") != "no-store" || !strings.Contains(string(raw), `id="root"`) {
			t.Fatalf("%s: %d %q %s", p, resp.StatusCode, resp.Header.Get("Cache-Control"), raw)
		}
	}
	for _, p := range []string{"/api/unknown", "/vos/x", "/.gitkeep", "/logout"} {
		resp := c.do("GET", p, nil, nil)
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode == 200 || strings.Contains(string(raw), "root") {
			t.Fatalf("%s: %d %s", p, resp.StatusCode, raw)
		}
	}

	session, _ := signIn(t, c, core, ada)
	get := func(path string, ck *http.Cookie) (int, string) {
		resp := c.do("GET", path, nil, []*http.Cookie{ck})
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp.StatusCode, strings.TrimSpace(string(raw))
	}
	if status, body := get("/api/v1/me", session); status != 200 || body != `{"subject":"`+ada+`","name":"Ada Lovelace","core_url":"`+issuer+`","files":{"max_bytes":26214400,"chunk_bytes":2097152}}` {
		t.Fatalf("/me: %d %s", status, body)
	}
	if status, body := get("/api/v1/people", session); status != 200 || !strings.Contains(body, "Carl Geheimname") {
		t.Fatalf("/people: %d %s", status, body)
	}
	// carl never opened the chat; the directory knows him.
	resp := c.do("POST", "/api/v1/conversations/direct", map[string]string{"subject": carl}, []*http.Cookie{session})
	resp.Body.Close()
	if resp.StatusCode != 201 {
		t.Fatalf("direct with carl: %d", resp.StatusCode)
	}
	if n := core.MembersFetches(); n != 1 {
		t.Fatalf("%d directory fetches", n)
	}

	resp = c.do("POST", "/logout", nil, []*http.Cookie{session}, "Origin", moduleURL)
	resp.Body.Close()
	if resp.StatusCode != 204 {
		t.Fatalf("logout: %d", resp.StatusCode)
	}
	if status, _ := get("/api/v1/me", session); status != 401 {
		t.Fatalf("/me after logout: %d", status)
	}

	out := logs.String()
	for _, leak := range []string{"Ada Lovelace", "Carl Geheimname", secret, ada, carl} {
		if strings.Contains(out, leak) {
			t.Fatalf("log holds %q:\n%s", leak, out)
		}
	}
}

// TestNotices: through the whole module a new message tells the absent
// member through the core, by name of nobody; editing, deleting, erasing
// and the retention tell no one, and no log line names anything of it.
func TestNotices(t *testing.T) {
	logs := captureLogs(t)
	core := fakecore.New(t, issuer, "chat", secret)
	const ada, bob = "pairwise-ada-Qw3", "pairwise-bob-Zt8"
	cfg := config.Config{
		ModuleID: "chat", ModuleURL: moduleURL, Issuer: issuer, ClientID: "chat", ClientSecret: secret,
		CoreURL: core.URL(), DataDir: t.TempDir(), RetentionDays: 1,
	}
	a, err := newApp(context.Background(), cfg, options{client: core.Server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	defer a.close()
	c := newClient(t, newServer(t, a.handler))
	adaCk, _ := signIn(t, c, core, ada)
	signIn(t, c, core, bob)
	idle := func() []fakecore.Notification {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for a.notify.Pending() != 0 {
			if time.Now().After(deadline) {
				t.Fatal("notices pending")
			}
			time.Sleep(time.Millisecond)
		}
		return core.Notifications()
	}
	send := func(method, path string, body any) {
		t.Helper()
		resp := c.do(method, path, body, []*http.Cookie{adaCk})
		resp.Body.Close()
		if resp.StatusCode >= 300 {
			t.Fatalf("%s %s: %d", method, path, resp.StatusCode)
		}
	}
	resp := c.do("POST", "/api/v1/conversations/direct", map[string]string{"subject": bob}, []*http.Cookie{adaCk})
	var d struct {
		ID int64 `json:"id"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&d)
	resp.Body.Close()
	resp = c.do("POST", fmt.Sprintf("/api/v1/conversations/%d/messages", d.ID), map[string]string{"body": "Kommst du morgen?"}, []*http.Cookie{adaCk})
	var m struct {
		ID int64 `json:"id"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&m)
	resp.Body.Close()
	got := idle()
	if len(got) != 1 || got[0].Status != 202 || got[0].To.Subject != bob || got[0].Title["de"] != "Neue Direktnachricht" ||
		got[0].URL != fmt.Sprintf("%s/c/%d", moduleURL, d.ID) || strings.Contains(got[0].Body, ada) || strings.Contains(got[0].Body, "morgen") {
		t.Fatalf("notices %+v", got)
	}

	send("PATCH", fmt.Sprintf("/api/v1/messages/%d", m.ID), map[string]string{"body": "Kommst du übermorgen?"})
	send("DELETE", fmt.Sprintf("/api/v1/messages/%d", m.ID), nil)
	send("POST", "/api/v1/conversations/groups", map[string]any{"name": "Kasse", "members": []string{bob}})
	target := "/vos/erase?subject=" + ada
	resp = c.do("POST", target, nil, nil, "Authorization", "Bearer "+core.CallToken("POST", target, time.Now()))
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("erase: %d", resp.StatusCode)
	}
	if n := retention.Once(context.Background(), a.store, a.hub, a.files, cfg.RetentionDays, time.Now().Add(72*time.Hour)); n.Total() == 0 {
		t.Fatal("retention deleted nothing")
	}
	if got := idle(); len(got) != 1 {
		t.Fatalf("%d notices after edit, delete, group, erase and retention", len(got))
	}
	out := logs.String()
	for _, leak := range []string{ada, bob, got[0].Key, "/c/", "Direktnachricht", core.URL(), secret} {
		if strings.Contains(out, leak) {
			t.Fatalf("log holds %q:\n%s", leak, out)
		}
	}
}

func TestWithoutSignIn(t *testing.T) {
	core := fakecore.New(t, issuer, "chat", secret)
	// The supervisor gives VOS_CORE_URL but no VOS_OIDC_*.
	cfg, err := config.Load(func(k string) string {
		return map[string]string{"VOS_MODULE_ID": "chat", "VOS_CORE_URL": core.URL(), "VOS_CHAT_DATA_DIR": t.TempDir()}[k]
	}, nil)
	if err != nil || cfg.SignIn() {
		t.Fatalf("config %+v, %v", cfg, err)
	}
	a, err := newApp(context.Background(), cfg, options{client: core.Server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	defer a.close()
	srv := newServer(t, a.handler)
	c := newClient(t, srv)

	tok := core.CallToken("GET", "/vos/health", time.Now())
	if resp := c.do("GET", "/vos/health", nil, nil, "Authorization", "Bearer "+tok); resp.StatusCode != 200 {
		t.Fatalf("/vos/health: %d", resp.StatusCode)
	}
	for _, p := range []string{"/api/v1/me", "/login", "/callback", "/"} {
		resp := c.do("GET", p, nil, nil)
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 503 || strings.TrimSpace(string(raw)) != `{"error":"sign_in_not_configured"}` {
			t.Fatalf("%s: %d %s", p, resp.StatusCode, raw)
		}
	}
	if resp := c.do("GET", "/nothing", nil, nil); resp.StatusCode != 404 {
		t.Fatalf("/nothing: %d", resp.StatusCode)
	}
}

// TestIssuerFromDiscovery: without VOS_OIDC_ISSUER the module takes the
// issuer from the discovery document of the back channel. Until that
// answers, every call gets the one 401 of the SDK, and after a failure
// the document is asked for again only after 5 s.
func TestIssuerFromDiscovery(t *testing.T) {
	core := fakecore.New(t, issuer, "chat", secret)
	var mu sync.Mutex
	discoveryDown, discoveries := true, 0
	backend, err := url.Parse(core.URL())
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(backend)
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/openid-configuration" {
			mu.Lock()
			discoveries++
			down := discoveryDown
			mu.Unlock()
			if down {
				http.Error(w, "starting", http.StatusServiceUnavailable)
				return
			}
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(front.Close)
	cfg, err := config.Load(func(k string) string {
		return map[string]string{"VOS_MODULE_ID": "chat", "VOS_CORE_URL": front.URL, "VOS_CHAT_DATA_DIR": t.TempDir()}[k]
	}, nil)
	if err != nil || cfg.Issuer != "" {
		t.Fatalf("config %+v, %v", cfg, err)
	}
	var clockMu sync.Mutex
	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		clockMu.Lock()
		defer clockMu.Unlock()
		now = now.Add(d)
	}
	a, err := newApp(context.Background(), cfg, options{client: front.Client(), now: clock})
	if err != nil {
		t.Fatal(err)
	}
	defer a.close()
	c := newClient(t, newServer(t, a.handler))
	health := func() (int, string) {
		t.Helper()
		resp := c.do("GET", "/vos/health", nil, nil, "Authorization", "Bearer "+core.CallToken("GET", "/vos/health", clock()))
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(raw)
	}
	asked := func() int {
		mu.Lock()
		defer mu.Unlock()
		return discoveries
	}

	if status, body := health(); status != 401 || body != "unauthorized\n" {
		t.Fatalf("issuer unknown: %d %q", status, body)
	}
	if asked() != 1 {
		t.Fatalf("discovery asked %d times, want 1", asked())
	}
	mu.Lock()
	discoveryDown = false
	mu.Unlock()
	advance(5*time.Second - time.Nanosecond)
	if status, body := health(); status != 401 || body != "unauthorized\n" || asked() != 1 {
		t.Fatalf("within 5 s of the failure: %d %q, discovery asked %d times", status, body, asked())
	}
	advance(time.Nanosecond)
	if status, body := health(); status != 200 || asked() != 2 {
		t.Fatalf("after 5 s: %d %q, discovery asked %d times", status, body, asked())
	}
	// The issuer holds; the document is not asked for again.
	advance(time.Hour)
	if status, _ := health(); status != 200 || asked() != 2 {
		t.Fatalf("later: %d, discovery asked %d times", status, asked())
	}
}

func newServer(t *testing.T, h http.Handler) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return "http://" + ln.Addr().String()
}

// TestCounters: through the whole module the sum of unread messages goes
// to the core for the top bar: a message to Bob reports 1 for Bob,
// reading reports 0, erasing Ada reports 0 for Ada; the retention asks
// for a full run; no log line names a subject or a number.
func TestCounters(t *testing.T) {
	logs := captureLogs(t)
	core := fakecore.New(t, issuer, "chat", secret)
	const ada, bob = "pairwise-ada-Qw3", "pairwise-bob-Zt8"
	cfg := config.Config{
		ModuleID: "chat", ModuleURL: moduleURL, Issuer: issuer, ClientID: "chat", ClientSecret: secret,
		CoreURL: core.URL(), DataDir: t.TempDir(), RetentionDays: 1,
	}
	a, err := newApp(context.Background(), cfg, options{client: core.Server.Client(), counterTick: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	defer a.close()
	c := newClient(t, newServer(t, a.handler))
	adaCk, _ := signIn(t, c, core, ada)
	bobCk, _ := signIn(t, c, core, bob)
	reported := func() map[string]int {
		t.Helper()
		before := len(core.Counters())
		a.counter.Flush(context.Background())
		out := map[string]int{}
		for _, r := range core.Counters()[before:] {
			if r.Status != 202 {
				t.Fatalf("report answered %d", r.Status)
			}
			for _, n := range r.Counts {
				out[n.Subject] = n.Unread
			}
		}
		return out
	}
	if got := reported(); len(got) != 2 || got[ada] != 0 || got[bob] != 0 {
		t.Fatalf("full run at start: %v", got)
	}
	resp := c.do("POST", "/api/v1/conversations/direct", map[string]string{"subject": bob}, []*http.Cookie{adaCk})
	var d struct {
		ID int64 `json:"id"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&d)
	resp.Body.Close()
	resp = c.do("POST", fmt.Sprintf("/api/v1/conversations/%d/messages", d.ID), map[string]string{"body": "Kommst du morgen?"}, []*http.Cookie{adaCk})
	var m struct {
		ID int64 `json:"id"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&m)
	resp.Body.Close()
	if got := reported(); len(got) != 1 || got[bob] != 1 {
		t.Fatalf("after a message: %v", got)
	}
	resp = c.do("POST", fmt.Sprintf("/api/v1/conversations/%d/read", d.ID), map[string]int64{"message_id": m.ID}, []*http.Cookie{bobCk})
	resp.Body.Close()
	if got := reported(); len(got) != 1 || got[bob] != 0 {
		t.Fatalf("after reading: %v", got)
	}
	resp = c.do("POST", fmt.Sprintf("/api/v1/conversations/%d/messages", d.ID), map[string]string{"body": "Ja!"}, []*http.Cookie{bobCk})
	resp.Body.Close()
	if got := reported(); len(got) != 1 || got[ada] != 1 {
		t.Fatalf("after the answer: %v", got)
	}
	target := "/vos/erase?subject=" + bob
	resp = c.do("POST", target, nil, nil, "Authorization", "Bearer "+core.CallToken("POST", target, time.Now()))
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("erase: %d", resp.StatusCode)
	}
	// Bob's own sum is 0 already; his message was unread for Ada.
	if got := reported(); len(got) != 1 || got[ada] != 0 {
		t.Fatalf("after erasing bob: %v", got)
	}
	if a.counter.Pending() != 0 {
		t.Fatalf("pending = %d", a.counter.Pending())
	}
	a.counter.Full()
	if got := reported(); len(got) != 1 || got[ada] != 0 {
		t.Fatalf("full run after erasing: %v", got)
	}
	out := logs.String()
	for _, leak := range []string{ada, bob, "unread", core.URL(), secret} {
		if strings.Contains(out, leak) {
			t.Fatalf("log holds %q:\n%s", leak, out)
		}
	}
}

// TestRoleGroups: through the whole module a holder creates a role group
// of all holders; the reconciliation brings a new holder in; an erasure
// drops the cached roles, so the erased person does not come back; no
// log line names a subject, a name or the role.
func TestRoleGroups(t *testing.T) {
	logs := captureLogs(t)
	core := fakecore.New(t, issuer, "chat", secret)
	const ada, bob, cem, role = "pairwise-ada-Qw3", "pairwise-bob-Zt8", "pairwise-cem-Rk2", "schwimmtrainer"
	core.SetMembers(fakecore.Member{Sub: ada, Name: "Ada Lovelace"}, fakecore.Member{Sub: bob, Name: "Bob Geheimname"},
		fakecore.Member{Sub: cem, Name: "Cem Unbekannt"})
	core.SetRoles(fakecore.Role{ID: role, Name: "Schwimmtraining", Members: []string{ada, bob}})
	cfg := config.Config{
		ModuleID: "chat", ModuleURL: moduleURL, Issuer: issuer, ClientID: "chat", ClientSecret: secret,
		CoreURL: core.URL(), DataDir: t.TempDir(), RetentionDays: 365,
	}
	a, err := newApp(context.Background(), cfg, options{client: core.Server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	defer a.close()
	c := newClient(t, newServer(t, a.handler))
	adaCk, _ := signIn(t, c, core, ada)
	call := func(method, path string, body any) (int, string) {
		t.Helper()
		resp := c.do(method, path, body, []*http.Cookie{adaCk})
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp.StatusCode, strings.TrimSpace(string(raw))
	}
	if status, body := call("GET", "/api/v1/roles", nil); status != 200 || body != `{"roles":[{"id":"`+role+`","name":"Schwimmtraining","conversation":null}]}` {
		t.Fatalf("/roles: %d %s", status, body)
	}
	status, body := call("POST", "/api/v1/conversations/groups", map[string]string{"name": "Alle Schwimmtrainer", "role": role})
	var g struct {
		ID      int64   `json:"id"`
		Role    *string `json:"role"`
		Members []struct {
			Subject string `json:"subject"`
		} `json:"members"`
	}
	if err := json.Unmarshal([]byte(body), &g); status != 201 || err != nil || g.Role == nil || *g.Role != role || len(g.Members) != 2 {
		t.Fatalf("create: %d %s", status, body)
	}
	members := func() string {
		t.Helper()
		_, body := call("GET", "/api/v1/conversations", nil)
		var list struct {
			Conversations []struct {
				Members []struct {
					Subject string `json:"subject"`
				} `json:"members"`
			} `json:"conversations"`
		}
		if err := json.Unmarshal([]byte(body), &list); err != nil || len(list.Conversations) != 1 {
			t.Fatalf("conversations %s", body)
		}
		var out []string
		for _, m := range list.Conversations[0].Members {
			out = append(out, m.Subject)
		}
		return strings.Join(out, ",")
	}

	// cem gets the role: the next run brings him in.
	core.SetRoles(fakecore.Role{ID: role, Name: "Schwimmtraining", Members: []string{ada, bob, cem}})
	a.roles.Invalidate() // instead of waiting 5 minutes
	if res := a.reconcile.Once(context.Background()); res.Joined != 1 {
		t.Fatalf("reconcile %+v", res)
	}
	if got := members(); got != ada+","+bob+","+cem {
		t.Fatalf("members %s", got)
	}

	// Erasing bob takes him out of the group and drops the cached
	// directories. The role list of the core still names him for a
	// moment, but he is missing from the member directory, so no run
	// brings him back.
	target := "/vos/erase?subject=" + bob
	resp := c.do("POST", target, nil, nil, "Authorization", "Bearer "+core.CallToken("POST", target, time.Now()))
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("erase: %d", resp.StatusCode)
	}
	core.SetMembers(fakecore.Member{Sub: ada, Name: "Ada Lovelace"}, fakecore.Member{Sub: cem, Name: "Cem Unbekannt"})
	if res := a.reconcile.Once(context.Background()); res.Joined != 0 {
		t.Fatalf("reconcile after erasing %+v", res)
	}
	if got := members(); got != ada+","+cem {
		t.Fatalf("members after erasing bob: %s", got)
	}

	out := logs.String()
	for _, leak := range []string{ada, bob, cem, "Lovelace", "Geheimname", "Unbekannt", role, "Schwimmtraining", secret} {
		if strings.Contains(out, leak) {
			t.Fatalf("log holds %q:\n%s", leak, out)
		}
	}
}
