package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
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
	b, err := s.CreateBatch(ctx, owner, "", apiary, "Runde", []string{hive})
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
		r, err := round(ctx, c, actor, f.a.ID, *f.now, s.loc)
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
	if _, err := s.CreateBatch(ctx, f.owner, "", f.a.ID, "Runde 0", ids[:1]); err != nil {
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
		if _, err := s.CreateBatch(ctx, f.owner, "", f.a.ID, fmt.Sprintf("Runde %d", i), ids); err != nil {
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
	b, err := s.CreateBatch(ctx, f.editor, "", f.a.ID, "Runde", []string{f.hive.ID})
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
	h2, err := s.CreateHive(ctx, f.owner, Hive{ApiaryID: f.a.ID, Name: "Volk 2"})
	if err != nil {
		t.Fatal(err)
	}
	in.ID = created.ID
	for _, tc := range []struct {
		name string
		move string
		want error
	}{
		{"repeat", "", ErrReplay},
		{"moved to another hive", h2.ID, ErrIDTaken},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.move != "" {
				if _, err := s.UpdateInspection(ctx, f.owner, created.ID, func(i *Inspection) error { i.HiveID = tc.move; return nil }); err != nil {
					t.Fatal(err)
				}
			}
			got, _, err := s.InspectBatchHive(ctx, f.editor, b.ID, in)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if tc.want == ErrReplay && (got.ID != created.ID || got.HiveID != f.hive.ID) {
				t.Errorf("repeat returns %+v", got)
			}
		})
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

// TestMigration0011 runs migration 0011 on a database of stage 2g-i
// (version 10) with rows of the migrations 0006 to 0010: every row stays
// as it was, last_skip_id is NULL, and the old batch takes skips with an
// action id and repeats.
func TestMigration0011(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "imkerei.db")
	old := fstest.MapFS{}
	names, err := fs.Glob(migrationFiles, "migrations/00[01][0-9]_*.sql")
	if err != nil {
		t.Fatal(err)
	}
	names = slices.DeleteFunc(names, func(n string) bool { return n > "migrations/0011" })
	if len(names) != 10 {
		t.Fatalf("migrations 1 to 10: %v", names)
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
		apiary   = "00000000-0000-4000-8000-000000000001"
		hive     = "00000000-0000-4000-8000-000000000003"
		daughter = "00000000-0000-4000-8000-000000000004"
		insp     = "00000000-0000-4000-8000-000000000008"
		batch    = "00000000-0000-4000-8000-000000000020"
		product  = "00000000-0000-4000-8000-000000000040"
	)
	for _, q := range []string{
		`INSERT INTO apiaries VALUES ('` + apiary + `', 'sub-a', 'Garten', 'Chemnitz', 50.83, 12.92, 'data_driven', '2026-10-01T10:00:00.000Z', '2026-10-02T10:00:00.000Z')`,
		`INSERT INTO hives VALUES ('` + hive + `', '` + apiary + `', 'Volk 1', 'sanft', '2026-04-15T00:00:00.000Z', 'ACTIVE', 0, 2, '{}', '2026-10-01T10:00:00.000Z', '2026-10-01T10:00:00.000Z', NULL)`,
		`INSERT INTO hives VALUES ('` + daughter + `', '` + apiary + `', 'Ableger', '', '2026-10-24T10:00:00.000Z', 'ACTIVE', NULL, NULL, '{}', '2026-10-24T10:00:00.000Z', '2026-10-24T10:00:00.000Z', '` + hive + `')`,
		`INSERT INTO apiary_members VALUES ('00000000-0000-4000-8000-000000000005', '` + apiary + `', 'sub-b', 'EDITOR', 'ACTIVE', '2026-10-03T10:00:00.000Z', NULL)`,
		`INSERT INTO inspections VALUES ('` + insp + `', '` + hive + `', '2026-10-20T10:00:00.000Z', 1, NULL, NULL, 'Weiselzelle', 'COMPLETED', 'sub-b', NULL, NULL, NULL, NULL, '2026-10-20T11:00:00.000Z', '2026-10-20T11:00:00.000Z')`,
		`INSERT INTO actions VALUES ('00000000-0000-4000-8000-000000000014', '` + hive + `', NULL, 'STATUS_CHANGE', NULL, '2026-10-23T11:00:00.000Z', 'sub-a', '2026-10-23T11:00:00.000Z', '2026-10-23T11:00:00.000Z')`,
		`INSERT INTO status_change_actions VALUES ('00000000-0000-4000-8000-000000000014', 'INACTIVE', 'ACTIVE')`,
		`INSERT INTO actions VALUES ('00000000-0000-4000-8000-000000000015', '` + hive + `', NULL, 'SPLIT', NULL, '2026-10-24T10:00:00.000Z', 'sub-a', '2026-10-24T10:00:00.000Z', '2026-10-24T10:00:00.000Z')`,
		`INSERT INTO split_actions VALUES ('00000000-0000-4000-8000-000000000015', '00000000-0000-4000-8000-000000000030', 'SOURCE', '` + daughter + `', 2, 'STAYED_WITH_SOURCE')`,
		`INSERT INTO actions VALUES ('00000000-0000-4000-8000-000000000016', '` + hive + `', NULL, 'TREATMENT', NULL, '2026-10-25T10:00:00.000Z', 'sub-a', '2026-10-25T10:00:00.000Z', '2026-10-25T10:00:00.000Z')`,
		`INSERT INTO treatment_products VALUES ('` + product + `', 'sub-a', 'Oxalsäure 3,5 %', 'LIQUID', 'TRICKLE', 'ml', 1.02, 0, '2026-10-01T10:00:00.000Z', '2026-10-01T10:00:00.000Z')`,
		`INSERT INTO treatment_actions VALUES ('00000000-0000-4000-8000-000000000016', 'Oxalsäure 3,5 %', '` + product + `', 30, 'ml', 'OX-1', 'einmalig', 0, 'NATURAL_DROP', 12, 1, 300)`,
		`INSERT INTO medicine_record_holds VALUES ('sub-a', 'ACQUISITION', '00000000-0000-4000-8000-000000000044', '2025-09-01T10:00:00.000Z', 'PURCHASE', 'Apivar', 10, 'pcs', NULL, 'Apotheke', NULL, NULL, NULL, NULL, NULL, NULL, '2031-01-01T00:00:00.000Z', '2026-10-01T10:00:00.000Z')`,
		`INSERT INTO user_feed_types VALUES ('00000000-0000-4000-8000-000000000002', 'sub-a', 'Sirup', 'SYRUP', 1.3, 60, 0, '2026-10-01T10:00:00.000Z', '2026-10-01T10:00:00.000Z')`,
		`INSERT INTO keeper_profiles VALUES ('sub-a', 'Anna Imkerin', NULL, '276-14', '2026-10-30T10:00:00.000Z')`,
		`INSERT INTO batch_inspections VALUES ('` + batch + `', '` + apiary + `', 'Runde', 'IN_PROGRESS', '2026-10-24T10:00:00.000Z', NULL, '2026-10-24T09:00:00.000Z', '2026-10-24T10:00:00.000Z')`,
		`INSERT INTO batch_inspection_hives VALUES ('00000000-0000-4000-8000-000000000021', '` + batch + `', '` + hive + `', 0, 'COMPLETED', '` + insp + `', '2026-10-24T10:30:00.000Z', 0)`,
		`INSERT INTO batch_inspection_hives VALUES ('00000000-0000-4000-8000-000000000023', '` + batch + `', '` + daughter + `', 2, 'PENDING', NULL, NULL, 1)`,
		`INSERT INTO quick_checks VALUES ('00000000-0000-4000-8000-000000000022', '` + apiary + `', '` + hive + `', '2026-10-25T10:00:00.000Z', 'ruhig', '["calm"]', 'sub-b', '2026-10-25T10:00:00.000Z', '2026-10-25T10:00:00.000Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	before := &Store{db: db}
	if v := userVersion(t, before); v != 10 {
		t.Fatalf("user_version of the 2g-i database = %d", v)
	}
	tables, err := before.Tables(ctx)
	if err != nil {
		t.Fatal(err)
	}
	was := map[string]string{}
	for _, table := range tables {
		was[table] = dump(t, before, table)
	}
	for _, table := range []string{"batch_inspections", "batch_inspection_hives", "quick_checks", "status_change_actions", "split_actions",
		"treatment_actions", "medicine_record_holds", "user_feed_types", "keeper_profiles"} {
		if was[table] == "" {
			t.Fatalf("no rows in %s", table)
		}
	}
	_ = db.Close()

	now := time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)
	s, err := Open(ctx, path, Options{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if v := userVersion(t, s); v != latest(t) {
		t.Fatalf("user_version after migration = %d", v)
	}
	for _, table := range tables {
		if got := dump(t, s, table); got != was[table] {
			t.Errorf("%s changed:\n%s\nwas\n%s", table, got, was[table])
		}
	}
	var set int
	if err := s.db.QueryRow(`SELECT count(*) FROM batch_inspection_hives WHERE last_skip_id IS NOT NULL`).Scan(&set); err != nil || set != 0 {
		t.Fatalf("%d entries with a skip id after migration, %v", set, err)
	}

	// The old batch works with the new steps.
	editor := Actor{Sub: "sub-b", Shares: true}
	if b, err := s.CreateBatch(ctx, editor, batch, apiary, "anders", []string{daughter, hive}); !errors.Is(err, ErrReplay) || b.Name != "Runde" {
		t.Fatalf("create repeat on the old batch: %+v, %v", b, err)
	}
	if b, err := s.StartBatch(ctx, editor, batch); !errors.Is(err, ErrReplay) || b.StartedAt == nil {
		t.Fatalf("start repeat on the old batch: %+v, %v", b, err)
	}
	const action = "6f7a8b9c-0d1e-4f2a-8b3c-4d5e6f7a8b9c"
	for i, want := range []error{nil, ErrReplay} {
		c, err := s.SkipBatchHive(ctx, editor, batch, BatchSkip{HiveID: daughter, ActionID: action})
		if !errors.Is(err, want) || (want == nil && err != nil) || c == nil || c.Hive.HiveID != daughter || c.Hive.SkippedCount != 2 || c.Hive.Order != 3 {
			t.Fatalf("skip %d on the old batch: %+v, %v", i, c, err)
		}
	}
}

// TestBatchReplay: the id of a create, start, a skip with an action id and
// leaving out a hive in the store.
func TestBatchReplay(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	h2, err := s.CreateHive(ctx, f.owner, Hive{ApiaryID: f.a.ID, Name: "Volk 2"})
	if err != nil {
		t.Fatal(err)
	}
	h3, err := s.CreateHive(ctx, f.owner, Hive{ApiaryID: f.a.ID, Name: "Volk 3"})
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := s.CreateHive(ctx, f.otherOwner, Hive{ApiaryID: f.other.ID, Name: "Fremd"})
	if err != nil {
		t.Fatal(err)
	}
	const id = "4d5e6f7a-8b9c-4d0e-9f1a-2b3c4d5e6f7a"
	b, err := s.CreateBatch(ctx, f.editor, id, f.a.ID, "Runde", []string{f.hive.ID, h2.ID})
	if err != nil || b.ID != id || len(b.Hives) != 2 {
		t.Fatalf("create: %+v, %v", b, err)
	}
	count := func() int {
		var n int
		if err := s.db.QueryRow(`SELECT count(*) FROM batch_inspections`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, tc := range []struct {
		name    string
		actor   Actor
		apiary  string
		hives   []string
		want    error
		changes func()
	}{
		{"repeat", f.editor, f.a.ID, []string{f.hive.ID, h2.ID}, ErrReplay, nil},
		{"other order", f.owner, f.a.ID, []string{h2.ID, f.hive.ID}, ErrReplay, nil},
		{"after rename", f.editor, f.a.ID, []string{f.hive.ID, h2.ID}, ErrReplay, func() {
			if _, err := s.UpdateBatch(ctx, f.owner, id, ref("Neu")); err != nil {
				t.Fatal(err)
			}
		}},
		{"after reorder", f.editor, f.a.ID, []string{f.hive.ID, h2.ID}, ErrReplay, func() {
			if _, err := s.ReorderBatch(ctx, f.owner, id, []HiveOrder{{HiveID: f.hive.ID, Order: 9}}); err != nil {
				t.Fatal(err)
			}
		}},
		{"fewer hives", f.editor, f.a.ID, []string{f.hive.ID}, ErrIDTaken, nil},
		{"more hives", f.editor, f.a.ID, []string{f.hive.ID, h2.ID, h3.ID}, ErrIDTaken, nil},
		// A hive twice is a bad request before it is compared with the stored batch.
		{"a hive twice", f.editor, f.a.ID, []string{f.hive.ID, h2.ID, h2.ID}, nil, nil},
		{"other apiary", f.otherOwner, f.other.ID, []string{foreign.ID}, ErrIDTaken, nil},
		{"viewer", f.viewer, f.a.ID, []string{f.hive.ID, h2.ID}, ErrForbidden, nil},
		{"stranger", f.stranger, f.a.ID, []string{f.hive.ID, h2.ID}, ErrNotFound, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.changes != nil {
				tc.changes()
			}
			got, err := s.CreateBatch(ctx, tc.actor, id, tc.apiary, "anders", tc.hives)
			var batchErr *BatchError
			if tc.want == nil && (!errors.As(err, &batchErr) || errors.Is(err, ErrIDTaken)) {
				t.Fatalf("err = %v, want a *BatchError", err)
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if tc.want == ErrReplay && (got.ID != id || got.Name == "anders" || len(got.Hives) != 2) {
				t.Errorf("repeat returns %+v", got)
			}
			if tc.want != ErrReplay && got.ID != "" {
				t.Errorf("%v returns %+v", err, got)
			}
			if n := count(); n != 1 {
				t.Errorf("%d batches", n)
			}
		})
	}

	// start, skip and leaving out.
	if _, err := s.StartBatch(ctx, f.editor, id); err != nil {
		t.Fatal(err)
	}
	started := *f.now
	*f.now = f.now.Add(time.Minute)
	if b, err := s.StartBatch(ctx, f.editor, id); !errors.Is(err, ErrReplay) || !b.StartedAt.Equal(started) || !b.UpdatedAt.Equal(started) {
		t.Fatalf("second start: %+v, %v", b, err)
	}
	b, _ = s.Batch(ctx, f.owner, id)
	first := b.Hives[0].HiveID // the reorder above put h2 first
	const a1, a2 = "5e6f7a8b-9c0d-4e1f-8a2b-3c4d5e6f7a8b", "7a8b9c0d-1e2f-4a3b-9c4d-5e6f7a8b9c0d"
	for _, tc := range []struct {
		name  string
		actor Actor
		skip  BatchSkip
		want  error
	}{
		{"viewer", f.viewer, BatchSkip{HiveID: first, ActionID: a1}, ErrForbidden},
		{"not current", f.editor, BatchSkip{HiveID: f.hive.ID, ActionID: a1}, nil},
		{"skip", f.editor, BatchSkip{HiveID: first, ActionID: a1}, nil},
		{"repeat", f.editor, BatchSkip{HiveID: first, ActionID: a1}, ErrReplay},
		{"repeat by the owner", f.owner, BatchSkip{HiveID: first, ActionID: a1}, ErrReplay},
		{"action at another hive", f.editor, BatchSkip{HiveID: b.Hives[1].HiveID, ActionID: a1}, ErrIDTaken},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := s.SkipBatchHive(ctx, tc.actor, id, tc.skip)
			var batchErr *BatchError
			switch {
			case tc.name == "not current":
				if !errors.As(err, &batchErr) || batchErr.Msg != "Skipped hive is not the current hive in batch" {
					t.Fatalf("err = %v", err)
				}
			case !errors.Is(err, tc.want) || (tc.want == nil && err != nil):
				t.Fatalf("err = %v, want %v", err, tc.want)
			case tc.want == nil || tc.want == ErrReplay:
				if c == nil || c.Hive.HiveID == first {
					t.Fatalf("current after the skip: %+v", c)
				}
			}
			after, _ := s.Batch(ctx, f.owner, id)
			if moved := after.Hives[1]; tc.name != "viewer" && tc.name != "not current" && (moved.HiveID != first || moved.SkippedCount != 1) {
				t.Errorf("queue %+v", after.Hives)
			}
		})
	}
	// The empty skip of Stockkarte still works and keeps the action id.
	if c, err := s.SkipBatchHive(ctx, f.editor, id, BatchSkip{}); err != nil || c == nil || c.Hive.HiveID != first {
		t.Fatalf("skip without action: %+v, %v", c, err)
	}
	var kept string
	if err := s.db.QueryRow(`SELECT last_skip_id FROM batch_inspection_hives WHERE hive_id = ?`, first).Scan(&kept); err != nil || kept != a1 {
		t.Fatalf("last_skip_id = %q, %v", kept, err)
	}

	// Leaving out: a hive not in the batch, then the last two twice.
	var batchErr *BatchError
	if _, err := s.CancelBatchHive(ctx, f.editor, id, foreign.ID); !errors.As(err, &batchErr) || !errors.Is(err, ErrNotFound) {
		t.Fatalf("leave out a hive not in the batch: %v", err)
	}
	for _, h := range []string{f.hive.ID, h2.ID} {
		if _, err := s.CancelBatchHive(ctx, f.editor, id, h); err != nil {
			t.Fatal(err)
		}
	}
	done, err := s.Batch(ctx, f.owner, id)
	if err != nil || done.Status != BatchCompleted {
		t.Fatalf("after leaving out all: %+v, %v", done, err)
	}
	*f.now = f.now.Add(time.Minute)
	again, err := s.CancelBatchHive(ctx, f.editor, id, h2.ID)
	if !errors.Is(err, ErrReplay) || again.Status != BatchCompleted || !again.UpdatedAt.Equal(done.UpdatedAt) {
		t.Fatalf("repeat after the end: %+v, %v", again, err)
	}
	if _, err := s.CancelBatchHive(ctx, f.viewer, id, h2.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("viewer repeats: %v", err)
	}
	// After the end a repeated skip has no current hive.
	if c, err := s.SkipBatchHive(ctx, f.editor, id, BatchSkip{HiveID: first, ActionID: a1}); !errors.Is(err, ErrReplay) || c != nil {
		t.Fatalf("skip repeat after the end: %+v, %v", c, err)
	}
	if _, err := s.SkipBatchHive(ctx, f.editor, id, BatchSkip{HiveID: first, ActionID: a2}); !errors.Is(err, errNotInProgress) {
		t.Fatalf("new skip after the end: %v", err)
	}
}
