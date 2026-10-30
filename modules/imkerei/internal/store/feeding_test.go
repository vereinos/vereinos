package store

import (
	"context"
	"errors"
	"io/fs"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// TestMigration0009 runs migration 0009 on a database of stage 1d-i with
// rows in every table: they stay as they were, user_version is 9, and
// user_feed_types is empty.
func TestMigration0009(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "imkerei.db")
	old := fstest.MapFS{}
	names, err := fs.Glob(migrationFiles, "migrations/000[1-8]_*.sql")
	if err != nil || len(names) != 8 {
		t.Fatalf("migrations 1 to 8: %v, %v", names, err)
	}
	for _, name := range names {
		body, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		old[name] = &fstest.MapFile{Data: body}
	}
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	const (
		apiary   = "00000000-0000-4000-8000-000000000001"
		hive     = "00000000-0000-4000-8000-000000000003"
		daughter = "00000000-0000-4000-8000-000000000004"
		insp     = "00000000-0000-4000-8000-000000000008"
		batch    = "00000000-0000-4000-8000-000000000020"
		product  = "00000000-0000-4000-8000-000000000040"
		item     = "00000000-0000-4000-8000-000000000041"
	)
	for _, q := range []string{
		`INSERT INTO apiaries VALUES ('` + apiary + `', 'sub-a', 'Garten', 'Chemnitz', 50.83, 12.92, 'data_driven', '2026-10-01T10:00:00.000Z', '2026-10-02T10:00:00.000Z')`,
		`INSERT INTO hives VALUES ('` + hive + `', '` + apiary + `', 'Volk 1', 'sanft', '2026-04-15T00:00:00.000Z', 'ACTIVE', 0, 2, '{}', '2026-10-01T10:00:00.000Z', '2026-10-01T10:00:00.000Z', NULL)`,
		`INSERT INTO hives VALUES ('` + daughter + `', '` + apiary + `', 'Ableger', '', '2026-10-24T10:00:00.000Z', 'ACTIVE', NULL, NULL, '{}', '2026-10-24T10:00:00.000Z', '2026-10-24T10:00:00.000Z', '` + hive + `')`,
		`INSERT INTO apiary_members VALUES ('00000000-0000-4000-8000-000000000005', '` + apiary + `', 'sub-b', 'EDITOR', 'ACTIVE', '2026-10-03T10:00:00.000Z', NULL)`,
		`INSERT INTO boxes VALUES ('00000000-0000-4000-8000-000000000006', '` + hive + `', 0, 8, 10, 0, 'BROOD', 'ZANDER', NULL, NULL, '2026-10-01T10:00:00.000Z', 0)`,
		`INSERT INTO inspections VALUES ('` + insp + `', '` + hive + `', '2026-10-20T10:00:00.000Z', 1, NULL, NULL, 'Weiselzelle', 'COMPLETED', 'sub-b', NULL, NULL, NULL, NULL, '2026-10-20T11:00:00.000Z', '2026-10-20T11:00:00.000Z')`,
		`INSERT INTO inspection_observations VALUES ('00000000-0000-4000-8000-000000000009', '` + insp + `', 'additional_calm', NULL, NULL, 1)`,
		`INSERT INTO missing_authors VALUES ('sub-x', '2026-10-21T10:00:00.000Z')`,
		`INSERT INTO actions VALUES ('00000000-0000-4000-8000-000000000010', '` + hive + `', '` + insp + `', 'FRAME', NULL, '2026-10-20T10:00:00.000Z', 'sub-b', '2026-10-20T11:00:00.000Z', '2026-10-20T11:00:00.000Z')`,
		`INSERT INTO frame_actions VALUES ('00000000-0000-4000-8000-000000000010', 2)`,
		`INSERT INTO actions VALUES ('00000000-0000-4000-8000-000000000011', '` + hive + `', NULL, 'FEEDING', 'abends', '2026-10-21T18:00:00.000Z', 'sub-a', '2026-10-21T18:00:00.000Z', '2026-10-21T18:00:00.000Z')`,
		`INSERT INTO feeding_actions VALUES ('00000000-0000-4000-8000-000000000011', 'FONDANT', 1, 'kg', NULL, 'FONDANT', 1, 'kg', 1000, NULL, 77, 770, NULL)`,
		`INSERT INTO actions VALUES ('00000000-0000-4000-8000-000000000012', '` + hive + `', NULL, 'BOX_CONFIGURATION', 'Box configuration updated', '2026-10-22T10:00:00.000Z', NULL, '2026-10-22T10:00:00.000Z', '2026-10-22T10:00:00.000Z')`,
		`INSERT INTO box_configuration_actions VALUES ('00000000-0000-4000-8000-000000000012', 1, 0, 8, 0, 1, 8, '[{"type":"BROOD","frameCount":8}]')`,
		`INSERT INTO actions VALUES ('00000000-0000-4000-8000-000000000013', '` + hive + `', NULL, 'MAINTENANCE', NULL, '2026-10-23T10:00:00.000Z', 'sub-a', '2026-10-23T10:00:00.000Z', '2026-10-23T10:00:00.000Z')`,
		`INSERT INTO maintenance_actions VALUES ('00000000-0000-4000-8000-000000000013', 'COVER', 'CLEANED')`,
		`INSERT INTO actions VALUES ('00000000-0000-4000-8000-000000000014', '` + hive + `', NULL, 'STATUS_CHANGE', NULL, '2026-10-23T11:00:00.000Z', 'sub-a', '2026-10-23T11:00:00.000Z', '2026-10-23T11:00:00.000Z')`,
		`INSERT INTO status_change_actions VALUES ('00000000-0000-4000-8000-000000000014', 'INACTIVE', 'ACTIVE')`,
		`INSERT INTO actions VALUES ('00000000-0000-4000-8000-000000000015', '` + hive + `', NULL, 'SPLIT', NULL, '2026-10-24T10:00:00.000Z', 'sub-a', '2026-10-24T10:00:00.000Z', '2026-10-24T10:00:00.000Z')`,
		`INSERT INTO split_actions VALUES ('00000000-0000-4000-8000-000000000015', '00000000-0000-4000-8000-000000000030', 'SOURCE', '` + daughter + `', 2, 'STAYED_WITH_SOURCE')`,
		`INSERT INTO actions VALUES ('00000000-0000-4000-8000-000000000016', '` + hive + `', NULL, 'TREATMENT', NULL, '2026-10-25T10:00:00.000Z', 'sub-a', '2026-10-25T10:00:00.000Z', '2026-10-25T10:00:00.000Z')`,
		`INSERT INTO treatment_products VALUES ('` + product + `', 'sub-a', 'Oxalsäure 3,5 %', 'LIQUID', 'TRICKLE', 'ml', 1.02, 0, '2026-10-01T10:00:00.000Z', '2026-10-01T10:00:00.000Z')`,
		`INSERT INTO treatment_actions VALUES ('00000000-0000-4000-8000-000000000016', 'Oxalsäure 3,5 %', '` + product + `', 30, 'ml', 'OX-1', 'einmalig', 0, 'NATURAL_DROP', 12, 1, 300)`,
		`INSERT INTO stock_items VALUES ('` + item + `', 'sub-a', 'Oxalsäure', 'TREATMENT', 'ml', '` + product + `', NULL, 100, NULL, 0, '2026-10-01T10:00:00.000Z', '2026-10-01T10:00:00.000Z')`,
		`INSERT INTO stock_movements VALUES ('00000000-0000-4000-8000-000000000042', '` + item + `', 'PURCHASE', 500, '2026-09-01T10:00:00.000Z', 'Apotheke', 'OX-1', NULL, 29.9, NULL, NULL, '2026-09-01T10:00:00.000Z')`,
		`INSERT INTO stock_movements VALUES ('00000000-0000-4000-8000-000000000043', '` + item + `', 'CONSUMPTION', -30, '2026-10-25T10:00:00.000Z', NULL, 'OX-1', NULL, NULL, NULL, '00000000-0000-4000-8000-000000000016', '2026-10-25T10:00:00.000Z')`,
		`INSERT INTO medicine_record_holds VALUES ('sub-a', 'ACQUISITION', '00000000-0000-4000-8000-000000000044', '2025-09-01T10:00:00.000Z', 'PURCHASE', 'Apivar', 10, 'pcs', NULL, 'Apotheke', NULL, NULL, NULL, NULL, NULL, NULL, '2030-09-01T10:00:00.000Z', '2026-10-01T10:00:00.000Z')`,
		`INSERT INTO batch_inspections VALUES ('` + batch + `', '` + apiary + `', 'Runde', 'IN_PROGRESS', '2026-10-24T10:00:00.000Z', NULL, '2026-10-24T09:00:00.000Z', '2026-10-24T10:00:00.000Z')`,
		`INSERT INTO batch_inspection_hives VALUES ('00000000-0000-4000-8000-000000000021', '` + batch + `', '` + hive + `', 0, 'COMPLETED', '` + insp + `', '2026-10-24T10:30:00.000Z', 1)`,
		`INSERT INTO quick_checks VALUES ('00000000-0000-4000-8000-000000000022', '` + apiary + `', '` + hive + `', '2026-10-25T10:00:00.000Z', 'ruhig', '["calm"]', 'sub-b', '2026-10-25T10:00:00.000Z', '2026-10-25T10:00:00.000Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	before := &Store{db: db}
	if v := userVersion(t, before); v != 8 {
		t.Fatalf("user_version of the 1d-i database = %d", v)
	}
	tables := []string{"apiaries", "hives", "apiary_members", "boxes", "inspections", "inspection_observations", "missing_authors",
		"actions", "feeding_actions", "frame_actions", "box_configuration_actions", "maintenance_actions", "status_change_actions",
		"split_actions", "batch_inspections", "batch_inspection_hives", "quick_checks", "treatment_products", "treatment_actions",
		"stock_items", "stock_movements", "medicine_record_holds"}
	was := map[string]string{}
	for _, table := range tables {
		if was[table] = dump(t, before, table); was[table] == "" {
			t.Fatalf("no rows in %s", table)
		}
	}
	_ = db.Close()

	s := open(t, path)
	if v := userVersion(t, s); v != latest(t) {
		t.Fatalf("user_version after migration = %d", v)
	}
	for _, table := range tables {
		if got := dump(t, s, table); got != was[table] {
			t.Errorf("%s changed:\n%s\nwas\n%s", table, got, was[table])
		}
	}
	if got := dump(t, s, "user_feed_types"); got != "" {
		t.Errorf("user_feed_types after migration: %s", got)
	}
	// The old data works with the new queries, and the old feeding keeps
	// its built-in feed type.
	owner := Owner("sub-a")
	list, err := s.Actions(ctx, owner, ActionFilter{HiveID: hive})
	if err != nil || len(list) != 7 {
		t.Fatalf("actions after migration: %+v, %v", list, err)
	}
	types, err := s.FeedTypes(ctx, owner, "")
	if err != nil || len(types) != 0 {
		t.Fatalf("feed types after migration: %+v, %v", types, err)
	}
	a, err := s.UpdateAction(ctx, owner, "00000000-0000-4000-8000-000000000011", func(a *Action) error { a.Notes = ref("morgens"); return nil })
	if err != nil || a.Feeding == nil || *a.Feeding.FeedTypeID != "FONDANT" || *a.Feeding.SugarContent != 77 {
		t.Fatalf("old feeding after a change of its notes: %+v, %v", a.Feeding, err)
	}
}

// TestBuiltinFeedTypeID: the cases of feeding-derivation.spec.ts.
func TestBuiltinFeedTypeID(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   Feeding
		want string
	}{
		{"built-in feedTypeId", Feeding{FeedType: "SYRUP", FeedTypeID: ref("APIINVERT")}, "APIINVERT"},
		{"own feedTypeId", Feeding{FeedType: "Syrup 2:1", FeedTypeID: ref(NewUUID())}, ""},
		{"id as feedType", Feeding{FeedType: "syrup_2_1"}, "SYRUP_2_1"},
		{"legacy type with concentration", Feeding{FeedType: "SYRUP", Concentration: ref("3:2")}, "SYRUP_3_2"},
		{"legacy type without concentration", Feeding{FeedType: "syrup"}, "SYRUP_1_1"},
		{"legacy honey", Feeding{FeedType: "honey"}, "HONEY"},
		{"label", Feeding{FeedType: "Syrup 2:1"}, "SYRUP_2_1"},
		{"label 3:2", Feeding{FeedType: "Syrup 3:2"}, "SYRUP_3_2"},
		{"label with spaces and case", Feeding{FeedType: " dry sugar "}, "DRY_SUGAR"},
		{"label Apiinvert", Feeding{FeedType: "Apiinvert"}, "APIINVERT"},
		{"free text", Feeding{FeedType: "My mix"}, ""},
		{"long name", Feeding{FeedType: strings.Repeat("_", 50_000) + "x"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := BuiltinFeedTypeID(tc.in); got != tc.want {
				t.Errorf("BuiltinFeedTypeID = %q, want %q", got, tc.want)
			}
		})
	}
}

func deref[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

// TestDeriveFeeding: amountG and sugarG come from the module, from the
// built-in feed type or the values the client sent for density and sugar.
func TestDeriveFeeding(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	near := func(got *float64, want float64) bool {
		return got != nil && math.Abs(*got-want) < 1e-6
	}
	for _, tc := range []struct {
		name            string
		in              Feeding
		amountG, sugarG *float64
		feedTypeID      *string
		enteredUnit     *string
	}{
		{"syrup 2:1, 2 l", Feeding{FeedType: "SYRUP_2_1", Amount: 2, Unit: "l"}, f(2660), f(1774.22), ref("SYRUP_2_1"), ref("l")},
		{"syrup 1:1, 2 L", Feeding{FeedType: "SYRUP_1_1", Amount: 2, Unit: "L"}, f(2460), f(1230), ref("SYRUP_1_1"), ref("l")},
		{"fondant by weight", Feeding{FeedType: "FONDANT", Amount: 1.5, Unit: "kg"}, f(1500), f(1320), ref("FONDANT"), ref("kg")},
		{"density of the client wins", Feeding{FeedType: "SYRUP_1_1", Amount: 2, Unit: "l", EnteredAmount: f(500),
			EnteredUnit: ref("ml"), Density: f(1.3)}, f(650), f(325), ref("SYRUP_1_1"), ref("ml")},
		{"amountG of the client is replaced", Feeding{FeedType: "Candy", Amount: 400, Unit: "g", AmountG: f(1), SugarG: f(1)},
			f(400), f(400), ref("CANDY"), ref("g")},
		{"free text by weight", Feeding{FeedType: "My mix", Amount: 3, Unit: "kg"}, f(3000), nil, nil, ref("kg")},
		{"free text by volume: no density", Feeding{FeedType: "My mix", Amount: 2, Unit: "l", AmountG: f(5)}, nil, nil, nil, ref("l")},
		{"solid feed by volume", Feeding{FeedType: "FONDANT", Amount: 2, Unit: "l"}, nil, nil, ref("FONDANT"), ref("l")},
		{"unknown unit", Feeding{FeedType: "HONEY", Amount: 2, Unit: "jars"}, nil, nil, ref("HONEY"), nil},
		// An own feed type was applied before: its values are kept.
		{"own feed type applied", Feeding{FeedType: "Mein Sirup", Amount: 2, Unit: "l", FeedTypeID: ref("0b5e6a3c-8f2d-4d7e-b1a9-2c4d6e8f0a1b"),
			Density: f(1.3), SugarContent: f(70)}, f(2600), f(1820), ref("0b5e6a3c-8f2d-4d7e-b1a9-2c4d6e8f0a1b"), ref("l")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := DeriveFeeding(tc.in)
			if (got.AmountG == nil) != (tc.amountG == nil) || tc.amountG != nil && !near(got.AmountG, *tc.amountG) {
				t.Errorf("amountG = %v, want %v", deref(got.AmountG), deref(tc.amountG))
			}
			if (got.SugarG == nil) != (tc.sugarG == nil) || tc.sugarG != nil && !near(got.SugarG, *tc.sugarG) {
				t.Errorf("sugarG = %v, want %v", deref(got.SugarG), deref(tc.sugarG))
			}
			if deref(got.FeedTypeID) != deref(tc.feedTypeID) || deref(got.EnteredUnit) != deref(tc.enteredUnit) {
				t.Errorf("feedTypeId %v, enteredUnit %v", deref(got.FeedTypeID), deref(got.EnteredUnit))
			}
			if got.EnteredAmount == nil {
				t.Error("enteredAmount not set")
			}
		})
	}
}

// TestSameFeeding: what the module derived and, with the same own feed
// type, what it copied do not count; values the client sends do.
func TestSameFeeding(t *testing.T) {
	own := NewUUID()
	stored := DeriveFeeding(Feeding{FeedType: "Mein Sirup", Amount: 2, Unit: "l", FeedTypeID: &own, Density: ref(1.3), SugarContent: ref(70.0)})
	for _, tc := range []struct {
		name string
		f    *Feeding
		want bool
	}{
		{"as given", &Feeding{FeedType: "mein sirup", Amount: 2, Unit: "l", FeedTypeID: &own}, true},
		{"same density sent", &Feeding{FeedType: "x", Amount: 2, Unit: "l", FeedTypeID: &own, Density: ref(1.3)}, true},
		{"other density sent", &Feeding{FeedType: "x", Amount: 2, Unit: "l", FeedTypeID: &own, Density: ref(1.2)}, false},
		{"other sugar sent", &Feeding{FeedType: "x", Amount: 2, Unit: "l", FeedTypeID: &own, SugarContent: ref(60.0)}, false},
		{"other amount", &Feeding{FeedType: "x", Amount: 3, Unit: "l", FeedTypeID: &own}, false},
		{"without feed type", &Feeding{FeedType: "Mein Sirup", Amount: 2, Unit: "l"}, false},
		{"none", nil, false},
	} {
		if got := sameFeeding(&stored, tc.f); got != tc.want {
			t.Errorf("%s: %v", tc.name, got)
		}
	}
	// A built-in feed type: the text of the client counts, the derived
	// values do not.
	builtin := DeriveFeeding(Feeding{FeedType: "Sirup", Amount: 0.5, Unit: "L", FeedTypeID: ref("SYRUP_2_1")})
	if !sameFeeding(&builtin, &Feeding{FeedType: "Sirup", Amount: 0.5, Unit: "L", FeedTypeID: ref("SYRUP_2_1")}) {
		t.Error("the same built-in feeding differs")
	}
	if sameFeeding(&builtin, &Feeding{FeedType: "Zuckersirup", Amount: 0.5, Unit: "L", FeedTypeID: ref("SYRUP_2_1")}) {
		t.Error("another text with a built-in feed type is the same")
	}
	labelled := DeriveFeeding(Feeding{FeedType: "Syrup 2:1", Amount: 1, Unit: "kg"})
	if !sameFeeding(&labelled, &Feeding{FeedType: "Syrup 2:1", Amount: 1, Unit: "kg"}) {
		t.Error("the label alone does not find the built-in feed type again")
	}
	free := DeriveFeeding(Feeding{FeedType: "Eigenmischung", Amount: 2, Unit: "kg"})
	if !sameFeeding(&free, &Feeding{FeedType: "Eigenmischung", Amount: 2, Unit: "kg"}) || sameFeeding(&free, &Feeding{FeedType: "Andere", Amount: 2, Unit: "kg"}) {
		t.Error("a feeding of free text compares by text")
	}
	if !sameFeeding(nil, nil) {
		t.Error("nil and nil differ")
	}
	// Another client stored the amount in ml next to what was entered in l,
	// and sent density and sugar content of its own: what this UI sends
	// back (the entered amount, no density, no sugar content) is the same.
	other := DeriveFeeding(Feeding{FeedType: "Syrup 1:1", FeedTypeID: ref("SYRUP_1_1"), Amount: 2500, Unit: "ml",
		EnteredAmount: ref(2.5), EnteredUnit: ref("l"), Density: ref(1.25), SugarContent: ref(48.0)})
	if !sameFeeding(&other, &Feeding{FeedType: "Syrup 1:1", FeedTypeID: ref("SYRUP_1_1"), Amount: 2.5, Unit: "l"}) {
		t.Error("the entered amount without density and sugar content differs")
	}
	if sameFeeding(&other, &Feeding{FeedType: "Syrup 1:1", FeedTypeID: ref("SYRUP_1_1"), Amount: 3, Unit: "l"}) {
		t.Error("another entered amount is the same")
	}
	if sameFeeding(&other, &Feeding{FeedType: "Syrup 1:1", FeedTypeID: ref("SYRUP_1_1"), Amount: 2.5, Unit: "l", Density: ref(1.23)}) {
		t.Error("another density sent is the same")
	}
}

// feeding is a FEEDING action at hive.
func feeding(hive string, date time.Time, f Feeding) Action {
	return Action{HiveID: hive, Type: ActionFeeding, Date: date, Feeding: &f}
}

// TestFeedTypes: own feed types by label, those of the keeper for helpers
// who may write, and the rules of change.
func TestFeedTypes(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	mine, err := s.CreateFeedType(ctx, f.owner, UserFeedType{Label: "Mein Sirup", Form: "INVERT_SYRUP", Density: ref(1.3), SugarContent: 70})
	if err != nil || mine.OwnerSub != "o" || mine.Archived || mine.ID == "" {
		t.Fatalf("create: %+v, %v", mine, err)
	}
	if _, err := s.CreateFeedType(ctx, f.owner, UserFeedType{Label: "Mein Sirup", Form: "SYRUP", SugarContent: 50}); !errors.Is(err, ErrFeedTypeLabel) {
		t.Errorf("second of a label: %v", err)
	}
	// The same label is fine for another person.
	his, err := s.CreateFeedType(ctx, f.editor, UserFeedType{Label: "Mein Sirup", Form: "SYRUP", SugarContent: 50})
	if err != nil {
		t.Errorf("another person: %v", err)
	}
	if _, err := s.CreateFeedType(ctx, f.owner, UserFeedType{Label: "X", Form: "JELLY", SugarContent: 50}); err == nil {
		t.Error("unknown form stored")
	}
	solid, err := s.CreateFeedType(ctx, f.owner, UserFeedType{Label: "Apifonda", Form: "FONDANT", SugarContent: 88})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateFeedType(ctx, f.owner, solid.ID, func(t *UserFeedType) error { t.Archived = true; return nil }); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		actor  Actor
		apiary string
		want   []string
		err    error
	}{
		{"owner", f.owner, "", []string{"Apifonda", "Mein Sirup"}, nil},
		{"owner at the apiary", f.owner, f.a.ID, []string{"Apifonda", "Mein Sirup"}, nil},
		{"editor alone", f.editor, "", []string{"Mein Sirup"}, nil},
		{"editor at the apiary", f.editor, f.a.ID, []string{"Apifonda", "Mein Sirup"}, nil},
		{"viewer at the apiary", f.viewer, f.a.ID, []string{}, nil},
		{"stranger at the apiary", f.stranger, f.a.ID, nil, ErrNotFound},
		{"unknown apiary", f.owner, NewUUID(), nil, ErrNotFound},
	} {
		list, err := s.FeedTypes(ctx, tc.actor, tc.apiary)
		if !errors.Is(err, tc.err) || len(list) != len(tc.want) {
			t.Errorf("%s: %+v, %v", tc.name, list, err)
			continue
		}
		for i, l := range tc.want {
			if list[i].Label != l {
				t.Errorf("%s: %+v", tc.name, list)
			}
		}
		if tc.name == "editor at the apiary" && list[1].ID != mine.ID {
			t.Errorf("%s: the editor's own feed type instead of the keeper's: %+v", tc.name, list)
		}
	}
	for _, tc := range []struct {
		name  string
		actor Actor
		id    string
	}{
		{"of someone else", f.editor, mine.ID},
		{"unknown", f.owner, NewUUID()},
	} {
		if _, err := s.UpdateFeedType(ctx, tc.actor, tc.id, func(t *UserFeedType) error { return nil }); !errors.Is(err, ErrNotFound) {
			t.Errorf("update %s: %v", tc.name, err)
		}
		if err := s.DeleteFeedType(ctx, tc.actor, tc.id); !errors.Is(err, ErrNotFound) {
			t.Errorf("delete %s: %v", tc.name, err)
		}
	}
	if _, err := s.UpdateFeedType(ctx, f.owner, mine.ID, func(t *UserFeedType) error { t.Label = "Apifonda"; return nil }); !errors.Is(err, ErrFeedTypeLabel) {
		t.Errorf("rename to a taken label: %v", err)
	}
	if _, err := s.UpdateFeedType(ctx, f.owner, mine.ID, func(t *UserFeedType) error { t.Form = "JELLY"; return nil }); err == nil {
		t.Error("unknown form stored by update")
	}
	*f.now = f.now.Add(time.Minute)
	got, err := s.UpdateFeedType(ctx, f.owner, mine.ID, func(t *UserFeedType) error { t.SugarContent, t.Density = 60, nil; return nil })
	if err != nil || got.SugarContent != 60 || got.Density != nil || got.Label != mine.Label || got.OwnerSub != "o" {
		t.Fatalf("update: %+v, %v", got, err)
	}
	if err := s.DeleteFeedType(ctx, f.editor, his.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.FeedTypes(ctx, f.editor, ""); len(list) != 0 {
		t.Errorf("after deleting: %+v", list)
	}
}

// TestFeedingCopy: a feeding takes its feed type by id (archived too) or
// by label (not archived), copies label, density and sugar content and
// derives the amounts; later changes of the feed type and its deletion
// leave it alone; a helper feeds with the keeper's feed types only.
func TestFeedingCopy(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	mine, err := s.CreateFeedType(ctx, f.owner, UserFeedType{Label: "Mein Sirup", Form: "INVERT_SYRUP", Density: ref(1.3), SugarContent: 70})
	if err != nil {
		t.Fatal(err)
	}
	solid, err := s.CreateFeedType(ctx, f.owner, UserFeedType{Label: "Teig", Form: "FONDANT", SugarContent: 88})
	if err != nil {
		t.Fatal(err)
	}
	helpers, err := s.CreateFeedType(ctx, f.editor, UserFeedType{Label: "Sirup des Helfers", Form: "SYRUP", SugarContent: 50})
	if err != nil {
		t.Fatal(err)
	}
	near := func(got *float64, want float64) bool { return got != nil && math.Abs(*got-want) < 1e-6 }
	a, err := s.CreateAction(ctx, f.owner, feeding(f.hive.ID, *f.now, Feeding{FeedType: "irgendwas", Amount: 2, Unit: "l", FeedTypeID: &mine.ID}))
	if err != nil || a.Feeding.FeedType != "Mein Sirup" || !near(a.Feeding.AmountG, 2600) || !near(a.Feeding.SugarG, 1820) ||
		!near(a.Feeding.Density, 1.3) || !near(a.Feeding.SugarContent, 70) {
		t.Fatalf("by id: %+v, %v", a.Feeding, err)
	}
	b, err := s.CreateAction(ctx, f.editor, feeding(f.hive.ID, *f.now, Feeding{FeedType: " mein sirup ", Amount: 1, Unit: "kg"}))
	if err != nil || b.Feeding.FeedType != "Mein Sirup" || b.Feeding.FeedTypeID == nil || *b.Feeding.FeedTypeID != mine.ID ||
		!near(b.Feeding.AmountG, 1000) || !near(b.Feeding.SugarG, 700) {
		t.Fatalf("by label: %+v, %v", b.Feeding, err)
	}
	c, err := s.CreateAction(ctx, f.owner, feeding(f.hive.ID, *f.now, Feeding{FeedType: "x", Amount: 500, Unit: "ml", FeedTypeID: &mine.ID, Density: ref(1.2)}))
	if err != nil || !near(c.Feeding.AmountG, 600) || !near(c.Feeding.Density, 1.2) || !near(c.Feeding.SugarG, 420) {
		t.Fatalf("density of the client: %+v, %v", c.Feeding, err)
	}
	d, err := s.CreateAction(ctx, f.owner, feeding(f.hive.ID, *f.now, Feeding{FeedType: "x", Amount: 500, Unit: "ml", FeedTypeID: &solid.ID}))
	if err != nil || d.Feeding.AmountG != nil || d.Feeding.SugarG != nil || d.Feeding.Density != nil || d.Feeding.FeedType != "Teig" {
		t.Fatalf("solid feed by volume: %+v, %v", d.Feeding, err)
	}
	for _, tc := range []struct {
		name  string
		actor Actor
		id    string
		err   error
	}{
		{"helper with its own", f.editor, helpers.ID, ErrUnknownFeedType},
		{"unknown", f.owner, NewUUID(), ErrUnknownFeedType},
		{"neither built in nor a UUID", f.owner, "SIRUP", ErrUnknownFeedType},
		{"helper with the keeper's", f.editor, mine.ID, nil},
		{"helper with a built-in one", f.editor, "SYRUP_1_1", nil},
	} {
		_, err := s.CreateAction(ctx, tc.actor, feeding(f.hive.ID, *f.now, Feeding{FeedType: "x", Amount: 1, Unit: "kg", FeedTypeID: &tc.id}))
		if !errors.Is(err, tc.err) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	// The helper's label matches nothing at the keeper's hive: free text.
	e, err := s.CreateAction(ctx, f.editor, feeding(f.hive.ID, *f.now, Feeding{FeedType: "Sirup des Helfers", Amount: 1, Unit: "kg"}))
	if err != nil || e.Feeding.FeedTypeID != nil || e.Feeding.SugarG != nil {
		t.Fatalf("helper's label: %+v, %v", e.Feeding, err)
	}
	// Archived: by id only.
	if _, err := s.UpdateFeedType(ctx, f.owner, solid.ID, func(t *UserFeedType) error { t.Archived = true; return nil }); err != nil {
		t.Fatal(err)
	}
	g, err := s.CreateAction(ctx, f.owner, feeding(f.hive.ID, *f.now, Feeding{FeedType: "Teig", Amount: 1, Unit: "kg"}))
	if err != nil || g.Feeding.FeedTypeID != nil {
		t.Fatalf("archived by label: %+v, %v", g.Feeding, err)
	}
	g, err = s.CreateAction(ctx, f.owner, feeding(f.hive.ID, *f.now, Feeding{FeedType: "x", Amount: 1, Unit: "kg", FeedTypeID: &solid.ID}))
	if err != nil || g.Feeding.FeedTypeID == nil || !near(g.Feeding.SugarG, 880) {
		t.Fatalf("archived by id: %+v, %v", g.Feeding, err)
	}
	// The feed type changes: old feedings keep their copy, new ones take
	// the new values; notes only keep the copy, new details take it anew.
	if _, err := s.UpdateFeedType(ctx, f.owner, mine.ID, func(t *UserFeedType) error { t.Label, t.SugarContent = "Mein Sirup neu", 60; return nil }); err != nil {
		t.Fatal(err)
	}
	a, err = s.UpdateAction(ctx, f.owner, a.ID, func(a *Action) error { a.Notes = ref("nachgetragen"); return nil })
	if err != nil || a.Feeding.FeedType != "Mein Sirup" || !near(a.Feeding.SugarG, 1820) {
		t.Fatalf("after a change of the feed type: %+v, %v", a.Feeding, err)
	}
	a, err = s.UpdateAction(ctx, f.owner, a.ID, func(a *Action) error {
		a.Feeding = &Feeding{FeedType: "x", Amount: 3, Unit: "l", FeedTypeID: &mine.ID}
		return nil
	})
	if err != nil || a.Feeding.FeedType != "Mein Sirup neu" || !near(a.Feeding.AmountG, 3900) || !near(a.Feeding.SugarG, 2340) {
		t.Fatalf("written anew: %+v, %v", a.Feeding, err)
	}
	h, err := s.CreateAction(ctx, f.owner, feeding(f.hive.ID, *f.now, Feeding{FeedType: "x", Amount: 2, Unit: "l", FeedTypeID: &mine.ID}))
	if err != nil || !near(h.Feeding.SugarG, 1560) {
		t.Fatalf("new feeding after the change: %+v, %v", h.Feeding, err)
	}
	if err := s.DeleteFeedType(ctx, f.owner, mine.ID); err != nil {
		t.Fatal(err)
	}
	list, err := s.Actions(ctx, f.owner, ActionFilter{Type: ActionFeeding})
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range list {
		if x.Feeding.FeedTypeID != nil && *x.Feeding.FeedTypeID == mine.ID {
			t.Errorf("feeding keeps the deleted feed type: %+v", x.Feeding)
		}
	}
	if b, _ = getAction(ctx, s.db, f.owner, b.ID, RoleViewer); b.Feeding.FeedTypeID != nil || b.Feeding.FeedType != "Mein Sirup" ||
		!near(b.Feeding.SugarContent, 70) || !near(b.Feeding.SugarG, 700) {
		t.Errorf("after deleting the feed type: %+v", b.Feeding)
	}
	// Erase of the editor removes its feed type; the keeper's feedings stay.
	if err := s.Erase(ctx, "ed"); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.FeedTypes(ctx, f.editor, ""); len(list) != 0 {
		t.Errorf("feed types after erase: %+v", list)
	}
	if after, _ := s.Actions(ctx, f.owner, ActionFilter{Type: ActionFeeding}); len(after) != len(list) {
		t.Errorf("%d feedings after the erase of the helper, want %d", len(after), len(list))
	}
}
