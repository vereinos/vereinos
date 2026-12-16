package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/structdir"
)

// Through the real core: the back channel serves the departments, the
// main handler none of the three paths; memberships and register answer
// 403 without their permission and serve once the manifest asks for it.
func TestStructDirWiring(t *testing.T) {
	overBoth(t, testStructDirWiring)
}

func testStructDirWiring(t *testing.T, f *backFixture) {
	ctx := context.Background()
	db := f.c.st.DB()
	m := moduleManifest("imkerei")
	m.Permissions = append(m.Permissions, manifest.DepartmentsRead)
	secret, err := oidc.SetClient(ctx, f.c.st, f.c.audit, cliActor, m, []string{redirectOf("imkerei")}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	f.secrets["imkerei"] = secret
	if _, err := db.Exec(`INSERT INTO departments (id, key, name, created_at, updated_at) VALUES ('d1', 'fussball', 'Fußball Quax', '2026-10-01T08:00:00Z', '2026-10-01T08:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	r := f.over("imkerei", "GET", structdir.DepartmentsPath, nil, basic("imkerei", secret))
	var d struct {
		Departments []struct{ ID, Name string }
	}
	if err := json.Unmarshal([]byte(r.body), &d); r.status != http.StatusOK || err != nil || len(d.Departments) != 1 || d.Departments[0].Name != "Fußball Quax" {
		t.Fatalf("back channel: %d %s", r.status, r.body)
	}
	if nm := f.over("imkerei", "GET", structdir.DepartmentsPath, nil, basic("imkerei", secret), header("If-None-Match", r.header.Get("ETag"))); nm.status != http.StatusNotModified {
		t.Errorf("If-None-Match: %d", nm.status)
	}
	for _, p := range []string{structdir.MembershipsPath, structdir.RegisterPath} {
		if r := f.over("imkerei", "GET", p, nil, basic("imkerei", secret)); r.status != http.StatusForbidden {
			t.Errorf("%s: %d %s", p, r.status, r.body)
		}
	}
	m.Permissions = append(m.Permissions, manifest.MembershipsRead, manifest.RegisterRead)
	if secret, err = oidc.SetClient(ctx, f.c.st, f.c.audit, cliActor, m, []string{redirectOf("imkerei")}, time.Now()); err != nil {
		t.Fatal(err)
	}
	f.secrets["imkerei"] = secret
	for _, p := range []string{structdir.MembershipsPath, structdir.RegisterPath} {
		if r := f.over("imkerei", "GET", p, nil, basic("imkerei", secret)); r.status != http.StatusOK {
			t.Errorf("%s with the permission: %d %s", p, r.status, r.body)
		}
	}
	for _, p := range []string{structdir.DepartmentsPath, structdir.MembershipsPath, structdir.RegisterPath} {
		r := f.main("GET", p, nil, basic("imkerei", secret))
		if r.status != http.StatusNotFound || strings.Contains(r.body, "Quax") {
			t.Errorf("main handler %s: %d %s", p, r.status, r.body)
		}
	}
}
