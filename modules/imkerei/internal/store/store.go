// Package store keeps apiaries and hives of the module in SQLite
// (modernc.org/sqlite, without cgo). Every query is scoped to the owner, the
// pairwise subject of the sign-in.
package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"database/sql/driver"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite" // registers the cgo-free "sqlite" driver
)

var (
	// ErrNotFound means there is no such row for this owner.
	ErrNotFound = errors.New("store: not found")
	// ErrSchemaTooNew means a newer version of the module migrated the
	// database.
	ErrSchemaTooNew = errors.New("store: database schema is newer than this program")
)

// pragmas run on every new connection; fixed here, never built from input.
var pragmas = []string{
	"busy_timeout(5000)",
	"journal_mode(WAL)",
	"foreign_keys(1)",
	"synchronous(NORMAL)",
	// Erasure (/vos/erase, GDPR Art. 17) must not leave copies behind in
	// the file or in old WAL frames (as in the core, core/internal/store).
	"secure_delete(1)",
	"journal_size_limit(0)",
}

// maxOpenConns keeps memory low; WAL still lets a reader run beside the
// one writer.
const maxOpenConns = 2

//go:embed migrations/*.sql
var migrationFiles embed.FS

// DefaultZone is the time zone of the club when Options.Location is nil
// (as calendar.DefaultZone in the core).
const DefaultZone = "Europe/Berlin"

// Options are for tests; zero values take the defaults.
type Options struct {
	Now   func() time.Time
	NewID func() string
	// Location is the time zone of the club; days (today, overdue, the
	// round), the calendar year of the medicine record and the end of its
	// hold count there. Nil takes DefaultZone.
	Location *time.Location
}

// Store is the database of the module.
type Store struct {
	db    *sql.DB
	now   func() time.Time
	newID func() string
	loc   *time.Location
}

// Open opens or creates the database at path and migrates it to the
// current version. A database of a newer version fails with
// ErrSchemaTooNew and stays as it is.
func Open(ctx context.Context, path string, opts Options) (*Store, error) {
	loc := opts.Location
	if loc == nil {
		var err error
		if loc, err = time.LoadLocation(DefaultZone); err != nil {
			return nil, fmt.Errorf("store: time zone %s: %w", DefaultZone, err)
		}
	}
	db, err := openDB(ctx, path)
	if err != nil {
		return nil, err
	}
	if err := migrate(ctx, db, migrationFiles); err != nil {
		_ = db.Close()
		return nil, err
	}
	s := &Store{db: db, now: opts.Now, newID: opts.NewID, loc: loc}
	if s.now == nil {
		s.now = time.Now
	}
	if s.newID == nil {
		s.newID = NewUUID
	}
	return s, nil
}

// Location is the time zone of the club, where days and calendar years
// begin.
func (s *Store) Location() *time.Location { return s.loc }

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// Ping checks that the database answers.
func (s *Store) Ping(ctx context.Context) error {
	var one int
	if err := s.db.QueryRowContext(ctx, `SELECT 1`).Scan(&one); err != nil {
		return fmt.Errorf("store: ping: %w", err)
	}
	return nil
}

// Tables returns the names of the tables of the module.
func (s *Store) Tables(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT name FROM sqlite_schema WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("store: tables: %w", err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, fmt.Errorf("store: tables: %w", err)
		}
		names = append(names, n)
	}
	return names, rows.Err()
}

func openDB(ctx context.Context, path string) (*sql.DB, error) {
	if path == "" || strings.ContainsRune(path, '?') {
		return nil, fmt.Errorf("store: invalid path %q", path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("store: path: %w", err)
	}
	f, err := os.OpenFile(abs, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("store: create file: %w", err)
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("store: create file: %w", err)
	}
	q := url.Values{}
	for _, p := range pragmas {
		q.Add("_pragma", p)
	}
	q.Set("_txlock", "immediate")
	db, err := sql.Open("sqlite", abs+"?"+q.Encode())
	if err != nil {
		return nil, fmt.Errorf("store: open: %w", err)
	}
	db.SetMaxOpenConns(maxOpenConns)
	db.SetMaxIdleConns(maxOpenConns)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("store: open: %w", err)
	}
	return db, nil
}

var migrationName = regexp.MustCompile(`^([0-9]{4})_[a-z0-9_]+\.sql$`)

// migrate applies the migrations of fsys (migrations/NNNN_name.sql,
// numbered from 0001 without gaps) that the database does not have yet.
// PRAGMA user_version counts the applied ones; migrations only go forward.
func migrate(ctx context.Context, db *sql.DB, fsys fs.FS) error {
	names, err := fs.Glob(fsys, "migrations/*.sql")
	if err != nil {
		return fmt.Errorf("store: migrations: %w", err)
	}
	sort.Strings(names)
	for i, name := range names {
		m := migrationName.FindStringSubmatch(filepath.Base(name))
		if m == nil || m[1] != fmt.Sprintf("%04d", i+1) {
			return fmt.Errorf("store: migration %s is out of sequence", name)
		}
	}
	var version int
	if err := db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return fmt.Errorf("store: read schema version: %w", err)
	}
	if version > len(names) {
		return fmt.Errorf("%w: the database has version %d, this program knows up to %d; start a newer version of the module or restore a backup", ErrSchemaTooNew, version, len(names))
	}
	for i := version; i < len(names); i++ {
		body, err := fs.ReadFile(fsys, names[i])
		if err != nil {
			return fmt.Errorf("store: migration %s: %w", names[i], err)
		}
		if err := migrateOne(ctx, db, string(body), i+1); err != nil {
			return fmt.Errorf("store: migration %s: %w", names[i], err)
		}
	}
	return nil
}

// migrateOne runs migration body and sets user_version to version, on one
// connection with foreign keys off: SQLite cannot change a CHECK, so a
// migration may rebuild a table (sqlite.org/lang_altertable.html, section
// 7), and with foreign keys on, its DROP TABLE would cascade to the rows
// that refer to it. PRAGMA foreign_keys is a no-op inside a transaction,
// hence before BEGIN; foreign_key_check before COMMIT keeps references
// whole. The connection gets foreign keys back in any case; if that fails,
// it is not put back into the pool.
func migrateOne(ctx context.Context, db *sql.DB, body string, version int) (err error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("store: connection: %w", err)
	}
	defer func() {
		// A fresh context: the foreign keys must come back even if ctx
		// is done.
		on := context.WithoutCancel(ctx)
		var fk int
		_, onErr := conn.ExecContext(on, `PRAGMA foreign_keys = ON`)
		if onErr == nil {
			onErr = conn.QueryRowContext(on, `PRAGMA foreign_keys`).Scan(&fk)
		}
		if onErr == nil && fk != 1 {
			onErr = errors.New("still off")
		}
		if onErr != nil {
			// driver.ErrBadConn makes database/sql close the connection
			// instead of reusing it.
			_ = conn.Raw(func(any) error { return driver.ErrBadConn })
			err = errors.Join(err, fmt.Errorf("store: foreign keys back on: %w", onErr))
		}
		_ = conn.Close()
	}()
	if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
		return fmt.Errorf("store: foreign keys off: %w", err)
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin: %w", err)
	}
	if err := migrateTx(ctx, tx, body, version); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit: %w", err)
	}
	return nil
}

func migrateTx(ctx context.Context, tx *sql.Tx, body string, version int) error {
	if _, err := tx.ExecContext(ctx, body); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return fmt.Errorf("store: foreign key check: %w", err)
	}
	var broken []string
	for rows.Next() {
		var table, parent string
		var rowid sql.NullInt64
		var fkid int
		if err := rows.Scan(&table, &rowid, &parent, &fkid); err != nil {
			rows.Close()
			return fmt.Errorf("store: foreign key check: %w", err)
		}
		// Table names only; rows may hold personal data.
		broken = append(broken, table+" -> "+parent)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return fmt.Errorf("store: foreign key check: %w", err)
	}
	if len(broken) > 0 {
		slices.Sort(broken)
		return fmt.Errorf("store: %d broken foreign keys: %s", len(broken), strings.Join(slices.Compact(broken), ", "))
	}
	// PRAGMA takes no parameters; version is a number of our own.
	_, err = tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, version))
	return err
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

// NewUUID returns a random UUID (version 4, RFC 9562).
func NewUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // crypto/rand.Read never fails
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// IsUUID reports whether s is a UUID in the lower-case form NewUUID makes.
func IsUUID(s string) bool { return uuidPattern.MatchString(s) }

// timeFormat is the form of Date.prototype.toISOString, as Stockkarte
// sends dates.
const timeFormat = "2006-01-02T15:04:05.000Z"

// FormatTime formats t like Date.prototype.toISOString.
func FormatTime(t time.Time) string { return t.UTC().Format(timeFormat) }

func parseTime(s string) (time.Time, error) {
	t, err := time.Parse(timeFormat, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("store: stored time %q: %w", s, err)
	}
	return t, nil
}
