//go:build unix

package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/backchannel"
	"codeberg.org/oerm/vereinos/core/internal/calendar"
	"codeberg.org/oerm/vereinos/core/internal/inbox"
	"codeberg.org/oerm/vereinos/core/internal/ingress"
	"codeberg.org/oerm/vereinos/core/internal/manifest"
	"codeberg.org/oerm/vereinos/core/internal/modules"
	"codeberg.org/oerm/vereinos/core/internal/notify"
	"codeberg.org/oerm/vereinos/core/internal/oidc"
	"codeberg.org/oerm/vereinos/core/internal/store/storetest"
	"codeberg.org/oerm/vereinos/core/internal/tiles"
)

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

func newBackFixture(t *testing.T) *backFixture {
	t.Helper()
	ctx := context.Background()
	st := storetest.New(t)
	c, h, code := newWiredCore(t, st)
	t.Cleanup(c.ingress.Close)
	f := &backFixture{t: t, c: c, h: h, admin: newBrowser(t, h), secrets: map[string]string{}, logs: &lockedLog{}, clients: map[string]*http.Client{},
		clock: &backClock{t: time.Date(2026, 10, 26, 9, 0, 0, 0, time.UTC)}}
	f.admin.setup(code)
	base, err := os.MkdirTemp("/tmp", "vk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })
	c.supervisorSocket = filepath.Join(base, "s.sock")
	f.idir = ingressDirOf(c.supervisorSocket)
	p := provisioner{c: c, ingressDir: f.idir}
	for _, id := range []string{"imkerei", "kasse"} {
		secret, err := oidc.SetClient(ctx, st, c.audit, cliActor, moduleManifest(id), []string{redirectOf(id)}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		f.secrets[id] = secret
		up, err := p.upstream(id)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ingress.Set(ctx, st, c.audit, cliActor, id, up, time.Now()); err != nil {
			t.Fatal(err)
		}
		f.mkdir(id)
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
	sock := f.socket(id)
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", sock)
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
	f := newBackFixture(t)
	if fi, err := os.Lstat(f.socket("imkerei")); err != nil || fi.Mode() != os.ModeSocket|0o666 {
		t.Fatalf("socket: %v %v", fi, err)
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
}

// Acceptance 6: the socket names the module; the credentials of another
// module are invalid there.
func TestBackchannelBindsModule(t *testing.T) {
	f := newBackFixture(t)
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

// Acceptance 7.
func TestBackchannelDiscovery(t *testing.T) {
	f := newBackFixture(t)
	var back, public map[string]any
	if err := json.Unmarshal([]byte(f.over("imkerei", "GET", oidc.DiscoveryPath, nil).body), &back); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(f.main("GET", oidc.DiscoveryPath, nil).body), &public); err != nil {
		t.Fatal(err)
	}
	const pub = "http://localhost:8300"
	for k, want := range map[string]string{
		"issuer": pub, "authorization_endpoint": pub + "/oidc/authorize",
		"token_endpoint": "http://core:8080/oidc/token", "userinfo_endpoint": "http://core:8080/oidc/userinfo", "jwks_uri": "http://core:8080/oidc/jwks",
	} {
		if back[k] != want {
			t.Errorf("back %s = %v, want %s", k, back[k], want)
		}
	}
	for k, want := range map[string]string{"issuer": pub, "token_endpoint": pub + "/oidc/token", "jwks_uri": pub + "/oidc/jwks"} {
		if public[k] != want {
			t.Errorf("public %s = %v, want %s", k, public[k], want)
		}
	}
}

// Acceptance 8: body limit and rate limit per module; nothing of the
// requests in the log.
func TestBackchannelLimits(t *testing.T) {
	f := newBackFixture(t)
	// More than 12 MiB announced: 413 before the body.
	c, err := net.Dial("unix", f.socket("imkerei"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	fmt.Fprintf(c, "POST %s HTTP/1.1\r\nHost: core:8080\r\nContent-Type: application/pdf\r\nContent-Length: %d\r\n\r\n", inbox.DocumentsPath, backchannel.MaxBody+1)
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	res, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil || res.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("large body: %v %v", res, err)
	}

	secretQuery := "?access_token=geheim-token"
	var limited backReply
	for i := range backchannel.Burst + 1 {
		r := f.over("imkerei", "GET", oidc.JWKSPath+secretQuery, nil, header("Authorization", "Bearer geheim-bearer"))
		if r.status == http.StatusTooManyRequests {
			if i < backchannel.Burst-1 {
				t.Fatalf("429 after %d requests", i)
			}
			limited = r
			break
		}
	}
	if limited.status != http.StatusTooManyRequests || limited.header.Get("Retry-After") != "1" {
		t.Fatalf("no 429 after the burst: %+v", limited)
	}
	if r := f.over("kasse", "GET", oidc.JWKSPath, nil); r.status != http.StatusOK {
		t.Fatalf("kasse during the limit of imkerei: %d", r.status)
	}
	// A second later 20 more.
	f.clock.mu.Lock()
	f.clock.t = f.clock.t.Add(time.Second)
	f.clock.mu.Unlock()
	if r := f.over("imkerei", "GET", oidc.JWKSPath, nil); r.status != http.StatusOK {
		t.Fatalf("after a second: %d", r.status)
	}
	log := f.logs.String()
	if !strings.Contains(log, "rate limit") || !strings.Contains(log, "module=imkerei") {
		t.Fatalf("no warning: %s", log)
	}
	for _, s := range []string{"geheim", "jwks", "access_token", "Bearer", f.idir, "Content-Length"} {
		if strings.Contains(log, s) {
			t.Errorf("log holds %q:\n%s", s, log)
		}
	}
}

// Acceptance 9: install through the core serves core.sock without a
// restart, remove takes it away; requests during reloads go on.
func TestBackchannelFollowsInstall(t *testing.T) {
	f := newProvisionFixture(t)
	h, back, err := newHandler(f.c)
	if err != nil {
		t.Fatal(err)
	}
	f.admin.h = h
	if err := f.c.startBackchannel(back, func(o *backchannel.Options) { o.Tick = make(chan time.Time) }); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.c.stopBackchannel)
	dir := filepath.Join(f.sup.dir, "ingress", "imkerei")
	sock := filepath.Join(dir, "core.sock")
	// The supervisor makes the directory during the job.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(sock); !os.IsNotExist(err) {
		t.Fatalf("socket before install: %v", err)
	}
	f.admin.want(f.install(), http.StatusAccepted)
	fi, err := os.Lstat(sock)
	if err != nil || fi.Mode()&os.ModeSocket == 0 {
		t.Fatalf("no socket after install: %v", err)
	}
	cl := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", sock)
		},
	}}
	get := func() int {
		res, err := cl.Get(manifest.CoreURL + oidc.JWKSPath)
		if err != nil {
			return 0
		}
		_, _ = io.Copy(io.Discard, res.Body)
		res.Body.Close()
		return res.StatusCode
	}
	if code := get(); code != http.StatusOK {
		t.Fatalf("jwks over the back channel: %d", code)
	}

	// Reloads while requests run: the socket stays, the requests succeed.
	var wg sync.WaitGroup
	var bad atomic.Int32
	stop := make(chan struct{})
	for range 4 {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				switch get() {
				case http.StatusOK, http.StatusTooManyRequests:
				default:
					bad.Add(1)
				}
			}
		})
	}
	for range 20 {
		if err := f.c.reloadModules(context.Background()); err != nil {
			t.Error(err)
		}
	}
	close(stop)
	wg.Wait()
	if bad.Load() != 0 {
		t.Fatalf("%d failed requests during the reloads", bad.Load())
	}
	if fi2, err := os.Lstat(sock); err != nil || !os.SameFile(fi, fi2) {
		t.Fatalf("socket made anew by a reload: %v", err)
	}

	f.admin.want(f.admin.do("POST", modules.Prefix+"/imkerei/remove", map[string]any{"purge": false}), http.StatusAccepted)
	if _, err := os.Lstat(sock); !os.IsNotExist(err) {
		t.Fatalf("socket after remove: %v", err)
	}
}

// Without supervisor_socket there is no relay and no back channel.
func TestBackchannelNeedsSupervisor(t *testing.T) {
	c, _, _ := newWiredCore(t, storetest.New(t))
	t.Cleanup(c.ingress.Close)
	_, back, err := newHandler(c)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.startBackchannel(back, nil); err != nil || c.back != nil {
		t.Fatalf("back channel without supervisor: %v %v", c.back, err)
	}
	c.stopBackchannel()
	if err := c.reloadModules(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// Only modules whose upstream is the socket of their relay as the core
// derives it get a back channel.
func TestRelayedModules(t *testing.T) {
	c := &core{supervisorSocket: "/run/vereinos-supervisor/supervisor.sock"}
	snap := &moduleSnapshot{upstreams: map[string]string{
		"imkerei": "unix:/run/vereinos-supervisor/ingress/imkerei/http.sock",
		"kasse":   "http://127.0.0.1:3001",
		"lager":   "unix:/run/vereinos-supervisor/ingress/imkerei/http.sock",
		"halle":   "unix:/tmp/halle/http.sock",
		"chor":    "unix:/run/vereinos-supervisor/ingress/chor/http.sock",
	}}
	got := c.relayedModules(snap)
	if strings.Join(got, ",") != "chor,imkerei" {
		t.Fatalf("relayed: %v", got)
	}
}
