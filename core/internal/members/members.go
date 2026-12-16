// Package members is the core's member register: create, change, list and
// leave, plus the purge that enforces the retention period after leaving.
//
// Names and dates are personal data. They never appear in logs or error
// messages; the id is pseudonymous and may.
//
// Every change is recorded in the audit log in the same transaction as the
// change itself: without a working audit log nothing can be changed. The
// entries name the changed fields, never their values.
package members

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/store"
)

// Audit log target type and actions of the member register.
const (
	TargetType        = "member"
	ActionCreate      = "member.create"
	ActionUpdate      = "member.update"
	ActionLeave       = "member.leave"
	ActionLeaveCancel = "member.leave_cancel"
	ActionErase       = "member.erase"
)

// Reasons of member.erase.
const (
	// EraseReasonRetention: the retention period has run out.
	EraseReasonRetention = "retention"
	// EraseReasonRequest: the member asked to be erased (Art. 17 GDPR).
	EraseReasonRequest = "request"
	// EraseReasonRestore: erased again after a restore of the core, since
	// the replaced database had erased it after the backup.
	EraseReasonRestore = "restore"
)

// systemActor is the actor of the retention purge.
var systemActor = audit.Actor{Type: audit.ActorSystem, ID: "members"}

const (
	maxNameLen = 100

	DefaultLimit = 100
	MaxLimit     = 500

	MaxRetentionYears = 10
)

// Field error codes, returned per field in a ValidationError.
const (
	CodeRequired     = "required"
	CodeTooLong      = "too_long"
	CodeInvalidChars = "invalid_chars"
	CodeInvalidDate  = "invalid_date"
	CodeBeforeJoined = "before_joined"
	CodeAfterLeft    = "after_left"
	// CodeAfterDepartmentStart: the joining date would lie after the start
	// of one of the member's department memberships.
	CodeAfterDepartmentStart = "after_department_start"
)

// ErrNotFound means there is no member with the given id.
var ErrNotFound = errors.New("members: not found")

// ErrUnknownDepartment is what a MemberFilter returns for a department
// that does not exist (HTTP 400 department = unknown).
var ErrUnknownDepartment = errors.New("members: unknown department")

// MemberFilter returns the ids of the members with a department membership
// effective today in the department departmentID or, with subtree, also in
// its sub-departments. It returns ErrUnknownDepartment (possibly wrapped)
// for a department that does not exist. vos-core sets it from package
// departments, so this package does not depend on it.
type MemberFilter func(ctx context.Context, departmentID string, subtree bool) ([]string, error)

// ErrUnknownGroup is what a GroupFilter returns for a group that does not
// exist (HTTP 400 group = unknown).
var ErrUnknownGroup = errors.New("members: unknown group")

// GroupFilter returns the ids of the members of the group groupID today.
// It returns ErrUnknownGroup (possibly wrapped) for a group that does not
// exist. vos-core sets it from package groups, so this package does not
// depend on it.
type GroupFilter func(ctx context.Context, groupID string) ([]string, error)

// ErrAlreadyLeft means the leaving date has come: the leaving has taken
// effect and can no longer be cancelled.
var ErrAlreadyLeft = errors.New("members: already left")

// Errors of the hook set with SetPrepareEraseNow, wrapped by vos-core, so
// the API can answer them (HTTP 409).
var (
	// ErrSelf: the member's account is the actor's own.
	ErrSelf = errors.New("members: cannot erase the own member")
	// ErrLastAdmin: the member's account is the last one holding admin, or
	// the last effective administrator (view effective_admins).
	ErrLastAdmin = errors.New("members: the member's account is the last administrator")
)

// ErrAccountHasMember means the account cannot be bound to a new member
// by CreateSelf: it belongs to a member already, is locked or lost its
// member. The hook of SetLinkAccount returns it, possibly wrapped.
var ErrAccountHasMember = errors.New("members: the account has a member already")

// LinkAccountFunc binds the account accountID to the new member memberID
// in tx, recording it with by as actor, or returns ErrAccountHasMember.
type LinkAccountFunc func(ctx context.Context, tx *sql.Tx, by audit.Actor, accountID, memberID string) error

// ErasePreview tells what EraseNow of a member deletes besides the row:
// whether it has an account and the modules that would erase its data.
type ErasePreview struct {
	Account bool
	Modules []string
}

// ValidationError lists the invalid fields with a code each. It never
// carries the rejected values.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("members: invalid input in %d field(s)", len(e.Fields))
}

// Status is derived from left_on and today's date.
type Status string

const (
	StatusActive Status = "active"
	StatusLeft   Status = "left"
	// StatusAll is only a list filter.
	StatusAll Status = "all"
)

// Member is one row of the register. Dates are YYYY-MM-DD; LeftOn is ""
// while the member has not left.
type Member struct {
	ID         string
	GivenName  string
	FamilyName string
	JoinedOn   string
	LeftOn     string
	// Details are the optional fields (OptionalFields).
	Details   Details
	CreatedAt time.Time
	UpdatedAt time.Time
}

// NewMember holds the fields for Create. Optional sets optional fields
// (OptionalFields); each must be turned on, "" means no value.
// DepartmentID, if set, gives the member a membership there from JoinedOn
// on, with the fee type FeeTypeID ("" for none), in the same transaction
// (SetAddMembership).
type NewMember struct {
	GivenName    string
	FamilyName   string
	JoinedOn     string
	Optional     map[string]string
	DepartmentID string
	FeeTypeID    string
}

// Changes holds the fields for Update; nil leaves a field as it is.
// Optional sets the optional fields it names, "" erases the value; each
// must be turned on.
type Changes struct {
	GivenName  *string
	FamilyName *string
	JoinedOn   *string
	Optional   map[string]string
	// BirthDateHidden is set when the caller may not see the date of
	// birth. While that field is on, an earlier joined_on is then refused
	// with access.Forbidden(access.MembersBirthdate), whatever date is
	// stored: otherwise after_joined would tell it, one try at a time.
	BirthDateHidden bool
}

// ListOptions filter and page List. A zero Limit means DefaultLimit; larger
// values than MaxLimit are capped. Department keeps only the members with
// a membership effective today in that department (with Subtree also in
// its sub-departments); it needs the filter of SetDepartmentFilter. Group
// keeps only the members of that group today; it needs the filter of
// SetGroupFilter and cannot be combined with Department.
type ListOptions struct {
	Status     Status
	Department string
	Subtree    bool
	Group      string
	Limit      int
	Offset     int
	// Scoped keeps only the members a scope over ScopeDepartments covers
	// (SetScopeFilter); an empty list covers none.
	Scoped           bool
	ScopeDepartments []string
}

// Service works on the members table of the core store.
type Service struct {
	st        *store.Store
	log       *audit.Log
	retention int
	now       func() time.Time
	// leaveGuard runs before Leave or CancelLeave changes anything, see
	// SetLeaveGuard.
	leaveGuard func(ctx context.Context, by audit.Actor, memberID, leftOn string) error
	// afterLeave runs after a committed Leave, see SetAfterLeave.
	afterLeave func(ctx context.Context, memberID string) error
	// leaveTx runs in the transaction of Leave, see SetLeaveTx.
	leaveTx func(ctx context.Context, tx *sql.Tx, by audit.Actor, memberID string) error
	// leaveCheckTx runs in every transaction that changes a leaving date,
	// see SetLeaveCheckTx.
	leaveCheckTx LeaveCheckFunc
	// beforeErase runs inside the purge transaction, see SetBeforeErase.
	beforeErase func(ctx context.Context, tx *sql.Tx, memberID string) error
	// prepareEraseNow runs before the transaction of EraseNow, see
	// SetPrepareEraseNow.
	prepareEraseNow func(ctx context.Context, by audit.Actor, memberID string) error
	// beforeEraseNow runs inside the transaction of EraseNow, see
	// SetBeforeEraseNow.
	beforeEraseNow func(ctx context.Context, tx *sql.Tx, by audit.Actor, memberID, reason string) (string, error)
	// erasePreview tells what EraseNow would delete, see SetErasePreview.
	erasePreview func(ctx context.Context, memberID string) (ErasePreview, error)
	// departmentFilter backs ListOptions.Department, see
	// SetDepartmentFilter.
	departmentFilter MemberFilter
	// groupFilter backs ListOptions.Group, see SetGroupFilter.
	groupFilter GroupFilter
	// departmentsOf backs DepartmentsOf, see SetDepartmentsOf.
	departmentsOf DepartmentsOfFunc
	// scopeFilter backs ListOptions.Scoped, see SetScopeFilter.
	scopeFilter ScopeFilter
	// memberScope backs InScope and the writes with a scope, see
	// SetMemberScope.
	memberScope MemberScopeFunc
	// addMembership adds the membership of a new member, see
	// SetAddMembership.
	addMembership AddMembershipFunc
	// linkAccount backs CreateSelf, see SetLinkAccount.
	linkAccount LinkAccountFunc
}

// New returns a service that erases members retentionYears full calendar
// years after the year of leaving and records every change in log.
func New(st *store.Store, log *audit.Log, retentionYears int) (*Service, error) {
	if st == nil {
		return nil, errors.New("members: store is nil")
	}
	if log == nil {
		return nil, errors.New("members: audit log is nil")
	}
	if retentionYears < 0 || retentionYears > MaxRetentionYears {
		return nil, fmt.Errorf("members: retention of %d years is outside 0–%d", retentionYears, MaxRetentionYears)
	}
	return &Service{st: st, log: log, retention: retentionYears, now: time.Now}, nil
}

// SetAfterLeave sets a hook that runs after every successful Leave with the
// member id, e.g. to lock the member's account at once. Its error is only
// logged: Leave still succeeds. Call it before the service is used.
func (s *Service) SetAfterLeave(hook func(ctx context.Context, memberID string) error) {
	s.afterLeave = hook
}

// SetLeaveTx sets a hook that every Leave and every import that sets a
// leaving date runs in its transaction after storing the date, also when
// it replaces one: vos-core revokes there the
// open guest links of the member (package guests). An error aborts the
// Leave. Call it before the service is used.
func (s *Service) SetLeaveTx(hook func(ctx context.Context, tx *sql.Tx, by audit.Actor, memberID string) error) {
	s.leaveTx = hook
}

// LeaveCheckFunc checks, in the transaction tx, a leaving date of the
// member memberID that by has just changed; oldLeftOn is the date before
// ("" for none). See SetLeaveCheckTx.
type LeaveCheckFunc func(ctx context.Context, tx *sql.Tx, by audit.Actor, memberID, oldLeftOn string) error

// SetLeaveCheckTx sets a hook that Leave, CancelLeave and every import
// that changes a leaving date run in their transaction right after the
// new date is stored, so the hook reads the new date and everything that
// was committed before it. An error rolls the call back: nothing is
// stored or recorded. vos-core checks there the roles through groups the
// change ends or brings (package rolereach). Call it before the service
// is used.
func (s *Service) SetLeaveCheckTx(hook LeaveCheckFunc) {
	s.leaveCheckTx = hook
}

// SetLeaveGuard sets a hook that every Leave (leftOn the new date) and
// CancelLeave (leftOn "") runs with the actor and the member id after
// checking date and id, before it changes anything, also when Leave
// replaces a date. An error stops the call: nothing is stored or recorded
// and the hook of SetAfterLeave does not run; the call returns the error
// wrapped. vos-core uses it to check that by may withdraw the roles of the
// member's account (access.ErrForbidden, HTTP 403): cancelling keeps those
// roles from ending, so it needs the same right as setting the date. For
// Leave it also returns ErrLastAdmin if the account is the last effective
// administrator. Call it before the service is used.
func (s *Service) SetLeaveGuard(hook func(ctx context.Context, by audit.Actor, memberID, leftOn string) error) {
	s.leaveGuard = hook
}

// SetBeforeErase sets a hook that PurgeExpired runs for every member it
// erases, in the same transaction and before the row is deleted, e.g. to
// mark the member's account. An error aborts the purge and keeps every
// member of the run. Call it before the service is used.
func (s *Service) SetBeforeErase(hook func(ctx context.Context, tx *sql.Tx, memberID string) error) {
	s.beforeErase = hook
}

// SetPrepareEraseNow sets a hook that EraseNow runs with the actor and the
// member id after finding the member, before its transaction. An error
// stops EraseNow before anything is changed or recorded. vos-core checks
// there that by may delete the member's account (ErrSelf, ErrLastAdmin,
// access.ErrForbidden, wrapped) and then withdraws the account's roles, as
// auth.Service.DeleteAccount does. Call it before the service is used.
func (s *Service) SetPrepareEraseNow(hook func(ctx context.Context, by audit.Actor, memberID string) error) {
	s.prepareEraseNow = hook
}

// SetBeforeEraseNow sets a hook that EraseNow runs in its transaction,
// before the row is deleted, as SetBeforeErase for the purge: vos-core
// deletes the member's account there and queues the erasures. It returns
// a reference EraseNow passes on (the id of the queued erasure). An error
// aborts the transaction: the member and everything the hook did stay.
// Call it before the service is used.
func (s *Service) SetBeforeEraseNow(hook func(ctx context.Context, tx *sql.Tx, by audit.Actor, memberID, reason string) (string, error)) {
	s.beforeEraseNow = hook
}

// SetDepartmentFilter sets the filter behind ListOptions.Department. Call
// it before the service is used.
func (s *Service) SetDepartmentFilter(f MemberFilter) {
	s.departmentFilter = f
}

// SetGroupFilter sets the filter behind ListOptions.Group. Call it before
// the service is used.
func (s *Service) SetGroupFilter(f GroupFilter) {
	s.groupFilter = f
}

// DepartmentsOfFunc returns per member of memberIDs the departments of its
// memberships effective today, sorted, in one query; members without one
// are left out. vos-core sets it from package departments.
type DepartmentsOfFunc func(ctx context.Context, memberIDs []string) (map[string][]string, error)

// SetDepartmentsOf sets the lookup behind DepartmentsOf. Call it before
// the service is used.
func (s *Service) SetDepartmentsOf(f DepartmentsOfFunc) {
	s.departmentsOf = f
}

// DepartmentsOf returns per member of memberIDs the departments it is in
// today (SetDepartmentsOf); every member gets a list, empty without a
// lookup.
func (s *Service) DepartmentsOf(ctx context.Context, memberIDs []string) (map[string][]string, error) {
	out := make(map[string][]string, len(memberIDs))
	var found map[string][]string
	if s.departmentsOf != nil && len(memberIDs) > 0 {
		var err error
		if found, err = s.departmentsOf(ctx, memberIDs); err != nil {
			return nil, fmt.Errorf("members: departments of members: %w", err)
		}
	}
	for _, id := range memberIDs {
		out[id] = found[id]
		if out[id] == nil {
			out[id] = []string{}
		}
	}
	return out, nil
}

// SetLinkAccount sets how CreateSelf binds an account to its new member.
// vos-core sets it from package auth, so this package does not know the
// accounts table. Call it before the service is used.
func (s *Service) SetLinkAccount(hook LinkAccountFunc) {
	s.linkAccount = hook
}

// SetErasePreview sets what ErasePreview asks after finding the member.
// Call it before the service is used.
func (s *Service) SetErasePreview(hook func(ctx context.Context, memberID string) (ErasePreview, error)) {
	s.erasePreview = hook
}

// today is the current date in the server's time zone.
func (s *Service) today() string { return s.now().Format(time.DateOnly) }

func (s *Service) timestamp() string { return s.now().UTC().Format(time.RFC3339) }

// Status reports whether m is a member today. A leaving date after today
// (notice to a date) keeps the member active; from that day on m has left.
func (s *Service) Status(m Member) Status {
	if m.LeftOn == "" || m.LeftOn > s.today() {
		return StatusActive
	}
	return StatusLeft
}

// EraseAfter returns the last day m is kept (YYYY-MM-DD), or "" while m has
// not left. The purge deletes the row on the first run after that day. It
// follows the current retention setting.
func (s *Service) EraseAfter(m Member) string {
	if m.LeftOn == "" {
		return ""
	}
	left, _ := time.Parse(time.DateOnly, m.LeftOn)
	return fmt.Sprintf("%04d-12-31", left.Year()+s.retention)
}

// Create validates nm and stores a new member with a random id. by is
// recorded as the actor.
func (s *Service) Create(ctx context.Context, by audit.Actor, nm NewMember) (Member, error) {
	return s.CreateIn(ctx, by, nm, access.Scope{All: true})
}

// CreateIn is Create for the holder of sc. With a scope that is not
// club-wide nm needs a department, which must lie in the scope (duty a):
// a member is created only together with a membership there, and if that
// fails, nothing is stored.
func (s *Service) CreateIn(ctx context.Context, by audit.Actor, nm NewMember, sc access.Scope) (Member, error) {
	if sc.Empty() {
		return Member{}, access.ErrForbidden
	}
	if nm.DepartmentID == "" && (!sc.All || nm.FeeTypeID != "") {
		return Member{}, &ValidationError{Fields: map[string]string{"department_id": CodeRequired}}
	}
	var then func(tx *sql.Tx, m Member) error
	if nm.DepartmentID != "" {
		if s.addMembership == nil {
			return Member{}, errors.New("members: create: no membership hook set")
		}
		then = func(tx *sql.Tx, m Member) error {
			return s.addMembership(ctx, tx, by, sc, m.ID, nm.DepartmentID, nm.FeeTypeID, m.JoinedOn)
		}
	}
	return s.create(ctx, by, nm, !sc.All, then)
}

// CreateSelf creates a member as Create does and binds the account
// accountID to it in the same transaction, through the hook of
// SetLinkAccount. If the hook fails (ErrAccountHasMember, wrapped), nothing
// is stored or recorded.
func (s *Service) CreateSelf(ctx context.Context, by audit.Actor, accountID string, nm NewMember) (Member, error) {
	if s.linkAccount == nil {
		return Member{}, errors.New("members: create self: no account link set")
	}
	if accountID == "" {
		return Member{}, errors.New("members: create self: no account")
	}
	return s.create(ctx, by, nm, false, func(tx *sql.Tx, m Member) error {
		return s.linkAccount(ctx, tx, by, accountID, m.ID)
	})
}

// create inserts the member and runs then, if set, in the same transaction.
// scoped marks the record as a write with a scope (markScope).
func (s *Service) create(ctx context.Context, by audit.Actor, nm NewMember, scoped bool, then func(tx *sql.Tx, m Member) error) (Member, error) {
	if err := checkActor(by); err != nil {
		return Member{}, err
	}
	fields := map[string]string{}
	given := checkName(fields, "given_name", nm.GivenName)
	family := checkName(fields, "family_name", nm.FamilyName)
	checkDate(fields, "joined_on", nm.JoinedOn)
	optional, err := s.checkOptionals(ctx, fields, nm.Optional)
	if err != nil {
		return Member{}, err
	}
	if len(fields) > 0 {
		return Member{}, &ValidationError{Fields: fields}
	}
	ts := s.timestamp()
	m := Member{ID: newID(), GivenName: given, FamilyName: family, JoinedOn: nm.JoinedOn}
	for f, v := range optional {
		m.Details.set(f, v)
	}
	m.CreatedAt, _ = time.Parse(time.RFC3339, ts)
	m.UpdatedAt = m.CreatedAt
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		if err := checkEnabled(ctx, tx, nm.Optional); err != nil {
			return err
		}
		if err := checkBirthDate(m); err != nil {
			return err
		}
		args := []any{m.ID, m.GivenName, m.FamilyName, m.JoinedOn, ts, ts}
		args = append(args, optionalArgs(m)...)
		_, err := tx.ExecContext(ctx,
			`INSERT INTO members (id, given_name, family_name, joined_on, left_on, created_at, updated_at, `+optionalColumns+`)
			 VALUES (?, ?, ?, ?, NULL, ?, ?, `+optionalMarks+`)`, args...)
		if isMemberNumberTaken(err) {
			return &ValidationError{Fields: map[string]string{FieldMemberNumber: CodeTaken}}
		}
		if err != nil {
			return err
		}
		var details map[string]string
		if names := m.Details.Set(); len(names) > 0 {
			details = map[string]string{"fields": strings.Join(names, ",")}
		}
		if err := s.record(ctx, tx, by, ActionCreate, m.ID, markScope(details, scoped)); err != nil {
			return err
		}
		if then != nil {
			return then(tx, m)
		}
		return nil
	})
	if err != nil {
		return Member{}, fmt.Errorf("members: create: %w", err)
	}
	return m, nil
}

// Get returns the member with id or ErrNotFound.
func (s *Service) Get(ctx context.Context, id string) (Member, error) {
	if !validID(id) {
		return Member{}, ErrNotFound
	}
	m, err := scanMember(s.st.DB().QueryRowContext(ctx, selectMember+` WHERE id = ?`, id))
	if err != nil {
		return Member{}, fmt.Errorf("members: get %s: %w", id, err)
	}
	return m, nil
}

// filter is the WHERE clause of List and Count for status and department.
func (s *Service) filter(ctx context.Context, opt ListOptions) (string, []any, error) {
	var conds []string
	var args []any
	switch opt.Status {
	case StatusActive, "":
		conds = append(conds, `(left_on IS NULL OR left_on > ?)`)
		args = append(args, s.today())
	case StatusLeft:
		conds = append(conds, `left_on <= ?`)
		args = append(args, s.today())
	case StatusAll:
	default:
		return "", nil, &ValidationError{Fields: map[string]string{"status": "invalid"}}
	}
	if opt.Group != "" {
		cond, arg, err := s.groupCond(ctx, opt)
		if err != nil {
			return "", nil, err
		}
		conds = append(conds, cond)
		args = append(args, arg)
	}
	if opt.Scoped {
		cond, arg, err := s.scopeCond(ctx, opt)
		if err != nil {
			return "", nil, err
		}
		conds = append(conds, cond)
		args = append(args, arg)
	}
	if opt.Department != "" {
		if !validID(opt.Department) {
			return "", nil, &ValidationError{Fields: map[string]string{"department": "invalid"}}
		}
		if s.departmentFilter == nil {
			return "", nil, &ValidationError{Fields: map[string]string{"department": "unknown"}}
		}
		ids, err := s.departmentFilter(ctx, opt.Department, opt.Subtree)
		if errors.Is(err, ErrUnknownDepartment) {
			return "", nil, &ValidationError{Fields: map[string]string{"department": "unknown"}}
		}
		if err != nil {
			return "", nil, fmt.Errorf("members: department filter: %w", err)
		}
		if ids == nil {
			ids = []string{}
		}
		list, err := json.Marshal(ids)
		if err != nil {
			return "", nil, err
		}
		conds = append(conds, `id IN (SELECT value FROM json_each(?))`)
		args = append(args, string(list))
	}
	if len(conds) == 0 {
		return "", nil, nil
	}
	return ` WHERE ` + strings.Join(conds, ` AND `), args, nil
}

// groupCond is the condition of filter for opt.Group.
func (s *Service) groupCond(ctx context.Context, opt ListOptions) (string, any, error) {
	switch {
	case !validID(opt.Group):
		return "", nil, &ValidationError{Fields: map[string]string{"group": "invalid"}}
	case opt.Department != "":
		return "", nil, &ValidationError{Fields: map[string]string{"group": "conflict"}}
	case s.groupFilter == nil:
		// Without package groups wired there is no group to name.
		return "", nil, &ValidationError{Fields: map[string]string{"group": "unknown"}}
	}
	ids, err := s.groupFilter(ctx, opt.Group)
	if errors.Is(err, ErrUnknownGroup) {
		return "", nil, &ValidationError{Fields: map[string]string{"group": "unknown"}}
	}
	if err != nil {
		return "", nil, fmt.Errorf("members: group filter: %w", err)
	}
	if ids == nil {
		ids = []string{}
	}
	list, err := json.Marshal(ids)
	if err != nil {
		return "", nil, err
	}
	return `id IN (SELECT value FROM json_each(?))`, string(list), nil
}

// Count returns how many members List finds with status.
func (s *Service) Count(ctx context.Context, status Status) (int, error) {
	return s.CountMatching(ctx, ListOptions{Status: status})
}

// CountMatching returns how many members List finds with the filters of
// opt; Limit and Offset do not count.
func (s *Service) CountMatching(ctx context.Context, opt ListOptions) (int, error) {
	where, args, err := s.filter(ctx, opt)
	if err != nil {
		return 0, err
	}
	var n int
	if err := s.st.DB().QueryRowContext(ctx, `SELECT count(*) FROM members`+where, args...).Scan(&n); err != nil {
		return 0, fmt.Errorf("members: count: %w", err)
	}
	return n, nil
}

// List returns members sorted by family name, given name and id.
func (s *Service) List(ctx context.Context, opt ListOptions) ([]Member, error) {
	limit := opt.Limit
	switch {
	case limit <= 0:
		limit = DefaultLimit
	case limit > MaxLimit:
		limit = MaxLimit
	}
	offset := max(opt.Offset, 0)

	where, args, err := s.filter(ctx, opt)
	if err != nil {
		return nil, err
	}
	query := selectMember + where + ` ORDER BY family_name, given_name, id LIMIT ? OFFSET ?`
	args = append(args, limit, offset)

	rows, err := s.st.DB().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("members: list: %w", err)
	}
	defer rows.Close()
	out := []Member{}
	for rows.Next() {
		m, err := scanMember(rows)
		if err != nil {
			return nil, fmt.Errorf("members: list: %w", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("members: list: %w", err)
	}
	return out, nil
}

// Update changes the given fields and updated_at. If no value actually
// changes, it writes nothing, records nothing and returns the member as it
// is.
func (s *Service) Update(ctx context.Context, by audit.Actor, id string, c Changes) (Member, error) {
	return s.UpdateIn(ctx, by, id, c, access.Scope{All: true})
}

// UpdateIn is Update for the holder of sc. With a scope that is not
// club-wide, the writing transaction checks first that the member is in
// it, only in it and without an account (changeable); a member outside it
// answers ErrNotFound, even when nothing would change.
func (s *Service) UpdateIn(ctx context.Context, by audit.Actor, id string, c Changes, sc access.Scope) (Member, error) {
	if sc.Empty() {
		return Member{}, access.ErrForbidden
	}
	if err := checkActor(by); err != nil {
		return Member{}, err
	}
	fields := map[string]string{}
	var given, family string
	if c.GivenName != nil {
		given = checkName(fields, "given_name", *c.GivenName)
	}
	if c.FamilyName != nil {
		family = checkName(fields, "family_name", *c.FamilyName)
	}
	if c.JoinedOn != nil {
		checkDate(fields, "joined_on", *c.JoinedOn)
	}
	optional, err := s.checkOptionals(ctx, fields, c.Optional)
	if err != nil {
		return Member{}, err
	}
	if len(fields) > 0 {
		return Member{}, &ValidationError{Fields: fields}
	}
	if sc.All && c.GivenName == nil && c.FamilyName == nil && c.JoinedOn == nil && len(c.Optional) == 0 {
		return s.Get(ctx, id)
	}
	if !validID(id) {
		return Member{}, ErrNotFound
	}

	var m Member
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		if err := s.changeable(ctx, tx, id, sc); err != nil {
			return err
		}
		var err error
		m, err = scanMember(tx.QueryRowContext(ctx, selectMember+` WHERE id = ?`, id))
		if err != nil {
			return err
		}
		var changed []string
		set := func(field string, dst *string, v string) {
			if v != *dst {
				*dst = v
				changed = append(changed, field)
			}
		}
		if c.GivenName != nil {
			set("given_name", &m.GivenName, given)
		}
		if c.FamilyName != nil {
			set("family_name", &m.FamilyName, family)
		}
		if c.JoinedOn != nil && c.BirthDateHidden && *c.JoinedOn < m.JoinedOn {
			cfg, err := readFields(ctx, tx)
			if err != nil {
				return err
			}
			if cfg.Has(FieldBirthDate) {
				return access.Forbidden(access.MembersBirthdate)
			}
		}
		if c.JoinedOn != nil {
			set("joined_on", &m.JoinedOn, *c.JoinedOn)
		}
		if err := checkEnabled(ctx, tx, c.Optional); err != nil {
			return err
		}
		for _, f := range OptionalFields {
			v, ok := optional[f]
			if !ok || v == m.Details.Get(f) {
				continue
			}
			m.Details.set(f, v)
			changed = append(changed, f)
		}
		if len(changed) == 0 {
			return nil
		}
		if m.LeftOn != "" && m.LeftOn < m.JoinedOn {
			return &ValidationError{Fields: map[string]string{"joined_on": CodeAfterLeft}}
		}
		if err := checkBirthDate(m); err != nil {
			return err
		}
		ts := s.timestamp()
		m.UpdatedAt, _ = time.Parse(time.RFC3339, ts)
		args := append([]any{m.GivenName, m.FamilyName, m.JoinedOn, ts}, optionalArgs(m)...)
		_, err = tx.ExecContext(ctx,
			`UPDATE members SET given_name = ?, family_name = ?, joined_on = ?, updated_at = ?, `+optionalSets+` WHERE id = ?`,
			append(args, id)...)
		if store.IsJoinedAfterDepartmentStart(err) {
			return &ValidationError{Fields: map[string]string{"joined_on": CodeAfterDepartmentStart}}
		}
		if isMemberNumberTaken(err) {
			return &ValidationError{Fields: map[string]string{FieldMemberNumber: CodeTaken}}
		}
		if err != nil {
			return err
		}
		slices.Sort(changed)
		return s.record(ctx, tx, by, ActionUpdate, id, markScope(map[string]string{"fields": strings.Join(changed, ",")}, !sc.All))
	})
	if err != nil {
		return Member{}, fmt.Errorf("members: update %s: %w", id, err)
	}
	return m, nil
}

// Leave sets the leaving date; a second call replaces it. leftOn may lie in
// the future but not before the joining date. The hook set with
// SetLeaveGuard runs first, the one set with SetLeaveCheckTx in the
// transaction, the one set with SetAfterLeave afterwards. The
// member of the last effective administrator gets no leaving date
// (ErrLastAdmin), whoever acts.
func (s *Service) Leave(ctx context.Context, by audit.Actor, id, leftOn string) (Member, error) {
	if err := checkActor(by); err != nil {
		return Member{}, err
	}
	fields := map[string]string{}
	checkDate(fields, "left_on", leftOn)
	if len(fields) > 0 {
		return Member{}, &ValidationError{Fields: fields}
	}
	if !validID(id) {
		return Member{}, ErrNotFound
	}
	if s.leaveGuard != nil {
		if err := s.leaveGuard(ctx, by, id, leftOn); err != nil {
			return Member{}, fmt.Errorf("members: leave %s: %w", id, err)
		}
	}
	var m Member
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		m, err = scanMember(tx.QueryRowContext(ctx, selectMember+` WHERE id = ?`, id))
		if err != nil {
			return err
		}
		if leftOn < m.JoinedOn {
			return &ValidationError{Fields: map[string]string{"left_on": CodeBeforeJoined}}
		}
		var details map[string]string
		if m.LeftOn != "" {
			details = map[string]string{"replaced": "true"}
		}
		oldLeftOn := m.LeftOn
		m.LeftOn = leftOn
		ts := s.timestamp()
		m.UpdatedAt, _ = time.Parse(time.RFC3339, ts)
		if _, err = tx.ExecContext(ctx, `UPDATE members SET left_on = ?, updated_at = ? WHERE id = ?`, leftOn, ts, id); err != nil {
			if store.IsLastEffectiveAdmin(err) {
				// The guard checked before this transaction; the trigger of
				// migration 0036 catches what changed in between.
				return ErrLastAdmin
			}
			return err
		}
		if s.leaveCheckTx != nil {
			if err := s.leaveCheckTx(ctx, tx, by, id, oldLeftOn); err != nil {
				return err
			}
		}
		if s.leaveTx != nil {
			if err := s.leaveTx(ctx, tx, by, id); err != nil {
				return err
			}
		}
		return s.record(ctx, tx, by, ActionLeave, id, details)
	})
	if err != nil {
		return Member{}, fmt.Errorf("members: leave %s: %w", id, err)
	}
	if s.afterLeave != nil {
		// The leaving date is stored; a failed hook must not undo or hide
		// that. The caller of the hook catches up later (vos-core: the daily
		// purge locks the account).
		if err := s.afterLeave(context.WithoutCancel(ctx), id); err != nil {
			slog.ErrorContext(ctx, "members: after-leave hook failed", "err", err)
		}
	}
	return m, nil
}

// CancelLeave removes a leaving date that lies after today, so the member
// stays without a leaving date. From the leaving day on the leaving has
// taken effect (the account is locked for good) and CancelLeave returns
// ErrAlreadyLeft. Without a leaving date it changes and records nothing. The
// hook set with SetLeaveGuard runs first, the one set with SetLeaveCheckTx
// in the transaction, the one set with SetAfterLeave does not run.
func (s *Service) CancelLeave(ctx context.Context, by audit.Actor, id string) (Member, error) {
	if err := checkActor(by); err != nil {
		return Member{}, err
	}
	if !validID(id) {
		return Member{}, ErrNotFound
	}
	if s.leaveGuard != nil {
		if err := s.leaveGuard(ctx, by, id, ""); err != nil {
			return Member{}, fmt.Errorf("members: cancel leave %s: %w", id, err)
		}
	}
	var m Member
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		m, err = scanMember(tx.QueryRowContext(ctx, selectMember+` WHERE id = ?`, id))
		if err != nil {
			return err
		}
		if m.LeftOn == "" {
			return nil
		}
		if s.Status(m) == StatusLeft {
			return ErrAlreadyLeft
		}
		oldLeftOn := m.LeftOn
		m.LeftOn = ""
		ts := s.timestamp()
		m.UpdatedAt, _ = time.Parse(time.RFC3339, ts)
		if _, err = tx.ExecContext(ctx, `UPDATE members SET left_on = NULL, updated_at = ? WHERE id = ?`, ts, id); err != nil {
			return err
		}
		if s.leaveCheckTx != nil {
			if err := s.leaveCheckTx(ctx, tx, by, id, oldLeftOn); err != nil {
				return err
			}
		}
		return s.record(ctx, tx, by, ActionLeaveCancel, id, nil)
	})
	if err != nil {
		return Member{}, fmt.Errorf("members: cancel leave %s: %w", id, err)
	}
	return m, nil
}

// PurgeExpired erases every member whose retention period has run out:
// year(left_on) + retention < current year. Each erasure is recorded in the
// audit log as proof that it was done; the hook set with SetBeforeErase
// runs first, in the same transaction. The WAL checkpoint that removes the
// erased rows from the files is the job of that hook (vos-core queues the
// erasure, package erasure). It logs only the number of erased rows.
func (s *Service) PurgeExpired(ctx context.Context) (int, error) {
	// year(left_on) + N < Y  ⇔  left_on < "(Y-N)-01-01"
	cutoff := fmt.Sprintf("%04d-01-01", s.now().Year()-s.retention)
	var n int
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		ids, err := expiredIDs(ctx, tx, cutoff)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if s.beforeErase != nil {
				if err := s.beforeErase(ctx, tx, id); err != nil {
					return fmt.Errorf("before erase: %w", err)
				}
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM members WHERE id = ?`, id); err != nil {
				return err
			}
			if err := s.record(ctx, tx, systemActor, ActionErase, id, map[string]string{"reason": EraseReasonRetention}); err != nil {
				return err
			}
		}
		n = len(ids)
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("members: purge: %w", err)
	}
	slog.InfoContext(ctx, "members purge", "erased", n)
	return n, nil
}

// EraseNow erases the member id at once, active or left, without waiting
// for the retention period: on request of the member (Art. 17 GDPR,
// reason EraseReasonRequest) or again after a restore
// (EraseReasonRestore). The hook of SetPrepareEraseNow runs first, then
// one transaction runs the hook of SetBeforeEraseNow, deletes the row and
// records member.erase with reason and by as actor. It returns what the
// hook of SetBeforeEraseNow returned, ErrNotFound for an unknown member.
func (s *Service) EraseNow(ctx context.Context, by audit.Actor, id, reason string) (string, error) {
	if err := checkActor(by); err != nil {
		return "", err
	}
	if reason != EraseReasonRequest && reason != EraseReasonRestore {
		return "", errors.New("members: erase now: unknown reason")
	}
	if !validID(id) {
		return "", ErrNotFound
	}
	if _, err := s.Get(ctx, id); err != nil {
		return "", err
	}
	if s.prepareEraseNow != nil {
		if err := s.prepareEraseNow(ctx, by, id); err != nil {
			return "", fmt.Errorf("members: erase %s: %w", id, err)
		}
	}
	var ref string
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM members WHERE id = ?`, id).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		if s.beforeEraseNow != nil {
			var err error
			if ref, err = s.beforeEraseNow(ctx, tx, by, id, reason); err != nil {
				return fmt.Errorf("before erase: %w", err)
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM members WHERE id = ?`, id); err != nil {
			return err
		}
		return s.record(ctx, tx, by, ActionErase, id, map[string]string{"reason": reason})
	})
	if err != nil {
		return "", fmt.Errorf("members: erase %s: %w", id, err)
	}
	return ref, nil
}

// ErasePreview tells what EraseNow of the member id would delete besides
// the row, ErrNotFound for an unknown member. Without the hook of
// SetErasePreview it reports nothing more.
func (s *Service) ErasePreview(ctx context.Context, id string) (ErasePreview, error) {
	if _, err := s.Get(ctx, id); err != nil {
		return ErasePreview{}, err
	}
	p := ErasePreview{Modules: []string{}}
	if s.erasePreview != nil {
		var err error
		if p, err = s.erasePreview(ctx, id); err != nil {
			return ErasePreview{}, fmt.Errorf("members: erase preview %s: %w", id, err)
		}
		if p.Modules == nil {
			p.Modules = []string{}
		}
	}
	return p, nil
}

func expiredIDs(ctx context.Context, tx *sql.Tx, cutoff string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM members WHERE left_on < ? ORDER BY id`, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// record appends an audit entry about member id inside tx, so that the
// change and its entry are committed together or not at all.
func (s *Service) record(ctx context.Context, tx *sql.Tx, by audit.Actor, action, id string, details map[string]string) error {
	_, err := s.log.AppendTx(ctx, tx, audit.Entry{
		Actor:   by,
		Action:  action,
		Target:  audit.Target{Type: TargetType, ID: id},
		Details: details,
	})
	return err
}

// checkActor rejects an actor that cannot be recorded. It is a programming
// or authorization error, not invalid input, so it is no ValidationError.
func checkActor(by audit.Actor) error {
	switch by.Type {
	case audit.ActorUser, audit.ActorModule, audit.ActorSystem:
	default:
		return errors.New("members: unknown actor type")
	}
	if by.ID == "" {
		return errors.New("members: actor id is empty")
	}
	return nil
}

var selectMember = `SELECT id, given_name, family_name, joined_on, left_on, created_at, updated_at, ` + optionalColumns + ` FROM members`

type scanner interface{ Scan(dest ...any) error }

func scanMember(sc scanner) (Member, error) {
	var m Member
	var left sql.NullString
	var created, updated string
	opt := make([]sql.NullString, len(OptionalFields))
	dest := []any{&m.ID, &m.GivenName, &m.FamilyName, &m.JoinedOn, &left, &created, &updated}
	for i := range opt {
		dest = append(dest, &opt[i])
	}
	if err := sc.Scan(dest...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Member{}, ErrNotFound
		}
		return Member{}, err
	}
	m.LeftOn = left.String
	for i, f := range OptionalFields {
		m.Details.set(f, opt[i].String)
	}
	var err error
	if m.CreatedAt, err = time.Parse(time.RFC3339, created); err != nil {
		return Member{}, fmt.Errorf("member %s: created_at: %w", m.ID, err)
	}
	if m.UpdatedAt, err = time.Parse(time.RFC3339, updated); err != nil {
		return Member{}, fmt.Errorf("member %s: updated_at: %w", m.ID, err)
	}
	return m, nil
}

// checkName trims v and records a field code if it is invalid.
func checkName(fields map[string]string, field, v string) string {
	v = strings.TrimSpace(v)
	switch {
	case v == "":
		fields[field] = CodeRequired
	case !utf8.ValidString(v) || strings.ContainsFunc(v, forbiddenRune) || !strings.ContainsFunc(v, unicode.IsLetter):
		fields[field] = CodeInvalidChars
	case utf8.RuneCountInString(v) > maxNameLen:
		fields[field] = CodeTooLong
	}
	return v
}

// forbiddenRune rejects control characters, line and paragraph separators
// and invisible format characters (category Cf: zero width space, word
// joiner, byte order mark, soft hyphen, bidirectional controls, ...), which
// could break lists or make a name look empty or like someone else's.
// Joiners (U+200C, U+200D) stay allowed; some scripts need them.
func forbiddenRune(r rune) bool {
	switch {
	case r == '\u200c', r == '\u200d':
		return false
	case unicode.IsControl(r), unicode.In(r, unicode.Zl, unicode.Zp, unicode.Cf):
		return true
	}
	return false
}

func checkDate(fields map[string]string, field, v string) {
	switch {
	case v == "":
		fields[field] = CodeRequired
	case !validDate(v):
		fields[field] = CodeInvalidDate
	}
}

// validDate accepts exactly YYYY-MM-DD with a real calendar day.
func validDate(v string) bool {
	t, err := time.Parse(time.DateOnly, v)
	return err == nil && t.Format(time.DateOnly) == v
}

// newID returns a random UUID version 4.
func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // never fails; crashes the program if the OS has no randomness
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// validID checks the shape of a UUID (lower-case hex) so malformed ids are
// answered without a query.
func validID(id string) bool {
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
