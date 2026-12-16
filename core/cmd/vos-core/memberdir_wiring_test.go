package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/memberdir"
	"github.com/vereinos/vereinos/core/internal/oidc"
)

// Acceptance 8 and 9 through the real core: the back channel serves the
// member directory, the main handler does not; reading writes no audit
// entry and logs nothing personal.
func TestMemberDirWiring(t *testing.T) {
	overBoth(t, testMemberDirWiring)
}

func testMemberDirWiring(t *testing.T, f *backFixture) {
	ctx := context.Background()
	db := f.c.st.DB()
	m := moduleManifest("imkerei")
	m.Permissions = append(m.Permissions, manifest.MembersRead)
	secret, err := oidc.SetClient(ctx, f.c.st, f.c.audit, cliActor, m, []string{redirectOf("imkerei")}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	f.secrets["imkerei"] = secret
	if _, err := db.Exec(`UPDATE accounts SET display_name = 'Vorstandsperson Zett'`); err != nil {
		t.Fatal(err)
	}
	const helga, locked = "00000000-0000-4000-8000-00000000c001", "00000000-0000-4000-8000-00000000c002"
	for _, q := range []string{
		`INSERT INTO accounts (id, display_name, created_at) VALUES ('` + helga + `', 'Helga Wabe', '2026-10-01T08:00:00Z')`,
		`INSERT INTO accounts (id, display_name, created_at, disabled_at, disabled_reason) VALUES ('` + locked + `', 'Gesperrt Ypsilon', '2026-10-01T08:00:00Z', '2026-10-02T08:00:00Z', 'admin')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	var admin string
	if err := db.QueryRow(`SELECT id FROM accounts WHERE display_name = 'Vorstandsperson Zett'`).Scan(&admin); err != nil {
		t.Fatal(err)
	}
	countAudit := func() int {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM audit_log`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := countAudit()

	r := f.over("imkerei", "GET", memberdir.Path, nil, basic("imkerei", secret))
	var dir struct {
		Members []struct{ Sub, Name string }
	}
	if err := json.Unmarshal([]byte(r.body), &dir); r.status != http.StatusOK || err != nil {
		t.Fatalf("back channel: %d %s", r.status, r.body)
	}
	got := map[string]string{}
	for _, e := range dir.Members {
		got[e.Sub] = e.Name
	}
	want := map[string]string{f.c.oidc.Subject("imkerei", admin): "Vorstandsperson Zett", f.c.oidc.Subject("imkerei", helga): "Helga Wabe"}
	if len(got) != len(want) || len(dir.Members) != len(want) {
		t.Fatalf("members %v, want %v", got, want)
	}
	for sub, name := range want {
		if got[sub] != name {
			t.Fatalf("members %v, want %v", got, want)
		}
	}
	if nm := f.over("imkerei", "GET", memberdir.Path, nil, basic("imkerei", secret), header("If-None-Match", r.header.Get("ETag"))); nm.status != http.StatusNotModified || nm.body != "" {
		t.Errorf("If-None-Match: %d %q", nm.status, nm.body)
	}
	for _, tc := range []struct {
		name, module, client, secret string
		status                       int
	}{
		{"kasse without the permission", "kasse", "kasse", f.secrets["kasse"], http.StatusForbidden},
		{"kasse at the socket of imkerei", "imkerei", "kasse", f.secrets["kasse"], http.StatusUnauthorized},
		{"imkerei at the socket of kasse", "kasse", "imkerei", secret, http.StatusUnauthorized},
	} {
		if r := f.over(tc.module, "GET", memberdir.Path, nil, basic(tc.client, tc.secret)); r.status != tc.status {
			t.Errorf("%s: %d %s", tc.name, r.status, r.body)
		}
	}
	if r := f.over("imkerei", "GET", memberdir.Path+"/x", nil, basic("imkerei", secret)); r.status != http.StatusNotFound {
		t.Errorf("path below: %d", r.status)
	}

	// The main handler does not mount it: the public address answers 404
	// like any unknown API path, with module credentials or a session.
	for name, mods := range map[string][]func(*http.Request){
		"module credentials": {basic("imkerei", secret)},
		"admin session":      {f.withSession()},
	} {
		r := f.main("GET", memberdir.Path, nil, mods...)
		if r.status != http.StatusNotFound || strings.Contains(r.body, "members") || strings.Contains(r.body, "Helga") {
			t.Errorf("main handler with %s: %d %s", name, r.status, r.body)
		}
	}

	if n := countAudit(); n != before {
		t.Errorf("audit entries %d -> %d", before, n)
	}
	log := f.logs.String()
	for _, s := range []string{admin, helga, locked, "Vorstandsperson", "Helga Wabe", "Gesperrt Ypsilon", secret,
		f.c.oidc.Subject("imkerei", admin), f.c.oidc.Subject("imkerei", helga), f.c.oidc.Subject("kasse", helga)} {
		if strings.Contains(log, s) {
			t.Errorf("log holds %q:\n%s", s, log)
		}
	}
}
