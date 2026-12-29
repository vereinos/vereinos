package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite" // registers the cgo-free "sqlite" driver
)

// maxOpenConns allows parallel readers under WAL; SQLite still serialises writers.
const maxOpenConns = 4

// pragmas run on every new pool connection. They are fixed here and never
// built from input.
var pragmas = []string{
	"busy_timeout(5000)",
	"journal_mode(WAL)",
	"foreign_keys(1)",
	"synchronous(NORMAL)",
	// Erasure (GDPR Art. 17) must not leave copies behind. secure_delete
	// zeroes deleted content in the database file. The WAL is reused after
	// a checkpoint and by default keeps its old frames, which still hold
	// the deleted rows; journal_size_limit(0) truncates it whenever it is
	// reset, so those frames vanish with the next write after a checkpoint.
	"secure_delete(1)",
	"journal_size_limit(0)",
}

// Store is the core's SQLite database.
type Store struct {
	db *sql.DB
}

// Open opens (or creates) the database file at path and applies all
// embedded migrations. The parent directory is created with mode 0700 and
// a new file with mode 0600; SQLite gives -wal and -shm the same mode.
func Open(ctx context.Context, path string) (*Store, error) {
	db, err := openDB(ctx, path)
	if err != nil {
		return nil, err
	}
	if err := migrate(ctx, db, embeddedMigrations()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

// OpenMigrations is Open with the migrations of fsys instead of the
// embedded ones. Tests of other packages build a database in the state of
// an older release with it (a prefix of Migrations) and migrate it on
// (Migrations, perhaps with test migrations after it); vos-core uses Open.
func OpenMigrations(ctx context.Context, path string, fsys fs.FS) (*Store, error) {
	db, err := openDB(ctx, path)
	if err != nil {
		return nil, err
	}
	if err := migrate(ctx, db, fsys); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

// Migrations are the embedded migrations, NNNN_name.sql.
func Migrations() fs.FS { return embeddedMigrations() }

// Close closes all pool connections.
func (s *Store) Close() error { return s.db.Close() }

// DB returns the underlying pool.
func (s *Store) DB() *sql.DB { return s.db }

// Tx runs fn in a write transaction (BEGIN IMMEDIATE). It commits when fn
// returns nil, rolls back and wraps the error otherwise, and rolls back and
// re-panics when fn panics.
func (s *Store) Tx(ctx context.Context, fn func(*sql.Tx) error) error {
	return inTx(ctx, s.db, fn)
}

// ReadTx runs fn in a read transaction (BEGIN DEFERRED): fn sees one
// snapshot of the database without taking the write lock, so it never
// waits for or holds up a writer. It always rolls back; fn must not write.
func (s *Store) ReadTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return fmt.Errorf("store: begin read transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return fmt.Errorf("store: read transaction: %w", err)
	}
	return nil
}

// SchemaVersion returns the highest applied migration version.
func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	return schemaVersion(ctx, s.db)
}

func openDB(ctx context.Context, path string) (*sql.DB, error) {
	dsn, err := prepareFile(path)
	if err != nil {
		return nil, err
	}
	if err := setTempDir(path); err != nil {
		return nil, fmt.Errorf("store: open %s: %w", path, err)
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("store: open %s: %w", path, err)
	}
	db.SetMaxOpenConns(maxOpenConns)
	db.SetMaxIdleConns(maxOpenConns)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("store: open %s: %w", path, err)
	}
	return db, nil
}

// prepareFile creates directory and file with restrictive modes and returns
// the driver DSN.
func prepareFile(path string) (string, error) {
	if path == "" || path == ":memory:" {
		return "", fmt.Errorf("store: need a file path, got %q", path)
	}
	// The driver splits the DSN at the first '?'.
	if strings.ContainsRune(path, '?') {
		return "", fmt.Errorf("store: path %q must not contain '?'", path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("store: path %q: %w", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
		return "", fmt.Errorf("store: create directory: %w", err)
	}
	f, err := os.OpenFile(abs, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return "", fmt.Errorf("store: create file: %w", err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("store: create file: %w", err)
	}
	return dsn(abs), nil
}

// dsn builds the modernc DSN. Without a "file:" prefix the driver passes
// the path to SQLite verbatim, so no URI escaping of the path is needed.
func dsn(abs string) string {
	q := url.Values{}
	for _, p := range pragmas {
		q.Add("_pragma", p)
	}
	q.Set("_txlock", "immediate")
	return abs + "?" + q.Encode()
}

func inTx(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin transaction: %w", err)
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
	}()
	if err := fn(tx); err != nil {
		if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
			return fmt.Errorf("store: transaction: %w (rollback: %v)", err, rbErr)
		}
		return fmt.Errorf("store: transaction: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit: %w", err)
	}
	return nil
}

func embeddedMigrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		panic(err) // fixed path into an embed.FS; cannot fail at runtime
	}
	return sub
}
