package store

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/modules/imkerei/internal/store/storetest"
)

// open opens the database at path; a new one is a copy of the template.
func open(t *testing.T, path string) *Store {
	t.Helper()
	return openPlain(t, storetest.Migrated(t, path))
}

// openPlain is open without the template: a new database runs the
// migrations.
func openPlain(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(context.Background(), path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func userVersion(t *testing.T, s *Store) int {
	t.Helper()
	var v int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func schema(t *testing.T, s *Store) string {
	t.Helper()
	rows, err := s.db.Query(`SELECT type || ' ' || name || ' ' || coalesce(sql, '') FROM sqlite_schema ORDER BY name`)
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

// latest is the number of migrations, the user_version of a new database.
func latest(t *testing.T) int {
	t.Helper()
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	return len(names)
}

func TestMigrations(t *testing.T) {
	path := filepath.Join(t.TempDir(), "imkerei.db")
	s := openPlain(t, path)
	want := 24
	if n := latest(t); n != want {
		t.Fatalf("%d migrations, want %d", n, want)
	}
	if v := userVersion(t, s); v != want {
		t.Fatalf("user_version = %d, want %d", v, want)
	}
	before := schema(t, s)
	if !strings.Contains(before, "table hives") || !strings.Contains(before, "table apiaries") {
		t.Fatalf("schema:\n%s", before)
	}
	_ = s.Close()

	// A second start changes nothing.
	s = openPlain(t, path)
	if v := userVersion(t, s); v != want {
		t.Fatalf("user_version after second start = %d", v)
	}
	if after := schema(t, s); after != before {
		t.Fatalf("schema changed:\n%s\nwas\n%s", after, before)
	}

	// A newer database stops the start with a clear message.
	if _, err := s.db.Exec(`PRAGMA user_version = 99`); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	_, err := Open(context.Background(), path, Options{})
	if !errors.Is(err, ErrSchemaTooNew) || !strings.Contains(err.Error(), "version 99") {
		t.Fatalf("err = %v, want ErrSchemaTooNew naming version 99", err)
	}
}

func TestSettings(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "imkerei.db"))
	for _, p := range []struct{ pragma, want string }{
		{"journal_mode", "wal"},
		{"foreign_keys", "1"},
		{"busy_timeout", "5000"},
		{"secure_delete", "1"},
	} {
		var got string
		if err := s.db.QueryRow(`PRAGMA ` + p.pragma).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != p.want {
			t.Errorf("%s = %s, want %s", p.pragma, got, p.want)
		}
	}
}

func TestOwnerScope(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "imkerei.db"))
	a, err := s.CreateApiary(ctx, Owner("sub-a"), Apiary{Name: "Garten"})
	if err != nil {
		t.Fatal(err)
	}
	if !IsUUID(a.ID) || a.InspectionType != InspectionDataDriven {
		t.Fatalf("apiary = %+v", a)
	}
	b, err := s.CreateApiary(ctx, Owner("sub-b"), Apiary{Name: "Wald"})
	if err != nil {
		t.Fatal(err)
	}
	h, err := s.CreateHive(ctx, Owner("sub-a"), Hive{ApiaryID: a.ID, Name: "Volk 1"})
	if err != nil || h.Status != StatusActive {
		t.Fatalf("hive = %+v, %v", h, err)
	}
	// B cannot read, change or put hives into A's apiary, nor see A's hive.
	if _, err := s.Apiary(ctx, Owner("sub-b"), a.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("B reads A's apiary: %v", err)
	}
	if _, err := s.UpdateApiary(ctx, Owner("sub-b"), a.ID, func(*Apiary) error { return nil }); !errors.Is(err, ErrNotFound) {
		t.Errorf("B updates A's apiary: %v", err)
	}
	if _, err := s.DeleteApiary(ctx, Owner("sub-b"), a.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("B deletes A's apiary: %v", err)
	}
	if _, err := s.CreateHive(ctx, Owner("sub-b"), Hive{ApiaryID: a.ID, Name: "x"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("B creates a hive in A's apiary: %v", err)
	}
	if _, err := s.Hive(ctx, Owner("sub-b"), h.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("B reads A's hive: %v", err)
	}
	if err := s.DeleteHive(ctx, Owner("sub-b"), h.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("B deletes A's hive: %v", err)
	}
	if _, err := s.Hives(ctx, Owner("sub-b"), HiveFilter{ApiaryID: a.ID}); !errors.Is(err, ErrNotFound) {
		t.Errorf("B lists A's apiary: %v", err)
	}
	// A cannot move a hive into B's apiary.
	if _, err := s.UpdateHive(ctx, Owner("sub-a"), h.ID, func(h *Hive) error { h.ApiaryID = b.ID; return nil }); !errors.Is(err, ErrNotFound) {
		t.Errorf("A moves a hive to B: %v", err)
	}
	list, err := s.Hives(ctx, Owner("sub-b"), HiveFilter{})
	if err != nil || len(list) != 0 {
		t.Errorf("B's hives = %v, %v", list, err)
	}
	// Erase of A leaves B alone.
	if err := s.Erase(ctx, "sub-a"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Hive(ctx, Owner("sub-a"), h.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("hive after erase: %v", err)
	}
	if got, _ := s.Apiaries(ctx, Owner("sub-b")); len(got) != 1 {
		t.Errorf("B's apiaries after erasing A: %v", got)
	}
	if err := s.Erase(ctx, "sub-a"); err != nil {
		t.Fatalf("second erase: %v", err)
	}
}

func TestCascadeAndChange(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	s, err := Open(ctx, storetest.Migrated(t, filepath.Join(t.TempDir(), "imkerei.db")), Options{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a, _ := s.CreateApiary(ctx, Owner("o"), Apiary{Name: "Garten"})
	h, err := s.CreateHive(ctx, Owner("o"), Hive{ApiaryID: a.ID, Name: "Volk", Settings: HiveSettings{Inspection: &InspectionSettings{FrequencyDays: 7}}})
	if err != nil {
		t.Fatal(err)
	}
	if a, _ = s.Apiary(ctx, Owner("o"), a.ID); a.HiveCount != 1 {
		t.Fatalf("hiveCount = %d", a.HiveCount)
	}
	// An error of change stores nothing.
	boom := errors.New("boom")
	if _, err := s.UpdateHive(ctx, Owner("o"), h.ID, func(h *Hive) error { h.Name = "neu"; return boom }); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	now = now.Add(time.Minute)
	h2, err := s.UpdateHive(ctx, Owner("o"), h.ID, func(h *Hive) error { h.Status = StatusArchived; return nil })
	if err != nil || h2.Name != "Volk" || h2.Status != StatusArchived || !h2.UpdatedAt.Equal(now) || h2.Settings.Inspection.FrequencyDays != 7 {
		t.Fatalf("after update: %+v, %v", h2, err)
	}
	if _, err := s.UpdateHive(ctx, Owner("o"), h.ID, func(h *Hive) error { h.Status = "GONE"; return nil }); err == nil {
		t.Fatal("invalid status stored")
	}
	if _, err := s.DeleteApiary(ctx, Owner("o"), a.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRow(`SELECT count(*) FROM hives`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("hives after deleting the apiary: %d, %v", n, err)
	}
}
