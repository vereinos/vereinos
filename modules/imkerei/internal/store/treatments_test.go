package store

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"testing/fstest"
	"time"
)

// TestMigration0008 runs migration 0008 on a database of stage 1c-ii-d
// with rows in every table: they stay as they were, user_version is 8,
// and the new tables are empty.
func TestMigration0008(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "imkerei.db")
	old := fstest.MapFS{}
	names, err := fs.Glob(migrationFiles, "migrations/000[1-7]_*.sql")
	if err != nil || len(names) != 7 {
		t.Fatalf("migrations 1 to 7: %v, %v", names, err)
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
		`INSERT INTO batch_inspections VALUES ('` + batch + `', '` + apiary + `', 'Runde', 'IN_PROGRESS', '2026-10-24T10:00:00.000Z', NULL, '2026-10-24T09:00:00.000Z', '2026-10-24T10:00:00.000Z')`,
		`INSERT INTO batch_inspection_hives VALUES ('00000000-0000-4000-8000-000000000021', '` + batch + `', '` + hive + `', 0, 'COMPLETED', '` + insp + `', '2026-10-24T10:30:00.000Z', 1)`,
		`INSERT INTO quick_checks VALUES ('00000000-0000-4000-8000-000000000022', '` + apiary + `', '` + hive + `', '2026-10-25T10:00:00.000Z', 'ruhig', '["calm"]', 'sub-b', '2026-10-25T10:00:00.000Z', '2026-10-25T10:00:00.000Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	before := &Store{db: db}
	if v := userVersion(t, before); v != 7 {
		t.Fatalf("user_version of the 1c-ii-d database = %d", v)
	}
	tables := []string{"apiaries", "hives", "apiary_members", "boxes", "inspections", "inspection_observations", "missing_authors",
		"actions", "feeding_actions", "frame_actions", "box_configuration_actions", "maintenance_actions", "status_change_actions",
		"split_actions", "batch_inspections", "batch_inspection_hives", "quick_checks"}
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
	for _, table := range []string{"treatment_products", "treatment_actions", "stock_items", "stock_movements", "medicine_record_holds"} {
		if got := dump(t, s, table); got != "" {
			t.Errorf("%s after migration: %s", table, got)
		}
	}
	// The old data works with the new queries.
	owner := Owner("sub-a")
	list, err := s.Actions(ctx, owner, ActionFilter{HiveID: hive})
	if err != nil || len(list) != 6 {
		t.Fatalf("actions after migration: %+v, %v", list, err)
	}
	r, err := s.Round(ctx, owner, apiary)
	if err != nil || len(r.Hives) != 2 || r.Hives[0].LastTreatment != nil {
		t.Fatalf("round after migration: %+v, %v", r, err)
	}
}

// treatment is a TREATMENT action at hive.
func treatment(hive string, date time.Time, t Treatment) Action {
	return Action{HiveID: hive, Type: ActionTreatment, Date: date, Treatment: &t}
}

// TestTreatmentProducts: built-in and own products, the products of the
// keeper for helpers, and the rules of change.
func TestTreatmentProducts(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	list, err := s.TreatmentProducts(ctx, f.owner, "")
	if err != nil || len(list) != 12 || !list[0].BuiltIn || list[0].Name != "Api-Bioxal" {
		t.Fatalf("built-in products: %+v, %v", list, err)
	}
	mine, err := s.CreateTreatmentProduct(ctx, f.owner, TreatmentProduct{Name: "Oxalsäure 3,5 %", PhysicalForm: "LIQUID", WithdrawalPeriodDays: ref(7)})
	if err != nil || mine.OwnerSub != "o" || mine.BuiltIn {
		t.Fatalf("create: %+v, %v", mine, err)
	}
	if _, err := s.CreateTreatmentProduct(ctx, f.owner, TreatmentProduct{Name: "Oxalsäure 3,5 %", PhysicalForm: "LIQUID"}); !errors.Is(err, ErrProductName) {
		t.Errorf("second of a name: %v", err)
	}
	// The same name is fine for another person and next to a built-in one.
	if _, err := s.CreateTreatmentProduct(ctx, f.editor, TreatmentProduct{Name: "Oxalsäure 3,5 %", PhysicalForm: "LIQUID"}); err != nil {
		t.Errorf("another person: %v", err)
	}
	if _, err := s.CreateTreatmentProduct(ctx, f.owner, TreatmentProduct{Name: "VarroMed", PhysicalForm: "LIQUID"}); err != nil {
		t.Errorf("name of a built-in one: %v", err)
	}
	if _, err := s.CreateTreatmentProduct(ctx, f.owner, TreatmentProduct{Name: "X", PhysicalForm: "FOAM"}); err == nil {
		t.Error("unknown physical form stored")
	}
	for _, tc := range []struct {
		name   string
		actor  Actor
		apiary string
		want   int
		err    error
	}{
		{"owner", f.owner, "", 14, nil},
		{"editor alone", f.editor, "", 13, nil},
		{"editor at the apiary", f.editor, f.a.ID, 15, nil},
		// A viewer cannot treat: the keeper's products stay with the keeper.
		{"viewer at the apiary", f.viewer, f.a.ID, 12, nil},
		{"owner at the apiary", f.owner, f.a.ID, 14, nil},
		{"stranger at the apiary", f.stranger, f.a.ID, 0, ErrNotFound},
		{"unknown apiary", f.owner, NewUUID(), 0, ErrNotFound},
	} {
		list, err := s.TreatmentProducts(ctx, tc.actor, tc.apiary)
		if !errors.Is(err, tc.err) || len(list) != tc.want {
			t.Errorf("%s: %d products, %v", tc.name, len(list), err)
		}
	}
	builtin := BuiltinTreatmentProducts[0].ID
	for _, tc := range []struct {
		name  string
		actor Actor
		id    string
		err   error
	}{
		{"built-in", f.owner, builtin, ErrBuiltinProduct},
		{"of someone else", f.editor, mine.ID, ErrNotFound},
		{"unknown", f.owner, NewUUID(), ErrNotFound},
	} {
		if _, err := s.UpdateTreatmentProduct(ctx, tc.actor, tc.id, func(p *TreatmentProduct) error { return nil }); !errors.Is(err, tc.err) {
			t.Errorf("update %s: %v", tc.name, err)
		}
		if err := s.DeleteTreatmentProduct(ctx, tc.actor, tc.id); !errors.Is(err, tc.err) {
			t.Errorf("delete %s: %v", tc.name, err)
		}
	}
	if _, err := s.UpdateTreatmentProduct(ctx, f.owner, mine.ID, func(p *TreatmentProduct) error { p.Name = "VarroMed"; return nil }); !errors.Is(err, ErrProductName) {
		t.Errorf("rename to a taken name: %v", err)
	}
	p, err := s.UpdateTreatmentProduct(ctx, f.owner, mine.ID, func(p *TreatmentProduct) error { p.WithdrawalPeriodDays = ref(14); return nil })
	if err != nil || *p.WithdrawalPeriodDays != 14 || p.Name != mine.Name {
		t.Fatalf("update: %+v, %v", p, err)
	}
}

// TestTreatmentCopy: a treatment copies name and withdrawal period of its
// product; later changes of the product and its deletion leave it alone;
// a helper treats with built-in products and those of the keeper only.
func TestTreatmentCopy(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	mine, err := s.CreateTreatmentProduct(ctx, f.owner, TreatmentProduct{Name: "Oxalsäure", PhysicalForm: "LIQUID", WithdrawalPeriodDays: ref(7)})
	if err != nil {
		t.Fatal(err)
	}
	helpers, err := s.CreateTreatmentProduct(ctx, f.editor, TreatmentProduct{Name: "Eigenes", PhysicalForm: "LIQUID"})
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.CreateAction(ctx, f.owner, treatment(f.hive.ID, *f.now, Treatment{Product: "irgendwas", ProductID: &mine.ID, Unit: "ml"}))
	if err != nil || a.Treatment.Product != "Oxalsäure" || *a.Treatment.WithdrawalPeriodDays != 7 {
		t.Fatalf("treatment: %+v, %v", a.Treatment, err)
	}
	for _, tc := range []struct {
		name    string
		actor   Actor
		product string
		err     error
	}{
		{"helper with its own", f.editor, helpers.ID, ErrUnknownProduct},
		{"unknown", f.owner, NewUUID(), ErrUnknownProduct},
		{"helper with the keeper's", f.editor, mine.ID, nil},
		{"helper with a built-in one", f.editor, BuiltinTreatmentProducts[6].ID, nil},
	} {
		_, err := s.CreateAction(ctx, tc.actor, treatment(f.hive.ID, *f.now, Treatment{Product: "x", ProductID: &tc.product, Unit: "ml"}))
		if !errors.Is(err, tc.err) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	if _, err := s.UpdateTreatmentProduct(ctx, f.owner, mine.ID, func(p *TreatmentProduct) error {
		p.Name, p.WithdrawalPeriodDays = "Oxalsäure neu", ref(30)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// Notes only: the copies stay.
	a, err = s.UpdateAction(ctx, f.owner, a.ID, func(a *Action) error { a.Notes = ref("nachgetragen"); return nil })
	if err != nil || a.Treatment.Product != "Oxalsäure" || *a.Treatment.WithdrawalPeriodDays != 7 {
		t.Fatalf("after a change of the product: %+v, %v", a.Treatment, err)
	}
	// A new quantity writes the treatment anew: it takes the product as it is.
	b, err := s.UpdateAction(ctx, f.owner, a.ID, func(a *Action) error { a.Treatment.Quantity = ref(5.0); return nil })
	if err != nil || b.Treatment.Product != "Oxalsäure neu" || *b.Treatment.WithdrawalPeriodDays != 30 {
		t.Fatalf("written anew: %+v, %v", b.Treatment, err)
	}
	if err := s.DeleteTreatmentProduct(ctx, f.owner, mine.ID); err != nil {
		t.Fatal(err)
	}
	list, err := s.Actions(ctx, f.owner, ActionFilter{Type: ActionTreatment})
	if err != nil || len(list) != 3 {
		t.Fatalf("treatments: %+v, %v", list, err)
	}
	for _, a := range list {
		if a.Treatment.ProductID != nil && *a.Treatment.ProductID == mine.ID {
			t.Errorf("treatment keeps the deleted product: %+v", a.Treatment)
		}
	}
	if b, _ = getAction(ctx, s.db, f.owner, b.ID, RoleViewer); b.Treatment.Product != "Oxalsäure neu" || *b.Treatment.WithdrawalPeriodDays != 30 {
		t.Errorf("after deleting the product: %+v", b.Treatment)
	}
}

// TestSameTreatment: the copies of the product do not count.
func TestSameTreatment(t *testing.T) {
	id := NewUUID()
	stored := &Treatment{Product: "Oxalsäure", ProductID: &id, Unit: "ml", WithdrawalPeriodDays: ref(7)}
	for _, tc := range []struct {
		name string
		t    *Treatment
		want bool
	}{
		{"as given", &Treatment{Product: "oxal", ProductID: &id, Unit: "ml"}, true},
		{"other unit", &Treatment{Product: "Oxalsäure", ProductID: &id, Unit: "g"}, false},
		{"without product", &Treatment{Product: "Oxalsäure", Unit: "ml"}, false},
		{"other lot", &Treatment{Product: "Oxalsäure", ProductID: &id, Unit: "ml", LotNumber: ref("L1")}, false},
		{"none", nil, false},
	} {
		if got := sameTreatment(stored, tc.t); got != tc.want {
			t.Errorf("%s: %v", tc.name, got)
		}
	}
	free := &Treatment{Product: "Ameisensäure", Unit: "ml"}
	if sameTreatment(free, &Treatment{Product: "Milchsäure", Unit: "ml"}) || !sameTreatment(free, &Treatment{Product: "Ameisensäure", Unit: "ml"}) {
		t.Error("a treatment without product compares by name")
	}
	if !sameTreatment(nil, nil) {
		t.Error("nil and nil differ")
	}
}

// TestShownTreatmentQuantity: the quantity as an answer shows it, and
// sameTreatment takes that back as the stored one.
func TestShownTreatmentQuantity(t *testing.T) {
	for _, tc := range []struct {
		q          float64
		unit       string
		shown      float64
		shownUnit  string
		otherShown float64
	}{
		{2000, "ml", 2, "L", 2.01},
		{1234, "ml", 1.23, "L", 1.24},
		{999.6, "ml", 1000, "ml", 999},
		{2.5, "ml", 3, "ml", 2},
		{0.4, "ml", 0.4, "ml", 1},
		{0.5, "L", 500, "ml", 501},
		{0.5, "l", 500, "ml", 501},
		{2.5, "l", 2.5, "L", 2.51},
		{2.5, "L", 2.5, "L", 2.51},
		{12.34, "g", 12.3, "g", 12.4},
		{0.04, "g", 0.04, "g", 0.1},
		{3, "Streifen", 3, "Streifen", 4},
	} {
		q, unit := ShownTreatmentQuantity(tc.q, tc.unit)
		if q != tc.shown || unit != tc.shownUnit {
			t.Errorf("%v %s shows as %v %s, want %v %s", tc.q, tc.unit, q, unit, tc.shown, tc.shownUnit)
		}
		stored := &Treatment{Product: "Milchsäure", Quantity: ref(tc.q), Unit: tc.unit}
		if !sameTreatment(stored, &Treatment{Product: "Milchsäure", Quantity: ref(tc.shown), Unit: tc.shownUnit}) {
			t.Errorf("%v %s: as shown it differs", tc.q, tc.unit)
		}
		if !sameTreatment(stored, &Treatment{Product: "Milchsäure", Quantity: ref(tc.q), Unit: tc.unit}) {
			t.Errorf("%v %s: as stored it differs", tc.q, tc.unit)
		}
		if sameTreatment(stored, &Treatment{Product: "Milchsäure", Quantity: ref(tc.otherShown), Unit: tc.shownUnit}) {
			t.Errorf("%v %s: %v %s is the same", tc.q, tc.unit, tc.otherShown, tc.shownUnit)
		}
	}
}

// TestKeepStoredQuantity: a quantity as an answer shows it takes back the
// stored one, also when other fields change; one as entered stays.
func TestKeepStoredQuantity(t *testing.T) {
	stored := &Treatment{Product: "Milchsäure", Quantity: ref(2.5), Unit: "ml", LotNumber: ref("L1")}
	for _, tc := range []struct {
		name string
		t    *Treatment
		q    *float64
		unit string
		same bool
	}{
		{"shown, other lot", &Treatment{Product: "Milchsäure", Quantity: ref(3.0), Unit: "ml", LotNumber: ref("L2")}, ref(2.5), "ml", false},
		{"shown", &Treatment{Product: "Milchsäure", Quantity: ref(3.0), Unit: "ml", LotNumber: ref("L1")}, ref(2.5), "ml", true},
		{"entered as stored", &Treatment{Product: "Milchsäure", Quantity: ref(2.5), Unit: "ml", LotNumber: ref("L1"), Entered: true}, ref(2.5), "ml", true},
		{"entered as shown", &Treatment{Product: "Milchsäure", Quantity: ref(3.0), Unit: "ml", LotNumber: ref("L1"), Entered: true}, ref(3.0), "ml", false},
		{"other quantity", &Treatment{Product: "Milchsäure", Quantity: ref(2.0), Unit: "ml", LotNumber: ref("L1")}, ref(2.0), "ml", false},
		{"shown in another unit", &Treatment{Product: "Milchsäure", Quantity: ref(3.0), Unit: "g", LotNumber: ref("L1")}, ref(3.0), "g", false},
		{"without quantity", &Treatment{Product: "Milchsäure", Unit: "ml", LotNumber: ref("L1")}, nil, "ml", false},
	} {
		got := keepStoredQuantity(stored, tc.t)
		if !reflect.DeepEqual(got.Quantity, tc.q) || got.Unit != tc.unit {
			t.Errorf("%s: %v %s, want %v %s", tc.name, got.Quantity, got.Unit, tc.q, tc.unit)
		}
		if same := sameTreatment(stored, tc.t); same != tc.same {
			t.Errorf("%s: same %v, want %v", tc.name, same, tc.same)
		}
	}
	if keepStoredQuantity(nil, stored) != stored || keepStoredQuantity(stored, nil) != nil {
		t.Error("without one of them")
	}
}

// TestKeepStoredQuantityOtherProduct: a change of the product with a
// quantity entered on purpose keeps that quantity, even where it is what
// the old one shows as.
func TestKeepStoredQuantityOtherProduct(t *testing.T) {
	for _, tc := range []struct {
		name      string
		stored, t Treatment
		want      float64
	}{
		{"same name", Treatment{Product: "Milchsäure"}, Treatment{Product: "Milchsäure"}, 2.5},
		{"other name", Treatment{Product: "Milchsäure"}, Treatment{Product: "Ameisensäure"}, 3},
		{"same product", Treatment{Product: "A", ProductID: ref("a")}, Treatment{Product: "A neu", ProductID: ref("a")}, 2.5},
		{"other product", Treatment{Product: "A", ProductID: ref("a")}, Treatment{Product: "A", ProductID: ref("b")}, 3},
		{"product instead of a name", Treatment{Product: "A"}, Treatment{Product: "A", ProductID: ref("a")}, 3},
		{"name instead of a product", Treatment{Product: "A", ProductID: ref("a")}, Treatment{Product: "A"}, 3},
	} {
		stored, sent := tc.stored, tc.t
		stored.Quantity, stored.Unit = ref(2.5), "ml"
		sent.Quantity, sent.Unit = ref(3.0), "ml"
		if got := keepStoredQuantity(&stored, &sent); *got.Quantity != tc.want || got.Unit != "ml" {
			t.Errorf("%s: %v %s, want %v ml", tc.name, *got.Quantity, got.Unit, tc.want)
		}
	}
}

// TestInspectionKeepsExactQuantity: a changed treatment of an inspection
// sent with the quantity as shown keeps the stored one, where it is the
// only one of its product among those that go; with another product, as
// entered or where it is not clear, the quantity sent stays.
func TestInspectionKeepsExactQuantity(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	s := f.s
	lot := func(l string) *string { return &l }
	for _, tc := range []struct {
		name   string
		stored []Treatment
		sent   []Treatment
		want   []float64
	}{
		{"other lot",
			[]Treatment{{Product: "Milchsäure", LotNumber: lot("L1")}},
			[]Treatment{{Product: "Milchsäure", LotNumber: lot("L2")}},
			[]float64{2.5}},
		{"other lot, one of two kept",
			[]Treatment{{Product: "Milchsäure", LotNumber: lot("L1")}, {Product: "Milchsäure", LotNumber: lot("L2")}},
			[]Treatment{{Product: "Milchsäure", LotNumber: lot("L1")}, {Product: "Milchsäure", LotNumber: lot("L3")}},
			[]float64{2.5, 2.5}},
		{"other product",
			[]Treatment{{Product: "Milchsäure", LotNumber: lot("L1")}},
			[]Treatment{{Product: "Ameisensäure", LotNumber: lot("L1")}},
			[]float64{3}},
		{"entered",
			[]Treatment{{Product: "Milchsäure", LotNumber: lot("L1")}},
			[]Treatment{{Product: "Milchsäure", LotNumber: lot("L2"), Entered: true}},
			[]float64{3}},
		{"two of the product change",
			[]Treatment{{Product: "Milchsäure", LotNumber: lot("L1")}, {Product: "Milchsäure", LotNumber: lot("L2")}},
			[]Treatment{{Product: "Milchsäure", LotNumber: lot("L3")}, {Product: "Milchsäure", LotNumber: lot("L4")}},
			[]float64{3, 3}},
	} {
		var actions []Action
		for _, tr := range tc.stored {
			tr.Quantity, tr.Unit = ref(2.5), "ml"
			actions = append(actions, treatment(f.hive.ID, *f.now, tr))
		}
		in, err := s.CreateInspection(ctx, f.owner, Inspection{HiveID: f.hive.ID, Date: *f.now, Actions: actions})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		got, err := s.UpdateInspection(ctx, f.owner, in.ID, func(i *Inspection) error {
			i.Actions = nil
			for _, tr := range tc.sent {
				tr.Quantity, tr.Unit = ref(3.0), "ml"
				i.Actions = append(i.Actions, treatment(f.hive.ID, *f.now, tr))
			}
			return nil
		})
		if err != nil || len(got.Actions) != len(tc.want) {
			t.Fatalf("%s: %+v, %v", tc.name, got.Actions, err)
		}
		var quantities []float64
		for _, a := range got.Actions {
			if a.Treatment.Unit != "ml" {
				t.Errorf("%s: unit %s", tc.name, a.Treatment.Unit)
			}
			quantities = append(quantities, *a.Treatment.Quantity)
		}
		slices.Sort(quantities)
		if !slices.Equal(quantities, tc.want) {
			t.Errorf("%s: %v ml, want %v ml", tc.name, quantities, tc.want)
		}
	}
}
