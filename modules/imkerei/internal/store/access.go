package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Role is what an actor may do in an apiary (ApiaryRole of Stockkarte).
type Role string

// The roles. The owner is apiaries.owner_sub; helpers have a row in
// apiary_members with EDITOR or VIEWER.
const (
	RoleOwner  Role = "OWNER"
	RoleEditor Role = "EDITOR"
	RoleViewer Role = "VIEWER"
)

var roleRank = map[Role]int{RoleViewer: 1, RoleEditor: 2, RoleOwner: 3}

// allows reports whether r is at least need.
func (r Role) allows(need Role) bool { return roleRank[r] >= roleRank[need] }

// Actor is who asks: the pairwise subject of the session and whether
// shares count. Shares count only while the member directory of the core
// is fresh (package directory); without it only owners reach their own
// apiaries. SharesOnly leaves out the own apiaries: an account that acts
// by the right imkerei.helfen alone reaches only what is shared with it.
type Actor struct {
	Sub        string
	Shares     bool
	SharesOnly bool
}

// Owner is an actor for which only its own apiaries count.
func Owner(sub string) Actor { return Actor{Sub: sub} }

// args returns the named arguments :sub, :shares and :owned of
// accessCTE, then more.
func (a Actor) args(more ...any) []any {
	shares, owned := 0, 1
	if a.Shares {
		shares = 1
	}
	if a.SharesOnly {
		owned = 0
	}
	return append([]any{sql.Named("sub", a.Sub), sql.Named("shares", shares), sql.Named("owned", owned)}, more...)
}

// accessCTE is the table access(apiary_id, role) of the apiaries the actor
// reaches: its own unless SharesOnly, and those shared with it when shares
// count and its subject is in the directory (missing_since IS NULL). Every
// query of apiaries, hives and members goes through it.
const accessCTE = `WITH access (apiary_id, role) AS (
	SELECT id, 'OWNER' FROM apiaries WHERE :owned = 1 AND owner_sub = :sub
	UNION ALL
	SELECT m.apiary_id, m.role FROM apiary_members m JOIN apiaries o ON o.id = m.apiary_id
	WHERE :shares = 1 AND m.member_sub = :sub AND m.missing_since IS NULL AND o.owner_sub <> :sub
) `

// ErrForbidden means the actor reaches the apiary, but its role does not
// allow the change. Errors of this kind are *ForbiddenError.
var ErrForbidden = errors.New("store: role does not allow this")

// ForbiddenError names the role the actor has.
type ForbiddenError struct{ Role Role }

func (e *ForbiddenError) Error() string {
	return fmt.Sprintf("store: role %s does not allow this", e.Role)
}

// Is makes errors.Is(err, ErrForbidden) true.
func (e *ForbiddenError) Is(target error) bool { return target == ErrForbidden }

// requireRole returns the role of actor in apiary id: ErrNotFound if the
// actor does not reach it, a *ForbiddenError if the role is below need.
func requireRole(ctx context.Context, q querier, actor Actor, id string, need Role) (Role, error) {
	var role Role
	err := q.QueryRowContext(ctx, accessCTE+`SELECT role FROM access WHERE apiary_id = :id`, actor.args(sql.Named("id", id))...).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("store: role: %w", err)
	}
	if !role.allows(need) {
		return role, &ForbiddenError{Role: role}
	}
	return role, nil
}

// Role returns the role of actor in apiary id, or ErrNotFound.
func (s *Store) Role(ctx context.Context, actor Actor, id string) (Role, error) {
	return requireRole(ctx, s.db, actor, id, RoleViewer)
}

// keeperFor returns the subject of the keeper of apiary id if the role
// of actor there is at least need, "" if it is below (a helper who may
// not write uses nothing of the keeper's), and the role of actor there;
// ErrNotFound if the actor does not reach the apiary.
func keeperFor(ctx context.Context, q querier, actor Actor, id string, need Role) (string, Role, error) {
	var owner string
	var role Role
	err := q.QueryRowContext(ctx, accessCTE+`SELECT a.owner_sub, x.role FROM apiaries a JOIN access x ON x.apiary_id = a.id WHERE a.id = :id`,
		actor.args(sql.Named("id", id))...).Scan(&owner, &role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrNotFound
	}
	if err != nil {
		return "", "", fmt.Errorf("store: keeper: %w", err)
	}
	if !role.allows(need) {
		return "", role, nil
	}
	return owner, role, nil
}
