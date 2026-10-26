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

// TestMigration0003 runs migration 0003 on a database of stage 1b with
// apiaries, hives and shares: the old rows stay as they were, and the new
// tables are empty.
func TestMigration0003(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "imkerei.db")
	old := fstest.MapFS{}
	for _, name := range []string{"migrations/0001_apiaries_hives.sql", "migrations/0002_apiary_members.sql"} {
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
		`INSERT INTO apiaries VALUES ('00000000-0000-4000-8000-000000000002', 'sub-b', 'Wald', NULL, NULL, NULL, 'data_driven', '2026-10-01T10:00:00.000Z', '2026-10-01T10:00:00.000Z')`,
		`INSERT INTO hives VALUES ('00000000-0000-4000-8000-000000000003', '00000000-0000-4000-8000-000000000001', 'Volk 1', 'sanft', '2026-04-15T00:00:00.000Z', 'ACTIVE', 0, 2, '{"inspection":{"frequencyDays":7,"calendarEnabled":true}}', '2026-10-01T10:00:00.000Z', '2026-10-01T10:00:00.000Z')`,
		`INSERT INTO hives VALUES ('00000000-0000-4000-8000-000000000004', '00000000-0000-4000-8000-000000000002', 'Volk B', '', NULL, 'DEAD', NULL, NULL, '{}', '2026-10-01T10:00:00.000Z', '2026-10-01T10:00:00.000Z')`,
		`INSERT INTO apiary_members VALUES ('00000000-0000-4000-8000-000000000005', '00000000-0000-4000-8000-000000000001', 'sub-b', 'EDITOR', 'ACTIVE', '2026-10-03T10:00:00.000Z', NULL)`,
		`INSERT INTO apiary_members VALUES ('00000000-0000-4000-8000-000000000006', '00000000-0000-4000-8000-000000000002', 'sub-a', 'VIEWER', 'ACTIVE', '2026-10-03T10:00:00.000Z', '2026-10-04T10:00:00.000Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	before := &Store{db: db}
	if v := userVersion(t, before); v != 2 {
		t.Fatalf("user_version of the 1b database = %d", v)
	}
	tables := []string{"apiaries", "hives", "apiary_members"}
	was := map[string]string{}
	for _, table := range tables {
		was[table] = dump(t, before, table)
	}
	_ = db.Close()

	s := open(t, path)
	if v := userVersion(t, s); v != 3 {
		t.Fatalf("user_version after migration = %d", v)
	}
	for _, table := range tables {
		if got := dump(t, s, table); got != was[table] {
			t.Errorf("%s changed:\n%s\nwas\n%s", table, got, was[table])
		}
	}
	for _, table := range []string{"boxes", "inspections", "inspection_observations"} {
		if got := dump(t, s, table); got != "" {
			t.Errorf("%s after migration: %s", table, got)
		}
	}
	// The old data works with the new queries.
	h, err := s.Hive(ctx, Actor{"sub-b", true}, "00000000-0000-4000-8000-000000000003")
	if err != nil || h.Role != RoleEditor || h.Boxes == nil || len(h.Boxes) != 0 || h.Last.Date != nil {
		t.Fatalf("hive for the helper: %+v, %v", h, err)
	}
	list, err := s.Inspections(ctx, Owner("sub-a"), InspectionFilter{})
	if err != nil || len(list) != 0 {
		t.Fatalf("inspections: %+v, %v", list, err)
	}
}

func TestInspectionStore(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	date := f.now.Add(-time.Hour)
	yes := true
	n := 3.0
	in, err := s.CreateInspection(ctx, f.editor, Inspection{
		HiveID: f.hive.ID, Date: date, Observations: []Observation{{Type: "strength", Number: &n}, {Type: "queen_seen", Flag: &yes}},
	})
	if err != nil || in.Status != InspectionCompleted || *in.CreatedBy != "ed" {
		t.Fatalf("created: %+v, %v", in, err)
	}
	if _, err := s.CreateInspection(ctx, f.editor, Inspection{ID: in.ID, HiveID: f.hive.ID, Date: date}); !errors.Is(err, ErrIDTaken) {
		t.Errorf("same ID: %v", err)
	}
	if _, err := s.CreateInspection(ctx, f.viewer, Inspection{HiveID: f.hive.ID, Date: date}); !errors.Is(err, ErrForbidden) {
		t.Errorf("viewer creates: %v", err)
	}
	if _, err := s.CreateInspection(ctx, f.stranger, Inspection{HiveID: f.hive.ID, Date: date}); !errors.Is(err, ErrNotFound) {
		t.Errorf("stranger creates: %v", err)
	}
	if _, err := s.CreateInspection(ctx, f.owner, Inspection{HiveID: f.hive.ID, Date: date, Status: "DONE"}); err == nil {
		t.Error("invalid status stored")
	}
	got, err := s.Inspection(ctx, f.viewer, in.ID)
	if err != nil || len(got.Observations) != 2 || got.Role != RoleViewer || got.ApiaryID != f.a.ID {
		t.Fatalf("viewer reads: %+v, %v", got, err)
	}
	if _, err := s.Inspection(ctx, f.stranger, in.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("stranger reads: %v", err)
	}
	if _, err := s.UpdateInspection(ctx, f.viewer, in.ID, func(*Inspection) error { return nil }); !errors.Is(err, ErrForbidden) {
		t.Errorf("viewer updates: %v", err)
	}
	if err := s.DeleteInspection(ctx, f.viewer, in.ID); !errors.Is(err, ErrForbidden) {
		t.Errorf("viewer deletes: %v", err)
	}
	boom := errors.New("boom")
	if _, err := s.UpdateInspection(ctx, f.owner, in.ID, func(i *Inspection) error { i.Observations = nil; return boom }); !errors.Is(err, boom) {
		t.Errorf("error of change: %v", err)
	}
	if got, _ := s.Inspection(ctx, f.owner, in.ID); len(got.Observations) != 2 {
		t.Errorf("observations after a failed change: %+v", got.Observations)
	}
	// The editor's link goes with his erase, the inspection stays.
	ex, err := s.Export(ctx, "ed")
	if err != nil || len(ex.Authored) != 1 || ex.Authored[0].ID != in.ID || ex.Authored[0].ApiaryID != f.a.ID {
		t.Fatalf("export of the editor: %+v, %v", ex, err)
	}
	ex, err = s.Export(ctx, "o")
	if err != nil || len(ex.Authored) != 0 || len(ex.Apiaries[0].Hives[0].Inspections) != 1 {
		t.Fatalf("export of the owner: %+v, %v", ex, err)
	}
	if err := s.Erase(ctx, "ed"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Inspection(ctx, f.owner, in.ID); err != nil || got.CreatedBy != nil {
		t.Fatalf("after erasing the editor: %+v, %v", got, err)
	}
	if err := s.DeleteInspection(ctx, f.owner, in.ID); err != nil {
		t.Fatal(err)
	}
	if got := dump(t, s, "inspection_observations"); got != "" {
		t.Errorf("observations after delete: %s", got)
	}
}

// TestReconcileUnlinks: an expired share takes the link of its helper to
// the inspections of that apiary; other apiaries and other creators stay.
func TestReconcileUnlinks(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	// "ed" also helps at "x"'s apiary and is erased from neither.
	other, err := s.CreateHive(ctx, f.otherOwner, Hive{ApiaryID: f.other.ID, Name: "Waldvolk"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddMember(ctx, f.otherOwner, f.other.ID, "ed", RoleEditor); err != nil {
		t.Fatal(err)
	}
	date := f.now.Add(-time.Hour)
	mine, _ := s.CreateInspection(ctx, f.editor, Inspection{HiveID: f.hive.ID, Date: date})
	there, _ := s.CreateInspection(ctx, f.editor, Inspection{HiveID: other.ID, Date: date})
	owners, _ := s.CreateInspection(ctx, f.owner, Inspection{HiveID: f.hive.ID, Date: date})
	// Only the share at "o"'s apiary goes missing (its row), so only that
	// one expires.
	if _, err := s.db.Exec(`UPDATE apiary_members SET missing_since = ? WHERE member_sub = 'ed' AND apiary_id = ?`,
		FormatTime(f.now.Add(-MissingRetention)), f.a.ID); err != nil {
		t.Fatal(err)
	}
	r, err := s.Reconcile(ctx, func(sub string) bool { return sub != "ed" })
	if err != nil || r.Unlinked != 1 || r.Deleted != 1 {
		t.Fatalf("reconcile: %+v, %v", r, err)
	}
	for _, tc := range []struct {
		id, want string
	}{{mine.ID, ""}, {there.ID, "ed"}, {owners.ID, "o"}} {
		in, err := s.Inspection(ctx, Owner("o"), tc.id)
		if errors.Is(err, ErrNotFound) {
			in, err = s.Inspection(ctx, Owner("x"), tc.id)
		}
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		if in.CreatedBy != nil {
			got = *in.CreatedBy
		}
		if got != tc.want {
			t.Errorf("creator of %s = %q, want %q", tc.id, got, tc.want)
		}
	}
}
