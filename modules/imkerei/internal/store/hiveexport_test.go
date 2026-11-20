package store

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

// exportNames returns "apiary/hive" of every row of the whole hive list
// of actor, following the cursors, and the total of the first page.
func exportNames(t *testing.T, s *Store, actor Actor, limit int) ([]string, int) {
	t.Helper()
	var names []string
	cursor, total := "", -1
	for n := 0; ; n++ {
		if n > 10 {
			t.Fatal("more than 10 pages")
		}
		page, err := s.HiveExport(context.Background(), actor, []string{"apiary", "name"}, cursor, limit)
		if err != nil {
			t.Fatal(err)
		}
		if total < 0 {
			total = page.Total
		} else if page.Total != total {
			t.Fatalf("page %d: total %d, first page %d", n, page.Total, total)
		}
		for _, r := range page.Rows {
			names = append(names, r.Cells[0].(string)+"/"+r.Cells[1].(string))
		}
		if !page.More {
			return names, total
		}
		cursor = page.Rows[len(page.Rows)-1].Cursor
	}
}

// TestHiveExportAccess: the list holds the hives the actor sees in the
// surface: its own apiaries, the shared ones only while shares count,
// never apiaries of others or ARCHIVED hives.
func TestHiveExportAccess(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	mustHive := func(actor Actor, apiary, name, status string) {
		t.Helper()
		if _, err := s.CreateHive(ctx, actor, Hive{ApiaryID: apiary, Name: name, Status: status}); err != nil {
			t.Fatal(err)
		}
	}
	mustHive(f.owner, f.a.ID, "Alt", StatusArchived)
	mustHive(f.owner, f.a.ID, "Verkauft", StatusSold)
	mustHive(f.otherOwner, f.other.ID, "Fremd", StatusActive)
	own, err := s.CreateApiary(ctx, f.editor, Apiary{Name: "Aue"})
	if err != nil {
		t.Fatal(err)
	}
	mustHive(f.editor, own.ID, "Eigen", StatusActive)

	for _, tc := range []struct {
		name  string
		actor Actor
		want  []string
	}{
		{"owner", f.owner, []string{"Garten/Verkauft", "Garten/Volk"}},
		{"editor with shares", f.editor, []string{"Aue/Eigen", "Garten/Verkauft", "Garten/Volk"}},
		{"editor without fresh directory", Actor{Sub: "ed"}, []string{"Aue/Eigen"}},
		{"viewer with shares", f.viewer, []string{"Garten/Verkauft", "Garten/Volk"}},
		{"viewer without fresh directory", Owner("vi"), nil},
		{"stranger", f.stranger, nil},
		{"unknown subject", Actor{Sub: "never-seen", Shares: true}, nil},
		{"other owner", f.otherOwner, []string{"Wald/Fremd"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, total := exportNames(t, s, tc.actor, 500)
			if !reflect.DeepEqual(got, tc.want) || total != len(tc.want) {
				t.Fatalf("rows %v total %d, want %v", got, total, tc.want)
			}
		})
	}

	// A helper missing from the directory sees the shared apiary no more.
	if _, err := s.Reconcile(ctx, members(func(sub string) bool { return sub != "vi" })); err != nil {
		t.Fatal(err)
	}
	if got, total := exportNames(t, s, f.viewer, 500); got != nil || total != 0 {
		t.Fatalf("missing viewer: %v %d", got, total)
	}
}

// TestHiveExportPaging: 1 201 hives over several apiaries, some with the
// same name, come in three pages of at most 500, in a stable order
// without gaps or doubles.
func TestHiveExportPaging(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	if _, err := s.db.ExecContext(ctx, `DELETE FROM hives`); err != nil {
		t.Fatal(err)
	}
	b, err := s.CreateApiary(ctx, f.owner, Apiary{Name: "Garten"}) // the same name as f.a
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddMember(ctx, f.owner, b.ID, "ed", RoleViewer); err != nil {
		t.Fatal(err)
	}
	c, err := s.CreateApiary(ctx, f.editor, Apiary{Name: "Acker"})
	if err != nil {
		t.Fatal(err)
	}
	apiaries := []string{f.a.ID, b.ID, c.ID}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 1201 {
		_, err := tx.ExecContext(ctx, `INSERT INTO hives (id, apiary_id, name, status, created_at, updated_at) VALUES (?, ?, ?, 'ACTIVE', ?, ?)`,
			fmt.Sprintf("h-%04d", (i*7919)%1201), apiaries[i%3], fmt.Sprintf("Volk %d", i%50), "2026-10-26T12:00:00.000Z", "2026-10-26T12:00:00.000Z")
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	var ids []string
	sizes := []int{}
	cursor := ""
	for {
		page, err := s.HiveExport(ctx, f.editor, []string{"apiary"}, cursor, 500)
		if err != nil {
			t.Fatal(err)
		}
		if page.Total != 1201 {
			t.Fatalf("total %d", page.Total)
		}
		sizes = append(sizes, len(page.Rows))
		for _, r := range page.Rows {
			key, err := s.exportKey(ctx, f.editor, r.Cursor)
			if err != nil {
				t.Fatal(err)
			}
			ids = append(ids, key[0]+"\x00"+key[1]+"\x00"+key[2]+"\x00"+key[3])
		}
		if !page.More {
			break
		}
		cursor = page.Rows[len(page.Rows)-1].Cursor
	}
	if !reflect.DeepEqual(sizes, []int{500, 500, 201}) {
		t.Fatalf("pages %v", sizes)
	}
	seen := map[string]bool{}
	for i, id := range ids {
		if seen[id] {
			t.Fatalf("row %d twice", i)
		}
		seen[id] = true
		if i > 0 && ids[i-1] >= id {
			t.Fatalf("rows %d and %d out of order", i-1, i)
		}
	}
	if len(seen) != 1201 {
		t.Fatalf("%d rows", len(seen))
	}

	// Past the last page: no rows, the same total.
	page, err := s.HiveExport(ctx, f.editor, []string{"apiary"}, encodeCursor([4]string{"\uffff", "x", "x", "x"}), 500)
	if err != nil || len(page.Rows) != 0 || page.More || page.Total != 1201 {
		t.Fatalf("past the end: %+v %v", page, err)
	}
}

// TestHiveExportColumns: only the columns asked for, in their order, are
// read and returned.
func TestHiveExportColumns(t *testing.T) {
	ctx := context.Background()
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	f := newShareFixtureIn(t, loc)
	s := f.s
	// 23:30 UTC is the next day in Berlin.
	installed := time.Date(2026, 4, 30, 23, 30, 0, 0, time.UTC)
	if _, err := s.UpdateHive(ctx, f.owner, f.hive.ID, func(h *Hive) error {
		h.Notes, h.InstallationDate, h.Status = "Sanft, Königin von Anna", &installed, StatusSold
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("ä", MaxExportCell+10)
	heide, err := s.CreateApiary(ctx, f.owner, Apiary{Name: "Heide"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.CreateHive(ctx, f.owner, Hive{ApiaryID: heide.ID, Name: "Zweites", Notes: long})
	if err != nil {
		t.Fatal(err)
	}
	// 22:30 UTC is the next day in Berlin.
	if _, err := s.MoveHives(ctx, f.owner, []string{second.ID}, f.a.ID, time.Date(2026, 10, 19, 22, 30, 0, 0, time.UTC), nil); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		columns []string
		want    [][]any
	}{
		{HiveExportColumns, [][]any{
			{"Garten", "Volk", "SOLD", "2026-05-01", nil, "Sanft, Königin von Anna"},
			{"Garten", "Zweites", "ACTIVE", nil, "2026-10-20", strings.Repeat("ä", MaxExportCell-1) + "…"},
		}},
		{[]string{"notes", "installation_date", "status", "name", "apiary"}, [][]any{
			{"Sanft, Königin von Anna", "2026-05-01", "SOLD", "Volk", "Garten"},
			{strings.Repeat("ä", MaxExportCell-1) + "…", nil, "ACTIVE", "Zweites", "Garten"},
		}},
		{[]string{"name"}, [][]any{{"Volk"}, {"Zweites"}}},
	} {
		page, err := s.HiveExport(ctx, f.viewer, tc.columns, "", 500)
		if err != nil {
			t.Fatal(err)
		}
		var got [][]any
		for _, r := range page.Rows {
			got = append(got, r.Cells)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%v: %q", tc.columns, got)
		}
	}

	for _, cols := range [][]string{nil, {}, {""}, {"name", "name"}, {"name", "owner_sub"}, {"h.notes"}} {
		if _, err := s.HiveExport(ctx, f.owner, cols, "", 500); !errors.Is(err, ErrInvalidColumns) {
			t.Errorf("columns %q: %v", cols, err)
		}
	}

	// A column not asked for is not read: a broken date only fails the
	// export with it.
	if _, err := s.db.ExecContext(ctx, `UPDATE hives SET installation_date = 'kaputt' WHERE id = ?`, f.hive.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.HiveExport(ctx, f.owner, []string{"apiary", "name", "status", "notes"}, "", 500); err != nil {
		t.Fatalf("without the date: %v", err)
	}
	if _, err := s.HiveExport(ctx, f.owner, []string{"installation_date"}, "", 500); err == nil {
		t.Fatal("with the date: no error")
	}
}

// TestHiveExportCursor: a cursor fits the contract; with long names it
// holds the hive alone and still goes on after it; anything else is
// ErrInvalidCursor.
func TestHiveExportCursor(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	long := strings.Repeat("Wiesenblume ", 16)
	for _, name := range []string{long + "1", long + "2", long + "3"} {
		if _, err := s.CreateHive(ctx, f.owner, Hive{ApiaryID: f.a.ID, Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	cursor := ""
	for {
		page, err := s.HiveExport(ctx, f.owner, []string{"name"}, cursor, 1)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range page.Rows {
			if len(r.Cursor) > MaxCursor || strings.ContainsAny(r.Cursor, "=+/") {
				t.Fatalf("cursor %q", r.Cursor)
			}
			got = append(got, r.Cells[0].(string))
		}
		if !page.More {
			break
		}
		cursor = page.Rows[0].Cursor
	}
	if want := []string{"Volk", long + "1", long + "2", long + "3"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("rows %q", got)
	}

	page, err := s.HiveExport(ctx, f.owner, []string{"name"}, "", 2)
	if err != nil {
		t.Fatal(err)
	}
	idOnly := page.Rows[1].Cursor
	if key, err := s.exportKey(ctx, f.owner, idOnly); err != nil || key[2] != long+"1" {
		t.Fatalf("key of the long cursor: %q %v", key, err)
	}
	if err := s.DeleteHive(ctx, f.owner, hiveID(t, s, f.owner, long+"1")); err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{
		"%%%", "a=", strings.Repeat("A", MaxCursor+4), encodeCursor([4]string{}),
		"W10",          // []
		"WyJhIiwiYiJd", // ["a","b"]
		"eyJhIjoxfQ",   // {"a":1}
		idOnly,         // the hive is gone
	} {
		if _, err := s.HiveExport(ctx, f.owner, []string{"name"}, c, 2); !errors.Is(err, ErrInvalidCursor) {
			t.Errorf("cursor %q: %v", c, err)
		}
	}
	// Another actor cannot use the cursor of a hive it does not reach.
	page, err = s.HiveExport(ctx, f.owner, []string{"name"}, "", 3)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.HiveExport(ctx, f.stranger, []string{"name"}, page.Rows[2].Cursor, 2); !errors.Is(err, ErrInvalidCursor) {
		t.Errorf("cursor of a stranger: %v", err)
	}
}

// key1 returns the ID of the hive of actor named name.
func hiveID(t *testing.T, s *Store, actor Actor, name string) string {
	t.Helper()
	hives, err := s.Hives(context.Background(), actor, HiveFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range hives {
		if h.Name == name {
			return h.ID
		}
	}
	t.Fatalf("no hive %q", name)
	return ""
}
