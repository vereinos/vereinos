package store

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"vereinos.org/vereinos/modules/chat/internal/store/storetest"
)

var t0 = time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)

func openTest(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), FileName)
	s, err := Open(context.Background(), storetest.Migrated(t, path))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, path
}

func signIn(t *testing.T, s *Store, subject string, now time.Time) {
	t.Helper()
	if err := s.SignIn(context.Background(), subject, HashToken(subject+now.String()), now, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
}

// rawConversation creates a conversation of kind with SQL only, so it
// works on a database that lacks later migrations; the first subject
// leads a group. It returns the ID.
func rawConversation(t *testing.T, s *Store, kind, name string, subjects ...string) int64 {
	t.Helper()
	ctx := context.Background()
	var id int64
	if err := s.w.QueryRowContext(ctx, `INSERT INTO conversations (kind, name, created_at) VALUES (?, ?, ?) RETURNING id`, kind, name, FormatTime(t0)).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for i, sub := range subjects {
		role := RoleMember
		if i == 0 && kind == KindGroup {
			role = RoleLead
		}
		if _, err := s.w.ExecContext(ctx, `INSERT INTO members (conversation_id, subject, role, joined_at) VALUES (?, ?, ?, ?)`, id, sub, role, FormatTime(t0)); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func TestMigrations(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "db", FileName)
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	schema := func(s *Store) string {
		rows, err := s.r.QueryContext(ctx, `SELECT type || ' ' || name || ' ' || COALESCE(sql, '') FROM sqlite_schema ORDER BY name`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var b strings.Builder
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				t.Fatal(err)
			}
			b.WriteString(line + "\n")
		}
		return b.String()
	}
	first := schema(s)
	for _, table := range []string{"accounts", "conversations", "members", "messages", "sessions", "login_states", "blobs", "attachments"} {
		if !strings.Contains(first, "table "+table+" CREATE TABLE "+table) || !strings.Contains(first, "STRICT") {
			t.Fatalf("table %s missing or not STRICT:\n%s", table, first)
		}
	}
	_ = s.Close()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, want 0600", info.Mode().Perm())
	}

	s, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	var applied int
	if err := s.r.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&applied); err != nil {
		t.Fatal(err)
	}
	if again := schema(s); again != first || applied != 5 {
		t.Fatalf("reopen changed the schema (%d migrations)", applied)
	}
	_ = s.Close()

	// An applied migration that was edited afterwards stops the start.
	orig, err := migrationFiles.ReadFile("migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	changed := fstest.MapFS{"0001_init.sql": {Data: append(orig, []byte("\n-- edited\n")...)}}
	if _, err := open(ctx, path, changed); !errors.Is(err, ErrMigrationChanged) {
		t.Fatalf("err = %v, want ErrMigrationChanged", err)
	}
	// A database from a newer binary as well.
	if _, err := open(ctx, path, fstest.MapFS{}); !errors.Is(err, ErrSchemaTooNew) {
		t.Fatalf("err = %v, want ErrSchemaTooNew", err)
	}
}

// TestUpgrade: a database from before the files (only 0001) gets 0002
// to 0005 on the next start and keeps its content; old memberships are
// not muted and were never notified.
func TestUpgrade(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "db", FileName)
	first, err := migrationFiles.ReadFile("migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	old, err := open(ctx, path, fstest.MapFS{"0001_init.sql": {Data: first}})
	if err != nil {
		t.Fatal(err)
	}
	signIn(t, old, "ada", t0)
	signIn(t, old, "bob", t0)
	if _, err := old.w.ExecContext(ctx, `INSERT INTO conversations (kind, name, created_at) VALUES ('group', 'Vorstand', ?)`, FormatTime(t0)); err != nil {
		t.Fatal(err)
	}
	if _, err := old.w.ExecContext(ctx, `INSERT INTO members (conversation_id, subject, role, joined_at) VALUES (1, 'bob', 'lead', ?)`, FormatTime(t0)); err != nil {
		t.Fatal(err)
	}
	_ = old.Close()

	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var applied, accounts, conversations int
	if err := s.r.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM schema_migrations), (SELECT COUNT(*) FROM accounts),
		(SELECT COUNT(*) FROM conversations)`).Scan(&applied, &accounts, &conversations); err != nil {
		t.Fatal(err)
	}
	if applied != 5 || accounts != 2 || conversations != 1 {
		t.Fatalf("after upgrade: %d migrations, %d accounts, %d conversations", applied, accounts, conversations)
	}
	// The new tables work with the old rows.
	g, err := s.CreateGroup(ctx, "ada", "Arbeitseinsatz", "", []string{"bob"}, t0, KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	id, err := s.CreateUpload(ctx, "ada", g.ID, "foto.jpg", 3, 1<<20, t0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CompleteUpload(ctx, "ada", id, Blob{SHA256: strings.Repeat("a", 64), Size: 3}, "image/jpeg", true, t0); err != nil {
		t.Fatal(err)
	}
	m, _, err := s.PostMessage(ctx, "ada", g.ID, "", 0, t0, id)
	if err != nil || len(m.Attachments) != 1 {
		t.Fatalf("message %+v %v", m, err)
	}
	list, err := s.Conversations(ctx, "bob")
	if err != nil || len(list) != 2 || list[0].Muted || list[1].Muted {
		t.Fatalf("conversations of bob %+v %v", list, err)
	}
	n, err := s.ClaimNotices(ctx, 1, []string{"bob"}, t0, 10*time.Minute)
	if err != nil || len(n.Subjects) != 1 {
		t.Fatalf("old membership: %+v %v", n, err)
	}
}

func TestLoginStateOnce(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	st := LoginState{StateHash: HashToken("st"), BindingHash: HashToken("b"), Nonce: "n", CodeVerifier: "v", Silent: true, ExpiresAt: t0.Add(10 * time.Minute)}
	if err := s.CreateLoginState(ctx, st, t0); err != nil {
		t.Fatal(err)
	}
	got, err := s.ConsumeLoginState(ctx, st.StateHash, t0)
	if err != nil || got.Nonce != "n" || !got.Silent || got.CodeVerifier != "v" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if _, err := s.ConsumeLoginState(ctx, st.StateHash, t0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second use: %v", err)
	}
	st.StateHash = HashToken("late")
	if err := s.CreateLoginState(ctx, st, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConsumeLoginState(ctx, st.StateHash, t0.Add(10*time.Minute)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired: %v", err)
	}
}

// TestEraseLeavesNoBytes checks that body and subject of an erased person
// are gone from the database file and the WAL, while the others' stay.
func TestEraseLeavesNoBytes(t *testing.T) {
	ctx := context.Background()
	s, path := openTest(t)
	const (
		alice = "subject-alice-7Qx3"
		bob   = "subject-bob-9Kf2"
		carol = "subject-carol-1Zp8"
	)
	for _, sub := range []string{alice, bob, carol} {
		signIn(t, s, sub, t0)
	}
	g, err := s.CreateGroup(ctx, alice, "Vorstand", "", []string{bob, carol}, t0, KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	d, _, _, err := s.CreateDirect(ctx, alice, bob, t0, KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.PostMessage(ctx, alice, g.ID, "secret-of-alice-in-group", 0, t0); err != nil {
		t.Fatal(err)
	}
	m, _, err := s.PostMessage(ctx, alice, d.ID, "secret-of-alice-direct", 0, t0)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.EditMessage(ctx, alice, m.ID, "secret-of-alice-edited", t0); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.PostMessage(ctx, bob, g.ID, "words-of-bob", 0, t0); err != nil {
		t.Fatal(err)
	}
	// Alice also left a direct conversation with carol before: the key
	// still names her.
	dc, _, _, err := s.CreateDirect(ctx, alice, carol, t0, KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RemoveMember(ctx, alice, dc.ID, alice); err != nil {
		t.Fatal(err)
	}

	er, err := s.Erase(ctx, alice, t0.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(er.Messages) != 2 || len(er.Updated) != 2 {
		t.Fatalf("erasure: %d messages, %d conversations", len(er.Messages), len(er.Updated))
	}
	// The group got a new lead: bob joined before carol.
	for _, c := range er.Updated {
		if c.ID == g.ID && (len(c.Members) != 2 || c.Members[0].Subject != bob || c.Members[0].Role != RoleLead) {
			t.Fatalf("group after erase: %+v", c.Members)
		}
	}

	var all []byte
	for _, suffix := range []string{"", "-wal"} {
		raw, err := os.ReadFile(path + suffix)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		all = append(all, raw...)
	}
	if info, err := os.Stat(path + "-wal"); err == nil && info.Size() != 0 {
		t.Fatalf("WAL has %d bytes after the checkpoint", info.Size())
	}
	for _, gone := range []string{alice, "secret-of-alice"} {
		if bytes.Contains(all, []byte(gone)) {
			t.Fatalf("%q still in the database files", gone)
		}
	}
	if !bytes.Contains(all, []byte("words-of-bob")) || !bytes.Contains(all, []byte(bob)) {
		t.Fatal("the data of others is gone")
	}
	// Placeholders stay for the others.
	msgs, err := s.Messages(ctx, bob, g.ID, Page{Limit: 10})
	if err != nil || len(msgs) != 2 || msgs[0].Body != "" || msgs[0].Author != nil || msgs[0].DeletedAt == nil {
		t.Fatalf("messages after erase: %+v, %v", msgs, err)
	}

	again, err := s.Erase(ctx, alice, t0.Add(2*time.Minute))
	if err != nil || len(again.Messages) != 0 || len(again.Updated) != 0 {
		t.Fatalf("second erase: %+v, %v", again, err)
	}
}

func TestPurge(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	const year = 365 * 24 * time.Hour
	old := t0.Add(-year - time.Hour)
	young := t0.Add(-30 * time.Minute)

	signIn(t, s, "a", old)
	signIn(t, s, "b", old)
	signIn(t, s, "lonely-old", old) // no conversation, last seen long ago
	signIn(t, s, "lonely-young", young)

	// Group with an old and a young message.
	g, err := s.CreateGroup(ctx, "a", "g", "", []string{"b"}, old, KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	oldMsg, _, _ := s.PostMessage(ctx, "a", g.ID, "old", 0, old)
	youngMsg, _, _ := s.PostMessage(ctx, "b", g.ID, "young", oldMsg.ID, young)
	// Old group whose only message is old: goes completely.
	g2, _ := s.CreateGroup(ctx, "a", "g2", "", nil, old, KnownOnly)
	_, _, _ = s.PostMessage(ctx, "a", g2.ID, "old too", 0, old)
	// Young group without messages stays.
	g3, _ := s.CreateGroup(ctx, "a", "g3", "", nil, young, KnownOnly)

	c, err := s.Purge(ctx, t0, year)
	if err != nil {
		t.Fatal(err)
	}
	if c.Messages != 2 || c.Conversations != 1 || c.Accounts != 1 || c.Sessions != 3 {
		t.Fatalf("counts %+v", c)
	}
	msgs, err := s.Messages(ctx, "a", g.ID, Page{Limit: 10})
	if err != nil || len(msgs) != 1 || msgs[0].ID != youngMsg.ID || *msgs[0].ReplyTo != oldMsg.ID {
		t.Fatalf("group messages %+v, %v", msgs, err)
	}
	list, err := s.Conversations(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}
	ids := map[int64]bool{}
	for _, sm := range list {
		ids[sm.ID] = true
	}
	if !ids[g.ID] || ids[g2.ID] || !ids[g3.ID] {
		t.Fatalf("conversations %v", ids)
	}
	for sub, want := range map[string]bool{"a": true, "b": true, "lonely-old": false, "lonely-young": true} {
		ok, err := accountExists(ctx, s.r, sub)
		if err != nil || ok != want {
			t.Fatalf("account %s: %v, %v", sub, ok, err)
		}
	}
	// Nothing left to do: no checkpoint, no counts.
	if c, err := s.Purge(ctx, t0, year); err != nil || c.Total() != 0 {
		t.Fatalf("second purge %+v, %v", c, err)
	}
}

func TestPurgeBatches(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	signIn(t, s, "a", t0)
	g, err := s.CreateGroup(ctx, "a", "g", "", nil, t0, KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	old := t0.Add(-400 * 24 * time.Hour)
	if _, err := s.w.ExecContext(ctx, `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 2500)
		INSERT INTO messages (conversation_id, author_subject, body, created_at) SELECT ?, 'a', 'x', ? FROM n`, g.ID, FormatTime(old)); err != nil {
		t.Fatal(err)
	}
	_, _, _ = s.PostMessage(ctx, "a", g.ID, "keep", 0, t0)
	c, err := s.Purge(ctx, t0, 365*24*time.Hour)
	if err != nil || c.Messages != 2500 {
		t.Fatalf("%+v, %v", c, err)
	}
}
