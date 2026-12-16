package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/ai"
	"github.com/vereinos/vereinos/core/internal/backchannel"
	"github.com/vereinos/vereinos/core/internal/calendar"
	"github.com/vereinos/vereinos/core/internal/counters"
	"github.com/vereinos/vereinos/core/internal/inbox"
	"github.com/vereinos/vereinos/core/internal/ingress"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/modules"
	"github.com/vereinos/vereinos/core/internal/notify"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
	"github.com/vereinos/vereinos/core/internal/tiles"
)

// The fixture of the back channel and the tests that run over the sockets
// and over TCP alike; without build tag, so the TCP half runs on every
// system.

// lockedLog is a log the test reads while servers write to it.
type lockedLog struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lockedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// backFixture is a wired core with two modules behind relays (imkerei
// and kasse), its back channel listening, and a signed-in admin.
type backFixture struct {
	t       *testing.T
	c       *core
	h       http.Handler
	admin   *browser
	secrets map[string]string
	idir    string
	logs    *lockedLog
	clock   *backClock
	clients map[string]*http.Client
	// ports are the ports of the back channel over TCP by module; nil
	// with the sockets.
	ports map[string]int
}

type backClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *backClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func moduleManifest(id string) *manifest.Manifest {
	m := surfaceManifest()
	if id != "imkerei" {
		m.ID, m.Name, m.Provides.Rights = id, map[string]string{"en": id}, []string{id + ".buchen"}
	}
	m.Permissions = []string{manifest.NotificationsSend, manifest.TilesWrite, manifest.CalendarWrite, manifest.InboxDeliver}
	return m
}

func newBackFixture(t *testing.T) *backFixture { return newBackFixtureOver(t, false) }

// newBackFixtureOver is newBackFixture over TCP (dev_relay_ports) or the
// sockets.
func newBackFixtureOver(t *testing.T, tcp bool) *backFixture {
	t.Helper()
	if !tcp && runtime.GOOS == "windows" {
		t.Skip("the sockets of the back channel are for Linux servers")
	}
	ctx := context.Background()
	st := storetest.New(t)
	c, h, code := newWiredCore(t, st)
	t.Cleanup(c.ingress.Close)
	f := &backFixture{t: t, c: c, h: h, admin: newBrowser(t, h), secrets: map[string]string{}, logs: &lockedLog{}, clients: map[string]*http.Client{},
		clock: &backClock{t: time.Date(2026, 10, 26, 9, 0, 0, 0, time.UTC)}}
	f.admin.setup(code)
	tmp := ""
	if runtime.GOOS != "windows" {
		tmp = "/tmp"
	}
	base, err := os.MkdirTemp(tmp, "vk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })
	c.supervisorSocket = filepath.Join(base, "s.sock")
	f.idir = ingressDirOf(c.supervisorSocket)
	if tcp {
		c.devRelayPorts, f.ports = freeRelayBase(t), map[string]int{}
	}
	p := provisioner{c: c, ingressDir: f.idir}
	for i, id := range []string{"imkerei", "kasse"} {
		secret, err := oidc.SetClient(ctx, st, c.audit, cliActor, moduleManifest(id), []string{redirectOf(id)}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		f.secrets[id] = secret
		up, err := p.upstream(id)
		if tcp {
			h := c.devRelayPorts + 2*i
			up, f.ports[id] = relayUpstream(h), h+1
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ingress.Set(ctx, st, c.audit, cliActor, id, up, time.Now()); err != nil {
			t.Fatal(err)
		}
		if !tcp {
			f.mkdir(id)
		}
	}
	if err := c.reloadModules(ctx); err != nil {
		t.Fatal(err)
	}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(f.logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	var back http.Handler
	if f.h, back, err = newHandler(c); err != nil {
		t.Fatal(err)
	}
	f.admin.h = f.h
	if err := c.startBackchannel(back, func(o *backchannel.Options) { o.Tick = make(chan time.Time); o.Now = f.clock.now }); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.stopBackchannel)
	return f
}

func redirectOf(id string) string { return "https://" + id + ".verein.example/callback" }

// mkdir makes the socket directory of module id as the supervisor does.
func (f *backFixture) mkdir(id string) {
	f.t.Helper()
	dir := filepath.Join(f.idir, id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.Chmod(dir, os.ModeSticky|0o733); err != nil {
		f.t.Fatal(err)
	}
}

func (f *backFixture) socket(id string) string { return filepath.Join(f.idir, id, "core.sock") }

// client sends requests over the back channel of module id, as the
// relay passes them on. One per module: idle connections count towards
// the limit of the module.
func (f *backFixture) client(id string) *http.Client {
	if c := f.clients[id]; c != nil {
		return c
	}
	network, addr := "unix", f.socket(id)
	if f.ports != nil {
		network, addr = "tcp", "127.0.0.1:"+strconv.Itoa(f.ports[id])
	}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, addr)
		},
	}
	f.t.Cleanup(tr.CloseIdleConnections)
	c := &http.Client{Timeout: 10 * time.Second, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	f.clients[id] = c
	return c
}

type backReply struct {
	status int
	header http.Header
	body   string
}

// over sends method and path over the back channel of module id.
func (f *backFixture) over(id, method, path string, body io.Reader, mods ...func(*http.Request)) backReply {
	f.t.Helper()
	req, err := http.NewRequest(method, manifest.CoreURL+path, body)
	if err != nil {
		f.t.Fatal(err)
	}
	for _, m := range mods {
		m(req)
	}
	res, err := f.client(id).Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return backReply{res.StatusCode, res.Header, string(b)}
}

// main sends the same request to the main handler.
func (f *backFixture) main(method, path string, body io.Reader, mods ...func(*http.Request)) backReply {
	req := httptest.NewRequest(method, path, body)
	for _, m := range mods {
		m(req)
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	return backReply{rec.Code, rec.Header(), rec.Body.String()}
}

func basic(id, secret string) func(*http.Request) {
	return func(r *http.Request) { r.SetBasicAuth(id, secret) }
}

func header(k, v string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set(k, v) }
}

func (f *backFixture) withSession() func(*http.Request) {
	return func(r *http.Request) {
		r.AddCookie(&http.Cookie{Name: f.admin.cookie.Name, Value: f.admin.cookie.Value})
	}
}

// code runs authorize for module id as the admin and returns the code.
func (f *backFixture) code(id string) (code, verifier string) {
	f.t.Helper()
	verifier = strings.Repeat("v", 43)
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"response_type": {"code"}, "client_id": {id}, "redirect_uri": {redirectOf(id)}, "scope": {"openid"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
	}
	r := f.main("GET", oidc.AuthorizePath+"?"+q.Encode(), nil, f.withSession())
	loc, err := url.Parse(r.header.Get("Location"))
	if r.status != http.StatusFound || err != nil || loc.Query().Get("code") == "" {
		f.t.Fatalf("authorize: %d %v", r.status, r.header)
	}
	return loc.Query().Get("code"), verifier
}

func tokenBody(id, code, verifier string) io.Reader {
	return strings.NewReader(url.Values{"grant_type": {"authorization_code"}, "code": {code},
		"redirect_uri": {redirectOf(id)}, "code_verifier": {verifier}}.Encode())
}

var form = header("Content-Type", "application/x-www-form-urlencoded")

// Acceptance 5: the paths of the allowlist answer as in the main handler,
// all others 404 – with a valid session cookie and X-Forwarded-For too.
func TestBackchannelAllowlist(t *testing.T) {
	overBoth(t, testBackchannelAllowlist)
}

// overBoth runs test over the sockets and over TCP (dev_relay_ports).
func overBoth(t *testing.T, test func(t *testing.T, f *backFixture)) {
	for name, tcp := range map[string]bool{"socket": false, "tcp": true} {
		t.Run(name, func(t *testing.T) { test(t, newBackFixtureOver(t, tcp)) })
	}
}

func testBackchannelAllowlist(t *testing.T, f *backFixture) {
	if f.ports == nil {
		if fi, err := os.Lstat(f.socket("imkerei")); err != nil || fi.Mode() != os.ModeSocket|0o666 {
			t.Fatalf("socket: %v %v", fi, err)
		}
	}
	type req struct {
		method, path, body string
		mods               []func(*http.Request)
	}
	same := []req{
		{"GET", oidc.JWKSPath, "", nil},
		{"POST", oidc.TokenPath, "grant_type=authorization_code&code=x", []func(*http.Request){form}},
		{"POST", oidc.TokenPath, "", []func(*http.Request){basic("imkerei", f.secrets["imkerei"])}},
		{"GET", oidc.UserInfoPath, "", nil},
		{"POST", oidc.UserInfoPath, "", []func(*http.Request){header("Authorization", "Bearer x")}},
		{"POST", notify.ModulePath, `{}`, nil},
		{"GET", notify.ModulePath, "", nil},
		{"POST", tiles.ModulePath, `{}`, []func(*http.Request){basic("imkerei", "wrong")}},
		{"POST", counters.ModulePath, `{}`, []func(*http.Request){basic("imkerei", "wrong")}},
		{"PUT", calendar.EventsPath + "/k1", `{}`, nil},
		{"POST", inbox.DocumentsPath, ``, nil},
		{"GET", inbox.ModulePrefix + "/x", ``, nil},
	}
	for _, r := range same {
		name := r.method + " " + r.path
		for _, extra := range [][]func(*http.Request){nil, {f.withSession(), header("X-Forwarded-For", "203.0.113.9")}} {
			mods := append(append([]func(*http.Request){}, r.mods...), extra...)
			want := f.main(r.method, r.path, strings.NewReader(r.body), mods...)
			got := f.over("imkerei", r.method, r.path, strings.NewReader(r.body), mods...)
			if got.status != want.status || got.body != want.body {
				t.Errorf("%s: back %d %s, main %d %s", name, got.status, got.body, want.status, want.body)
			}
			if got.status == http.StatusNotFound && !strings.HasSuffix(r.path, "/x") {
				t.Errorf("%s: 404", name)
			}
		}
	}
	// The session counts nowhere: userinfo with the cookie alone stays 401.
	if r := f.over("imkerei", "GET", oidc.UserInfoPath, nil, f.withSession()); r.status != http.StatusUnauthorized {
		t.Errorf("userinfo with session cookie: %d", r.status)
	}
	if r := f.over("imkerei", "GET", oidc.DiscoveryPath, nil); r.status != http.StatusOK {
		t.Errorf("discovery: %d", r.status)
	}
	for _, r := range []req{
		{"GET", oidc.AuthorizePath + "?client_id=imkerei", "", nil},
		{"GET", "/api/v1/members", "", nil},
		{"GET", modules.Prefix, "", nil},
		{"POST", modules.Prefix + "/imkerei/install", "", nil},
		{"GET", "/api/v1/auth/status", "", nil},
		{"POST", "/api/v1/auth/logout", "", nil},
		{"GET", "/vos/health", "", nil},
		{"GET", "/", "", nil},
		{"GET", "/verwaltung", "", nil},
		{"GET", "/oidc", "", nil},
		{"GET", oidc.TokenPath, "", nil},
		{"DELETE", oidc.JWKSPath, "", nil},
		{"GET", "/api/v1/module", "", nil},
		{"GET", "/api/v1/notifications", "", nil},
		{"GET", ai.Prefix, "", nil},
		{"POST", ai.TestPath, "", nil},
	} {
		// The main handler answers these for an admin.
		for _, extra := range [][]func(*http.Request){nil, {f.withSession(), header("X-Forwarded-For", "203.0.113.9"), header("Origin", "http://localhost:8300")}} {
			got := f.over("imkerei", r.method, r.path, strings.NewReader(r.body), extra...)
			if got.status != http.StatusNotFound || strings.TrimSpace(got.body) != `{"error":"not_found"}` {
				t.Errorf("%s %s: %d %s", r.method, r.path, got.status, got.body)
			}
		}
	}
	if r := f.main("GET", "/api/v1/members", nil, f.withSession()); r.status != http.StatusOK {
		t.Fatalf("main handler: members for the admin: %d", r.status)
	}
	if r := f.main("GET", ai.Prefix, nil, f.withSession()); r.status != http.StatusOK || !strings.Contains(r.body, `"configured":false`) {
		t.Fatalf("main handler: AI setup for the admin: %d %s", r.status, r.body)
	}
}

// Acceptance 6 (and 8 of the development over TCP): the socket, or the
// port, names the module; the credentials of another module are invalid
// there.
func TestBackchannelBindsModule(t *testing.T) {
	overBoth(t, testBackchannelBindsModule)
}

func testBackchannelBindsModule(t *testing.T, f *backFixture) {
	code, verifier := f.code("kasse")
	r := f.over("imkerei", "POST", oidc.TokenPath, tokenBody("kasse", code, verifier), form, basic("kasse", f.secrets["kasse"]))
	if r.status != http.StatusUnauthorized || !strings.Contains(r.body, `"invalid_client"`) {
		t.Fatalf("kasse at the socket of imkerei: %d %s", r.status, r.body)
	}
	r = f.over("kasse", "POST", oidc.TokenPath, tokenBody("kasse", code, verifier), form, basic("kasse", f.secrets["kasse"]))
	if r.status != http.StatusOK {
		t.Fatalf("kasse at its own socket with the same code: %d %s", r.status, r.body)
	}
	var tr struct {
		AccessToken string `json:"access_token"`
		IDToken     string `json:"id_token"`
	}
	if err := json.Unmarshal([]byte(r.body), &tr); err != nil {
		t.Fatal(err)
	}
	bearer := header("Authorization", "Bearer "+tr.AccessToken)
	if r := f.over("imkerei", "GET", oidc.UserInfoPath, nil, bearer); r.status != http.StatusUnauthorized {
		t.Fatalf("userinfo with the token of kasse at imkerei: %d", r.status)
	}
	if r := f.over("kasse", "GET", oidc.UserInfoPath, nil, bearer); r.status != http.StatusOK || !strings.Contains(r.body, `"sub"`) {
		t.Fatalf("userinfo at kasse: %d %s", r.status, r.body)
	}
	note := `{"to":{"role":"admin"},"kind":"x","title":{"de":"T"},"text":{"de":"T"}}`
	for id, want := range map[string]int{"imkerei": http.StatusUnauthorized, "kasse": http.StatusBadRequest} {
		r := f.over(id, "POST", notify.ModulePath, strings.NewReader(note), header("Content-Type", "application/json"), basic("kasse", f.secrets["kasse"]))
		if r.status != want {
			t.Errorf("notification as kasse at %s: %d %s, want %d", id, r.status, r.body, want)
		}
	}
	// The public way is unchanged.
	code, verifier = f.code("kasse")
	if r := f.main("POST", oidc.TokenPath, tokenBody("kasse", code, verifier), form, basic("kasse", f.secrets["kasse"])); r.status != http.StatusOK {
		t.Fatalf("public token endpoint: %d %s", r.status, r.body)
	}
	for _, s := range []string{f.secrets["kasse"], f.secrets["imkerei"], tr.AccessToken, code, f.idir, "203.0.113"} {
		if strings.Contains(f.logs.String(), s) {
			t.Errorf("log holds %q:\n%s", s, f.logs.String())
		}
	}
}
