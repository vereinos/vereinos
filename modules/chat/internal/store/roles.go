package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"
)

// ErrRoleBound refuses adding, removing and leaving by hand in a role
// group: its members follow the role.
var ErrRoleBound = errors.New("store: members follow the role")

// RoleTakenError means a group is bound to the role already.
type RoleTakenError struct {
	ID int64 // the existing group
	// Member: the person asking is a member of it, so they may learn ID.
	Member bool
}

func (e *RoleTakenError) Error() string { return "store: a group is bound to the role already" }

func nullString(ns sql.NullString) *string {
	if !ns.Valid {
		return nil
	}
	return &ns.String
}

// notRoleBound returns ErrRoleBound if conversation id is bound to a role.
func notRoleBound(ctx context.Context, q querier, id int64) error {
	var role sql.NullString
	err := q.QueryRowContext(ctx, `SELECT role_id FROM conversations WHERE id = ?`, id).Scan(&role)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ErrNotFound
	case err != nil:
		return fmt.Errorf("store: role binding: %w", err)
	case role.Valid:
		return ErrRoleBound
	}
	return nil
}

// CreateRoleGroup creates a group bound to role, led by creator, with
// holders as members; accounts missing for holders are created (they
// come from the core's role directory). The caller has checked that
// creator holds the role. A group bound to role already gives a
// *RoleTakenError.
func (s *Store) CreateRoleGroup(ctx context.Context, creator, name, description, role string, holders []string, now time.Time) (Conversation, error) {
	var c Conversation
	err := s.tx(ctx, func(tx *sql.Tx) error {
		var existing int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM conversations WHERE role_id = ?`, role).Scan(&existing)
		switch {
		case err == nil:
			_, _, merr := membership(ctx, tx, existing, creator)
			if merr != nil && !errors.Is(merr, ErrNotFound) {
				return merr
			}
			return &RoleTakenError{ID: existing, Member: merr == nil}
		case !errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf("store: create role group: %w", err)
		}
		var id int64
		if err := tx.QueryRowContext(ctx, `INSERT INTO conversations (kind, name, description, created_at, role_id) VALUES ('group', ?, ?, ?, ?) RETURNING id`,
			name, description, FormatTime(now), role).Scan(&id); err != nil {
			return fmt.Errorf("store: create role group: %w", err)
		}
		if err := ensureAccount(ctx, tx, creator, CreateMissing, now); err != nil {
			return err
		}
		if _, err := addMember(ctx, tx, id, creator, RoleLead, now); err != nil {
			return err
		}
		for _, m := range holders {
			if m == creator {
				continue
			}
			if err := ensureAccount(ctx, tx, m, CreateMissing, now); err != nil {
				return err
			}
			if _, err := addMember(ctx, tx, id, m, RoleMember, now); err != nil {
				return err
			}
		}
		c, err = loadConversation(ctx, tx, id)
		return err
	})
	return c, err
}

// RoleGroup is a group bound to a role, with its members sorted.
type RoleGroup struct {
	ID      int64
	Role    string
	Members []string
}

// RoleGroups lists the groups bound to a role, by ID.
func (s *Store) RoleGroups(ctx context.Context) ([]RoleGroup, error) {
	rows, err := s.r.QueryContext(ctx, `SELECT c.id, c.role_id, m.subject FROM conversations c
		LEFT JOIN members m ON m.conversation_id = c.id
		WHERE c.role_id IS NOT NULL ORDER BY c.id, m.subject`)
	if err != nil {
		return nil, fmt.Errorf("store: role groups: %w", err)
	}
	defer rows.Close()
	var out []RoleGroup
	for rows.Next() {
		var id int64
		var role string
		var subject sql.NullString
		if err := rows.Scan(&id, &role, &subject); err != nil {
			return nil, fmt.Errorf("store: role groups: %w", err)
		}
		if n := len(out); n == 0 || out[n-1].ID != id {
			out = append(out, RoleGroup{ID: id, Role: role, Members: []string{}})
		}
		if subject.Valid {
			g := &out[len(out)-1]
			g.Members = append(g.Members, subject.String)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: role groups: %w", err)
	}
	return out, nil
}

// GroupSubjects returns every subject that is a member of a group (not
// of a direct conversation) with the IDs of those groups.
func (s *Store) GroupSubjects(ctx context.Context) (map[string][]int64, error) {
	rows, err := s.r.QueryContext(ctx, `SELECT m.subject, m.conversation_id FROM members m
		JOIN conversations c ON c.id = m.conversation_id
		WHERE c.kind = 'group' ORDER BY m.subject, m.conversation_id`)
	if err != nil {
		return nil, fmt.Errorf("store: group subjects: %w", err)
	}
	defer rows.Close()
	out := map[string][]int64{}
	for rows.Next() {
		var subject string
		var id int64
		if err := rows.Scan(&subject, &id); err != nil {
			return nil, fmt.Errorf("store: group subjects: %w", err)
		}
		out[subject] = append(out[subject], id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: group subjects: %w", err)
	}
	return out, nil
}

// LeaveGroup removes subject from group id without checking anyone's
// rights, role group or not: the reconciliation with the core. The rules
// of RemoveMember apply (hand-over of the lead, an empty group is
// deleted). ErrNotFound if subject is no member of group id.
func (s *Store) LeaveGroup(ctx context.Context, id int64, subject string) (Removal, error) {
	var out Removal
	err := s.tx(ctx, func(tx *sql.Tx) error {
		_, kind, err := membership(ctx, tx, id, subject)
		if err != nil {
			return err
		}
		if kind != KindGroup {
			return ErrNotGroup
		}
		before, err := recipients(ctx, tx, id)
		if err != nil {
			return err
		}
		deleted, err := removeMembership(ctx, tx, id, subject)
		if err != nil {
			return err
		}
		out.Before, out.Deleted = before, deleted
		if !deleted {
			out.Conversation, err = loadConversation(ctx, tx, id)
		}
		return err
	})
	return out, err
}

// JoinRoleGroup adds subjects as members to group id if it is still bound
// to role; accounts missing for them are created. added lists the
// subjects that were not members before, sorted. ErrNotFound if the group
// is gone or bound to another role (or none) by now.
func (s *Store) JoinRoleGroup(ctx context.Context, id int64, role string, subjects []string, now time.Time) (c Conversation, added []string, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		var bound sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT role_id FROM conversations WHERE id = ?`, id).Scan(&bound)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && bound.String != role) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("store: join role group: %w", err)
		}
		for _, m := range subjects {
			if err := ensureAccount(ctx, tx, m, CreateMissing, now); err != nil {
				return err
			}
			ok, err := addMember(ctx, tx, id, m, RoleMember, now)
			if err != nil {
				return err
			}
			if ok {
				added = append(added, m)
			}
		}
		c, err = loadConversation(ctx, tx, id)
		return err
	})
	if err != nil {
		return Conversation{}, nil, err
	}
	slices.Sort(added)
	return c, added, nil
}

// UnbindRole turns group id back into a normal group if it is bound to
// role (the role was deleted in the core); members and messages stay.
// changed is false if it was not bound to role.
func (s *Store) UnbindRole(ctx context.Context, id int64, role string) (c Conversation, changed bool, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE conversations SET role_id = NULL WHERE id = ? AND role_id = ?`, id, role)
		if err != nil {
			return fmt.Errorf("store: unbind role: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("store: unbind role: %w", err)
		}
		if n == 0 {
			return nil
		}
		changed = true
		c, err = loadConversation(ctx, tx, id)
		return err
	})
	return c, changed, err
}
