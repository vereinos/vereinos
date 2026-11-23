package store

import (
	"context"
	"path/filepath"
	"testing"
)

// Migration 0052 on a database at 0051 with a queued and a sent module
// mail: both rows stay with kind NULL, a new row can carry a kind, an
// empty kind is refused, and the foreign keys hold.
func TestMigration0052MailModuleKind(t *testing.T) {
	const stamp = "'2026-11-23T08:00:00Z'"
	ctx := context.Background()
	db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	if err := migrate(ctx, db, migrationsBefore(t, "0052")); err != nil {
		t.Fatal(err)
	}
	const m1 = "00000000-0000-4000-8000-000000000001"
	msg := func(id, key, status, subject, finished string) string {
		return `INSERT INTO mail_module_messages (id, module_id, member_id, key, lang, subject, text, status, created_at, finished_at)
			VALUES ('` + id + `', 'beitraege', '` + m1 + `', '` + key + `', 'de', '` + subject + `', '` + subject + `', '` + status + `', ` + stamp + `, ` + finished + `)`
	}
	mustExec(t, db,
		`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at) VALUES ('`+m1+`', 'M', 'M', '2020-01-01', `+stamp+`, `+stamp+`)`,
		msg("00000000-0000-4000-8000-00000000000a", "k1", "queued", "Betreff", "NULL"),
		msg("00000000-0000-4000-8000-00000000000b", "k2", "sent", "", stamp))

	if err := migrate(ctx, db, embeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	count := func(q string) int {
		t.Helper()
		var n int
		if err := db.QueryRow(q).Scan(&n); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return n
	}
	if n := count(`SELECT COUNT(*) FROM mail_module_messages WHERE kind IS NULL`); n != 2 {
		t.Errorf("rows without kind = %d, want 2", n)
	}
	mustExec(t, db, `INSERT INTO mail_module_messages (id, module_id, member_id, key, lang, subject, text, status, created_at, kind)
		VALUES ('00000000-0000-4000-8000-00000000000c', 'beitraege', '`+m1+`', 'k3', 'de', 's', 't', 'queued', `+stamp+`, 'reminder')`)
	if _, err := db.Exec(`UPDATE mail_module_messages SET kind = '' WHERE key = 'k1'`); err == nil {
		t.Error("accepted an empty kind")
	}
	if n := count(`SELECT COUNT(*) FROM pragma_foreign_key_check`); n != 0 {
		t.Fatalf("foreign key violations: %d", n)
	}
}
