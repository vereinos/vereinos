package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"
)

// TestMigration0006 runs migration 0006 on a database of stage 1c-ii-b
// with apiaries, shares, boxes, inspections and actions: the old rows
// stay as they were, and the new tables are empty.
func TestMigration0006(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "imkerei.db")
	old := fstest.MapFS{}
	names, err := fs.Glob(migrationFiles, "migrations/000[1-5]_*.sql")
	if err != nil || len(names) != 5 {
		t.Fatalf("migrations 1 to 5: %v, %v", names, err)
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
	)
	for _, q := range []string{
		`INSERT INTO apiaries VALUES ('` + apiary + `', 'sub-a', 'Garten', 'Chemnitz', 50.83, 12.92, 'data_driven', '2026-10-01T10:00:00.000Z', '2026-10-02T10:00:00.000Z')`,
		`INSERT INTO hives VALUES ('` + hive + `', '` + apiary + `', 'Volk 1', 'sanft', '2026-04-15T00:00:00.000Z', 'ACTIVE', 0, 2, '{}', '2026-10-01T10:00:00.000Z', '2026-10-01T10:00:00.000Z')`,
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
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	before := &Store{db: db}
	if v := userVersion(t, before); v != 5 {
		t.Fatalf("user_version of the 1c-ii-b database = %d", v)
	}
	tables := []string{"apiaries", "hives", "apiary_members", "boxes", "inspections", "inspection_observations", "missing_authors",
		"actions", "feeding_actions", "frame_actions", "box_configuration_actions", "maintenance_actions"}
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
	for _, table := range []string{"batch_inspections", "batch_inspection_hives", "quick_checks"} {
		if got := dump(t, s, table); got != "" {
			t.Errorf("%s after migration: %s", table, got)
		}
	}
	// The old data works with the new queries.
	owner := Owner("sub-a")
	b, err := s.CreateBatch(ctx, owner, apiary, "Runde", []string{hive})
	if err != nil || len(b.Hives) != 1 || b.Hives[0].HiveName != "Volk 1" {
		t.Fatalf("batch on the old data: %+v, %v", b, err)
	}
	r, err := s.Round(ctx, owner, apiary)
	if err != nil || len(r.Hives) != 1 || r.Hives[0].Last == nil || r.Hives[0].Last.Temperament == nil || *r.Hives[0].Last.Temperament != "calm" {
		t.Fatalf("round on the old data: %+v, %v", r, err)
	}
}

// TestListQueries: the list of batch inspections and the round take as
// many queries for one batch or hive as for five.
func TestListQueries(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	hives := []Hive{f.hive}
	for i := 1; i < 5; i++ {
		h, err := s.CreateHive(ctx, f.owner, Hive{ApiaryID: f.a.ID, Name: fmt.Sprintf("Volk %d", i)})
		if err != nil {
			t.Fatal(err)
		}
		hives = append(hives, h)
	}
	yesterday := f.now.AddDate(0, 0, -1)
	eggs := 5.0
	for _, h := range hives {
		if _, err := s.CreateInspection(ctx, f.owner, Inspection{HiveID: h.ID, Date: yesterday,
			Observations: []Observation{{Type: "eggs_frames", Number: &eggs}}}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.CreateAction(ctx, f.owner, Action{HiveID: h.ID, Type: ActionFeeding, Date: yesterday,
			Feeding: &Feeding{FeedType: "FONDANT", Amount: 1, Unit: "kg"}}); err != nil {
			t.Fatal(err)
		}
	}
	type counts struct{ round, batches, all int }
	measure := func(actor Actor, n int) counts {
		t.Helper()
		var got counts
		c := &countingQuerier{q: s.db}
		r, err := round(ctx, c, actor, f.a.ID, *f.now)
		if err != nil || len(r.Hives) != n {
			t.Fatalf("round of %d hives: %+v, %v", n, r, err)
		}
		for _, h := range r.Hives {
			if h.Last == nil || h.Last.Eggs == nil || !*h.Last.Eggs || h.LastFeeding == nil {
				t.Errorf("round hive %+v", h)
			}
		}
		got.round = c.queries
		for _, apiary := range []string{f.a.ID, ""} {
			c = &countingQuerier{q: s.db}
			list, err := batches(ctx, c, actor, apiary, *f.now)
			if err != nil || len(list) != n || len(list[0].Hives) != n {
				t.Fatalf("%d batches: %+v, %v", n, list, err)
			}
			if apiary == "" {
				got.all = c.queries
			} else {
				got.batches = c.queries
			}
		}
		return got
	}
	ids := make([]string, len(hives))
	for i, h := range hives {
		ids[i] = h.ID
	}
	// One active hive and one batch of one hive, then five of each.
	for _, h := range hives[1:] {
		if _, err := s.UpdateHive(ctx, f.owner, h.ID, func(h *Hive) error { h.Status = StatusInactive; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.CreateBatch(ctx, f.owner, f.a.ID, "Runde 0", ids[:1]); err != nil {
		t.Fatal(err)
	}
	one := map[Actor]counts{f.owner: measure(f.owner, 1), f.viewer: measure(f.viewer, 1)}
	for _, h := range hives[1:] {
		if _, err := s.UpdateHive(ctx, f.owner, h.ID, func(h *Hive) error { h.Status = StatusActive; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	for i := 1; i < 5; i++ {
		*f.now = f.now.Add(time.Minute) // newest first: the first in the list has all five hives
		if _, err := s.CreateBatch(ctx, f.owner, f.a.ID, fmt.Sprintf("Runde %d", i), ids); err != nil {
			t.Fatal(err)
		}
	}
	for _, actor := range []Actor{f.owner, f.viewer} {
		if five := measure(actor, 5); five != one[actor] {
			t.Errorf("%s: queries for one %+v, for five %+v", actor.Sub, one[actor], five)
		}
	}
}

// TestInspectBatchRollsBack: when the inspection of a batch fails, the
// entry stays pending, and neither the inspection nor its actions nor a
// change of the boxes remain.
func TestInspectBatchRollsBack(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	if _, err := s.ReplaceBoxes(ctx, f.owner, f.hive.ID, []Box{{Position: 0, FrameCount: 5, MaxFrameCount: 10, Type: "BROOD"}}); err != nil {
		t.Fatal(err)
	}
	b, err := s.CreateBatch(ctx, f.editor, f.a.ID, "Runde", []string{f.hive.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartBatch(ctx, f.editor, b.ID); err != nil {
		t.Fatal(err)
	}
	two := 2
	in := Inspection{HiveID: f.hive.ID, Date: *f.now, Actions: []Action{
		{Type: ActionFrame, Frames: &two}, {Type: ActionTreatment},
	}}
	if _, _, err := s.InspectBatchHive(ctx, f.editor, b.ID, in); err == nil {
		t.Fatal("an action without its details was stored")
	}
	if n := dump(t, s, "inspections") + dump(t, s, "frame_actions"); n != "" {
		t.Errorf("left after the failure: %s", n)
	}
	b, err = s.Batch(ctx, f.owner, b.ID)
	if err != nil || b.Hives[0].Status != BatchHivePending || b.Status != BatchInProgress {
		t.Fatalf("batch after the failure: %+v, %v", b, err)
	}
	h, err := s.Hive(ctx, f.owner, f.hive.ID)
	if err != nil || h.Boxes[0].FrameCount != 5 {
		t.Fatalf("boxes after the failure: %+v, %v", h.Boxes, err)
	}
	// The viewer reads, but inspects nothing.
	if _, _, err := s.InspectBatchHive(ctx, f.viewer, b.ID, Inspection{HiveID: f.hive.ID, Date: *f.now}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("viewer inspects: %v", err)
	}
	// Then it works.
	in.Actions = in.Actions[:1]
	created, next, err := s.InspectBatchHive(ctx, f.editor, b.ID, in)
	if err != nil || next != nil || created.Status != InspectionCompleted {
		t.Fatalf("inspect: %+v, %v, %v", created, next, err)
	}
	if h, _ = s.Hive(ctx, f.owner, f.hive.ID); h.Boxes[0].FrameCount != 7 {
		t.Errorf("frames after the inspection: %d", h.Boxes[0].FrameCount)
	}
	b, _ = s.Batch(ctx, f.owner, b.ID)
	if b.Status != BatchCompleted || b.CompletedAt == nil || !b.CompletedAt.Equal(*f.now) || b.Hives[0].InspectionID == nil ||
		*b.Hives[0].InspectionID != created.ID {
		t.Fatalf("batch after the inspection: %+v", b)
	}
}

// TestBatchProgress: mapToResponse of Stockkarte.
func TestBatchProgress(t *testing.T) {
	start := time.Date(2026, 10, 26, 10, 0, 0, 0, time.UTC)
	hives := func(statuses ...string) []BatchHive {
		var out []BatchHive
		for _, s := range statuses {
			out = append(out, BatchHive{Status: s})
		}
		return out
	}
	ptr := func(n int) *int { return &n }
	for _, tc := range []struct {
		name      string
		b         Batch
		now       time.Time
		elapsed   *int
		avg       *float64
		remaining *int
		counts    [4]int
	}{
		{"not started", Batch{Hives: hives("PENDING", "PENDING")}, start, nil, nil, nil, [4]int{2, 0, 2, 0}},
		{"nothing done", Batch{StartedAt: &start, Hives: hives("PENDING")}, start.Add(90 * time.Second), ptr(1), nil, nil, [4]int{1, 0, 1, 0}},
		{"one of three", Batch{StartedAt: &start, Hives: hives("COMPLETED", "PENDING", "PENDING")}, start.Add(30 * time.Minute),
			ptr(30), new(30.0), ptr(60), [4]int{3, 1, 2, 0}},
		{"rounded up", Batch{StartedAt: &start, Hives: hives("COMPLETED", "COMPLETED", "COMPLETED", "PENDING", "CANCELLED")},
			start.Add(10*time.Minute + 59*time.Second), ptr(10), new(10.0 / 3), ptr(4), [4]int{5, 3, 1, 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := progress(tc.b, tc.now)
			if got := [4]int{p.Total, p.Completed, p.Pending, p.Cancelled}; got != tc.counts {
				t.Errorf("counts %v, want %v", got, tc.counts)
			}
			eqInt := func(a, b *int) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
			eqFloat := func(a, b *float64) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }
			if !eqInt(p.ElapsedMinutes, tc.elapsed) || !eqFloat(p.AverageMinutesPerHive, tc.avg) || !eqInt(p.EstimatedRemainingMinutes, tc.remaining) {
				t.Errorf("progress %v %v %v", p.ElapsedMinutes, p.AverageMinutesPerHive, p.EstimatedRemainingMinutes)
			}
		})
	}
}
