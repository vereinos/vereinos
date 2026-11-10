package store

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// medicineRows returns every row of the whole medicine record of actor
// with columns, following the cursors, and the total of the first page.
func medicineRows(t *testing.T, s *Store, actor Actor, columns []string, limit int, name func(string) (string, bool)) ([][]any, int) {
	t.Helper()
	var rows [][]any
	cursor, total := "", -1
	for n := 0; ; n++ {
		if n > 10 {
			t.Fatal("more than 10 pages")
		}
		page, err := s.MedicineExport(context.Background(), actor, columns, cursor, limit, name)
		if err != nil {
			t.Fatal(err)
		}
		if total < 0 {
			total = page.Total
		} else if page.Total != total {
			t.Fatalf("page %d: total %d, first page %d", n, page.Total, total)
		}
		for _, r := range page.Rows {
			rows = append(rows, r.Cells)
		}
		if !page.More {
			return rows, total
		}
		cursor = page.Rows[len(page.Rows)-1].Cursor
	}
}

// TestMedicineExport: purchases, corrections, treatments and held entries
// of the keeper with the cells of their type, by date; never treatments
// at shared or other apiaries, never notes; the record of a keeper is not
// the helper's.
func TestMedicineExport(t *testing.T) {
	ctx := context.Background()
	f, p, it := stock(t)
	s := f.s
	day := func(v string) time.Time {
		t.Helper()
		d, err := time.Parse(time.RFC3339, v)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	const note = "Notiz nie im Export"
	expiry := day("2027-03-31T00:00:00Z")
	if _, err := s.CreateStockMovement(ctx, f.owner, it.ID, StockMovement{Type: MovementPurchase, Quantity: 100, Date: day("2026-03-01T10:00:00Z"),
		Supplier: ref("Apotheke am Markt"), LotNumber: ref("L1"), ExpiryDate: &expiry, Note: ref(note)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateStockMovement(ctx, f.owner, it.ID, StockMovement{Type: MovementAdjustment, Quantity: -2.5, Date: day("2026-04-01T10:00:00Z"),
		LotNumber: ref("L1"), Note: ref(note)}); err != nil {
		t.Fatal(err)
	}
	// 00:30 on New Year's Day in Berlin is still the old year in UTC.
	helper := treatment(f.hive.ID, day("2025-12-31T23:30:00Z"), Treatment{Product: "Oxalsäure", ProductID: &p.ID, Quantity: ref(12.5), Unit: "ml",
		LotNumber: ref("L1"), Duration: ref("einmalig")})
	helper.Notes = ref(note)
	if _, err := s.CreateAction(ctx, f.editor, helper); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAction(ctx, f.owner, treatment(f.hive.ID, day("2026-05-01T08:00:00Z"), Treatment{Product: "Thymol", Unit: "g"})); err != nil {
		t.Fatal(err)
	}
	// Held: a treatment at a hive that is gone.
	gone, err := s.CreateHive(ctx, f.owner, Hive{ApiaryID: f.a.ID, Name: "Ableger"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAction(ctx, f.owner, treatment(gone.ID, day("2026-06-01T10:00:00Z"), Treatment{Product: "Oxalsäure", ProductID: &p.ID,
		Quantity: ref(5.0), Unit: "ml"})); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteHive(ctx, f.owner, gone.ID); err != nil {
		t.Fatal(err)
	}
	// Treatments of the owner at the apiary of another keeper shared with
	// it, and the helper's own record.
	if _, err := s.AddMember(ctx, f.otherOwner, f.other.ID, f.owner.Sub, RoleEditor); err != nil {
		t.Fatal(err)
	}
	foreign, err := s.CreateHive(ctx, f.otherOwner, Hive{ApiaryID: f.other.ID, Name: "Fremd"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAction(ctx, f.owner, treatment(foreign.ID, day("2026-07-01T10:00:00Z"), Treatment{Product: "Fremd", Unit: "ml"})); err != nil {
		t.Fatal(err)
	}
	own, err := s.CreateApiary(ctx, f.editor, Apiary{Name: "Aue"})
	if err != nil {
		t.Fatal(err)
	}
	ownHive, err := s.CreateHive(ctx, f.editor, Hive{ApiaryID: own.ID, Name: "Eigen"})
	if err != nil {
		t.Fatal(err)
	}
	formic, err := s.CreateTreatmentProduct(ctx, f.editor, TreatmentProduct{Name: "Ameisensäure", PhysicalForm: "LIQUID", WithdrawalPeriodDays: ref(7)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAction(ctx, f.editor, treatment(ownHive.ID, day("2026-08-01T10:00:00Z"), Treatment{Product: "Ameisensäure",
		ProductID: &formic.ID, Unit: "ml"})); err != nil {
		t.Fatal(err)
	}

	names := func(sub string) (string, bool) {
		if sub == "ed" {
			return "Erika Helferin", true
		}
		return "", false
	}
	all := MedicineExportColumns
	keeper := [][]any{
		{"TREATMENT", "2026-01-01", "Oxalsäure", 12.5, "ml", nil, "L1", nil, "Garten", "Volk", "einmalig", 0, "2026-01-01", "Erika Helferin", false},
		{"PURCHASE", "2026-03-01", "Oxalsäure", 100.0, "ml", "Apotheke am Markt", "L1", "2027-03-31", nil, nil, nil, nil, nil, nil, false},
		{"ADJUSTMENT", "2026-04-01", "Oxalsäure", -2.5, "ml", nil, "L1", nil, nil, nil, nil, nil, nil, nil, false},
		// The owner is not in the directory: no name, never the subject.
		{"TREATMENT", "2026-05-01", "Thymol", nil, "g", nil, nil, nil, "Garten", "Volk", nil, nil, nil, nil, false},
		{"TREATMENT", "2026-06-01", "Oxalsäure", 5.0, "ml", nil, nil, nil, "Garten", "Ableger", nil, 0, "2026-06-01", nil, true},
	}
	for _, tc := range []struct {
		name  string
		actor Actor
		names func(string) (string, bool)
		want  [][]any
	}{
		{"keeper", f.owner, names, keeper},
		{"keeper without shares", Actor{Sub: "o"}, names, keeper},
		{"helper with a share", f.editor, names, [][]any{
			{"TREATMENT", "2026-08-01", "Ameisensäure", nil, "ml", nil, nil, nil, "Aue", "Eigen", nil, 7, "2026-08-08", "Erika Helferin", false},
		}},
		{"viewer", f.viewer, names, nil},
		{"unknown subject", Actor{Sub: "never-seen", Shares: true}, names, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, total := medicineRows(t, s, tc.actor, all, 500, tc.names)
			if total != len(tc.want) || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("rows %v total %d\nwant %v", got, total, tc.want)
			}
		})
	}

	rows, _ := medicineRows(t, s, f.owner, all, 500, func(string) (string, bool) { return "", false })
	b, _ := json.Marshal(rows)
	for _, word := range []string{note, `"o"`, `"ed"`, "Fremd"} {
		if strings.Contains(string(b), word) {
			t.Errorf("%q in the export: %s", word, b)
		}
	}

	// Only the columns asked for, in their order.
	got, _ := medicineRows(t, s, f.owner, []string{"held", "date"}, 500, nil)
	if !reflect.DeepEqual(got[0], []any{false, "2026-01-01"}) || !reflect.DeepEqual(got[4], []any{true, "2026-06-01"}) {
		t.Errorf("held, date: %v", got)
	}
	got, _ = medicineRows(t, s, f.owner, []string{"administered_by"}, 500, nil)
	if !reflect.DeepEqual(got[0], []any{nil}) {
		t.Errorf("without names: %v", got)
	}
}

// TestMedicineExportErrors: wrong columns, limits and cursors.
func TestMedicineExportErrors(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	for _, cols := range [][]string{nil, {"date", "date"}, {"date", "notes"}, {"owner_sub"}} {
		if _, err := f.s.MedicineExport(ctx, f.owner, cols, "", 500, nil); !errors.Is(err, ErrInvalidColumns) {
			t.Errorf("columns %v: %v", cols, err)
		}
	}
	if _, err := f.s.MedicineExport(ctx, f.owner, []string{"date"}, "", 0, nil); err == nil {
		t.Error("limit 0 accepted")
	}
	for _, c := range []string{
		"%%", "W10", "WyJhIiwiYiJd",
		encodeRaw(`["2026-01-01T00:00:00.000Z","2","x"]`),
		encodeRaw(`["2026-01-01","0","x"]`),
		encodeRaw(`["2026-01-01T00:00:00.000Z","0",""]`),
		strings.Repeat("A", MaxCursor+1),
	} {
		if _, err := f.s.MedicineExport(ctx, f.owner, []string{"date"}, c, 500, nil); !errors.Is(err, ErrInvalidCursor) {
			t.Errorf("cursor %q: %v", c, err)
		}
	}
}

func encodeRaw(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }

// TestMedicineExportPaging: 1 201 mixed entries, many at the same instant,
// come in three pages of at most 500 without gaps or doubles, in the order
// of one large page, each with the total of all.
func TestMedicineExportPaging(t *testing.T) {
	ctx := context.Background()
	f, p, it := stock(t)
	s := f.s
	base := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 1201 {
		date := FormatTime(base.Add(time.Duration(i/3) * time.Hour))
		id := fmt.Sprintf("e-%04d", (i*7919)%1201)
		if i%3 == 0 {
			_, err = tx.ExecContext(ctx, `INSERT INTO stock_movements (id, item_id, type, quantity, date, supplier, lot_number, created_at)
				VALUES (?, ?, 'PURCHASE', 1, ?, 'S', 'L', ?)`, id, it.ID, date, date)
		} else {
			if _, err = tx.ExecContext(ctx, `INSERT INTO actions (id, hive_id, type, date, created_by_sub, created_at, updated_at)
				VALUES (?, ?, 'TREATMENT', ?, 'o', ?, ?)`, id, f.hive.ID, date, date, date); err == nil {
				_, err = tx.ExecContext(ctx, `INSERT INTO treatment_actions (action_id, product, product_id, unit) VALUES (?, 'Oxalsäure', ?, 'ml')`,
					id, p.ID)
			}
		}
		if err != nil {
			_ = tx.Rollback()
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	cols := []string{"entry_type", "date"}
	var keys []string
	var sizes []int
	cursor := ""
	for {
		page, err := s.MedicineExport(ctx, f.owner, cols, cursor, 500, nil)
		if err != nil {
			t.Fatal(err)
		}
		if page.Total != 1201 {
			t.Fatalf("total %d", page.Total)
		}
		sizes = append(sizes, len(page.Rows))
		for _, r := range page.Rows {
			keys = append(keys, r.Cursor)
		}
		if !page.More {
			break
		}
		cursor = page.Rows[len(page.Rows)-1].Cursor
		if len(cursor) > MaxCursor {
			t.Fatalf("cursor of %d characters", len(cursor))
		}
	}
	if !slices.Equal(sizes, []int{500, 500, 201}) {
		t.Fatalf("pages %v", sizes)
	}
	one, err := s.MedicineExport(ctx, f.owner, cols, "", 2000, nil)
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, r := range one.Rows {
		want = append(want, r.Cursor)
	}
	if !slices.Equal(keys, want) || len(slices.Compact(slices.Clone(keys))) != 1201 {
		t.Fatalf("paged order differs from one page: %d keys", len(keys))
	}
	// Purchases come before treatments of the same instant.
	if one.Rows[0].Cells[0] != MovementPurchase || one.Rows[1].Cells[0] != EntryTreatment {
		t.Fatalf("first rows %v %v", one.Rows[0].Cells, one.Rows[1].Cells)
	}
	// Past the last row: no rows, the total still.
	last, err := s.MedicineExport(ctx, f.owner, cols, want[len(want)-1], 500, nil)
	if err != nil || len(last.Rows) != 0 || last.More || last.Total != 1201 {
		t.Fatalf("after the last row: %+v, %v", last, err)
	}
}
