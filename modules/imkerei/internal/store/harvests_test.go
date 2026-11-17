package store

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
	"time"
)

// foreignKeyCheck returns the rows PRAGMA foreign_key_check finds.
func foreignKeyCheck(t *testing.T, s *Store) int {
	t.Helper()
	rows, err := s.db.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		n++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestMigration0013 runs migration 0013 on a database of stage 2g
// (version 12) with actions and a treatment: every row stays as it was,
// the foreign keys hold, and an old hive is harvested with a conflict
// from its old treatment.
func TestMigration0013(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "imkerei.db")
	old := fstest.MapFS{}
	names, err := fs.Glob(migrationFiles, "migrations/00[01][0-9]_*.sql")
	if err != nil {
		t.Fatal(err)
	}
	names = slices.DeleteFunc(names, func(n string) bool { return n > "migrations/0013" })
	if len(names) != 12 {
		t.Fatalf("migrations 1 to 12: %v", names)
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
		feed   = "00000000-0000-4000-8000-000000000010"
		treat  = "00000000-0000-4000-8000-000000000011"
	)
	for _, q := range []string{
		`INSERT INTO apiaries VALUES ('` + apiary + `', 'sub-a', 'Garten', 'Chemnitz', 50.83, 12.92, 'data_driven', '2026-10-01T10:00:00.000Z', '2026-10-02T10:00:00.000Z')`,
		`INSERT INTO hives VALUES ('` + hive + `', '` + apiary + `', 'Volk 1', 'sanft', '2026-04-15T00:00:00.000Z', 'ACTIVE', 0, 2, '{}', '2026-10-01T10:00:00.000Z', '2026-10-01T10:00:00.000Z', NULL)`,
		`INSERT INTO apiary_members VALUES ('00000000-0000-4000-8000-000000000005', '` + apiary + `', 'sub-b', 'EDITOR', 'ACTIVE', '2026-10-03T10:00:00.000Z', NULL)`,
		`INSERT INTO actions VALUES ('` + feed + `', '` + hive + `', NULL, 'FEEDING', 'abends', '2026-10-21T18:00:00.000Z', 'sub-b', '2026-10-21T18:00:00.000Z', '2026-10-21T18:00:00.000Z')`,
		`INSERT INTO feeding_actions VALUES ('` + feed + `', 'FONDANT', 1, 'kg', NULL, 'FONDANT', 1, 'kg', 1000, NULL, 77, 770, NULL)`,
		`INSERT INTO actions VALUES ('` + treat + `', '` + hive + `', NULL, 'TREATMENT', NULL, '2026-10-25T10:00:00.000Z', 'sub-a', '2026-10-25T10:00:00.000Z', '2026-10-25T10:00:00.000Z')`,
		`INSERT INTO treatment_actions VALUES ('` + treat + `', 'Oxalsäure', NULL, 20, 'ml', NULL, NULL, 14, NULL, NULL, NULL, NULL)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	before := &Store{db: db}
	if v := userVersion(t, before); v != 12 {
		t.Fatalf("user_version of the old database = %d", v)
	}
	tables, err := before.Tables(ctx)
	if err != nil {
		t.Fatal(err)
	}
	was := map[string]string{}
	for _, table := range tables {
		was[table] = dump(t, before, table)
	}
	_ = db.Close()

	now := time.Date(2026, 11, 3, 10, 0, 0, 0, time.UTC)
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
	if n := foreignKeyCheck(t, s); n != 0 {
		t.Fatalf("foreign_key_check: %d rows", n)
	}

	editor := Actor{Sub: "sub-b", Shares: true}
	h, err := s.CreateHarvest(ctx, editor, HarvestInput{ApiaryID: apiary, Date: time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC),
		Hives: []HarvestHiveInput{{HiveID: hive, FramesTaken: 4}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Conflicts) != 1 || h.Conflicts[0].Product != "Oxalsäure" {
		t.Fatalf("conflicts of the old treatment: %+v", h.Conflicts)
	}
	if _, err := s.SetHarvestWeight(ctx, editor, h.ID, 8, "kg"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.FinalizeHarvest(ctx, editor, h.ID); err != nil {
		t.Fatal(err)
	}
	list, err := s.Actions(ctx, editor, ActionFilter{Type: ActionHarvest})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].HarvestID == nil || *list[0].HarvestID != h.ID || list[0].Harvest == nil || list[0].Harvest.Amount != 8 {
		t.Fatalf("HARVEST actions: %+v", list)
	}
	if n := foreignKeyCheck(t, s); n != 0 {
		t.Fatalf("foreign_key_check after a harvest: %d rows", n)
	}
}

// TestHarvestDeletes: a hive deleted for good leaves the harvest with its
// name and without the link; the apiary takes its harvests with it.
func TestHarvestDeletes(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "imkerei.db"))
	owner := Owner("sub-a")
	a, err := s.CreateApiary(ctx, owner, Apiary{Name: "Garten", InspectionType: "data_driven"})
	if err != nil {
		t.Fatal(err)
	}
	var hives []string
	for _, name := range []string{"Volk 1", "Volk 2"} {
		h, err := s.CreateHive(ctx, owner, Hive{ApiaryID: a.ID, Name: name})
		if err != nil {
			t.Fatal(err)
		}
		hives = append(hives, h.ID)
	}
	h, err := s.CreateHarvest(ctx, owner, HarvestInput{ApiaryID: a.ID, Date: time.Now(),
		Hives: []HarvestHiveInput{{HiveID: hives[0], FramesTaken: 3}, {HiveID: hives[1], FramesTaken: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetHarvestWeight(ctx, owner, h.ID, 20, "kg"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.FinalizeHarvest(ctx, owner, h.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteHive(ctx, owner, hives[0]); err != nil {
		t.Fatal(err)
	}
	got, err := s.Harvest(ctx, owner, h.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Hives) != 2 || got.Hives[0].HiveID != nil || got.Hives[0].HiveName != "Volk 1" || got.Hives[1].HiveID == nil {
		t.Fatalf("hives after the delete: %+v", got.Hives)
	}
	if n := foreignKeyCheck(t, s); n != 0 {
		t.Fatalf("foreign_key_check: %d rows", n)
	}
	if _, err := s.DeleteApiary(ctx, owner, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Harvest(ctx, owner, h.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("harvest after the apiary: %v", err)
	}
	for _, table := range []string{"harvests", "harvest_hives", "harvest_actions"} {
		if rows := dump(t, s, table); rows != "" {
			t.Errorf("%s after the apiary: %s", table, rows)
		}
	}
}

// TestOrphanHarvestAction: a HARVEST action keeps its harvest locked
// while the harvest exists. Once a hive moved away, the harvest was
// reopened and deleted, its action has no harvest and goes like any
// other; it still does not change.
func TestOrphanHarvestAction(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "imkerei.db"))
	owner := Owner("sub-a")
	var apiaries []string
	for _, name := range []string{"Garten", "Wiese"} {
		a, err := s.CreateApiary(ctx, owner, Apiary{Name: name, InspectionType: "data_driven"})
		if err != nil {
			t.Fatal(err)
		}
		apiaries = append(apiaries, a.ID)
	}
	var hives []string
	for _, name := range []string{"Volk 1", "Volk 2"} {
		h, err := s.CreateHive(ctx, owner, Hive{ApiaryID: apiaries[0], Name: name})
		if err != nil {
			t.Fatal(err)
		}
		hives = append(hives, h.ID)
	}
	h, err := s.CreateHarvest(ctx, owner, HarvestInput{ApiaryID: apiaries[0], Date: time.Now(),
		Hives: []HarvestHiveInput{{HiveID: hives[0], FramesTaken: 3}, {HiveID: hives[1], FramesTaken: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetHarvestWeight(ctx, owner, h.ID, 20, "kg"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.FinalizeHarvest(ctx, owner, h.ID); err != nil {
		t.Fatal(err)
	}
	actionOf := func(hive string) Action {
		t.Helper()
		list, err := s.Actions(ctx, owner, ActionFilter{HiveID: hive, Type: ActionHarvest})
		if err != nil || len(list) != 1 {
			t.Fatalf("HARVEST actions of %s: %v, %d", hive, err, len(list))
		}
		return list[0]
	}
	if a := actionOf(hives[0]); a.HarvestID == nil {
		t.Fatal("action without its harvest")
	} else if err := s.DeleteAction(ctx, owner, a.ID); !errors.Is(err, ErrHarvestAction) {
		t.Fatalf("delete of an action with its harvest: %v", err)
	}

	if _, err := s.UpdateHive(ctx, owner, hives[1], func(h *Hive) error { h.ApiaryID = apiaries[1]; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReopenHarvest(ctx, owner, h.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteHarvest(ctx, owner, h.ID); err != nil {
		t.Fatal(err)
	}
	orphan := actionOf(hives[1])
	if orphan.HarvestID != nil {
		t.Fatalf("harvest of the action after the delete: %v", *orphan.HarvestID)
	}
	if _, err := s.UpdateAction(ctx, owner, orphan.ID, func(*Action) error { return nil }); !errors.Is(err, ErrHarvestAction) {
		t.Fatalf("update of an orphan HARVEST action: %v", err)
	}
	if err := s.DeleteAction(ctx, owner, orphan.ID); err != nil {
		t.Fatalf("delete of an orphan HARVEST action: %v", err)
	}
	if rows := dump(t, s, "harvest_actions"); rows != "" {
		t.Errorf("harvest_actions after the delete: %s", rows)
	}
}
