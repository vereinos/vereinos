package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// QuickCheck is a short observation at an apiary or one of its hives
// (QuickCheck of Stockkarte), as one actor sees it.
type QuickCheck struct {
	ID       string
	ApiaryID string
	// HiveID is the hive, nil for the apiary as a whole. While it is set,
	// ApiaryID is that of the hive.
	HiveID *string
	Date   time.Time
	Note   *string
	// Tags are observation codes in the order given.
	Tags []string
	// CreatedBy is the subject that created the quick check, nil once it
	// was erased or went missing (read only).
	CreatedBy *string
	// OwnerSub is the owner of the apiary (read only).
	OwnerSub string
	// Role is that of the actor at the apiary (read only).
	Role      Role
	CreatedAt time.Time
	UpdatedAt time.Time
}

// QuickCheckFilter selects quick checks an actor reaches.
type QuickCheckFilter struct {
	// ApiaryID limits the list to one apiary; the actor must reach it,
	// else QuickChecks fails with ErrNotFound. Empty means all.
	ApiaryID string
	// HiveID limits the list to one hive; empty means all.
	HiveID string
	// From and To limit the date, both inclusive; nil means open.
	From, To *time.Time
}

// quickCheckColumns need the aliases q (quick_checks) and x (access, or a
// constant role). The owner comes by a subquery, as for actions.
const quickCheckColumns = `q.id, q.apiary_id, q.hive_id, q.date, q.note, q.tags, q.created_by_sub,
	(SELECT ow.owner_sub FROM apiaries ow WHERE ow.id = q.apiary_id), x.role, q.created_at, q.updated_at`

func scanQuickCheck(row scanner) (QuickCheck, error) {
	var c QuickCheck
	var hive, note, by sql.NullString
	var date, tags, created, updated string
	if err := row.Scan(&c.ID, &c.ApiaryID, &hive, &date, &note, &tags, &by, &c.OwnerSub, &c.Role, &created, &updated); err != nil {
		return QuickCheck{}, err
	}
	c.HiveID, c.Note, c.CreatedBy = optString(hive), optString(note), optString(by)
	if err := json.Unmarshal([]byte(tags), &c.Tags); err != nil {
		return QuickCheck{}, fmt.Errorf("stored tags: %w", err)
	}
	if c.Tags == nil {
		c.Tags = []string{}
	}
	var err error
	if c.Date, err = parseTime(date); err != nil {
		return QuickCheck{}, err
	}
	if c.CreatedAt, err = parseTime(created); err != nil {
		return QuickCheck{}, err
	}
	if c.UpdatedAt, err = parseTime(updated); err != nil {
		return QuickCheck{}, err
	}
	return c, nil
}

func queryQuickChecks(ctx context.Context, q querier, query string, args ...any) ([]QuickCheck, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: quick checks: %w", err)
	}
	defer rows.Close()
	list := []QuickCheck{}
	for rows.Next() {
		c, err := scanQuickCheck(rows)
		if err != nil {
			return nil, fmt.Errorf("store: quick checks: %w", err)
		}
		list = append(list, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: quick checks: %w", err)
	}
	return list, nil
}

const quickChecksFrom = ` FROM quick_checks q JOIN access x ON x.apiary_id = q.apiary_id `

// QuickChecks returns the quick checks of the apiaries actor reaches that
// match f, newest first.
func (s *Store) QuickChecks(ctx context.Context, actor Actor, f QuickCheckFilter) ([]QuickCheck, error) {
	q := accessCTE + `SELECT ` + quickCheckColumns + quickChecksFrom + `WHERE 1 = 1`
	args := actor.args()
	if f.ApiaryID != "" {
		if _, err := requireRole(ctx, s.db, actor, f.ApiaryID, RoleViewer); err != nil {
			return nil, err
		}
		q += ` AND q.apiary_id = :apiary`
		args = append(args, sql.Named("apiary", f.ApiaryID))
	}
	if f.HiveID != "" {
		q += ` AND q.hive_id = :hive`
		args = append(args, sql.Named("hive", f.HiveID))
	}
	if f.From != nil {
		q += ` AND q.date >= :from`
		args = append(args, sql.Named("from", FormatTime(*f.From)))
	}
	if f.To != nil {
		q += ` AND q.date <= :to`
		args = append(args, sql.Named("to", FormatTime(*f.To)))
	}
	return queryQuickChecks(ctx, s.db, q+` ORDER BY q.date DESC, q.id`, args...)
}

// getQuickCheck returns quick check id if actor's role at its apiary is
// at least need: ErrNotFound if the actor does not reach it, else a
// *ForbiddenError.
func getQuickCheck(ctx context.Context, q querier, actor Actor, id string, need Role) (QuickCheck, error) {
	list, err := queryQuickChecks(ctx, q, accessCTE+`SELECT `+quickCheckColumns+quickChecksFrom+`WHERE q.id = :id`,
		actor.args(sql.Named("id", id))...)
	if err != nil {
		return QuickCheck{}, err
	}
	if len(list) == 0 {
		return QuickCheck{}, ErrNotFound
	}
	if !list[0].Role.allows(need) {
		return QuickCheck{}, &ForbiddenError{Role: list[0].Role}
	}
	return list[0], nil
}

// QuickCheck returns quick check id if actor reaches its apiary, or
// ErrNotFound.
func (s *Store) QuickCheck(ctx context.Context, actor Actor, id string) (QuickCheck, error) {
	return getQuickCheck(ctx, s.db, actor, id, RoleViewer)
}

// CreateQuickCheck stores a new quick check with the fields of c. With a
// hive it belongs to the apiary of the hive, else to c.ApiaryID; the actor
// must be owner or editor there (ErrNotFound if it does not reach it, else
// a *ForbiddenError). A zero date is now. The actor is stored as its
// creator. An empty ID gets a new one; a taken one is ErrIDTaken, unless
// the actor created it for the same hive and apiary: then nothing changes
// and the stored quick check comes back with ErrReplay.
func (s *Store) CreateQuickCheck(ctx context.Context, actor Actor, c QuickCheck) (QuickCheck, error) {
	if c.ID == "" {
		c.ID = s.newID()
	}
	now := s.now()
	if c.Date.IsZero() {
		c.Date = now
	}
	if c.Tags == nil {
		c.Tags = []string{}
	}
	tags, err := json.Marshal(c.Tags)
	if err != nil {
		return QuickCheck{}, fmt.Errorf("store: create quick check: %w", err)
	}
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		if c.HiveID != nil {
			h, err := writableHive(ctx, tx, actor, *c.HiveID, RoleEditor)
			if err != nil {
				return err
			}
			c.ApiaryID = h.ApiaryID
		} else if _, err := requireRole(ctx, tx, actor, c.ApiaryID, RoleEditor); err != nil {
			return err
		}
		var apiary string
		var hive, by sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT apiary_id, hive_id, created_by_sub FROM quick_checks WHERE id = ?`, c.ID).
			Scan(&apiary, &hive, &by)
		if err == nil {
			wantHive := ""
			if c.HiveID != nil {
				wantHive = *c.HiveID
			}
			if apiary != c.ApiaryID || hive.Valid != (c.HiveID != nil) || hive.String != wantHive || !by.Valid || by.String != actor.Sub {
				return ErrIDTaken
			}
			return ErrReplay
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("store: create quick check: %w", err)
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO quick_checks (id, apiary_id, hive_id, date, note, tags, created_by_sub, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			c.ID, c.ApiaryID, c.HiveID, FormatTime(c.Date), c.Note, string(tags), actor.Sub, FormatTime(now), FormatTime(now))
		if err != nil {
			return fmt.Errorf("store: create quick check: %w", err)
		}
		return nil
	})
	if errors.Is(err, ErrReplay) {
		stored, err := s.QuickCheck(ctx, actor, c.ID)
		if err != nil {
			return QuickCheck{}, err
		}
		return stored, ErrReplay
	}
	if err != nil {
		return QuickCheck{}, err
	}
	return s.QuickCheck(ctx, actor, c.ID)
}

// DeleteQuickCheck removes quick check id, where actor must be owner or
// editor.
func (s *Store) DeleteQuickCheck(ctx context.Context, actor Actor, id string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := getQuickCheck(ctx, tx, actor, id, RoleEditor); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM quick_checks WHERE id = ?`, id); err != nil {
			return fmt.Errorf("store: delete quick check: %w", err)
		}
		return nil
	})
}

// AuthoredQuickCheck is a quick check a subject created at an apiary of
// someone else: only the link, the content belongs to the keeper.
type AuthoredQuickCheck struct {
	ID, ApiaryID string
	HiveID       *string
	Date         time.Time
}

// authoredQuickChecks returns the quick checks sub created at apiaries of
// others.
func (s *Store) authoredQuickChecks(ctx context.Context, sub string) ([]AuthoredQuickCheck, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT q.id, q.apiary_id, q.hive_id, q.date FROM quick_checks q JOIN apiaries a ON a.id = q.apiary_id
		WHERE q.created_by_sub = :sub AND a.owner_sub <> :sub ORDER BY q.date, q.id`, sql.Named("sub", sub))
	if err != nil {
		return nil, fmt.Errorf("store: authored quick checks: %w", err)
	}
	defer rows.Close()
	list := []AuthoredQuickCheck{}
	for rows.Next() {
		var a AuthoredQuickCheck
		var hive sql.NullString
		var date string
		if err := rows.Scan(&a.ID, &a.ApiaryID, &hive, &date); err != nil {
			return nil, fmt.Errorf("store: authored quick checks: %w", err)
		}
		a.HiveID = optString(hive)
		if a.Date, err = parseTime(date); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: authored quick checks: %w", err)
	}
	return list, nil
}

// ownQuickChecks returns the quick checks at the apiaries sub owns,
// oldest first.
func (s *Store) ownQuickChecks(ctx context.Context, sub string) ([]QuickCheck, error) {
	return queryQuickChecks(ctx, s.db, `SELECT `+quickCheckColumns+` FROM quick_checks q JOIN apiaries a ON a.id = q.apiary_id
		JOIN (SELECT 'OWNER' AS role) x WHERE a.owner_sub = ? ORDER BY q.date, q.id`, sub)
}
