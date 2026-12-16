package main

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/ingress"
	"github.com/vereinos/vereinos/core/internal/oidc"
)

func (f *recoverFixture) redirectURIs(id string) string {
	f.t.Helper()
	var uris string
	if err := f.st.DB().QueryRow(`SELECT redirect_uris FROM oidc_clients WHERE id = ?`, id).Scan(&uris); err != nil {
		f.t.Fatal(err)
	}
	return uris
}

func (f *recoverFixture) countAddresses() int {
	f.t.Helper()
	var n int
	if err := f.st.DB().QueryRow(`SELECT COUNT(*) FROM module_addresses`).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

// The address is made by oidc-client set and kept by ingress set and a
// further oidc-client set; the path form of --redirect-uri lands on it.
func TestModuleAddressStable(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	f.registerSurface()
	label := f.label("imkerei")
	if !ingress.ValidAddress("imkerei", label) {
		t.Fatalf("label %q", label)
	}
	if got, want := f.redirectURIs("imkerei"), `["http://`+label+`.localhost:8300/callback"]`; got != want {
		t.Fatalf("redirect_uris = %s, want %s", got, want)
	}
	if code, _, stderr := f.runIngressCmd("set", "imkerei", "--upstream", "http://imkerei:3000"); code != 0 {
		t.Fatalf("ingress set: %s", stderr)
	}
	f.registerSurface()
	if got := f.label("imkerei"); got != label {
		t.Fatalf("label changed from %q to %q", label, got)
	}
	// ingress remove ends the routing only.
	if code, _, stderr := f.runIngressCmd("remove", "imkerei"); code != 0 {
		t.Fatalf("ingress remove: %s", stderr)
	}
	if code, _, stderr := f.runIngressCmd("set", "imkerei", "--upstream", "http://imkerei:3000"); code != 0 {
		t.Fatalf("ingress set: %s", stderr)
	}
	if got := f.label("imkerei"); got != label {
		t.Fatalf("label changed after ingress remove from %q to %q", label, got)
	}
	recs := f.auditActions(ingress.ActionSet)
	if len(recs) != 2 || recs[0].Details["host"] != label || recs[1].Details["host"] != label {
		t.Fatalf("audit ingress.set = %+v", recs)
	}
}

// A new installation (client removed and registered again) gets a new
// address, and the old host no longer leads to the module.
func TestModuleAddressNewAfterRemove(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	f.registerSurface()
	old := f.label("imkerei")
	if code, _, stderr := f.runIngressCmd("set", "imkerei", "--upstream", "http://imkerei:3000"); code != 0 {
		t.Fatalf("ingress set: %s", stderr)
	}
	code, _, stderr := f.runOIDC("remove", "imkerei")
	if code != 0 || !strings.Contains(stderr, "new address") {
		t.Fatalf("oidc-client remove: exit %d, %s", code, stderr)
	}
	if n := f.countAddresses(); n != 0 {
		t.Fatalf("%d addresses left after remove", n)
	}
	f.registerSurface()
	if got := f.label("imkerei"); got == old || !ingress.ValidAddress("imkerei", got) {
		t.Fatalf("label after a new installation = %q, old %q", got, old)
	}
}

// --redirect-uri as path and the refusal of other subdomains of the core
// host, here with a public host name.
func TestOIDCClientRedirectOnModuleHost(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	f.environ = append(f.environ, "VOS_PUBLIC_URL=https://verein.example")
	path := f.writeManifest(surfaceManifest())

	// The old address <id>.<host>: exit 2, the message names the right one,
	// and no address stays behind.
	code, stdout, stderr := f.runOIDC("set", "--manifest", path, "--redirect-uri", "https://imkerei.verein.example/callback")
	if code != exitConfig || stdout != "" || !strings.Contains(stderr, "https://imkerei-") || !strings.Contains(stderr, ".verein.example/") ||
		!strings.Contains(stderr, "--redirect-uri /callback") {
		t.Fatalf("old host: exit %d, stderr:\n%s", code, stderr)
	}
	if n := f.countAddresses(); n != 0 {
		t.Fatalf("%d addresses after a refused first registration", n)
	}

	if code, _, stderr := f.runOIDC("set", "--manifest", path, "--redirect-uri", "/callback", "--redirect-uri", "https://app.example/cb"); code != 0 {
		t.Fatalf("set: %s", stderr)
	}
	label := f.label("imkerei")
	if got, want := f.redirectURIs("imkerei"), `["https://app.example/cb","https://`+label+`.verein.example/callback"]`; got != want {
		t.Fatalf("redirect_uris = %s, want %s", got, want)
	}
	// The module host in another spelling is the module host.
	if code, _, stderr := f.runOIDC("set", "--manifest", path, "--redirect-uri", "https://"+strings.ToUpper(label)+".Verein.Example/cb"); code != 0 {
		t.Fatalf("module host in capitals: %s", stderr)
	}
	for name, uri := range map[string]string{
		"old host":           "https://imkerei.verein.example/callback",
		"wrong random part":  "https://imkerei-23456789.verein.example/callback",
		"deeper subdomain":   "https://x." + label + ".verein.example/callback",
		"protocol-relative":  "//evil.example/cb",
		"backslash":          `/\evil.example`,
		"fragment in path":   "/callback#x",
		"control in path":    "/call\nback",
		"http on the module": "http://" + label + ".verein.example/callback",
	} {
		code, stdout, stderr := f.runOIDC("set", "--manifest", path, "--redirect-uri", uri)
		if code != exitConfig || stdout != "" {
			t.Errorf("%s: exit %d, stdout %q, stderr:\n%s", name, code, stdout, stderr)
		}
	}
	// Refusals of a registered module keep its address.
	if got := f.label("imkerei"); got != label {
		t.Fatalf("label after refusals = %q, want %q", got, label)
	}
}

// A module without surface has no address: a path is refused, absolute
// URIs on subdomains stay possible (the module runs behind its own proxy).
func TestOIDCClientWithoutSurface(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	f.environ = append(f.environ, "VOS_PUBLIC_URL=https://verein.example")
	code, stdout, stderr := f.runOIDC("set", "--manifest", f.manifestFile(), "--redirect-uri", "/callback")
	if code != exitConfig || stdout != "" || !strings.Contains(stderr, "web surface") {
		t.Fatalf("path: exit %d, %s", code, stderr)
	}
	code, _, stderr = f.runOIDC("set", "--manifest", f.manifestFile(), "--redirect-uri", wiredRedirect)
	if code != 0 || strings.Contains(stderr, "module_url") {
		t.Fatalf("absolute: exit %d, %s", code, stderr)
	}
	if n := f.countAddresses(); n != 0 {
		t.Fatalf("%d addresses for a module without surface", n)
	}
	code, list, _ := f.runOIDC("list")
	if want := fmt.Sprintf("%-9s%-5s%-35s%s\n", "imkerei", "-", wiredRedirect, "2026-10-22T09:00:00Z"); code != 0 || !strings.HasSuffix(list, want) {
		t.Fatalf("list:\n%s\nwant last line %q", list, want)
	}
}

// The messages of oidc-client set, ingress set and both lists name the
// module URL with its label.
func TestModuleAddressGolden(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	code, stdout, stderr := f.runOIDC("set", "--manifest", f.writeManifest(surfaceManifest()), "--redirect-uri", "/callback")
	if code != 0 {
		t.Fatalf("oidc-client set: %s", stderr)
	}
	label := f.label("imkerei")
	moduleURL := "http://" + label + ".localhost:8300/"
	if want := "Client \"imkerei\" is registered. Give the module these settings:\n" +
		"  issuer:        http://localhost:8300 (discovery: http://localhost:8300" + oidc.DiscoveryPath + ")\n" +
		"  client_id:     imkerei\n" +
		"  module_url:    " + moduleURL + "\n" +
		"  client_secret: the line on stdout. It is shown only now; `set` again makes a new one and the old one stops working.\n" +
		"Restart vos-core so that roles can grant the rights of the module.\n"; stderr != want {
		t.Errorf("oidc-client set stderr:\n%s\nwant:\n%s", stderr, want)
	}
	if strings.Count(stdout, "\n") != 1 {
		t.Errorf("stdout = %q", stdout)
	}

	code, stdout, stderr = f.runIngressCmd("set", "imkerei", "--upstream", "http://imkerei:3000")
	if want := "Module \"imkerei\" is set. " + restartHint + "; then it opens under " + moduleURL + " (the host name needs DNS, see docs/ingress.md).\n"; code != 0 || stdout != "" || stderr != want {
		t.Errorf("ingress set: exit %d, stderr:\n%s\nwant:\n%s", code, stderr, want)
	}

	_, list, _ := f.runIngressCmd("list")
	if want := fmt.Sprintf("%-9s%-41s%-21s%s\n%-9s%-41s%-21s%s\n", "ID", "URL", "UPSTREAM", "UPDATED",
		"imkerei", moduleURL, "http://imkerei:3000", "2026-10-22T09:00:00Z"); list != want {
		t.Errorf("ingress list:\n%s\nwant:\n%s", list, want)
	}
	_, list, _ = f.runOIDC("list")
	if want := fmt.Sprintf("%-9s%-41s%-49s%s\n%-9s%-41s%-49s%s\n", "ID", "URL", "REDIRECT_URIS", "UPDATED",
		"imkerei", moduleURL, moduleURL+"callback", "2026-10-22T09:00:00Z"); list != want {
		t.Errorf("oidc-client list:\n%s\nwant:\n%s", list, want)
	}
}

// An entry from before migration 0016 has no address: the core does not
// serve it and warns; ingress set makes an address and points to the
// redirect URI, which still lies on the old host.
func TestModuleAddressLegacyEntry(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	f.registerSurface()
	old := f.label("imkerei")
	if code, _, stderr := f.runIngressCmd("set", "imkerei", "--upstream", "http://imkerei:3000"); code != 0 {
		t.Fatalf("ingress set: %s", stderr)
	}
	if _, err := f.st.DB().Exec(`DELETE FROM module_addresses`); err != nil {
		t.Fatal(err)
	}
	_, list, _ := f.runIngressCmd("list")
	if !strings.Contains(list, "run vos-core ingress set again") {
		t.Fatalf("ingress list:\n%s", list)
	}
	var warnings bytes.Buffer
	mods, err := ingress.Load(context.Background(), f.st, slog.New(slog.NewTextHandler(&warnings, nil)))
	if err != nil || len(mods) != 0 || !strings.Contains(warnings.String(), "vos-core ingress set` again") || !strings.Contains(warnings.String(), "module=imkerei") {
		t.Fatalf("load: %+v, %v, warnings:\n%s", mods, err, warnings.String())
	}

	code, _, stderr := f.runIngressCmd("set", "imkerei", "--upstream", "http://imkerei:3000")
	label := f.label("imkerei")
	if label == "" || label == old {
		t.Fatalf("label %q, old %q", label, old)
	}
	want := "No redirect URI of the module is on " + label + ".localhost, so sign-in fails there. Run `vos-core oidc-client set --manifest modules/imkerei/module.json --redirect-uri /callback` (or the callback path of the module) and give the module the new client_secret.\n"
	if code != 0 || !strings.HasSuffix(stderr, want) {
		t.Fatalf("ingress set: exit %d, stderr:\n%s\nwant suffix:\n%s", code, stderr, want)
	}
	if mods, err := ingress.Load(context.Background(), f.st, quietLogger()); err != nil || len(mods) != 1 || mods[0].Label != label {
		t.Fatalf("load after set: %+v, %v", mods, err)
	}
	// After oidc-client set the hint is gone.
	f.registerSurface()
	if code, _, stderr := f.runIngressCmd("set", "imkerei", "--upstream", "http://imkerei:3000"); code != 0 || strings.Contains(stderr, "No redirect URI") {
		t.Fatalf("ingress set: exit %d, %s", code, stderr)
	}
}

func quietLogger() *slog.Logger { return slog.New(slog.DiscardHandler) }
