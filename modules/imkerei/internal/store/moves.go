package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Move is the move of a hive from one apiary of its keeper to another
// (Wanderung), a row of hive_moves.
type Move struct {
	ID     string
	HiveID string
	// GroupID is shared by the hives moved together.
	GroupID string
	// Date is the start of the day of the move in the time zone of the
	// club.
	Date time.Time
	// FromApiaryID and ToApiaryID are nil once the apiary was deleted,
	// and when read, nil if the actor does not reach it.
	FromApiaryID, ToApiaryID *string
	// FromName and ToName are the names of the apiaries when the move was
	// written; when read, nil if the actor does not reach the apiary.
	FromName, ToName *string
	Notes            *string
	// CreatedBy is the subject that moved the hive, nil once it was
	// erased or its share expired.
	CreatedBy *string
	CreatedAt time.Time
	// Latest tells the newest move of the hive, the only one that can be
	// undone (read only).
	Latest bool
}

// MoveError is a move the module refuses; Conflict ones answer 409, the
// others 400. Msg names no IDs or values; Reason tells the client which
// conflict it is, HarvestID the unfinished harvest of ErrMoveOpenHarvest.
type MoveError struct {
	Msg       string
	Conflict  bool
	Reason    string
	HarvestID string
}

func (e *MoveError) Error() string { return "store: " + e.Msg }

// Is matches the sentinel of the same message, whatever the harvest.
func (e *MoveError) Is(target error) bool {
	t, ok := target.(*MoveError)
	return ok && t.Msg == e.Msg && t.Conflict == e.Conflict
}

var (
	// ErrMoveFuture means the date of a move lies after today.
	ErrMoveFuture = &MoveError{Msg: "date must not be in the future"}
	// ErrMoveBeforeLast means the date lies before the last move of the
	// hive.
	ErrMoveBeforeLast = &MoveError{Msg: "date must not be before the last move of the hive"}
	// ErrMoveSameApiary means the hive stands at the target already.
	ErrMoveSameApiary = &MoveError{Msg: "the hive stands at this apiary already"}
	// ErrMoveOpenHarvest means the hive is part of a harvest at its
	// apiary that is not finished: its honey belongs to that apiary.
	ErrMoveOpenHarvest = &MoveError{Msg: "the hive is part of an unfinished harvest at its apiary", Conflict: true, Reason: "openHarvest"}
	// ErrMoveNotLatest means a move to undo is not the newest of its hive.
	ErrMoveNotLatest = &MoveError{Msg: "only the latest move of a hive can be undone", Conflict: true, Reason: "notLatest"}
	// ErrMoveSourceGone means the apiary a move came from was deleted.
	ErrMoveSourceGone = &MoveError{Msg: "the apiary the hive came from no longer exists", Conflict: true, Reason: "sourceGone"}
)

// MoveHives moves the hives hiveIDs to apiary to on the day of date (in
// the time zone of the club), in one transaction and as one group. actor
// must be owner or editor at the apiary of every hive and at to
// (ErrNotFound if it does not reach one, else a *ForbiddenError), and to
// must have the owner of the hives (ErrOtherOwner). A date after today, or
// before the last move of a hive, a hive already at to, or a hive in an
// unfinished harvest at its apiary fail with a *MoveError. Quick checks
// go along, pending entries in batches elsewhere are cancelled.
func (s *Store) MoveHives(ctx context.Context, actor Actor, hiveIDs []string, to string, date time.Time, notes *string) ([]Move, error) {
	group := s.newID()
	var ids []string
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		for _, id := range hiveIDs {
			h, err := writableHive(ctx, tx, actor, id, RoleEditor)
			if err != nil {
				return err
			}
			m, err := s.moveHive(ctx, tx, actor, id, h.ApiaryID, to, date, notes, group)
			if err != nil {
				return err
			}
			ids = append(ids, m.ID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	list, err := queryMoves(ctx, s.db, `SELECT `+moveColumns+` FROM hive_moves m WHERE m.id IN (SELECT value FROM json_each(?))
		ORDER BY m.rowid`, idList(ids))
	if err != nil {
		return nil, err
	}
	role, err := s.Role(ctx, actor, to)
	if err != nil {
		return nil, err
	}
	return list, s.hideApiaries(ctx, actor, role == RoleOwner, list)
}

// moveHive moves hive id, which stands at from and where the caller
// checked the role of actor, to apiary to and writes the row of the move
// with the day of date. UpdateHive takes this way too.
func (s *Store) moveHive(ctx context.Context, tx *sql.Tx, actor Actor, id, from, to string, date time.Time, notes *string, group string) (Move, error) {
	if from == to {
		return Move{}, ErrMoveSameApiary
	}
	if _, err := requireRole(ctx, tx, actor, to, RoleEditor); err != nil {
		return Move{}, err
	}
	if err := sameOwner(ctx, tx, from, to); err != nil {
		return Move{}, err
	}
	now := s.now()
	day := startOfDay(date, s.loc)
	if day.After(startOfDay(now, s.loc)) {
		return Move{}, ErrMoveFuture
	}
	var last sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT MAX(date) FROM hive_moves WHERE hive_id = ?`, id).Scan(&last); err != nil {
		return Move{}, fmt.Errorf("store: move hive: %w", err)
	}
	if last.Valid && FormatTime(day) < last.String {
		return Move{}, ErrMoveBeforeLast
	}
	if err := notInOpenHarvest(ctx, tx, id, from); err != nil {
		return Move{}, err
	}
	m := Move{ID: s.newID(), HiveID: id, GroupID: group, Date: day, FromApiaryID: &from, ToApiaryID: &to, Notes: notes,
		CreatedBy: &actor.Sub, CreatedAt: now}
	var fromName, toName string
	err := tx.QueryRowContext(ctx, `SELECT f.name, t.name FROM apiaries f, apiaries t WHERE f.id = ? AND t.id = ?`, from, to).Scan(&fromName, &toName)
	if err != nil {
		return Move{}, fmt.Errorf("store: move hive: %w", err)
	}
	m.FromName, m.ToName = &fromName, &toName
	if _, err := tx.ExecContext(ctx, `INSERT INTO hive_moves (id, hive_id, move_group_id, date, from_apiary_id, to_apiary_id, from_name, to_name,
		notes, created_by_sub, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, id, group, FormatTime(day), from, to, fromName, toName, notes, actor.Sub, FormatTime(now)); err != nil {
		return Move{}, fmt.Errorf("store: move hive: %w", err)
	}
	return m, relocateHive(ctx, tx, id, to, now)
}

// relocateHive sets the apiary of hive id to apiary. Quick checks and
// varroa counts go along, or helpers of the old apiary would still see
// them (tasks follow by the trigger tasks_follow_hive, queens through the
// hive); the hive leaves the queues of batches elsewhere.
func relocateHive(ctx context.Context, tx *sql.Tx, id, apiary string, now time.Time) error {
	if _, err := tx.ExecContext(ctx, `UPDATE hives SET apiary_id = ?, updated_at = ? WHERE id = ?`, apiary, FormatTime(now), id); err != nil {
		return fmt.Errorf("store: move hive: %w", err)
	}
	for _, table := range []string{"quick_checks", "varroa_counts"} {
		// The table names are constants of this package.
		if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET apiary_id = ? WHERE hive_id = ?`, apiary, id); err != nil {
			return fmt.Errorf("store: move hive: %w", err)
		}
	}
	return leaveBatchesElsewhere(ctx, tx, id, apiary, now)
}

// notInOpenHarvest returns ErrMoveOpenHarvest if hive id is part of a
// harvest at apiary that is not finished.
func notInOpenHarvest(ctx context.Context, tx *sql.Tx, id, apiary string) error {
	var harvest string
	err := tx.QueryRowContext(ctx, `SELECT hv.id FROM harvest_hives hh JOIN harvests hv ON hv.id = hh.harvest_id
		WHERE hh.hive_id = ? AND hv.apiary_id = ? AND hv.status <> ? ORDER BY hv.date LIMIT 1`, id, apiary, HarvestCompleted).Scan(&harvest)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("store: open harvests of a hive: %w", err)
	}
	e := *ErrMoveOpenHarvest
	e.HarvestID = harvest
	return &e
}

// UndoMove undoes move moveID of hive hiveID: the hive goes back to the
// apiary it came from and the row is deleted. Only the newest move of a
// hive can be undone (else ErrMoveNotLatest), and only while that apiary
// exists (ErrMoveSourceGone). actor needs the role of a move at both
// apiaries; a hive in an unfinished harvest at its apiary stays
// (ErrMoveOpenHarvest).
func (s *Store) UndoMove(ctx context.Context, actor Actor, hiveID, moveID string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		h, err := writableHive(ctx, tx, actor, hiveID, RoleEditor)
		if err != nil {
			return err
		}
		var latest string
		var from sql.NullString
		err = tx.QueryRowContext(ctx, `SELECT (SELECT l.id FROM hive_moves l WHERE l.hive_id = m.hive_id ORDER BY l.date DESC, l.rowid DESC LIMIT 1),
			m.from_apiary_id FROM hive_moves m WHERE m.id = ? AND m.hive_id = ?`, moveID, hiveID).Scan(&latest, &from)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("store: undo move: %w", err)
		}
		switch {
		case latest != moveID:
			return ErrMoveNotLatest
		case !from.Valid:
			return ErrMoveSourceGone
		}
		if _, err := requireRole(ctx, tx, actor, from.String, RoleEditor); err != nil {
			return err
		}
		if err := sameOwner(ctx, tx, h.ApiaryID, from.String); err != nil {
			return err
		}
		if err := notInOpenHarvest(ctx, tx, hiveID, h.ApiaryID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM hive_moves WHERE id = ?`, moveID); err != nil {
			return fmt.Errorf("store: undo move: %w", err)
		}
		if h.ApiaryID == from.String {
			return nil
		}
		return relocateHive(ctx, tx, hiveID, from.String, s.now())
	})
}

// HiveMoves returns the moves of hive id, newest first, if actor reaches
// its apiary (else ErrNotFound). Apiaries the actor does not reach show
// neither ID nor name.
func (s *Store) HiveMoves(ctx context.Context, actor Actor, id string) ([]Move, error) {
	h, err := getHive(ctx, s.db, actor, id)
	if err != nil {
		return nil, err
	}
	list, err := queryMoves(ctx, s.db, `SELECT `+moveColumns+` FROM hive_moves m WHERE m.hive_id = ? ORDER BY m.date DESC, m.rowid DESC`, id)
	if err != nil {
		return nil, err
	}
	if len(list) > 0 {
		list[0].Latest = true
	}
	return list, s.hideApiaries(ctx, actor, h.Role == RoleOwner, list)
}

// hideApiaries drops ID and name of every apiary of the moves in list
// that actor does not reach, with one query: the name of an apiary a
// helper was never shared must not show. The copy of the name of a
// deleted apiary shows only to the owner of the hive, since nobody can
// tell any more whether it was shared with a helper.
func (s *Store) hideApiaries(ctx context.Context, actor Actor, owner bool, list []Move) error {
	if len(list) == 0 {
		return nil
	}
	reached, err := reachedApiaries(ctx, s.db, actor)
	if err != nil {
		return err
	}
	for i := range list {
		m := &list[i]
		if m.FromApiaryID == nil && !owner || m.FromApiaryID != nil && !reached[*m.FromApiaryID] {
			m.FromApiaryID, m.FromName = nil, nil
		}
		if m.ToApiaryID == nil && !owner || m.ToApiaryID != nil && !reached[*m.ToApiaryID] {
			m.ToApiaryID, m.ToName = nil, nil
		}
	}
	return nil
}

// reachedApiaries returns the IDs of the apiaries actor reaches.
func reachedApiaries(ctx context.Context, q querier, actor Actor) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, accessCTE+`SELECT apiary_id FROM access`, actor.args()...)
	if err != nil {
		return nil, fmt.Errorf("store: reached apiaries: %w", err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("store: reached apiaries: %w", err)
		}
		out[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: reached apiaries: %w", err)
	}
	return out, nil
}

// moveColumns need the alias m (hive_moves).
const moveColumns = `m.id, m.hive_id, m.move_group_id, m.date, m.from_apiary_id, m.to_apiary_id, m.from_name, m.to_name, m.notes,
	m.created_by_sub, m.created_at`

func queryMoves(ctx context.Context, q querier, query string, args ...any) ([]Move, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: moves: %w", err)
	}
	defer rows.Close()
	list := []Move{}
	for rows.Next() {
		var m Move
		var from, to, notes, by sql.NullString
		var fromName, toName, date, created string
		if err := rows.Scan(&m.ID, &m.HiveID, &m.GroupID, &date, &from, &to, &fromName, &toName, &notes, &by, &created); err != nil {
			return nil, fmt.Errorf("store: moves: %w", err)
		}
		m.FromApiaryID, m.ToApiaryID, m.Notes, m.CreatedBy = optString(from), optString(to), optString(notes), optString(by)
		m.FromName, m.ToName = &fromName, &toName
		if m.Date, err = parseTime(date); err != nil {
			return nil, err
		}
		if m.CreatedAt, err = parseTime(created); err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: moves: %w", err)
	}
	return list, nil
}

// AuthoredMove is a move a subject made at apiaries of someone else: only
// the link, the content belongs to the keeper.
type AuthoredMove struct {
	ID, HiveID string
	Date       time.Time
}

// authoredMoves returns the moves sub made at apiaries of others.
func (s *Store) authoredMoves(ctx context.Context, sub string) ([]AuthoredMove, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT m.id, m.hive_id, m.date FROM hive_moves m
		JOIN hives h ON h.id = m.hive_id JOIN apiaries a ON a.id = h.apiary_id
		WHERE m.created_by_sub = :sub AND a.owner_sub <> :sub ORDER BY m.date, m.rowid`, sql.Named("sub", sub))
	if err != nil {
		return nil, fmt.Errorf("store: authored moves: %w", err)
	}
	defer rows.Close()
	list := []AuthoredMove{}
	for rows.Next() {
		var m AuthoredMove
		var date string
		if err := rows.Scan(&m.ID, &m.HiveID, &date); err != nil {
			return nil, fmt.Errorf("store: authored moves: %w", err)
		}
		if m.Date, err = parseTime(date); err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: authored moves: %w", err)
	}
	return list, nil
}

// moveFromUpdate is the move of hive id from apiary from to to by
// UpdateHive: a move of today without notes, so that old clients and the
// offline queue write the history too.
func (s *Store) moveFromUpdate(ctx context.Context, tx *sql.Tx, actor Actor, id, from, to string) error {
	_, err := s.moveHive(ctx, tx, actor, id, from, to, s.now(), nil, s.newID())
	return err
}
