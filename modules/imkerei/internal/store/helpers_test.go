package store

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// pairDir is a directory with members and pairs keeper – helper.
type pairDir struct {
	members []string
	pairs   [][2]string
}

func (d pairDir) Allowed(owner, sub string) bool {
	return slices.Contains(d.members, sub) || slices.Contains(d.pairs, [2]string{owner, sub})
}

func (d pairDir) Known(sub string) bool {
	return slices.Contains(d.members, sub) || slices.ContainsFunc(d.pairs, func(p [2]string) bool { return p[1] == sub })
}

// TestReconcileHelperPairs: a share with a guest counts while the guest is
// a helper of the keeper; being the helper of someone else does not count.
// A share with a member needs no pair.
func TestReconcileHelperPairs(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	if _, err := s.AddMember(ctx, f.owner, f.a.ID, "g", RoleEditor); err != nil {
		t.Fatal(err)
	}
	guest := Actor{Sub: "g", Shares: true}
	members := []string{"o", "x", "ed", "vi"}
	for _, step := range []struct {
		name  string
		dir   pairDir
		want  Reconciled
		reach bool
	}{
		{"own pair", pairDir{members, [][2]string{{"o", "g"}}}, Reconciled{}, true},
		{"pair of another keeper only", pairDir{members, [][2]string{{"x", "g"}}}, Reconciled{Missing: 1}, false},
		{"no pair", pairDir{members, nil}, Reconciled{}, false},
		{"own pair again", pairDir{members, [][2]string{{"o", "g"}, {"x", "g"}}}, Reconciled{Back: 1}, true},
	} {
		r, err := s.Reconcile(ctx, step.dir)
		if err != nil || r != step.want {
			t.Fatalf("%s: %+v, %v", step.name, r, err)
		}
		if _, err := s.Apiary(ctx, guest, f.a.ID); (err == nil) != step.reach {
			t.Errorf("%s: guest reaches the apiary: %v", step.name, err)
		}
		// The members ed and vi have no pair and keep their shares.
		for _, a := range []Actor{f.editor, f.viewer} {
			if _, err := s.Apiary(ctx, a, f.a.ID); err != nil {
				t.Errorf("%s: member %s lost the share: %v", step.name, a.Sub, err)
			}
		}
	}
}

// TestSharesOnly: an actor with SharesOnly reaches the apiaries shared
// with it, never its own, and gets nothing of its own for feeding or
// treating.
func TestSharesOnly(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	// "x" owns "Wald" and helps at "Garten" of "o".
	if _, err := s.AddMember(ctx, f.owner, f.a.ID, "x", RoleEditor); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateHive(ctx, f.otherOwner, Hive{ApiaryID: f.other.ID, Name: "Waldvolk"}); err != nil {
		t.Fatal(err)
	}
	keeperProduct, err := s.CreateTreatmentProduct(ctx, f.owner, TreatmentProduct{Name: "Des Halters", PhysicalForm: "LIQUID"})
	if err != nil {
		t.Fatal(err)
	}
	ownProduct, err := s.CreateTreatmentProduct(ctx, f.otherOwner, TreatmentProduct{Name: "Eigenes", PhysicalForm: "LIQUID"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateFeedType(ctx, f.otherOwner, UserFeedType{Label: "Eigenes Futter", Form: "SYRUP", SugarContent: 60}); err != nil {
		t.Fatal(err)
	}
	only := Actor{Sub: "x", Shares: true, SharesOnly: true}

	list, err := s.Apiaries(ctx, only)
	if err != nil || len(list) != 1 || list[0].ID != f.a.ID || list[0].Role != RoleEditor {
		t.Fatalf("apiaries: %+v, %v", list, err)
	}
	if _, err := s.Apiary(ctx, only, f.other.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("own apiary: %v", err)
	}
	if _, err := s.UpdateApiary(ctx, only, f.other.ID, func(*Apiary) error { return nil }); !errors.Is(err, ErrNotFound) {
		t.Errorf("own apiary changed: %v", err)
	}
	hives, err := s.Hives(ctx, only, HiveFilter{})
	if err != nil || len(hives) != 1 || hives[0].ID != f.hive.ID {
		t.Errorf("hives: %+v, %v", hives, err)
	}
	if all, err := s.Apiaries(ctx, f.otherOwner); err != nil || len(all) != 2 {
		t.Errorf("without SharesOnly: %+v, %v", all, err)
	}

	products, err := s.TreatmentProducts(ctx, only, "")
	if err != nil || slices.ContainsFunc(products, func(p TreatmentProduct) bool { return !p.BuiltIn }) {
		t.Errorf("products without apiary: %+v, %v", products, err)
	}
	products, err = s.TreatmentProducts(ctx, only, f.a.ID)
	ids := []string{}
	for _, p := range products {
		if !p.BuiltIn {
			ids = append(ids, p.ID)
		}
	}
	if err != nil || !slices.Equal(ids, []string{keeperProduct.ID}) || slices.Contains(ids, ownProduct.ID) {
		t.Errorf("products at the shared apiary: %v, %v", ids, err)
	}
	if _, err := s.TreatmentProducts(ctx, only, f.other.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("products at the own apiary: %v", err)
	}
	if types, err := s.FeedTypes(ctx, only, ""); err != nil || len(types) != 0 {
		t.Errorf("feed types without apiary: %+v, %v", types, err)
	}
	if _, err := s.FeedTypes(ctx, only, f.other.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("feed types at the own apiary: %v", err)
	}
}
