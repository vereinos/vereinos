// Package store keeps the fee data of the module in SQLite
// (modernc.org/sqlite, without cgo): settings, fee rates, reductions,
// reductions per member, payers, charges, payments, mandates with their
// IBAN sealed by package crypt, and the audit log. Members are
// pseudonyms of the core (docs/konzept-beitraege.md, section 4).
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
	"sync/atomic"
	"time"

	"github.com/vereinos/vereinos/modules/beitraege/internal/crypt"

	_ "modernc.org/sqlite" // registers the cgo-free "sqlite" driver
)

var (
	// ErrNotFound means there is no such row.
	ErrNotFound = errors.New("store: not found")
	// ErrInvalid means a value breaks a rule of the API.
	ErrInvalid = errors.New("store: invalid")
	// ErrConflict means a fee rate for the same fee type and start exists.
	ErrConflict = errors.New("store: conflict")
	// ErrInUse means a reduction is still used by a member.
	ErrInUse = errors.New("store: in use")
	// ErrOverlap means a member would have two reductions at the same time.
	ErrOverlap = errors.New("store: overlap")
	// ErrPayerChain means a payer would pay through another payer.
	ErrPayerChain = errors.New("store: payer chain")
	// ErrUnknownReduction means the reduction of a member does not exist.
	ErrUnknownReduction = errors.New("store: unknown reduction")
	// ErrPreviewChanged means a charge run would not create what its
	// preview showed.
	ErrPreviewChanged = errors.New("store: preview changed")
	// ErrPseudonymsUnresolved means too many members with charges are
	// unknown to the core (checkResolvable).
	ErrPseudonymsUnresolved = errors.New("store: pseudonyms unresolved")
	// ErrUnknownCharge means a charge named in a request does not exist.
	ErrUnknownCharge = errors.New("store: unknown charge")
	// ErrAlreadyCancelled means the charge has a cancellation.
	ErrAlreadyCancelled = errors.New("store: already cancelled")
	// ErrIsCancellation means the charge is itself a cancellation.
	ErrIsCancellation = errors.New("store: is a cancellation")
	// ErrNotLatest means only the highest revision not cancelled can be
	// corrected.
	ErrNotLatest = errors.New("store: not the latest revision")
	// ErrMemberHeld means the member was erased and is held for the
	// retention of their charges.
	ErrMemberHeld = errors.New("store: member held")
	// ErrInsufficient means there is less credit or less open than asked.
	ErrInsufficient = errors.New("store: insufficient")
	// ErrDifferentMembers means an offset between charges of two members.
	ErrDifferentMembers = errors.New("store: different members")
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
	// the file or in old WAL frames.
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
	NewID func() string
	// Now is the clock; nil is time.Now.
	Now func() time.Time
	// Location is the time zone of the club; "today" counts there (the
	// day of an offset, the latest paid_on). Nil takes DefaultZone.
	Location *time.Location
	// Keys come from the data key of the core (VOS_DATA_KEY_FILE); nil
	// when it is missing or invalid (KeyUnavailable).
	Keys *crypt.Keys
	// RestoredAtFile is the restore marker of the supervisor
	// (VOS_RESTORED_AT_FILE); "" when there is none (development).
	RestoredAtFile string
}

// Store is the database of the module.
type Store struct {
	db    *sql.DB
	newID func() string
	now   func() time.Time
	loc   *time.Location
	keys  *crypt.Keys
	// restoredAtFile is read at every request it guards (restore.go).
	restoredAtFile string
	// keyState is a KeyState; it only ever moves to KeyChanged after the
	// start.
	keyState atomic.Int32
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
	if err := ensureAuditTrigger(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}
	s := &Store{db: db, newID: opts.NewID, now: opts.Now, loc: loc, keys: opts.Keys, restoredAtFile: opts.RestoredAtFile}
	if s.newID == nil {
		s.newID = NewUUID
	}
	if s.now == nil {
		s.now = time.Now
	}
	if err := s.initKey(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := s.ensureLedger(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// today is the current day in the time zone of the club, as a date at
// midnight UTC like those parseDate returns.
func (s *Store) today() time.Time {
	y, m, d := s.now().In(s.loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Today is today in the time zone of the club, at midnight UTC.
func (s *Store) Today() time.Time { return s.today() }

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
			_, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, name) VALUES (?, ?)`, i+1, path.Base(names[i]))
			return err
		})
		if err != nil {
			return fmt.Errorf("store: migration %s: %w", names[i], err)
		}
	}
	return nil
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

// exists runs a query that selects one row or none.
func exists(ctx context.Context, tx querier, query string, args ...any) (bool, error) {
	var one int
	err := tx.QueryRowContext(ctx, query, args...).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("store: %w", err)
	}
	return true, nil
}

// affected turns an UPDATE or DELETE of no row into ErrNotFound.
func affected(res sql.Result, err error) error {
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// mustExist is ErrNotFound when the query selects no row.
func mustExist(ctx context.Context, tx querier, query string, args ...any) error {
	ok, err := exists(ctx, tx, query, args...)
	if err == nil && !ok {
		err = ErrNotFound
	}
	return err
}
