package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/auth"
	"codeberg.org/oerm/vereinos/core/internal/config"
	"codeberg.org/oerm/vereinos/core/internal/ingress"
	"codeberg.org/oerm/vereinos/core/internal/manifest"
)

// runIngressCmd runs `vos-core ingress args…` as the owner of core.db.
func (f *recoverFixture) runIngressCmd(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := runIngress(context.Background(), args, recoverEnv{
		environ: f.environ,
		stdout:  &out,
		stderr:  &errOut,
		euid:    os.Geteuid,
		now:     func() time.Time { return f.now },
	})
	return code, out.String(), errOut.String()
}

func surfaceManifest() *manifest.Manifest {
	m := imkereiManifest()
	m.Ingress = &manifest.Ingress{Port: 3000, Path: "/"}
	return m
}

// registerSurface registers imkerei with ingress as OIDC client.
func (f *recoverFixture) registerSurface() {
	f.t.Helper()
	if code, _, stderr := f.runOIDC("set", "--manifest", f.writeManifest(surfaceManifest()), "--redirect-uri", "/callback"); code != 0 {
		f.t.Fatalf("oidc-client set: %s", stderr)
	}
}

// label returns the stored address of module id, or "".
func (f *recoverFixture) label(id string) string {
	f.t.Helper()
	label, err := ingress.Address(context.Background(), f.st, id)
	if err != nil && !errors.Is(err, ingress.ErrNoAddress) {
		f.t.Fatal(err)
	}
	return label
}

func TestIngressSetListRemove(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	f.registerSurface()
	moduleURL := "http://" + f.label("imkerei") + ".localhost:8300/"
	code, stdout, stderr := f.runIngressCmd("set", "imkerei", "--upstream", "http://imkerei:3000")
	if code != 0 || stdout != "" || !strings.Contains(stderr, "Restart vos-core") || !strings.Contains(stderr, moduleURL) {
		t.Fatalf("set: exit %d, stdout %q, stderr %s", code, stdout, stderr)
	}
	// Options before the ID work as well and replace the entry.
	if code, _, stderr := f.runIngressCmd("set", "--upstream", "unix:/run/vereinos/ingress/imkerei.sock", "imkerei"); code != 0 {
		t.Fatalf("second set: %s", stderr)
	}
	code, list, _ := f.runIngressCmd("list")
	if code != 0 || !strings.Contains(list, "imkerei") || !strings.Contains(list, moduleURL) ||
		!strings.Contains(list, "unix:/run/vereinos/ingress/imkerei.sock") || strings.Contains(list, "imkerei:3000") {
		t.Fatalf("list (exit %d):\n%s", code, list)
	}
	recs := f.auditActions(ingress.ActionSet)
	if len(recs) != 2 || recs[0].Actor != cliActor || recs[0].Target != (audit.Target{Type: ingress.TargetModule, ID: "imkerei"}) {
		t.Fatalf("audit set = %+v", recs)
	}
	code, stdout, stderr = f.runIngressCmd("remove", "imkerei")
	if code != 0 || stdout != "" || !strings.Contains(stderr, "removed") {
		t.Fatalf("remove: exit %d, %s", code, stderr)
	}
	if recs := f.auditActions(ingress.ActionRemove); len(recs) != 1 || recs[0].Target.ID != "imkerei" || recs[0].Actor != cliActor {
		t.Fatalf("audit remove = %+v", recs)
	}
	if code, _, stderr := f.runIngressCmd("remove", "imkerei"); code != exitConfig || !strings.Contains(stderr, "no ingress entry") {
		t.Fatalf("second remove: exit %d, %s", code, stderr)
	}
}

func TestIngressRejects(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	f.registerSurface()
	plain := imkereiManifest()
	plain.ID = "kasse"
	plain.Provides.Rights = nil
	if code, _, stderr := f.runOIDC("set", "--manifest", f.writeManifest(plain), "--redirect-uri", wiredRedirect); code != 0 {
		t.Fatalf("oidc-client set: %s", stderr)
	}
	for name, tc := range map[string]struct {
		args []string
		msg  string
	}{
		"unknown client":        {[]string{"set", "nope", "--upstream", "http://nope:3000"}, "not registered"},
		"invalid id":            {[]string{"set", "Nope!", "--upstream", "http://nope:3000"}, "lowercase letters, digits and dashes"},
		"id no DNS label":       {[]string{"set", "ab-", "--upstream", "http://ab:3000"}, "host name"},
		"manifest no ingress":   {[]string{"set", "kasse", "--upstream", "http://kasse:3000"}, "no web surface"},
		"set without arguments": {[]string{"set"}, "Example:\n  sudo -u vereinos vos-core ingress set imkerei --upstream http://imkerei:3000"},
		"upstream with path":    {[]string{"set", "imkerei", "--upstream", "http://imkerei:3000/app"}, "invalid upstream"},
		"upstream without port": {[]string{"set", "imkerei", "--upstream", "http://imkerei"}, "invalid upstream"},
		"upstream https":        {[]string{"set", "imkerei", "--upstream", "https://imkerei:3000"}, "invalid upstream"},
		"relative socket":       {[]string{"set", "imkerei", "--upstream", "unix:imkerei.sock"}, "invalid upstream"},
		"no upstream":           {[]string{"set", "imkerei"}, "usage: vos-core ingress set"},
		"no id":                 {[]string{"set", "--upstream", "http://imkerei:3000"}, "module ID"},
		"two ids":               {[]string{"set", "imkerei", "--upstream", "http://imkerei:3000", "kasse"}, "module ID"},
		"no subcommand":         {nil, "usage"},
		"unknown subcommand":    {[]string{"reload"}, "usage"},
		"remove without id":     {[]string{"remove"}, "usage"},
		"remove unknown":        {[]string{"remove", "kasse"}, "no ingress entry"},
		"list with argument":    {[]string{"list", "x"}, "usage"},
	} {
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := f.runIngressCmd(tc.args...)
			if code != exitConfig || stdout != "" || !strings.Contains(stderr, tc.msg) {
				t.Fatalf("exit %d, stdout %q, stderr:\n%s\nwant 2 and %q", code, stdout, stderr, tc.msg)
			}
		})
	}
	if code, _, stderr := f.runIngressCmd("set", "--help"); code != 0 || !strings.Contains(stderr, "Example:") || !strings.Contains(stderr, "-upstream") || !strings.Contains(stderr, "restart") {
		t.Errorf("set --help: exit %d, stderr:\n%s", code, stderr)
	}
	if n := countIngress(t, f); n != 0 {
		t.Fatalf("%d entries stored", n)
	}
	if recs := f.auditActions(ingress.ActionSet); len(recs) != 0 {
		t.Fatalf("audit = %+v", recs)
	}
}

func countIngress(t *testing.T, f *recoverFixture) int {
	t.Helper()
	var n int
	if err := f.st.DB().QueryRow(`SELECT COUNT(*) FROM module_ingress`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// set and remove need the existing core.key; list does not.
func TestIngressNeedsCoreKey(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	f.registerSurface()
	if code, _, stderr := f.runIngressCmd("set", "imkerei", "--upstream", "http://imkerei:3000"); code != 0 {
		t.Fatalf("set: %s", stderr)
	}
	if err := os.Remove(filepath.Join(f.dir, auth.KeyFile)); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"set", "imkerei", "--upstream", "http://imkerei:3001"}, {"remove", "imkerei"}} {
		if code, _, stderr := f.runIngressCmd(args...); code != exitConfig || !strings.Contains(stderr, "core.key") {
			t.Fatalf("%s: exit %d, %s", args[0], code, stderr)
		}
	}
	if code, stdout, _ := f.runIngressCmd("list"); code != 0 || !strings.Contains(stdout, "imkerei:3000") {
		t.Fatalf("list: exit %d, %s", code, stdout)
	}
}

func TestIngressNeedsDatabase(t *testing.T) {
	f := newRecoverFixture(t)
	f.environ = []string{f.environ[0], "VOS_DATA_DIR=" + t.TempDir()}
	if code, _, stderr := f.runIngressCmd("list"); code != exitRuntime || !strings.Contains(stderr, "there is no database") {
		t.Fatalf("exit %d, %s", code, stderr)
	}
}

// oidc-client remove takes the ingress entry with it.
func TestOIDCClientRemoveRemovesIngress(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	f.registerSurface()
	if code, _, stderr := f.runIngressCmd("set", "imkerei", "--upstream", "http://imkerei:3000"); code != 0 {
		t.Fatalf("set: %s", stderr)
	}
	if code, _, stderr := f.runOIDC("remove", "imkerei"); code != 0 {
		t.Fatalf("oidc-client remove: %s", stderr)
	}
	if n := countIngress(t, f); n != 0 {
		t.Fatalf("%d entries left", n)
	}
}

// set refuses a public_url with an IP address, which has no subdomains.
func TestIngressSetRefusesIPPublicURL(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	f.registerSurface()
	f.environ = append(f.environ, "VOS_PUBLIC_URL=https://10.0.0.2")
	if code, stdout, stderr := f.runIngressCmd("set", "imkerei", "--upstream", "http://imkerei:3000"); code != exitConfig || stdout != "" || !strings.Contains(stderr, "IP address") {
		t.Fatalf("exit %d, %s", code, stderr)
	}
	if n := countIngress(t, f); n != 0 {
		t.Fatalf("%d entries stored", n)
	}
}

// A core started with an entry serves the module under its subdomain
// without the security headers of the core UI, and the core itself as
// before.
func TestIngressWiring(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	f.registerSurface()
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, r.URL.Path+" "+r.Host+" "+r.Header.Get("X-Forwarded-For")+" "+r.Header.Get("Cookie"))
	}))
	t.Cleanup(up.Close)
	if code, _, stderr := f.runIngressCmd("set", "imkerei", "--upstream", up.URL); code != 0 {
		t.Fatalf("set: %s", stderr)
	}
	c, err := newCore(f.st, config.Defaults(), testKey, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.ingress.Close)
	h, _, err := newHandler(c)
	if err != nil {
		t.Fatal(err)
	}
	host := f.label("imkerei") + ".localhost"
	req := httptest.NewRequest("GET", "http://"+host+":8300/stock", nil)
	req.Header.Set("Cookie", "vos_session=secret")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "/stock "+host+":8300 192.0.2.1 " {
		t.Fatalf("module: %d %q", rec.Code, rec.Body)
	}
	// One CSP: the default of the ingress, not added on top by the core.
	if csp := rec.Header().Values("Content-Security-Policy"); len(csp) != 1 {
		t.Fatalf("CSP of the module answer = %q", csp)
	}
	for url, status := range map[string]int{
		"http://localhost:8300/vos/health":         http.StatusOK,
		"http://unbekannt.localhost:8300/":         http.StatusNotFound,
		"http://imkerei.localhost:8300/stock":      http.StatusNotFound,
		"http://" + host + ":8300/vos/export":      http.StatusNotFound,
		"http://" + host + ":9999/vos/health":      http.StatusOK,
		"http://imkerei.localhost:9999/vos/health": http.StatusOK,
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", url, nil))
		if rec.Code != status {
			t.Errorf("%s: %d, want %d", url, rec.Code, status)
		}
	}
}
