// Package store keeps the data of the module in SQLite
// (modernc.org/sqlite, without cgo): the club data (settings), the
// notices of the tax office (exemptions) and the audit log
// (docs/konzept-spenden.md, section 6).
package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"codeberg.org/oerm/vereinos/modules/spenden/internal/exemption"
	"codeberg.org/oerm/vereinos/sdk/vosdatakey"

	_ "modernc.org/sqlite" // registers the cgo-free "sqlite" driver
)

var (
	// ErrNotFound means there is no such row.
	ErrNotFound = errors.New("store: not found")
	// ErrInvalid means a value breaks a rule of the API.
	ErrInvalid = errors.New("store: invalid")
	// ErrSchemaTooNew means a newer version of the module migrated the
	// database.
	ErrSchemaTooNew = errors.New("store: database schema is newer than this program")
)

// invalid is ErrInvalid naming the field, for tests and nothing else: the
// API answers only the code.
func invalid(field string) error { return fmt.Errorf("%w: %s", ErrInvalid, field) }

// rowsAffected returns the rows of res.
func rowsAffected(res sql.Result, err error) (int, error) {
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// pragmas run on every new connection; fixed here, never built from input.
var pragmas = []string{
	"busy_timeout(5000)",
	"journal_mode(WAL)",
	"foreign_keys(1)",
	"synchronous(NORMAL)",
	// Erasure (/vos/erase, GDPR Art. 17) must not leave copies behind in
	// the file or in old WAL frames.
	"secure_delete(1)",
	"journal_size_limit(0)",
}

// maxOpenConns keeps memory low; WAL still lets a reader run beside the
// one writer.
const maxOpenConns = 2

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Options are for tests; zero values take the defaults.
type Options struct {
	NewID func() string
	// Now is the clock; nil is time.Now. "Today" is its day in
	// Europe/Berlin (exemption.Today).
	Now func() time.Time
	// Key is the data key of the core (VOS_DATA_KEY_FILE); nil when it is
	// missing or invalid (KeyUnavailable).
	Key *vosdatakey.Key
	// RestoredAtFile is the restore marker of the supervisor
	// (VOS_RESTORED_AT_FILE); "" when there is none (development).
	RestoredAtFile string
}

// Store is the database of the module.
type Store struct {
	db    *sql.DB
	newID func() string
	now   func() time.Time
	// restoredAtFile is read afresh for every answer that shows it.
	restoredAtFile string
	keyState       KeyState
	// key is nil unless keyState is KeyOK; addressKey seals the addresses
	// of external donors.
	key        *vosdatakey.Key
	addressKey *vosdatakey.Sub
	receiptKey *vosdatakey.Sub
}

// Open opens or creates the database at path, migrates it to the current
// version and sets the state of the data key. A database of a newer
// version fails with ErrSchemaTooNew and stays as it is.
func Open(ctx context.Context, path string, opts Options) (*Store, error) {
	db, err := openDB(ctx, path)
	if err != nil {
		return nil, err
	}
	if err := migrate(ctx, db, migrationFiles); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := ensureAuditTrigger(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	s := &Store{db: db, newID: opts.NewID, now: opts.Now, restoredAtFile: opts.RestoredAtFile}
	if s.newID == nil {
		s.newID = NewUUID
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.keyState, err = initKey(ctx, db, opts.Key); err != nil {
		_ = db.Close()
		return nil, err
	}
	if s.keyState == KeyOK {
		s.key = opts.Key
		s.addressKey = opts.Key.Derive(AddressKeyInfo)
		s.receiptKey = opts.Key.Derive(ReceiptKeyInfo)
	}
	return s, nil
}

// Today is the current day in Europe/Berlin, at midnight UTC.
func (s *Store) Today() time.Time { return exemption.Today(s.now()) }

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

// timeLayout has a fixed width, so that times sort as text.
const timeLayout = "2006-01-02T15:04:05.000000Z07:00"

func formatTime(t time.Time) string { return t.UTC().Format(timeLayout) }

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
// numbered from 0001 without gaps) that the table schema_migrations does
// not list yet, each in its own transaction together with its row.
// Migrations only go forward.
func migrate(ctx context.Context, db *sql.DB, fsys fs.FS) error {
	names, err := fs.Glob(fsys, "migrations/*.sql")
	if err != nil {
		return fmt.Errorf("store: migrations: %w", err)
	}
	sort.Strings(names)
	for i, name := range names {
		m := migrationName.FindStringSubmatch(path.Base(name))
		if m == nil || m[1] != fmt.Sprintf("%04d", i+1) {
			return fmt.Errorf("store: migration %s is out of sequence", name)
		}
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		name TEXT NOT NULL
	) STRICT`); err != nil {
		return fmt.Errorf("store: migration table: %w", err)
	}
	var version int
	if err := db.QueryRowContext(ctx, `SELECT coalesce(max(version), 0) FROM schema_migrations`).Scan(&version); err != nil {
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
		err = inTx(ctx, db, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, string(body)); err != nil {
				return err
			}
			if step := migrationSteps[i+1]; step != nil {
				if err := step(ctx, tx); err != nil {
					return err
				}
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, name) VALUES (?, ?)`, i+1, path.Base(names[i]))
			return err
		})
		if err != nil {
			return fmt.Errorf("store: migration %s: %w", names[i], err)
		}
	}
	return nil
}

// migrationSteps run after the SQL of their migration, in its
// transaction: what SQL alone cannot write.
var migrationSteps = map[int]func(context.Context, *sql.Tx) error{5: allowBankDeposit}

// allowBankDeposit adds BANK_DEPOSIT to the CHECK of donations.method.
// SQLite cannot change a CHECK, and copying donations breaks the foreign
// keys inside a transaction; widening an IN list keeps every row valid,
// so the definition is changed in sqlite_schema with a new schema_version
// (the procedure of https://sqlite.org/lang_altertable.html, section
// "Making Other Kinds Of Table Schema Changes").
func allowBankDeposit(ctx context.Context, tx *sql.Tx) error {
	const from, to = `method IN ('TRANSFER', 'DEBIT', 'CASH', 'OTHER')`, `method IN ('TRANSFER', 'DEBIT', 'CASH', 'OTHER', 'BANK_DEPOSIT')`
	var version int
	if err := tx.QueryRowContext(ctx, `PRAGMA schema_version`).Scan(&version); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `PRAGMA writable_schema = ON`); err != nil {
		return err
	}
	n, err := rowsAffected(tx.ExecContext(ctx, `UPDATE sqlite_schema SET sql = replace(sql, ?, ?)
		WHERE type = 'table' AND name = 'donations' AND instr(sql, ?) > 0`, from, to, from))
	if err == nil && n != 1 {
		err = errors.New("donations.method has another CHECK than expected")
	}
	if err == nil {
		_, err = tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA schema_version = %d`, version+1))
	}
	if _, offErr := tx.ExecContext(ctx, `PRAGMA writable_schema = OFF`); err == nil {
		err = offErr
	}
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

// querier is a *sql.DB or a *sql.Tx.
type querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// ensureSettings writes the row of the settings with all defaults unless
// it is there.
func ensureSettings(ctx context.Context, q querier) error {
	if _, err := q.ExecContext(ctx, `INSERT INTO settings (id) VALUES (1) ON CONFLICT (id) DO NOTHING`); err != nil {
		return fmt.Errorf("store: settings row: %w", err)
	}
	return nil
}
