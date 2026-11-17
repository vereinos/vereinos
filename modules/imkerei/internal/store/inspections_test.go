package store

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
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
	if v := userVersion(t, s); v != latest(t) {
		t.Fatalf("user_version after migration = %d", v)
	}
	for _, table := range tables {
		if got := dump(t, s, table); got != was[table] {
			t.Errorf("%s changed:\n%s\nwas\n%s", table, got, was[table])
		}
	}
	for _, table := range []string{"boxes", "inspections", "inspection_observations", "missing_authors"} {
		if got := dump(t, s, table); got != "" {
			t.Errorf("%s after migration: %s", table, got)
		}
	}
	// The old data works with the new queries.
	h, err := s.Hive(ctx, Actor{Sub: "sub-b", Shares: true}, "00000000-0000-4000-8000-000000000003")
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
	if err := s.DeleteInspection(ctx, f.viewer, in.ID, DeleteOptions{}); !errors.Is(err, ErrForbidden) {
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
	if err := s.DeleteInspection(ctx, f.owner, in.ID, DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := dump(t, s, "inspection_observations"); got != "" {
		t.Errorf("observations after delete: %s", got)
	}
}

// creator returns the subject that created inspection id, "" for none.
func creator(t *testing.T, s *Store, id string) string {
	t.Helper()
	var sub sql.NullString
	if err := s.db.QueryRow(`SELECT created_by_sub FROM inspections WHERE id = ?`, id).Scan(&sub); err != nil {
		t.Fatal(err)
	}
	return sub.String
}

// presentBut is a directory with everyone except missing.
func presentBut(missing ...string) members {
	return func(sub string) bool { return !slices.Contains(missing, sub) }
}

// members is a directory of members only: a share counts when its helper
// is a member, whoever the keeper.
type members func(sub string) bool

func (m members) Allowed(_, sub string) bool { return m(sub) }
func (m members) Known(sub string) bool      { return m(sub) }

// TestReconcileUnlinks: a helper missing from the directory for 30 days
// loses the link to his inspections at every apiary of others, together
// with his shares; the keeper's own link stays.
func TestReconcileUnlinks(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	// "ed" also helps at "x"'s apiary.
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
	start := *f.now
	if r, err := s.Reconcile(ctx, presentBut("ed")); err != nil || r != (Reconciled{Missing: 2}) {
		t.Fatalf("missing: %+v, %v", r, err)
	}
	*f.now = start.Add(MissingRetention - time.Second)
	if r, _ := s.Reconcile(ctx, presentBut("ed")); r != (Reconciled{}) || creator(t, s, mine.ID) != "ed" {
		t.Fatalf("before 30 days: %+v", r)
	}
	*f.now = start.Add(MissingRetention)
	if r, err := s.Reconcile(ctx, presentBut("ed")); err != nil || r != (Reconciled{Deleted: 2, Unlinked: 2}) {
		t.Fatalf("after 30 days: %+v, %v", r, err)
	}
	for id, want := range map[string]string{mine.ID: "", there.ID: "", owners.ID: "o"} {
		if got := creator(t, s, id); got != want {
			t.Errorf("creator of %s = %q, want %q", id, got, want)
		}
	}
	if got := dump(t, s, "missing_authors"); got != "" {
		t.Errorf("missing_authors after unlinking: %s", got)
	}
}

// TestReconcileAuthors: the link of a creator goes by the subject, not by
// the apiary of the hive today, 30 days after it went missing and once no
// share is left.
func TestReconcileAuthors(t *testing.T) {
	ctx := context.Background()
	setup := func(t *testing.T) (*shareFixture, Inspection) {
		t.Helper()
		f := newShareFixture(t)
		in, err := f.s.CreateInspection(ctx, f.editor, Inspection{HiveID: f.hive.ID, Date: f.now.Add(-time.Hour)})
		if err != nil {
			t.Fatal(err)
		}
		return f, in
	}
	// expires checks that the link of in stays until start plus 30 days
	// less a second and goes at start plus 30 days, with "ed" missing.
	expires := func(t *testing.T, f *shareFixture, in Inspection, start time.Time) {
		t.Helper()
		*f.now = start.Add(MissingRetention - time.Second)
		if _, err := f.s.Reconcile(ctx, presentBut("ed")); err != nil {
			t.Fatal(err)
		}
		if got := creator(t, f.s, in.ID); got != "ed" {
			t.Fatalf("link before 30 days: %q", got)
		}
		*f.now = start.Add(MissingRetention)
		r, err := f.s.Reconcile(ctx, presentBut("ed"))
		if err != nil || r.Unlinked != 1 {
			t.Fatalf("after 30 days: %+v, %v", r, err)
		}
		if got := creator(t, f.s, in.ID); got != "" {
			t.Fatalf("link after 30 days: %q", got)
		}
		if got := dump(t, f.s, "missing_authors"); got != "" {
			t.Errorf("missing_authors after unlinking: %s", got)
		}
	}

	t.Run("hive moved to another apiary of the keeper", func(t *testing.T) {
		f, in := setup(t)
		b, err := f.s.CreateApiary(ctx, f.owner, Apiary{Name: "Feld"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.s.UpdateHive(ctx, f.owner, f.hive.ID, func(h *Hive) error { h.ApiaryID = b.ID; return nil }); err != nil {
			t.Fatal(err)
		}
		start := *f.now
		if r, err := f.s.Reconcile(ctx, presentBut("ed")); err != nil || r != (Reconciled{Missing: 1}) {
			t.Fatalf("missing: %+v, %v", r, err)
		}
		expires(t, f, in, start)
		if got := dump(t, f.s, "apiary_members"); strings.Contains(got, "member_sub=ed;") {
			t.Errorf("share of ed stayed:\n%s", got)
		}
	})

	t.Run("helper left the apiary", func(t *testing.T) {
		f, in := setup(t)
		// His own apiary keeps his link to his own inspections.
		mine, err := f.s.CreateApiary(ctx, f.editor, Apiary{Name: "Eigen"})
		if err != nil {
			t.Fatal(err)
		}
		h, err := f.s.CreateHive(ctx, f.editor, Hive{ApiaryID: mine.ID, Name: "Eigenes"})
		if err != nil {
			t.Fatal(err)
		}
		own, err := f.s.CreateInspection(ctx, f.editor, Inspection{HiveID: h.ID, Date: f.now.Add(-time.Hour)})
		if err != nil {
			t.Fatal(err)
		}
		if err := f.s.LeaveApiary(ctx, "ed", f.a.ID); err != nil {
			t.Fatal(err)
		}
		start := *f.now
		if r, err := f.s.Reconcile(ctx, presentBut("ed")); err != nil || r != (Reconciled{}) {
			t.Fatalf("missing: %+v, %v", r, err)
		}
		if got := dump(t, f.s, "missing_authors"); got != "sub=ed;missing_since="+FormatTime(start)+";\n" {
			t.Errorf("missing_authors: %q", got)
		}
		ex, err := f.s.Export(ctx, "ed")
		if err != nil || ex.AuthorMissingSince == nil || !ex.AuthorMissingSince.Equal(start) {
			t.Errorf("export: %+v, %v", ex.AuthorMissingSince, err)
		}
		expires(t, f, in, start)
		if got := creator(t, f.s, own.ID); got != "ed" {
			t.Errorf("link at his own apiary: %q", got)
		}
	})

	t.Run("helper removed by the keeper", func(t *testing.T) {
		f, in := setup(t)
		if err := f.s.RemoveMember(ctx, f.owner, f.a.ID, f.ed.ID); err != nil {
			t.Fatal(err)
		}
		// In the directory: the link stays, however long.
		*f.now = f.now.Add(2 * MissingRetention)
		if r, err := f.s.Reconcile(ctx, presentBut()); err != nil || r != (Reconciled{}) {
			t.Fatalf("present: %+v, %v", r, err)
		}
		if got := creator(t, f.s, in.ID); got != "ed" {
			t.Fatalf("link of a removed helper: %q", got)
		}
		if got := dump(t, f.s, "missing_authors"); got != "" {
			t.Errorf("missing_authors: %s", got)
		}
		start := *f.now
		if _, err := f.s.Reconcile(ctx, presentBut("ed")); err != nil {
			t.Fatal(err)
		}
		expires(t, f, in, start)
	})

	t.Run("back within 30 days", func(t *testing.T) {
		f, in := setup(t)
		if err := f.s.LeaveApiary(ctx, "ed", f.a.ID); err != nil {
			t.Fatal(err)
		}
		first := *f.now
		if _, err := f.s.Reconcile(ctx, presentBut("ed")); err != nil {
			t.Fatal(err)
		}
		*f.now = first.Add(20 * 24 * time.Hour)
		if _, err := f.s.Reconcile(ctx, presentBut()); err != nil {
			t.Fatal(err)
		}
		if got := dump(t, f.s, "missing_authors"); got != "" {
			t.Errorf("missing_authors after coming back: %s", got)
		}
		// Missing again: the 30 days start anew.
		*f.now = first.Add(25 * 24 * time.Hour)
		again := *f.now
		if _, err := f.s.Reconcile(ctx, presentBut("ed")); err != nil {
			t.Fatal(err)
		}
		*f.now = first.Add(MissingRetention)
		if r, _ := f.s.Reconcile(ctx, presentBut("ed")); r.Unlinked != 0 || creator(t, f.s, in.ID) != "ed" {
			t.Fatalf("unlinked counting from the first time: %+v", r)
		}
		expires(t, f, in, again)
	})

	t.Run("erase", func(t *testing.T) {
		f, in := setup(t)
		if err := f.s.LeaveApiary(ctx, "ed", f.a.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := f.s.Reconcile(ctx, presentBut("ed")); err != nil {
			t.Fatal(err)
		}
		if err := f.s.Erase(ctx, "ed"); err != nil {
			t.Fatal(err)
		}
		if got := dump(t, f.s, "missing_authors"); got != "" || creator(t, f.s, in.ID) != "" {
			t.Errorf("after the erase: %q, creator %q", got, creator(t, f.s, in.ID))
		}
	})
}
