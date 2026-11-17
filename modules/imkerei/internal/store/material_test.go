package store

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"
)

// materialFixture is the share fixture with an own feed type of the
// owner, an archived one, and one of the editor.
type materialFixture struct {
	*shareFixture
	mine, archived, his UserFeedType
}

func newMaterialFixture(t *testing.T) *materialFixture {
	t.Helper()
	ctx := context.Background()
	f := &materialFixture{shareFixture: newShareFixture(t)}
	var err error
	if f.mine, err = f.s.CreateFeedType(ctx, f.owner, UserFeedType{Label: "Mein Sirup", Form: "SYRUP", Density: ref(1.25), SugarContent: 60}); err != nil {
		t.Fatal(err)
	}
	if f.archived, err = f.s.CreateFeedType(ctx, f.owner, UserFeedType{Label: "Alt", Form: "SYRUP", SugarContent: 50}); err != nil {
		t.Fatal(err)
	}
	if f.archived, err = f.s.UpdateFeedType(ctx, f.owner, f.archived.ID, func(t *UserFeedType) error { t.Archived = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if f.his, err = f.s.CreateFeedType(ctx, f.editor, UserFeedType{Label: "Seiner", Form: "SYRUP", SugarContent: 50}); err != nil {
		t.Fatal(err)
	}
	return f
}

// material is a new item of category with unit g and feedType.
func material(name, category string, feedType *string) NewStockItem {
	return NewStockItem{StockItem: StockItem{Name: name, Category: category, Unit: "g", FeedTypeID: feedType}}
}

// TestCreateMaterialItems: every category of working material, a feed
// type only for FEED, only a usable one and only once per person.
func TestCreateMaterialItems(t *testing.T) {
	ctx := context.Background()
	f := newMaterialFixture(t)
	s := f.s
	if _, err := s.CreateStockItem(ctx, f.owner, material("Sirup", "FEED", ref("SYRUP_3_2"))); err != nil {
		t.Fatal(err)
	}
	var stockErr *StockError
	for _, tc := range []struct {
		name string
		in   NewStockItem
		err  error
		// stockErr: a *StockError, the rule of a category.
		stockErr bool
	}{
		{name: "feed with a built-in feed type", in: material("Apiinvert", "FEED", ref("APIINVERT"))},
		{name: "feed with an own feed type", in: material("Meiner", "FEED", &f.mine.ID)},
		{name: "feed without feed type", in: material("Futterteig", "FEED", nil)},
		{name: "supplies", in: material("Rähmchen", "SUPPLIES", nil)},
		{name: "packaging", in: material("Gläser", "PACKAGING", nil)},
		{name: "other", in: material("Sonstiges", "OTHER", nil)},
		{name: "honey", in: material("Honig", CategoryHoney, nil), stockErr: true},
		{name: "unknown category", in: material("Werkzeug", "EQUIPMENT", nil), stockErr: true},
		{name: "feed type of supplies", in: material("Deckel", "SUPPLIES", ref("SYRUP_1_1")), stockErr: true},
		{name: "product of supplies", in: NewStockItem{StockItem: StockItem{Name: "Etiketten", Category: "PACKAGING", Unit: "pcs",
			TreatmentProductID: &BuiltinTreatmentProducts[0].ID}}, stockErr: true},
		{name: "catalog of feed", in: NewStockItem{StockItem: StockItem{Name: "Katalog", Category: "FEED", Unit: "ml",
			CatalogID: ref("oxybee")}}, stockErr: true},
		{name: "withdrawal of other", in: NewStockItem{StockItem: StockItem{Name: "Wartezeit", Category: "OTHER", Unit: "ml",
			WithdrawalPeriodDays: ref(3)}, WithdrawalSet: true}, stockErr: true},
		{name: "unknown feed type", in: material("Unbekannt", "FEED", ref("NOPE")), err: ErrUnknownFeedType},
		{name: "unknown own feed type", in: material("Unbekannt", "FEED", ref(NewUUID())), err: ErrUnknownFeedType},
		{name: "feed type of the editor", in: material("Fremd", "FEED", &f.his.ID), err: ErrUnknownFeedType},
		{name: "archived feed type", in: material("Archiv", "FEED", &f.archived.ID), err: ErrUnknownFeedType},
		{name: "feed type taken", in: material("Zweiter Sirup", "FEED", ref("SYRUP_3_2")), err: ErrStockItemTaken},
	} {
		t.Run(tc.name, func(t *testing.T) {
			it, err := s.CreateStockItem(ctx, f.owner, tc.in)
			switch {
			case tc.stockErr:
				if !errors.As(err, &stockErr) {
					t.Fatalf("want a *StockError: %+v, %v", it, err)
				}
			case !errors.Is(err, tc.err):
				t.Fatalf("got %+v, %v, want %v", it, err, tc.err)
			case err == nil && (it.Category != tc.in.Category || !equalPtr(it.FeedTypeID, tc.in.FeedTypeID)):
				t.Errorf("created %+v", it)
			}
		})
	}
	// The editor may count the same feed type in its own stock.
	if _, err := s.CreateStockItem(ctx, f.editor, material("Sirup", "FEED", ref("SYRUP_3_2"))); err != nil {
		t.Errorf("same feed type of someone else: %v", err)
	}
	list, err := s.StockItems(ctx, f.owner, false, "FEED")
	if err != nil || len(list) != 4 {
		t.Errorf("filtered by FEED: %+v, %v", list, err)
	}
}

// TestUpdateMaterialItems: the category changes among working material
// only; leaving FEED, archiving and deleting the feed type unlink it; a
// restore takes a feed type that is free.
func TestUpdateMaterialItems(t *testing.T) {
	ctx := context.Background()
	f, _, medicine := stock(t)
	s := f.s
	syrup, err := s.CreateStockItem(ctx, f.owner, material("Sirup", "FEED", ref("SYRUP_3_2")))
	if err != nil {
		t.Fatal(err)
	}
	frames, err := s.CreateStockItem(ctx, f.owner, material("Rähmchen", "SUPPLIES", nil))
	if err != nil {
		t.Fatal(err)
	}
	var stockErr *StockError
	for _, tc := range []struct {
		name string
		id   string
		c    StockItemChange
	}{
		{"medicine to supplies", medicine.ID, StockItemChange{Category: ref("SUPPLIES")}},
		{"supplies to medicine", frames.ID, StockItemChange{Category: ref(CategoryTreatment)}},
		{"supplies to honey", frames.ID, StockItemChange{Category: ref(CategoryHoney)}},
		{"feed type of supplies", frames.ID, StockItemChange{FeedTypeID: ref("SYRUP_1_1"), FeedTypeSet: true}},
		{"product of feed", syrup.ID, StockItemChange{TreatmentProductID: &BuiltinTreatmentProducts[0].ID, TreatmentProductSet: true}},
	} {
		if it, err := s.UpdateStockItem(ctx, f.owner, tc.id, tc.c); !errors.As(err, &stockErr) {
			t.Errorf("%s: %+v, %v", tc.name, it, err)
		}
	}
	// Supplies become feed of a feed type, the feed leaves FEED.
	got, err := s.UpdateStockItem(ctx, f.owner, frames.ID, StockItemChange{Category: ref("FEED"), FeedTypeID: ref("SYRUP_1_1"), FeedTypeSet: true})
	if err != nil || got.Category != "FEED" || got.FeedTypeID == nil || *got.FeedTypeID != "SYRUP_1_1" {
		t.Fatalf("supplies to feed: %+v, %v", got, err)
	}
	if got, err = s.UpdateStockItem(ctx, f.owner, syrup.ID, StockItemChange{Category: ref("PACKAGING")}); err != nil || got.FeedTypeID != nil {
		t.Fatalf("feed to packaging: %+v, %v", got, err)
	}
	if _, err = s.UpdateStockItem(ctx, f.owner, frames.ID, StockItemChange{FeedTypeID: ref("SYRUP_2_1"), FeedTypeSet: true}); err != nil {
		t.Fatal(err)
	}
	// Archived, the feed type is free; a restore with a taken one fails.
	if got, err = s.UpdateStockItem(ctx, f.owner, frames.ID, StockItemChange{Archived: ref(true)}); err != nil || got.FeedTypeID != nil {
		t.Fatalf("archived: %+v, %v", got, err)
	}
	other, err := s.CreateStockItem(ctx, f.owner, material("Neuer Sirup", "FEED", ref("SYRUP_2_1")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.UpdateStockItem(ctx, f.owner, frames.ID, StockItemChange{Archived: ref(false), FeedTypeID: ref("SYRUP_2_1"),
		FeedTypeSet: true}); !errors.Is(err, ErrStockItemTaken) {
		t.Fatalf("restore with a taken feed type: %v", err)
	}
	if back, _ := ownItem(ctx, s.db, f.owner, frames.ID); !back.Archived || back.FeedTypeID != nil {
		t.Errorf("after a failed restore: %+v", back)
	}
	if got, err = s.UpdateStockItem(ctx, f.owner, frames.ID, StockItemChange{Archived: ref(false), FeedTypeID: ref("SYRUP_1_1"),
		FeedTypeSet: true}); err != nil || got.Archived || got.FeedTypeID == nil || *got.FeedTypeID != "SYRUP_1_1" {
		t.Fatalf("restore with a free feed type: %+v, %v", got, err)
	}
	if _, err = s.UpdateStockItem(ctx, f.owner, other.ID, StockItemChange{FeedTypeID: ref("SYRUP_1_1"), FeedTypeSet: true}); !errors.Is(err, ErrStockItemTaken) {
		t.Errorf("a feed type of another item: %v", err)
	}
}

// TestManualConsumption: working material is consumed by hand, stored
// negative; a medicine only by treatments.
func TestManualConsumption(t *testing.T) {
	ctx := context.Background()
	f, _, medicine := stock(t)
	s := f.s
	jars, err := s.CreateStockItem(ctx, f.owner, NewStockItem{StockItem: StockItem{Name: "Gläser", Category: "PACKAGING", Unit: "pcs"}})
	if err != nil {
		t.Fatal(err)
	}
	// Working material is bought without supplier and lot.
	if _, err := s.CreateStockMovement(ctx, f.owner, jars.ID, StockMovement{Type: MovementPurchase, Quantity: 120, Date: *f.now}); err != nil {
		t.Fatal(err)
	}
	m, err := s.CreateStockMovement(ctx, f.owner, jars.ID, StockMovement{Type: MovementConsumption, Quantity: 50, Date: *f.now})
	if err != nil || m.Quantity != -50 || m.ActionID != nil || m.Type != MovementConsumption {
		t.Fatalf("consumption: %+v, %v", m, err)
	}
	if it, _ := ownItem(ctx, s.db, f.owner, jars.ID); it.Quantity != 70 {
		t.Errorf("stock after consumption: %v", it.Quantity)
	}
	var stockErr *StockError
	for _, tc := range []struct {
		name string
		id   string
		m    StockMovement
	}{
		{"consumption of a medicine", medicine.ID, StockMovement{Type: MovementConsumption, Quantity: 5}},
		{"purchase of a medicine without lot", medicine.ID, StockMovement{Type: MovementPurchase, Quantity: 5, Supplier: ref("Apotheke")}},
		{"consumption of 0", jars.ID, StockMovement{Type: MovementConsumption, Quantity: 0}},
		{"negative consumption", jars.ID, StockMovement{Type: MovementConsumption, Quantity: -5}},
		{"adjustment of 0", jars.ID, StockMovement{Type: MovementAdjustment, Quantity: 0}},
		{"sale", jars.ID, StockMovement{Type: "SALE", Quantity: 1}},
	} {
		tc.m.Date = *f.now
		if got, err := s.CreateStockMovement(ctx, f.owner, tc.id, tc.m); !errors.As(err, &stockErr) {
			t.Errorf("%s: %+v, %v", tc.name, got, err)
		}
	}
	if it, _ := ownItem(ctx, s.db, f.owner, jars.ID); it.Quantity != 70 {
		t.Errorf("stock after refused movements: %v", it.Quantity)
	}
}

// TestFeedConsumption: a feeding of a feed type books its amount on the
// FEED item of the keeper in the unit of the item, also when a helper
// feeds; changes rebook, the deletion takes it back.
func TestFeedConsumption(t *testing.T) {
	ctx := context.Background()
	syrup := func(liters float64) Feeding {
		return Feeding{FeedType: "Syrup 3:2", FeedTypeID: ref("SYRUP_3_2"), Amount: liters, Unit: "l"}
	}
	for _, tc := range []struct {
		unit string
		want float64
		// none: no booking at all.
		none bool
	}{{unit: "g", want: -2620}, {unit: "ml", want: -2000}, {unit: "pcs", none: true}} {
		t.Run(tc.unit, func(t *testing.T) {
			f := newShareFixture(t)
			s := f.s
			it, err := s.CreateStockItem(ctx, f.owner, NewStockItem{StockItem: StockItem{Name: "Sirup", Category: "FEED", Unit: tc.unit,
				FeedTypeID: ref("SYRUP_3_2")}})
			if err != nil {
				t.Fatal(err)
			}
			// The helper's own item of the feed type stays untouched.
			his, err := s.CreateStockItem(ctx, f.editor, NewStockItem{StockItem: StockItem{Name: "Sirup", Category: "FEED", Unit: tc.unit,
				FeedTypeID: ref("SYRUP_3_2")}})
			if err != nil {
				t.Fatal(err)
			}
			a, err := s.CreateAction(ctx, f.editor, feeding(f.hive.ID, *f.now, syrup(2)))
			if err != nil {
				t.Fatal(err)
			}
			moves, err := s.StockMovements(ctx, f.owner, it.ID)
			if tc.none {
				if err != nil || len(moves) != 0 {
					t.Fatalf("booked on pcs: %+v, %v", moves, err)
				}
				return
			}
			if err != nil || len(moves) != 1 || math.Abs(moves[0].Quantity-tc.want) > 1e-6 || *moves[0].ActionID != a.ID ||
				moves[0].LotNumber != nil || *moves[0].HiveID != f.hive.ID {
				t.Fatalf("movements: %+v, %v", moves, err)
			}
			if mine, _ := s.StockMovements(ctx, f.editor, his.ID); len(mine) != 0 {
				t.Errorf("booked on the helper's item: %+v", mine)
			}
			later := f.now.Add(-48 * time.Hour)
			if _, err := s.UpdateAction(ctx, f.owner, a.ID, func(a *Action) error {
				a.Feeding = ref(syrup(1))
				a.Date = later
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if moves, _ = s.StockMovements(ctx, f.owner, it.ID); len(moves) != 1 || math.Abs(moves[0].Quantity-tc.want/2) > 1e-6 ||
				!moves[0].Date.Equal(later) {
				t.Fatalf("after the change: %+v", moves)
			}
			if _, err := s.UpdateAction(ctx, f.owner, a.ID, func(a *Action) error {
				a.Feeding = &Feeding{FeedType: "Syrup 1:1", FeedTypeID: ref("SYRUP_1_1"), Amount: 1, Unit: "l"}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if moves, _ = s.StockMovements(ctx, f.owner, it.ID); len(moves) != 0 {
				t.Fatalf("after another feed type: %+v", moves)
			}
			if _, err := s.UpdateAction(ctx, f.owner, a.ID, func(a *Action) error { a.Feeding = ref(syrup(2)); return nil }); err != nil {
				t.Fatal(err)
			}
			if err := s.DeleteAction(ctx, f.owner, a.ID); err != nil {
				t.Fatal(err)
			}
			if moves, _ = s.StockMovements(ctx, f.owner, it.ID); len(moves) != 0 {
				t.Fatalf("after the deletion: %+v", moves)
			}
		})
	}
}

// TestFeedConsumptionAtInspections: feedings at an inspection book, follow
// its date and go with it.
func TestFeedConsumptionAtInspections(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	it, err := s.CreateStockItem(ctx, f.owner, material("Sirup", "FEED", ref("SYRUP_3_2")))
	if err != nil {
		t.Fatal(err)
	}
	fd := feeding("", time.Time{}, Feeding{FeedType: "Syrup 3:2", FeedTypeID: ref("SYRUP_3_2"), Amount: 1, Unit: "kg"})
	in, err := s.CreateInspection(ctx, f.owner, Inspection{HiveID: f.hive.ID, Date: *f.now, Actions: []Action{fd}})
	if err != nil {
		t.Fatal(err)
	}
	earlier := f.now.Add(-24 * time.Hour)
	if _, err := s.UpdateInspection(ctx, f.owner, in.ID, func(in *Inspection) error { in.Date = earlier; return nil }); err != nil {
		t.Fatal(err)
	}
	moves, err := s.StockMovements(ctx, f.owner, it.ID)
	if err != nil || len(moves) != 1 || moves[0].Quantity != -1000 || !moves[0].Date.Equal(earlier) {
		t.Fatalf("after moving the inspection: %+v, %v", moves, err)
	}
	if _, err := s.UpdateInspection(ctx, f.owner, in.ID, func(in *Inspection) error {
		in.Actions = []Action{feeding("", time.Time{}, Feeding{FeedType: "Syrup 3:2", FeedTypeID: ref("SYRUP_3_2"), Amount: 3, Unit: "kg"})}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if moves, _ = s.StockMovements(ctx, f.owner, it.ID); len(moves) != 1 || moves[0].Quantity != -3000 {
		t.Fatalf("after replacing the feeding: %+v", moves)
	}
	if err := s.DeleteInspection(ctx, f.owner, in.ID, DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	if moves, _ = s.StockMovements(ctx, f.owner, it.ID); len(moves) != 0 {
		t.Fatalf("after deleting the inspection: %+v", moves)
	}
}

// TestDeleteFeedTypeUnlinksItem: the item of a deleted feed type stays
// with its movements and without the link.
func TestDeleteFeedTypeUnlinksItem(t *testing.T) {
	ctx := context.Background()
	f := newMaterialFixture(t)
	s := f.s
	it, err := s.CreateStockItem(ctx, f.owner, material("Meiner", "FEED", &f.mine.ID))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAction(ctx, f.owner, feeding(f.hive.ID, *f.now, Feeding{FeedType: "x", FeedTypeID: &f.mine.ID, Amount: 2, Unit: "kg"})); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteFeedType(ctx, f.owner, f.mine.ID); err != nil {
		t.Fatal(err)
	}
	got, err := ownItem(ctx, s.db, f.owner, it.ID)
	if err != nil || got.FeedTypeID != nil || got.Quantity != -2000 {
		t.Fatalf("item after deleting its feed type: %+v, %v", got, err)
	}
	if n := foreignKeyProblems(t, s); n != 0 {
		t.Errorf("%d foreign key problems", n)
	}
}

func foreignKeyProblems(t *testing.T, s *Store) int {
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

// TestMaterialOutsideMedicineRecord: working material is neither in the
// medicine record nor held after /vos/erase; the erase takes every
// category.
func TestMaterialOutsideMedicineRecord(t *testing.T) {
	ctx := context.Background()
	f, _, medicine := stock(t)
	s := f.s
	day := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	if _, err := s.CreateStockMovement(ctx, f.owner, medicine.ID, StockMovement{Type: MovementPurchase, Quantity: 10, Date: day,
		Supplier: ref("Apotheke"), LotNumber: ref("L1")}); err != nil {
		t.Fatal(err)
	}
	for _, in := range []NewStockItem{material("Sirup", "FEED", ref("SYRUP_3_2")), material("Rähmchen", "SUPPLIES", nil)} {
		it, err := s.CreateStockItem(ctx, f.owner, in)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range []StockMovement{
			{Type: MovementPurchase, Quantity: 100, Date: day, Supplier: ref("Händler"), LotNumber: ref("M1")},
			{Type: MovementAdjustment, Quantity: -1, Date: day},
			{Type: MovementConsumption, Quantity: 1, Date: day},
		} {
			if _, err := s.CreateStockMovement(ctx, f.owner, it.ID, m); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := s.CreateAction(ctx, f.owner, feeding(f.hive.ID, day, Feeding{FeedType: "Syrup 3:2", FeedTypeID: ref("SYRUP_3_2"), Amount: 1, Unit: "kg"})); err != nil {
		t.Fatal(err)
	}
	rec, err := s.MedicineRecords(ctx, f.owner, day.Add(-time.Hour), day.Add(time.Hour))
	if err != nil || len(rec.Acquisitions) != 1 || rec.Acquisitions[0].ItemName != "Oxalsäure" || len(rec.Administrations) != 0 {
		t.Fatalf("medicine record: %+v, %v", rec, err)
	}
	if err := s.Erase(ctx, f.owner.Sub); err != nil {
		t.Fatal(err)
	}
	if got := dump(t, s, "stock_items"); got != "" {
		t.Errorf("items after the erase: %s", got)
	}
	var held int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM medicine_record_holds WHERE kind = 'ACQUISITION'`).Scan(&held); err != nil || held != 1 {
		t.Errorf("held acquisitions: %d, %v", held, err)
	}
}
