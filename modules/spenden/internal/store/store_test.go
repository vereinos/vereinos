package store

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/modules/spenden/internal/store/storetest"
	"vereinos.org/vereinos/sdk/vosdatakey"
)

// schemaVersion is the number of the last migration.
const schemaVersion = 9

func key(t *testing.T, b byte) *vosdatakey.Key {
	t.Helper()
	k, err := vosdatakey.New(bytes.Repeat([]byte{b}, vosdatakey.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// open opens the database at path; a new one is a copy of the template.
func open(t *testing.T, path string, opts Options) *Store {
	t.Helper()
	return openPlain(t, storetest.Migrated(t, path), opts)
}

// openPlain is open without the template: a new database runs the
// migrations.
func openPlain(t *testing.T, path string, opts Options) *Store {
	t.Helper()
	s, err := Open(context.Background(), path, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// schema returns the SQL of every table, index and trigger.
func schema(t *testing.T, db *sql.DB) string {
	t.Helper()
	rows, err := db.Query(`SELECT type || ' ' || name || ' ' || coalesce(sql, '') FROM sqlite_schema ORDER BY type, name`)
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

// TestSchema: an empty database gets the schema, a second start changes
// nothing, every table is STRICT.
func TestSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spenden.db")
	s := openPlain(t, path, Options{Key: key(t, 1)})
	first := schema(t, s.db)
	for _, want := range []string{"table settings", "table exemptions", "table audit", "trigger audit_immutable", "trigger audit_retained",
		"table donors", "table donations", "trigger donations_immutable", "trigger donations_retained", "trigger donations_cancellation", "trigger donors_in_use", "table imports",
		"table receipts", "table receipt_items", "table number_floors", "trigger receipts_immutable", "trigger receipts_retained",
		"trigger receipt_items_immutable", "trigger receipt_items_retained", "trigger number_floors_immutable", "trigger number_floors_retained",
		"table receipt_prints", "table simple_proofs", "index receipts_replaces_id", "trigger receipt_prints_immutable", "trigger receipt_prints_retained",
		"trigger simple_proofs_immutable", "trigger simple_proofs_retained", "trigger simple_proofs_receipted", "trigger receipt_items_proven", "table setup",
		"table in_kind_details", "trigger in_kind_details_donation", "trigger in_kind_details_immutable", "trigger in_kind_details_retained",
		"trigger donations_in_use", "trigger in_kind_details_period", "trigger simple_proofs_money", "trigger receipt_items_kind",
		"table receipt_mails", "index receipt_mails_pending",
		"table ledger_state", "table ledger_feed", "trigger ledger_feed_immutable", "trigger ledger_feed_retained", "index ledger_feed_key"} {
		if !strings.Contains(first, want) {
			t.Errorf("schema lacks %s", want)
		}
	}
	rows, err := s.db.Query(`SELECT name, strict FROM pragma_table_list WHERE schema = 'main' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for rows.Next() {
		var name string
		var strict int
		if err := rows.Scan(&name, &strict); err != nil {
			t.Fatal(err)
		}
		n++
		if strict != 1 {
			t.Errorf("table %s is not STRICT", name)
		}
	}
	rows.Close()
	if n != 17 {
		t.Errorf("%d tables", n)
	}
	s.Close()
	s2 := openPlain(t, path, Options{Key: key(t, 1)})
	if again := schema(t, s2.db); again != first {
		t.Fatalf("second start changed the schema:\n%s\n%s", first, again)
	}
	var version int
	if err := s2.db.QueryRow(`SELECT max(version) FROM schema_migrations`).Scan(&version); err != nil || version != schemaVersion {
		t.Fatalf("version %d %v", version, err)
	}
}

func TestSchemaTooNew(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spenden.db")
	s := openPlain(t, path, Options{})
	if _, err := s.db.Exec(`INSERT INTO schema_migrations (version, name) VALUES (99, 'x')`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := Open(context.Background(), path, Options{}); !errors.Is(err, ErrSchemaTooNew) {
		t.Fatalf("%v", err)
	}
}

// TestAuditRetained: UPDATE of a row fails, so does a DELETE before
// AuditYears; the purge deletes older rows only.
func TestAuditRetained(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "spenden.db"), Options{})
	now := time.Now().UTC()
	insert := func(id string, at time.Time) {
		t.Helper()
		if _, err := s.db.Exec(`INSERT INTO audit (id, at, sub, action, object_id) VALUES (?, ?, 'sub-x', 'SETTINGS_CHANGED', 'settings')`, id, formatTime(at)); err != nil {
			t.Fatal(err)
		}
	}
	insert("young", now.AddDate(0, 0, -1))
	insert("edge", now.AddDate(-2, 0, 2))
	insert("old", now.AddDate(-2, 0, -2))
	insert("older", now.AddDate(-5, 0, 0))
	for _, q := range []string{
		`UPDATE audit SET sub = NULL WHERE id = 'old'`,
		`UPDATE audit SET detail = 'X' WHERE id = 'young'`,
		`DELETE FROM audit WHERE id = 'young'`,
		`DELETE FROM audit WHERE id = 'edge'`,
	} {
		if _, err := s.db.Exec(q); err == nil {
			t.Errorf("%s: no error", q)
		}
	}
	n, err := s.PurgeAudit(context.Background())
	if err != nil || n != 2 {
		t.Fatalf("purged %d %v", n, err)
	}
	var left int
	if err := s.db.QueryRow(`SELECT count(*) FROM audit`).Scan(&left); err != nil || left != 2 {
		t.Fatalf("left %d %v", left, err)
	}
	if n, err := s.PurgeAudit(context.Background()); err != nil || n != 0 {
		t.Fatalf("second purge %d %v", n, err)
	}
}

// TestKeyState: the state of the data key over starts (AK 4).
func TestKeyState(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad")
	if err := os.WriteFile(bad, []byte("short"), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded := func(path string) *vosdatakey.Key {
		k, err := vosdatakey.Load(path)
		if err != nil && !errors.Is(err, vosdatakey.ErrKey) {
			t.Fatal(err)
		}
		return k
	}
	for _, tc := range []struct {
		name   string
		starts []*vosdatakey.Key
		want   KeyState
		check  string // "" no check written, "1" the check of key 1
	}{
		{"no file", []*vosdatakey.Key{loaded("")}, KeyUnavailable, ""},
		{"ErrKey", []*vosdatakey.Key{loaded(bad)}, KeyUnavailable, ""},
		{"first start", []*vosdatakey.Key{key(t, 1)}, KeyOK, "1"},
		{"same key again", []*vosdatakey.Key{key(t, 1), key(t, 1)}, KeyOK, "1"},
		{"other key", []*vosdatakey.Key{key(t, 1), key(t, 2)}, KeyChanged, "1"},
		{"key gone", []*vosdatakey.Key{key(t, 1), nil}, KeyUnavailable, "1"},
		{"key comes later", []*vosdatakey.Key{nil, key(t, 2)}, KeyOK, "2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "spenden.db")
			var s *Store
			for _, k := range tc.starts {
				if s != nil {
					s.Close()
				}
				s = open(t, path, Options{Key: k})
			}
			if got := s.KeyState(); got != tc.want {
				t.Fatalf("state %s, want %s", got, tc.want)
			}
			var check sql.NullString
			err := s.db.QueryRow(`SELECT key_check FROM settings WHERE id = 1`).Scan(&check)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				t.Fatal(err)
			}
			want := ""
			switch tc.check {
			case "1":
				want = key(t, 1).Check("spenden key check v1", "vereinos spenden key check v1")
			case "2":
				want = key(t, 2).Check("spenden key check v1", "vereinos spenden key check v1")
			}
			if check.String != want {
				t.Fatalf("key_check %q, want %q", check.String, want)
			}
		})
	}
}

// keyCheckVector is the key check of the data key 32 × 0x01, written by
// the first start before the switch to sdk/vosdatakey; it must stay.
const keyCheckVector = "c1f88d1dd58bef5973e72d8c5dc93e4ffc4253b8be83e194dd2c1fc3e80f42b6"

func TestKeyCheckVector(t *testing.T) {
	if got := key(t, 1).Check(KeyCheckInfo, keyCheckText); got != keyCheckVector {
		t.Fatalf("key check %s", got)
	}
	s := open(t, filepath.Join(t.TempDir(), "spenden.db"), Options{Key: key(t, 1)})
	var check string
	if err := s.db.QueryRow(`SELECT key_check FROM settings WHERE id = 1`).Scan(&check); err != nil || check != keyCheckVector {
		t.Fatalf("key_check %q %v", check, err)
	}
}

// TestRestoreLocked: a marker newer than restore_ack, or unreadable, is
// pending (AK 4).
func TestRestoreLocked(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "restored_at")
	for _, tc := range []struct {
		name    string
		file    *string
		ack     *string
		pending bool
	}{
		{"no file configured", nil, nil, false},
		{"empty", ptr(""), nil, false},
		{"set, never confirmed", ptr("2026-10-01T03:00:00Z\n"), nil, true},
		{"set, confirmed", ptr("2026-10-01T03:00:00Z"), ptr("2026-10-01T03:00:00Z"), false},
		{"set, newer than confirmed", ptr("2026-10-02T03:00:00Z"), ptr("2026-10-01T03:00:00Z"), true},
		{"unreadable", ptr("gestern"), ptr("2026-10-01T03:00:00Z"), true},
		{"missing file", ptr("-"), nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := ""
			if tc.file != nil {
				path = marker
				_ = os.Remove(marker)
				if *tc.file != "-" {
					if err := os.WriteFile(marker, []byte(*tc.file), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			s := open(t, filepath.Join(t.TempDir(), "spenden.db"), Options{RestoredAtFile: path, Key: key(t, 1)})
			if tc.ack != nil {
				if _, err := s.db.Exec(`UPDATE settings SET restore_ack = ? WHERE id = 1`, *tc.ack); err != nil {
					t.Fatal(err)
				}
			}
			if got, err := s.RestoreLocked(context.Background()); err != nil || got != tc.pending {
				t.Fatalf("pending %v %v, want %v", got, err, tc.pending)
			}
		})
	}
}

func ptr(s string) *string { return &s }

func TestNoticeKey(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "spenden.db"), Options{})
	ctx := context.Background()
	if k, err := s.NoticeKey(ctx); err != nil || k != "" {
		t.Fatalf("%q %v", k, err)
	}
	if err := s.SetNoticeKey(ctx, "spenden-exemption-expiring-2026-03-15"); err != nil {
		t.Fatal(err)
	}
	if k, err := s.NoticeKey(ctx); err != nil || k != "spenden-exemption-expiring-2026-03-15" {
		t.Fatalf("%q %v", k, err)
	}
}
