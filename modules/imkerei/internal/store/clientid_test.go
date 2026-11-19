package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

// TestCreateActionOnce: a clientId with the same content gives the action
// written then and books once; other content is ErrClientIDReused. The
// rights at the hive come before the client id.
func TestCreateActionOnce(t *testing.T) {
	ctx := context.Background()
	f, p, it := stock(t)
	s := f.s
	day := time.Date(2026, 10, 10, 10, 0, 0, 0, time.UTC)
	if _, err := s.CreateStockMovement(ctx, f.owner, it.ID, StockMovement{Type: MovementPurchase, Quantity: 100, Date: day.AddDate(0, 0, -5),
		Supplier: ref("Apotheke"), LotNumber: ref("L-1")}); err != nil {
		t.Fatal(err)
	}
	client := "6f1c2b9e-5d0a-4c55-9a43-3d7a1f0e8b21"
	treat := func(quantity float64) Action {
		a := treatment(f.hive.ID, day, Treatment{Product: "x", ProductID: &p.ID, Quantity: ref(quantity), Unit: "ml", LotNumber: ref("L-1")})
		a.ClientID = &client
		return a
	}
	first, created, err := s.CreateActionOnce(ctx, f.editor, treat(10))
	if err != nil || !created {
		t.Fatalf("first: %v, %v", created, err)
	}
	for _, tc := range []struct {
		name    string
		actor   Actor
		action  Action
		want    error
		created bool
	}{
		{"repeat", f.editor, treat(10), nil, false},
		{"other content", f.editor, treat(12), ErrClientIDReused, false},
		{"viewer", f.viewer, treat(10), ErrForbidden, false},
		{"stranger", f.stranger, treat(10), ErrNotFound, false},
		// The client id is the editor's: the owner writes a new action.
		{"other author", f.owner, treat(10), nil, true},
	} {
		got, created, err := s.CreateActionOnce(ctx, tc.actor, tc.action)
		var forbidden *ForbiddenError
		switch {
		case tc.want == ErrForbidden && !errors.As(err, &forbidden):
			t.Errorf("%s: %v", tc.name, err)
		case tc.want != ErrForbidden && !errors.Is(err, tc.want):
			t.Errorf("%s: %v", tc.name, err)
		case err == nil && created != tc.created:
			t.Errorf("%s: created %v", tc.name, created)
		case err == nil && !tc.created && got.ID != first.ID:
			t.Errorf("%s: another action %s", tc.name, got.ID)
		}
	}
	moves, err := s.StockMovements(ctx, f.owner, it.ID)
	consumed := 0
	for _, m := range moves {
		if m.Type == MovementConsumption {
			consumed++
			if *m.LotNumber != "L-1" {
				t.Errorf("lot of the consumption: %v", *m.LotNumber)
			}
		}
	}
	// The editor's action once, the owner's once.
	if err != nil || consumed != 2 {
		t.Errorf("consumptions: %d, %v", consumed, err)
	}
	list, err := s.Actions(ctx, f.owner, ActionFilter{HiveID: f.hive.ID})
	if err != nil || len(list) != 2 {
		t.Errorf("actions: %d, %v", len(list), err)
	}
}

// TestCreateActionOnceChecks: a new action under a client id goes through
// the rules as without one.
func TestCreateActionOnceChecks(t *testing.T) {
	ctx := context.Background()
	f, _, _ := stock(t)
	client := "6f1c2b9e-5d0a-4c55-9a43-3d7a1f0e8b22"
	unknown := "6f1c2b9e-5d0a-4c55-9a43-3d7a1f0e8b23"
	a := treatment(f.hive.ID, time.Time{}, Treatment{Product: "x", ProductID: &unknown, Unit: "ml"})
	a.ClientID = &client
	if _, _, err := f.s.CreateActionOnce(ctx, f.owner, a); !errors.Is(err, ErrUnknownProduct) {
		t.Errorf("unknown product: %v", err)
	}
	// Nothing was written: the same client id with a known product is new.
	b := Action{HiveID: f.hive.ID, Type: ActionNote, Notes: ref("Ruhig"), ClientID: &client}
	if _, created, err := f.s.CreateActionOnce(ctx, f.owner, b); err != nil || !created {
		t.Errorf("after the refusal: %v, %v", created, err)
	}
}

// TestCreateHarvestOnce: a repeat gives the draft written then, without a
// second harvest or hives; other content is ErrClientIDReused. The client
// id is unique per apiary.
func TestCreateHarvestOnce(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	client := "6f1c2b9e-5d0a-4c55-9a43-3d7a1f0e8b31"
	in := func(frames int) HarvestInput {
		return HarvestInput{ApiaryID: f.a.ID, Date: time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC), ClientID: &client,
			Hives: []HarvestHiveInput{{HiveID: f.hive.ID, FramesTaken: frames}}}
	}
	first, created, err := s.CreateHarvestOnce(ctx, f.editor, in(4))
	if err != nil || !created {
		t.Fatalf("first: %v, %v", created, err)
	}
	for _, tc := range []struct {
		name  string
		actor Actor
		in    HarvestInput
		want  error
	}{
		{"repeat", f.editor, in(4), nil},
		{"repeat by the owner", f.owner, in(4), nil},
		{"other content", f.editor, in(5), ErrClientIDReused},
		{"stranger", f.stranger, in(4), ErrNotFound},
	} {
		h, created, err := s.CreateHarvestOnce(ctx, tc.actor, tc.in)
		if !errors.Is(err, tc.want) || err == nil && (created || h.ID != first.ID) {
			t.Errorf("%s: %v, %v, %v", tc.name, h.ID, created, err)
		}
	}
	var forbidden *ForbiddenError
	if _, _, err := s.CreateHarvestOnce(ctx, f.viewer, in(4)); !errors.As(err, &forbidden) {
		t.Errorf("viewer: %v", err)
	}
	var harvests, hives int
	if err := s.db.QueryRow(`SELECT (SELECT COUNT(*) FROM harvests), (SELECT COUNT(*) FROM harvest_hives)`).Scan(&harvests, &hives); err != nil ||
		harvests != 1 || hives != 1 {
		t.Errorf("harvests %d, hives %d, %v", harvests, hives, err)
	}
}

// TestClientIDsGoWithTheAuthor: erasing the author clears the client ids
// of the actions kept.
func TestClientIDsGoWithTheAuthor(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	client := "6f1c2b9e-5d0a-4c55-9a43-3d7a1f0e8b41"
	if _, _, err := f.s.CreateActionOnce(ctx, f.editor, Action{HiveID: f.hive.ID, Type: ActionNote, Notes: ref("x"), ClientID: &client}); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Erase(ctx, f.editor.Sub); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := f.s.db.QueryRow(`SELECT COUNT(*) FROM actions WHERE client_id IS NOT NULL OR client_hash IS NOT NULL`).Scan(&n); err != nil || n != 0 {
		t.Errorf("client ids left: %d, %v", n, err)
	}
}

// TestMigration0020: a client id needs its hash, and an author or apiary
// takes a client id once.
func TestMigration0020(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	a, err := f.s.CreateAction(ctx, f.owner, Action{HiveID: f.hive.ID, Type: ActionNote, Notes: ref("x")})
	if err != nil {
		t.Fatal(err)
	}
	b, err := f.s.CreateAction(ctx, f.owner, Action{HiveID: f.hive.ID, Type: ActionNote, Notes: ref("y")})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		q    string
		args []any
		ok   bool
	}{
		{"id without hash", `UPDATE actions SET client_id = 'c' WHERE id = ?`, []any{a.ID}, false},
		{"hash without id", `UPDATE actions SET client_hash = 'h' WHERE id = ?`, []any{a.ID}, false},
		{"both", `UPDATE actions SET client_id = 'c', client_hash = 'h' WHERE id = ?`, []any{a.ID}, true},
		{"same author twice", `UPDATE actions SET client_id = 'c', client_hash = 'h' WHERE id = ?`, []any{b.ID}, false},
	} {
		if _, err := f.s.db.Exec(tc.q, tc.args...); (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}
