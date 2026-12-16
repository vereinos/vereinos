package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/helperdir"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
)

// The helper directory through the real core: the back channel serves
// it with the rights of the role service, the main handler does not;
// reading writes no audit entry and logs nothing personal.
func TestHelperDirWiring(t *testing.T) {
	overBoth(t, testHelperDirWiring)
}

func testHelperDirWiring(t *testing.T, f *backFixture) {
	ctx := context.Background()
	db := f.c.st.DB()
	m := moduleManifest("imkerei")
	m.Permissions = append(m.Permissions, manifest.HelpersRead)
	m.Provides.GuestRights = []string{"imkerei.staende.schreiben"}
	secret, err := oidc.SetClient(ctx, f.c.st, f.c.audit, cliActor, m, []string{redirectOf("imkerei")}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	f.secrets["imkerei"] = secret
	if err := f.c.reloadModules(ctx); err != nil {
		t.Fatal(err)
	}
	const (
		helga, tom, quirin = "00000000-0000-4000-8000-00000000c001", "00000000-0000-4000-8000-00000000c002", "00000000-0000-4000-8000-00000000c003"
		mHelga, mQuirin    = "00000000-0000-4000-8000-00000000d001", "00000000-0000-4000-8000-00000000d003"
		ts                 = "2026-10-01T08:00:00Z"
	)
	for _, q := range []string{
		`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at) VALUES ('` + mHelga + `', 'Helga', 'Wabe', '2020-01-01', '` + ts + `', '` + ts + `')`,
		`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at) VALUES ('` + mQuirin + `', 'Quirin', 'Ohnerecht', '2020-01-01', '` + ts + `', '` + ts + `')`,
		`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES ('` + helga + `', 'Helga Wabe', '` + ts + `', '` + mHelga + `')`,
		`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES ('` + quirin + `', 'Quirin Ohnerecht', '` + ts + `', '` + mQuirin + `')`,
		`INSERT INTO accounts (id, display_name, created_at, kind) VALUES ('` + tom + `', 'Tom Schwager', '` + ts + `', 'guest')`,
		`INSERT INTO roles (id, name, created_at, updated_at) VALUES ('imker', 'Imker', '` + ts + `', '` + ts + `')`,
		`INSERT INTO role_rights (role_id, "right") VALUES ('imker', 'imkerei.staende.lesen')`,
		`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES ('` + helga + `', 'imker', '` + ts + `')`,
		`INSERT INTO helper_relations (id, host_member_id, helper_account_id, note, created_at) VALUES ('00000000-0000-4000-8000-00000000e001', '` + mHelga + `', '` + tom + `', 'Notiz Kranich', '` + ts + `')`,
		`INSERT INTO helper_relations (id, host_member_id, helper_account_id, created_at) VALUES ('00000000-0000-4000-8000-00000000e002', '` + mQuirin + `', '` + tom + `', '` + ts + `')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	countAudit := func() int {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM audit_log`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := countAudit()

	r := f.over("imkerei", "GET", helperdir.Path, nil, basic("imkerei", secret))
	var dir struct {
		Helpers []struct {
			Host, Sub, Name string
			Guest           bool
		}
	}
	if err := json.Unmarshal([]byte(r.body), &dir); r.status != http.StatusOK || err != nil {
		t.Fatalf("back channel: %d %s", r.status, r.body)
	}
	if len(dir.Helpers) != 1 || dir.Helpers[0].Host != f.c.oidc.Subject("imkerei", helga) || dir.Helpers[0].Sub != f.c.oidc.Subject("imkerei", tom) ||
		dir.Helpers[0].Name != "Tom Schwager" || !dir.Helpers[0].Guest {
		t.Fatalf("helpers %+v", dir.Helpers)
	}
	if nm := f.over("imkerei", "GET", helperdir.Path, nil, basic("imkerei", secret), header("If-None-Match", r.header.Get("ETag"))); nm.status != http.StatusNotModified || nm.body != "" {
		t.Errorf("If-None-Match: %d %q", nm.status, nm.body)
	}
	// admin holds every right of every module: Quirin as admin hosts Tom
	// in imkerei as well (roles.HoldersOfAny, the rule of HasRight).
	if _, err := db.Exec(`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES (?, 'admin', ?)`, quirin, ts); err != nil {
		t.Fatal(err)
	}
	r = f.over("imkerei", "GET", helperdir.Path, nil, basic("imkerei", secret))
	if err := json.Unmarshal([]byte(r.body), &dir); r.status != http.StatusOK || err != nil || len(dir.Helpers) != 2 {
		t.Fatalf("with admin Quirin: %d %s", r.status, r.body)
	}
	hosts := map[string]bool{dir.Helpers[0].Host: true, dir.Helpers[1].Host: true}
	if !hosts[f.c.oidc.Subject("imkerei", helga)] || !hosts[f.c.oidc.Subject("imkerei", quirin)] {
		t.Fatalf("hosts with admin Quirin: %+v", dir.Helpers)
	}
	if r := f.over("kasse", "GET", helperdir.Path, nil, basic("kasse", f.secrets["kasse"])); r.status != http.StatusForbidden {
		t.Errorf("kasse without the permission: %d %s", r.status, r.body)
	}

	// The main handler does not mount it: the public address answers 404.
	for name, mods := range map[string][]func(*http.Request){
		"module credentials": {basic("imkerei", secret)},
		"admin session":      {f.withSession()},
	} {
		r := f.main("GET", helperdir.Path, nil, mods...)
		if r.status != http.StatusNotFound || strings.Contains(r.body, "helpers") || strings.Contains(r.body, "Tom") {
			t.Errorf("main handler with %s: %d %s", name, r.status, r.body)
		}
	}

	if n := countAudit(); n != before {
		t.Errorf("audit entries %d -> %d", before, n)
	}
	log := f.logs.String()
	for _, s := range []string{helga, tom, quirin, mHelga, "Helga Wabe", "Tom Schwager", "Kranich", secret,
		f.c.oidc.Subject("imkerei", helga), f.c.oidc.Subject("imkerei", tom), f.c.oidc.Subject("imkerei", quirin)} {
		if strings.Contains(log, s) {
			t.Errorf("log holds %q:\n%s", s, log)
		}
	}
}
