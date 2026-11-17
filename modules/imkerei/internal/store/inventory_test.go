package store

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"
)

func TestToStockQuantity(t *testing.T) {
	for _, tc := range []struct {
		name     string
		amount   *float64
		unit     string
		itemUnit string
		density  *float64
		want     float64
		ok       bool
	}{
		{"ml in ml", ref(10.0), "ml", "ml", nil, 10, true},
		{"L in ml", ref(0.5), "L", "ml", nil, 500, true},
		{"l in ml", ref(2.0), "l", "ml", nil, 2000, true},
		{"g in g", ref(2.5), "g", "g", nil, 2.5, true},
		{"pcs in pcs", ref(2.0), "pcs", "pcs", nil, 2, true},
		{"ml in g with density", ref(10.0), "ml", "g", ref(1.22), 12.2, true},
		{"g in ml with density", ref(12.2), "g", "ml", ref(1.22), 10, true},
		{"ml in g without density", ref(10.0), "ml", "g", nil, 0, false},
		{"pcs in g", ref(1.0), "pcs", "g", ref(1.0), 0, false},
		{"unknown unit", ref(1.0), "cup", "ml", nil, 0, false},
		{"no quantity", nil, "ml", "ml", nil, 0, false},
		{"zero", ref(0.0), "ml", "ml", nil, 0, false},
	} {
		got, ok := toStockQuantity(tc.amount, tc.unit, tc.itemUnit, tc.density)
		if ok != tc.ok || math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("%s: %v, %v", tc.name, got, ok)
		}
	}
}

// stock is the share fixture with an item of the owner that counts the
// product of the owner, and that product.
func stock(t *testing.T) (*shareFixture, TreatmentProduct, StockItem) {
	t.Helper()
	return stockIn(t, nil)
}

// stockIn is stock with the club time zone loc (nil: DefaultZone).
func stockIn(t *testing.T, loc *time.Location) (*shareFixture, TreatmentProduct, StockItem) {
	t.Helper()
	ctx := context.Background()
	f := newShareFixtureIn(t, loc)
	p, err := f.s.CreateTreatmentProduct(ctx, f.owner, TreatmentProduct{Name: "Oxalsäure", PhysicalForm: "LIQUID", WithdrawalPeriodDays: ref(0)})
	if err != nil {
		t.Fatal(err)
	}
	it, err := f.s.CreateStockItem(ctx, f.owner, NewStockItem{StockItem: StockItem{Name: "Oxalsäure", Category: CategoryTreatment, Unit: "ml",
		TreatmentProductID: &p.ID}})
	if err != nil {
		t.Fatal(err)
	}
	return f, p, it
}

// TestStockItems: items belong to one person, a catalog medicine brings
// its own product, archiving unlinks it, and an item with movements stays.
func TestStockItems(t *testing.T) {
	ctx := context.Background()
	f, p, it := stock(t)
	s := f.s
	if _, err := s.CreateStockItem(ctx, f.owner, NewStockItem{StockItem: StockItem{Name: "Oxalsäure", Category: CategoryTreatment, Unit: "g"}}); !errors.Is(err, ErrStockItemTaken) {
		t.Errorf("second item of a name: %v", err)
	}
	if _, err := s.CreateStockItem(ctx, f.owner, NewStockItem{StockItem: StockItem{Name: "Anderes", Category: CategoryTreatment, Unit: "g",
		TreatmentProductID: &p.ID}}); !errors.Is(err, ErrStockItemTaken) {
		t.Errorf("second item of a product: %v", err)
	}
	other, err := s.CreateTreatmentProduct(ctx, f.editor, TreatmentProduct{Name: "Fremd", PhysicalForm: "LIQUID"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateStockItem(ctx, f.owner, NewStockItem{StockItem: StockItem{Name: "Fremd", Category: CategoryTreatment, Unit: "ml",
		TreatmentProductID: &other.ID}}); !errors.Is(err, ErrUnknownProduct) {
		t.Errorf("product of someone else: %v", err)
	}
	if _, err := s.CreateStockItem(ctx, f.owner, NewStockItem{StockItem: StockItem{Name: "Katalog", Category: CategoryTreatment, Unit: "ml",
		CatalogID: ref("nichts")}}); !errors.Is(err, ErrUnknownMedicine) {
		t.Errorf("unknown medicine: %v", err)
	}
	// From the catalog: the unit of the medicine and an own product of
	// its name, once.
	var products []string
	for i, days := range []*int{ref(0), ref(3)} {
		c, err := s.CreateStockItem(ctx, f.owner, NewStockItem{StockItem: StockItem{Name: "Oxybee", Category: CategoryTreatment, Unit: "g",
			CatalogID: ref("oxybee"), WithdrawalPeriodDays: days}, WithdrawalSet: true})
		if err != nil || c.Unit != "ml" || c.TreatmentProductID == nil || *c.WithdrawalPeriodDays != *days {
			t.Fatalf("catalog item %d: %+v, %v", i, c, err)
		}
		products = append(products, *c.TreatmentProductID)
		if err := s.DeleteStockItem(ctx, f.owner, c.ID); err != nil {
			t.Fatal(err)
		}
	}
	if products[0] != products[1] {
		t.Errorf("the catalog medicine made two products: %v", products)
	}
	for _, tc := range []struct {
		name  string
		actor Actor
		err   error
	}{{"editor", f.editor, ErrNotFound}, {"stranger", f.stranger, ErrNotFound}} {
		if _, err := s.UpdateStockItem(ctx, tc.actor, it.ID, StockItemChange{Name: ref("x")}); !errors.Is(err, tc.err) {
			t.Errorf("%s updates: %v", tc.name, err)
		}
		if err := s.DeleteStockItem(ctx, tc.actor, it.ID); !errors.Is(err, tc.err) {
			t.Errorf("%s deletes: %v", tc.name, err)
		}
		if _, err := s.StockMovements(ctx, tc.actor, it.ID); !errors.Is(err, tc.err) {
			t.Errorf("%s lists movements: %v", tc.name, err)
		}
		if _, err := s.CreateStockMovement(ctx, tc.actor, it.ID, StockMovement{Type: MovementAdjustment, Quantity: 1, Date: *f.now}); !errors.Is(err, tc.err) {
			t.Errorf("%s books: %v", tc.name, err)
		}
		if list, err := s.StockItems(ctx, tc.actor, true, ""); err != nil || len(list) != 0 {
			t.Errorf("%s lists: %+v, %v", tc.name, list, err)
		}
	}
	if _, err := s.UpdateStockItem(ctx, f.owner, it.ID, StockItemChange{WithdrawalPeriodDays: ref(3), WithdrawalSet: true}); !errors.Is(err, ErrNotCatalog) {
		t.Errorf("withdrawal period without catalog: %v", err)
	}
	if _, err := s.CreateStockMovement(ctx, f.owner, it.ID, StockMovement{Type: MovementPurchase, Quantity: 100, Date: *f.now,
		Supplier: ref("Apotheke"), LotNumber: ref("L1")}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteStockItem(ctx, f.owner, it.ID); !errors.Is(err, ErrStockItemUsed) {
		t.Errorf("delete with movements: %v", err)
	}
	it, err = s.UpdateStockItem(ctx, f.owner, it.ID, StockItemChange{Archived: ref(true)})
	if err != nil || !it.Archived || it.TreatmentProductID != nil || it.Quantity != 100 {
		t.Fatalf("archived: %+v, %v", it, err)
	}
	if _, err := s.CreateStockMovement(ctx, f.owner, it.ID, StockMovement{Type: MovementAdjustment, Quantity: 1, Date: *f.now}); !errors.Is(err, ErrStockItemArchived) {
		t.Errorf("booking on an archived item: %v", err)
	}
	if list, _ := s.StockItems(ctx, f.owner, false, ""); len(list) != 0 {
		t.Errorf("archived item listed: %+v", list)
	}
	if list, _ := s.StockItems(ctx, f.owner, true, ""); len(list) != 1 {
		t.Errorf("archived item not listed with includeArchived: %+v", list)
	}
}

// TestRestoreStockItem: a restored catalog item counts the product of its
// medicine again, its withdrawal period unchanged, unless another item
// holds it; other items come back as asked.
func TestRestoreStockItem(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name    string
		catalog bool
		// taken makes a new item that counts the product while archived.
		taken   bool
		actor   func(f *shareFixture) Actor
		product bool
		err     error
	}{
		{name: "catalog item", catalog: true, product: true},
		{name: "catalog item whose product is taken", catalog: true, taken: true, err: ErrStockItemTaken},
		{name: "catalog item of someone else", catalog: true, actor: func(f *shareFixture) Actor { return f.editor }, err: ErrNotFound},
		{name: "item without catalog", product: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, p, it := stock(t)
			s := f.s
			if tc.catalog {
				var err error
				it, err = s.CreateStockItem(ctx, f.owner, NewStockItem{StockItem: StockItem{Name: "Oxybee", Category: CategoryTreatment,
					CatalogID: ref("oxybee"), WithdrawalPeriodDays: ref(7)}, WithdrawalSet: true})
				if err != nil {
					t.Fatal(err)
				}
				p.ID = *it.TreatmentProductID
			}
			if _, err := s.UpdateStockItem(ctx, f.owner, it.ID, StockItemChange{Archived: ref(true)}); err != nil {
				t.Fatal(err)
			}
			if tc.taken {
				if _, err := s.CreateStockItem(ctx, f.owner, NewStockItem{StockItem: StockItem{Name: "Neu", Category: CategoryTreatment, Unit: "ml",
					TreatmentProductID: &p.ID}}); err != nil {
					t.Fatal(err)
				}
			}
			actor := f.owner
			if tc.actor != nil {
				actor = tc.actor(f)
			}
			got, err := s.UpdateStockItem(ctx, actor, it.ID, StockItemChange{Archived: ref(false)})
			if !errors.Is(err, tc.err) {
				t.Fatalf("restore: %+v, %v", got, err)
			}
			if tc.err != nil {
				if back, _ := ownItem(ctx, s.db, f.owner, it.ID); !back.Archived || back.TreatmentProductID != nil {
					t.Errorf("item after a failed restore: %+v", back)
				}
				return
			}
			if got.Archived || (got.TreatmentProductID != nil) != tc.product {
				t.Fatalf("restored: %+v", got)
			}
			if !tc.product {
				return
			}
			if *got.TreatmentProductID != p.ID || got.WithdrawalPeriodDays == nil || *got.WithdrawalPeriodDays != 7 {
				t.Errorf("product of the restored item: %+v", got)
			}
			if _, err := s.CreateAction(ctx, f.owner, treatment(f.hive.ID, *f.now, Treatment{Product: "Oxybee", ProductID: &p.ID,
				Quantity: ref(5.0), Unit: "ml"})); err != nil {
				t.Fatal(err)
			}
			if moves, err := s.StockMovements(ctx, f.owner, it.ID); err != nil || len(moves) != 1 || moves[0].Type != MovementConsumption {
				t.Errorf("consumption after the restore: %+v, %v", moves, err)
			}
		})
	}
}

// TestConsumption: a treatment with a product books on the item of the
// keeper; a change rebooks, the deletion takes it back; lots sum up.
func TestConsumption(t *testing.T) {
	ctx := context.Background()
	f, p, it := stock(t)
	s := f.s
	day := func(d int) time.Time { return time.Date(2026, 10, d, 10, 0, 0, 0, time.UTC) }
	for _, m := range []StockMovement{
		{Type: MovementPurchase, Quantity: 100, Date: day(1), Supplier: ref("Apotheke"), LotNumber: ref("L-SPÄT"), ExpiryDate: ref(day(30))},
		{Type: MovementPurchase, Quantity: 50, Date: day(2), Supplier: ref("Apotheke"), LotNumber: ref("L-FRÜH"), ExpiryDate: ref(day(20))},
		{Type: MovementPurchase, Quantity: 5, Date: day(3), Supplier: ref("Apotheke"), LotNumber: ref("L-LEER")},
	} {
		if _, err := s.CreateStockMovement(ctx, f.owner, it.ID, m); err != nil {
			t.Fatal(err)
		}
	}
	a, err := s.CreateAction(ctx, f.editor, treatment(f.hive.ID, day(10), Treatment{Product: "x", ProductID: &p.ID, Quantity: ref(10.0),
		Unit: "ml", LotNumber: ref("L-LEER")}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAction(ctx, f.owner, treatment(f.hive.ID, day(11), Treatment{Product: "frei", Quantity: ref(3.0), Unit: "ml"})); err != nil {
		t.Fatal(err)
	}
	moves, err := s.StockMovements(ctx, f.owner, it.ID)
	if err != nil || len(moves) != 4 || moves[0].Type != MovementConsumption || moves[0].Quantity != -10 || *moves[0].LotNumber != "L-LEER" ||
		*moves[0].ActionID != a.ID || *moves[0].HiveID != f.hive.ID || !moves[0].Date.Equal(day(10)) {
		t.Fatalf("movements: %+v, %v", moves, err)
	}
	lots, err := s.StockLots(ctx, f.owner, it.ID)
	if err != nil || len(lots) != 2 || lots[0].LotNumber != "L-FRÜH" || lots[1].LotNumber != "L-SPÄT" {
		t.Fatalf("lots: %+v, %v", lots, err)
	}
	if _, err := s.UpdateAction(ctx, f.owner, a.ID, func(a *Action) error { a.Treatment.Quantity = ref(0.012); a.Treatment.Unit = "L"; return nil }); err != nil {
		t.Fatal(err)
	}
	if n := dump(t, s, "stock_movements"); n == "" {
		t.Fatal("no movements")
	}
	it2, err := ownItem(ctx, s.db, f.owner, it.ID)
	if err != nil || math.Abs(it2.Quantity-143) > 1e-9 || !it2.LastMovementAt.Equal(day(10)) {
		t.Fatalf("item after the change: %+v, %v", it2, err)
	}
	if err := s.DeleteAction(ctx, f.owner, a.ID); err != nil {
		t.Fatal(err)
	}
	if moves, _ := s.StockMovements(ctx, f.owner, it.ID); len(moves) != 3 {
		t.Errorf("movements after deleting the treatment: %+v", moves)
	}
	// A treatment without an item, or in a unit the item cannot take,
	// books nothing.
	if _, err := s.CreateAction(ctx, f.owner, treatment(f.hive.ID, day(12), Treatment{Product: "x", ProductID: &BuiltinTreatmentProducts[0].ID,
		Quantity: ref(5.0), Unit: "ml"})); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAction(ctx, f.owner, treatment(f.hive.ID, day(12), Treatment{Product: "x", ProductID: &p.ID, Quantity: ref(1.0),
		Unit: "pcs"})); err != nil {
		t.Fatal(err)
	}
	if moves, _ := s.StockMovements(ctx, f.owner, it.ID); len(moves) != 3 {
		t.Errorf("movements booked without a fitting item: %+v", moves)
	}
}

// TestConsumptionAtInspections: treatments at an inspection book too and
// follow its date; replaced ones take their booking along.
func TestConsumptionAtInspections(t *testing.T) {
	ctx := context.Background()
	f, p, it := stock(t)
	s := f.s
	tr := treatment("", time.Time{}, Treatment{Product: "x", ProductID: &p.ID, Quantity: ref(10.0), Unit: "ml"})
	in, err := s.CreateInspection(ctx, f.owner, Inspection{HiveID: f.hive.ID, Date: *f.now, Actions: []Action{tr}})
	if err != nil {
		t.Fatal(err)
	}
	later := f.now.Add(-24 * time.Hour)
	if _, err := s.UpdateInspection(ctx, f.owner, in.ID, func(in *Inspection) error { in.Date = later; return nil }); err != nil {
		t.Fatal(err)
	}
	moves, err := s.StockMovements(ctx, f.owner, it.ID)
	if err != nil || len(moves) != 1 || !moves[0].Date.Equal(later) || moves[0].Quantity != -10 {
		t.Fatalf("after moving the inspection: %+v, %v", moves, err)
	}
	if _, err := s.UpdateInspection(ctx, f.owner, in.ID, func(in *Inspection) error {
		in.Actions = []Action{treatment("", time.Time{}, Treatment{Product: "x", ProductID: &p.ID, Quantity: ref(4.0), Unit: "ml"})}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if moves, _ = s.StockMovements(ctx, f.owner, it.ID); len(moves) != 1 || moves[0].Quantity != -4 {
		t.Fatalf("after replacing the treatment: %+v", moves)
	}
	if err := s.DeleteInspection(ctx, f.owner, in.ID, DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	if moves, _ = s.StockMovements(ctx, f.owner, it.ID); len(moves) != 0 {
		t.Fatalf("after deleting the inspection: %+v", moves)
	}
}

// TestUpdateInspectionKeepsActions: the same actions at the same hive and
// date are not written again, nor is the consumption of a kept treatment;
// a new date still moves both.
func TestUpdateInspectionKeepsActions(t *testing.T) {
	ctx := context.Background()
	f, p, it := stock(t)
	s := f.s
	tr := treatment("", time.Time{}, Treatment{Product: "x", ProductID: &p.ID, Quantity: ref(10.0), Unit: "ml"})
	created, err := s.CreateInspection(ctx, f.owner, Inspection{HiveID: f.hive.ID, Date: *f.now, Actions: []Action{tr}})
	if err != nil {
		t.Fatal(err)
	}
	in, err := s.Inspection(ctx, f.owner, created.ID)
	if err != nil || len(in.Actions) != 1 {
		t.Fatalf("%+v, %v", in, err)
	}
	for _, q := range []string{
		`CREATE TABLE writes (what TEXT NOT NULL)`,
		`CREATE TRIGGER count_action_updates AFTER UPDATE ON actions BEGIN INSERT INTO writes VALUES ('action'); END`,
		`CREATE TRIGGER count_movements AFTER DELETE ON stock_movements BEGIN INSERT INTO writes VALUES ('movement'); END`,
	} {
		if _, err := s.db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	writes := func() int {
		t.Helper()
		var n int
		if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM writes`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	got, err := s.UpdateInspection(ctx, f.owner, in.ID, func(i *Inspection) error {
		i.Notes = ref("nur die Notiz")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := writes(); n != 0 || len(got.Actions) != 1 || got.Actions[0].ID != in.Actions[0].ID {
		t.Fatalf("same actions: %d writes, actions %+v", n, got.Actions)
	}
	later := f.now.Add(-24 * time.Hour)
	if _, err := s.UpdateInspection(ctx, f.owner, in.ID, func(i *Inspection) error { i.Date = later; return nil }); err != nil {
		t.Fatal(err)
	}
	if n := writes(); n == 0 {
		t.Error("a new date wrote no action")
	}
	moves, err := s.StockMovements(ctx, f.owner, it.ID)
	if err != nil || len(moves) != 1 || !moves[0].Date.Equal(later) {
		t.Fatalf("after a new date: %+v, %v", moves, err)
	}
}
