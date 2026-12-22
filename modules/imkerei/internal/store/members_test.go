package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"vereinos.org/vereinos/modules/imkerei/internal/store/storetest"
)

// dump returns every row of table as text, in a fixed order.
// laterColumns were added to their table by a later migration. Old rows
// have NULL there; dump leaves them out then, so that the migration tests
// of older stages compare the rows as they were.
var laterColumns = map[string]bool{"hives.parent_hive_id": true, "batch_inspection_hives.last_skip_id": true, "actions.harvest_id": true,
	"stock_items.feed_type_id": true, "stock_items.honey_type": true, "stock_items.jar_type_id": true, "stock_movements.filling_id": true,
	"stock_movements.created_by_sub": true, "harvests.honey_lot_id": true, "stock_items.sale_price_cents": true, "stock_items.vat_rate_bp": true,
	"stock_movements.sale_line_id": true, "actions.client_id": true, "actions.client_hash": true, "harvests.client_id": true,
	"harvests.client_hash": true}

func dump(t *testing.T, s *Store, table string) string {
	t.Helper()
	rows, err := s.db.Query(`SELECT * FROM ` + table + ` ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		for i, v := range vals {
			if v == nil && laterColumns[table+"."+cols[i]] {
				continue
			}
			b.WriteString(cols[i] + "=")
			if v == nil {
				b.WriteString("NULL")
			} else {
				b.WriteString(fmtAny(v))
			}
			b.WriteString(";")
		}
		b.WriteString("\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func fmtAny(v any) string {
	if b, ok := v.([]byte); ok {
		return string(b)
	}
	return fmt.Sprintf("%v", v)
}

// TestMigration0002 runs migration 0002 on a database of stage 1a with
// data: the data stays as it was, and no share exists.
func TestMigration0002(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "imkerei.db")
	first, err := fs.ReadFile(migrationFiles, "migrations/0001_apiaries_hives.sql")
	if err != nil {
		t.Fatal(err)
	}
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, fstest.MapFS{"migrations/0001_apiaries_hives.sql": {Data: first}}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO apiaries VALUES ('00000000-0000-4000-8000-000000000001', 'sub-a', 'Garten', 'Chemnitz', 50.83, 12.92, 'subjective', '2026-10-01T10:00:00.000Z', '2026-10-02T10:00:00.000Z')`,
		`INSERT INTO apiaries VALUES ('00000000-0000-4000-8000-000000000002', 'sub-b', 'Wald', NULL, NULL, NULL, 'data_driven', '2026-10-01T10:00:00.000Z', '2026-10-01T10:00:00.000Z')`,
		`INSERT INTO hives VALUES ('00000000-0000-4000-8000-000000000003', '00000000-0000-4000-8000-000000000001', 'Volk 1', 'sanft', '2026-04-15T00:00:00.000Z', 'ACTIVE', 0, 2, '{"inspection":{"frequencyDays":7,"calendarEnabled":true}}', '2026-10-01T10:00:00.000Z', '2026-10-01T10:00:00.000Z')`,
		`INSERT INTO hives VALUES ('00000000-0000-4000-8000-000000000004', '00000000-0000-4000-8000-000000000002', 'Volk B', '', NULL, 'DEAD', NULL, NULL, '{}', '2026-10-01T10:00:00.000Z', '2026-10-01T10:00:00.000Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	old := &Store{db: db}
	if v := userVersion(t, old); v != 1 {
		t.Fatalf("user_version of the 1a database = %d", v)
	}
	apiaries, hives := dump(t, old, "apiaries"), dump(t, old, "hives")
	_ = db.Close()

	s := open(t, path)
	if v := userVersion(t, s); v != latest(t) {
		t.Fatalf("user_version after migration = %d", v)
	}
	if got := dump(t, s, "apiaries"); got != apiaries {
		t.Errorf("apiaries changed:\n%s\nwas\n%s", got, apiaries)
	}
	if got := dump(t, s, "hives"); got != hives {
		t.Errorf("hives changed:\n%s\nwas\n%s", got, hives)
	}
	if got := dump(t, s, "apiary_members"); got != "" {
		t.Errorf("apiary_members after migration: %s", got)
	}
	// The old data works with the new queries.
	list, err := s.Hives(ctx, Owner("sub-a"), HiveFilter{})
	if err != nil || len(list) != 1 || list[0].Name != "Volk 1" || list[0].Role != RoleOwner {
		t.Fatalf("hives of sub-a: %+v, %v", list, err)
	}
}

// shareFixture is an apiary of the owner "o" shared with "ed" (EDITOR)
// and "vi" (VIEWER), with one hive, and an apiary of "x".
type shareFixture struct {
	s          *Store
	now        *time.Time
	a, other   Apiary
	hive       Hive
	ed, vi     Member
	owner      Actor
	editor     Actor
	viewer     Actor
	stranger   Actor
	otherOwner Actor
}

func newShareFixture(t *testing.T) *shareFixture {
	t.Helper()
	return newShareFixtureIn(t, nil)
}

// newShareFixtureIn is newShareFixture with the club time zone loc (nil:
// DefaultZone).
func newShareFixtureIn(t *testing.T, loc *time.Location) *shareFixture {
	t.Helper()
	ctx := context.Background()
	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	f := &shareFixture{now: &now}
	var err error
	f.s, err = Open(ctx, storetest.Migrated(t, filepath.Join(t.TempDir(), "imkerei.db")), Options{Now: func() time.Time { return *f.now }, Location: loc})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.s.Close() })
	f.owner, f.editor, f.viewer = Actor{Sub: "o", Shares: true}, Actor{Sub: "ed", Shares: true}, Actor{Sub: "vi", Shares: true}
	f.stranger, f.otherOwner = Actor{Sub: "st", Shares: true}, Actor{Sub: "x", Shares: true}
	if f.a, err = f.s.CreateApiary(ctx, f.owner, Apiary{Name: "Garten"}); err != nil {
		t.Fatal(err)
	}
	if f.other, err = f.s.CreateApiary(ctx, f.otherOwner, Apiary{Name: "Wald"}); err != nil {
		t.Fatal(err)
	}
	if f.hive, err = f.s.CreateHive(ctx, f.owner, Hive{ApiaryID: f.a.ID, Name: "Volk"}); err != nil {
		t.Fatal(err)
	}
	if f.ed, err = f.s.AddMember(ctx, f.owner, f.a.ID, "ed", RoleEditor); err != nil {
		t.Fatal(err)
	}
	if f.vi, err = f.s.AddMember(ctx, f.owner, f.a.ID, "vi", RoleViewer); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestShareRoles(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	for _, tc := range []struct {
		actor Actor
		role  Role
	}{{f.owner, RoleOwner}, {f.editor, RoleEditor}, {f.viewer, RoleViewer}} {
		a, err := s.Apiary(ctx, tc.actor, f.a.ID)
		if err != nil || a.Role != tc.role || a.HiveCount != 1 {
			t.Errorf("%s: apiary %+v, %v", tc.actor.Sub, a, err)
		}
		list, err := s.Apiaries(ctx, tc.actor)
		if err != nil || len(list) != 1 || list[0].Role != tc.role {
			t.Errorf("%s: apiaries %+v, %v", tc.actor.Sub, list, err)
		}
		hives, err := s.Hives(ctx, tc.actor, HiveFilter{})
		if err != nil || len(hives) != 1 {
			t.Errorf("%s: hives %+v, %v", tc.actor.Sub, hives, err)
		}
		// Without shares counting, helpers reach nothing; the owner does.
		off := Actor{Sub: tc.actor.Sub}
		_, err = s.Apiary(ctx, off, f.a.ID)
		if (tc.role == RoleOwner) != (err == nil) {
			t.Errorf("%s without shares: %v", tc.actor.Sub, err)
		}
	}
	if _, err := s.Apiary(ctx, f.stranger, f.a.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("stranger: %v", err)
	}

	var forbidden *ForbiddenError
	// The viewer may not change hives, the editor may, only the owner
	// deletes for good.
	if _, err := s.UpdateHive(ctx, f.viewer, f.hive.ID, func(*Hive) error { return nil }); !errors.As(err, &forbidden) || forbidden.Role != RoleViewer {
		t.Errorf("viewer updates a hive: %v", err)
	}
	if _, err := s.CreateHive(ctx, f.viewer, Hive{ApiaryID: f.a.ID, Name: "x"}); !errors.Is(err, ErrForbidden) {
		t.Errorf("viewer creates a hive: %v", err)
	}
	if _, err := s.UpdateHive(ctx, f.editor, f.hive.ID, func(h *Hive) error { h.Notes = "gut"; return nil }); err != nil {
		t.Errorf("editor updates a hive: %v", err)
	}
	if err := s.DeleteHive(ctx, f.editor, f.hive.ID); !errors.Is(err, ErrForbidden) {
		t.Errorf("editor deletes a hive for good: %v", err)
	}
	if _, err := s.UpdateApiary(ctx, f.editor, f.a.ID, func(*Apiary) error { return nil }); !errors.Is(err, ErrForbidden) {
		t.Errorf("editor updates the apiary: %v", err)
	}
	if _, err := s.DeleteApiary(ctx, f.editor, f.a.ID); !errors.Is(err, ErrForbidden) {
		t.Errorf("editor deletes the apiary: %v", err)
	}
	if _, err := s.Members(ctx, f.editor, f.a.ID); !errors.Is(err, ErrForbidden) {
		t.Errorf("editor lists members: %v", err)
	}
	// The editor moves no hive into an apiary out of reach.
	if _, err := s.UpdateHive(ctx, f.editor, f.hive.ID, func(h *Hive) error { h.ApiaryID = f.other.ID; return nil }); !errors.Is(err, ErrNotFound) {
		t.Errorf("editor moves a hive away: %v", err)
	}
	// Shares: self, twice, of another apiary.
	if _, err := s.AddMember(ctx, f.owner, f.a.ID, "o", RoleViewer); !errors.Is(err, ErrSelf) {
		t.Errorf("owner shares with itself: %v", err)
	}
	if _, err := s.AddMember(ctx, f.owner, f.a.ID, "ed", RoleViewer); !errors.Is(err, ErrAlreadyMember) {
		t.Errorf("second share: %v", err)
	}
	if _, err := s.AddMember(ctx, f.stranger, f.a.ID, "zz", RoleViewer); !errors.Is(err, ErrNotFound) {
		t.Errorf("stranger shares: %v", err)
	}
	if err := s.RemoveMember(ctx, f.otherOwner, f.other.ID, f.ed.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("member of A removed over B: %v", err)
	}
	m, err := s.UpdateMember(ctx, f.owner, f.a.ID, f.vi.ID, RoleEditor)
	if err != nil || m.Role != RoleEditor {
		t.Fatalf("role change: %+v, %v", m, err)
	}
	if a, _ := s.Apiary(ctx, f.viewer, f.a.ID); a.Role != RoleEditor {
		t.Errorf("role after change: %s", a.Role)
	}
	if err := s.LeaveApiary(ctx, "vi", f.a.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.LeaveApiary(ctx, "vi", f.a.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("leave twice: %v", err)
	}
	if err := s.LeaveApiary(ctx, "o", f.a.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("owner leaves: %v", err)
	}
	if _, err := s.Apiary(ctx, f.viewer, f.a.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("after leaving: %v", err)
	}
}

func TestReconcile(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	present := func(missing ...string) members {
		return func(sub string) bool {
			for _, m := range missing {
				if m == sub {
					return false
				}
			}
			return true
		}
	}
	r, err := s.Reconcile(ctx, present())
	if err != nil || r != (Reconciled{}) {
		t.Fatalf("nothing to do: %+v, %v", r, err)
	}
	// The editor goes missing: no access, not listed, the row stays.
	start := *f.now
	if r, err = s.Reconcile(ctx, present("ed")); err != nil || r != (Reconciled{Missing: 1}) {
		t.Fatalf("missing: %+v, %v", r, err)
	}
	if _, err := s.Apiary(ctx, f.editor, f.a.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing editor reaches the apiary: %v", err)
	}
	if list, _ := s.Members(ctx, f.owner, f.a.ID); len(list) != 1 || list[0].Sub != "vi" {
		t.Errorf("members: %+v", list)
	}
	if _, err := s.UpdateMember(ctx, f.owner, f.a.ID, f.ed.ID, RoleViewer); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing member changed: %v", err)
	}
	ex, _ := s.Export(ctx, "ed")
	if len(ex.Memberships) != 1 || ex.Memberships[0].MissingSince == nil || !ex.Memberships[0].MissingSince.Equal(start) {
		t.Errorf("export of the missing editor: %+v", ex.Memberships)
	}
	// Still missing later: missing_since keeps the first time.
	*f.now = start.Add(10 * 24 * time.Hour)
	if r, _ = s.Reconcile(ctx, present("ed")); r != (Reconciled{}) {
		t.Errorf("again missing: %+v", r)
	}
	// Back: access again.
	if r, _ = s.Reconcile(ctx, present()); r != (Reconciled{Back: 1}) {
		t.Errorf("back: %+v", r)
	}
	if a, err := s.Apiary(ctx, f.editor, f.a.ID); err != nil || a.Role != RoleEditor {
		t.Errorf("editor back: %+v, %v", a, err)
	}
	// Missing again, 30 days less a second: stays; then it goes.
	missing := *f.now
	_, _ = s.Reconcile(ctx, present("ed"))
	*f.now = missing.Add(MissingRetention - time.Second)
	if r, _ = s.Reconcile(ctx, present("ed")); r.Deleted != 0 {
		t.Errorf("deleted too early: %+v", r)
	}
	*f.now = missing.Add(MissingRetention)
	if r, _ = s.Reconcile(ctx, present("ed")); r != (Reconciled{Deleted: 1}) {
		t.Errorf("after 30 days: %+v", r)
	}
	if got := dump(t, s, "apiary_members"); strings.Contains(got, "member_sub=ed;") || !strings.Contains(got, "member_sub=vi;") {
		t.Errorf("rows after 30 days:\n%s", got)
	}
}

func TestExportEraseShares(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	ex, err := s.Export(ctx, "o")
	if err != nil || len(ex.Apiaries) != 1 || len(ex.Apiaries[0].Members) != 2 || len(ex.Memberships) != 0 {
		t.Fatalf("export of the owner: %+v, %v", ex, err)
	}
	ex, err = s.Export(ctx, "ed")
	if err != nil || len(ex.Apiaries) != 0 || len(ex.Memberships) != 1 || ex.Memberships[0].ApiaryID != f.a.ID || ex.Memberships[0].Role != RoleEditor {
		t.Fatalf("export of the editor: %+v, %v", ex, err)
	}
	// Erasing the helper takes its shares only.
	if err := s.Erase(ctx, "ed"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Apiary(ctx, f.owner, f.a.ID); err != nil {
		t.Fatalf("owner's apiary after erasing the helper: %v", err)
	}
	if got := dump(t, s, "apiary_members"); strings.Contains(got, "member_sub=ed;") || !strings.Contains(got, "member_sub=vi;") {
		t.Errorf("rows after erasing the helper:\n%s", got)
	}
	// Erasing the owner takes apiary, hives and shares.
	if err := s.Erase(ctx, "o"); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"apiary_members", "hives"} {
		if got := dump(t, s, table); got != "" {
			t.Errorf("%s after erasing the owner:\n%s", table, got)
		}
	}
	if list, _ := s.Apiaries(ctx, f.otherOwner); len(list) != 1 {
		t.Errorf("apiaries of x: %+v", list)
	}
}
