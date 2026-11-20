package store

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
)

// Migration 0048 on a database at 0047 with open parts of an account
// erasure: the parts stay, as parts of an account; a module enters
// erasure_member_modules as soon as its manifest asks for one of the
// member permissions, and stays when the permission goes or the module is
// removed (AC 1; the purge is erasure.Service.ModulePurged, tested there).
func TestMigration0048ErasureMembers(t *testing.T) {
	const stamp = "'2026-11-20T08:00:00Z'"
	ctx := context.Background()
	db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	if err := migrate(ctx, db, migrationsBefore(t, "0048")); err != nil {
		t.Fatal(err)
	}
	if tableExists(t, db, "erasure_member_modules") {
		t.Fatal("erasure_member_modules before 0048")
	}
	client := func(id, manifest string) string {
		return `INSERT INTO oidc_clients (id, manifest, redirect_uris, secret_sha256, created_at, updated_at)
			VALUES ('` + id + `', '` + manifest + `', '["https://` + id + `.verein.example/callback"]', zeroblob(32), ` + stamp + `, ` + stamp + `)`
	}
	mustExec(t, db,
		client("imkerei", `{}`),
		`INSERT INTO erasures (id, target_type, target_id, reason, created_at) VALUES ('e1', 'account', 'acc1', 'admin', `+stamp+`)`,
		`INSERT INTO erasure_parts (erasure_id, part, next_attempt_at) VALUES ('e1', 'core', `+stamp+`)`,
		`INSERT INTO erasure_parts (erasure_id, part, subject, next_attempt_at) VALUES ('e1', 'imkerei', 'sub-1', `+stamp+`)`)
	if err := migrate(ctx, db, embeddedMigrations()); err != nil {
		t.Fatal(err)
	}

	var parts, accounts int
	if err := db.QueryRow(`SELECT count(*), sum(subject_kind = 'account') FROM erasure_parts WHERE erasure_id = 'e1'`).Scan(&parts, &accounts); err != nil {
		t.Fatal(err)
	}
	if parts != 2 || accounts != 2 {
		t.Fatalf("parts after 0048: %d, %d of an account", parts, accounts)
	}
	if _, err := db.Exec(`UPDATE erasure_parts SET subject_kind = 'other' WHERE erasure_id = 'e1'`); err == nil {
		t.Fatal("subject_kind 'other' accepted")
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
	steps := []struct {
		name string
		q    string
		want []string
	}{
		{"client without the permissions", client("chat", `{"permissions":["core.members.read","core.departments.read"]}`), nil},
		{"existing client gets memberships", `UPDATE oidc_clients SET manifest = '{"permissions":["core.memberships.read"]}' WHERE id = 'imkerei'`, []string{"imkerei"}},
		{"new client with register", client("beitraege", `{"permissions":["core.register.read"]}`), []string{"beitraege", "imkerei"}},
		{"permission withdrawn", `UPDATE oidc_clients SET manifest = '{"permissions":[]}' WHERE id = 'imkerei'`, []string{"beitraege", "imkerei"}},
		{"other column updated", `UPDATE oidc_clients SET updated_at = '2026-11-21T08:00:00Z' WHERE id = 'chat'`, []string{"beitraege", "imkerei"}},
		{"removed without purge", `DELETE FROM oidc_clients WHERE id = 'beitraege'`, []string{"beitraege", "imkerei"}},
	}
	for _, s := range steps {
		mustExec(t, db, s.q)
		if got := modules(); !slices.Equal(got, s.want) {
			t.Fatalf("%s: erasure_member_modules %v, want %v", s.name, got, s.want)
		}
	}
}
