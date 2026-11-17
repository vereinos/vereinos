package store

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

// TestKeeperTreatmentLots: the keeper and an editor get the open lots of
// the keeper's item that counts the product, in the order of StockLots;
// a viewer is refused, a stranger does not reach the apiary; an archived
// item, a product without an item and an item of the helper give none.
func TestKeeperTreatmentLots(t *testing.T) {
	ctx := context.Background()
	f, p, it := stock(t)
	s := f.s
	day := func(d int) *time.Time { v := time.Date(2027, 1, d, 0, 0, 0, 0, time.UTC); return &v }
	for _, m := range []StockMovement{
		{Type: MovementPurchase, Supplier: ref("Apotheke"), Quantity: 100, LotNumber: ref("SPÄT"), ExpiryDate: day(31)},
		{Type: MovementPurchase, Supplier: ref("Apotheke"), Quantity: 50, LotNumber: ref("FRÜH"), ExpiryDate: day(2)},
		{Type: MovementPurchase, Supplier: ref("Apotheke"), Quantity: 10, LotNumber: ref("OHNE")},
		{Type: MovementPurchase, Supplier: ref("Apotheke"), Quantity: 5, LotNumber: ref("LEER")},
		{Type: MovementAdjustment, Quantity: -5, LotNumber: ref("LEER")},
	} {
		m.Date = *f.now
		if _, err := s.CreateStockMovement(ctx, f.owner, it.ID, m); err != nil {
			t.Fatal(err)
		}
	}
	// The editor has an item of its own for a built-in product the keeper has none of.
	builtin := BuiltinTreatmentProducts[0].ID
	own, err := s.CreateStockItem(ctx, f.editor, NewStockItem{StockItem: StockItem{Name: "Eigenes", Category: CategoryTreatment, Unit: "g",
		TreatmentProductID: &builtin}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateStockMovement(ctx, f.editor, own.ID, StockMovement{Type: MovementPurchase, Supplier: ref("Apotheke"), Quantity: 3, Date: *f.now,
		LotNumber: ref("HELFER")}); err != nil {
		t.Fatal(err)
	}
	want, err := s.StockLots(ctx, f.owner, it.ID)
	if err != nil {
		t.Fatal(err)
	}
	if names := lotNames(want); !slices.Equal(names, []string{"FRÜH", "SPÄT", "OHNE"}) {
		t.Fatalf("StockLots: %v", names)
	}
	for _, tc := range []struct {
		name    string
		actor   Actor
		apiary  string
		product string
		unit    string
		lots    []StockLot
		err     error
	}{
		{"keeper", f.owner, f.a.ID, p.ID, "ml", want, nil},
		{"editor", f.editor, f.a.ID, p.ID, "ml", want, nil},
		{"viewer", f.viewer, f.a.ID, p.ID, "", nil, ErrForbidden},
		{"stranger", f.stranger, f.a.ID, p.ID, "", nil, ErrNotFound},
		{"editor without shares counting", Actor{Sub: f.editor.Sub}, f.a.ID, p.ID, "", nil, ErrNotFound},
		{"unknown apiary", f.owner, "nope", p.ID, "", nil, ErrNotFound},
		{"product without an item of the keeper", f.editor, f.a.ID, builtin, "", []StockLot{}, nil},
		{"unknown product", f.owner, f.a.ID, "nope", "", []StockLot{}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			unit, lots, err := s.KeeperTreatmentLots(ctx, tc.actor, tc.apiary, tc.product)
			if !errors.Is(err, tc.err) {
				t.Fatalf("err %v, want %v", err, tc.err)
			}
			var forbidden *ForbiddenError
			if tc.err == ErrForbidden && (!errors.As(err, &forbidden) || forbidden.Role != RoleViewer) {
				t.Errorf("forbidden: %v", err)
			}
			if unit != tc.unit || !slices.EqualFunc(lots, tc.lots, sameLot) || (tc.lots != nil) != (lots != nil) {
				t.Errorf("got %q %+v, want %q %+v", unit, lots, tc.unit, tc.lots)
			}
		})
	}
	// An archived item counts no product any more.
	if _, err := s.UpdateStockItem(ctx, f.owner, it.ID, StockItemChange{Archived: ref(true)}); err != nil {
		t.Fatal(err)
	}
	if unit, lots, err := s.KeeperTreatmentLots(ctx, f.editor, f.a.ID, p.ID); err != nil || unit != "" || len(lots) != 0 {
		t.Errorf("archived item: %q %+v, %v", unit, lots, err)
	}
}

func lotNames(lots []StockLot) []string {
	names := make([]string, 0, len(lots))
	for _, l := range lots {
		names = append(names, l.LotNumber)
	}
	return names
}

func sameLot(a, b StockLot) bool {
	return a.LotNumber == b.LotNumber && a.Quantity == b.Quantity && (a.ExpiryDate == nil) == (b.ExpiryDate == nil) &&
		(a.ExpiryDate == nil || a.ExpiryDate.Equal(*b.ExpiryDate))
}

// TestHasShares: only a share of someone else's apiary counts, also while
// it does not count for access (missing from the directory).
func TestHasShares(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	for _, tc := range []struct {
		sub  string
		want bool
	}{{"o", false}, {"ed", true}, {"vi", true}, {"st", false}, {"x", false}} {
		if got, err := f.s.HasShares(ctx, tc.sub); err != nil || got != tc.want {
			t.Errorf("%s: %v, %v", tc.sub, got, err)
		}
	}
	if _, err := f.s.Reconcile(ctx, members(func(sub string) bool { return sub != "ed" })); err != nil {
		t.Fatal(err)
	}
	if got, err := f.s.HasShares(ctx, "ed"); err != nil || !got {
		t.Errorf("missing editor: %v, %v", got, err)
	}
}

// TestApiaryOwnerSub: every reader learns the subject of the keeper, for
// the name the API looks up.
func TestApiaryOwnerSub(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	for _, actor := range []Actor{f.owner, f.editor, f.viewer} {
		a, err := f.s.Apiary(ctx, actor, f.a.ID)
		if err != nil || a.OwnerSub != f.owner.Sub {
			t.Errorf("%s: %+v, %v", actor.Sub, a, err)
		}
		list, err := f.s.Apiaries(ctx, actor)
		if err != nil || len(list) != 1 || list[0].OwnerSub != f.owner.Sub {
			t.Errorf("%s list: %+v, %v", actor.Sub, list, err)
		}
	}
}
