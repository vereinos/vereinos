package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// SplitError is a split the module refuses, with the text of Stockkarte
// for the caller (no IDs, no numbers). Missing ones are also ErrNotFound.
// A conflicting one names its Reasons (the Reason* constants, in that
// order) and, for ReasonDaughterChanged, ChangedAt.
type SplitError struct {
	Msg      string
	Missing  bool
	Conflict bool
	Reasons  []string
	// ChangedAt is the last change of the daughter; zero unless Reasons
	// holds ReasonDaughterChanged.
	ChangedAt time.Time
}

// Why an undo of a split conflicts: what the daughter holds or that it was
// changed. The UI shows a sentence per reason.
const (
	ReasonInspections     = "inspections"
	ReasonActions         = "actions"
	ReasonQuickChecks     = "quickChecks"
	ReasonVarroaCounts    = "varroaCounts"
	ReasonOffspring       = "offspring"
	ReasonBatches         = "batches"
	ReasonQueens          = "queens"
	ReasonDaughterChanged = "daughterChanged"
)

func (e *SplitError) Error() string { return "store: " + e.Msg }

// Is makes errors.Is(err, ErrNotFound) true for missing ones.
func (e *SplitError) Is(target error) bool { return e.Missing && target == ErrNotFound }

var (
	// ErrBothApiaries means the actor may not write at the apiary of the
	// other hive of a split.
	ErrBothApiaries = fmt.Errorf("store: a split needs write access at the apiaries of both hives: %w", ErrForbidden)
	// ErrSplitOtherOwner means the daughter would stand at an apiary of
	// another owner.
	ErrSplitOtherOwner = fmt.Errorf("store: split to an apiary of another owner: %w", ErrForbidden)

	errSplitNotFound = &SplitError{Msg: "Split not found", Missing: true}
)

const msgSplitRecords = "The new hive already has records; pass force=true to undo anyway."

// FramesMove takes Count frames from box BoxID of the mother.
type FramesMove struct {
	BoxID string
	Count int
}

// SplitInput is a split of a hive (splitHiveSchema of Stockkarte) as the
// store takes it; the caller validates the fields.
type SplitInput struct {
	Date    time.Time
	NewName string
	// ApiaryID is where the daughter stands; empty is the apiary of the
	// mother.
	ApiaryID         string
	Frames           []FramesMove
	QueenDisposition string
	// QueenID is the queen that moves with MOVED_TO_NEW; empty is the
	// current queen of the mother, if any.
	QueenID string
	Notes   *string
}

// SplitResult names the split and its two hives.
type SplitResult struct {
	SplitID, SourceHiveID, NewHiveID string
}

// SplitHive splits hive id (split.service.ts of Stockkarte) in one
// transaction: a new ACTIVE hive with the settings of the mother, id as
// its parent and one brood box with the frames moved, shaped like the
// lowest brood box of the mother; the brood boxes of the mother lose those
// frames; two SPLIT actions with one split ID and actor as creator.
//
// The actor must be owner or editor of the mother (ErrNotFound if it does
// not reach it, else a *ForbiddenError). Another apiary for the daughter
// needs the same role there (ErrNotFound, *ForbiddenError) and the same
// owner (else ErrSplitOtherOwner). Every box must be a brood box of the
// mother with enough frames, else a *SplitError.
func (s *Store) SplitHive(ctx context.Context, actor Actor, id string, in SplitInput) (SplitResult, error) {
	res := SplitResult{SplitID: s.newID(), SourceHiveID: id, NewHiveID: s.newID()}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		mother, err := writableHive(ctx, tx, actor, id, RoleEditor)
		if err != nil {
			return err
		}
		if err := checkSplitQueen(ctx, tx, id, in); err != nil {
			return err
		}
		apiary := in.ApiaryID
		if apiary == "" {
			apiary = mother.ApiaryID
		}
		if apiary != mother.ApiaryID {
			if _, err := requireRole(ctx, tx, actor, apiary, RoleEditor); err != nil {
				return err
			}
			same, err := ownersMatch(ctx, tx, mother.ApiaryID, apiary)
			if err != nil {
				return err
			}
			if !same {
				return ErrSplitOtherOwner
			}
		}
		boxes, err := boxesOf(ctx, tx, []string{id})
		if err != nil {
			return err
		}
		byID := map[string]Box{}
		var main *Box
		for _, b := range boxes[id] {
			byID[b.ID] = b
			if b.Type == BoxBrood && main == nil {
				main = &b
			}
		}
		taken, total := map[string]int{}, 0
		for _, m := range in.Frames {
			b, ok := byID[m.BoxID]
			switch {
			case !ok:
				return &SplitError{Msg: "Box does not belong to the source hive"}
			case b.Type != BoxBrood:
				return &SplitError{Msg: "Frames can only be moved from brood boxes"}
			case m.Count < 1 || taken[m.BoxID]+m.Count > b.FrameCount:
				return &SplitError{Msg: "Cannot move more frames from a box than it has"}
			}
			taken[m.BoxID] += m.Count
			total += m.Count
		}
		settings, err := json.Marshal(mother.Settings)
		if err != nil {
			return fmt.Errorf("store: split: %w", err)
		}
		now := s.now()
		_, err = tx.ExecContext(ctx, `INSERT INTO hives (id, apiary_id, name, notes, installation_date, status, settings, parent_hive_id,
			created_at, updated_at) VALUES (?, ?, ?, '', ?, ?, ?, ?, ?, ?)`,
			res.NewHiveID, apiary, in.NewName, FormatTime(in.Date), StatusActive, string(settings), id, FormatTime(now), FormatTime(now))
		if err != nil {
			return fmt.Errorf("store: split: %w", err)
		}
		brood := Box{ID: s.newID(), FrameCount: total, MaxFrameCount: DefaultMaxFrameCount, Type: BoxBrood, AddedAt: now}
		if main != nil {
			brood.MaxFrameCount, brood.Variant, brood.FrameSizeID = main.MaxFrameCount, main.Variant, main.FrameSizeID
		}
		if err := insertBoxes(ctx, tx, res.NewHiveID, []Box{brood}); err != nil {
			return err
		}
		for box, n := range taken {
			if _, err := tx.ExecContext(ctx, `UPDATE boxes SET frame_count = frame_count - ? WHERE id = ?`, n, box); err != nil {
				return fmt.Errorf("store: split: %w", err)
			}
		}
		for _, half := range []struct{ hive, role, counterpart string }{
			{id, SplitSource, res.NewHiveID}, {res.NewHiveID, SplitNew, id},
		} {
			err := insertAction(ctx, tx, Action{
				ID: s.newID(), HiveID: half.hive, Type: ActionSplit, Notes: in.Notes, Date: in.Date, CreatedBy: &actor.Sub,
				Split: &Split{SplitID: res.SplitID, Role: half.role, CounterpartHiveID: &half.counterpart, FramesMoved: total,
					QueenDisposition: in.QueenDisposition},
			}, now)
			if err != nil {
				return err
			}
		}
		if in.QueenDisposition == "MOVED_TO_NEW" {
			return s.moveQueenOnSplit(ctx, tx, id, res.NewHiveID, in.QueenID, in.Date, now)
		}
		return nil
	})
	if err != nil {
		return SplitResult{}, err
	}
	return res, nil
}

// splitHalf is one SPLIT action of a split with the apiary of its hive.
type splitHalf struct {
	actionID, hiveID, apiaryID, role string
	framesMoved                      int
}

// splitHalves returns the SPLIT actions of split, by role.
func splitHalves(ctx context.Context, tx *sql.Tx, split string) (map[string]splitHalf, error) {
	rows, err := tx.QueryContext(ctx, `SELECT ac.id, ac.hive_id, h.apiary_id, sp.role, sp.frames_moved FROM split_actions sp
		JOIN actions ac ON ac.id = sp.action_id JOIN hives h ON h.id = ac.hive_id WHERE sp.split_id = ?`, split)
	if err != nil {
		return nil, fmt.Errorf("store: split: %w", err)
	}
	defer rows.Close()
	out := map[string]splitHalf{}
	for rows.Next() {
		var p splitHalf
		if err := rows.Scan(&p.actionID, &p.hiveID, &p.apiaryID, &p.role, &p.framesMoved); err != nil {
			return nil, fmt.Errorf("store: split: %w", err)
		}
		out[p.role] = p
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: split: %w", err)
	}
	return out, nil
}

// otherHalf returns the other SPLIT action of the split of a, if there is
// one, and checks that actor may write at the apiary of its hive (else
// ErrBothApiaries).
func otherHalf(ctx context.Context, tx *sql.Tx, actor Actor, a Action) (*splitHalf, error) {
	halves, err := splitHalves(ctx, tx, a.Split.SplitID)
	if err != nil {
		return nil, err
	}
	for _, p := range halves {
		if p.actionID == a.ID {
			continue
		}
		if _, err := requireRole(ctx, tx, actor, p.apiaryID, RoleEditor); err != nil {
			if errors.Is(err, ErrNotFound) || errors.Is(err, ErrForbidden) {
				return nil, ErrBothApiaries
			}
			return nil, err
		}
		return &p, nil
	}
	return nil, nil
}

// updateSplitAction stores date and notes of the SPLIT action a, which
// was old; see UpdateAction.
func (s *Store) updateSplitAction(ctx context.Context, tx *sql.Tx, actor Actor, old, a Action) error {
	if a.Type != ActionSplit || old.Split == nil {
		return fmt.Errorf("store: a split action keeps its type")
	}
	other, err := otherHalf(ctx, tx, actor, old)
	if err != nil {
		return err
	}
	now := FormatTime(s.now())
	date := FormatTime(a.Date)
	if _, err := tx.ExecContext(ctx, `UPDATE actions SET notes = ?, date = ?, updated_at = ? WHERE id = ?`, a.Notes, date, now, a.ID); err != nil {
		return fmt.Errorf("store: update split action: %w", err)
	}
	if a.Date.Equal(old.Date) {
		return nil
	}
	daughter := ""
	if old.Split.Role == SplitNew {
		daughter = old.HiveID
	}
	if other != nil {
		if _, err := tx.ExecContext(ctx, `UPDATE actions SET date = ?, updated_at = ? WHERE id = ?`, date, now, other.actionID); err != nil {
			return fmt.Errorf("store: update split action: %w", err)
		}
		if other.role == SplitNew {
			daughter = other.hiveID
		}
	}
	if daughter != "" {
		if _, err := tx.ExecContext(ctx, `UPDATE hives SET installation_date = ?, updated_at = ? WHERE id = ?`, date, now, daughter); err != nil {
			return fmt.Errorf("store: update split action: %w", err)
		}
	}
	return nil
}

// deleteSplitPair removes the SPLIT action a and its other half; hives
// and boxes stay.
func deleteSplitPair(ctx context.Context, tx *sql.Tx, actor Actor, a Action) error {
	other, err := otherHalf(ctx, tx, actor, a)
	if err != nil {
		return err
	}
	ids := []string{a.ID}
	if other != nil {
		ids = append(ids, other.actionID)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM actions WHERE id IN (SELECT value FROM json_each(?))`, idList(ids)); err != nil {
		return fmt.Errorf("store: delete split: %w", err)
	}
	return nil
}

// UndoSplit takes split back (undo of split.service.ts): the frames moved
// go back to the lowest brood box of hive id, the mother, up to
// maxBoxFrames; both SPLIT actions and the daughter go, the daughter with
// all it holds, as DeleteHive would.
//
// The actor must be owner or editor at the apiaries of both hives
// (ErrNotFound if it does not reach the mother, a *ForbiddenError, or
// ErrBothApiaries for the daughter). An unknown split, or one of a mother
// the actor does not reach, is a missing *SplitError; a split of another
// hive is a *SplitError. If the daughter has records of its own
// (inspections, other actions, quick checks, hives split from it, entries
// in batches that are no longer untouched PENDING ones) or was itself
// changed since the split (updated_at after created_at), it is a
// conflicting *SplitError naming why without force, and with force only the owner
// may delete them; its treatments are held for the medicine record.
// Boxes do not count: they leave updated_at of the hive as it is.
func (s *Store) UndoSplit(ctx context.Context, actor Actor, id, split string, force bool) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		mother, err := writableHive(ctx, tx, actor, id, RoleEditor)
		if err != nil {
			return err
		}
		halves, err := splitHalves(ctx, tx, split)
		if err != nil {
			return err
		}
		source, okSource := halves[SplitSource]
		daughter, okNew := halves[SplitNew]
		if !okSource || !okNew {
			return errSplitNotFound
		}
		if source.hiveID != id {
			reached, err := reachedHives(ctx, tx, actor, []string{source.hiveID})
			if err != nil {
				return err
			}
			if !reached[source.hiveID] {
				return errSplitNotFound
			}
			return &SplitError{Msg: "Split does not belong to this hive"}
		}
		role, err := requireRole(ctx, tx, actor, daughter.apiaryID, RoleEditor)
		if err != nil {
			if errors.Is(err, ErrNotFound) || errors.Is(err, ErrForbidden) {
				return ErrBothApiaries
			}
			return err
		}
		conflict, err := undoConflict(ctx, tx, id, daughter.hiveID, source.actionID, daughter.actionID)
		if err != nil {
			return err
		}
		if conflict != nil {
			if !force {
				return conflict
			}
			// Deleting records of the daughter cannot be undone: as for
			// DeleteHive, only the owner may.
			if mother.Role != RoleOwner {
				return &ForbiddenError{Role: mother.Role}
			}
			if role != RoleOwner {
				return &ForbiddenError{Role: role}
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE boxes SET frame_count = min(frame_count + ?, ?) WHERE id =
			(SELECT id FROM boxes WHERE hive_id = ? AND type = 'BROOD' ORDER BY position LIMIT 1)`, source.framesMoved, maxBoxFrames, id)
		if err != nil {
			return fmt.Errorf("store: undo split: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM actions WHERE id IN (?, ?)`, source.actionID, daughter.actionID); err != nil {
			return fmt.Errorf("store: undo split: %w", err)
		}
		if err := s.returnQueenOnUndo(ctx, tx, id, daughter.hiveID, s.now()); err != nil {
			return err
		}
		if err := holdAdministrations(ctx, tx, s.loc, s.now(), actor.Sub, `h.id = :hive`, sql.Named("hive", daughter.hiveID)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM hives WHERE id = ?`, daughter.hiveID); err != nil {
			return fmt.Errorf("store: undo split: %w", err)
		}
		return nil
	})
}

// undoConflict is the conflicting *SplitError of undoing a split of
// mother whose daughter is hive, nil if nothing stands in the way; source
// and daughter are the two SPLIT actions, which do not count, nor does the
// queen the split moved: returnQueenOnUndo brings her back.
func undoConflict(ctx context.Context, tx *sql.Tx, mother, hive, source, daughter string) (*SplitError, error) {
	var inspections, actions, quickChecks, varroaCounts, offspring, batches, queens int
	var created, updated string
	err := tx.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM inspections WHERE hive_id = :hive),
		(SELECT count(*) FROM actions WHERE hive_id = :hive AND id NOT IN (:source, :new)),
		(SELECT count(*) FROM quick_checks WHERE hive_id = :hive),
		(SELECT count(*) FROM varroa_counts WHERE hive_id = :hive),
		(SELECT count(*) FROM hives WHERE parent_hive_id = :hive),
		(SELECT count(*) FROM batch_inspection_hives WHERE hive_id = :hive AND (status <> 'PENDING' OR skipped_count > 0)),
		(SELECT count(*) FROM queens WHERE hive_id = :hive AND id NOT IN (SELECT queen_id FROM queen_events WHERE kind = 'SPLIT'
			AND from_hive_id = :mother AND to_hive_id = :hive)),
		created_at, updated_at
		FROM hives WHERE id = :hive`,
		sql.Named("hive", hive), sql.Named("source", source), sql.Named("new", daughter), sql.Named("mother", mother)).
		Scan(&inspections, &actions, &quickChecks, &varroaCounts, &offspring, &batches, &queens, &created, &updated)
	if err != nil {
		return nil, fmt.Errorf("store: undo split: %w", err)
	}
	e := &SplitError{Msg: msgSplitRecords, Conflict: true}
	for _, c := range []struct {
		n      int
		reason string
	}{
		{inspections, ReasonInspections},
		{actions, ReasonActions},
		{quickChecks, ReasonQuickChecks},
		{varroaCounts, ReasonVarroaCounts},
		{offspring, ReasonOffspring},
		{batches, ReasonBatches},
		{queens, ReasonQueens},
	} {
		if c.n > 0 {
			e.Reasons = append(e.Reasons, c.reason)
		}
	}
	// The stamps share one format, so comparing the text is comparing
	// the times.
	if updated > created {
		at, err := parseTime(updated)
		if err != nil {
			return nil, fmt.Errorf("store: undo split: %w", err)
		}
		e.Reasons = append(e.Reasons, ReasonDaughterChanged)
		e.ChangedAt = at
	}
	if len(e.Reasons) == 0 {
		return nil, nil
	}
	return e, nil
}

// HiveRef is a hive linked to another by a split: id, name and status.
type HiveRef struct {
	ID, Name, Status string
}

// Lineage is where a hive comes from and what was split from it, as far
// as one actor reaches those hives.
type Lineage struct {
	// Parent is the mother, nil without one or if the actor does not
	// reach it.
	Parent *HiveRef
	// Offspring are the daughters the actor reaches, by name.
	Offspring []HiveRef
}

// lineageOf returns the lineage of hive h as actor sees it, with one
// query.
func lineageOf(ctx context.Context, q querier, actor Actor, h Hive) (Lineage, error) {
	l := Lineage{Offspring: []HiveRef{}}
	parent := ""
	if h.ParentHiveID != nil {
		parent = *h.ParentHiveID
	}
	rows, err := q.QueryContext(ctx, accessCTE+`SELECT h.id, h.name, h.status FROM hives h JOIN access x ON x.apiary_id = h.apiary_id
		WHERE h.id = :parent OR h.parent_hive_id = :id ORDER BY h.name, h.id`,
		actor.args(sql.Named("parent", parent), sql.Named("id", h.ID))...)
	if err != nil {
		return Lineage{}, fmt.Errorf("store: lineage: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var r HiveRef
		if err := rows.Scan(&r.ID, &r.Name, &r.Status); err != nil {
			return Lineage{}, fmt.Errorf("store: lineage: %w", err)
		}
		if r.ID == parent {
			l.Parent = &r
		} else {
			l.Offspring = append(l.Offspring, r)
		}
	}
	if err := rows.Err(); err != nil {
		return Lineage{}, fmt.Errorf("store: lineage: %w", err)
	}
	return l, nil
}
