// Package guests lets members work with helpers who need not be members
// (docs/konzept-gastkonten.md, docs/datenschutz/gaeste.md): a member with
// core.guests.invite sends a one-time link, and whoever accepts it gets a
// guest account, signed in on that device with a device session (package
// auth). Every guest exists only through its relations to members ("Meine
// Helfer"); a guest without one is locked and deleted 7 days later.
//
// One function keeps that rule (endRelationTx): every way a relation ends
// goes through it, the erasure of the host before its row is deleted as
// well; the cascades of migration 0042 are only a net, and the daily
// Purge repairs what slipped through.
//
// Logs carry neither IDs nor names, device labels, labels, notes or
// tokens. The audit log names members as member/<id> and accounts as
// principal/<id>, never names.
package guests

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/notify"
	"github.com/vereinos/vereinos/core/internal/store"
)

// Limits and periods (E4, E5, E12).
const (
	// MaxRelations is how many helpers one member may have.
	MaxRelations = 20
	// MaxOpenInvites is how many open invitations one member may have.
	MaxOpenInvites = 5
	// MaxLinksPerDay is how many guest links (invitations and sign-in
	// links, also redeemed and revoked ones) one member may create within
	// LinkWindow.
	MaxLinksPerDay = 10
	// LinkWindow is the span of MaxLinksPerDay.
	LinkWindow = 24 * time.Hour
	// MaxHosts is how many hosts one guest may have.
	MaxHosts = 20
	// InviteTTL is how long an invitation is valid.
	InviteTTL = 7 * 24 * time.Hour
	// SignInTTL is how long a sign-in link is valid.
	SignInTTL = 24 * time.Hour
	// EndedRetention is how long a guest without host is kept, locked.
	EndedRetention = 7 * 24 * time.Hour
	// PagePath is the page of the web UI that redeems a guest link; the
	// token follows in the fragment, so it reaches neither server logs
	// nor a Referer header.
	PagePath = "/gast"
	// MaxLabel is the longest label of an invitation in characters.
	MaxLabel = 64

	tokenBytes = 32
)

// Audit actions (docs/konzept-gastkonten.md, section 9).
const (
	ActionLinkCreate   = "guest.link_create"
	ActionLinkRevoke   = "guest.link_revoke"
	ActionAccept       = "guest.accept"
	ActionSignIn       = "guest.signin"
	ActionHelperAdd    = "helper.add"
	ActionHelperRemove = "helper.remove"
	ActionAccessReset  = "helper.access_reset"

	actionAccountCreate = "account.create"
	actionAccountLock   = "account.lock"
)

// Reasons of helper.remove and guest.link_revoke.
const (
	ReasonHost           = "host"
	ReasonHelper         = "helper"
	ReasonHostLeft       = "host_left"
	ReasonHostErased     = "host_erased"
	ReasonAccountDeleted = "account_deleted"
	ReasonHostLocked     = "host_locked"
	ReasonHostLeaving    = "host_leaving"
	ReasonRightRevoked   = "right_revoked"
	ReasonReplaced       = "replaced"
	// ReasonGuestEnded is the reason of account.lock and account.delete
	// of a guest without host.
	ReasonGuestEnded = "guest_ended"
)

// Kinds of helpers.
const (
	KindGuest   = auth.KindGuest
	KindRegular = auth.KindRegular
)

// ActorID is the system actor of the daily purge and of relations that
// end with a deleted account.
const ActorID = "guests"

var systemActor = audit.Actor{Type: audit.ActorSystem, ID: ActorID}

var (
	// ErrNotFound means there is no such helper, host or link of the
	// account (HTTP 404, no audit entry).
	ErrNotFound = errors.New("guests: not found")
	// ErrNoMember means the account belongs to no member (HTTP 409).
	ErrNoMember = errors.New("guests: account without member")
	// ErrMemberLeaving means the member has a leaving date (HTTP 409).
	ErrMemberLeaving = errors.New("guests: member is leaving")
	// ErrSelf means the link belongs to the accepting member (HTTP 409).
	ErrSelf = errors.New("guests: own link")
	// ErrExists means the relation exists already (HTTP 409).
	ErrExists = errors.New("guests: relation exists")
	// ErrNotPrimary means only the primary host creates sign-in links
	// (HTTP 409).
	ErrNotPrimary = errors.New("guests: not the primary host")
	// ErrReauthRequired means the session must be confirmed (HTTP 403).
	ErrReauthRequired = errors.New("guests: fresh confirmation required")
)

// ValidationError lists invalid fields with a code each, never the values.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("guests: invalid input in %d field(s)", len(e.Fields))
}

// Rights checks a right inside a transaction (roles.Service).
type Rights interface {
	HasRightTx(ctx context.Context, tx *sql.Tx, principalID string, right access.Right) (bool, error)
}

// Notifier sends notifications (notify.Service).
type Notifier interface {
	Send(ctx context.Context, n notify.Notification) error
}

// Options configures New.
type Options struct {
	Store  *store.Store
	Audit  *audit.Log
	Auth   *auth.Service
	Rights Rights
	// Notify gets the notifications to hosts; nil sends none.
	Notify Notifier
	// PublicURL is public_url; links lie below it.
	PublicURL string
	// Now replaces time.Now; tests move the clock.
	Now    func() time.Time
	Logger *slog.Logger
}

// Service keeps relations and guest links. It is safe for concurrent use.
type Service struct {
	st     *store.Store
	db     *sql.DB
	log    *audit.Log
	auth   *auth.Service
	rights Rights
	notify Notifier
	origin string
	now    func() time.Time
	logger *slog.Logger
}

// New returns a Service.
func New(opts Options) (*Service, error) {
	if opts.Store == nil || opts.Audit == nil || opts.Auth == nil || opts.Rights == nil {
		return nil, errors.New("guests: store, audit log, auth and rights are required")
	}
	if opts.PublicURL == "" {
		return nil, errors.New("guests: public_url is required")
	}
	s := &Service{st: opts.Store, db: opts.Store.DB(), log: opts.Audit, auth: opts.Auth, rights: opts.Rights, notify: opts.Notify,
		origin: strings.TrimSuffix(opts.PublicURL, "/"), now: opts.Now, logger: opts.Logger}
	if s.now == nil {
		s.now = time.Now
	}
	if s.logger == nil {
		s.logger = slog.Default()
	}
	return s, nil
}

var _ auth.Guests = (*Service)(nil)

// querier is a *sql.DB or a *sql.Tx.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// enabled reports whether the administration allows guests.
func enabled(ctx context.Context, q querier) (bool, error) {
	var on bool
	if err := q.QueryRowContext(ctx, `SELECT guests_enabled = 1 FROM club WHERE id = 1`).Scan(&on); err != nil {
		return false, fmt.Errorf("guests: switch: %w", err)
	}
	return on, nil
}

// host is the member behind an acting account.
type host struct {
	accountID string
	memberID  string
	// leaving: the member has a leaving date (past, today or future).
	leaving bool
}

// hostOf returns the member of the account accountID; ErrNoMember for an
// account without one.
func hostOf(ctx context.Context, q querier, accountID string) (host, error) {
	h := host{accountID: accountID}
	var member sql.NullString
	err := q.QueryRowContext(ctx, `SELECT a.member_id, EXISTS (SELECT 1 FROM members m WHERE m.id = a.member_id AND m.left_on IS NOT NULL)
		FROM accounts a WHERE a.id = ?`, accountID).Scan(&member, &h.leaving)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !member.Valid {
		return host{}, ErrNoMember
	}
	if err != nil {
		return host{}, err
	}
	h.memberID = member.String
	return h, nil
}

// mayHost reports whether the member memberID may still host guests and
// links (the check again at redemption, VS section 6, way 6): no leaving
// date, its account active and holding core.guests.invite. It returns the
// account of the member.
func (s *Service) mayHost(ctx context.Context, tx *sql.Tx, memberID string) (string, bool, error) {
	var accountID string
	err := tx.QueryRowContext(ctx, `SELECT a.id FROM accounts a JOIN members m ON m.id = a.member_id
		WHERE a.member_id = ? AND a.disabled_at IS NULL AND a.kind = 'regular' AND m.left_on IS NULL`, memberID).Scan(&accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	ok, err := s.rights.HasRightTx(ctx, tx, accountID, access.GuestsInvite)
	if err != nil {
		return "", false, err
	}
	return accountID, ok, nil
}

// checkLabel trims a label and checks it: at most MaxLabel characters, no
// control or invisible format characters. "" is allowed.
func checkLabel(v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", nil
	}
	// The rules of a display name apply.
	if _, verr := auth.CheckDisplayName(v); verr != nil {
		code := verr.Fields["display_name"]
		return "", &ValidationError{Fields: map[string]string{"label": code}}
	}
	if utf8.RuneCountInString(v) > MaxLabel {
		return "", &ValidationError{Fields: map[string]string{"label": "too_long"}}
	}
	return v, nil
}

// newToken returns a link token and its SHA-256.
func newToken() (string, [32]byte) {
	var raw [tokenBytes]byte
	_, _ = rand.Read(raw[:]) // never fails; crashes the program if the OS has no randomness
	return base64.RawURLEncoding.EncodeToString(raw[:]), sha256.Sum256(raw[:])
}

// newID returns a random UUID version 4.
func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // never fails; crashes the program if the OS has no randomness
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// validUUID checks the shape of a UUID as the core creates them, so a
// malformed ID is answered without a query.
func validUUID(id string) bool {
	if len(id) != 36 {
		return false
	}
	for i, c := range id {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f') {
				return false
			}
		}
	}
	return true
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func parseTime(v string) (time.Time, error) { return time.Parse(time.RFC3339, v) }

// stamp is now as stored: UTC, whole seconds.
func (s *Service) stamp() time.Time { return s.now().UTC().Truncate(time.Second) }

func memberTarget(id string) audit.Target { return audit.Target{Type: "member", ID: id} }

func principalTarget(id string) audit.Target { return audit.Target{Type: "principal", ID: id} }

func user(id string) audit.Actor { return audit.Actor{Type: audit.ActorUser, ID: id} }

func (s *Service) record(ctx context.Context, tx *sql.Tx, by audit.Actor, action string, target audit.Target, details map[string]string) error {
	_, err := s.log.AppendTx(ctx, tx, audit.Entry{Actor: by, Action: action, Target: target, Details: details})
	return err
}

// hashToken decodes a link token and returns its SHA-256.
func hashToken(v string) ([32]byte, bool) {
	if len(v) != base64.RawURLEncoding.EncodedLen(tokenBytes) {
		return [32]byte{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(v)
	if err != nil || len(raw) != tokenBytes {
		return [32]byte{}, false
	}
	return sha256.Sum256(raw), true
}
