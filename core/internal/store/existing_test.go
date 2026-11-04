package store

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenExisting(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if _, err := OpenExisting(ctx, filepath.Join(dir, "missing.db")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "missing.db")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("OpenExisting created the file")
	}

	path := filepath.Join(dir, "core.db")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	// Pretend an older binary: drop the newest migration's row; OpenExisting must not apply it again.
	if _, err := s.DB().Exec(`DELETE FROM schema_migrations WHERE version = ?`, Latest()); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	s, err = OpenExisting(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if v, err := s.SchemaVersion(ctx); err != nil || v != Latest()-1 {
		t.Fatalf("schema %d %v, want %d without migration", v, err, Latest()-1)
	}
	if err := s.IntegrityCheck(ctx); err != nil {
		t.Fatalf("integrity: %v", err)
	}
	snap := filepath.Join(dir, "snap.db")
	if err := s.VacuumInto(ctx, snap); err != nil {
		t.Fatal(err)
	}
	if err := s.VacuumInto(ctx, snap); err == nil {
		t.Fatal("VACUUM INTO an existing file succeeded")
	}
	if _, err := s.DB().Exec(`INSERT INTO schema_migrations (version, name, checksum, applied_at) VALUES (?, 'future', 'x', 'now')`, Latest()+1); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	if _, err := OpenExisting(ctx, path); !errors.Is(err, ErrSchemaTooNew) {
		t.Fatalf("newer schema: %v", err)
	}
	c, err := OpenExisting(ctx, snap)
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if v, _ := c.SchemaVersion(ctx); v != Latest()-1 {
		t.Fatalf("snapshot schema %d", v)
	}
	_ = c.Close()
}

func TestIntegrityCheckDamaged(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "core.db")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	// A table that fills the last pages of the file, so damage there
	// leaves the schema readable.
	if _, err := s.DB().Exec(`CREATE TABLE filler (v TEXT) STRICT;
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 2000)
		INSERT INTO filler SELECT printf('%0100d', i) FROM n;
		PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := len(data) - 3*4096 + 100; i < len(data)-4096; i++ {
		data[i] = 0xa5
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := OpenExisting(ctx, path)
	if err != nil {
		t.Fatalf("schema damaged as well: %v", err)
	}
	defer d.Close()
	if err := d.IntegrityCheck(ctx); !errors.Is(err, ErrIntegrity) {
		t.Fatalf("IntegrityCheck: %v, want ErrIntegrity", err)
	}
}

// OpenReadOnly reads, also a database whose WAL holds the newest rows,
// but writes nothing and creates no file.
func TestOpenReadOnly(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if _, err := OpenReadOnly(ctx, filepath.Join(dir, "missing.db")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "missing.db")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("OpenReadOnly created the file")
	}
	path := filepath.Join(dir, "a b#c", "core.db")
	w, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if _, err := w.DB().Exec(`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at) VALUES ('m', 'A', 'B', '2020-01-01', 'x', 'x')`); err != nil {
		t.Fatal(err)
	}
	r, err := OpenReadOnly(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var n int
	if err := r.DB().QueryRow(`SELECT count(*) FROM members`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("members = %d, %v", n, err)
	}
	if _, err := r.DB().Exec(`DELETE FROM members`); err == nil {
		t.Fatal("a read-only store deleted rows")
	}
}
