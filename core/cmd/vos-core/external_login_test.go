package main

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/auth/extoidc/extoidctest"
	"github.com/vereinos/vereinos/core/internal/config"
)

const extSecret = "very-secret-value"

// runExt runs `vos-core external-login args…` with stdin and client.
func (f *recoverFixture) runExt(stdin string, client *http.Client, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := runExternalLogin(context.Background(), args, recoverEnv{
		environ:    f.environ,
		stdout:     &out,
		stderr:     &errOut,
		euid:       os.Geteuid,
		now:        func() time.Time { return f.now },
		stdin:      strings.NewReader(stdin),
		httpClient: client,
	})
	return code, out.String(), errOut.String()
}

func (f *recoverFixture) providerRow(id string) (enabled bool, sealed []byte, issuer string) {
	f.t.Helper()
	if err := f.st.DB().QueryRow(`SELECT enabled, client_secret_enc, issuer FROM external_providers WHERE id = ?`, id).Scan(&enabled, &sealed, &issuer); err != nil {
		f.t.Fatal(err)
	}
	return enabled, sealed, issuer
}

func TestExternalLoginSet(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	code, stdout, stderr := f.runExt(extSecret+"\n", nil, "set", "--id", "google", "--preset", "google", "--client-id", "cid.apps", "--client-secret-stdin")
	if code != 0 {
		t.Fatalf("exit %d:\n%s", code, stderr)
	}
	if want := auth.ExternalRedirectURI(config.Defaults().PublicURL) + "\n"; stdout != want {
		t.Fatalf("stdout %q, want %q", stdout, want)
	}
	if strings.Contains(stderr, extSecret) || !strings.Contains(stderr, "switched off") || !strings.Contains(stderr, "external-login enable google") {
		t.Fatalf("stderr:\n%s", stderr)
	}
	enabled, sealed, issuer := f.providerRow("google")
	if enabled || issuer != "https://accounts.google.com" || bytes.Contains(sealed, []byte(extSecret)) {
		t.Fatalf("row: enabled %v, issuer %s", enabled, issuer)
	}
	recs := f.auditActions(auth.ActionProviderSet)
	if len(recs) != 1 || recs[0].Actor != cliActor || recs[0].Target != (audit.Target{Type: auth.TargetExternalProvider, ID: "google"}) {
		t.Fatalf("audit = %+v", recs)
	}
	code, list, _ := f.runExt("", nil, "list")
	if code != 0 || !strings.Contains(list, "google") || !strings.Contains(list, "Google") || !strings.Contains(list, "cid.apps") || strings.Contains(list, extSecret) {
		t.Fatalf("list (exit %d):\n%s", code, list)
	}

	// Microsoft with a tenant GUID.
	code, _, stderr = f.runExt(extSecret, nil, "set", "--id", "ms", "--preset", "microsoft", "--tenant", "AAAAAAAA-1111-2222-3333-444444444444", "--client-id", "app", "--client-secret-stdin")
	if code != 0 {
		t.Fatalf("microsoft: exit %d:\n%s", code, stderr)
	}
	if _, _, issuer := f.providerRow("ms"); issuer != "https://login.microsoftonline.com/aaaaaaaa-1111-2222-3333-444444444444/v2.0" {
		t.Fatalf("issuer %s", issuer)
	}
	// Another issuer for a registered provider is refused.
	if code, _, stderr := f.runExt(extSecret, nil, "set", "--id", "google", "--issuer", "https://other.example", "--client-id", "x", "--client-secret-stdin"); code != exitConfig || !strings.Contains(stderr, "remove") {
		t.Fatalf("issuer change: exit %d:\n%s", code, stderr)
	}
}

func TestExternalLoginSetRejects(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	for name, tc := range map[string]struct {
		stdin string
		args  []string
	}{
		"secret as argument":     {extSecret, []string{"set", "--id", "g", "--preset", "google", "--client-id", "c", "--client-secret", extSecret}},
		"no secret flag":         {extSecret, []string{"set", "--id", "google", "--preset", "google", "--client-id", "c"}},
		"empty stdin":            {"", []string{"set", "--id", "google", "--preset", "google", "--client-id", "c", "--client-secret-stdin"}},
		"microsoft no tenant":    {extSecret, []string{"set", "--id", "ms", "--preset", "microsoft", "--client-id", "c", "--client-secret-stdin"}},
		"microsoft common":       {extSecret, []string{"set", "--id", "ms", "--preset", "microsoft", "--tenant", "common", "--client-id", "c", "--client-secret-stdin"}},
		"unknown preset":         {extSecret, []string{"set", "--id", "apple", "--preset", "apple", "--client-id", "c", "--client-secret-stdin"}},
		"preset and issuer":      {extSecret, []string{"set", "--id", "g", "--preset", "google", "--issuer", "https://x.example", "--client-id", "c", "--client-secret-stdin"}},
		"http issuer":            {extSecret, []string{"set", "--id", "kc", "--issuer", "http://kc.example", "--client-id", "c", "--client-secret-stdin"}},
		"no issuer":              {extSecret, []string{"set", "--id", "kc", "--client-id", "c", "--client-secret-stdin"}},
		"bad id":                 {extSecret, []string{"set", "--id", "Google!", "--preset", "google", "--client-id", "c", "--client-secret-stdin"}},
		"no client id":           {extSecret, []string{"set", "--id", "google", "--preset", "google", "--client-secret-stdin"}},
		"no subcommand":          {"", nil},
		"enable without id":      {"", []string{"enable"}},
		"remove with flag as id": {"", []string{"remove", "--all"}},
		"list with argument":     {"", []string{"list", "x"}},
	} {
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := f.runExt(tc.stdin, nil, tc.args...)
			if code != exitConfig || stdout != "" || strings.Contains(stderr, extSecret) {
				t.Fatalf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
			}
		})
	}
	var n int
	if err := f.st.DB().QueryRow(`SELECT COUNT(*) FROM external_providers`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d providers stored (%v)", n, err)
	}
}

func TestExternalLoginEnable(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	idp := extoidctest.New(t)
	if code, _, stderr := f.runExt(extSecret, nil, "set", "--id", "kc", "--issuer", idp.Issuer, "--client-id", idp.ClientID, "--client-secret-stdin", "--name", "Keycloak"); code != 0 {
		t.Fatalf("set: %s", stderr)
	}
	code, _, stderr := f.runExt("", idp.Client(), "enable", "kc")
	if code != 0 || !strings.Contains(stderr, "switched on") || !strings.Contains(stderr, "web UI") {
		t.Fatalf("enable: exit %d:\n%s", code, stderr)
	}
	if enabled, _, _ := f.providerRow("kc"); !enabled || idp.Discovery.Load() != 1 {
		t.Fatalf("enabled %v, discovery %d", enabled, idp.Discovery.Load())
	}
	if code, _, stderr := f.runExt("", nil, "disable", "kc"); code != 0 || !strings.Contains(stderr, "switched off") {
		t.Fatalf("disable: exit %d:\n%s", code, stderr)
	}
	if code, _, stderr := f.runExt("", idp.Client(), "enable", "nope"); code != exitRuntime || !strings.Contains(stderr, "no provider") {
		t.Fatalf("enable unknown: exit %d:\n%s", code, stderr)
	}
	// A provider whose discovery fails stays off.
	idp.IssuerOverride = "https://wrong.example"
	if code, _, stderr := f.runExt("", idp.Client(), "enable", "kc"); code != exitRuntime || !strings.Contains(stderr, "stays switched off") {
		t.Fatalf("broken discovery: exit %d:\n%s", code, stderr)
	}
	if enabled, _, _ := f.providerRow("kc"); enabled {
		t.Fatal("switched on despite failed discovery")
	}
	for _, a := range []string{auth.ActionProviderEnable, auth.ActionProviderDisable} {
		if recs := f.auditActions(a); len(recs) != 1 || recs[0].Actor != cliActor || recs[0].Target.ID != "kc" {
			t.Fatalf("%s audit = %+v", a, recs)
		}
	}
}

func TestExternalLoginRemove(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	if code, _, stderr := f.runExt(extSecret, nil, "set", "--id", "google", "--preset", "google", "--client-id", "c", "--client-secret-stdin"); code != 0 {
		t.Fatalf("set: %s", stderr)
	}
	if _, err := f.st.DB().Exec(`INSERT INTO external_identities (provider_id, subject, account_id, created_at) VALUES ('google', 'sub-1', ?, '2026-10-22T09:00:00Z')`, accountA); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := f.runExt("", nil, "remove", "google")
	if code != 0 || stdout != "" || !strings.Contains(stderr, "Warning: 1 linked account") {
		t.Fatalf("exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
	}
	var n int
	if err := f.st.DB().QueryRow(`SELECT (SELECT COUNT(*) FROM external_providers) + (SELECT COUNT(*) FROM external_identities)`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d rows left (%v)", n, err)
	}
	if recs := f.auditActions(auth.ActionProviderRemove); len(recs) != 1 || recs[0].Details["identities"] != "1" {
		t.Fatalf("audit = %+v", recs)
	}
	if code, _, stderr := f.runExt("", nil, "remove", "google"); code != exitRuntime || !strings.Contains(stderr, "no provider") {
		t.Fatalf("second remove: exit %d:\n%s", code, stderr)
	}
}

// identities prints the subjects of one account for a request for
// information; it only reads.
func TestExternalLoginIdentities(t *testing.T) {
	f := newRecoverFixture(t, accountA)
	if code, _, stderr := f.runExt(extSecret, nil, "set", "--id", "google", "--preset", "google", "--client-id", "c", "--client-secret-stdin"); code != 0 {
		t.Fatalf("set: %s", stderr)
	}
	before := f.auditCount()
	code, stdout, stderr := f.runExt("", nil, "identities", "--account", accountA)
	if code != 0 || !strings.Contains(stdout, "SUBJECT") || !strings.Contains(stderr, "no external links") {
		t.Fatalf("no links: exit %d, stdout %q, stderr:\n%s", code, stdout, stderr)
	}
	if _, err := f.st.DB().Exec(`INSERT INTO external_identities (provider_id, subject, account_id, created_at, last_used_at) VALUES ('google', '1098765432101234', ?, '2026-10-22T09:00:00Z', '2026-10-23T10:00:00Z')`, accountA); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr = f.runExt("", nil, "identities", "--account", accountA)
	if code != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr:\n%s", code, stderr)
	}
	for _, want := range []string{"google", "Google", "1098765432101234", "2026-10-22T09:00:00Z", "2026-10-23T10:00:00Z"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, stdout)
		}
	}
	if code, _, stderr := f.runExt("", nil, "identities", "--account", "00000000-0000-4000-8000-0000000000ff"); code != exitRuntime || !strings.Contains(stderr, "no account") {
		t.Fatalf("unknown account: exit %d:\n%s", code, stderr)
	}
	for _, args := range [][]string{{"identities"}, {"identities", accountA}, {"identities", "--account", ""}} {
		if code, stdout, _ := f.runExt("", nil, args...); code != exitConfig || stdout != "" {
			t.Fatalf("%v: exit %d, stdout %q", args, code, stdout)
		}
	}
	// Reading writes nothing to the audit log.
	if after := f.auditCount(); after != before {
		t.Fatalf("audit grew: %d -> %d", before, after)
	}
}
