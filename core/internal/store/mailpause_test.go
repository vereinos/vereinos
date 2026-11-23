package store

import (
	"context"
	"path/filepath"
	"testing"
)

// Migration 0050 on a database at 0049 with an open run, its queue and a
// finished run: every row stays with paused_at NULL, an open run can be
// paused, and a run that has ended with paused_at is refused by the
// column check (AC 1).
func TestMigration0050MailPause(t *testing.T) {
	const stamp = "'2026-11-23T08:00:00Z'"
	ctx := context.Background()
	db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	if err := migrate(ctx, db, migrationsBefore(t, "0050")); err != nil {
		t.Fatal(err)
	}
	const (
		m1, m2     = "00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000002"
		open, done = "00000000-0000-4000-8000-00000000000a", "00000000-0000-4000-8000-00000000000b"
	)
	member := func(id string) string {
		return `INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at)
			VALUES ('` + id + `', 'M', 'M', '2020-01-01', ` + stamp + `, ` + stamp + `)`
	}
	run := func(id, status, subject, finished string) string {
		return `INSERT INTO mail_broadcasts (id, created_by, target_kind, target_id, lang, subject, text, status, recipients, sent, created_at, finished_at)
			VALUES ('` + id + `', 'acc-1', 'department', 'dept-1', 'de', '` + subject + `', '` + subject + `', '` + status + `', 3, 1, ` + stamp + `, ` + finished + `)`
	}
	mustExec(t, db, member(m1), member(m2),
		run(open, "sending", "Betreff", "NULL"),
		run(done, "done", "", stamp),
		`INSERT INTO mail_broadcast_recipients (broadcast_id, member_id, attempts, not_before) VALUES ('`+open+`', '`+m1+`', 0, NULL), ('`+open+`', '`+m2+`', 2, `+stamp+`)`)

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
	for q, want := range map[string]int{
		`SELECT COUNT(*) FROM mail_broadcasts WHERE paused_at IS NULL`:                                                              2,
		`SELECT COUNT(*) FROM mail_broadcasts WHERE id = '` + open + `' AND status = 'sending' AND subject = 'Betreff'`:             1,
		`SELECT COUNT(*) FROM mail_broadcast_recipients WHERE broadcast_id = '` + open + `'`:                                        2,
		`SELECT COUNT(*) FROM mail_broadcast_recipients WHERE member_id = '` + m2 + `' AND attempts = 2 AND not_before IS NOT NULL`: 1,
	} {
		if got := count(q); got != want {
			t.Errorf("%s = %d, want %d", q, got, want)
		}
	}
	mustExec(t, db, `UPDATE mail_broadcasts SET paused_at = `+stamp+` WHERE id = '`+open+`'`)
	for _, q := range []string{
		`UPDATE mail_broadcasts SET paused_at = ` + stamp + ` WHERE id = '` + done + `'`,
		// Ending a paused run without clearing paused_at.
		`UPDATE mail_broadcasts SET status = 'cancelled', subject = '', text = '', finished_at = ` + stamp + ` WHERE id = '` + open + `'`,
	} {
		if _, err := db.Exec(q); err == nil {
			t.Errorf("accepted: %s", q)
		}
	}
	mustExec(t, db, `UPDATE mail_broadcasts SET status = 'cancelled', subject = '', text = '', finished_at = `+stamp+`, paused_at = NULL WHERE id = '`+open+`'`)
	if n := count(`SELECT COUNT(*) FROM pragma_foreign_key_check`); n != 0 {
		t.Fatalf("foreign key violations: %d", n)
	}
}
