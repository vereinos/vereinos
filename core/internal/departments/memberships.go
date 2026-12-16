package departments

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/store"
)

// Status of a membership, derived from its dates, the leaving date of the
// member and today's date.
type Status string

const (
	StatusCurrent Status = "current"
	StatusFuture  Status = "future"
	StatusPast    Status = "past"
)

// Membership is one period of a member in a department. Dates are
// YYYY-MM-DD; FeeTypeID and EndedOn are "" while there is none. Status is
// computed when the row is read.
type Membership struct {
	ID           string
	MemberID     string
	DepartmentID string
	FeeTypeID    string
	StartedOn    string
	EndedOn      string
	Status       Status
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// NewMembership holds the fields for Add; FeeTypeID "" means none.
type NewMembership struct {
	DepartmentID string
	FeeTypeID    string
	StartedOn    string
}

// MembershipChanges holds the fields of a correction; nil leaves a field
// as it is. FeeTypeID pointing to "" removes the fee type, EndedOn
// pointing to "" opens the period again.
type MembershipChanges struct {
	FeeTypeID *string
	StartedOn *string
	EndedOn   *string
}

// Querier is *sql.DB or *sql.Tx.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// effectiveAt is the condition "membership dm of member m is effective on
// the day ?1": started, not ended, and the member has not
// left by then (as members.Status: the leaving day is the first day out).
const effectiveAt = `dm.started_on <= ?1 AND (dm.ended_on IS NULL OR dm.ended_on >= ?1) AND (m.left_on IS NULL OR m.left_on > ?1)`

// statusOn derives the status of a membership on day for a member who
// leaves on leftOn ("" without leaving).
func statusOn(day, started, ended, leftOn string) Status {
	switch {
	case started <= day && (ended == "" || day <= ended) && (leftOn == "" || day < leftOn):
		return StatusCurrent
	case started > day && (leftOn == "" || started < leftOn):
		return StatusFuture
	}
	return StatusPast
}

// member is what the membership checks need of a member.
type member struct {
	JoinedOn string
	LeftOn   string
}

func memberIn(ctx context.Context, q Querier, id string) (member, error) {
	var m member
	var left sql.NullString
	err := q.QueryRowContext(ctx, `SELECT joined_on, left_on FROM members WHERE id = ?`, id).Scan(&m.JoinedOn, &left)
	if errors.Is(err, sql.ErrNoRows) {
		return member{}, ErrMemberNotFound
	}
	m.LeftOn = left.String
	return m, err
}

const selectMembership = `SELECT id, member_id, department_id, fee_type_id, started_on, ended_on, created_at, updated_at FROM department_memberships`

func scanMemberships(rows *sql.Rows, day, leftOn string) ([]Membership, error) {
	defer rows.Close()
	out := []Membership{}
	for rows.Next() {
		var ms Membership
		var fee, ended sql.NullString
		var created, updated string
		if err := rows.Scan(&ms.ID, &ms.MemberID, &ms.DepartmentID, &fee, &ms.StartedOn, &ended, &created, &updated); err != nil {
			return nil, err
		}
		ms.FeeTypeID, ms.EndedOn = fee.String, ended.String
		ms.CreatedAt, _ = time.Parse(time.RFC3339, created)
		ms.UpdatedAt, _ = time.Parse(time.RFC3339, updated)
		ms.Status = statusOn(day, ms.StartedOn, ms.EndedOn, leftOn)
		out = append(out, ms)
	}
	return out, rows.Err()
}

// membershipsOf returns all memberships of a member, by start.
func membershipsOf(ctx context.Context, q Querier, memberID, day, leftOn string) ([]Membership, error) {
	rows, err := q.QueryContext(ctx, selectMembership+` WHERE member_id = ? ORDER BY started_on, department_id, id`, memberID)
	if err != nil {
		return nil, err
	}
	return scanMemberships(rows, day, leftOn)
}

// membershipIn reads one membership bound to its member: a membership of
// another member is ErrNotFound. Writers pass "" for day and leftOn: they
// need the row, not its status, which changeMemberships computes after
// the write.
func membershipIn(ctx context.Context, q Querier, id, memberID, day, leftOn string) (Membership, error) {
	rows, err := q.QueryContext(ctx, selectMembership+` WHERE id = ? AND member_id = ?`, id, memberID)
	if err != nil {
		return Membership{}, err
	}
	ms, err := scanMemberships(rows, day, leftOn)
	if err != nil {
		return Membership{}, err
	}
	if len(ms) == 0 {
		return Membership{}, ErrNotFound
	}
	return ms[0], nil
}

// Memberships returns all memberships of the member memberID, by start;
// ErrMemberNotFound if there is no such member.
func (s *Service) Memberships(ctx context.Context, memberID string) ([]Membership, error) {
	if !ValidID(memberID) {
		return nil, ErrMemberNotFound
	}
	db := s.st.DB()
	m, err := memberIn(ctx, db, memberID)
	if err != nil {
		return nil, fmt.Errorf("departments: memberships of a member: %w", err)
	}
	out, err := membershipsOf(ctx, db, memberID, s.today(), m.LeftOn)
	if err != nil {
		return nil, fmt.Errorf("departments: memberships of a member: %w", err)
	}
	return out, nil
}

// membershipWrite is what changeMemberships hands its function.
type membershipWrite struct {
	tx     *sql.Tx
	member member
	before []Membership
	ts     string
}

// changeMemberships is the one way to write memberships. fn runs in a
// transaction with the member and all its memberships before; it writes
// and returns the audit action and details, action "" when nothing
// changed. Afterwards the limit is checked, the membership guard runs with
// before and after, and the entry is recorded, all in the transaction.
func (s *Service) changeMemberships(ctx context.Context, by audit.Actor, memberID string, fn func(w membershipWrite) (string, map[string]string, error)) ([]Membership, error) {
	if err := checkActor(by); err != nil {
		return nil, err
	}
	if !ValidID(memberID) {
		return nil, ErrMemberNotFound
	}
	var after []Membership
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		after, err = s.changeMembershipsTx(ctx, tx, by, memberID, fn)
		return err
	})
	if err != nil {
		return nil, err
	}
	return after, nil
}

// changeMembershipsTx is changeMemberships in the transaction tx of the
// caller, which commits or rolls back.
func (s *Service) changeMembershipsTx(ctx context.Context, tx *sql.Tx, by audit.Actor, memberID string, fn func(w membershipWrite) (string, map[string]string, error)) ([]Membership, error) {
	today := s.today()
	m, err := memberIn(ctx, tx, memberID)
	if err != nil {
		return nil, err
	}
	before, err := membershipsOf(ctx, tx, memberID, today, m.LeftOn)
	if err != nil {
		return nil, err
	}
	action, details, err := fn(membershipWrite{tx: tx, member: m, before: before, ts: s.timestamp()})
	if err != nil {
		return nil, mapTrigger(err)
	}
	if action == "" {
		return before, nil
	}
	after, err := membershipsOf(ctx, tx, memberID, today, m.LeftOn)
	if err != nil {
		return nil, err
	}
	if len(after) > MaxMemberships {
		return nil, &ValidationError{Fields: map[string]string{"memberships": CodeTooMany}}
	}
	if s.membershipGuard != nil {
		if err := s.membershipGuard(ctx, tx, by.ID, memberID, before, after); err != nil {
			return nil, fmt.Errorf("membership guard: %w", err)
		}
	}
	if err := s.record(ctx, tx, by, action, TargetMember, memberID, details); err != nil {
		return nil, err
	}
	return after, nil
}

// mapTrigger turns the messages of the triggers of migration 0040 into
// field codes; the service checks the same before, so they only show
// what changed in between or a mistake in the checks.
func mapTrigger(err error) error {
	switch {
	case store.IsFeeTypeOfOtherDepartment(err):
		return &ValidationError{Fields: map[string]string{"fee_type_id": CodeOtherDepartment}}
	case store.IsMembershipBeforeJoined(err):
		return &ValidationError{Fields: map[string]string{"started_on": CodeBeforeJoined}}
	case store.IsMembershipOverlap(err):
		return &ValidationError{Fields: map[string]string{"started_on": CodeOverlap}}
	}
	return err
}

// checkFeeType checks that fee is a fee type of department. A fee type of
// a department outside sc answers like one that does not exist, so its
// id gives nothing away.
func checkFeeType(ctx context.Context, tx *sql.Tx, sc access.Scope, fields map[string]string, fee, department string) error {
	if fee == "" {
		return nil
	}
	if !ValidID(fee) {
		fields["fee_type_id"] = CodeUnknown
		return nil
	}
	f, err := feeTypeIn(ctx, tx, fee)
	switch {
	case errors.Is(err, ErrNotFound):
		fields["fee_type_id"] = CodeUnknown
	case err != nil:
		return err
	case !sc.Has(f.DepartmentID):
		fields["fee_type_id"] = CodeUnknown
	case f.DepartmentID != department:
		fields["fee_type_id"] = CodeOtherDepartment
	}
	return nil
}

// checkPeriod checks the period of ms against the member and the other
// memberships of the member in the same department; field is where an
// overlap is reported.
func checkPeriod(fields map[string]string, m member, ms Membership, others []Membership, field string) {
	switch {
	case ms.StartedOn < m.JoinedOn:
		fields["started_on"] = CodeBeforeJoined
	case m.LeftOn != "" && ms.StartedOn >= m.LeftOn:
		fields["started_on"] = CodeAfterLeft
	}
	if ms.EndedOn != "" && ms.EndedOn < ms.StartedOn {
		fields["ended_on"] = CodeBeforeStart
	}
	if len(fields) > 0 {
		return
	}
	for _, o := range others {
		if o.ID != ms.ID && o.DepartmentID == ms.DepartmentID && overlaps(ms, o) {
			fields[field] = CodeOverlap
			return
		}
	}
}

func overlaps(a, b Membership) bool {
	end := func(v string) string {
		if v == "" {
			return "9999-12-31"
		}
		return v
	}
	return a.StartedOn <= end(b.EndedOn) && b.StartedOn <= end(a.EndedOn)
}

// Add gives the member memberID a membership in a department from
// StartedOn on, open-ended. With a scope that is not club-wide the member
// must already be in it (duty a, else ErrMemberNotFound) and the
// department must lie in it (else department_id unknown), both checked in
// the writing transaction.
func (s *Service) Add(ctx context.Context, by audit.Actor, sc access.Scope, memberID string, nm NewMembership) (Membership, error) {
	if err := checkNew(nm); err != nil {
		return Membership{}, fmt.Errorf("departments: add membership: %w", err)
	}
	ms := Membership{ID: NewID(), MemberID: memberID, DepartmentID: nm.DepartmentID, FeeTypeID: nm.FeeTypeID, StartedOn: nm.StartedOn}
	add := s.add(ctx, ms, false, sc)
	after, err := s.changeMemberships(ctx, by, memberID, func(w membershipWrite) (string, map[string]string, error) {
		if err := s.inScope(ctx, w, memberID, sc); err != nil {
			return "", nil, err
		}
		return add(w)
	})
	if err != nil {
		return Membership{}, fmt.Errorf("departments: add membership: %w", err)
	}
	return find(after, ms.ID), nil
}

// AddTx is Add in the transaction tx of the caller, for the import of the
// member list, which writes members and memberships all or none. With
// onlyIfNone it adds nothing when the member has any membership in the
// department, ended or not, and reports whether it added one.
func (s *Service) AddTx(ctx context.Context, tx *sql.Tx, by audit.Actor, memberID string, nm NewMembership, onlyIfNone bool) (bool, error) {
	if err := checkActor(by); err != nil {
		return false, err
	}
	if !ValidID(memberID) {
		return false, ErrMemberNotFound
	}
	if err := checkNew(nm); err != nil {
		return false, fmt.Errorf("departments: add membership: %w", err)
	}
	ms := Membership{ID: NewID(), MemberID: memberID, DepartmentID: nm.DepartmentID, FeeTypeID: nm.FeeTypeID, StartedOn: nm.StartedOn}
	after, err := s.changeMembershipsTx(ctx, tx, by, memberID, s.add(ctx, ms, onlyIfNone, access.Scope{All: true}))
	if err != nil {
		return false, fmt.Errorf("departments: add membership: %w", err)
	}
	return find(after, ms.ID).ID != "", nil
}

// AddNewTx is AddTx for "new member with a department": the member
// memberID was created in tx just now and gets its first membership. A
// new member is in no scope yet, so with a scope only the department must
// lie in it (else department_id unknown, duty a). A member that has a
// membership already is refused as unknown: this is no way to pull an
// existing member into a scope.
func (s *Service) AddNewTx(ctx context.Context, tx *sql.Tx, by audit.Actor, sc access.Scope, memberID string, nm NewMembership) (Membership, error) {
	if err := checkActor(by); err != nil {
		return Membership{}, err
	}
	if !ValidID(memberID) {
		return Membership{}, ErrMemberNotFound
	}
	if err := checkNew(nm); err != nil {
		return Membership{}, fmt.Errorf("departments: add membership: %w", err)
	}
	ms := Membership{ID: NewID(), MemberID: memberID, DepartmentID: nm.DepartmentID, FeeTypeID: nm.FeeTypeID, StartedOn: nm.StartedOn}
	add := s.add(ctx, ms, false, sc)
	after, err := s.changeMembershipsTx(ctx, tx, by, memberID, func(w membershipWrite) (string, map[string]string, error) {
		if len(w.before) > 0 {
			return "", nil, ErrMemberNotFound
		}
		return add(w)
	})
	if err != nil {
		return Membership{}, fmt.Errorf("departments: add membership: %w", err)
	}
	return find(after, ms.ID), nil
}

// checkNew checks the fields of nm that need no transaction.
func checkNew(nm NewMembership) error {
	fields := map[string]string{}
	switch {
	case nm.DepartmentID == "":
		fields["department_id"] = CodeRequired
	case !ValidID(nm.DepartmentID):
		fields["department_id"] = CodeUnknown
	}
	checkDate(fields, "started_on", nm.StartedOn)
	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
}

// add returns the write of Add for changeMemberships.
// A department outside sc answers like one that does not exist.
func (s *Service) add(ctx context.Context, ms Membership, onlyIfNone bool, sc access.Scope) func(w membershipWrite) (string, map[string]string, error) {
	return func(w membershipWrite) (string, map[string]string, error) {
		if !sc.Has(ms.DepartmentID) {
			return "", nil, &ValidationError{Fields: map[string]string{"department_id": CodeUnknown}}
		}
		if onlyIfNone && slices.ContainsFunc(w.before, func(o Membership) bool { return o.DepartmentID == ms.DepartmentID }) {
			return "", nil, nil
		}
		var exists bool
		if err := w.tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM departments WHERE id = ?)`, ms.DepartmentID).Scan(&exists); err != nil {
			return "", nil, err
		}
		if !exists {
			return "", nil, &ValidationError{Fields: map[string]string{"department_id": CodeUnknown}}
		}
		fields := map[string]string{}
		if err := checkFeeType(ctx, w.tx, sc, fields, ms.FeeTypeID, ms.DepartmentID); err != nil {
			return "", nil, err
		}
		checkPeriod(fields, w.member, ms, w.before, "started_on")
		if len(fields) > 0 {
			return "", nil, &ValidationError{Fields: fields}
		}
		if _, err := w.tx.ExecContext(ctx, `INSERT INTO department_memberships (id, member_id, department_id, fee_type_id, started_on, ended_on, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, NULL, ?, ?)`, ms.ID, ms.MemberID, ms.DepartmentID, nullable(ms.FeeTypeID), ms.StartedOn, w.ts, w.ts); err != nil {
			return "", nil, err
		}
		changed := []string{"department_id", "started_on"}
		if ms.FeeTypeID != "" {
			changed = []string{"department_id", "fee_type_id", "started_on"}
		}
		return ActionMembershipAdd, map[string]string{"department": ms.DepartmentID, "membership": ms.ID, "fields": strings.Join(changed, ",")}, nil
	}
}

// UpdateMembership corrects fee type, start or end of the membership id
// of the member memberID. If nothing changes, it writes and records
// nothing. With a scope that is not club-wide the member must be in it
// (duty a) and the membership must lie in it (duty b), else
// ErrMemberNotFound or ErrNotFound, checked in the writing transaction.
func (s *Service) UpdateMembership(ctx context.Context, by audit.Actor, sc access.Scope, memberID, id string, c MembershipChanges) (Membership, error) {
	fields := map[string]string{}
	if c.StartedOn != nil {
		checkDate(fields, "started_on", *c.StartedOn)
	}
	if c.EndedOn != nil && *c.EndedOn != "" {
		checkDate(fields, "ended_on", *c.EndedOn)
	}
	if len(fields) > 0 {
		return Membership{}, &ValidationError{Fields: fields}
	}
	if !ValidID(id) {
		return Membership{}, ErrNotFound
	}
	after, err := s.changeMemberships(ctx, by, memberID, func(w membershipWrite) (string, map[string]string, error) {
		if err := s.inScope(ctx, w, memberID, sc); err != nil {
			return "", nil, err
		}
		ms, err := scopedMembership(ctx, w.tx, id, memberID, sc)
		if err != nil {
			return "", nil, err
		}
		var changed []string
		set := func(field string, dst *string, v *string) {
			if v != nil && *v != *dst {
				*dst = *v
				changed = append(changed, field)
			}
		}
		set("fee_type_id", &ms.FeeTypeID, c.FeeTypeID)
		set("started_on", &ms.StartedOn, c.StartedOn)
		set("ended_on", &ms.EndedOn, c.EndedOn)
		if len(changed) == 0 {
			return "", nil, nil
		}
		fields := map[string]string{}
		if c.FeeTypeID != nil {
			if err := checkFeeType(ctx, w.tx, sc, fields, ms.FeeTypeID, ms.DepartmentID); err != nil {
				return "", nil, err
			}
		}
		overlapField := "ended_on"
		if slices.Contains(changed, "started_on") {
			overlapField = "started_on"
		}
		checkPeriod(fields, w.member, ms, w.before, overlapField)
		if len(fields) > 0 {
			return "", nil, &ValidationError{Fields: fields}
		}
		if _, err := w.tx.ExecContext(ctx, `UPDATE department_memberships SET fee_type_id = ?, started_on = ?, ended_on = ?, updated_at = ? WHERE id = ? AND member_id = ?`,
			nullable(ms.FeeTypeID), ms.StartedOn, nullable(ms.EndedOn), w.ts, id, memberID); err != nil {
			return "", nil, err
		}
		return ActionMembershipUpdate, map[string]string{"department": ms.DepartmentID, "membership": id, "fields": strings.Join(changed, ",")}, nil
	})
	if err != nil {
		return Membership{}, fmt.Errorf("departments: update membership %s: %w", id, err)
	}
	return find(after, id), nil
}

// RemoveMembership deletes the membership id of the member memberID, an
// entry made by mistake. A membership that ended is ended, not removed.
// sc limits it as in UpdateMembership.
func (s *Service) RemoveMembership(ctx context.Context, by audit.Actor, sc access.Scope, memberID, id string) error {
	if !ValidID(id) {
		return ErrNotFound
	}
	_, err := s.changeMemberships(ctx, by, memberID, func(w membershipWrite) (string, map[string]string, error) {
		if err := s.inScope(ctx, w, memberID, sc); err != nil {
			return "", nil, err
		}
		ms, err := scopedMembership(ctx, w.tx, id, memberID, sc)
		if err != nil {
			return "", nil, err
		}
		if _, err := w.tx.ExecContext(ctx, `DELETE FROM department_memberships WHERE id = ? AND member_id = ?`, id, memberID); err != nil {
			return "", nil, err
		}
		return ActionMembershipRemove, map[string]string{"department": ms.DepartmentID, "membership": id}, nil
	})
	if err != nil {
		return fmt.Errorf("departments: remove membership %s: %w", id, err)
	}
	return nil
}

// ChangeFee switches the membership id of the member memberID to the fee
// type feeTypeID from the day on: the membership ends the day before, a
// new one of the same department starts on with the new fee type and the
// old end. Both happen in one transaction with one audit entry. It returns
// the new membership. sc limits it as in UpdateMembership.
func (s *Service) ChangeFee(ctx context.Context, by audit.Actor, sc access.Scope, memberID, id, feeTypeID, on string) (Membership, error) {
	fields := map[string]string{}
	switch {
	case feeTypeID == "":
		fields["fee_type_id"] = CodeRequired
	case !ValidID(feeTypeID):
		fields["fee_type_id"] = CodeUnknown
	}
	checkDate(fields, "on", on)
	if len(fields) > 0 {
		return Membership{}, &ValidationError{Fields: fields}
	}
	if !ValidID(id) {
		return Membership{}, ErrNotFound
	}
	succID := NewID()
	after, err := s.changeMemberships(ctx, by, memberID, func(w membershipWrite) (string, map[string]string, error) {
		if err := s.inScope(ctx, w, memberID, sc); err != nil {
			return "", nil, err
		}
		old, err := scopedMembership(ctx, w.tx, id, memberID, sc)
		if err != nil {
			return "", nil, err
		}
		fields := map[string]string{}
		if err := checkFeeType(ctx, w.tx, sc, fields, feeTypeID, old.DepartmentID); err != nil {
			return "", nil, err
		}
		switch {
		case on <= old.StartedOn:
			fields["on"] = CodeBeforeStart
		case old.EndedOn != "" && on > old.EndedOn:
			fields["on"] = CodeAfterEnd
		case w.member.LeftOn != "" && on >= w.member.LeftOn:
			fields["on"] = CodeAfterLeft
		}
		if len(fields) > 0 {
			return "", nil, &ValidationError{Fields: fields}
		}
		day, _ := time.Parse(time.DateOnly, on)
		if _, err := w.tx.ExecContext(ctx, `UPDATE department_memberships SET ended_on = ?, updated_at = ? WHERE id = ? AND member_id = ?`,
			day.AddDate(0, 0, -1).Format(time.DateOnly), w.ts, id, memberID); err != nil {
			return "", nil, err
		}
		if _, err := w.tx.ExecContext(ctx, `INSERT INTO department_memberships (id, member_id, department_id, fee_type_id, started_on, ended_on, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, succID, memberID, old.DepartmentID, feeTypeID, on, nullable(old.EndedOn), w.ts, w.ts); err != nil {
			return "", nil, err
		}
		return ActionFeeChange, map[string]string{"department": old.DepartmentID, "membership": id, "successor": succID, "fields": "fee_type_id"}, nil
	})
	if err != nil {
		return Membership{}, fmt.Errorf("departments: change fee of membership %s: %w", id, err)
	}
	return find(after, succID), nil
}

func find(ms []Membership, id string) Membership {
	for _, m := range ms {
		if m.ID == id {
			return m
		}
	}
	return Membership{}
}

// PurgeExpired deletes the ended memberships of active members whose
// retention period has run out: year(ended_on) + retention < current
// year. Memberships of members who left go with the member
// (members.Service.PurgeExpired, cascade). Each deletion is recorded as
// member.department_remove with reason retention. The membership guard
// does not run: an ended period grants nothing. It logs only the number.
func (s *Service) PurgeExpired(ctx context.Context) (int, error) {
	cutoff := fmt.Sprintf("%04d-01-01", s.now().Year()-s.retention)
	today := s.today()
	var n int
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT dm.id, dm.member_id, dm.department_id FROM department_memberships dm JOIN members m ON m.id = dm.member_id
			WHERE dm.ended_on < ? AND (m.left_on IS NULL OR m.left_on > ?) ORDER BY dm.id`, cutoff, today)
		if err != nil {
			return err
		}
		type row struct{ id, member, department string }
		var expired []row
		for rows.Next() {
			var r row
			if err := rows.Scan(&r.id, &r.member, &r.department); err != nil {
				rows.Close()
				return err
			}
			expired = append(expired, r)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, r := range expired {
			if _, err := tx.ExecContext(ctx, `DELETE FROM department_memberships WHERE id = ?`, r.id); err != nil {
				return err
			}
			if err := s.record(ctx, tx, systemActor, ActionMembershipRemove, TargetMember, r.member,
				map[string]string{"department": r.department, "membership": r.id, "reason": ReasonRetention}); err != nil {
				return err
			}
		}
		n = len(expired)
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("departments: purge: %w", err)
	}
	slog.InfoContext(ctx, "department memberships purge", "erased", n)
	return n, nil
}

// MemberIDs returns the members with a membership effective today in the
// department id or, with subtree, in it or one of its sub-departments.
// ErrNotFound if there is no such department.
func (s *Service) MemberIDs(ctx context.Context, id string, subtree bool) ([]string, error) {
	if !ValidID(id) {
		return nil, ErrNotFound
	}
	db := s.st.DB()
	ids := []string{id}
	if subtree {
		var err error
		if ids, err = Subtree(ctx, db, id); err != nil {
			return nil, err
		}
	} else {
		var exists bool
		if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM departments WHERE id = ?)`, id).Scan(&exists); err != nil {
			return nil, fmt.Errorf("departments: members of %s: %w", id, err)
		}
		if !exists {
			return nil, ErrNotFound
		}
	}
	return MembersIn(ctx, db, ids, nil, s.today())
}

// Subtree returns id and the ids of all its sub-departments; ErrNotFound
// if there is no department id.
func Subtree(ctx context.Context, q Querier, id string) ([]string, error) {
	rows, err := q.QueryContext(ctx, `WITH RECURSIVE sub(id) AS (
			SELECT id FROM departments WHERE id = ?
			UNION SELECT d.id FROM departments d JOIN sub ON d.parent_id = sub.id)
		SELECT id FROM sub ORDER BY id`, id)
	if err != nil {
		return nil, fmt.Errorf("departments: subtree of %s: %w", id, err)
	}
	ids, err := scanIDs(rows)
	if err != nil {
		return nil, fmt.Errorf("departments: subtree of %s: %w", id, err)
	}
	if len(ids) == 0 {
		return nil, ErrNotFound
	}
	return ids, nil
}

// Ancestors returns id and the departments above it, from id up to the
// top; ErrNotFound if there is no department id.
func Ancestors(ctx context.Context, q Querier, id string) ([]string, error) {
	rows, err := q.QueryContext(ctx, `WITH RECURSIVE up(id, parent_id, n) AS (
			SELECT id, parent_id, 0 FROM departments WHERE id = ?
			UNION ALL SELECT d.id, d.parent_id, up.n + 1 FROM departments d JOIN up ON d.id = up.parent_id WHERE up.n < ?)
		SELECT id FROM up ORDER BY n`, id, MaxDepartments)
	if err != nil {
		return nil, fmt.Errorf("departments: ancestors of %s: %w", id, err)
	}
	ids, err := scanIDs(rows)
	if err != nil {
		return nil, fmt.Errorf("departments: ancestors of %s: %w", id, err)
	}
	if len(ids) == 0 {
		return nil, ErrNotFound
	}
	return ids, nil
}

// MembersIn returns the members with a membership effective on day
// (YYYY-MM-DD) in one of the departments deptIDs, with one of the fee
// types feeTypeIDs unless that is empty; sorted, once each.
func MembersIn(ctx context.Context, q Querier, deptIDs, feeTypeIDs []string, day string) ([]string, error) {
	return membersWhere(ctx, q, effectiveAt, deptIDs, feeTypeIDs, day)
}

// effectiveFrom is the condition "membership dm of member m is effective
// on some day from ?1 on": not ended before ?1, and it starts before the
// member leaves, who has not left by ?1.
const effectiveFrom = `(dm.ended_on IS NULL OR dm.ended_on >= ?1) AND (m.left_on IS NULL OR (m.left_on > ?1 AND dm.started_on < m.left_on))`

// MembersFrom is MembersIn for any day from day on instead of day alone:
// the members a rule over these departments reaches today or later (part 3,
// rights through groups).
func MembersFrom(ctx context.Context, q Querier, deptIDs, feeTypeIDs []string, day string) ([]string, error) {
	return membersWhere(ctx, q, effectiveFrom, deptIDs, feeTypeIDs, day)
}

// MembersInScope returns the members a scope over the departments deptIDs
// (sub-departments already included) covers on day (YYYY-MM-DD): those with
// a membership there effective on day or later, who have not left by day
// (docs/konzept-vereinsstruktur.md, E6). Past members and members with
// ended memberships only are outside; sorted, once each.
func MembersInScope(ctx context.Context, q Querier, deptIDs []string, day string) ([]string, error) {
	return membersWhere(ctx, q, effectiveFrom, deptIDs, nil, day)
}

// MembersInScope is MembersInScope on today.
func (s *Service) MembersInScope(ctx context.Context, deptIDs []string) ([]string, error) {
	return MembersInScope(ctx, s.st.DB(), deptIDs, s.today())
}

// MemberScope tells, in one query in q (*sql.DB or the writing *sql.Tx),
// how the member memberID stands to a scope over the departments deptIDs
// (sub-departments already included) on day (YYYY-MM-DD). in: the scope
// covers the member as MembersInScope does. outside: some membership of
// the member, an ended one included, lies in a department outside deptIDs;
// such a member is not only in the scope (duty c). A member that does not
// exist is neither.
func MemberScope(ctx context.Context, q Querier, memberID string, deptIDs []string, day string) (in, outside bool, err error) {
	depts, err := json.Marshal(nonNil(deptIDs))
	if err != nil {
		return false, false, err
	}
	err = q.QueryRowContext(ctx, `SELECT
		EXISTS (SELECT 1 FROM department_memberships dm JOIN members m ON m.id = dm.member_id
			WHERE `+effectiveFrom+` AND dm.member_id = ?3 AND dm.department_id IN (SELECT value FROM json_each(?2))),
		EXISTS (SELECT 1 FROM department_memberships dm
			WHERE dm.member_id = ?3 AND dm.department_id NOT IN (SELECT value FROM json_each(?2)))`,
		day, string(depts), memberID).Scan(&in, &outside)
	if err != nil {
		return false, false, fmt.Errorf("departments: scope of a member: %w", err)
	}
	return in, outside, nil
}

// MemberScope is MemberScope on today in the database.
func (s *Service) MemberScope(ctx context.Context, memberID string, deptIDs []string) (in, outside bool, err error) {
	return MemberScope(ctx, s.st.DB(), memberID, deptIDs, s.today())
}

// inScope checks duty (a) in the writing transaction: with a scope, the
// member must already be in it, otherwise it answers like a member that
// does not exist. Club-wide it checks nothing.
func (s *Service) inScope(ctx context.Context, w membershipWrite, memberID string, sc access.Scope) error {
	if sc.All {
		return nil
	}
	in, _, err := MemberScope(ctx, w.tx, memberID, sc.Departments, s.today())
	if err != nil {
		return err
	}
	if !in {
		return ErrMemberNotFound
	}
	return nil
}

// scopedMembership loads the membership id of the member memberID in the
// writing transaction (duty b): bound to its member, and with a scope only
// if its department lies in it; otherwise ErrNotFound, as for one that
// does not exist.
func scopedMembership(ctx context.Context, tx *sql.Tx, id, memberID string, sc access.Scope) (Membership, error) {
	ms, err := membershipIn(ctx, tx, id, memberID, "", "")
	if err != nil {
		return Membership{}, err
	}
	if !sc.Has(ms.DepartmentID) {
		return Membership{}, ErrNotFound
	}
	return ms, nil
}

func membersWhere(ctx context.Context, q Querier, cond string, deptIDs, feeTypeIDs []string, day string) ([]string, error) {
	depts, err := json.Marshal(nonNil(deptIDs))
	if err != nil {
		return nil, err
	}
	query := `SELECT DISTINCT dm.member_id FROM department_memberships dm JOIN members m ON m.id = dm.member_id
		WHERE ` + cond + ` AND dm.department_id IN (SELECT value FROM json_each(?2))`
	args := []any{day, string(depts)}
	if len(feeTypeIDs) > 0 {
		fees, err := json.Marshal(feeTypeIDs)
		if err != nil {
			return nil, err
		}
		query += ` AND dm.fee_type_id IN (SELECT value FROM json_each(?3))`
		args = append(args, string(fees))
	}
	rows, err := q.QueryContext(ctx, query+` ORDER BY dm.member_id`, args...)
	if err != nil {
		return nil, fmt.Errorf("departments: members in: %w", err)
	}
	ids, err := scanIDs(rows)
	if err != nil {
		return nil, fmt.Errorf("departments: members in: %w", err)
	}
	return ids, nil
}

// MembershipsIn returns all memberships of the member memberID in q
// (*sql.DB or *sql.Tx), by start, without status: the guards of part 3
// derive the days themselves. A member that does not exist has none.
func MembershipsIn(ctx context.Context, q Querier, memberID string) ([]Membership, error) {
	ms, err := membershipsOf(ctx, q, memberID, "", "")
	if err != nil {
		return nil, fmt.Errorf("departments: memberships of a member: %w", err)
	}
	return ms, nil
}

// DepartmentsOf returns the departments the member memberID is in on day
// (YYYY-MM-DD), sorted, once each.
func DepartmentsOf(ctx context.Context, q Querier, memberID, day string) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT dm.department_id FROM department_memberships dm JOIN members m ON m.id = dm.member_id
		WHERE `+effectiveAt+` AND dm.member_id = ?2 ORDER BY dm.department_id`, day, memberID)
	if err != nil {
		return nil, fmt.Errorf("departments: departments of %s: %w", memberID, err)
	}
	ids, err := scanIDs(rows)
	if err != nil {
		return nil, fmt.Errorf("departments: departments of %s: %w", memberID, err)
	}
	return ids, nil
}

// DepartmentsOfMembers returns per member of memberIDs the departments it
// is in on day (YYYY-MM-DD), sorted, once each, in one query; members
// without one are left out.
func DepartmentsOfMembers(ctx context.Context, q Querier, memberIDs []string, day string) (map[string][]string, error) {
	ids, err := json.Marshal(nonNil(memberIDs))
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT dm.member_id, dm.department_id FROM department_memberships dm JOIN members m ON m.id = dm.member_id
		WHERE `+effectiveAt+` AND dm.member_id IN (SELECT value FROM json_each(?2)) ORDER BY 1, 2`, day, string(ids))
	if err != nil {
		return nil, fmt.Errorf("departments: departments of members: %w", err)
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var member, dept string
		if err := rows.Scan(&member, &dept); err != nil {
			return nil, fmt.Errorf("departments: departments of members: %w", err)
		}
		out[member] = append(out[member], dept)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("departments: departments of members: %w", err)
	}
	return out, nil
}

// DepartmentsOfMembers is DepartmentsOfMembers on today.
func (s *Service) DepartmentsOfMembers(ctx context.Context, memberIDs []string) (map[string][]string, error) {
	return DepartmentsOfMembers(ctx, s.st.DB(), memberIDs, s.today())
}

// Placement is a department of a member on a day, with the fee type of the
// membership there ("" without one).
type Placement struct {
	DepartmentID string
	FeeTypeID    string
}

// PlacementsOf returns the departments the member memberID is in on day
// (YYYY-MM-DD) with their fee types, sorted by department.
func PlacementsOf(ctx context.Context, q Querier, memberID, day string) ([]Placement, error) {
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT dm.department_id, coalesce(dm.fee_type_id, '') FROM department_memberships dm JOIN members m ON m.id = dm.member_id
		WHERE `+effectiveAt+` AND dm.member_id = ?2 ORDER BY 1, 2`, day, memberID)
	if err != nil {
		return nil, fmt.Errorf("departments: placements of %s: %w", memberID, err)
	}
	defer rows.Close()
	out := []Placement{}
	for rows.Next() {
		var p Placement
		if err := rows.Scan(&p.DepartmentID, &p.FeeTypeID); err != nil {
			return nil, fmt.Errorf("departments: placements of %s: %w", memberID, err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("departments: placements of %s: %w", memberID, err)
	}
	return out, nil
}

// PlacementsOfMembers is PlacementsOf for many members in one query: the
// placements per member on day, members without any left out.
func PlacementsOfMembers(ctx context.Context, q Querier, memberIDs []string, day string) (map[string][]Placement, error) {
	ids, err := json.Marshal(nonNil(memberIDs))
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT dm.member_id, dm.department_id, coalesce(dm.fee_type_id, '') FROM department_memberships dm JOIN members m ON m.id = dm.member_id
		WHERE `+effectiveAt+` AND dm.member_id IN (SELECT value FROM json_each(?2)) ORDER BY 1, 2, 3`, day, string(ids))
	if err != nil {
		return nil, fmt.Errorf("departments: placements: %w", err)
	}
	defer rows.Close()
	out := map[string][]Placement{}
	for rows.Next() {
		var member string
		var p Placement
		if err := rows.Scan(&member, &p.DepartmentID, &p.FeeTypeID); err != nil {
			return nil, fmt.Errorf("departments: placements: %w", err)
		}
		out[member] = append(out[member], p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("departments: placements: %w", err)
	}
	return out, nil
}

func scanIDs(rows *sql.Rows) ([]string, error) {
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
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
