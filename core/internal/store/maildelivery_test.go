package store

import (
	"context"
	"path/filepath"
	"testing"
)

// Migration 0049 on a database at 0048 with an open run, its queue, a
// finished run and an objection: every row stays, the queue still points
// at its run (an erased member still takes its rows along), and the new
// checks hold (AC 4).
func TestMigration0049MailDelivery(t *testing.T) {
	const stamp = "'2026-11-20T08:00:00Z'"
	ctx := context.Background()
	db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	if err := migrate(ctx, db, migrationsBefore(t, "0049")); err != nil {
		t.Fatal(err)
	}
	member := func(id string) string {
		return `INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at)
			VALUES ('` + id + `', 'M', 'M', '2020-01-01', ` + stamp + `, ` + stamp + `)`
	}
	run := func(id, status, subject, finished string) string {
		return `INSERT INTO mail_broadcasts (id, created_by, target_kind, target_id, lang, subject, text, status, recipients, sent, created_at, finished_at)
			VALUES ('` + id + `', 'acc-1', 'department', 'dept-1', 'de', '` + subject + `', '` + subject + `', '` + status + `', 3, 1, ` + stamp + `, ` + finished + `)`
	}
	const (
		m1, m2, m3 = "00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000002", "00000000-0000-4000-8000-000000000003"
		open, done = "00000000-0000-4000-8000-00000000000a", "00000000-0000-4000-8000-00000000000b"
	)
	mustExec(t, db,
		`INSERT INTO mail_settings (id, host, port, security, sender_address, updated_at) VALUES (1, 'smtp.example', 587, 'starttls', 'v@verein.example', `+stamp+`)`,
		member(m1), member(m2), member(m3),
		run(open, "sending", "Betreff", "NULL"),
		run(done, "done", "", stamp),
		`INSERT INTO mail_broadcast_recipients (broadcast_id, member_id) VALUES ('`+open+`', '`+m1+`'), ('`+open+`', '`+m2+`')`,
		`INSERT INTO mail_objections (member_id, created_at, source) VALUES ('`+m3+`', `+stamp+`, 'link')`)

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
		`SELECT COUNT(*) FROM mail_broadcasts`: 2,
		`SELECT COUNT(*) FROM mail_broadcasts WHERE id = '` + open + `' AND status = 'sending' AND subject = 'Betreff' AND sent = 1 AND mandatory = 0`: 1,
		`SELECT COUNT(*) FROM mail_broadcast_recipients WHERE broadcast_id = '` + open + `' AND attempts = 0 AND not_before IS NULL`:                   2,
		`SELECT COUNT(*) FROM mail_objections WHERE member_id = '` + m3 + `' AND source = 'link'`:                                                      1,
		`SELECT per_minute FROM mail_settings`: 20,
		`SELECT per_hour FROM mail_settings`:   0,
	} {
		if got := count(q); got != want {
			t.Errorf("%s = %d, want %d", q, got, want)
		}
	}
	for _, name := range []string{"mail_broadcasts_new", "mail_broadcast_recipients_new", "mail_objections_new"} {
		if tableExists(t, db, name) {
			t.Errorf("%s left over", name)
		}
	}
	// The queue refers to the runs under their old name again.
	var fk string
	if err := db.QueryRow(`SELECT "table" FROM pragma_foreign_key_list('mail_broadcast_recipients') WHERE "from" = 'broadcast_id'`).Scan(&fk); err != nil || fk != "mail_broadcasts" {
		t.Fatalf("queue refers to %q, %v", fk, err)
	}
	mustExec(t, db, `DELETE FROM members WHERE id = '`+m1+`'`)
	if n := count(`SELECT COUNT(*) FROM mail_broadcast_recipients`); n != 1 {
		t.Fatalf("queue after the erasure of a member: %d", n)
	}
	mustExec(t, db, `DELETE FROM mail_broadcasts WHERE id = '`+open+`'`)
	if n := count(`SELECT COUNT(*) FROM mail_broadcast_recipients`); n != 0 {
		t.Fatalf("queue after deleting the run: %d", n)
	}
	if n := count(`SELECT COUNT(*) FROM pragma_foreign_key_check`); n != 0 {
		t.Fatalf("foreign key violations: %d", n)
	}

	refused := []string{
		`INSERT INTO mail_broadcasts (id, created_by, target_kind, target_id, lang, subject, text, status, created_at)
			VALUES ('00000000-0000-4000-8000-00000000000c', 'acc-1', 'club', '', 'de', 's', 't', 'queued', ` + stamp + `)`,
		`INSERT INTO mail_broadcasts (id, created_by, target_kind, target_id, mandatory, lang, subject, text, status, created_at)
			VALUES ('00000000-0000-4000-8000-00000000000d', 'acc-1', 'club', 'x', 1, 'de', 's', 't', 'queued', ` + stamp + `)`,
		`UPDATE mail_settings SET per_minute = 0`,
		`UPDATE mail_settings SET per_minute = 61`,
		`UPDATE mail_settings SET per_hour = 3601`,
		`INSERT INTO mail_objections (member_id, created_at, source) VALUES ('` + m2 + `', ` + stamp + `, 'other')`,
		`INSERT INTO mail_module_messages (id, module_id, member_id, key, lang, subject, text, status, created_at, finished_at)
			VALUES ('00000000-0000-4000-8000-00000000000e', 'beitraege', '` + m2 + `', 'k', 'de', 's', 't', 'sent', ` + stamp + `, ` + stamp + `)`,
	}
	for _, q := range refused {
		if _, err := db.Exec(q); err == nil {
			t.Errorf("accepted: %s", q)
		}
	}
	mustExec(t, db,
		`INSERT INTO mail_broadcasts (id, created_by, target_kind, target_id, mandatory, lang, subject, text, status, created_at)
			VALUES ('00000000-0000-4000-8000-00000000000f', 'acc-1', 'club', '', 1, 'de', 's', 't', 'queued', `+stamp+`)`,
		`INSERT INTO mail_objections (member_id, created_at, source) VALUES ('`+m2+`', `+stamp+`, 'self')`,
		`INSERT INTO mail_module_messages (id, module_id, member_id, key, lang, subject, text, status, created_at)
			VALUES ('00000000-0000-4000-8000-000000000010', 'beitraege', '`+m2+`', 'k', 'de', 's', 't', 'queued', `+stamp+`)`)
	mustExec(t, db, `DELETE FROM members WHERE id = '`+m2+`'`)
	if n := count(`SELECT COUNT(*) FROM mail_module_messages`); n != 0 {
		t.Fatalf("module mail after the erasure of the member: %d", n)
	}
}
