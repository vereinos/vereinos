package store_test

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/store"
)

// readOnlyDataEnv names the only writable directory of the container that
// scripts/readonlycheck starts.
const readOnlyDataEnv = "VOS_TEST_READONLY_DATA"

// TestReadOnlyRoot writes with statements whose journal SQLite moves to a
// temporary file, on a system where only the data directory is writable
// (vos-core with --read-only and no /tmp). Without a directory for that
// file they fail with "disk I/O error (6410)". It runs only through
// scripts/readonlycheck: a machine with a /tmp would hide the error.
func TestReadOnlyRoot(t *testing.T) {
	dir := os.Getenv(readOnlyDataEnv)
	if dir == "" {
		t.Skipf("%s is not set (scripts/readonlycheck sets it)", readOnlyDataEnv)
	}
	noOtherTempDir(t)
	ctx := context.Background()
	logger := slog.Default()
	slog.SetDefault(slog.New(slog.DiscardHandler)) // a line per migration otherwise
	t.Cleanup(func() { slog.SetDefault(logger) })

	open := func(t *testing.T, name string) *store.Store {
		t.Helper()
		s, err := store.Open(ctx, filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := s.Close(); err != nil {
				t.Error(err)
			}
		})
		return s
	}

	t.Run("large update", func(t *testing.T) {
		s := open(t, "update.db")
		// The trigger makes every UPDATE a statement that may abort halfway,
		// so SQLite keeps a journal for it.
		_, err := s.DB().ExecContext(ctx, `
			CREATE TABLE big (id INTEGER PRIMARY KEY, body TEXT NOT NULL) STRICT;
			CREATE TRIGGER big_guard BEFORE UPDATE ON big WHEN NEW.body = ''
			BEGIN SELECT RAISE(ABORT, 'empty'); END;
			WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 1000)
			INSERT INTO big SELECT i, hex(zeroblob(500)) FROM n;`)
		if err != nil {
			t.Fatal(err)
		}
		err = s.Tx(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx, `UPDATE big SET body = body || 'x'`)
			return err
		})
		if err != nil {
			t.Error(err)
		}
	})

	// Now and then one entry splits pages of several indexes at once, which
	// makes its journal large enough. The page
	// layout depends on the IDs only; with this seed five entries hit it.
	t.Run("audit entries", func(t *testing.T) {
		log, err := audit.New(open(t, "audit.db"), audit.Options{Key: make([]byte, audit.KeySize)})
		if err != nil {
			t.Fatal(err)
		}
		const entries = 3000
		rnd := rand.New(rand.NewPCG(1, 0))
		id := func() string { return fmt.Sprintf("%016x%016x", rnd.Uint64(), rnd.Uint64()) }
		failed := 0
		var first error
		for range entries {
			_, err := log.Append(ctx, audit.Entry{
				Actor:  audit.Actor{Type: audit.ActorUser, ID: id()},
				Action: "member.update",
				Target: audit.Target{Type: "member", ID: id()},
			})
			if err != nil {
				failed++
				if first == nil {
					first = err
				}
			}
		}
		if failed > 0 {
			t.Errorf("%d of %d entries failed, the first with: %v", failed, entries, first)
		}
	})

	left, err := filepath.Glob(filepath.Join(dir, "etilqs_*"))
	if err != nil || len(left) > 0 {
		t.Errorf("temporary files left in the data directory: %v %v", left, err)
	}
}

// noOtherTempDir fails when SQLite could put its temporary files anywhere
// but the data directory; the test would then be green without proving
// anything. The list is the one of unixTempFileDir in SQLite.
func noOtherTempDir(t *testing.T) {
	t.Helper()
	for _, name := range []string{"SQLITE_TMPDIR", "TMPDIR"} {
		if v, ok := os.LookupEnv(name); ok {
			t.Fatalf("%s is set to %q; run scripts/readonlycheck", name, v)
		}
	}
	for _, dir := range []string{"/var/tmp", "/usr/tmp", "/tmp", "."} {
		f, err := os.CreateTemp(dir, "readonly-")
		if err != nil {
			continue
		}
		_ = f.Close()
		_ = os.Remove(f.Name())
		t.Fatalf("%s is writable; run scripts/readonlycheck", dir)
	}
}
