package store

import (
	"context"
	"database/sql"
	"io/fs"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
	"time"
)

// TestMigration0005 runs migration 0005 on a database of stage 1c-i with
// apiaries, hives, shares, boxes and inspections: the old rows stay as
// they were, and the new tables are empty.
func TestMigration0005(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "imkerei.db")
	old := fstest.MapFS{}
	names, err := fs.Glob(migrationFiles, "migrations/000[1-4]_*.sql")
	if err != nil || len(names) != 4 {
		t.Fatalf("migrations 1 to 4: %v, %v", names, err)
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
	for _, q := range []string{
		`INSERT INTO apiaries VALUES ('00000000-0000-4000-8000-000000000001', 'sub-a', 'Garten', 'Chemnitz', 50.83, 12.92, 'subjective', '2026-10-01T10:00:00.000Z', '2026-10-02T10:00:00.000Z')`,
		`INSERT INTO hives VALUES ('00000000-0000-4000-8000-000000000003', '00000000-0000-4000-8000-000000000001', 'Volk 1', 'sanft', '2026-04-15T00:00:00.000Z', 'ACTIVE', 0, 2, '{"inspection":{"frequencyDays":7,"calendarEnabled":true}}', '2026-10-01T10:00:00.000Z', '2026-10-01T10:00:00.000Z')`,
		`INSERT INTO apiary_members VALUES ('00000000-0000-4000-8000-000000000005', '00000000-0000-4000-8000-000000000001', 'sub-b', 'EDITOR', 'ACTIVE', '2026-10-03T10:00:00.000Z', NULL)`,
		`INSERT INTO boxes VALUES ('00000000-0000-4000-8000-000000000006', '00000000-0000-4000-8000-000000000003', 0, 8, 10, 0, 'BROOD', 'ZANDER', 'f5a1e000-0000-4000-8000-000000000015', '#ffcc00', '2026-10-01T10:00:00.000Z', 0)`,
		`INSERT INTO boxes VALUES ('00000000-0000-4000-8000-000000000007', '00000000-0000-4000-8000-000000000003', 1, 9, 9, 1, 'HONEY', NULL, NULL, NULL, '2026-10-02T10:00:00.000Z', 1)`,
		`INSERT INTO inspections VALUES ('00000000-0000-4000-8000-000000000008', '00000000-0000-4000-8000-000000000003', '2026-10-20T10:00:00.000Z', 0, 18.5, 'sonnig', 'Weiselzelle', 'COMPLETED', 'sub-b', 8, NULL, 6, 7, '2026-10-20T11:00:00.000Z', '2026-10-20T11:00:00.000Z')`,
		`INSERT INTO inspection_observations VALUES ('00000000-0000-4000-8000-000000000009', '00000000-0000-4000-8000-000000000008', 'strength', 9, NULL, NULL)`,
		`INSERT INTO missing_authors VALUES ('sub-x', '2026-10-21T10:00:00.000Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	before := &Store{db: db}
	if v := userVersion(t, before); v != 4 {
		t.Fatalf("user_version of the 1c-i database = %d", v)
	}
	tables := []string{"apiaries", "hives", "apiary_members", "boxes", "inspections", "inspection_observations", "missing_authors"}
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
	for _, table := range []string{"actions", "feeding_actions", "frame_actions", "box_configuration_actions", "maintenance_actions"} {
		if got := dump(t, s, table); got != "" {
			t.Errorf("%s after migration: %s", table, got)
		}
	}
	// The old inspection works with the new queries.
	in, err := s.Inspection(ctx, Owner("sub-a"), "00000000-0000-4000-8000-000000000008")
	if err != nil || in.Actions == nil || len(in.Actions) != 0 || len(in.Observations) != 1 {
		t.Fatalf("inspection after migration: %+v, %v", in, err)
	}
}

// TestApplyFrameDelta: applyFrameDeltaToBroodBoxes of Stockkarte, from
// the topmost brood box down, within capacity and never below 0; a
// surplus goes to the topmost brood box up to maxBoxFrames.
func TestApplyFrameDelta(t *testing.T) {
	type box struct {
		typ         string
		frames, max int
	}
	for _, tc := range []struct {
		name  string
		boxes []box // by position
		delta int
		want  []int
	}{
		{"fills the top first", []box{{BoxBrood, 4, 10}, {BoxBrood, 8, 10}}, 2, []int{4, 10}},
		{"then the one below", []box{{BoxBrood, 4, 10}, {BoxBrood, 8, 10}}, 5, []int{7, 10}},
		{"surplus to the top", []box{{BoxBrood, 10, 10}, {BoxBrood, 8, 10}}, 3, []int{10, 11}},
		{"surplus stops at 1000", []box{{BoxBrood, 995, 1000}}, 10, []int{1000}},
		{"takes from the top", []box{{BoxBrood, 10, 10}, {BoxBrood, 8, 10}}, -12, []int{6, 0}},
		{"never below 0", []box{{BoxBrood, 3, 10}, {BoxBrood, 2, 10}}, -20, []int{0, 0}},
		{"honey boxes stay", []box{{BoxBrood, 5, 10}, {BoxHoney, 5, 10}}, 3, []int{8, 5}},
		{"no brood box", []box{{BoxHoney, 5, 10}}, 3, []int{5}},
		{"nothing", []box{{BoxBrood, 5, 10}}, 0, []int{5}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			f := newShareFixture(t)
			boxes := make([]Box, len(tc.boxes))
			for i, b := range tc.boxes {
				boxes[i] = Box{Position: i, FrameCount: b.frames, MaxFrameCount: b.max, Type: b.typ}
			}
			if _, err := f.s.ReplaceBoxes(ctx, f.owner, f.hive.ID, boxes); err != nil {
				t.Fatal(err)
			}
			err := inTx(ctx, f.s.db, func(tx *sql.Tx) error { return applyFrameDelta(ctx, tx, f.hive.ID, tc.delta) })
			if err != nil {
				t.Fatal(err)
			}
			h, err := f.s.Hive(ctx, f.owner, f.hive.ID)
			if err != nil {
				t.Fatal(err)
			}
			var got []int
			for _, b := range h.Boxes {
				got = append(got, b.FrameCount)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("frames %v, want %v", got, tc.want)
			}
		})
	}
}

// TestBoxChange: the log of updateBoxes counts boxes and frames.
func TestBoxChange(t *testing.T) {
	b := func(pos, frames int, typ string) Box { return Box{Position: pos, FrameCount: frames, Type: typ} }
	for _, tc := range []struct {
		name          string
		before, after []Box
		ok            bool
		want          BoxConfiguration
		note          string
	}{
		{"same", []Box{b(0, 10, BoxBrood)}, []Box{b(0, 10, BoxBrood)}, false, BoxConfiguration{}, ""},
		{"same counts, other boxes", []Box{b(0, 10, BoxBrood)}, []Box{b(1, 10, BoxHoney)}, false, BoxConfiguration{}, ""},
		{"one more", []Box{b(0, 10, BoxBrood)}, []Box{b(1, 9, BoxHoney), b(0, 10, BoxBrood)}, true,
			BoxConfiguration{BoxesAdded: 1, FramesAdded: 9, TotalBoxes: 2, TotalFrames: 19,
				Boxes: []BoxSummary{{BoxBrood, 10}, {BoxHoney, 9}}}, "Box configuration updated: +1 boxes +9 frames"},
		{"fewer frames", []Box{b(0, 10, BoxBrood)}, []Box{b(0, 7, BoxBrood)}, true,
			BoxConfiguration{FramesRemoved: 3, TotalBoxes: 1, TotalFrames: 7, Boxes: []BoxSummary{{BoxBrood, 7}}},
			"Box configuration updated: -3 frames"},
		{"all gone", []Box{b(0, 10, BoxBrood), b(1, 5, BoxFeeder)}, nil, true,
			BoxConfiguration{BoxesRemoved: 2, FramesRemoved: 15, Boxes: []BoxSummary{}}, "Box configuration updated: -2 boxes -15 frames"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, ok := boxChange(tc.before, tc.after)
			if ok != tc.ok {
				t.Fatalf("ok = %v", ok)
			}
			if !ok {
				return
			}
			if c.note != tc.note || c.config.TotalFrames != tc.want.TotalFrames || c.config.BoxesAdded != tc.want.BoxesAdded ||
				c.config.BoxesRemoved != tc.want.BoxesRemoved || c.config.FramesAdded != tc.want.FramesAdded ||
				c.config.FramesRemoved != tc.want.FramesRemoved || c.config.TotalBoxes != tc.want.TotalBoxes ||
				!slices.Equal(c.config.Boxes, tc.want.Boxes) {
				t.Errorf("got %+v %q, want %+v %q", c.config, c.note, tc.want, tc.note)
			}
		})
	}
}

// TestActionStore: the roles, a zero date, and the actions of an
// inspection that follow its hive and date.
func TestActionStore(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	n := 2
	a, err := s.CreateAction(ctx, f.editor, Action{HiveID: f.hive.ID, Type: ActionFrame, Frames: &n})
	if err != nil || !a.Date.Equal(*f.now) || *a.CreatedBy != "ed" || a.Role != RoleEditor || a.InspectionID != nil {
		t.Fatalf("created: %+v, %v", a, err)
	}
	if _, err := s.CreateAction(ctx, f.viewer, Action{HiveID: f.hive.ID, Type: ActionOther}); err == nil || !isForbidden(err) {
		t.Errorf("viewer creates: %v", err)
	}
	if _, err := s.CreateAction(ctx, f.stranger, Action{HiveID: f.hive.ID, Type: ActionOther}); err != ErrNotFound {
		t.Errorf("stranger creates: %v", err)
	}
	if _, err := s.CreateAction(ctx, f.owner, Action{HiveID: f.hive.ID, Type: ActionTreatment}); err == nil {
		t.Error("TREATMENT without details stored")
	}
	if _, err := s.CreateAction(ctx, f.owner, Action{HiveID: f.hive.ID, Type: ActionFeeding}); err == nil {
		t.Error("FEEDING without details stored")
	}
	list, err := s.Actions(ctx, f.viewer, ActionFilter{HiveID: f.hive.ID})
	if err != nil || len(list) != 1 || list[0].Role != RoleViewer {
		t.Fatalf("viewer lists: %+v, %v", list, err)
	}
	if list, err := s.Actions(ctx, f.stranger, ActionFilter{}); err != nil || len(list) != 0 {
		t.Errorf("stranger lists: %+v, %v", list, err)
	}
	if _, err := s.UpdateAction(ctx, f.viewer, a.ID, func(*Action) error { return nil }); !isForbidden(err) {
		t.Errorf("viewer updates: %v", err)
	}
	if err := s.DeleteAction(ctx, f.stranger, a.ID); err != ErrNotFound {
		t.Errorf("stranger deletes: %v", err)
	}
	// An update keeps hive and creator, whatever change does.
	u, err := s.UpdateAction(ctx, f.owner, a.ID, func(a *Action) error {
		a.HiveID, a.CreatedBy, a.Type, a.Frames = "elsewhere", nil, ActionMaintenance, nil
		a.Maintenance = &Maintenance{Component: "COVER", Status: "CLEANED"}
		return nil
	})
	if err != nil || u.HiveID != f.hive.ID || *u.CreatedBy != "ed" || u.Maintenance == nil || u.Frames != nil {
		t.Fatalf("updated: %+v, %v", u, err)
	}
	if got := dump(t, s, "frame_actions"); got != "" {
		t.Errorf("old details stayed: %s", got)
	}

	// The actions of an inspection follow its date.
	in, err := s.CreateInspection(ctx, f.editor, Inspection{HiveID: f.hive.ID, Date: f.now.Add(-time.Hour),
		Actions: []Action{{Type: ActionOther}, {Type: ActionFrame, Frames: &n}}})
	if err != nil {
		t.Fatal(err)
	}
	later := f.now.Add(-time.Minute)
	if _, err := s.UpdateInspection(ctx, f.owner, in.ID, func(i *Inspection) error { i.Date = later; return nil }); err != nil {
		t.Fatal(err)
	}
	got, err := s.Inspection(ctx, f.owner, in.ID)
	if err != nil || len(got.Actions) != 2 || !got.Actions[0].Date.Equal(later) || *got.Actions[1].CreatedBy != "ed" {
		t.Fatalf("actions after a new date: %+v, %v", got.Actions, err)
	}
}

func isForbidden(err error) bool {
	_, ok := err.(*ForbiddenError)
	return ok
}
