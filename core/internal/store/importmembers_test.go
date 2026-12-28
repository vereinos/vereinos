package store

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
)

// Migration 0058 on a database at 0057: a module enters
// erasure_member_modules also with an import list that has a member field,
// new or by a changed manifest, and stays when the field goes; the
// permissions of 0048 work on.
func TestMigration0058ImportMemberModules(t *testing.T) {
	const (
		stamp    = "'2026-12-28T08:00:00Z'"
		member   = `{"contract":3,"permissions":[],"provides":{"imports":[{"kind":"a","fields":[{"key":"n","type":"text"}]},{"kind":"b","fields":[{"key":"d","type":"date"},{"key":"m","type":"member"}]}]}}`
		noMember = `{"contract":3,"permissions":[],"provides":{"imports":[{"kind":"member","name":{"de":"member","en":"member"},"fields":[{"key":"member","type":"text","headers":["member"]}]}]}}`
	)
	ctx := context.Background()
	db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	if err := migrate(ctx, db, migrationsBefore(t, "0058")); err != nil {
		t.Fatal(err)
	}
	client := func(id, manifest string) string {
		return `INSERT INTO oidc_clients (id, manifest, redirect_uris, secret_sha256, created_at, updated_at)
			VALUES ('` + id + `', '` + manifest + `', '["https://` + id + `.verein.example/callback"]', zeroblob(32), ` + stamp + `, ` + stamp + `)`
	}
	update := func(id, manifest string) string {
		return `UPDATE oidc_clients SET manifest = '` + manifest + `' WHERE id = '` + id + `'`
	}
	mustExec(t, db, client("alt", `{"permissions":["core.register.read"]}`), client("hunde", `{}`))
	if err := migrate(ctx, db, embeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	modules := func() []string {
		t.Helper()
		rows, err := db.Query(`SELECT module_id FROM erasure_member_modules ORDER BY module_id`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				t.Fatal(err)
			}
			out = append(out, id)
		}
		return out
	}
	for _, s := range []struct {
		name, q string
		want    []string
	}{
		{"after the migration", `SELECT 1`, []string{"alt"}},
		{"new client, imports without member field", client("lager", noMember), []string{"alt"}},
		{"changed manifest, imports without member field", update("hunde", noMember), []string{"alt"}},
		{"changed manifest with member field", update("hunde", member), []string{"alt", "hunde"}},
		{"new client with member field", client("karten", member), []string{"alt", "hunde", "karten"}},
		{"member field gone after an update", update("hunde", noMember), []string{"alt", "hunde", "karten"}},
		{"imports of another form", client("kaputt", `{"provides":{"imports":"member"}}`), []string{"alt", "hunde", "karten"}},
		{"new client with memberships", client("beitraege", `{"permissions":["core.memberships.read"]}`), []string{"alt", "beitraege", "hunde", "karten"}},
		{"changed manifest with register", update("lager", `{"permissions":["core.register.read"]}`), []string{"alt", "beitraege", "hunde", "karten", "lager"}},
	} {
		mustExec(t, db, s.q)
		if got := modules(); !slices.Equal(got, s.want) {
			t.Fatalf("%s: erasure_member_modules %v, want %v", s.name, got, s.want)
		}
	}
}
