// Package inbox is the inbox of the members with proof of delivery
// (docs/postfach.md): modules put PDFs into it that the club must be able
// to prove it delivered (POST /api/v1/module/inbox/documents,
// NewModuleHandler), and so does the board in the web UI under
// BoardSource (POST /api/v1/inbox/admin/documents). Each member gets the
// document digitally, if the member has an account that is not locked and
// agreed to digital delivery, or else on the print list of the board. A hint goes out
// through the notifications (the outbox, RunOutbox), and the first complete
// download by the member's own account counts as opened. A digital
// delivery that stays unopened for print_after_days days goes on the
// print list as well.
//
// Every step is an event of a chain of HMACs (chain.go, `vos-core inbox
// verify`); documents and events cannot be changed, and nothing goes
// before retain_until, even if the member is erased. The PDFs lie in a
// directory of their own, once per content. Logs carry counts and module
// IDs only, never titles, names or member IDs.
package inbox

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/notify"
	"github.com/vereinos/vereinos/core/internal/store"
)

// Limits and defaults (docs/postfach.md).
const (
	// MaxFileSize is the size limit of one PDF.
	MaxFileSize = 10 << 20
	// DefaultQuotaMB is the default of inbox_quota_mb, the limit of all
	// PDFs together.
	DefaultQuotaMB = 2048
	// MinRetainYears, MaxRetainYears and DefaultRetainYears bound
	// retain_years: full calendar years after the year of delivery.
	MinRetainYears     = 3
	MaxRetainYears     = 10
	DefaultRetainYears = 3
	// MaxPrintAfterDays and DefaultPrintAfterDays bound print_after_days.
	MaxPrintAfterDays     = 30
	DefaultPrintAfterDays = 7
	// MaxKeyLen is the length limit of an idempotency key.
	MaxKeyLen = 128
	// MaxFilenameLen is the length limit of a file name, in characters.
	MaxFilenameLen = 100
	// MaxTitleLen is the length limit of a title per language.
	MaxTitleLen = 120
	// consentRetainYears is how long consent events stay: as long as the
	// longest delivery that may rest on them.
	consentRetainYears = MaxRetainYears
)

// Source is the sender of the hints; members cannot mute it, since the
// notification settings offer only modules.
const Source = "core.inbox"

// NotifyKind is the kind of the hint.
const NotifyKind = "document"

// PagePath is the page of the web UI; PagePath/<delivery ID> shows one
// document.
const PagePath = "/postfach"

// Ways and print reasons of a delivery.
const (
	WayDigital = "digital"
	WayPrint   = "print"

	ReasonNoAccount = "no_account"
	ReasonNoConsent = "no_consent"
	// ReasonUnopened is the print reason of a digital delivery nobody opened.
	ReasonUnopened = "unopened"
)

// Who recorded a consent.
const (
	RecordedSelf  = "self"
	RecordedAdmin = "admin"
)

// States of the consent wizard of an account.
const (
	PromptOpen      = "open"
	PromptLater     = "later"
	PromptDismissed = "dismissed"
)

// Audit actions of the board (docs/datenschutz/pruefprotokoll.md).
const (
	TargetDocument     = "inbox_document"
	TargetDelivery     = "inbox_delivery"
	ActionDocumentRead = "inbox.document_read"
	ActionPostalSent   = "inbox.postal_sent"
	ActionConsentSet   = "inbox.consent_set"
)

var (
	// ErrNotFound means there is no such delivery, document or member, or
	// the caller may not know about it.
	ErrNotFound = errors.New("inbox: not found")
	// ErrKeyConflict means the key was used for another file.
	ErrKeyConflict = errors.New("inbox: key used for another file")
	// ErrTooLarge means the file is larger than MaxFileSize.
	ErrTooLarge = errors.New("inbox: file too large")
	// ErrNotPDF means the file does not start with %PDF-.
	ErrNotPDF = errors.New("inbox: not a PDF")
	// ErrQuota means the file would exceed inbox_quota_mb.
	ErrQuota = errors.New("inbox: quota exceeded")
	// ErrFileCorrupt means a stored PDF does not match its hash.
	ErrFileCorrupt = errors.New("inbox: file does not match its hash")
	// ErrNoMember means the account belongs to no active member.
	ErrNoMember = errors.New("inbox: account has no active member")
	// ErrNotListed means a delivery is not on the print list.
	ErrNotListed = errors.New("inbox: not on the print list")
)

// ValidationError lists the invalid fields with a reason each.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	keys := make([]string, 0, len(e.Fields))
	for k := range e.Fields {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return "inbox: invalid " + strings.Join(keys, ", ")
}

// Sender sends the hint (notify.Service).
type Sender interface {
	Send(ctx context.Context, n notify.Notification) error
}

// Options configures New.
type Options struct {
	Store *store.Store
	// Audit records the actions of the board.
	Audit *audit.Log
	// Key is the core key (KeySize bytes, core.key); the MAC key of the
	// chain is derived from it.
	Key []byte
	// Dir is where the PDFs lie: <data_dir>/inbox.
	Dir string
	// QuotaMB limits all PDFs together; 0 means DefaultQuotaMB.
	QuotaMB int
	// Sender sends the hints.
	Sender Sender
	// Now replaces time.Now; tests move the clock.
	Now    func() time.Time
	Logger *slog.Logger
}

// Service keeps the inbox. It is safe for concurrent use.
type Service struct {
	st     *store.Store
	db     *sql.DB
	audit  *audit.Log
	key    []byte
	dir    string
	quota  int64
	sender Sender
	now    func() time.Time
	log    *slog.Logger
	// wake tells RunOutbox that a hint waits.
	wake chan struct{}
	// files: Deliver holds it for reading from moving the file until the
	// document is stored, the purge for writing while it removes files
	// without document.
	files sync.RWMutex
	// afterCommit runs in tests between moving the file and storing the
	// document.
	afterCommit func()
	// touch renews the modification time of a stored file; tests replace
	// it to make it fail.
	touch func(name string, atime, mtime time.Time) error
	// rename moves an upload to its final name; tests replace it to make
	// it fail as Windows does while another delivery holds the target.
	rename func(oldpath, newpath string) error
}

// New builds the service.
func New(opts Options) (*Service, error) {
	if opts.Store == nil || opts.Audit == nil || opts.Sender == nil || opts.Dir == "" {
		return nil, errors.New("inbox: store, audit log, sender and directory are required")
	}
	key, err := chainKey(opts.Key)
	if err != nil {
		return nil, err
	}
	quota := opts.QuotaMB
	if quota == 0 {
		quota = DefaultQuotaMB
	}
	if quota < 0 {
		return nil, errors.New("inbox: quota must not be negative")
	}
	s := &Service{st: opts.Store, db: opts.Store.DB(), audit: opts.Audit, key: key, dir: opts.Dir, quota: int64(quota) << 20,
		sender: opts.Sender, now: opts.Now, log: opts.Logger, wake: make(chan struct{}, 1),
		touch: os.Chtimes, rename: os.Rename}
	if s.now == nil {
		s.now = time.Now
	}
	if s.log == nil {
		s.log = slog.Default()
	}
	return s, nil
}

// today is the current date in the server's time zone, as members uses it.
func (s *Service) today() string { return s.now().Format(time.DateOnly) }

// retainUntil returns the last day of the year years after now's year.
func retainUntil(now time.Time, years int) string {
	return fmt.Sprintf("%04d-12-31", now.Year()+years)
}

// memberOf returns the member of an account that is not locked, or
// ErrNoMember.
func (s *Service) memberOf(ctx context.Context, accountID string) (string, error) {
	var member sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT member_id FROM accounts WHERE id = ? AND disabled_at IS NULL`, accountID).Scan(&member)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !member.Valid) {
		return "", ErrNoMember
	}
	if err != nil {
		return "", fmt.Errorf("inbox: account: %w", err)
	}
	return member.String, nil
}

// activeMember returns the member of an account if the member is active.
func (s *Service) activeMember(ctx context.Context, accountID string) (string, error) {
	member, err := s.memberOf(ctx, accountID)
	if err != nil {
		return "", err
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM members WHERE id = ? AND (left_on IS NULL OR left_on > ?)`,
		member, s.today()).Scan(&n); err != nil {
		return "", fmt.Errorf("inbox: member: %w", err)
	}
	if n == 0 {
		return "", ErrNoMember
	}
	return member, nil
}

// newID returns a random UUIDv4.
func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // never fails; crashes the program if the OS has no randomness
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t.UTC()
}
