package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Box types, the enum BoxType of Stockkarte.
const (
	BoxBrood  = "BROOD"
	BoxHoney  = "HONEY"
	BoxFeeder = "FEEDER"
)

// DefaultMaxFrameCount is the capacity of a box without one given.
const DefaultMaxFrameCount = 10

// Box is a Zarge of a hive (Box of Stockkarte).
type Box struct {
	ID            string
	HiveID        string
	Position      int
	FrameCount    int
	MaxFrameCount int
	HasExcluder   bool
	Type          string
	Variant       *string
	FrameSizeID   *string
	Color         *string
	// AddedAt is when the box came to the hive. Zero on input keeps the
	// time of the old box with the same ID, else with the same position,
	// else it is now.
	AddedAt    time.Time
	Winterized bool
}

const boxColumns = `b.id, b.hive_id, b.position, b.frame_count, b.max_frame_count, b.has_excluder, b.type, b.variant,
	b.frame_size_id, b.color, b.added_at, b.winterized`

func scanBox(row scanner) (Box, error) {
	var b Box
	var variant, frameSize, color sql.NullString
	var added string
	if err := row.Scan(&b.ID, &b.HiveID, &b.Position, &b.FrameCount, &b.MaxFrameCount, &b.HasExcluder, &b.Type,
		&variant, &frameSize, &color, &added, &b.Winterized); err != nil {
		return Box{}, err
	}
	b.Variant, b.FrameSizeID, b.Color = optString(variant), optString(frameSize), optString(color)
	var err error
	if b.AddedAt, err = parseTime(added); err != nil {
		return Box{}, err
	}
	return b, nil
}

type boxConfigChange struct {
	config BoxConfiguration
	note   string
}

// boxChange compares the boxes before and after a change as updateBoxes
// of Stockkarte does: by their number and the sum of their frames. ok is
// false if neither changed.
func boxChange(before, after []Box) (c boxConfigChange, ok bool) {
	frames := func(list []Box) int {
		n := 0
		for _, b := range list {
			n += b.FrameCount
		}
		return n
	}
	oldFrames, newFrames := frames(before), frames(after)
	if len(before) == len(after) && oldFrames == newFrames {
		return c, false
	}
	sorted := slices.Clone(after)
	slices.SortFunc(sorted, func(a, b Box) int { return a.Position - b.Position })
	summary := make([]BoxSummary, len(sorted))
	for i, b := range sorted {
		summary[i] = BoxSummary{Type: b.Type, FrameCount: b.FrameCount}
	}
	c.config = BoxConfiguration{
		BoxesAdded: max(0, len(after)-len(before)), BoxesRemoved: max(0, len(before)-len(after)),
		FramesAdded: max(0, newFrames-oldFrames), FramesRemoved: max(0, oldFrames-newFrames),
		TotalBoxes: len(after), TotalFrames: newFrames, Boxes: summary,
	}
	// signedCount of Stockkarte; the note stays English like there.
	var parts []string
	for _, p := range []struct {
		n          int
		sign, unit string
	}{
		{c.config.BoxesAdded, "+", "boxes"}, {c.config.BoxesRemoved, "-", "boxes"},
		{c.config.FramesAdded, "+", "frames"}, {c.config.FramesRemoved, "-", "frames"},
	} {
		if p.n > 0 {
			parts = append(parts, p.sign+strconv.Itoa(p.n)+" "+p.unit)
		}
	}
	c.note = "Box configuration updated: " + strings.Join(parts, " ")
	return c, true
}

func optString(s sql.NullString) *string {
	if !s.Valid {
		return nil
	}
	return &s.String
}

// idList is the argument of json_each for a list of IDs: a constant
// number of queries for any number of hives.
func idList(ids []string) string {
	b, _ := json.Marshal(ids) // a []string always marshals
	return string(b)
}

// boxesOf returns the boxes of the hives ids by hive, each by position.
func boxesOf(ctx context.Context, q querier, ids []string) (map[string][]Box, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+boxColumns+` FROM boxes b
		WHERE b.hive_id IN (SELECT value FROM json_each(?)) ORDER BY b.hive_id, b.position`, idList(ids))
	if err != nil {
		return nil, fmt.Errorf("store: boxes: %w", err)
	}
	defer rows.Close()
	out := map[string][]Box{}
	for rows.Next() {
		b, err := scanBox(rows)
		if err != nil {
			return nil, fmt.Errorf("store: boxes: %w", err)
		}
		out[b.HiveID] = append(out[b.HiveID], b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: boxes: %w", err)
	}
	return out, nil
}

// insertBoxes stores boxes for hive; IDs and times must be set.
func insertBoxes(ctx context.Context, tx *sql.Tx, hive string, boxes []Box) error {
	for _, b := range boxes {
		if b.MaxFrameCount == 0 {
			b.MaxFrameCount = DefaultMaxFrameCount
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO boxes (id, hive_id, position, frame_count, max_frame_count, has_excluder, type, variant,
			frame_size_id, color, added_at, winterized) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			b.ID, hive, b.Position, b.FrameCount, b.MaxFrameCount, b.HasExcluder, b.Type, b.Variant,
			b.FrameSizeID, b.Color, FormatTime(b.AddedAt), b.Winterized)
		if err != nil {
			return fmt.Errorf("store: insert box: %w", err)
		}
	}
	return nil
}

// ReplaceBoxes replaces all boxes of hive id with boxes (updateBoxes of
// Stockkarte), where actor must be owner or editor. A box keeps its ID if
// it names an old box of this hive, else it gets a new one. The caller
// validates the boxes. If the number of boxes or the sum of their frames
// changes, a BOX_CONFIGURATION action without creator records it in the
// same transaction.
func (s *Store) ReplaceBoxes(ctx context.Context, actor Actor, id string, boxes []Box) (Hive, error) {
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := writableHive(ctx, tx, actor, id, RoleEditor); err != nil {
			return err
		}
		old, err := boxesOf(ctx, tx, []string{id})
		if err != nil {
			return err
		}
		byID, byPosition := map[string]Box{}, map[int]Box{}
		for _, b := range old[id] {
			byID[b.ID], byPosition[b.Position] = b, b
		}
		now := s.now()
		kept := map[string]bool{}
		boxes = append([]Box(nil), boxes...)
		for i := range boxes {
			b := &boxes[i]
			prev, same := byID[b.ID]
			if same && !kept[b.ID] {
				kept[b.ID] = true
			} else {
				same = false
				b.ID = s.newID()
			}
			if b.AddedAt.IsZero() {
				b.AddedAt = now
				if same {
					b.AddedAt = prev.AddedAt
				} else if p, ok := byPosition[b.Position]; ok {
					b.AddedAt = p.AddedAt
				}
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM boxes WHERE hive_id = ?`, id); err != nil {
			return fmt.Errorf("store: replace boxes: %w", err)
		}
		if err := insertBoxes(ctx, tx, id, boxes); err != nil {
			return err
		}
		change, ok := boxChange(old[id], boxes)
		if !ok {
			return nil
		}
		return insertAction(ctx, tx, Action{
			ID: s.newID(), HiveID: id, Type: ActionBoxConfiguration, Notes: &change.note, Date: now, BoxConfiguration: &change.config,
		}, now)
	})
	if err != nil {
		return Hive{}, err
	}
	return s.Hive(ctx, actor, id)
}
