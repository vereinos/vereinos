package store

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TestHolds: erase, the deletion of an apiary, a hive or a daughter hold
// the entries of the medicine record younger than five years, once; the
// purge ends them; deleting a treatment holds nothing.
func TestHolds(t *testing.T) {
	ctx := context.Background()
	f, p, it := stock(t)
	s := f.s
	now := *f.now
	yearAgo, sixYearsAgo := now.AddDate(-1, 0, 0), now.AddDate(-6, 0, 0)
	if _, err := s.CreateStockMovement(ctx, f.owner, it.ID, StockMovement{Type: MovementPurchase, Quantity: 100, Date: yearAgo,
		Supplier: ref("Apotheke am Markt"), LotNumber: ref("L1"), Note: ref("Quittung im Ordner")}); err != nil {
		t.Fatal(err)
	}
	notes := ref("Notiz der Halterin")
	for _, date := range []time.Time{yearAgo, sixYearsAgo} {
		a := treatment(f.hive.ID, date, Treatment{Product: "x", ProductID: &p.ID, Quantity: ref(10.0), Unit: "ml", LotNumber: ref("L1")})
		a.Notes = notes
		if _, err := s.CreateAction(ctx, f.editor, a); err != nil {
			t.Fatal(err)
		}
	}
	// Deleting a treatment is a correction: nothing held.
	x, err := s.CreateAction(ctx, f.owner, treatment(f.hive.ID, now, Treatment{Product: "frei", Unit: "ml"}))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteAction(ctx, f.owner, x.ID); err != nil {
		t.Fatal(err)
	}
	if got := dump(t, s, "medicine_record_holds"); got != "" {
		t.Fatalf("held after deleting a treatment: %s", got)
	}
	for range 2 {
		if err := s.Erase(ctx, f.owner.Sub); err != nil {
			t.Fatal(err)
		}
	}
	held, err := heldRecords(ctx, s.db, f.owner.Sub, "", nil, nil)
	if err != nil || len(held) != 2 {
		t.Fatalf("held: %+v, %v", held, err)
	}
	acq, adm := held[0], held[1]
	if acq.Kind != KindAcquisition || *acq.Supplier != "Apotheke am Markt" || acq.Product != "Oxalsäure" || acq.Unit != "ml" ||
		!acq.HeldUntil.Equal(yearAgo.AddDate(HoldYears, 0, 0)) {
		t.Errorf("acquisition: %+v", acq)
	}
	if adm.Kind != KindAdministration || *adm.HiveName != "Volk" || *adm.ApiaryName != "Garten" || *adm.WithdrawalPeriodDays != 0 ||
		*adm.Quantity != 10 || *adm.LotNumber != "L1" || !adm.Date.Equal(yearAgo) {
		t.Errorf("administration: %+v", adm)
	}
	raw := dump(t, s, "medicine_record_holds")
	for _, word := range []string{"Quittung", "Notiz", "=" + f.editor.Sub + ";"} {
		if strings.Contains(raw, word) {
			t.Errorf("hold keeps %q: %s", word, raw)
		}
	}
	for _, table := range []string{"apiaries", "treatment_products", "stock_items", "stock_movements", "treatment_actions"} {
		if got := dump(t, s, table); strings.Contains(got, "owner_sub=o;") || table != "apiaries" && got != "" {
			t.Errorf("%s after erase: %s", table, got)
		}
	}
	// The purge ends them with their five years.
	*f.now = yearAgo.AddDate(HoldYears, 0, 0).Add(-time.Second)
	if n, err := s.PurgeHolds(ctx); err != nil || n != 0 {
		t.Fatalf("purge before the end: %d, %v", n, err)
	}
	*f.now = yearAgo.AddDate(HoldYears, 0, 0)
	if n, err := s.PurgeHolds(ctx); err != nil || n != 2 {
		t.Fatalf("purge: %d, %v", n, err)
	}
	if got := dump(t, s, "medicine_record_holds"); got != "" {
		t.Errorf("after the purge: %s", got)
	}
}

// TestHoldsOnDelete: deleting a hive, an apiary or undoing a split with
// force holds the treatments there, as entries of the keeper.
func TestHoldsOnDelete(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		del  func(f *shareFixture, hive Hive, split SplitResult) error
	}{
		{"hive", func(f *shareFixture, _ Hive, split SplitResult) error {
			return f.s.DeleteHive(ctx, f.owner, split.NewHiveID)
		}},
		{"apiary", func(f *shareFixture, _ Hive, _ SplitResult) error {
			_, err := f.s.DeleteApiary(ctx, f.owner, f.a.ID)
			return err
		}},
		{"undo split", func(f *shareFixture, hive Hive, split SplitResult) error {
			return f.s.UndoSplit(ctx, f.owner, hive.ID, split.SplitID, true)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, boxes := splitFixture(t)
			s := f.s
			split, err := s.SplitHive(ctx, f.owner, f.hive.ID, SplitInput{Date: *f.now, NewName: "Ableger", QueenDisposition: "MOVED_TO_NEW",
				Frames: []FramesMove{{BoxID: boxes[0].ID, Count: 2}}})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.CreateAction(ctx, f.editor, treatment(split.NewHiveID, *f.now, Treatment{Product: "Ameisensäure",
				ProductID: &BuiltinTreatmentProducts[2].ID, Quantity: ref(20.0), Unit: "ml"})); err != nil {
				t.Fatal(err)
			}
			if err := tc.del(f, f.hive, split); err != nil {
				t.Fatal(err)
			}
			held, err := heldRecords(ctx, s.db, f.owner.Sub, KindAdministration, nil, nil)
			if err != nil || len(held) != 1 || held[0].Product != "Formic Acid" || *held[0].HiveName != "Ableger" || *held[0].HiveID != split.NewHiveID {
				t.Fatalf("held: %+v, %v", held, err)
			}
			r, err := s.MedicineRecords(ctx, f.owner, f.now.AddDate(0, 0, -1), f.now.AddDate(0, 0, 1))
			if err != nil || len(r.Administrations) != 1 || !r.Administrations[0].Held || r.Administrations[0].AdministeredBy != nil {
				t.Fatalf("medicine records: %+v, %v", r, err)
			}
			if r, _ := s.MedicineRecords(ctx, f.editor, f.now.AddDate(0, 0, -1), f.now.AddDate(0, 0, 1)); len(r.Administrations) != 0 {
				t.Errorf("the helper sees: %+v", r)
			}
		})
	}
}
