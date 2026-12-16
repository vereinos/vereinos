package main

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/roledir"
)

// Acceptance 2 and 3 through the real core: the back channel serves the
// role directory, the main handler does not; reading writes no audit
// entry and logs nothing personal.
func TestRoleDirWiring(t *testing.T) {
	overBoth(t, testRoleDirWiring)
}

func testRoleDirWiring(t *testing.T, f *backFixture) {
	ctx := context.Background()
	db := f.c.st.DB()
	m := moduleManifest("imkerei")
	m.Permissions = append(m.Permissions, manifest.RolesRead)
	secret, err := oidc.SetClient(ctx, f.c.st, f.c.audit, cliActor, m, []string{redirectOf("imkerei")}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	f.secrets["imkerei"] = secret
	const helga = "00000000-0000-4000-8000-00000000c001"
	for _, q := range []string{
		`INSERT INTO accounts (id, display_name, created_at) VALUES ('` + helga + `', 'Helga Wabe', '2026-10-01T08:00:00Z')`,
		`INSERT INTO roles (id, name, created_at, updated_at) VALUES ('schwarmfang', 'Schwarmfänger Quirin', '2026-10-01T08:00:00Z', '2026-10-01T08:00:00Z')`,
		`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES ('` + helga + `', 'schwarmfang', '2026-10-01T08:00:00Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	var admin string
	if err := db.QueryRow(`SELECT principal_id FROM role_assignments WHERE role_id = 'admin'`).Scan(&admin); err != nil {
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

	r := f.over("imkerei", "GET", roledir.Path, nil, basic("imkerei", secret))
	var dir struct {
		Roles []struct {
			ID, Name string
			Members  []string
		}
	}
	if err := json.Unmarshal([]byte(r.body), &dir); r.status != http.StatusOK || err != nil {
		t.Fatalf("back channel: %d %s", r.status, r.body)
	}
	if len(dir.Roles) != 1 || dir.Roles[0].ID != "schwarmfang" || dir.Roles[0].Name != "Schwarmfänger Quirin" ||
		!slices.Equal(dir.Roles[0].Members, []string{f.c.oidc.Subject("imkerei", helga)}) {
		t.Fatalf("roles %+v", dir.Roles)
	}
	if nm := f.over("imkerei", "GET", roledir.Path, nil, basic("imkerei", secret), header("If-None-Match", r.header.Get("ETag"))); nm.status != http.StatusNotModified || nm.body != "" {
		t.Errorf("If-None-Match: %d %q", nm.status, nm.body)
	}
	for _, tc := range []struct {
		name, module, client, secret string
		status                       int
	}{
		{"kasse without the permission", "kasse", "kasse", f.secrets["kasse"], http.StatusForbidden},
		{"kasse at the socket of imkerei", "imkerei", "kasse", f.secrets["kasse"], http.StatusUnauthorized},
	} {
		if r := f.over(tc.module, "GET", roledir.Path, nil, basic(tc.client, tc.secret)); r.status != tc.status {
			t.Errorf("%s: %d %s", tc.name, r.status, r.body)
		}
	}

	// The main handler does not mount it: the public address answers 404.
	for name, mods := range map[string][]func(*http.Request){
		"module credentials": {basic("imkerei", secret)},
		"admin session":      {f.withSession()},
	} {
		r := f.main("GET", roledir.Path, nil, mods...)
		if r.status != http.StatusNotFound || strings.Contains(r.body, "roles") || strings.Contains(r.body, "Schwarm") {
			t.Errorf("main handler with %s: %d %s", name, r.status, r.body)
		}
	}

	if n := countAudit(); n != before {
		t.Errorf("audit entries %d -> %d", before, n)
	}
	log := f.logs.String()
	for _, s := range []string{admin, helga, "Helga Wabe", "schwarmfang", "Schwarmfänger", secret,
		f.c.oidc.Subject("imkerei", admin), f.c.oidc.Subject("imkerei", helga)} {
		if strings.Contains(log, s) {
			t.Errorf("log holds %q:\n%s", s, log)
		}
	}
}
