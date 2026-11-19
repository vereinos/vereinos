package store

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func openTest(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "core.db")
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, path
}

func latestEmbedded(t *testing.T) int {
	t.Helper()
	migs, err := loadMigrations(embeddedMigrations())
	if err != nil {
		t.Fatalf("embedded migrations: %v", err)
	}
	if len(migs) == 0 {
		t.Fatal("no embedded migrations")
	}
	return migs[len(migs)-1].version
}

func countRows(t *testing.T, db *sql.DB, table string) int {
	t.Helper()
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

func TestOpenCreatesDirectoryAndFile(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	dir := filepath.Join(base, "data", "vereinos")
	path := filepath.Join(dir, "core.db")

	s, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer s.Close()

	v, err := s.SchemaVersion(ctx)
	if err != nil {
		t.Fatalf("SchemaVersion: %v", err)
	}
	if want := latestEmbedded(t); v != want {
		t.Fatalf("SchemaVersion = %d, want %d", v, want)
	}

	if runtime.GOOS == "windows" {
		return
	}
	modes := []struct {
		path string
		want os.FileMode
	}{
		{filepath.Join(base, "data"), 0o700},
		{dir, 0o700},
		{path, 0o600},
		{path + "-wal", 0o600},
		{path + "-shm", 0o600},
	}
	for _, m := range modes {
		fi, err := os.Stat(m.path)
		if err != nil {
			t.Errorf("stat %s: %v", m.path, err)
			continue
		}
		if got := fi.Mode().Perm(); got != m.want {
			t.Errorf("%s: mode %o, want %o", filepath.Base(m.path), got, m.want)
		}
	}
}

func TestOpenRejectsPath(t *testing.T) {
	for _, path := range []string{"", ":memory:", filepath.Join(t.TempDir(), "core.db?mode=ro")} {
		t.Run(path, func(t *testing.T) {
			if s, err := Open(context.Background(), path); err == nil {
				s.Close()
				t.Fatalf("Open(%q) succeeded, want error", path)
			}
		})
	}
}

func TestPragmasOnEveryConnection(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)

	// Hold two connections at once so they are distinct pool members.
	conns := make([]*sql.Conn, 2)
	for i := range conns {
		c, err := s.DB().Conn(ctx)
		if err != nil {
			t.Fatalf("Conn: %v", err)
		}
		defer c.Close()
		conns[i] = c
	}

	want := []struct{ pragma, value string }{
		{"journal_mode", "wal"},
		{"foreign_keys", "1"},
		{"busy_timeout", "5000"},
		{"secure_delete", "1"},
		{"synchronous", "1"}, // NORMAL
		{"journal_size_limit", "0"},
	}
	for i, c := range conns {
		for _, w := range want {
			var got string
			if err := c.QueryRowContext(ctx, "PRAGMA "+w.pragma).Scan(&got); err != nil {
				t.Fatalf("conn %d: PRAGMA %s: %v", i, w.pragma, err)
			}
			if got != w.value {
				t.Errorf("conn %d: PRAGMA %s = %q, want %q", i, w.pragma, got, w.value)
			}
		}
	}
}

func TestReopenAppliesNothing(t *testing.T) {
	ctx := context.Background()
	s, path := openTest(t)
	before := countRows(t, s.DB(), "schema_migrations")
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	s2, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer s2.Close()
	if after := countRows(t, s2.DB(), "schema_migrations"); after != before {
		t.Fatalf("schema_migrations rows: %d after reopen, want %d", after, before)
	}
}

func TestOpenRefusesForeignSchema(t *testing.T) {
	cases := []struct {
		name   string
		tamper string
		want   error
	}{
		{"too new", `INSERT INTO schema_migrations VALUES (999, 'future', 'x', '2030-01-01T00:00:00Z')`, ErrSchemaTooNew},
		{"changed", `UPDATE schema_migrations SET checksum = 'edited' WHERE version = 1`, ErrMigrationChanged},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			s, path := openTest(t)
			if _, err := s.DB().ExecContext(ctx, tc.tamper); err != nil {
				t.Fatalf("tamper: %v", err)
			}
			s.Close()

			s2, err := Open(ctx, path)
			if err == nil {
				s2.Close()
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("Open: got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestTx(t *testing.T) {
	errBoom := errors.New("boom")
	cases := []struct {
		name      string
		fail      error
		panicVal  any
		wantRows  int
		wantPanic bool
	}{
		{name: "commit", wantRows: 1},
		{name: "error rolls back", fail: errBoom},
		{name: "panic rolls back", panicVal: "kaputt", wantPanic: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			s, _ := openTest(t)
			if _, err := s.DB().ExecContext(ctx, `CREATE TABLE t (x INTEGER) STRICT`); err != nil {
				t.Fatal(err)
			}

			var err error
			recovered := func() (r any) {
				defer func() { r = recover() }()
				err = s.Tx(ctx, func(tx *sql.Tx) error {
					if _, err := tx.ExecContext(ctx, `INSERT INTO t VALUES (1)`); err != nil {
						return err
					}
					if tc.panicVal != nil {
						panic(tc.panicVal)
					}
					return tc.fail
				})
				return nil
			}()

			if tc.wantPanic && recovered != tc.panicVal {
				t.Fatalf("recovered %v, want re-panic with %v", recovered, tc.panicVal)
			}
			if !tc.wantPanic && recovered != nil {
				t.Fatalf("unexpected panic: %v", recovered)
			}
			if tc.fail != nil && !errors.Is(err, tc.fail) {
				t.Fatalf("Tx error = %v, want wrapped %v", err, tc.fail)
			}
			if tc.fail == nil && !tc.wantPanic && err != nil {
				t.Fatalf("Tx: %v", err)
			}
			if got := countRows(t, s.DB(), "t"); got != tc.wantRows {
				t.Fatalf("rows = %d, want %d", got, tc.wantRows)
			}
		})
	}
}

// TestDeletedDataLeavesNoTrace follows the reviewer's reproduction: a running
// process deletes a row, checkpoints, writes again (which resets the WAL) and
// checkpoints once more. Neither the database file nor the WAL may still hold
// the deleted bytes. Only PASSIVE checkpoints are used so that the test relies
// on secure_delete and journal_size_limit, not on an explicit TRUNCATE.
func TestDeletedDataLeavesNoTrace(t *testing.T) {
	ctx := context.Background()
	s, path := openTest(t)
	db := s.DB()
	marker := []byte("vos-erased-marker-Erika-Mustermann-1964-08-12")

	checkpoint := func(step string) {
		t.Helper()
		var busy, logFrames, done int
		if err := db.QueryRowContext(ctx, "PRAGMA wal_checkpoint(PASSIVE)").Scan(&busy, &logFrames, &done); err != nil {
			t.Fatalf("%s: checkpoint: %v", step, err)
		}
		if busy != 0 || logFrames != done {
			t.Fatalf("%s: checkpoint incomplete: busy=%d log=%d checkpointed=%d", step, busy, logFrames, done)
		}
	}
	exec := func(step, query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}

	exec("create", `CREATE TABLE person (id INTEGER PRIMARY KEY, name TEXT NOT NULL) STRICT`)
	exec("insert", `INSERT INTO person (name) VALUES (?)`, string(marker))
	checkpoint("after insert") // marker now in the database file, too
	if b, err := os.ReadFile(path); err != nil || !bytes.Contains(b, marker) {
		t.Fatalf("precondition: marker not in database file after checkpoint (err %v)", err)
	}

	exec("delete", `DELETE FROM person`)
	checkpoint("after delete")
	exec("next write", `CREATE TABLE unrelated (x INTEGER) STRICT`) // resets the WAL
	checkpoint("after next write")

	for _, f := range []string{path, path + "-wal"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", filepath.Base(f), err)
		}
		if bytes.Contains(b, marker) {
			t.Errorf("%s still contains deleted data (%d bytes)", filepath.Base(f), len(b))
		}
	}
}

// TestReadTxDoesNotWaitForWriter reads while another transaction holds
// the write lock: the read neither waits for it nor sees its rows.
func TestReadTxDoesNotWaitForWriter(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	if _, err := s.DB().ExecContext(ctx, `CREATE TABLE t (x INTEGER) STRICT`); err != nil {
		t.Fatal(err)
	}
	inside, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- s.Tx(ctx, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, `INSERT INTO t VALUES (1)`); err != nil {
				return err
			}
			close(inside)
			<-release
			return nil
		})
	}()
	<-inside
	rctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	var n int
	err := s.ReadTx(rctx, func(tx *sql.Tx) error {
		return tx.QueryRowContext(rctx, `SELECT COUNT(*) FROM t`).Scan(&n)
	})
	close(release)
	if err != nil {
		t.Fatalf("ReadTx: %v", err)
	}
	if n != 0 {
		t.Fatalf("read %d rows of an open write transaction, want 0", n)
	}
	if err := <-done; err != nil {
		t.Fatalf("Tx: %v", err)
	}
	errBoom := errors.New("boom")
	if err := s.ReadTx(ctx, func(*sql.Tx) error { return errBoom }); !errors.Is(err, errBoom) {
		t.Fatalf("ReadTx error = %v, want wrapped %v", err, errBoom)
	}
}
