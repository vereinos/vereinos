package store

import (
	"context"
	"strings"
	"testing"
	"time"
)

// berlin is the default time zone of the club in the tests.
func berlin(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(DefaultZone)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// TestHolds: erase holds the entries of the medicine record, once and
// all of them while the record lasts; the purge ends them at the start of
// the sixth year after the latest entry, midnight in the club time zone;
// deleting a treatment holds nothing.
func TestHolds(t *testing.T) {
	ctx := context.Background()
	f, p, it := stock(t)
	s := f.s
	now := *f.now
	monthAgo, sixYearsAgo := now.AddDate(0, -1, 0), now.AddDate(-6, 0, 0)
	// The latest entry is of 2026: January 1st 2032, 00:00 in Berlin.
	end := time.Date(2031, 12, 31, 23, 0, 0, 0, time.UTC)
	if _, err := s.CreateStockMovement(ctx, f.owner, it.ID, StockMovement{Type: MovementPurchase, Quantity: 100, Date: monthAgo,
		Supplier: ref("Apotheke am Markt"), LotNumber: ref("L1"), Note: ref("Quittung im Ordner")}); err != nil {
		t.Fatal(err)
	}
	notes := ref("Notiz der Halterin")
	for _, date := range []time.Time{monthAgo, sixYearsAgo} {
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
	if err != nil || len(held) != 3 {
		t.Fatalf("held: %+v, %v", held, err)
	}
	old, acq, adm := held[0], held[1], held[2]
	if old.Kind != KindAdministration || !old.Date.Equal(sixYearsAgo) {
		t.Errorf("the old treatment is held with the record: %+v", old)
	}
	if acq.Kind != KindAcquisition || *acq.Supplier != "Apotheke am Markt" || acq.Product != "Oxalsäure" || acq.Unit != "ml" {
		t.Errorf("acquisition: %+v", acq)
	}
	if adm.Kind != KindAdministration || *adm.HiveName != "Volk" || *adm.ApiaryName != "Garten" || *adm.WithdrawalPeriodDays != 0 ||
		*adm.Quantity != 10 || *adm.LotNumber != "L1" || !adm.Date.Equal(monthAgo) {
		t.Errorf("administration: %+v", adm)
	}
	for _, r := range held {
		if !r.HeldUntil.Equal(end) {
			t.Errorf("held until %v, want %v: %+v", r.HeldUntil, end, r)
		}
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
	// The purge ends them at the start of the sixth year after the latest
	// entry.
	*f.now = end.Add(-time.Second)
	if n, err := s.PurgeHolds(ctx); err != nil || n != 0 {
		t.Fatalf("purge before the end: %d, %v", n, err)
	}
	*f.now = end
	if n, err := s.PurgeHolds(ctx); err != nil || n != 3 {
		t.Fatalf("purge: %d, %v", n, err)
	}
	if got := dump(t, s, "medicine_record_holds"); got != "" {
		t.Errorf("after the purge: %s", got)
	}
}

// TestHoldEnd: the hold of a record ends on January 1st, 00:00 in the
// club time zone, six years after the calendar year (in that zone) of its
// latest entry, old entries included while it lasts; a record past its
// end is not held at all.
func TestHoldEnd(t *testing.T) {
	ctx := context.Background()
	date := func(s string) time.Time {
		t.Helper()
		d, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	erase := date("2026-10-27T09:00:00Z")
	for _, tc := range []struct {
		name      string
		treatment string
		purchase  string
		end       string // "" holds nothing
		loc       *time.Location
	}{
		{"one entry", "2026-03-01T10:00:00Z", "", "2031-12-31T23:00:00Z", nil},
		{"new year's eve, 2027 in Berlin", "2026-12-31T23:30:00Z", "", "2032-12-31T23:00:00Z", nil},
		{"new year's eve in UTC", "2026-12-31T23:30:00Z", "", "2032-01-01T00:00:00Z", time.UTC},
		{"old entry, record goes on", "2020-06-01T10:00:00Z", "2026-02-01T10:00:00Z", "2031-12-31T23:00:00Z", nil},
		{"record ended", "2020-06-01T10:00:00Z", "2020-12-31T22:59:59Z", "", nil},
		{"record ended in UTC", "2020-06-01T10:00:00Z", "2020-12-31T23:59:59Z", "", time.UTC},
		{"2021 in Berlin", "2020-06-01T10:00:00Z", "2020-12-31T23:00:00Z", "2026-12-31T23:00:00Z", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, p, it := stockIn(t, tc.loc)
			s := f.s
			*f.now = date("2020-01-01T00:00:00Z")
			if _, err := s.CreateAction(ctx, f.owner, treatment(f.hive.ID, date(tc.treatment), Treatment{Product: "x", ProductID: &p.ID, Unit: "ml"})); err != nil {
				t.Fatal(err)
			}
			if tc.purchase != "" {
				if _, err := s.CreateStockMovement(ctx, f.owner, it.ID, StockMovement{Type: MovementPurchase, Quantity: 1, Date: date(tc.purchase),
					Supplier: ref("Apotheke"), LotNumber: ref("L1")}); err != nil {
					t.Fatal(err)
				}
			}
			*f.now = erase
			if err := s.Erase(ctx, f.owner.Sub); err != nil {
				t.Fatal(err)
			}
			held, err := heldRecords(ctx, s.db, f.owner.Sub, "", nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if tc.end == "" {
				if len(held) != 0 {
					t.Fatalf("held after the end of the record: %+v", held)
				}
				return
			}
			want := 1
			if tc.purchase != "" {
				want = 2
			}
			if len(held) != want {
				t.Fatalf("held: %+v", held)
			}
			for _, r := range held {
				if !r.HeldUntil.Equal(date(tc.end)) {
					t.Errorf("held until %v, want %s", r.HeldUntil, tc.end)
				}
			}
			*f.now = date(tc.end).Add(-time.Second)
			if n, err := s.PurgeHolds(ctx); err != nil || n != 0 {
				t.Fatalf("purge a second before the end: %d, %v", n, err)
			}
			*f.now = date(tc.end)
			if n, err := s.PurgeHolds(ctx); err != nil || n != want {
				t.Fatalf("purge at the end: %d, %v", n, err)
			}
		})
	}
}

// TestHoldExtends: when the keeper goes on with the record after a hold,
// the held entries last until six years after the year of the new entry.
func TestHoldExtends(t *testing.T) {
	ctx := context.Background()
	f, p, _ := stock(t)
	s := f.s
	*f.now = time.Date(2024, 5, 1, 10, 0, 0, 0, time.UTC)
	if _, err := s.CreateAction(ctx, f.owner, treatment(f.hive.ID, *f.now, Treatment{Product: "x", ProductID: &p.ID, Unit: "ml"})); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteHive(ctx, f.owner, f.hive.ID); err != nil {
		t.Fatal(err)
	}
	end2024 := time.Date(2030, 1, 1, 0, 0, 0, 0, berlin(t))
	held, err := heldRecords(ctx, s.db, f.owner.Sub, "", nil, nil)
	if err != nil || len(held) != 1 || !held[0].HeldUntil.Equal(end2024) {
		t.Fatalf("held: %+v, %v", held, err)
	}
	other, err := s.CreateHive(ctx, f.owner, Hive{ApiaryID: f.a.ID, Name: "Neues Volk"})
	if err != nil {
		t.Fatal(err)
	}
	*f.now = time.Date(2026, 4, 1, 10, 0, 0, 0, time.UTC)
	if _, err := s.CreateAction(ctx, f.owner, treatment(other.ID, *f.now, Treatment{Product: "x", ProductID: &p.ID, Unit: "ml"})); err != nil {
		t.Fatal(err)
	}
	*f.now = end2024
	if n, err := s.PurgeHolds(ctx); err != nil || n != 0 {
		t.Fatalf("purge while the record goes on: %d, %v", n, err)
	}
	end2026 := time.Date(2032, 1, 1, 0, 0, 0, 0, berlin(t))
	if held, err = heldRecords(ctx, s.db, f.owner.Sub, "", nil, nil); err != nil || len(held) != 1 || !held[0].HeldUntil.Equal(end2026) {
		t.Fatalf("held after the new entry: %+v, %v", held, err)
	}
	// The new entry is held with the rest when the keeper goes.
	if err := s.Erase(ctx, f.owner.Sub); err != nil {
		t.Fatal(err)
	}
	if held, _ = heldRecords(ctx, s.db, f.owner.Sub, "", nil, nil); len(held) != 2 {
		t.Fatalf("held after erase: %+v", held)
	}
	*f.now = end2026
	if n, err := s.PurgeHolds(ctx); err != nil || n != 2 {
		t.Fatalf("purge at the end: %d, %v", n, err)
	}
}

// TestHoldMovesOldEnd: a held entry with the end of the time before the
// club time zone (UTC midnight) gets the new end at the next purge,
// without a migration.
func TestHoldMovesOldEnd(t *testing.T) {
	ctx := context.Background()
	f, p, _ := stock(t)
	s := f.s
	if _, err := s.CreateAction(ctx, f.owner, treatment(f.hive.ID, *f.now, Treatment{Product: "x", ProductID: &p.ID, Unit: "ml"})); err != nil {
		t.Fatal(err)
	}
	if err := s.Erase(ctx, f.owner.Sub); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE medicine_record_holds SET held_until = ?`,
		FormatTime(time.Date(2032, 1, 1, 0, 0, 0, 0, time.UTC))); err != nil {
		t.Fatal(err)
	}
	if n, err := s.PurgeHolds(ctx); err != nil || n != 0 {
		t.Fatalf("purge before the end: %d, %v", n, err)
	}
	want := time.Date(2031, 12, 31, 23, 0, 0, 0, time.UTC)
	held, err := heldRecords(ctx, s.db, f.owner.Sub, "", nil, nil)
	if err != nil || len(held) != 1 || !held[0].HeldUntil.Equal(want) {
		t.Fatalf("held: %+v, %v", held, err)
	}
	if got := dump(t, s, "medicine_record_holds"); !strings.Contains(got, "held_until=2031-12-31T23:00:00") {
		t.Errorf("stored end is not the UTC instant: %s", got)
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
