package store

import (
	"context"
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"vereinos.org/vereinos/modules/imkerei/internal/store/storetest"
)

// TestMigration0010 runs migration 0010 on a database of stage 1d-i/1c-ii-e
// (version 9) with rows: every table stays as it was, user_version is the
// latest, and keeper_profiles is empty.
func TestMigration0010(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "imkerei.db")
	old := fstest.MapFS{}
	names, err := fs.Glob(migrationFiles, "migrations/000[1-9]_*.sql")
	if err != nil || len(names) != 9 {
		t.Fatalf("migrations 1 to 9: %v, %v", names, err)
	}
	for _, name := range names {
		body, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		old[name] = &fstest.MapFile{Data: body}
	}
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO apiaries VALUES ('00000000-0000-4000-8000-000000000001', 'sub-a', 'Garten', 'Chemnitz', 50.83, 12.92, 'data_driven', '2026-10-01T10:00:00.000Z', '2026-10-02T10:00:00.000Z')`,
		`INSERT INTO user_feed_types VALUES ('00000000-0000-4000-8000-000000000002', 'sub-a', 'Sirup', 'SYRUP', 1.3, 60, 0, '2026-10-01T10:00:00.000Z', '2026-10-01T10:00:00.000Z')`,
		`INSERT INTO medicine_record_holds VALUES ('sub-a', 'ACQUISITION', '00000000-0000-4000-8000-000000000044', '2025-09-01T10:00:00.000Z', 'PURCHASE', 'Apivar', 10, 'pcs', NULL, 'Apotheke', NULL, NULL, NULL, NULL, NULL, NULL, '2031-01-01T00:00:00.000Z', '2026-10-01T10:00:00.000Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	before := &Store{db: db}
	if v := userVersion(t, before); v != 9 {
		t.Fatalf("user_version of the old database = %d", v)
	}
	tables, err := before.Tables(ctx)
	if err != nil {
		t.Fatal(err)
	}
	was := map[string]string{}
	for _, table := range tables {
		was[table] = dump(t, before, table)
	}
	_ = db.Close()

	s := open(t, path)
	if v := userVersion(t, s); v != latest(t) {
		t.Fatalf("user_version after migration = %d", v)
	}
	for _, table := range tables {
		if got := dump(t, s, table); got != was[table] {
			t.Errorf("%s changed:\n%s\nwas\n%s", table, got, was[table])
		}
	}
	if got := dump(t, s, "keeper_profiles"); got != "" {
		t.Errorf("keeper_profiles after migration: %s", got)
	}
	if p, err := s.KeeperProfile(ctx, "sub-a"); err != nil || p != nil {
		t.Fatalf("keeper profile after migration: %+v, %v", p, err)
	}
}

// TestKeeperProfile: a profile per person, replaced as a whole; without
// any value the row is gone. Export has it, erase removes it.
func TestKeeperProfile(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	s, err := Open(ctx, storetest.Migrated(t, filepath.Join(t.TempDir(), "imkerei.db")), Options{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	count := func() int {
		var n int
		if err := s.db.QueryRow(`SELECT count(*) FROM keeper_profiles`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if p, err := s.KeeperProfile(ctx, "sub-a"); err != nil || p != nil {
		t.Fatalf("no profile: %+v, %v", p, err)
	}
	p, err := s.PutKeeperProfile(ctx, "sub-a", KeeperProfile{Name: ref("Anna Imkerin"), Address: ref("Weg 1\n09111 Chemnitz")})
	if err != nil || p == nil || !p.UpdatedAt.Equal(now) {
		t.Fatalf("put: %+v, %v", p, err)
	}
	if _, err := s.PutKeeperProfile(ctx, "sub-b", KeeperProfile{RegistrationNumber: ref("276-14")}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	// Replaced as a whole: the name goes.
	if _, err := s.PutKeeperProfile(ctx, "sub-a", KeeperProfile{Address: ref("Weg 2")}); err != nil {
		t.Fatal(err)
	}
	got, err := s.KeeperProfile(ctx, "sub-a")
	if err != nil || got == nil || got.Name != nil || *got.Address != "Weg 2" || got.RegistrationNumber != nil || !got.UpdatedAt.Equal(now) {
		t.Fatalf("after replace: %+v, %v", got, err)
	}
	ex, err := s.Export(ctx, "sub-a")
	if err != nil || ex.KeeperProfile == nil || *ex.KeeperProfile.Address != "Weg 2" {
		t.Fatalf("export: %+v, %v", ex.KeeperProfile, err)
	}
	// All values null deletes the row.
	if p, err := s.PutKeeperProfile(ctx, "sub-a", KeeperProfile{}); err != nil || p != nil {
		t.Fatalf("put empty: %+v, %v", p, err)
	}
	if n := count(); n != 1 {
		t.Fatalf("%d rows after clearing, want Bert's only", n)
	}
	if err := s.Erase(ctx, "sub-b"); err != nil {
		t.Fatal(err)
	}
	if n := count(); n != 0 {
		t.Fatalf("%d rows after erase", n)
	}
	if ex, err := s.Export(ctx, "sub-b"); err != nil || ex.KeeperProfile != nil {
		t.Fatalf("export after erase: %+v, %v", ex.KeeperProfile, err)
	}
}
