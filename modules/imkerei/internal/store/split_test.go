package store

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"
)

// TestMigration0007 runs migration 0007 on a database of stage 1c-ii-c
// with rows in every table: they stay as they were, parent_hive_id is
// NULL, and the new tables are empty.
func TestMigration0007(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "imkerei.db")
	old := fstest.MapFS{}
	names, err := fs.Glob(migrationFiles, "migrations/000[1-6]_*.sql")
	if err != nil || len(names) != 6 {
		t.Fatalf("migrations 1 to 6: %v, %v", names, err)
	}
	for _, name := range names {
		body, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		old[name] = &fstest.MapFile{Data: body}
	}
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	const (
		apiary = "00000000-0000-4000-8000-000000000001"
		hive   = "00000000-0000-4000-8000-000000000003"
		insp   = "00000000-0000-4000-8000-000000000008"
		batch  = "00000000-0000-4000-8000-000000000020"
	)
	for _, q := range []string{
		`INSERT INTO apiaries VALUES ('` + apiary + `', 'sub-a', 'Garten', 'Chemnitz', 50.83, 12.92, 'data_driven', '2026-10-01T10:00:00.000Z', '2026-10-02T10:00:00.000Z')`,
		`INSERT INTO hives VALUES ('` + hive + `', '` + apiary + `', 'Volk 1', 'sanft', '2026-04-15T00:00:00.000Z', 'DEAD', 0, 2, '{}', '2026-10-01T10:00:00.000Z', '2026-10-01T10:00:00.000Z')`,
		`INSERT INTO apiary_members VALUES ('00000000-0000-4000-8000-000000000005', '` + apiary + `', 'sub-b', 'EDITOR', 'ACTIVE', '2026-10-03T10:00:00.000Z', NULL)`,
		`INSERT INTO boxes VALUES ('00000000-0000-4000-8000-000000000006', '` + hive + `', 0, 8, 10, 0, 'BROOD', 'ZANDER', NULL, NULL, '2026-10-01T10:00:00.000Z', 0)`,
		`INSERT INTO inspections VALUES ('` + insp + `', '` + hive + `', '2026-10-20T10:00:00.000Z', 1, NULL, NULL, 'Weiselzelle', 'COMPLETED', 'sub-b', NULL, NULL, NULL, NULL, '2026-10-20T11:00:00.000Z', '2026-10-20T11:00:00.000Z')`,
		`INSERT INTO inspection_observations VALUES ('00000000-0000-4000-8000-000000000009', '` + insp + `', 'additional_calm', NULL, NULL, 1)`,
		`INSERT INTO missing_authors VALUES ('sub-x', '2026-10-21T10:00:00.000Z')`,
		`INSERT INTO actions VALUES ('00000000-0000-4000-8000-000000000010', '` + hive + `', '` + insp + `', 'FRAME', NULL, '2026-10-20T10:00:00.000Z', 'sub-b', '2026-10-20T11:00:00.000Z', '2026-10-20T11:00:00.000Z')`,
		`INSERT INTO frame_actions VALUES ('00000000-0000-4000-8000-000000000010', 2)`,
		`INSERT INTO actions VALUES ('00000000-0000-4000-8000-000000000011', '` + hive + `', NULL, 'FEEDING', 'abends', '2026-10-21T18:00:00.000Z', 'sub-a', '2026-10-21T18:00:00.000Z', '2026-10-21T18:00:00.000Z')`,
		`INSERT INTO feeding_actions VALUES ('00000000-0000-4000-8000-000000000011', 'FONDANT', 1, 'kg', NULL, 'FONDANT', 1, 'kg', 1000, NULL, 77, 770, NULL)`,
		`INSERT INTO actions VALUES ('00000000-0000-4000-8000-000000000012', '` + hive + `', NULL, 'BOX_CONFIGURATION', 'Box configuration updated', '2026-10-22T10:00:00.000Z', NULL, '2026-10-22T10:00:00.000Z', '2026-10-22T10:00:00.000Z')`,
		`INSERT INTO box_configuration_actions VALUES ('00000000-0000-4000-8000-000000000012', 1, 0, 8, 0, 1, 8, '[{"type":"BROOD","frameCount":8}]')`,
		`INSERT INTO actions VALUES ('00000000-0000-4000-8000-000000000013', '` + hive + `', NULL, 'MAINTENANCE', NULL, '2026-10-23T10:00:00.000Z', 'sub-a', '2026-10-23T10:00:00.000Z', '2026-10-23T10:00:00.000Z')`,
		`INSERT INTO maintenance_actions VALUES ('00000000-0000-4000-8000-000000000013', 'COVER', 'CLEANED')`,
		`INSERT INTO batch_inspections VALUES ('` + batch + `', '` + apiary + `', 'Runde', 'IN_PROGRESS', '2026-10-24T10:00:00.000Z', NULL, '2026-10-24T09:00:00.000Z', '2026-10-24T10:00:00.000Z')`,
		`INSERT INTO batch_inspection_hives VALUES ('00000000-0000-4000-8000-000000000021', '` + batch + `', '` + hive + `', 0, 'COMPLETED', '` + insp + `', '2026-10-24T10:30:00.000Z', 1)`,
		`INSERT INTO quick_checks VALUES ('00000000-0000-4000-8000-000000000022', '` + apiary + `', '` + hive + `', '2026-10-25T10:00:00.000Z', 'ruhig', '["calm"]', 'sub-b', '2026-10-25T10:00:00.000Z', '2026-10-25T10:00:00.000Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	before := &Store{db: db}
	if v := userVersion(t, before); v != 6 {
		t.Fatalf("user_version of the 1c-ii-c database = %d", v)
	}
	tables := []string{"apiaries", "hives", "apiary_members", "boxes", "inspections", "inspection_observations", "missing_authors",
		"actions", "feeding_actions", "frame_actions", "box_configuration_actions", "maintenance_actions",
		"batch_inspections", "batch_inspection_hives", "quick_checks"}
	was := map[string]string{}
	for _, table := range tables {
		if was[table] = dump(t, before, table); was[table] == "" {
			t.Fatalf("no rows in %s", table)
		}
	}
	_ = db.Close()

	s := open(t, path)
	if v := userVersion(t, s); v != latest(t) {
		t.Fatalf("user_version after migration = %d", v)
	}
	for _, table := range tables {
		if got := dump(t, s, table); got != was[table] {
			t.Errorf("%s changed:\n%s\nwas\n%s", table, got, was[table])
		}
	}
	var parents int
	if err := s.db.QueryRow(`SELECT count(*) FROM hives WHERE parent_hive_id IS NOT NULL`).Scan(&parents); err != nil || parents != 0 {
		t.Errorf("parent_hive_id after migration: %d, %v", parents, err)
	}
	for _, table := range []string{"status_change_actions", "split_actions"} {
		if got := dump(t, s, table); got != "" {
			t.Errorf("%s after migration: %s", table, got)
		}
	}
	// The old data works with the new queries; without a status change
	// the status stays.
	owner := Owner("sub-a")
	h, err := s.Hive(ctx, owner, hive)
	if err != nil || h.ParentHiveID != nil || h.Lineage == nil || h.Lineage.Parent != nil || len(h.Lineage.Offspring) != 0 || h.Status != StatusDead {
		t.Fatalf("hive after migration: %+v, %v", h, err)
	}
	list, err := s.Actions(ctx, owner, ActionFilter{HiveID: hive})
	if err != nil || len(list) != 4 {
		t.Fatalf("actions after migration: %+v, %v", list, err)
	}
	if err := s.DeleteAction(ctx, owner, "00000000-0000-4000-8000-000000000013"); err != nil {
		t.Fatal(err)
	}
	if h, _ := s.Hive(ctx, owner, hive); h.Status != StatusDead {
		t.Errorf("status after deleting an action: %s", h.Status)
	}
}

// splitFixture is the share fixture with a hive of two brood boxes (8
// and 10 frames) and a honey box.
func splitFixture(t *testing.T) (*shareFixture, []Box) {
	t.Helper()
	ctx := context.Background()
	f := newShareFixture(t)
	h, err := f.s.ReplaceBoxes(ctx, f.owner, f.hive.ID, []Box{
		{Position: 0, FrameCount: 8, MaxFrameCount: 10, Type: BoxBrood},
		{Position: 1, FrameCount: 10, MaxFrameCount: 10, Type: BoxBrood},
		{Position: 2, FrameCount: 9, MaxFrameCount: 10, Type: BoxHoney},
	})
	if err != nil {
		t.Fatal(err)
	}
	return f, h.Boxes
}

// TestSplitRollsBack: a split that fails at its last step leaves nothing
// behind: no daughter, no box, no action, the frames of the mother.
func TestSplitRollsBack(t *testing.T) {
	ctx := context.Background()
	f, boxes := splitFixture(t)
	in := SplitInput{Date: *f.now, NewName: "Ableger", QueenDisposition: "LOST",
		Frames: []FramesMove{{boxes[0].ID, 3}, {boxes[1].ID, 2}}}
	hives, actions := dump(t, f.s, "hives"), dump(t, f.s, "actions")
	if _, err := f.s.SplitHive(ctx, f.editor, f.hive.ID, in); err == nil {
		t.Fatal("a split with an unknown queen disposition was stored")
	}
	if dump(t, f.s, "hives") != hives || dump(t, f.s, "actions") != actions || dump(t, f.s, "split_actions") != "" {
		t.Error("the failed split left rows behind")
	}
	h, err := f.s.Hive(ctx, f.owner, f.hive.ID)
	if err != nil || h.Boxes[0].FrameCount != 8 || h.Boxes[1].FrameCount != 10 || len(h.Lineage.Offspring) != 0 {
		t.Fatalf("mother after the failure: %+v, %v", h.Boxes, err)
	}
	// The viewer splits nothing, the stranger finds nothing.
	in.QueenDisposition = "MOVED_TO_NEW"
	if _, err := f.s.SplitHive(ctx, f.viewer, f.hive.ID, in); !errors.Is(err, ErrForbidden) {
		t.Fatalf("viewer splits: %v", err)
	}
	if _, err := f.s.SplitHive(ctx, f.stranger, f.hive.ID, in); !errors.Is(err, ErrNotFound) {
		t.Fatalf("stranger splits: %v", err)
	}
	// Twice the same box counts together.
	in.Frames = []FramesMove{{boxes[0].ID, 5}, {boxes[0].ID, 4}}
	var se *SplitError
	if _, err := f.s.SplitHive(ctx, f.editor, f.hive.ID, in); !errors.As(err, &se) {
		t.Fatalf("9 frames of a box of 8: %v", err)
	}
	in.Frames = []FramesMove{{boxes[0].ID, 5}, {boxes[0].ID, 3}}
	res, err := f.s.SplitHive(ctx, f.editor, f.hive.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	h, _ = f.s.Hive(ctx, f.owner, f.hive.ID)
	d, _ := f.s.Hive(ctx, f.owner, res.NewHiveID)
	if h.Boxes[0].FrameCount != 0 || d.Boxes[0].FrameCount != 8 || *d.ParentHiveID != f.hive.ID || d.Lineage.Parent.ID != f.hive.ID {
		t.Errorf("after the split: %+v, %+v", h.Boxes, d)
	}
}

// TestRecomputeStatusTies: two status changes at the same time: the
// larger ID wins, as orderBy date desc, id desc in Stockkarte.
func TestRecomputeStatusTies(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	at := time.Date(2026, 10, 20, 10, 0, 0, 0, time.UTC)
	var ids []string
	for _, to := range []string{StatusSold, StatusDead} {
		a, err := f.s.CreateAction(ctx, f.owner, Action{HiveID: f.hive.ID, Type: ActionStatusChange, Date: at,
			StatusChange: &StatusChange{To: to}})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, a.ID)
	}
	want := StatusDead
	if ids[0] > ids[1] {
		want = StatusSold
	}
	if h, _ := f.s.Hive(ctx, f.owner, f.hive.ID); h.Status != want {
		t.Errorf("status %s, want %s", h.Status, want)
	}
	// A status change in a store call without its details fails.
	if _, err := f.s.CreateAction(ctx, f.owner, Action{HiveID: f.hive.ID, Type: ActionStatusChange}); err == nil {
		t.Error("a status change without details was stored")
	}
	if _, err := f.s.CreateAction(ctx, f.owner, Action{HiveID: f.hive.ID, Type: ActionStatusChange,
		StatusChange: &StatusChange{To: "HAPPY"}}); err == nil {
		t.Error("a status change to an unknown status was stored")
	}
	if _, err := f.s.CreateAction(ctx, f.owner, Action{HiveID: f.hive.ID, Type: ActionSplit,
		Split: &Split{SplitID: "x", Role: SplitSource, QueenDisposition: "MOVED_TO_NEW"}}); err == nil {
		t.Error("a SPLIT was stored without a split")
	}
}
