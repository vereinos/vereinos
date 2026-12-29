package store

import (
	"context"
	"path/filepath"
	"testing"
)

// Migration 0059 on a database at 0058: a module that was installed before,
// with a member list and with the register permission, gets no consent; the
// new tables check their values and go with module and account.
func TestMigration0059ModuleImports(t *testing.T) {
	const stamp = "'2026-12-29T08:00:00Z'"
	ctx := context.Background()
	db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	if err := migrate(ctx, db, migrationsBefore(t, "0059")); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db,
		`INSERT INTO oidc_clients (id, manifest, redirect_uris, secret_sha256, created_at, updated_at)
			VALUES ('hunde', '{"contract":3,"permissions":["core.register.read"],"provides":{"imports":[{"kind":"dogs","fields":[{"key":"m","type":"member"}]}]}}',
			'["https://hunde.verein.example/callback"]', zeroblob(32), `+stamp+`, `+stamp+`)`,
		`INSERT INTO accounts (id, display_name, created_at) VALUES ('aaaaaaaa-0000-4000-8000-000000000001', 'Anna', `+stamp+`)`)
	if err := migrate(ctx, db, embeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	count := func(table string) int {
		t.Helper()
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	tables := []string{"module_import_consents", "import_list_wizard", "module_import_saves"}
	for _, table := range tables {
		if n := count(table); n != 0 {
			t.Fatalf("%s has %d rows after the migration", table, n)
		}
	}
	consent := func(module, origin, sha string) string {
		return `INSERT INTO module_import_consents (module_id, kind, publisher, origin, shown_sha256, granted_at, granted_by)
			VALUES ('` + module + `', 'dogs', 'acme', '` + origin + `', ` + sha + `, ` + stamp + `, 'aaaaaaaa-0000-4000-8000-000000000001')`
	}
	for name, q := range map[string]string{
		"consent of an unknown module": consent("chat", "project", `lower(hex(zeroblob(32)))`),
		"consent without a hash":       consent("hunde", "project", `'x'`),
		"consent with a wrong hash":    consent("hunde", "project", `replace(hex(zeroblob(32)), '0', 'G')`),
		"consent of an unknown origin": consent("hunde", "catalog", `lower(hex(zeroblob(32)))`),
		"state over 8 KB": `INSERT INTO import_list_wizard (account_id, module_id, kind, state, updated_at)
			VALUES ('aaaaaaaa-0000-4000-8000-000000000001', 'hunde', 'dogs', hex(zeroblob(4097)), ` + stamp + `)`,
		"state of an unknown account": `INSERT INTO import_list_wizard (account_id, module_id, kind, state, updated_at)
			VALUES ('nobody', 'hunde', 'dogs', '{}', ` + stamp + `)`,
	} {
		if _, err := db.Exec(q); err == nil {
			t.Errorf("%s was stored", name)
		}
	}
	state := `INSERT INTO import_list_wizard (account_id, module_id, kind, state, updated_at) VALUES ('aaaaaaaa-0000-4000-8000-000000000001', 'hunde', 'dogs', '{}', ` + stamp + `)`
	mustExec(t, db, consent("hunde", "project", `lower(hex(zeroblob(32)))`), state, `INSERT INTO module_import_saves (module_id, locked_until) VALUES ('hunde', 1)`)
	mustExec(t, db, `DELETE FROM accounts WHERE id = 'aaaaaaaa-0000-4000-8000-000000000001'`)
	if count("import_list_wizard") != 0 || count("module_import_consents") != 1 {
		t.Fatal("the account takes its state along, not the consent it gave")
	}
	mustExec(t, db, `DELETE FROM oidc_clients WHERE id = 'hunde'`)
	for _, table := range tables {
		if n := count(table); n != 0 {
			t.Errorf("%s has %d rows after the module went", table, n)
		}
	}
}
