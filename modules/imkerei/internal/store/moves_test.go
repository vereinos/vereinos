package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

// moveFixture is a share fixture with a second apiary B of the owner,
// shared with the editor.
type moveFixture struct {
	*shareFixture
	b Apiary
}

func newMoveFixture(t *testing.T) moveFixture {
	t.Helper()
	ctx := context.Background()
	f := moveFixture{shareFixture: newShareFixture(t)}
	var err error
	if f.b, err = f.s.CreateApiary(ctx, f.owner, Apiary{Name: "Heide"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.AddMember(ctx, f.owner, f.b.ID, "ed", RoleEditor); err != nil {
		t.Fatal(err)
	}
	return f
}

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 10, 0, 0, 0, time.UTC) }

// TestMoveHives: a move sets the apiary, writes a row with both apiaries,
// the day and the name copies, and the quick checks go along.
func TestMoveHives(t *testing.T) {
	ctx := context.Background()
	f := newMoveFixture(t)
	s := f.s
	hive := f.hive.ID
	check, err := s.CreateQuickCheck(ctx, f.owner, QuickCheck{ApiaryID: f.a.ID, HiveID: &hive, Date: day(2026, 10, 20)})
	if err != nil {
		t.Fatal(err)
	}
	notes := "Raps"
	moves, err := s.MoveHives(ctx, f.editor, []string{hive}, f.b.ID, day(2026, 10, 25), &notes)
	if err != nil {
		t.Fatal(err)
	}
	if len(moves) != 1 {
		t.Fatalf("moves: %+v", moves)
	}
	h, err := s.Hive(ctx, f.owner, hive)
	if err != nil || h.ApiaryID != f.b.ID {
		t.Fatalf("hive after the move: %+v, %v", h, err)
	}
	list, err := s.HiveMoves(ctx, f.owner, hive)
	if err != nil || len(list) != 1 {
		t.Fatalf("moves of the hive: %+v, %v", list, err)
	}
	m := list[0]
	want := time.Date(2026, 10, 25, 0, 0, 0, 0, s.loc)
	if *m.FromApiaryID != f.a.ID || *m.ToApiaryID != f.b.ID || *m.FromName != "Garten" || *m.ToName != "Heide" || !m.Date.Equal(want) ||
		*m.Notes != "Raps" || *m.CreatedBy != "ed" || !m.Latest || m.GroupID == "" {
		t.Errorf("move: %+v", m)
	}
	c, err := s.QuickCheck(ctx, f.owner, check.ID)
	if err != nil || c.ApiaryID != f.b.ID {
		t.Errorf("quick check after the move: %+v, %v", c, err)
	}
	// The name copy outlives the apiary.
	if _, err := s.UpdateApiary(ctx, f.owner, f.a.ID, func(a *Apiary) error { a.Name = "Garten neu"; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeleteApiary(ctx, f.owner, f.a.ID); err != nil {
		t.Fatal(err)
	}
	list, err = s.HiveMoves(ctx, f.owner, hive)
	if err != nil || len(list) != 1 || list[0].FromApiaryID != nil || list[0].FromName == nil || *list[0].FromName != "Garten" {
		t.Fatalf("move after the apiary was deleted: %+v, %v", list, err)
	}
	if err := s.UndoMove(ctx, f.owner, hive, list[0].ID); !errors.Is(err, ErrMoveSourceGone) {
		t.Errorf("undo to a deleted apiary: %v", err)
	}
}

// TestMoveHivesGroup: hives moved together share a group.
func TestMoveHivesGroup(t *testing.T) {
	ctx := context.Background()
	f := newMoveFixture(t)
	s := f.s
	second, err := s.CreateHive(ctx, f.owner, Hive{ApiaryID: f.a.ID, Name: "Zwei"})
	if err != nil {
		t.Fatal(err)
	}
	moves, err := s.MoveHives(ctx, f.owner, []string{f.hive.ID, second.ID}, f.b.ID, day(2026, 10, 26), nil)
	if err != nil || len(moves) != 2 || moves[0].GroupID != moves[1].GroupID || moves[0].HiveID != f.hive.ID {
		t.Fatalf("moves: %+v, %v", moves, err)
	}
	hives, err := s.Hives(ctx, f.owner, HiveFilter{ApiaryID: f.b.ID})
	if err != nil || len(hives) != 2 {
		t.Fatalf("hives at B: %+v, %v", hives, err)
	}
}

// TestMoveHivesRefused: the errors of a move; nothing is stored.
func TestMoveHivesRefused(t *testing.T) {
	ctx := context.Background()
	f := newMoveFixture(t)
	s := f.s
	if _, err := s.MoveHives(ctx, f.owner, []string{f.hive.ID}, f.b.ID, day(2026, 10, 20), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MoveHives(ctx, f.owner, []string{f.hive.ID}, f.a.ID, day(2026, 10, 22), nil); err != nil {
		t.Fatal(err)
	}
	own, err := s.CreateApiary(ctx, f.owner, Apiary{Name: "Feld"})
	if err != nil {
		t.Fatal(err)
	}
	notShared, err := s.CreateApiary(ctx, f.owner, Apiary{Name: "Moor"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddMember(ctx, f.owner, notShared.ID, "ed", RoleViewer); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		actor Actor
		to    string
		date  time.Time
		want  error
	}{
		{"future", f.owner, own.ID, day(2026, 10, 27), ErrMoveFuture},
		{"before the last move", f.owner, own.ID, day(2026, 10, 21), ErrMoveBeforeLast},
		{"same apiary", f.owner, f.a.ID, day(2026, 10, 26), ErrMoveSameApiary},
		{"other owner", f.otherOwner, f.a.ID, day(2026, 10, 26), ErrNotFound},
		{"to an apiary of another owner", f.owner, f.other.ID, day(2026, 10, 26), ErrNotFound},
		{"editor without role at the target", f.editor, own.ID, day(2026, 10, 26), ErrNotFound},
		{"viewer", f.viewer, f.b.ID, day(2026, 10, 26), ErrForbidden},
		{"viewer at the target", f.editor, notShared.ID, day(2026, 10, 26), ErrForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := s.MoveHives(ctx, tc.actor, []string{f.hive.ID}, tc.to, tc.date, nil)
			if !errors.Is(err, tc.want) {
				t.Errorf("error %v, want %v", err, tc.want)
			}
		})
	}
	// The other owner gives the editor its apiary: still not a move to it.
	if _, err := s.AddMember(ctx, f.otherOwner, f.other.ID, "o", RoleEditor); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MoveHives(ctx, f.owner, []string{f.hive.ID}, f.other.ID, day(2026, 10, 26), nil); !errors.Is(err, ErrOtherOwner) {
		t.Errorf("move to another owner: %v", err)
	}
	h, err := s.Hive(ctx, f.owner, f.hive.ID)
	if err != nil || h.ApiaryID != f.a.ID {
		t.Errorf("hive after refused moves: %+v, %v", h, err)
	}
}

// TestMoveOpenHarvest: a hive in an unfinished harvest at its apiary
// stays; once it is finished, the harvest keeps naming the old apiary and
// the HARVEST action shows it.
func TestMoveOpenHarvest(t *testing.T) {
	ctx := context.Background()
	f := newMoveFixture(t)
	s := f.s
	hv, err := s.CreateHarvest(ctx, f.owner, HarvestInput{ApiaryID: f.a.ID, Date: day(2026, 10, 10),
		Hives: []HarvestHiveInput{{HiveID: f.hive.ID, FramesTaken: 4}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.MoveHives(ctx, f.owner, []string{f.hive.ID}, f.b.ID, day(2026, 10, 20), nil); !errors.Is(err, ErrMoveOpenHarvest) {
		t.Fatalf("move in an open harvest: %v", err)
	}
	if _, err := s.UpdateHive(ctx, f.owner, f.hive.ID, func(h *Hive) error { h.ApiaryID = f.b.ID; return nil }); !errors.Is(err, ErrMoveOpenHarvest) {
		t.Fatalf("PATCH in an open harvest: %v", err)
	}
	if _, err := s.SetHarvestWeight(ctx, f.owner, hv.ID, 12, "kg"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.FinalizeHarvest(ctx, f.owner, hv.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MoveHives(ctx, f.owner, []string{f.hive.ID}, f.b.ID, day(2026, 10, 20), nil); err != nil {
		t.Fatal(err)
	}
	got, err := s.Harvest(ctx, f.owner, hv.ID)
	if err != nil || got.ApiaryID != f.a.ID {
		t.Fatalf("harvest after the move: %+v, %v", got, err)
	}
	for _, tc := range []struct {
		actor Actor
		id    *string
		name  *string
	}{{f.owner, &f.a.ID, ref("Garten")}, {f.editor, &f.a.ID, ref("Garten")}} {
		list, err := s.Actions(ctx, tc.actor, ActionFilter{HiveID: f.hive.ID, Type: ActionHarvest})
		if err != nil || len(list) != 1 || list[0].HarvestApiary == nil {
			t.Fatalf("HARVEST actions: %+v, %v", list, err)
		}
		if a := list[0].HarvestApiary; *a.ID != *tc.id || *a.Name != *tc.name {
			t.Errorf("%s: apiary of the harvest %+v", tc.actor.Sub, a)
		}
	}
	// A helper of B only does not see the name of A.
	if _, err := s.AddMember(ctx, f.owner, f.b.ID, "st", RoleViewer); err != nil {
		t.Fatal(err)
	}
	list, err := s.Actions(ctx, f.stranger, ActionFilter{HiveID: f.hive.ID, Type: ActionHarvest})
	if err != nil || len(list) != 1 || list[0].HarvestApiary == nil || list[0].HarvestApiary.ID != nil || list[0].HarvestApiary.Name != nil {
		t.Fatalf("HARVEST actions of a helper of B: %+v, %v", list, err)
	}
	moves, err := s.HiveMoves(ctx, f.stranger, f.hive.ID)
	if err != nil || len(moves) != 1 || moves[0].FromName != nil || moves[0].FromApiaryID != nil || *moves[0].ToName != "Heide" {
		t.Fatalf("moves seen by a helper of B: %+v, %v", moves, err)
	}
	// Once A is deleted, its name copy shows to the owner only.
	if _, err := s.DeleteApiary(ctx, f.owner, f.a.ID); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		actor Actor
		name  *string
	}{{f.owner, ref("Garten")}, {f.editor, nil}, {f.stranger, nil}} {
		moves, err := s.HiveMoves(ctx, tc.actor, f.hive.ID)
		if err != nil || len(moves) != 1 || moves[0].FromApiaryID != nil || *moves[0].ToName != "Heide" {
			t.Fatalf("%s: moves after A was deleted: %+v, %v", tc.actor.Sub, moves, err)
		}
		if got := moves[0].FromName; (got == nil) != (tc.name == nil) || got != nil && *got != *tc.name {
			t.Errorf("%s: name of the deleted apiary %v, want %v", tc.actor.Sub, got, tc.name)
		}
	}
}

// TestUpdateHiveWritesMove: a new apiary by UpdateHive is a move of
// today.
func TestUpdateHiveWritesMove(t *testing.T) {
	ctx := context.Background()
	f := newMoveFixture(t)
	s := f.s
	if _, err := s.UpdateHive(ctx, f.editor, f.hive.ID, func(h *Hive) error { h.ApiaryID = f.b.ID; return nil }); err != nil {
		t.Fatal(err)
	}
	list, err := s.HiveMoves(ctx, f.owner, f.hive.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("moves: %+v, %v", list, err)
	}
	if want := time.Date(2026, 10, 26, 0, 0, 0, 0, s.loc); !list[0].Date.Equal(want) || *list[0].ToApiaryID != f.b.ID || list[0].Notes != nil {
		t.Errorf("move: %+v", list[0])
	}
	// Without a change of the apiary, no move.
	if _, err := s.UpdateHive(ctx, f.editor, f.hive.ID, func(h *Hive) error { h.Name = "Neu"; return nil }); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.HiveMoves(ctx, f.owner, f.hive.ID); len(list) != 1 {
		t.Errorf("moves after a rename: %d", len(list))
	}
}

// TestUndoMove: only the latest move goes, and the hive is back.
func TestUndoMove(t *testing.T) {
	ctx := context.Background()
	f := newMoveFixture(t)
	s := f.s
	first, err := s.MoveHives(ctx, f.owner, []string{f.hive.ID}, f.b.ID, day(2026, 10, 20), nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.MoveHives(ctx, f.owner, []string{f.hive.ID}, f.a.ID, day(2026, 10, 20), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UndoMove(ctx, f.owner, f.hive.ID, first[0].ID); !errors.Is(err, ErrMoveNotLatest) {
		t.Fatalf("undo of an older move: %v", err)
	}
	if err := s.UndoMove(ctx, f.viewer, f.hive.ID, second[0].ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("undo by a viewer: %v", err)
	}
	if err := s.UndoMove(ctx, f.owner, f.hive.ID, "nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("undo of an unknown move: %v", err)
	}
	if err := s.UndoMove(ctx, f.editor, f.hive.ID, second[0].ID); err != nil {
		t.Fatal(err)
	}
	h, err := s.Hive(ctx, f.owner, f.hive.ID)
	if err != nil || h.ApiaryID != f.b.ID {
		t.Fatalf("hive after the undo: %+v, %v", h, err)
	}
	if err := s.UndoMove(ctx, f.owner, f.hive.ID, first[0].ID); err != nil {
		t.Fatal(err)
	}
	h, err = s.Hive(ctx, f.owner, f.hive.ID)
	if err != nil || h.ApiaryID != f.a.ID {
		t.Fatalf("hive after the second undo: %+v, %v", h, err)
	}
	if list, _ := s.HiveMoves(ctx, f.owner, f.hive.ID); len(list) != 0 {
		t.Errorf("moves left: %+v", list)
	}
}

// TestMovesExportErase: the export holds the moves at own hives and the
// links of moves at apiaries of others; erase unlinks the author.
func TestMovesExportErase(t *testing.T) {
	ctx := context.Background()
	f := newMoveFixture(t)
	s := f.s
	moves, err := s.MoveHives(ctx, f.editor, []string{f.hive.ID}, f.b.ID, day(2026, 10, 20), nil)
	if err != nil {
		t.Fatal(err)
	}
	keeper, err := s.Export(ctx, "o")
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, a := range keeper.Apiaries {
		for _, h := range a.Hives {
			found = found || len(h.Moves) == 1 && h.Moves[0].ID == moves[0].ID
		}
	}
	if !found {
		t.Errorf("the keeper's export lacks the move: %+v", keeper.Apiaries)
	}
	helper, err := s.Export(ctx, "ed")
	if err != nil {
		t.Fatal(err)
	}
	if len(helper.AuthoredMoves) != 1 || helper.AuthoredMoves[0].ID != moves[0].ID {
		t.Errorf("authored moves: %+v", helper.AuthoredMoves)
	}
	if err := s.Erase(ctx, "ed"); err != nil {
		t.Fatal(err)
	}
	list, err := s.HiveMoves(ctx, f.owner, f.hive.ID)
	if err != nil || len(list) != 1 || list[0].CreatedBy != nil {
		t.Fatalf("move after erasing its author: %+v, %v", list, err)
	}
	if err := s.Erase(ctx, "o"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM hive_moves`).Scan(&n); err != nil || n != 0 {
		t.Errorf("moves after erasing the keeper: %d, %v", n, err)
	}
}

// TestMoveTakesAlong: an open task, the varroa counts and the queen of a
// hive follow it to the new apiary, by a move, its undo and a change of
// the apiary in UpdateHive; helpers of the old apiary lose them.
func TestMoveTakesAlong(t *testing.T) {
	ctx := context.Background()
	f := newMoveFixture(t)
	s := f.s
	hive := f.hive.ID
	if _, err := s.CreateInspection(ctx, f.owner, Inspection{HiveID: hive, Date: f.now.Add(-time.Hour), Observations: flags("low_stores")}); err != nil {
		t.Fatal(err)
	}
	count, err := s.CreateVarroaCount(ctx, f.owner, fall(hive, "2026-10-25", 3, 6))
	if err != nil {
		t.Fatal(err)
	}
	queen, err := s.CreateQueen(ctx, f.owner, Queen{HiveID: &hive})
	if err != nil {
		t.Fatal(err)
	}
	at := func(step, apiary string) {
		t.Helper()
		tasks, err := s.Tasks(ctx, f.owner, "")
		if err != nil || len(tasks) != 1 || tasks[0].ApiaryID != apiary || tasks[0].Status != "OPEN" {
			t.Fatalf("%s: tasks %+v, %v", step, tasks, err)
		}
		c, err := s.VarroaCount(ctx, f.owner, count.ID)
		if err != nil || c.ApiaryID != apiary {
			t.Fatalf("%s: varroa count %+v, %v", step, c, err)
		}
		q, err := s.Queen(ctx, f.owner, queen.ID)
		if err != nil || q.ApiaryID == nil || *q.ApiaryID != apiary || q.HiveID == nil || *q.HiveID != hive || q.Status != QueenActive {
			t.Fatalf("%s: queen %+v, %v", step, q, err)
		}
		h, err := s.Hive(ctx, f.owner, hive)
		if err != nil || h.ActiveQueen == nil || h.ActiveQueen.ID != queen.ID {
			t.Fatalf("%s: hive %+v, %v", step, h, err)
		}
		// The viewer has a share of A only.
		viewerSees := apiary == f.a.ID
		if tasks, err := s.Tasks(ctx, f.viewer, ""); err != nil || (len(tasks) == 1) != viewerSees {
			t.Errorf("%s: tasks of the viewer %+v, %v", step, tasks, err)
		}
		if _, err := s.VarroaCount(ctx, f.viewer, count.ID); (err == nil) != viewerSees {
			t.Errorf("%s: varroa count for the viewer: %v", step, err)
		}
		if _, err := s.Queen(ctx, f.viewer, queen.ID); (err == nil) != viewerSees {
			t.Errorf("%s: queen for the viewer: %v", step, err)
		}
	}
	at("before", f.a.ID)
	moves, err := s.MoveHives(ctx, f.editor, []string{hive}, f.b.ID, *f.now, nil)
	if err != nil {
		t.Fatal(err)
	}
	at("moved", f.b.ID)
	if err := s.UndoMove(ctx, f.owner, hive, moves[0].ID); err != nil {
		t.Fatal(err)
	}
	at("undone", f.a.ID)
	if _, err := s.UpdateHive(ctx, f.owner, hive, func(h *Hive) error { h.ApiaryID = f.b.ID; return nil }); err != nil {
		t.Fatal(err)
	}
	at("changed in the form", f.b.ID)
}
