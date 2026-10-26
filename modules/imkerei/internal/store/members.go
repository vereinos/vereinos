package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// StatusMemberActive is the only status of a share: helpers are added
// from the directory, there are no invitations to accept.
const StatusMemberActive = "ACTIVE"

// MissingRetention is how long a share stays after its subject went
// missing from the member directory. It stops counting at once; the delay
// keeps a short lock or a faulty answer of the core from wiping the
// shares of the whole club.
const MissingRetention = 30 * 24 * time.Hour

var (
	// ErrSelf means the owner tried to share an apiary with itself.
	ErrSelf = errors.New("store: the owner cannot be a member")
	// ErrAlreadyMember means the subject is a member already.
	ErrAlreadyMember = errors.New("store: already a member")
)

// Member is a share of an apiary with a helper (ApiaryMember of
// Stockkarte). Sub is the pairwise subject of the helper; its name is not
// stored.
type Member struct {
	ID       string
	ApiaryID string
	Sub      string
	Role     Role
	Status   string
	JoinedAt time.Time
	// MissingSince is when the subject went missing from the directory,
	// nil while it is there.
	MissingSince *time.Time
}

const memberColumns = `m.id, m.apiary_id, m.member_sub, m.role, m.status, m.joined_at, m.missing_since`

func scanMember(row scanner) (Member, error) {
	var m Member
	var joined string
	var missing sql.NullString
	if err := row.Scan(&m.ID, &m.ApiaryID, &m.Sub, &m.Role, &m.Status, &joined, &missing); err != nil {
		return Member{}, err
	}
	var err error
	if m.JoinedAt, err = parseTime(joined); err != nil {
		return Member{}, err
	}
	if missing.Valid {
		t, err := parseTime(missing.String)
		if err != nil {
			return Member{}, err
		}
		m.MissingSince = &t
	}
	return m, nil
}

func (s *Store) queryMembers(ctx context.Context, q string, args ...any) ([]Member, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("store: members: %w", err)
	}
	defer rows.Close()
	list := []Member{}
	for rows.Next() {
		m, err := scanMember(rows)
		if err != nil {
			return nil, fmt.Errorf("store: members: %w", err)
		}
		list = append(list, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: members: %w", err)
	}
	return list, nil
}

// Members returns the shares of apiary id that count (the subject is in
// the directory), newest first. Only the owner may list them.
func (s *Store) Members(ctx context.Context, actor Actor, id string) ([]Member, error) {
	if _, err := ownApiary(ctx, s.db, actor, id); err != nil {
		return nil, err
	}
	return s.queryMembers(ctx, `SELECT `+memberColumns+` FROM apiary_members m
		WHERE m.apiary_id = ? AND m.missing_since IS NULL ORDER BY m.joined_at DESC, m.id`, id)
}

// AddMember shares apiary id, which actor must own, with the subject sub
// in role (RoleEditor or RoleViewer). The caller checks that sub is in the
// directory. ErrSelf for the owner, ErrAlreadyMember for a second share.
func (s *Store) AddMember(ctx context.Context, actor Actor, id, sub string, role Role) (Member, error) {
	if role != RoleEditor && role != RoleViewer {
		return Member{}, fmt.Errorf("store: invalid member role %q", role)
	}
	m := Member{ID: s.newID(), ApiaryID: id, Sub: sub, Role: role, Status: StatusMemberActive, JoinedAt: s.now().UTC().Truncate(time.Millisecond)}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := ownApiary(ctx, tx, actor, id); err != nil {
			return err
		}
		if sub == actor.Sub {
			return ErrSelf
		}
		var one int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM apiary_members WHERE apiary_id = ? AND member_sub = ?`, id, sub).Scan(&one)
		if err == nil {
			return ErrAlreadyMember
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("store: add member: %w", err)
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO apiary_members (id, apiary_id, member_sub, role, status, joined_at) VALUES (?, ?, ?, ?, ?, ?)`,
			m.ID, id, sub, role, m.Status, FormatTime(m.JoinedAt))
		if err != nil {
			return fmt.Errorf("store: add member: %w", err)
		}
		return nil
	})
	if err != nil {
		return Member{}, err
	}
	return m, nil
}

// getMember returns share memberID of apiary id if it counts, or
// ErrNotFound.
func getMember(ctx context.Context, q querier, id, memberID string) (Member, error) {
	m, err := scanMember(q.QueryRowContext(ctx, `SELECT `+memberColumns+` FROM apiary_members m
		WHERE m.id = ? AND m.apiary_id = ? AND m.missing_since IS NULL`, memberID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Member{}, ErrNotFound
	}
	if err != nil {
		return Member{}, fmt.Errorf("store: member: %w", err)
	}
	return m, nil
}

// UpdateMember sets the role of share memberID of apiary id, which actor
// must own. An empty role changes nothing. A share of another apiary is
// ErrNotFound.
func (s *Store) UpdateMember(ctx context.Context, actor Actor, id, memberID string, role Role) (Member, error) {
	if role != "" && role != RoleEditor && role != RoleViewer {
		return Member{}, fmt.Errorf("store: invalid member role %q", role)
	}
	var m Member
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := ownApiary(ctx, tx, actor, id); err != nil {
			return err
		}
		var err error
		if m, err = getMember(ctx, tx, id, memberID); err != nil {
			return err
		}
		if role == "" || role == m.Role {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE apiary_members SET role = ? WHERE id = ?`, role, m.ID); err != nil {
			return fmt.Errorf("store: update member: %w", err)
		}
		m.Role = role
		return nil
	})
	if err != nil {
		return Member{}, err
	}
	return m, nil
}

// RemoveMember ends share memberID of apiary id, which actor must own.
func (s *Store) RemoveMember(ctx context.Context, actor Actor, id, memberID string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := ownApiary(ctx, tx, actor, id); err != nil {
			return err
		}
		if _, err := getMember(ctx, tx, id, memberID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM apiary_members WHERE id = ?`, memberID); err != nil {
			return fmt.Errorf("store: remove member: %w", err)
		}
		return nil
	})
}

// LeaveApiary ends the share of apiary id with sub: a helper leaves.
// ErrNotFound if sub is no helper there. Leaving only takes access away,
// so it works whether or not shares count right now.
func (s *Store) LeaveApiary(ctx context.Context, sub, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM apiary_members WHERE apiary_id = ? AND member_sub = ?`, id, sub)
	if err != nil {
		return fmt.Errorf("store: leave apiary: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("store: leave apiary: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Reconciled counts what Reconcile changed.
type Reconciled struct {
	// Missing shares stopped counting, Back ones count again, Deleted
	// ones were removed after MissingRetention.
	Missing, Back, Deleted int
	// Unlinked inspections lost their creator with a deleted share.
	Unlinked int
}

// Reconcile matches the shares with the member directory after a
// successful fetch: present reports whether a subject is in it. Shares of
// a missing subject get missing_since (and stop counting), shares of a
// subject that is back lose it, and shares missing for MissingRetention
// are deleted. Inspections the helper of such a share created at its
// apiary forget their creator; they stay with the hive.
func (s *Store) Reconcile(ctx context.Context, present func(sub string) bool) (Reconciled, error) {
	var r Reconciled
	now := s.now()
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		subs, err := memberSubs(ctx, tx)
		if err != nil {
			return err
		}
		for _, sub := range subs {
			here := present(sub)
			q := `UPDATE apiary_members SET missing_since = ? WHERE member_sub = ? AND missing_since IS NULL`
			args := []any{FormatTime(now), sub}
			if here {
				q = `UPDATE apiary_members SET missing_since = NULL WHERE member_sub = ? AND missing_since IS NOT NULL`
				args = args[1:]
			}
			res, err := tx.ExecContext(ctx, q, args...)
			if err != nil {
				return fmt.Errorf("store: reconcile: %w", err)
			}
			n, err := res.RowsAffected()
			if err != nil {
				return fmt.Errorf("store: reconcile: %w", err)
			}
			if here {
				r.Back += int(n)
			} else {
				r.Missing += int(n)
			}
		}
		expired := FormatTime(now.Add(-MissingRetention))
		res, err := tx.ExecContext(ctx, `UPDATE inspections SET created_by_sub = NULL WHERE id IN (
			SELECT i.id FROM apiary_members m JOIN hives h ON h.apiary_id = m.apiary_id
			JOIN inspections i ON i.hive_id = h.id AND i.created_by_sub = m.member_sub
			WHERE m.missing_since IS NOT NULL AND m.missing_since <= ?)`, expired)
		if err != nil {
			return fmt.Errorf("store: reconcile: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("store: reconcile: %w", err)
		}
		r.Unlinked = int(n)
		res, err = tx.ExecContext(ctx, `DELETE FROM apiary_members WHERE missing_since IS NOT NULL AND missing_since <= ?`, expired)
		if err != nil {
			return fmt.Errorf("store: reconcile: %w", err)
		}
		if n, err = res.RowsAffected(); err != nil {
			return fmt.Errorf("store: reconcile: %w", err)
		}
		r.Deleted = int(n)
		return nil
	})
	if err != nil {
		return Reconciled{}, err
	}
	return r, nil
}

func memberSubs(ctx context.Context, tx *sql.Tx) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT member_sub FROM apiary_members`)
	if err != nil {
		return nil, fmt.Errorf("store: reconcile: %w", err)
	}
	defer rows.Close()
	var subs []string
	for rows.Next() {
		var sub string
		if err := rows.Scan(&sub); err != nil {
			return nil, fmt.Errorf("store: reconcile: %w", err)
		}
		subs = append(subs, sub)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: reconcile: %w", err)
	}
	return subs, nil
}

// ApiaryExport is an own apiary with all its hives and shares.
type ApiaryExport struct {
	Apiary
	Hives   []HiveExport
	Members []Member
}

// HiveExport is a hive with its boxes and all its inspections, oldest
// first.
type HiveExport struct {
	Hive
	Inspections []Inspection
}

// AuthoredInspection is an inspection a subject created at an apiary of
// someone else: only the link, the content belongs to the keeper.
type AuthoredInspection struct {
	ID, ApiaryID, HiveID string
	Date                 time.Time
	Status               string
}

// Export is everything stored for one subject (/vos/export).
type Export struct {
	// Apiaries are the apiaries it owns.
	Apiaries []ApiaryExport
	// Memberships are its shares of apiaries of others.
	Memberships []Member
	// Authored are the inspections it created at apiaries of others.
	Authored []AuthoredInspection
}

// Export returns everything stored for sub.
func (s *Store) Export(ctx context.Context, sub string) (Export, error) {
	owner := sql.Named("sub", sub)
	apiaries, err := s.queryApiaries(ctx, `SELECT `+apiaryColumns+` FROM apiaries a JOIN (SELECT 'OWNER' AS role) x
		WHERE a.owner_sub = :sub ORDER BY a.name, a.id`, owner)
	if err != nil {
		return Export{}, err
	}
	hives, err := s.queryHives(ctx, `SELECT `+hiveColumns+` FROM hives h JOIN apiaries a ON a.id = h.apiary_id JOIN (SELECT 'OWNER' AS role) x
		WHERE a.owner_sub = :sub ORDER BY h.name, h.id`, owner)
	if err != nil {
		return Export{}, err
	}
	if err := fillHives(ctx, s.db, hives, true); err != nil {
		return Export{}, err
	}
	inspections, err := queryInspections(ctx, s.db, `SELECT `+inspectionColumns+` FROM inspections i JOIN hives h ON h.id = i.hive_id
		JOIN apiaries a ON a.id = h.apiary_id JOIN (SELECT 'OWNER' AS role) x
		WHERE a.owner_sub = :sub ORDER BY i.date, i.id`, owner)
	if err != nil {
		return Export{}, err
	}
	members, err := s.queryMembers(ctx, `SELECT `+memberColumns+` FROM apiary_members m JOIN apiaries a ON a.id = m.apiary_id
		WHERE a.owner_sub = :sub ORDER BY m.joined_at, m.id`, owner)
	if err != nil {
		return Export{}, err
	}
	out := Export{Apiaries: make([]ApiaryExport, 0, len(apiaries))}
	for _, a := range apiaries {
		e := ApiaryExport{Apiary: a, Hives: []HiveExport{}, Members: []Member{}}
		for _, h := range hives {
			if h.ApiaryID != a.ID {
				continue
			}
			he := HiveExport{Hive: h, Inspections: []Inspection{}}
			for _, in := range inspections {
				if in.HiveID == h.ID {
					he.Inspections = append(he.Inspections, in)
				}
			}
			e.Hives = append(e.Hives, he)
		}
		for _, m := range members {
			if m.ApiaryID == a.ID {
				e.Members = append(e.Members, m)
			}
		}
		out.Apiaries = append(out.Apiaries, e)
	}
	out.Memberships, err = s.queryMembers(ctx, `SELECT `+memberColumns+` FROM apiary_members m
		WHERE m.member_sub = :sub ORDER BY m.joined_at, m.id`, owner)
	if err != nil {
		return Export{}, err
	}
	if out.Authored, err = s.authored(ctx, sub); err != nil {
		return Export{}, err
	}
	return out, nil
}

// authored returns the inspections sub created at apiaries of others.
func (s *Store) authored(ctx context.Context, sub string) ([]AuthoredInspection, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT i.id, h.apiary_id, i.hive_id, i.date, i.status FROM inspections i
		JOIN hives h ON h.id = i.hive_id JOIN apiaries a ON a.id = h.apiary_id
		WHERE i.created_by_sub = :sub AND a.owner_sub <> :sub ORDER BY i.date, i.id`, sql.Named("sub", sub))
	if err != nil {
		return nil, fmt.Errorf("store: authored inspections: %w", err)
	}
	defer rows.Close()
	list := []AuthoredInspection{}
	for rows.Next() {
		var a AuthoredInspection
		var date string
		if err := rows.Scan(&a.ID, &a.ApiaryID, &a.HiveID, &date, &a.Status); err != nil {
			return nil, fmt.Errorf("store: authored inspections: %w", err)
		}
		if a.Date, err = parseTime(date); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: authored inspections: %w", err)
	}
	return list, nil
}

// Erase deletes everything stored for sub (/vos/erase): its apiaries with
// their hives, boxes, inspections and shares, its shares of apiaries of
// others, and the link to it as the creator of inspections there (the
// inspections stay with their keeper). Erasing a subject without data is
// no error.
func (s *Store) Erase(ctx context.Context, sub string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM apiaries WHERE owner_sub = ?`, sub); err != nil {
			return fmt.Errorf("store: erase: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM apiary_members WHERE member_sub = ?`, sub); err != nil {
			return fmt.Errorf("store: erase: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE inspections SET created_by_sub = NULL WHERE created_by_sub = ?`, sub); err != nil {
			return fmt.Errorf("store: erase: %w", err)
		}
		return nil
	})
}
