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
