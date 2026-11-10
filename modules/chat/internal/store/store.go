// Package store is the SQLite database of the chat module, one file in
// the module's volume.
//
// Open applies the migrations embedded from migrations/NNNN_name.sql, one
// transaction each, forward only, after the rules of the core's store:
// every table is STRICT, times are TEXT in UTC (RFC 3339 with fixed
// milliseconds, so they compare as text), and an applied migration is
// never edited (Open fails with ErrMigrationChanged). 0002 adds files,
// 0003 muting and the time of the last notification, 0004 the search
// index (search.go), 0005 the binding of a group to a role (roles.go).
//
// Writes go through a single connection, so writers queue in Go instead
// of meeting SQLITE_BUSY; reads use a small pool of their own (WAL).
// secure_delete and journal_size_limit(0) plus a TRUNCATE checkpoint after
// erasing make deleted content vanish from database file and WAL.
package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite" // registers the cgo-free "sqlite" driver
)

var (
	// ErrSchemaTooNew means the database was migrated by a newer binary.
	ErrSchemaTooNew = errors.New("store: database schema is newer than this binary")
	// ErrMigrationChanged means an applied migration was edited afterwards.
	ErrMigrationChanged = errors.New("store: applied migration has changed")
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// FileName is the database file in the data directory.
const FileName = "chat.db"

const readConns = 4

// pragmas run on every new connection; fixed here, never built from input.
var pragmas = []string{
	"busy_timeout(5000)",
	"journal_mode(WAL)",
	"foreign_keys(1)",
	"synchronous(NORMAL)",
	"secure_delete(1)",
	"journal_size_limit(0)",
	"temp_store(MEMORY)",
}

// timeLayout is RFC 3339 in UTC with a fixed number of digits.
const timeLayout = "2006-01-02T15:04:05.000Z07:00"

// FormatTime formats t for the database.
func FormatTime(t time.Time) string { return t.UTC().Format(timeLayout) }

// ParseTime parses a time from the database.
func ParseTime(s string) (time.Time, error) { return time.Parse(time.RFC3339, s) }

// Store is the database.
type Store struct {
	w *sql.DB // one connection, all writes
	r *sql.DB // readers

	// checkpointErr, if set, makes Checkpoint fail (tests only).
	checkpointErr error
}

// Open opens or creates the database at path (directory 0700, file 0600)
// and applies the migrations.
func Open(ctx context.Context, path string) (*Store, error) {
	return open(ctx, path, embeddedMigrations())
}

func open(ctx context.Context, path string, migrations fs.FS) (*Store, error) {
	if path == "" || strings.ContainsRune(path, '?') {
		return nil, fmt.Errorf("store: invalid path %q", path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("store: path: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
		return nil, fmt.Errorf("store: create directory: %w", err)
	}
	f, err := os.OpenFile(abs, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("store: create file: %w", err)
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("store: create file: %w", err)
	}
	w, err := sql.Open("sqlite", dsn(abs, false))
	if err != nil {
		return nil, fmt.Errorf("store: open: %w", err)
	}
	w.SetMaxOpenConns(1)
	w.SetMaxIdleConns(1)
	w.SetConnMaxIdleTime(0)
	if err := w.PingContext(ctx); err != nil {
		_ = w.Close()
		return nil, fmt.Errorf("store: open: %w", err)
	}
	if err := migrate(ctx, w, migrations); err != nil {
		_ = w.Close()
		return nil, err
	}
	r, err := sql.Open("sqlite", dsn(abs, true))
	if err != nil {
		_ = w.Close()
		return nil, fmt.Errorf("store: open readers: %w", err)
	}
	r.SetMaxOpenConns(readConns)
	r.SetMaxIdleConns(readConns)
	return &Store{w: w, r: r}, nil
}

// dsn builds the modernc DSN. Without a "file:" prefix the driver passes
// the path to SQLite verbatim.
func dsn(abs string, readOnly bool) string {
	q := url.Values{}
	for _, p := range pragmas {
		q.Add("_pragma", p)
	}
	if readOnly {
		// Read transactions only take a snapshot.
		q.Add("_pragma", "query_only(1)")
		q.Set("_txlock", "deferred")
	} else {
		q.Set("_txlock", "immediate")
	}
	return abs + "?" + q.Encode()
}

// Close closes both pools.
func (s *Store) Close() error {
	return errors.Join(s.r.Close(), s.w.Close())
}

// Ping checks that the database answers.
func (s *Store) Ping(ctx context.Context) error {
	var one int
	if err := s.r.QueryRowContext(ctx, `SELECT 1`).Scan(&one); err != nil {
		return fmt.Errorf("store: ping: %w", err)
	}
	return nil
}

// Checkpoint copies the WAL into the database file and truncates it to
// zero bytes, so deleted content leaves no copy there.
func (s *Store) Checkpoint(ctx context.Context) error {
	if s.checkpointErr != nil {
		return s.checkpointErr
	}
	for attempt := 0; ; attempt++ {
		var busy, logFrames, done int
		if err := s.w.QueryRowContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&busy, &logFrames, &done); err != nil {
			return fmt.Errorf("store: checkpoint: %w", err)
		}
		if busy == 0 {
			return nil
		}
		if attempt == 4 {
			return errors.New("store: checkpoint: readers kept the WAL busy")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// tx runs fn in a write transaction (BEGIN IMMEDIATE on the one write
// connection). It commits when fn returns nil and rolls back otherwise.
func (s *Store) tx(ctx context.Context, fn func(*sql.Tx) error) error {
	return inTx(ctx, s.w, fn)
}

func inTx(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin: %w", err)
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
	}()
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit: %w", err)
	}
	return nil
}

// HashToken returns the hex SHA-256 under which a secret value (cookie,
// state) is stored.
func HashToken(v string) string {
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:])
}

// --- migrations, after core/internal/store/migrate.go ---

const createSchemaMigrations = `CREATE TABLE IF NOT EXISTS schema_migrations (
	version    INTEGER PRIMARY KEY,
	name       TEXT NOT NULL,
	checksum   TEXT NOT NULL,
	applied_at TEXT NOT NULL
) STRICT`

var migrationName = regexp.MustCompile(`^([0-9]{4})_([a-z0-9_]+)\.sql$`)

type migration struct {
	version  int
	name     string
	sql      string
	checksum string
}

func migrate(ctx context.Context, db *sql.DB, fsys fs.FS) error {
	migs, err := loadMigrations(fsys)
	if err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, createSchemaMigrations); err != nil {
		return fmt.Errorf("store: create schema_migrations: %w", err)
	}
	if err := checkApplied(ctx, db, migs); err != nil {
		return err
	}
	for _, m := range migs {
		applied := false
		err := inTx(ctx, db, func(tx *sql.Tx) error {
			var sum string
			err := tx.QueryRowContext(ctx, `SELECT checksum FROM schema_migrations WHERE version = ?`, m.version).Scan(&sum)
			switch {
			case err == nil:
				if sum != m.checksum {
					return fmt.Errorf("%w: %04d_%s", ErrMigrationChanged, m.version, m.name)
				}
				return nil
			case !errors.Is(err, sql.ErrNoRows):
				return err
			}
			if _, err := tx.ExecContext(ctx, m.sql); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO schema_migrations (version, name, checksum, applied_at) VALUES (?, ?, ?, ?)`,
				m.version, m.name, m.checksum, FormatTime(time.Now())); err != nil {
				return err
			}
			applied = true
			return nil
		})
		if err != nil {
			return fmt.Errorf("store: migration %04d_%s: %w", m.version, m.name, err)
		}
		if applied {
			slog.InfoContext(ctx, "store migration applied", "version", m.version, "name", m.name)
		}
	}
	return nil
}

func loadMigrations(fsys fs.FS) ([]migration, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("store: read migrations: %w", err)
	}
	var migs []migration
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		parts := migrationName.FindStringSubmatch(e.Name())
		if parts == nil {
			return nil, fmt.Errorf("store: migration file %q does not match NNNN_name.sql", e.Name())
		}
		version, _ := strconv.Atoi(parts[1])
		content, err := fs.ReadFile(fsys, e.Name())
		if err != nil {
			return nil, fmt.Errorf("store: read migration %s: %w", e.Name(), err)
		}
		sum := sha256.Sum256(content)
		migs = append(migs, migration{version: version, name: parts[2], sql: string(content), checksum: hex.EncodeToString(sum[:])})
	}
	slices.SortFunc(migs, func(a, b migration) int { return a.version - b.version })
	for i, m := range migs {
		if m.version != i+1 {
			return nil, fmt.Errorf("store: migration versions must run from 0001 without gaps or duplicates, found %04d at position %d", m.version, i+1)
		}
	}
	return migs, nil
}

func checkApplied(ctx context.Context, db *sql.DB, migs []migration) error {
	rows, err := db.QueryContext(ctx, `SELECT version, checksum FROM schema_migrations ORDER BY version`)
	if err != nil {
		return fmt.Errorf("store: read schema_migrations: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var version int
		var sum string
		if err := rows.Scan(&version, &sum); err != nil {
			return fmt.Errorf("store: read schema_migrations: %w", err)
		}
		if version < 1 {
			return fmt.Errorf("store: schema_migrations holds invalid version %d", version)
		}
		if version > len(migs) {
			return fmt.Errorf("%w: database has version %d, binary knows up to %d", ErrSchemaTooNew, version, len(migs))
		}
		if m := migs[version-1]; m.checksum != sum {
			return fmt.Errorf("%w: %04d_%s", ErrMigrationChanged, m.version, m.name)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: read schema_migrations: %w", err)
	}
	return nil
}

func embeddedMigrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		panic(err) // fixed path into an embed.FS
	}
	return sub
}
