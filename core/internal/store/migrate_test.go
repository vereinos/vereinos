package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/vereinos/vereinos/core/internal/i18n"
)

func newDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := openDB(context.Background(), path)
	if err != nil {
		t.Fatalf("openDB: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func file(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }

func tableExists(t *testing.T, db *sql.DB, name string) bool {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_schema WHERE type = 'table' AND name = ?`, name).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n > 0
}

func TestMigrate(t *testing.T) {
	cases := []struct {
		name        string
		fsys        fstest.MapFS
		wantErr     string
		wantVersion int
		check       func(t *testing.T, db *sql.DB)
	}{
		{
			name: "multiple statements run completely",
			fsys: fstest.MapFS{
				"0001_a.sql": file(`CREATE TABLE a (x INTEGER) STRICT;
INSERT INTO a VALUES (1);
INSERT INTO a VALUES (2);`),
			},
			wantVersion: 1,
			check: func(t *testing.T, db *sql.DB) {
				if n := countRows(t, db, "a"); n != 2 {
					t.Fatalf("rows in a = %d, want 2", n)
				}
			},
		},
		{
			name: "failing second migration leaves version 1 and no remnants",
			fsys: fstest.MapFS{
				"0001_a.sql": file(`CREATE TABLE a (x INTEGER) STRICT`),
				"0002_b.sql": file(`CREATE TABLE b (x INTEGER) STRICT; INSERT INTO missing VALUES (1);`),
			},
			wantErr:     "0002_b",
			wantVersion: 1,
			check: func(t *testing.T, db *sql.DB) {
				if tableExists(t, db, "b") {
					t.Fatal("table b survived a failed migration")
				}
			},
		},
		{
			name:    "gap",
			fsys:    fstest.MapFS{"0001_a.sql": file(`SELECT 1`), "0003_c.sql": file(`SELECT 1`)},
			wantErr: "without gaps",
		},
		{
			name:    "duplicate version",
			fsys:    fstest.MapFS{"0001_a.sql": file(`SELECT 1`), "0001_b.sql": file(`SELECT 1`)},
			wantErr: "duplicate migration version 0001",
		},
		{
			name:    "does not start at 1",
			fsys:    fstest.MapFS{"0002_b.sql": file(`SELECT 1`)},
			wantErr: "without gaps",
		},
		{
			name:    "bad file name",
			fsys:    fstest.MapFS{"1_a.sql": file(`SELECT 1`)},
			wantErr: "does not match",
		},
		{
			name: "other files are ignored",
			fsys: fstest.MapFS{
				"0001_a.sql": file(`CREATE TABLE a (x INTEGER) STRICT`),
				"README.md":  file(`notes`),
			},
			wantVersion: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
			err := migrate(ctx, db, tc.fsys)
			if tc.wantErr == "" && err != nil {
				t.Fatalf("migrate: %v", err)
			}
			if tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("migrate: got %v, want error containing %q", err, tc.wantErr)
			}
			if tc.wantVersion > 0 {
				v, err := schemaVersion(ctx, db)
				if err != nil {
					t.Fatal(err)
				}
				if v != tc.wantVersion {
					t.Fatalf("version = %d, want %d", v, tc.wantVersion)
				}
			}
			if tc.check != nil {
				tc.check(t, db)
			}
		})
	}
}

func TestMigrateRecordsChecksumAndTime(t *testing.T) {
	ctx := context.Background()
	db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	content := `CREATE TABLE a (x INTEGER) STRICT`
	if err := migrate(ctx, db, fstest.MapFS{"0001_first_table.sql": file(content)}); err != nil {
		t.Fatal(err)
	}
	var name, sum, at string
	if err := db.QueryRow(`SELECT name, checksum, applied_at FROM schema_migrations WHERE version = 1`).Scan(&name, &sum, &at); err != nil {
		t.Fatal(err)
	}
	want := sha256.Sum256([]byte(content))
	if name != "first_table" || sum != hex.EncodeToString(want[:]) {
		t.Fatalf("row = (%q, %q), want (first_table, sha256 of content)", name, sum)
	}
	if ts, err := time.Parse(time.RFC3339, at); err != nil || !strings.HasSuffix(at, "Z") || time.Since(ts) > time.Minute {
		t.Fatalf("applied_at %q is not a recent RFC 3339 UTC time (%v)", at, err)
	}
}

func TestMigrateRefuses(t *testing.T) {
	v1 := fstest.MapFS{"0001_a.sql": file(`CREATE TABLE a (x INTEGER) STRICT`)}
	v2 := fstest.MapFS{
		"0001_a.sql": v1["0001_a.sql"],
		"0002_b.sql": file(`CREATE TABLE b (x INTEGER) STRICT`),
	}
	edited := fstest.MapFS{
		"0001_a.sql": v1["0001_a.sql"],
		"0002_b.sql": file(`CREATE TABLE b (x INTEGER, y TEXT) STRICT`),
	}
	cases := []struct {
		name string
		fsys fstest.MapFS
		want error
	}{
		{"older binary", v1, ErrSchemaTooNew},
		{"edited migration", edited, ErrMigrationChanged},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
			if err := migrate(ctx, db, v2); err != nil {
				t.Fatal(err)
			}
			if err := migrate(ctx, db, tc.fsys); !errors.Is(err, tc.want) {
				t.Fatalf("migrate: got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestMigrateConcurrently(t *testing.T) {
	fsys := fstest.MapFS{}
	const n = 5
	for i := 1; i <= n; i++ {
		fsys[fmt.Sprintf("%04d_t%d.sql", i, i)] = file(fmt.Sprintf(`CREATE TABLE t%d (x INTEGER) STRICT; INSERT INTO t%d VALUES (%d);`, i, i, i))
	}
	for round := range 5 {
		t.Run(fmt.Sprint(round), func(t *testing.T) {
			ctx := context.Background()
			path := filepath.Join(t.TempDir(), "core.db")
			// Separate pools stand in for two processes.
			dbs := []*sql.DB{newDB(t, path), newDB(t, path)}
			errs := make([]error, len(dbs))
			var wg sync.WaitGroup
			for i, db := range dbs {
				wg.Go(func() { errs[i] = migrate(ctx, db, fsys) })
			}
			wg.Wait()
			for i, err := range errs {
				if err != nil {
					t.Fatalf("migrate %d: %v", i, err)
				}
			}
			rows, err := dbs[0].Query(`SELECT version, COUNT(*) FROM schema_migrations GROUP BY version`)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			seen := 0
			for rows.Next() {
				var v, c int
				if err := rows.Scan(&v, &c); err != nil {
					t.Fatal(err)
				}
				if c != 1 {
					t.Errorf("version %d recorded %d times", v, c)
				}
				seen++
			}
			if seen != n {
				t.Fatalf("%d versions recorded, want %d", seen, n)
			}
			for i := 1; i <= n; i++ {
				if c := countRows(t, dbs[0], fmt.Sprintf("t%d", i)); c != 1 {
					t.Errorf("t%d has %d rows, want 1", i, c)
				}
			}
		})
	}
}

func TestEmbeddedMigrationsAreValid(t *testing.T) {
	if latestEmbedded(t) < 1 {
		t.Fatal("expected at least migration 0001")
	}
}

// Every embedded migration must also apply to a database that already has
// the earlier ones, e.g. a core that ran version 0003 and is updated.
func TestEmbeddedMigrationsUpgradeFromEveryVersion(t *testing.T) {
	ctx := context.Background()
	all := embeddedMigrations()
	entries, err := fs.ReadDir(all, ".")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	latest := latestEmbedded(t)
	for from := 0; from < len(names); from++ {
		t.Run(fmt.Sprintf("from %04d", from), func(t *testing.T) {
			db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
			older := fstest.MapFS{}
			for _, name := range names[:from] {
				data, err := fs.ReadFile(all, name)
				if err != nil {
					t.Fatal(err)
				}
				older[name] = file(string(data))
			}
			if from > 0 {
				if err := migrate(ctx, db, older); err != nil {
					t.Fatalf("migrate to %04d: %v", from, err)
				}
			}
			if err := migrate(ctx, db, all); err != nil {
				t.Fatalf("migrate from %04d: %v", from, err)
			}
			if v, err := schemaVersion(ctx, db); err != nil || v != latest {
				t.Fatalf("version = %d (%v), want %d", v, err, latest)
			}
			var bad int
			if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_foreign_key_check`).Scan(&bad); err != nil || bad != 0 {
				t.Fatalf("foreign key violations: %d (%v)", bad, err)
			}
		})
	}
}

// Migration 0006 on a core that ran 0005 with an account: existing
// passkeys get an empty name, existing sessions count as confirmed at
// sign-in.
func TestMigration0006KeepsAccounts(t *testing.T) {
	ctx := context.Background()
	all := embeddedMigrations()
	upTo5 := fstest.MapFS{}
	entries, err := fs.ReadDir(all, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() < "0006" {
			data, err := fs.ReadFile(all, e.Name())
			if err != nil {
				t.Fatal(err)
			}
			upTo5[e.Name()] = file(string(data))
		}
	}
	db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	if err := migrate(ctx, db, upTo5); err != nil {
		t.Fatal(err)
	}
	if v, _ := schemaVersion(ctx, db); v != 5 {
		t.Fatalf("version = %d, want 5", v)
	}
	const acc = "00000000-0000-4000-8000-000000000001"
	for _, q := range []string{
		`INSERT INTO accounts (id, display_name, created_at) VALUES ('` + acc + `', 'Erika', '2026-10-01T08:00:00Z')`,
		`INSERT INTO passkeys (credential_id, account_id, public_key, sign_count, transports, backup_eligible, created_at)
		 VALUES (x'0102', '` + acc + `', x'03', 0, '["internal"]', 1, '2026-10-01T08:00:00Z')`,
		`INSERT INTO sessions (id, token_hash, account_id, created_at, last_seen_at, expires_at)
		 VALUES ('00000000-0000-4000-8000-000000000002', zeroblob(32), '` + acc + `', '2026-10-01T08:00:00Z', '2026-10-01T09:00:00Z', '2026-10-01T20:00:00Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrate(ctx, db, all); err != nil {
		t.Fatalf("migrate from 0005 with data: %v", err)
	}
	var name, verified string
	if err := db.QueryRow(`SELECT name FROM passkeys`).Scan(&name); err != nil || name != "" {
		t.Fatalf("passkey name = %q (%v), want empty", name, err)
	}
	if err := db.QueryRow(`SELECT verified_at FROM sessions`).Scan(&verified); err != nil || verified != "2026-10-01T08:00:00Z" {
		t.Fatalf("session verified_at = %q (%v), want created_at", verified, err)
	}
	for _, q := range []string{
		`INSERT INTO passkeys (credential_id, account_id, public_key, sign_count, backup_eligible, created_at, name)
		 VALUES (x'09', '` + acc + `', x'03', 0, 0, '2026-10-01T08:00:00Z', '` + strings.Repeat("x", 65) + `')`,
		`INSERT INTO recovery_tokens (token_hash, account_id, created_at, expires_at) VALUES (x'01', '` + acc + `', 'x', 'y')`,
		`INSERT INTO totp (account_id, secret_enc, last_step, created_at) VALUES ('` + acc + `', x'00', 0, 'x')`,
	} {
		if _, err := db.Exec(q); err == nil {
			t.Errorf("CHECK did not refuse: %s", q)
		}
	}
}

// migrationsBefore returns the embedded migrations whose file name sorts
// before prefix, e.g. "0007" for a database at version 0006.
func migrationsBefore(t *testing.T, prefix string) fstest.MapFS {
	t.Helper()
	all := embeddedMigrations()
	entries, err := fs.ReadDir(all, ".")
	if err != nil {
		t.Fatal(err)
	}
	out := fstest.MapFS{}
	for _, e := range entries {
		if e.Name() < prefix {
			data, err := fs.ReadFile(all, e.Name())
			if err != nil {
				t.Fatal(err)
			}
			out[e.Name()] = file(string(data))
		}
	}
	return out
}

// Migration 0007 (issue #40) on a core that ran 0006 with assignments to
// principals without an account: they stay, and from then on the triggers
// only let roles go to accounts.
func TestMigration0007RoleAccounts(t *testing.T) {
	const (
		accA  = "00000000-0000-4000-8000-00000000000a" // holds admin
		accB  = "00000000-0000-4000-8000-00000000000b" // holds kasse
		accC  = "00000000-0000-4000-8000-00000000000c" // holds no role
		ghost = "ghost"                                // no account, holds admin and kasse
		now   = `'2026-10-22T09:30:00Z'`
	)
	// base returns a database at version 0006 with accounts and orphaned
	// assignments, migrated to the latest version.
	base := func(t *testing.T) *sql.DB {
		ctx := context.Background()
		db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
		if err := migrate(ctx, db, migrationsBefore(t, "0007")); err != nil {
			t.Fatal(err)
		}
		if v, _ := schemaVersion(ctx, db); v != 6 {
			t.Fatalf("version = %d, want 6", v)
		}
		for _, q := range []string{
			`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES ('kasse', 'Kasse', 0, ` + now + `, ` + now + `)`,
			`INSERT INTO accounts (id, display_name, created_at) VALUES ('` + accA + `', 'A', ` + now + `), ('` + accB + `', 'B', ` + now + `), ('` + accC + `', 'C', ` + now + `)`,
			`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES
				('` + accA + `', 'admin', ` + now + `), ('` + ghost + `', 'admin', ` + now + `),
				('` + accB + `', 'kasse', ` + now + `), ('` + ghost + `', 'kasse', ` + now + `)`,
		} {
			if _, err := db.Exec(q); err != nil {
				t.Fatal(err)
			}
		}
		if err := migrate(ctx, db, embeddedMigrations()); err != nil {
			t.Fatalf("migrate from 0006 with orphaned assignments: %v", err)
		}
		return db
	}
	count := func(t *testing.T, db *sql.DB, where string) int {
		t.Helper()
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM role_assignments WHERE ` + where).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	t.Run("orphans kept", func(t *testing.T) {
		db := base(t)
		if n := count(t, db, `principal_id = '`+ghost+`'`); n != 2 {
			t.Fatalf("orphaned assignments = %d, want 2", n)
		}
		if n := count(t, db, `1`); n != 4 {
			t.Fatalf("assignments = %d, want 4", n)
		}
	})

	cases := []struct {
		name    string
		prep    string // runs before stmt, must succeed
		stmt    string
		wantErr string // part of the trigger's message if stmt must fail
		check   string // optional condition on role_assignments ...
		want    int    // ... and the number of rows it must match
	}{
		{name: "insert without account", stmt: `INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES ('nobody', 'kasse', ` + now + `)`, wantErr: "roles can only be assigned to accounts"},
		{name: "insert or replace without account", stmt: `INSERT OR REPLACE INTO role_assignments (principal_id, role_id, created_at) VALUES ('nobody', 'admin', ` + now + `)`, wantErr: "roles can only be assigned to accounts"},
		{name: "replace of an orphan", stmt: `REPLACE INTO role_assignments (principal_id, role_id, created_at) VALUES ('` + ghost + `', 'admin', ` + now + `)`, wantErr: "roles can only be assigned to accounts"},
		{name: "insert or ignore without account", stmt: `INSERT OR IGNORE INTO role_assignments (principal_id, role_id, created_at) VALUES ('nobody', 'kasse', ` + now + `)`, wantErr: "roles can only be assigned to accounts"},
		{name: "upsert without account", stmt: `INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES ('nobody', 'kasse', ` + now + `)
			ON CONFLICT (principal_id, role_id) DO NOTHING`, wantErr: "roles can only be assigned to accounts"},
		{name: "insert with account", stmt: `INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES ('` + accC + `', 'kasse', ` + now + `)`,
			check: `principal_id = '` + accC + `'`, want: 1},
		{name: "replace with account keeps it", stmt: `REPLACE INTO role_assignments (principal_id, role_id, created_at) VALUES ('` + accA + `', 'admin', ` + now + `)`,
			check: `principal_id = '` + accA + `' AND role_id = 'admin'`, want: 1},
		// accA has no member, so it is the last effective administrator
		// as well; the trigger of 0036 is newer and answers first.
		{name: "delete last admin account despite orphan", stmt: `DELETE FROM role_assignments WHERE principal_id = '` + accA + `' AND role_id = 'admin'`, wantErr: "last effective administrator"},
		{name: "delete every admin", stmt: `DELETE FROM role_assignments WHERE role_id = 'admin'`, wantErr: "cannot be removed"},
		{name: "delete orphaned admin", stmt: `DELETE FROM role_assignments WHERE principal_id = '` + ghost + `' AND role_id = 'admin'`,
			check: `role_id = 'admin'`, want: 1},
		{name: "delete one of two admin accounts",
			prep:  `INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES ('` + accB + `', 'admin', ` + now + `)`,
			stmt:  `DELETE FROM role_assignments WHERE principal_id = '` + accA + `' AND role_id = 'admin'`,
			check: `role_id = 'admin' AND principal_id = '` + accB + `'`, want: 1},
		{name: "delete account with roles", stmt: `DELETE FROM accounts WHERE id = '` + accB + `'`, wantErr: "withdraw the roles"},
		{name: "delete account without roles", stmt: `DELETE FROM accounts WHERE id = '` + accC + `'`},
		{name: "delete account after its roles",
			prep: `DELETE FROM role_assignments WHERE principal_id = '` + accB + `'`,
			stmt: `DELETE FROM accounts WHERE id = '` + accB + `'`},
		{name: "change account id", stmt: `UPDATE accounts SET id = '00000000-0000-4000-8000-00000000000d' WHERE id = '` + accC + `'`, wantErr: "account ids cannot be changed"},
		{name: "change account id with roles", stmt: `UPDATE accounts SET id = '00000000-0000-4000-8000-00000000000d' WHERE id = '` + accA + `'`, wantErr: "account ids cannot be changed"},
		{name: "update or replace onto another account", stmt: `UPDATE OR REPLACE accounts SET id = '` + accA + `' WHERE id = '` + accC + `'`, wantErr: "account ids cannot be changed"},
		{name: "change display name", stmt: `UPDATE accounts SET display_name = 'Neu' WHERE id = '` + accA + `'`},
		{name: "replace account keeps its roles", stmt: `REPLACE INTO accounts (id, display_name, created_at) VALUES ('` + accA + `', 'A2', ` + now + `)`,
			check: `principal_id = '` + accA + `'`, want: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := base(t)
			if tc.prep != "" {
				if _, err := db.Exec(tc.prep); err != nil {
					t.Fatalf("prep: %v", err)
				}
			}
			before := count(t, db, `1`)
			_, err := db.Exec(tc.stmt)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want %q", err, tc.wantErr)
				}
				if n := count(t, db, `1`); n != before {
					t.Fatalf("assignments = %d after the refused statement, want %d", n, before)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.check != "" {
				if n := count(t, db, tc.check); n != tc.want {
					t.Fatalf("assignments where %s = %d, want %d", tc.check, n, tc.want)
				}
			}
		})
	}
}

// Migration 0008 (issue #41) on a core that ran 0007 with an account:
// existing accounts belong to no member, a member has at most one account,
// and erasing a member unlinks its account and deletes its invitation.
func TestMigration0008Invitations(t *testing.T) {
	const (
		first  = "00000000-0000-4000-8000-000000000001"
		second = "00000000-0000-4000-8000-000000000002"
		third  = "00000000-0000-4000-8000-000000000003"
		member = "00000000-0000-4000-8000-0000000000a1"
		other  = "00000000-0000-4000-8000-0000000000a2"
		now    = `'2026-10-22T09:30:00Z'`
	)
	ctx := context.Background()
	db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	if err := migrate(ctx, db, migrationsBefore(t, "0008")); err != nil {
		t.Fatal(err)
	}
	if v, _ := schemaVersion(ctx, db); v != 7 {
		t.Fatalf("version = %d, want 7", v)
	}
	if _, err := db.Exec(`INSERT INTO accounts (id, display_name, created_at) VALUES ('` + first + `', 'Erika', ` + now + `)`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, embeddedMigrations()); err != nil {
		t.Fatalf("migrate from 0007 with an account: %v", err)
	}
	var linked sql.NullString
	if err := db.QueryRow(`SELECT member_id FROM accounts WHERE id = '` + first + `'`).Scan(&linked); err != nil || linked.Valid {
		t.Fatalf("member_id of an existing account = %v (%v), want NULL", linked, err)
	}

	exec := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at) VALUES
		('` + member + `', 'E', 'M', '2020-01-01', ` + now + `, ` + now + `),
		('` + other + `', 'F', 'N', '2020-01-01', ` + now + `, ` + now + `)`)
	exec(`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES ('` + second + `', 'Kasse', ` + now + `, '` + member + `')`)
	exec(`INSERT INTO invitations (id, token_hash, member_id, created_at, expires_at) VALUES ('` + third + `', zeroblob(32), '` + member + `', ` + now + `, ` + now + `)`)

	for _, q := range []string{
		// A second account for the same member.
		`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES ('` + third + `', 'X', ` + now + `, '` + member + `')`,
		`UPDATE accounts SET member_id = '` + member + `' WHERE id = '` + first + `'`,
		// An account or invitation for a member that does not exist.
		`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES ('` + third + `', 'X', ` + now + `, 'nobody')`,
		`INSERT INTO invitations (id, token_hash, member_id, created_at, expires_at) VALUES ('00000000-0000-4000-8000-000000000004', randomblob(32), 'nobody', ` + now + `, ` + now + `)`,
		// A second invitation for the same member, a reused token, bad shapes.
		`INSERT INTO invitations (id, token_hash, member_id, created_at, expires_at) VALUES ('00000000-0000-4000-8000-000000000004', randomblob(32), '` + member + `', ` + now + `, ` + now + `)`,
		`INSERT INTO invitations (id, token_hash, member_id, created_at, expires_at) VALUES ('00000000-0000-4000-8000-000000000004', zeroblob(32), '` + other + `', ` + now + `, ` + now + `)`,
		`INSERT INTO invitations (id, token_hash, member_id, created_at, expires_at) VALUES ('00000000-0000-4000-8000-000000000004', x'01', '` + other + `', ` + now + `, ` + now + `)`,
		`INSERT INTO invitations (id, token_hash, member_id, created_at, expires_at) VALUES ('short', randomblob(32), '` + other + `', ` + now + `, ` + now + `)`,
	} {
		if _, err := db.Exec(q); err == nil {
			t.Errorf("not refused: %s", q)
		}
	}

	exec(`DELETE FROM members WHERE id = '` + member + `'`)
	if err := db.QueryRow(`SELECT member_id FROM accounts WHERE id = '` + second + `'`).Scan(&linked); err != nil || linked.Valid {
		t.Fatalf("member_id after erasing the member = %v (%v), want NULL", linked, err)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM invitations`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("invitations after erasing the member = %d (%v), want 0", n, err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM accounts`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("accounts after erasing the member = %d (%v), want 2", n, err)
	}
}

// Migration 0009 (issue #42) on a core that ran 0008 with accounts: all
// accounts stay active, and the triggers keep roles and sessions away from
// a locked account and roles from being left on one.
func TestMigration0009AccountLock(t *testing.T) {
	const (
		admin  = "00000000-0000-4000-8000-000000000001" // holds admin
		plain  = "00000000-0000-4000-8000-000000000002" // holds no role
		locked = "00000000-0000-4000-8000-000000000003" // locked after the migration
		now    = `'2026-10-22T09:30:00Z'`
	)
	base := func(t *testing.T) *sql.DB {
		ctx := context.Background()
		db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
		if err := migrate(ctx, db, migrationsBefore(t, "0009")); err != nil {
			t.Fatal(err)
		}
		if v, _ := schemaVersion(ctx, db); v != 8 {
			t.Fatalf("version = %d, want 8", v)
		}
		for _, q := range []string{
			`INSERT INTO accounts (id, display_name, created_at) VALUES ('` + admin + `', 'A', ` + now + `), ('` + plain + `', 'B', ` + now + `), ('` + locked + `', 'C', ` + now + `)`,
			`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES ('` + admin + `', 'admin', ` + now + `)`,
		} {
			if _, err := db.Exec(q); err != nil {
				t.Fatal(err)
			}
		}
		if err := migrate(ctx, db, embeddedMigrations()); err != nil {
			t.Fatalf("migrate from 0008 with accounts: %v", err)
		}
		var active int
		if err := db.QueryRow(`SELECT COUNT(*) FROM accounts WHERE disabled_at IS NULL AND disabled_reason IS NULL`).Scan(&active); err != nil || active != 3 {
			t.Fatalf("active accounts after the migration = %d (%v), want 3", active, err)
		}
		if _, err := db.Exec(`UPDATE accounts SET disabled_at = ` + now + `, disabled_reason = 'admin' WHERE id = '` + locked + `'`); err != nil {
			t.Fatalf("locking an account without roles: %v", err)
		}
		return db
	}
	session := func(id, account string) string {
		return `INSERT INTO sessions (id, token_hash, account_id, created_at, last_seen_at, expires_at, verified_at)
			VALUES ('` + id + `', randomblob(32), '` + account + `', ` + now + `, ` + now + `, ` + now + `, ` + now + `)`
	}
	const sessID = "00000000-0000-4000-8000-0000000000f1"

	cases := []struct {
		name    string
		prep    string
		stmt    string
		wantErr string // empty: stmt must succeed
	}{
		{name: "assign to locked account", stmt: `INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES ('` + locked + `', 'admin', ` + now + `)`, wantErr: "locked account"},
		{name: "replace onto locked account", stmt: `REPLACE INTO role_assignments (principal_id, role_id, created_at) VALUES ('` + locked + `', 'admin', ` + now + `)`, wantErr: "locked account"},
		{name: "assign to active account", stmt: `INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES ('` + plain + `', 'admin', ` + now + `)`},
		{name: "session for locked account", stmt: session(sessID, locked), wantErr: "cannot sign in"},
		{name: "session moved to locked account", prep: session(sessID, plain), stmt: `UPDATE sessions SET account_id = '` + locked + `' WHERE id = '` + sessID + `'`, wantErr: "cannot sign in"},
		{name: "session for active account", stmt: session(sessID, plain)},
		{name: "lock account with roles", stmt: `UPDATE accounts SET disabled_at = ` + now + `, disabled_reason = 'admin' WHERE id = '` + admin + `'`, wantErr: "withdraw the roles"},
		{name: "replace account with roles as locked", stmt: `REPLACE INTO accounts (id, display_name, created_at, disabled_at, disabled_reason) VALUES ('` + admin + `', 'A', ` + now + `, ` + now + `, 'admin')`, wantErr: "withdraw the roles"},
		{name: "lock without reason", stmt: `UPDATE accounts SET disabled_at = ` + now + ` WHERE id = '` + plain + `'`, wantErr: "CHECK"},
		{name: "reason without time", stmt: `UPDATE accounts SET disabled_reason = 'admin' WHERE id = '` + plain + `'`, wantErr: "CHECK"},
		{name: "unknown reason", stmt: `UPDATE accounts SET disabled_at = ` + now + `, disabled_reason = 'other' WHERE id = '` + plain + `'`, wantErr: "CHECK"},
		{name: "time not RFC 3339", stmt: `UPDATE accounts SET disabled_at = 'yesterday', disabled_reason = 'admin' WHERE id = '` + plain + `'`, wantErr: "CHECK"},
		{name: "lock for member_left", stmt: `UPDATE accounts SET disabled_at = ` + now + `, disabled_reason = 'member_left' WHERE id = '` + plain + `'`},
		{name: "unlock", stmt: `UPDATE accounts SET disabled_at = NULL, disabled_reason = NULL WHERE id = '` + locked + `'`},
		{name: "last admin rule unchanged", stmt: `DELETE FROM role_assignments WHERE principal_id = '` + admin + `'`, wantErr: "cannot be removed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := base(t)
			if tc.prep != "" {
				if _, err := db.Exec(tc.prep); err != nil {
					t.Fatalf("prep: %v", err)
				}
			}
			_, err := db.Exec(tc.stmt)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

// Remembered roles of a locked account (0009) go with their role and with
// their account.
func TestMigration0009LockedRolesCascade(t *testing.T) {
	const (
		acc = "00000000-0000-4000-8000-000000000001"
		now = `'2026-10-22T09:30:00Z'`
	)
	db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	if err := migrate(context.Background(), db, embeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES ('kasse', 'Kasse', 0, ` + now + `, ` + now + `), ('vorstand', 'Vorstand', 0, ` + now + `, ` + now + `)`,
		`INSERT INTO accounts (id, display_name, created_at, disabled_at, disabled_reason) VALUES ('` + acc + `', 'A', ` + now + `, ` + now + `, 'admin')`,
		`INSERT INTO account_locked_roles (account_id, role_id) VALUES ('` + acc + `', 'kasse'), ('` + acc + `', 'vorstand')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	count := func() int {
		t.Helper()
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM account_locked_roles`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if _, err := db.Exec(`INSERT INTO account_locked_roles (account_id, role_id) VALUES ('` + acc + `', 'missing')`); err == nil {
		t.Error("remembered an unknown role")
	}
	if _, err := db.Exec(`DELETE FROM roles WHERE id = 'kasse'`); err != nil {
		t.Fatal(err)
	}
	if n := count(); n != 1 {
		t.Fatalf("remembered roles after deleting a role = %d, want 1", n)
	}
	if _, err := db.Exec(`DELETE FROM accounts WHERE id = '` + acc + `'`); err != nil {
		t.Fatal(err)
	}
	if n := count(); n != 0 {
		t.Fatalf("remembered roles after deleting the account = %d, want 0", n)
	}
}

// Migration 0010 on a core that ran 0009 with accounts: member_erased_at
// is NULL, takes only RFC 3339 times and only on active accounts.
func TestMigration0010MemberErased(t *testing.T) {
	const (
		active = "00000000-0000-4000-8000-000000000001"
		locked = "00000000-0000-4000-8000-000000000002"
		now    = `'2026-10-23T09:30:00Z'`
	)
	base := func(t *testing.T) *sql.DB {
		ctx := context.Background()
		db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
		if err := migrate(ctx, db, migrationsBefore(t, "0010")); err != nil {
			t.Fatal(err)
		}
		if v, _ := schemaVersion(ctx, db); v != 9 {
			t.Fatalf("version = %d, want 9", v)
		}
		if _, err := db.Exec(`INSERT INTO accounts (id, display_name, created_at, disabled_at, disabled_reason) VALUES
			('` + active + `', 'A', ` + now + `, NULL, NULL), ('` + locked + `', 'B', ` + now + `, ` + now + `, 'member_left')`); err != nil {
			t.Fatal(err)
		}
		if err := migrate(ctx, db, embeddedMigrations()); err != nil {
			t.Fatalf("migrate from 0009 with accounts: %v", err)
		}
		var set int
		if err := db.QueryRow(`SELECT COUNT(*) FROM accounts WHERE member_erased_at IS NOT NULL`).Scan(&set); err != nil || set != 0 {
			t.Fatalf("accounts with member_erased_at after the migration = %d (%v), want 0", set, err)
		}
		return db
	}
	for _, tc := range []struct {
		name, prep, stmt, wantErr string
	}{
		{name: "set on active account", stmt: `UPDATE accounts SET member_erased_at = ` + now + ` WHERE id = '` + active + `'`},
		{name: "not RFC 3339", stmt: `UPDATE accounts SET member_erased_at = '23.10.2026' WHERE id = '` + active + `'`, wantErr: "CHECK"},
		{name: "date only", stmt: `UPDATE accounts SET member_erased_at = '2026-10-23' WHERE id = '` + active + `'`, wantErr: "CHECK"},
		{name: "set on locked account", stmt: `UPDATE accounts SET member_erased_at = ` + now + ` WHERE id = '` + locked + `'`, wantErr: "CHECK"},
		{name: "lock while set", prep: `UPDATE accounts SET member_erased_at = ` + now + ` WHERE id = '` + active + `'`,
			stmt: `UPDATE accounts SET disabled_at = ` + now + `, disabled_reason = 'member_left' WHERE id = '` + active + `'`, wantErr: "CHECK"},
		{name: "lock and clear", prep: `UPDATE accounts SET member_erased_at = ` + now + ` WHERE id = '` + active + `'`,
			stmt: `UPDATE accounts SET disabled_at = ` + now + `, disabled_reason = 'member_left', member_erased_at = NULL WHERE id = '` + active + `'`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := base(t)
			if tc.prep != "" {
				if _, err := db.Exec(tc.prep); err != nil {
					t.Fatalf("prep: %v", err)
				}
			}
			_, err := db.Exec(tc.stmt)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

// Migration 0011 (issue #10) on an empty database and on one at 0010: the
// single club row exists, unnamed, with the default colour and the wizard
// open at step 0; the CHECKs refuse what the service would never write.
func TestMigration0011Club(t *testing.T) {
	ctx := context.Background()
	for _, from := range []string{"empty", "0010"} {
		t.Run(from, func(t *testing.T) {
			db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
			if from == "0010" {
				if err := migrate(ctx, db, migrationsBefore(t, "0011")); err != nil {
					t.Fatal(err)
				}
				if v, _ := schemaVersion(ctx, db); v != 10 {
					t.Fatalf("version = %d, want 10", v)
				}
			}
			if err := migrate(ctx, db, embeddedMigrations()); err != nil {
				t.Fatal(err)
			}
			var (
				name, wizard, updated string
				color                 sql.NullString
				step                  int
			)
			if err := db.QueryRow(`SELECT name, color, wizard, wizard_step, updated_at FROM club`).Scan(&name, &color, &wizard, &step, &updated); err != nil {
				t.Fatal(err)
			}
			if name != "" || color.Valid || wizard != "open" || step != 0 {
				t.Fatalf("club = (%q, %v, %q, %d), want ('', NULL, 'open', 0)", name, color, wizard, step)
			}
			if _, err := time.Parse(time.RFC3339, updated); err != nil || !strings.HasSuffix(updated, "Z") {
				t.Fatalf("updated_at %q: %v", updated, err)
			}
			for _, q := range []string{
				`INSERT INTO club (id, updated_at) VALUES (2, '2026-10-23T08:00:00Z')`,
				`DELETE FROM club`,
				`UPDATE club SET color = '#ABCDEF'`,
				`UPDATE club SET color = 'red'`,
				`UPDATE club SET color = '#12345'`,
				`UPDATE club SET color = '#1234567'`,
				`UPDATE club SET name = '` + strings.Repeat("x", 101) + `'`,
				`UPDATE club SET wizard = 'gone'`,
				`UPDATE club SET wizard_step = 4`,
				`UPDATE club SET wizard_step = -1`,
				`UPDATE club SET updated_at = 'yesterday'`,
			} {
				if _, err := db.Exec(q); err == nil {
					t.Errorf("not refused: %s", q)
				}
			}
			if _, err := db.Exec(`UPDATE club SET color = '#1e6b52', wizard = 'done', wizard_step = 2`); err != nil {
				t.Fatalf("valid update refused: %v", err)
			}
			if n := countRows(t, db, "club"); n != 1 {
				t.Fatalf("club rows = %d, want 1", n)
			}
		})
	}
}

// Migration 0012 on a core at 0011 with audit entries: they keep an empty
// mac, the new index exists, and once an entry with MAC exists, entries
// without one are refused.
func TestMigration0012AuditChain(t *testing.T) {
	ctx := context.Background()
	db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	if err := migrate(ctx, db, migrationsBefore(t, "0012")); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO audit_log (at, actor_type, actor_id, action) VALUES ('2026-01-01T00:00:00Z', 'system', 'x', 'a.b')`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, embeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	var mac string
	if err := db.QueryRow(`SELECT mac FROM audit_log WHERE seq = 1`).Scan(&mac); err != nil || mac != "" {
		t.Fatalf("mac of the old entry = %q, %v; want empty", mac, err)
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_schema WHERE type = 'index' AND name = 'audit_log_target_id'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("index audit_log_target_id: %d, %v", n, err)
	}
	if _, err := db.Exec(`INSERT INTO audit_log (at, actor_type, actor_id, action) VALUES ('2026-01-02T00:00:00Z', 'system', 'x', 'a.b')`); err != nil {
		t.Fatalf("entry without mac before the chain: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO audit_log (at, actor_type, actor_id, action, mac) VALUES ('2026-01-03T00:00:00Z', 'system', 'x', 'a.b', ?)`, strings.Repeat("ab", 32)); err != nil {
		t.Fatalf("entry with mac: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO audit_log (at, actor_type, actor_id, action) VALUES ('2026-01-04T00:00:00Z', 'system', 'x', 'a.b')`); err == nil || !strings.Contains(err.Error(), "need a mac") {
		t.Fatalf("entry without mac after the chain began: %v", err)
	}
}

// Migration 0014 on a core at 0013 with an account: the account starts
// with factorless_logins 0; providers are capped, their issuer is fixed and
// identities go with provider or account.
func TestMigration0014ExternalLogin(t *testing.T) {
	const (
		acc   = "00000000-0000-4000-8000-000000000001"
		other = "00000000-0000-4000-8000-000000000002"
		now   = `'2026-10-22T09:30:00Z'`
	)
	ctx := context.Background()
	db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	if err := migrate(ctx, db, migrationsBefore(t, "0014")); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO accounts (id, display_name, created_at) VALUES ('` + acc + `', 'Erika', ` + now + `)`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, embeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := db.QueryRow(`SELECT factorless_logins FROM accounts WHERE id = '` + acc + `'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("factorless_logins = %d (%v), want 0", n, err)
	}
	exec := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	provider := func(id string) string {
		return `INSERT INTO external_providers (id, name, issuer, client_id, client_secret_enc, created_at, updated_at)
			VALUES ('` + id + `', 'N', 'https://idp.example', 'c', randomblob(40), ` + now + `, ` + now + `)`
	}
	exec(provider("google"))
	exec(`INSERT INTO accounts (id, display_name, created_at) VALUES ('` + other + `', 'Kasse', ` + now + `)`)
	exec(`INSERT INTO external_identities (provider_id, subject, account_id, created_at) VALUES ('google', 's1', '` + acc + `', ` + now + `)`)
	if err := db.QueryRow(`SELECT enabled FROM external_providers WHERE id = 'google'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("enabled = %d (%v), want 0", n, err)
	}
	for _, q := range []string{
		provider("Google"),
		provider("g"),
		provider("goo gle"),
		`INSERT INTO external_providers (id, name, issuer, client_id, client_secret_enc, created_at, updated_at) VALUES ('kc', 'N', 'http://idp.example', 'c', randomblob(40), ` + now + `, ` + now + `)`,
		`INSERT INTO external_providers (id, name, issuer, client_id, client_secret_enc, created_at, updated_at) VALUES ('kc', 'N', 'https://idp.example', 'c', x'01', ` + now + `, ` + now + `)`,
		`UPDATE external_providers SET issuer = 'https://evil.example' WHERE id = 'google'`,
		`UPDATE accounts SET factorless_logins = -1 WHERE id = '` + acc + `'`,
		// The same subject twice, two identities of one account at one provider.
		`INSERT INTO external_identities (provider_id, subject, account_id, created_at) VALUES ('google', 's1', '` + other + `', ` + now + `)`,
		`INSERT INTO external_identities (provider_id, subject, account_id, created_at) VALUES ('google', 's2', '` + acc + `', ` + now + `)`,
		`INSERT INTO external_identities (provider_id, subject, account_id, created_at) VALUES ('nope', 's3', '` + other + `', ` + now + `)`,
		`INSERT INTO external_identities (provider_id, subject, account_id, created_at) VALUES ('google', '', '` + other + `', ` + now + `)`,
	} {
		if _, err := db.Exec(q); err == nil {
			t.Errorf("not refused: %s", q)
		}
	}
	for _, id := range []string{"p2", "p3", "p4", "p5"} {
		exec(provider(id))
	}
	if _, err := db.Exec(provider("p6")); err == nil || !strings.Contains(err.Error(), "at most 5") {
		t.Fatalf("sixth provider: %v", err)
	}
	exec(`INSERT INTO external_identities (provider_id, subject, account_id, created_at) VALUES ('p2', 's1', '` + other + `', ` + now + `)`)
	exec(`DELETE FROM external_providers WHERE id = 'google'`)
	exec(`DELETE FROM accounts WHERE id = '` + other + `'`)
	if n := countRows(t, db, "external_identities"); n != 0 {
		t.Fatalf("%d identities left", n)
	}
}

// Migration 0015 on a core at 0014 with an OIDC client: entries need a
// client and a plausible upstream, and go with the client.
func TestMigration0015ModuleIngress(t *testing.T) {
	const now = `'2026-10-24T09:00:00Z'`
	ctx := context.Background()
	db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	if err := migrate(ctx, db, migrationsBefore(t, "0015")); err != nil {
		t.Fatal(err)
	}
	exec := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO oidc_clients (id, manifest, redirect_uris, secret_sha256, created_at, updated_at)
		VALUES ('imkerei', '{}', '["https://imkerei.verein.example/callback"]', zeroblob(32), ` + now + `, ` + now + `)`)
	if err := migrate(ctx, db, embeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	entry := func(id, upstream string) string {
		return `INSERT INTO module_ingress (module_id, upstream, created_at, updated_at) VALUES ('` + id + `', '` + upstream + `', ` + now + `, ` + now + `)`
	}
	for _, q := range []string{
		entry("nope", "http://imkerei:3000"),
		entry("imkerei", "https://imkerei:3000"),
		entry("imkerei", "unix:relative.sock"),
		entry("imkerei", ""),
	} {
		if _, err := db.Exec(q); err == nil {
			t.Errorf("not refused: %s", q)
		}
	}
	exec(entry("imkerei", "unix:/run/vereinos/ingress/imkerei.sock"))
	if _, err := db.Exec(entry("imkerei", "http://imkerei:3000")); err == nil {
		t.Fatal("second entry for one module")
	}
	exec(`DELETE FROM oidc_clients WHERE id = 'imkerei'`)
	if n := countRows(t, db, "module_ingress"); n != 0 {
		t.Fatalf("%d entries left after the client was removed", n)
	}
}

// Migration 0016 on a core at 0015 with an ingress entry: the entry stays
// as it is, no address is made (labels need crypto random, vos-core makes
// them), labels are DNS labels, unique, and go with the client.
func TestMigration0016ModuleAddress(t *testing.T) {
	const now = `'2026-10-24T09:00:00Z'`
	ctx := context.Background()
	db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	if err := migrate(ctx, db, migrationsBefore(t, "0016")); err != nil {
		t.Fatal(err)
	}
	exec := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	client := func(id string) string {
		return `INSERT INTO oidc_clients (id, manifest, redirect_uris, secret_sha256, created_at, updated_at)
			VALUES ('` + id + `', '{}', '["https://` + id + `.verein.example/callback"]', zeroblob(32), ` + now + `, ` + now + `)`
	}
	exec(client("imkerei"))
	exec(`INSERT INTO module_ingress (module_id, upstream, created_at, updated_at) VALUES ('imkerei', 'http://imkerei:3000', ` + now + `, ` + now + `)`)
	if err := migrate(ctx, db, embeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	var upstream, created, updated string
	if err := db.QueryRow(`SELECT upstream, created_at, updated_at FROM module_ingress WHERE module_id = 'imkerei'`).Scan(&upstream, &created, &updated); err != nil ||
		upstream != "http://imkerei:3000" || created != "2026-10-24T09:00:00Z" || updated != created {
		t.Fatalf("module_ingress changed: %q %q %q, %v", upstream, created, updated, err)
	}
	if n := countRows(t, db, "module_addresses"); n != 0 {
		t.Fatalf("module_addresses has %d rows, want 0", n)
	}
	address := func(id, label string) string {
		return `INSERT INTO module_addresses (module_id, label, created_at) VALUES ('` + id + `', '` + label + `', ` + now + `)`
	}
	for _, q := range []string{
		address("imkerei", "Imkerei-k7m2qx9a"),
		address("imkerei", "imkerei.k7m2qx9a"),
		address("imkerei", "-imkerei"),
		address("imkerei", "imkerei-"),
		address("imkerei", "abc"),
		address("imkerei", strings.Repeat("a", 64)),
		address("i", "imkerei-k7m2qx9a"),
		address(strings.Repeat("a", 33), "imkerei-k7m2qx9a"),
		`INSERT INTO module_addresses (module_id, label) VALUES ('imkerei', 'imkerei-k7m2qx9a')`,
	} {
		if _, err := db.Exec(q); err == nil {
			t.Errorf("not refused: %s", q)
		}
	}
	exec(address("imkerei", "imkerei-k7m2qx9a"))
	if _, err := db.Exec(address("imkerei", "imkerei-23456789")); err == nil {
		t.Fatal("second address for one module")
	}
	if _, err := db.Exec(address("kasse", "imkerei-k7m2qx9a")); err == nil {
		t.Fatal("one label for two modules")
	}
	// No foreign key: the address may come before the client.
	exec(address("kasse", "kasse-23456789"))
	// Updating a client keeps its address; removing it removes the address.
	exec(`UPDATE oidc_clients SET updated_at = '2026-10-25T09:00:00Z' WHERE id = 'imkerei'`)
	if n := countRows(t, db, "module_addresses"); n != 2 {
		t.Fatalf("%d addresses after updating a client, want 2", n)
	}
	exec(client("kasse"))
	exec(`DELETE FROM oidc_clients WHERE id = 'imkerei'`)
	var left string
	if err := db.QueryRow(`SELECT group_concat(module_id) FROM module_addresses`).Scan(&left); err != nil || left != "kasse" {
		t.Fatalf("addresses left: %q, %v; want kasse", left, err)
	}
}

// Migration 0018 (setup step "Domain") on a core at 0017: the wizard has
// four steps, a stored step 2 (security) becomes 3, the other columns
// stay, and the row still cannot be deleted.
func TestMigration0018ClubDomainStep(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct{ before, after int }{{0, 0}, {1, 1}, {2, 3}} {
		t.Run(fmt.Sprintf("step %d", tc.before), func(t *testing.T) {
			db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
			if err := migrate(ctx, db, migrationsBefore(t, "0018")); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`UPDATE club SET name = 'TSV', color = '#1e6b52', wizard = 'later', wizard_step = ?, updated_at = '2026-10-23T08:00:00Z'`, tc.before); err != nil {
				t.Fatal(err)
			}
			if err := migrate(ctx, db, embeddedMigrations()); err != nil {
				t.Fatal(err)
			}
			var (
				name, color, wizard, updated string
				step                         int
			)
			if err := db.QueryRow(`SELECT name, color, wizard, wizard_step, updated_at FROM club WHERE id = 1`).Scan(&name, &color, &wizard, &step, &updated); err != nil {
				t.Fatal(err)
			}
			if name != "TSV" || color != "#1e6b52" || wizard != "later" || step != tc.after || updated != "2026-10-23T08:00:00Z" {
				t.Fatalf("club = (%q, %q, %q, %d, %q), want step %d and the rest unchanged", name, color, wizard, step, updated, tc.after)
			}
			if _, err := db.Exec(`UPDATE club SET wizard_step = 3`); err != nil {
				t.Fatalf("step 3 refused: %v", err)
			}
			for _, q := range []string{
				`UPDATE club SET wizard_step = 4`,
				`UPDATE club SET wizard_step = -1`,
				`DELETE FROM club`,
				`INSERT INTO club (id, updated_at) VALUES (2, '2026-10-23T08:00:00Z')`,
				`UPDATE club SET color = 'red'`,
			} {
				if _, err := db.Exec(q); err == nil {
					t.Errorf("not refused: %s", q)
				}
			}
			if n := countRows(t, db, "club"); n != 1 {
				t.Fatalf("club rows = %d, want 1", n)
			}
			var leftover int
			if err := db.QueryRow(`SELECT count(*) FROM sqlite_schema WHERE name = 'club_new'`).Scan(&leftover); err != nil || leftover != 0 {
				t.Fatalf("club_new left behind: %d, %v", leftover, err)
			}
		})
	}
}

// Migration 0030 (issue #44) on an empty database and on one at 0029: the
// single row of the controller exists with nothing given; the CHECKs
// refuse what the service would never write and the row cannot be deleted.
func TestMigration0030PrivacyController(t *testing.T) {
	ctx := context.Background()
	for _, from := range []string{"empty", "0029"} {
		t.Run(from, func(t *testing.T) {
			db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
			if from == "0029" {
				if err := migrate(ctx, db, migrationsBefore(t, "0030")); err != nil {
					t.Fatal(err)
				}
				if tableExists(t, db, "privacy_controller") {
					t.Fatal("privacy_controller before 0030")
				}
			}
			if err := migrate(ctx, db, embeddedMigrations()); err != nil {
				t.Fatal(err)
			}
			var (
				address, representation, contact, dpoContact, updated string
				appointed                                             sql.NullInt64
			)
			if err := db.QueryRow(`SELECT address, representation, contact, dpo_appointed, dpo_contact, updated_at FROM privacy_controller WHERE id = 1`).
				Scan(&address, &representation, &contact, &appointed, &dpoContact, &updated); err != nil {
				t.Fatal(err)
			}
			if address != "" || representation != "" || contact != "" || appointed.Valid || dpoContact != "" {
				t.Fatalf("row = (%q, %q, %q, %v, %q), want nothing given", address, representation, contact, appointed, dpoContact)
			}
			if _, err := time.Parse(time.RFC3339, updated); err != nil || !strings.HasSuffix(updated, "Z") {
				t.Fatalf("updated_at %q: %v", updated, err)
			}
			for _, q := range []string{
				`INSERT INTO privacy_controller (id, updated_at) VALUES (2, '2026-11-04T08:00:00Z')`,
				`DELETE FROM privacy_controller`,
				`UPDATE privacy_controller SET address = '` + strings.Repeat("x", 301) + `'`,
				`UPDATE privacy_controller SET representation = '` + strings.Repeat("x", 301) + `'`,
				`UPDATE privacy_controller SET contact = '` + strings.Repeat("x", 201) + `'`,
				`UPDATE privacy_controller SET dpo_appointed = 2`,
				`UPDATE privacy_controller SET dpo_appointed = 1, dpo_contact = '` + strings.Repeat("x", 301) + `'`,
				`UPDATE privacy_controller SET dpo_appointed = 0, dpo_contact = 'dsb@example.org'`,
				`UPDATE privacy_controller SET dpo_appointed = NULL, dpo_contact = 'dsb@example.org'`,
				`UPDATE privacy_controller SET updated_at = 'yesterday'`,
			} {
				if _, err := db.Exec(q); err == nil {
					t.Errorf("not refused: %s", q)
				}
			}
			if _, err := db.Exec(`UPDATE privacy_controller SET address = ?, dpo_appointed = 1, dpo_contact = 'dsb@example.org'`, strings.Repeat("ä", 300)); err != nil {
				t.Fatalf("valid update refused: %v", err)
			}
			if n := countRows(t, db, "privacy_controller"); n != 1 {
				t.Fatalf("rows = %d, want 1", n)
			}
		})
	}
}

// Migration 0031 on a database at 0030 with devices and a waiting push:
// every device has consent version 0 and consented when it was switched
// on, the waiting push stays, and the CHECKs refuse a bad version or time.
func TestMigration0031PushConsent(t *testing.T) {
	ctx := context.Background()
	const (
		acc  = "00000000-0000-4000-8000-000000000001"
		devA = "00000000-0000-4000-8000-00000000000a"
		devB = "00000000-0000-4000-8000-00000000000b"
	)
	db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	if err := migrate(ctx, db, migrationsBefore(t, "0031")); err != nil {
		t.Fatal(err)
	}
	key := "x'04" + strings.Repeat("00", 64) + "'"
	auth := "x'" + strings.Repeat("00", 16) + "'"
	for _, q := range []string{
		`INSERT INTO accounts (id, display_name, created_at) VALUES ('` + acc + `', 'A', '2026-01-01T00:00:00Z')`,
		`INSERT INTO push_subscriptions (id, account_id, endpoint, p256dh, auth, lang, label, created_at, last_seen_at)
		 VALUES ('` + devA + `', '` + acc + `', 'https://fcm.googleapis.com/a', ` + key + `, ` + auth + `, 'de', 'A', '2026-10-01T08:00:00Z', '2026-11-01T08:00:00Z'),
		        ('` + devB + `', '` + acc + `', 'https://fcm.googleapis.com/b', ` + key + `, ` + auth + `, 'en', 'B', '2026-10-02T09:00:00Z', '2026-11-02T08:00:00Z')`,
		`INSERT INTO notifications (seq, id, account_id, source, kind, importance, title, url, created_at)
		 VALUES (1, '00000000-0000-4000-8000-000000000099', '` + acc + `', 'core', 'hint', 'normal', '{"de":"T"}', '', '2026-11-03T08:00:00Z')`,
		`INSERT INTO push_queue (notification_seq, subscription_id, next_at, created_at)
		 VALUES (1, '` + devA + `', '2026-11-03T08:00:00Z', '2026-11-03T08:00:00Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if err := migrate(ctx, db, embeddedMigrations()); err != nil {
		t.Fatalf("migrate from 0030 with devices: %v", err)
	}
	rows, err := db.Query(`SELECT id, consent_version, consent_at, created_at FROM push_subscriptions ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var id, at, created string
		var version int
		if err := rows.Scan(&id, &version, &at, &created); err != nil {
			t.Fatal(err)
		}
		n++
		if version != 0 || at != created {
			t.Errorf("%s: consent (%d, %s), want (0, %s)", id, version, at, created)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("devices = %d, want 2", n)
	}
	if q := countRows(t, db, "push_queue"); q != 1 {
		t.Fatalf("push_queue = %d, want 1", q)
	}
	for _, q := range []string{
		`UPDATE push_subscriptions SET consent_version = -1`,
		`UPDATE push_subscriptions SET consent_at = 'yesterday'`,
		`UPDATE push_subscriptions SET consent_at = NULL`,
	} {
		if _, err := db.Exec(q); err == nil {
			t.Errorf("not refused: %s", q)
		}
	}
}

// Migration 0033 on a database at 0032 with an account: the account has
// no language, every code of i18n.Codes is accepted and anything else is
// refused on INSERT and UPDATE.
func TestMigration0033AccountLanguage(t *testing.T) {
	ctx := context.Background()
	const acc = "00000000-0000-4000-8000-000000000001"
	db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	if err := migrate(ctx, db, migrationsBefore(t, "0033")); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, 'A', '2026-01-01T00:00:00Z')`, acc); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, embeddedMigrations()); err != nil {
		t.Fatalf("migrate from 0032 with an account: %v", err)
	}
	var lang sql.NullString
	if err := db.QueryRow(`SELECT language FROM accounts WHERE id = ?`, acc).Scan(&lang); err != nil {
		t.Fatal(err)
	}
	if lang.Valid {
		t.Fatalf("language = %q, want NULL", lang.String)
	}
	for _, code := range i18n.Codes {
		if _, err := db.Exec(`UPDATE accounts SET language = ? WHERE id = ?`, code, acc); err != nil {
			t.Errorf("%s refused: %v", code, err)
		}
	}
	if _, err := db.Exec(`UPDATE accounts SET language = NULL WHERE id = ?`, acc); err != nil {
		t.Fatalf("NULL refused: %v", err)
	}
	for _, bad := range []string{"xx", "DE", "", "zh-hans", "de-DE", "de "} {
		if _, err := db.Exec(`UPDATE accounts SET language = ? WHERE id = ?`, bad, acc); err == nil {
			t.Errorf("UPDATE with %q not refused", bad)
		}
		if _, err := db.Exec(`INSERT INTO accounts (id, display_name, created_at, language) VALUES ('00000000-0000-4000-8000-000000000002', 'B', '2026-01-01T00:00:00Z', ?)`, bad); err == nil {
			t.Errorf("INSERT with %q not refused", bad)
		}
	}
}

// Migration 0038 runs on an empty database and on one at 0037, and its
// checks refuse rows the core never writes.
func TestMigration0038ModuleUpdateConsents(t *testing.T) {
	ctx := context.Background()
	empty := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	if err := migrate(ctx, empty, embeddedMigrations()); err != nil {
		t.Fatalf("empty database: %v", err)
	}
	db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	if err := migrate(ctx, db, migrationsBefore(t, "0038")); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, embeddedMigrations()); err != nil {
		t.Fatalf("migrate from 0037: %v", err)
	}
	sha := strings.Repeat("ab", 32)
	insert := `INSERT INTO module_update_consents (module_id, version, from_version, manifest_sha256, manifest, changes, account_id, job_id, created_at)
		VALUES (?, '2026.11.0', ?, ?, ?, 'permissions', 'acc', ?, '2026-11-11T09:00:00Z')`
	if _, err := db.Exec(insert, "imkerei", "2026.10.0", sha, []byte(`{"id":"imkerei"}`), ""); err != nil {
		t.Fatalf("valid row: %v", err)
	}
	if _, err := db.Exec(insert, "kasse", "", sha, []byte(`{"id":"kasse"}`), ""); err != nil {
		t.Fatalf("row without installed version: %v", err)
	}
	if _, err := db.Exec(`UPDATE module_update_consents SET job_id = ? WHERE module_id = 'imkerei'`, strings.Repeat("0f", 16)); err != nil {
		t.Fatalf("job ID: %v", err)
	}
	for name, args := range map[string][]any{
		"same module":      {"imkerei", "2026.10.0", sha, []byte("{}"), ""},
		"short hash":       {"verein", "2026.10.0", "abc", []byte("{}"), ""},
		"upper hash":       {"verein", "2026.10.0", strings.ToUpper(sha), []byte("{}"), ""},
		"no manifest":      {"verein", "2026.10.0", sha, []byte{}, ""},
		"bad job ID":       {"verein", "2026.10.0", sha, []byte("{}"), "job"},
		"bad from version": {"verein", "1.0", sha, []byte("{}"), ""},
	} {
		if _, err := db.Exec(insert, args...); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

// Migration 0041 on a core with sessions: they stay normal sessions with
// their times, and the new columns refuse what the service never writes.
func TestMigration0041DeviceSessions(t *testing.T) {
	ctx := context.Background()
	db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	if err := migrate(ctx, db, migrationsBefore(t, "0041")); err != nil {
		t.Fatal(err)
	}
	const acc = "00000000-0000-4000-8000-000000000001"
	for _, q := range []string{
		`INSERT INTO accounts (id, display_name, created_at) VALUES ('` + acc + `', 'Erika', '2026-10-01T08:00:00Z')`,
		`INSERT INTO sessions (id, token_hash, account_id, created_at, last_seen_at, expires_at, verified_at)
		 VALUES ('00000000-0000-4000-8000-000000000002', zeroblob(32), '` + acc + `', '2026-10-01T08:00:00Z', '2026-10-01T09:00:00Z', '2026-10-01T20:00:00Z', '2026-10-01T08:00:00Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrate(ctx, db, embeddedMigrations()); err != nil {
		t.Fatalf("migrate to 0041 with sessions: %v", err)
	}
	var remember int
	var device, seen, expires, verified, prevUntil, rotated string
	var prev []byte
	if err := db.QueryRow(`SELECT remember, device_name, prev_token_hash, prev_valid_until, rotated_at, last_seen_at, expires_at, verified_at FROM sessions`).
		Scan(&remember, &device, &prev, &prevUntil, &rotated, &seen, &expires, &verified); err != nil {
		t.Fatal(err)
	}
	if remember != 0 || device != "" || prev != nil || prevUntil != "" || rotated != "" ||
		seen != "2026-10-01T09:00:00Z" || expires != "2026-10-01T20:00:00Z" || verified != "2026-10-01T08:00:00Z" {
		t.Fatalf("session after 0041 = %d %q %x %q %q %s %s %s", remember, device, prev, prevUntil, rotated, seen, expires, verified)
	}
	for _, set := range []string{
		`remember = 2`,
		`device_name = '` + strings.Repeat("x", 65) + `'`,
		`prev_token_hash = x'0102'`,
	} {
		if _, err := db.Exec(`UPDATE sessions SET ` + set); err == nil {
			t.Errorf("CHECK did not refuse: %s", set)
		}
	}
	if _, err := db.Exec(`UPDATE sessions SET remember = 1, device_name = '` + strings.Repeat("ä", 64) + `', prev_token_hash = zeroblob(32)`); err != nil {
		t.Fatalf("valid device session refused: %v", err)
	}
}

// Migration 0042 on a core with accounts and roles: they stay regular
// accounts, the kind never changes, a guest has no member and gets no
// role, and links and relations refuse what the service never writes.
func TestMigration0042Guests(t *testing.T) {
	ctx := context.Background()
	db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	if err := migrate(ctx, db, migrationsBefore(t, "0042")); err != nil {
		t.Fatal(err)
	}
	const (
		acc    = "00000000-0000-4000-8000-000000000001"
		guest  = "00000000-0000-4000-8000-000000000002"
		member = "00000000-0000-4000-8000-000000000003"
		ts     = "2026-11-16T08:00:00Z"
	)
	for _, q := range []string{
		`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at) VALUES ('` + member + `', 'Erika', 'Muster', '2020-01-01', '` + ts + `', '` + ts + `')`,
		`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES ('` + acc + `', 'Erika', '` + ts + `', '` + member + `')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrate(ctx, db, embeddedMigrations()); err != nil {
		t.Fatalf("migrate to 0042 with accounts: %v", err)
	}
	var kind string
	var ended sql.NullString
	var enabled int
	if err := db.QueryRow(`SELECT kind, guest_ended_at, (SELECT guests_enabled FROM club) FROM accounts`).Scan(&kind, &ended, &enabled); err != nil {
		t.Fatal(err)
	}
	if kind != "regular" || ended.Valid || enabled != 0 {
		t.Fatalf("after 0042: kind %q, guest_ended_at %v, guests_enabled %d", kind, ended, enabled)
	}
	if _, err := db.Exec(`INSERT INTO accounts (id, display_name, created_at, kind) VALUES ('` + guest + `', 'Tom', '` + ts + `', 'guest')`); err != nil {
		t.Fatalf("guest refused: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES ('helfer', 'Helfer', 0, '` + ts + `', '` + ts + `')`); err != nil {
		t.Fatal(err)
	}
	for name, q := range map[string]string{
		"kind to guest":           `UPDATE accounts SET kind = 'guest' WHERE id = '` + acc + `'`,
		"kind to regular":         `UPDATE accounts SET kind = 'regular' WHERE id = '` + guest + `'`,
		"unknown kind":            `INSERT INTO accounts (id, display_name, created_at, kind) VALUES ('00000000-0000-4000-8000-000000000009', 'X', '` + ts + `', 'other')`,
		"guest with member":       `UPDATE accounts SET member_id = '` + member + `' WHERE id = '` + guest + `'`,
		"guest_ended_at regular":  `UPDATE accounts SET guest_ended_at = '` + ts + `' WHERE id = '` + acc + `'`,
		"guest_ended_at format":   `UPDATE accounts SET guest_ended_at = 'gestern' WHERE id = '` + guest + `'`,
		"role for guest":          `INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES ('` + guest + `', 'helfer', '` + ts + `')`,
		"admin for guest":         `INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES ('` + guest + `', 'admin', '` + ts + `')`,
		"long note":               `INSERT INTO helper_relations (id, host_member_id, helper_account_id, note, created_at) VALUES ('00000000-0000-4000-8000-000000000010', '` + member + `', '` + guest + `', '` + strings.Repeat("x", 65) + `', '` + ts + `')`,
		"short link hash":         `INSERT INTO guest_links (id, token_hash, host_member_id, created_at, expires_at) VALUES ('00000000-0000-4000-8000-000000000011', x'01', '` + member + `', '` + ts + `', '` + ts + `')`,
		"label on sign-in link":   `INSERT INTO guest_links (id, token_hash, host_member_id, account_id, label, created_at, expires_at) VALUES ('00000000-0000-4000-8000-000000000012', zeroblob(32), '` + member + `', '` + guest + `', 'Tom', '` + ts + `', '` + ts + `')`,
		"guests_enabled 2":        `UPDATE club SET guests_enabled = 2`,
		"relation without member": `INSERT INTO helper_relations (id, host_member_id, helper_account_id, created_at) VALUES ('00000000-0000-4000-8000-000000000013', '00000000-0000-4000-8000-000000000099', '` + guest + `', '` + ts + `')`,
	} {
		if _, err := db.Exec(q); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, err := db.Exec(`UPDATE accounts SET guest_ended_at = ? WHERE id = ?`, ts, guest); err != nil {
		t.Fatalf("guest_ended_at of a guest refused: %v", err)
	}
	for _, q := range []string{
		`INSERT INTO helper_relations (id, host_member_id, helper_account_id, note, created_at) VALUES ('00000000-0000-4000-8000-000000000020', '` + member + `', '` + guest + `', 'Schwager Tom', '` + ts + `')`,
		`INSERT INTO guest_links (id, token_hash, host_member_id, account_id, created_at, expires_at) VALUES ('00000000-0000-4000-8000-000000000021', zeroblob(32), '` + member + `', '` + guest + `', '` + ts + `', '` + ts + `')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("valid row refused: %v", err)
		}
	}
	if _, err := db.Exec(`INSERT INTO guest_links (id, token_hash, host_member_id, account_id, created_at, expires_at) VALUES ('00000000-0000-4000-8000-000000000022', randomblob(32), '` + member + `', '` + guest + `', '` + ts + `', '` + ts + `')`); err == nil {
		t.Error("second sign-in link of a guest accepted")
	}
	if _, err := db.Exec(`INSERT INTO helper_relations (id, host_member_id, helper_account_id, created_at) VALUES ('00000000-0000-4000-8000-000000000023', '` + member + `', '` + guest + `', '` + ts + `')`); err == nil {
		t.Error("second relation of the same pair accepted")
	}
}

// Migration 0045 on a core with members (release 2026.11.11): every
// optional field is off and empty, the rows are otherwise unchanged, and
// the hint on the member list is open.
func TestMigration0045MemberDetails(t *testing.T) {
	ctx := context.Background()
	db := newDB(t, filepath.Join(t.TempDir(), "core.db"))
	if err := migrate(ctx, db, migrationsBefore(t, "0045")); err != nil {
		t.Fatal(err)
	}
	const ts = "2026-11-16T08:00:00Z"
	for _, q := range []string{
		`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at) VALUES ('00000000-0000-4000-8000-000000000001', 'Erika', 'Muster', '2020-01-01', '` + ts + `', '` + ts + `')`,
		`INSERT INTO members (id, given_name, family_name, joined_on, left_on, created_at, updated_at) VALUES ('00000000-0000-4000-8000-000000000002', 'Max', 'Muster', '2019-01-01', '2025-06-30', '` + ts + `', '` + ts + `')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrate(ctx, db, embeddedMigrations()); err != nil {
		t.Fatalf("migrate to 0045 with members: %v", err)
	}
	var n, empty int
	if err := db.QueryRow(`SELECT count(*), sum(member_number IS NULL AND email IS NULL AND phone IS NULL AND street IS NULL AND postal_code IS NULL
		AND city IS NULL AND country IS NULL AND birth_date IS NULL AND updated_at = '`+ts+`') FROM members`).Scan(&n, &empty); err != nil {
		t.Fatal(err)
	}
	if n != 2 || empty != 2 {
		t.Fatalf("members after 0045: %d, %d untouched", n, empty)
	}
	var fields, wizard string
	if err := db.QueryRow(`SELECT fields, wizard FROM member_field_config`).Scan(&fields, &wizard); err != nil {
		t.Fatal(err)
	}
	if fields != "" || wizard != "open" {
		t.Fatalf("config after 0045: %q, %q", fields, wizard)
	}
}
