package store

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
	"time"
)

func TestHoneyTypeCode(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"Frühtracht", "FT"},
		{" frühtracht ", "FT"},
		{"FRUHTRACHT", "FT"},
		{"Löwenzahnhonig", "LZ"},
		{"Heidehonig", "HE"},
		{"Akazie", "AK"},
		{"Ährenhonig", "AH"},
		{"É", "E"},
		{"1. Schleuderung", "SC"},
		{"42", "HO"},
		{"", "HO"},
	} {
		if got := HoneyTypeCode(tc.in); got != tc.want {
			t.Errorf("HoneyTypeCode(%q) = %s, want %s", tc.in, got, tc.want)
		}
	}
}

func TestNextLotNumber(t *testing.T) {
	for _, tc := range []struct {
		name     string
		existing []string
		want     string
	}{
		{"none", nil, "2026-FT-01"},
		{"one", []string{"2026-FT-01"}, "2026-FT-02"},
		{"gap and order", []string{"2026-FT-07", "2026-FT-02"}, "2026-FT-08"},
		{"case", []string{"2026-ft-03"}, "2026-FT-04"},
		{"suffix", []string{"2026-FT-04b"}, "2026-FT-05"},
		{"other code and year", []string{"2026-ST-09", "2025-FT-09", "2026-FT"}, "2026-FT-01"},
		{"no number", []string{"2026-FT-x"}, "2026-FT-01"},
		{"three digits", []string{"2026-FT-99"}, "2026-FT-100"},
	} {
		if got := nextLotNumber("2026-FT-", tc.existing); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestValidLotNumber(t *testing.T) {
	for _, tc := range []struct {
		in string
		ok bool
	}{
		{"2026-FT-01", true}, {"L 12/3.a_b", true}, {"Ä1", true}, {"", false}, {"-1", false}, {" 1", false},
		{"1;2", false}, {"1\u202e2", false}, {"1234567890123456789012345678901234567890", true},
		{"12345678901234567890123456789012345678901", false},
	} {
		if got := ValidLotNumber(tc.in); got != tc.ok {
			t.Errorf("ValidLotNumber(%q) = %v", tc.in, got)
		}
	}
}

// honeyFixture is the share fixture with two completed harvests of the
// owner, a draft, and a completed harvest of the other owner.
type honeyFixture struct {
	*shareFixture
	first, second, draft, foreign Harvest
	hive2                         Hive
}

// completedHarvest runs a harvest of hives at apiary on date to the end.
func (f *shareFixture) completedHarvest(t *testing.T, actor Actor, apiary string, date time.Time, weight float64, hives ...string) Harvest {
	t.Helper()
	ctx := context.Background()
	in := HarvestInput{ApiaryID: apiary, Date: date}
	for _, h := range hives {
		in.Hives = append(in.Hives, HarvestHiveInput{HiveID: h, FramesTaken: 4})
	}
	h, err := f.s.CreateHarvest(ctx, actor, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.SetHarvestWeight(ctx, actor, h.ID, weight, "kg"); err != nil {
		t.Fatal(err)
	}
	if h, err = f.s.FinalizeHarvest(ctx, actor, h.ID); err != nil {
		t.Fatal(err)
	}
	return h
}

func newHoneyFixture(t *testing.T) *honeyFixture {
	t.Helper()
	ctx := context.Background()
	f := &honeyFixture{shareFixture: newShareFixture(t)}
	var err error
	if f.hive2, err = f.s.CreateHive(ctx, f.owner, Hive{ApiaryID: f.a.ID, Name: "Volk 2"}); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 6, 20, 8, 0, 0, 0, time.UTC)
	f.first = f.completedHarvest(t, f.owner, f.a.ID, day, 20, f.hive.ID)
	f.second = f.completedHarvest(t, f.owner, f.a.ID, day.AddDate(0, 0, 1), 15, f.hive2.ID)
	if f.draft, err = f.s.CreateHarvest(ctx, f.owner, HarvestInput{ApiaryID: f.a.ID, Date: day,
		Hives: []HarvestHiveInput{{HiveID: f.hive.ID, FramesTaken: 2}}}); err != nil {
		t.Fatal(err)
	}
	foreignHive, err := f.s.CreateHive(ctx, f.otherOwner, Hive{ApiaryID: f.other.ID, Name: "Waldvolk"})
	if err != nil {
		t.Fatal(err)
	}
	f.foreign = f.completedHarvest(t, f.otherOwner, f.other.ID, day, 5, foreignHive.ID)
	return f
}

// newLot is a lot of 35 kg Frühtracht.
func newLot(number string) HoneyLot {
	return HoneyLot{LotNumber: number, HoneyType: "Frühtracht", HarvestDate: time.Date(2026, 6, 21, 0, 0, 0, 0, time.UTC), QuantityKg: 35}
}

func honeyErr(err error, conflict bool) bool {
	var he *HoneyError
	return errors.As(err, &he) && he.Conflict == conflict
}

// TestHoneyLots: a lot from two own completed harvests marks them; a
// draft, a harvest of another keeper (also for a helper who reaches the
// apiary) and one in another lot are refused alike; a lot number once per
// person.
func TestHoneyLots(t *testing.T) {
	ctx := context.Background()
	f := newHoneyFixture(t)
	s := f.s
	lot, err := s.CreateHoneyLot(ctx, f.owner, newLot("2026-FT-01"), []string{f.first.ID, f.second.ID, f.first.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(lot.Harvests) != 2 || lot.Harvests[0].ID != f.first.ID || lot.Harvests[0].ApiaryName != "Garten" || lot.Closed || lot.Ack != nil {
		t.Fatalf("lot: %+v", lot)
	}
	h, err := s.Harvest(ctx, f.owner, f.first.ID)
	if err != nil || h.HoneyLotID == nil || *h.HoneyLotID != lot.ID || h.HoneyLotNumber == nil || *h.HoneyLotNumber != "2026-FT-01" {
		t.Fatalf("harvest in the lot: %+v, %v", h, err)
	}
	for _, tc := range []struct {
		name  string
		actor Actor
		ids   []string
	}{
		{"draft", f.owner, []string{f.draft.ID}},
		{"of another keeper", f.owner, []string{f.foreign.ID}},
		{"in another lot", f.owner, []string{f.first.ID}},
		{"unknown", f.owner, []string{NewUUID()}},
		{"helper of the apiary", f.editor, []string{f.first.ID}},
	} {
		if _, err := s.CreateHoneyLot(ctx, tc.actor, newLot("X-"+tc.name[:3]), tc.ids); err != errLotHarvests {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	if _, err := s.CreateHoneyLot(ctx, f.owner, newLot("2026-FT-01"), nil); !honeyErr(err, true) {
		t.Errorf("same lot number: %v", err)
	}
	if _, err := s.CreateHoneyLot(ctx, f.otherOwner, newLot("2026-FT-01"), nil); err != nil {
		t.Errorf("same lot number of another person: %v", err)
	}
	for _, a := range []Actor{f.editor, f.viewer, f.otherOwner} {
		if _, err := s.HoneyLot(ctx, a, lot.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("lot for %s: %v", a.Sub, err)
		}
		if _, err := s.UpdateHoneyLot(ctx, a, lot.ID, nil, func(l *HoneyLot) error { l.Notes = ref("x"); return nil }); !errors.Is(err, ErrNotFound) {
			t.Errorf("change for %s: %v", a.Sub, err)
		}
		if err := s.DeleteHoneyLot(ctx, a, lot.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("delete for %s: %v", a.Sub, err)
		}
	}
	// A harvest leaves the lot and is free again; the lot keeps its number.
	if lot, err = s.UpdateHoneyLot(ctx, f.owner, lot.ID, []string{f.second.ID}, func(l *HoneyLot) error { l.Closed = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if len(lot.Harvests) != 1 || !lot.Closed {
		t.Fatalf("changed lot: %+v", lot)
	}
	if h, _ := s.Harvest(ctx, f.owner, f.first.ID); h.HoneyLotID != nil {
		t.Fatalf("harvest left the lot: %+v", h)
	}
	list, err := s.HoneyLots(ctx, f.owner, HoneyLotFilter{})
	if err != nil || len(list) != 0 {
		t.Fatalf("open lots: %+v, %v", list, err)
	}
	for _, tc := range []struct {
		f    HoneyLotFilter
		want int
	}{{HoneyLotFilter{IncludeClosed: true}, 1}, {HoneyLotFilter{LotNumber: "2026-FT-01"}, 1}, {HoneyLotFilter{LotNumber: "2026-FT-02"}, 0}} {
		if list, err := s.HoneyLots(ctx, f.owner, tc.f); err != nil || len(list) != tc.want {
			t.Errorf("%+v: %d lots, %v", tc.f, len(list), err)
		}
	}
	// Deleting a lot without fillings frees its harvests.
	if err := s.DeleteHoneyLot(ctx, f.owner, lot.ID); err != nil {
		t.Fatal(err)
	}
	if h, _ := s.Harvest(ctx, f.owner, f.second.ID); h.HoneyLotID != nil {
		t.Fatalf("harvest of a deleted lot: %+v", h)
	}
	if n := foreignKeyCheck(t, s); n != 0 {
		t.Fatalf("foreign_key_check: %d rows", n)
	}
}

// TestSuggestLotNumber: the year of the harvest in the time zone of the
// club, the code of the honey type, the next running number.
func TestSuggestLotNumber(t *testing.T) {
	ctx := context.Background()
	f := newHoneyFixture(t)
	s := f.s
	june := time.Date(2026, 6, 20, 8, 0, 0, 0, time.UTC)
	n, err := s.SuggestLotNumber(ctx, f.owner, "Frühtracht", june)
	if err != nil || n != "2026-FT-01" {
		t.Fatalf("first: %s, %v", n, err)
	}
	if _, err := s.CreateHoneyLot(ctx, f.owner, newLot(n), nil); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		actor     Actor
		honeyType string
		date      time.Time
		want      string
	}{
		{f.owner, "Frühtracht", june, "2026-FT-02"},
		{f.otherOwner, "Frühtracht", june, "2026-FT-01"},
		{f.owner, "Akazie", june, "2026-AK-01"},
		// 00:30 in Berlin on New Year's Day is still 2026 in UTC.
		{f.owner, "Frühtracht", time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC), "2027-FT-01"},
	} {
		if got, err := s.SuggestLotNumber(ctx, tc.actor, tc.honeyType, tc.date); err != nil || got != tc.want {
			t.Errorf("%s %s %s: %s, %v", tc.actor.Sub, tc.honeyType, tc.date, got, err)
		}
	}
}

// fillingFixture is a lot of the two harvests and a jar type of 500 g with
// a jar (enough stock), a lid (5 in stock) and an archived label.
type fillingFixture struct {
	*honeyFixture
	lot                HoneyLot
	jar                JarType
	glass, lid, label  StockItem
	fillDate, bestDate time.Time
}

func (f *fillingFixture) item(t *testing.T, name, category string, stock float64) StockItem {
	t.Helper()
	ctx := context.Background()
	it, err := f.s.CreateStockItem(ctx, f.owner, NewStockItem{StockItem: StockItem{Name: name, Category: category, Unit: "pcs"}})
	if err != nil {
		t.Fatal(err)
	}
	if stock > 0 {
		if _, err := f.s.CreateStockMovement(ctx, f.owner, it.ID, StockMovement{Type: MovementPurchase, Quantity: stock, Date: f.fillDate}); err != nil {
			t.Fatal(err)
		}
	}
	return it
}

func newFillingFixture(t *testing.T) *fillingFixture {
	t.Helper()
	ctx := context.Background()
	f := &fillingFixture{honeyFixture: newHoneyFixture(t)}
	f.fillDate = time.Date(2026, 7, 1, 9, 0, 0, 0, time.UTC)
	f.bestDate = DefaultBestBefore(f.fillDate)
	var err error
	if f.lot, err = f.s.CreateHoneyLot(ctx, f.owner, newLot("2026-FT-01"), []string{f.first.ID, f.second.ID}); err != nil {
		t.Fatal(err)
	}
	f.glass = f.item(t, "Glas 500 g", "PACKAGING", 100)
	f.lid = f.item(t, "Deckel", "PACKAGING", 5)
	f.label = f.item(t, "Etikett", "OTHER", 0)
	if f.jar, err = f.s.CreateJarType(ctx, f.owner, JarType{Name: "DIB 500 g", FillWeightG: 500, Parts: []JarTypePart{
		{ItemID: f.glass.ID, Quantity: 1}, {ItemID: f.lid.ID, Quantity: 1}, {ItemID: f.label.ID, Quantity: 2},
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.UpdateStockItem(ctx, f.owner, f.label.ID, StockItemChange{Archived: ref(true)}); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fillingFixture) fill(jars int) (HoneyLot, []StockWarning, error) {
	return f.s.CreateFillings(context.Background(), f.owner, f.lot.ID, FillingInput{Date: f.fillDate, BestBefore: f.bestDate,
		Lines: []FillingLine{{JarTypeID: f.jar.ID, JarCount: jars}}})
}

// TestFillings: 10 jars of 500 g book +10 jars under the lot number with
// the best-before date on new finished goods and the parts out; a part
// short of stock is a warning, an archived one is skipped.
func TestFillings(t *testing.T) {
	ctx := context.Background()
	f := newFillingFixture(t)
	s := f.s
	lot, warnings, err := f.fill(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(lot.Fillings) != 1 || lot.FilledKg() != 5 || lot.Fillings[0].JarTypeName != "DIB 500 g" {
		t.Fatalf("lot after filling: %+v", lot)
	}
	if len(warnings) != 1 || warnings[0].ItemID != f.lid.ID || warnings[0].Needed != 10 || warnings[0].Available != 5 {
		t.Fatalf("warnings: %+v", warnings)
	}
	product, err := ownItem(ctx, s.db, f.owner, lot.Fillings[0].ProductItemID)
	if err != nil {
		t.Fatal(err)
	}
	if product.Category != CategoryHoney || product.Unit != "pcs" || product.Name != "Frühtracht · DIB 500 g" || product.Quantity != 10 ||
		product.JarTypeID == nil || *product.JarTypeID != f.jar.ID || product.HoneyType == nil || *product.HoneyType != "Frühtracht" {
		t.Fatalf("finished goods: %+v", product)
	}
	lots, err := s.StockLots(ctx, f.owner, product.ID)
	if err != nil || len(lots) != 1 || lots[0].LotNumber != "2026-FT-01" || lots[0].ExpiryDate == nil || !lots[0].ExpiryDate.Equal(f.bestDate) {
		t.Fatalf("lots of the finished goods: %+v, %v", lots, err)
	}
	moves, err := s.StockMovements(ctx, f.owner, product.ID)
	if err != nil || len(moves) != 1 || moves[0].Type != MovementProduction || moves[0].FillingID == nil || *moves[0].FillingID != lot.Fillings[0].ID ||
		moves[0].CreatedBySub == nil || *moves[0].CreatedBySub != f.owner.Sub {
		t.Fatalf("movements of the finished goods: %+v, %v", moves, err)
	}
	for _, tc := range []struct {
		item StockItem
		want float64
	}{{f.glass, 90}, {f.lid, -5}, {f.label, 0}} {
		it, _ := ownItem(ctx, s.db, f.owner, tc.item.ID)
		if it.Quantity != tc.want {
			t.Errorf("%s: %v, want %v", it.Name, it.Quantity, tc.want)
		}
	}
	// A second filling books on the same finished goods; archived, they come
	// back.
	if _, err := s.UpdateStockItem(ctx, f.owner, product.ID, StockItemChange{Archived: ref(true)}); err != nil {
		t.Fatal(err)
	}
	if lot, _, err = f.fill(2); err != nil {
		t.Fatal(err)
	}
	if again, _ := ownItem(ctx, s.db, f.owner, product.ID); again.Archived || again.Quantity != 12 || lot.Fillings[1].ProductItemID != product.ID {
		t.Fatalf("second filling: %+v, %+v", again, lot.Fillings)
	}
	if n := foreignKeyCheck(t, s); n != 0 {
		t.Fatalf("foreign_key_check: %d rows", n)
	}
}

// TestFillingRefused: honey over the quantity with tolerance, a
// best-before date not after the filling, a closed lot, a jar type of
// another person or archived, the same jar type twice.
func TestFillingRefused(t *testing.T) {
	ctx := context.Background()
	f := newFillingFixture(t)
	// 35 kg × 1.03 = 36.05 kg: 72 jars are 36 kg, 73 are 36.5 kg.
	if _, _, err := f.fill(73); err != errNotEnoughHoney {
		t.Errorf("too much honey: %v", err)
	}
	if _, _, err := f.fill(72); err != nil {
		t.Fatalf("within the tolerance: %v", err)
	}
	f2 := newFillingFixture(t)
	other, err := f2.s.CreateJarType(ctx, f2.otherOwner, JarType{Name: "Fremd", FillWeightG: 250})
	if err != nil {
		t.Fatal(err)
	}
	archived, err := f2.s.CreateJarType(ctx, f2.owner, JarType{Name: "Alt", FillWeightG: 250})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f2.s.UpdateJarType(ctx, f2.owner, archived.ID, nil, func(j *JarType) error { j.Archived = true; return nil }); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		in   FillingInput
		want error
	}{
		{"best-before on the day", FillingInput{Date: f2.fillDate, BestBefore: f2.fillDate, Lines: []FillingLine{{f2.jar.ID, 1}}}, errBestBefore},
		{"jar type of another person", FillingInput{Date: f2.fillDate, BestBefore: f2.bestDate, Lines: []FillingLine{{other.ID, 1}}}, errUnknownJarType},
		{"archived jar type", FillingInput{Date: f2.fillDate, BestBefore: f2.bestDate, Lines: []FillingLine{{archived.ID, 1}}}, errUnknownJarType},
		{"twice", FillingInput{Date: f2.fillDate, BestBefore: f2.bestDate, Lines: []FillingLine{{f2.jar.ID, 1}, {f2.jar.ID, 1}}}, errJarTypeTwice},
	} {
		if _, _, err := f2.s.CreateFillings(ctx, f2.owner, f2.lot.ID, tc.in); err != tc.want {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	if _, _, err := f2.s.CreateFillings(ctx, f2.editor, f2.lot.ID, FillingInput{Date: f2.fillDate, BestBefore: f2.bestDate,
		Lines: []FillingLine{{f2.jar.ID, 1}}}); !errors.Is(err, ErrNotFound) {
		t.Errorf("filling by a helper: %v", err)
	}
	if _, err := f2.s.UpdateHoneyLot(ctx, f2.owner, f2.lot.ID, nil, func(l *HoneyLot) error { l.Closed = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f2.fill(1); err != errLotClosed {
		t.Errorf("closed lot: %v", err)
	}
	if n := countRows(t, f2.s, "honey_fillings"); n != 0 {
		t.Errorf("%d fillings after refusals", n)
	}
}

func countRows(t *testing.T, s *Store, table string) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestWithdrawalAck: a lot with a withdrawal conflict is filled only after
// its confirmation; a new list of harvests takes it back.
func TestWithdrawalAck(t *testing.T) {
	ctx := context.Background()
	f := newFillingFixture(t)
	s := f.s
	product, err := s.CreateTreatmentProduct(ctx, f.owner, TreatmentProduct{Name: "Mittel 7", PhysicalForm: "LIQUID", WithdrawalPeriodDays: ref(7)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAction(ctx, f.owner, treatment(f.hive.ID, f.first.Date.AddDate(0, 0, -3), Treatment{ProductID: &product.ID, Unit: "ml"})); err != nil {
		t.Fatal(err)
	}
	lot, err := s.HoneyLot(ctx, f.owner, f.lot.ID)
	if err != nil || len(lot.Conflicts) != 1 || !lot.NeedsAck() {
		t.Fatalf("lot with a conflict: %+v, %v", lot.Conflicts, err)
	}
	if _, _, err := f.fill(1); err != ErrWithdrawalUnconfirmed {
		t.Fatalf("filling without confirmation: %v", err)
	}
	*f.now = f.now.Add(time.Hour)
	if lot, err = s.ConfirmWithdrawal(ctx, f.owner, f.lot.ID, "Rückstandsanalyse liegt vor"); err != nil {
		t.Fatal(err)
	}
	if lot.Ack == nil || !lot.Ack.At.Equal(*f.now) || lot.Ack.Note != "Rückstandsanalyse liegt vor" || lot.Ack.BySub == nil ||
		*lot.Ack.BySub != f.owner.Sub || lot.NeedsAck() {
		t.Fatalf("confirmation: %+v", lot.Ack)
	}
	if _, err := s.ConfirmWithdrawal(ctx, f.editor, f.lot.ID, "x"); !errors.Is(err, ErrNotFound) {
		t.Errorf("confirmation by a helper: %v", err)
	}
	// The same harvests keep the confirmation, others take it back.
	if lot, err = s.UpdateHoneyLot(ctx, f.owner, f.lot.ID, []string{f.second.ID, f.first.ID}, func(*HoneyLot) error { return nil }); err != nil || lot.Ack == nil {
		t.Fatalf("same harvests: %+v, %v", lot.Ack, err)
	}
	if lot, err = s.UpdateHoneyLot(ctx, f.owner, f.lot.ID, []string{f.first.ID}, func(*HoneyLot) error { return nil }); err != nil || lot.Ack != nil {
		t.Fatalf("other harvests: %+v, %v", lot.Ack, err)
	}
	if _, _, err := f.fill(1); err != ErrWithdrawalUnconfirmed {
		t.Fatalf("filling after the change: %v", err)
	}
	if _, err = s.ConfirmWithdrawal(ctx, f.owner, f.lot.ID, "geprüft"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.fill(1); err != nil {
		t.Fatalf("filling after a new confirmation: %v", err)
	}
	// Without conflicts there is nothing to confirm.
	plain, err := s.CreateHoneyLot(ctx, f.owner, newLot("2026-FT-02"), []string{f.second.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmWithdrawal(ctx, f.owner, plain.ID, "x"); err != errNoConflicts {
		t.Errorf("confirmation without conflicts: %v", err)
	}
}

// TestDeleteFilling: a filling goes with all its movements while its jars
// are in stock; after one jar of the lot was booked out it stays.
func TestDeleteFilling(t *testing.T) {
	ctx := context.Background()
	f := newFillingFixture(t)
	s := f.s
	lot, _, err := f.fill(10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeleteFilling(ctx, f.editor, lot.Fillings[0].ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("delete by a helper: %v", err)
	}
	if lot, err = s.DeleteFilling(ctx, f.owner, lot.Fillings[0].ID); err != nil || len(lot.Fillings) != 0 {
		t.Fatalf("delete: %+v, %v", lot.Fillings, err)
	}
	if n := countRows(t, s, "stock_movements WHERE filling_id IS NOT NULL"); n != 0 {
		t.Fatalf("%d movements of the filling left", n)
	}
	if it, _ := ownItem(ctx, s.db, f.owner, f.glass.ID); it.Quantity != 100 {
		t.Fatalf("glasses back: %v", it.Quantity)
	}
	if lot, _, err = f.fill(10); err != nil {
		t.Fatal(err)
	}
	product := lot.Fillings[0].ProductItemID
	if _, err := s.CreateStockMovement(ctx, f.owner, product, StockMovement{Type: MovementConsumption, Quantity: 1, Date: f.fillDate,
		LotNumber: ref("2026-FT-01")}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DeleteFilling(ctx, f.owner, lot.Fillings[0].ID); !honeyErr(err, true) {
		t.Fatalf("delete after a jar was booked out: %v", err)
	}
}

// TestHoneyLocks: once jars were filled, lot number and honey type of the
// lot, the fill weight of the jar type and the harvests stay; neither is
// deleted; the quantity keeps the honey filled.
func TestHoneyLocks(t *testing.T) {
	ctx := context.Background()
	f := newFillingFixture(t)
	s := f.s
	// Before a filling all of it changes.
	if _, err := s.UpdateHoneyLot(ctx, f.owner, f.lot.ID, nil, func(l *HoneyLot) error { l.HoneyType = "Sommertracht"; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateHoneyLot(ctx, f.owner, f.lot.ID, nil, func(l *HoneyLot) error { l.HoneyType = "Frühtracht"; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.fill(20); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		change func(*HoneyLot) error
		want   error
	}{
		{"lot number", func(l *HoneyLot) error { l.LotNumber = "2026-FT-09"; return nil }, errLotNumberFixed},
		{"honey type", func(l *HoneyLot) error { l.HoneyType = "Sommertracht"; return nil }, errHoneyTypeFixed},
		// 10 kg filled: 9.7 kg × 1.03 < 10 kg.
		{"quantity", func(l *HoneyLot) error { l.QuantityKg = 9.7; return nil }, errLotQuantity},
	} {
		if _, err := s.UpdateHoneyLot(ctx, f.owner, f.lot.ID, nil, tc.change); err != tc.want {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	if _, err := s.UpdateHoneyLot(ctx, f.owner, f.lot.ID, nil, func(l *HoneyLot) error { l.QuantityKg = 9.71; l.Notes = ref("Eimer 2"); return nil }); err != nil {
		t.Errorf("quantity within the tolerance: %v", err)
	}
	if err := s.DeleteHoneyLot(ctx, f.owner, f.lot.ID); err != errLotFilled {
		t.Errorf("delete lot: %v", err)
	}
	if _, err := s.UpdateJarType(ctx, f.owner, f.jar.ID, nil, func(j *JarType) error { j.FillWeightG = 250; return nil }); err != errFillWeightFixed {
		t.Errorf("fill weight: %v", err)
	}
	if err := s.DeleteJarType(ctx, f.owner, f.jar.ID); err != errJarTypeUsed {
		t.Errorf("delete jar type: %v", err)
	}
	if _, err := s.ReopenHarvest(ctx, f.owner, f.first.ID); err != errHarvestInLot {
		t.Errorf("reopen harvest: %v", err)
	}
	if _, err := s.ReopenHarvest(ctx, f.editor, f.first.ID); err != errHarvestInLot {
		t.Errorf("reopen harvest by a helper: %v", err)
	}
	// Archive and rename still work; the finished goods follow the name.
	j, err := s.UpdateJarType(ctx, f.owner, f.jar.ID, nil, func(j *JarType) error { j.Name = "Glas 500"; j.Archived = true; return nil })
	if err != nil || !j.Archived || !j.InUse {
		t.Fatalf("archive and rename: %+v, %v", j, err)
	}
	items, err := s.StockItems(ctx, f.owner, false, CategoryHoney)
	if err != nil || len(items) != 1 || items[0].Name != "Frühtracht · Glas 500" {
		t.Fatalf("finished goods after rename: %+v, %v", items, err)
	}
	if _, err := s.UpdateJarType(ctx, f.owner, f.jar.ID, nil, func(j *JarType) error { j.Name = "Deckel"; return nil }); err != nil {
		t.Errorf("a jar type named like an item: %v", err)
	}
	f.item(t, "Frühtracht · Klein", "OTHER", 0)
	if _, err := s.UpdateJarType(ctx, f.owner, f.jar.ID, nil, func(j *JarType) error { j.Name = "Klein"; return nil }); !errors.Is(err, ErrStockItemTaken) {
		t.Errorf("finished goods named like another item: %v", err)
	}
}

// TestJarTypes: parts are own items of PACKAGING, SUPPLIES or OTHER that
// are not archived, each once; a name once per person; an unused jar type
// goes with its parts.
func TestJarTypes(t *testing.T) {
	ctx := context.Background()
	f := newFillingFixture(t)
	s := f.s
	feed, err := s.CreateStockItem(ctx, f.owner, NewStockItem{StockItem: StockItem{Name: "Sirup", Category: CategoryFeed, Unit: "g"}})
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := s.CreateStockItem(ctx, f.otherOwner, NewStockItem{StockItem: StockItem{Name: "Fremdglas", Category: "PACKAGING", Unit: "pcs"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		parts []JarTypePart
		want  error
	}{
		{"feed", []JarTypePart{{ItemID: feed.ID, Quantity: 1}}, errJarTypeParts},
		{"of another person", []JarTypePart{{ItemID: foreign.ID, Quantity: 1}}, errJarTypeParts},
		{"archived", []JarTypePart{{ItemID: f.label.ID, Quantity: 1}}, errJarTypeParts},
		{"unknown", []JarTypePart{{ItemID: NewUUID(), Quantity: 1}}, errJarTypeParts},
		{"twice", []JarTypePart{{ItemID: f.glass.ID, Quantity: 1}, {ItemID: f.glass.ID, Quantity: 2}}, errPartTwice},
	} {
		if _, err := s.CreateJarType(ctx, f.owner, JarType{Name: "Neu " + tc.name, FillWeightG: 250, Parts: tc.parts}); err != tc.want {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	if _, err := s.CreateJarType(ctx, f.owner, JarType{Name: "DIB 500 g", FillWeightG: 250}); err != errJarTypeTaken {
		t.Errorf("same name: %v", err)
	}
	if _, err := s.CreateJarType(ctx, f.otherOwner, JarType{Name: "DIB 500 g", FillWeightG: 250}); err != nil {
		t.Errorf("same name of another person: %v", err)
	}
	small, err := s.CreateJarType(ctx, f.owner, JarType{Name: "250 g", FillWeightG: 250, Parts: []JarTypePart{{ItemID: f.lid.ID, Quantity: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if small, err = s.UpdateJarType(ctx, f.owner, small.ID, []JarTypePart{{ItemID: f.glass.ID, Quantity: 1.5}}, func(j *JarType) error {
		j.FillWeightG = 300
		return nil
	}); err != nil || small.FillWeightG != 300 || len(small.Parts) != 1 || small.Parts[0].ItemID != f.glass.ID || small.Parts[0].Unit != "pcs" {
		t.Fatalf("change: %+v, %v", small, err)
	}
	list, err := s.JarTypes(ctx, f.owner)
	if err != nil || len(list) != 2 || list[0].ID != f.jar.ID || len(list[0].Parts) != 3 || list[0].Parts[1].ItemName != "Etikett" ||
		!list[0].Parts[1].ItemArchived {
		t.Fatalf("jar types: %+v, %v", list, err)
	}
	// An item of a jar type is not deleted.
	if err := s.DeleteStockItem(ctx, f.owner, f.label.ID); !errors.Is(err, ErrStockItemLinked) {
		t.Errorf("delete a part: %v", err)
	}
	for _, a := range []Actor{f.editor, f.otherOwner} {
		if err := s.DeleteJarType(ctx, a, small.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("delete by %s: %v", a.Sub, err)
		}
	}
	if err := s.DeleteJarType(ctx, f.owner, small.ID); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, s, "jar_type_parts"); n != 3 {
		t.Errorf("%d parts left, want 3", n)
	}
}

// TestHoneyStockRules: finished goods come from fillings; by hand only an
// ADJUSTMENT or CONSUMPTION under a lot of the item in stock; the category
// stays HONEY.
func TestHoneyStockRules(t *testing.T) {
	ctx := context.Background()
	f := newFillingFixture(t)
	s := f.s
	lot, _, err := f.fill(10)
	if err != nil {
		t.Fatal(err)
	}
	product := lot.Fillings[0].ProductItemID
	var stockErr *StockError
	if _, err := s.CreateStockItem(ctx, f.owner, NewStockItem{StockItem: StockItem{Name: "Honig", Category: CategoryHoney, Unit: "pcs"}}); err != errHoneyItem {
		t.Errorf("create HONEY: %v", err)
	}
	for _, tc := range []struct {
		name string
		m    StockMovement
		want error
	}{
		{"purchase", StockMovement{Type: MovementPurchase, Quantity: 1, LotNumber: ref("2026-FT-01")}, errHoneyPurchase},
		{"without lot", StockMovement{Type: MovementAdjustment, Quantity: -1}, errHoneyLot},
		{"other lot", StockMovement{Type: MovementAdjustment, Quantity: -1, LotNumber: ref("2026-FT-02")}, errHoneyLot},
	} {
		tc.m.Date = f.fillDate
		if _, err := s.CreateStockMovement(ctx, f.owner, product, tc.m); err != tc.want {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	for _, m := range []StockMovement{
		{Type: MovementAdjustment, Quantity: -2, LotNumber: ref("2026-FT-01"), Date: f.fillDate},
		{Type: MovementConsumption, Quantity: 1, LotNumber: ref("2026-FT-01"), Date: f.fillDate},
	} {
		if _, err := s.CreateStockMovement(ctx, f.owner, product, m); err != nil {
			t.Errorf("%s: %v", m.Type, err)
		}
	}
	if it, _ := ownItem(ctx, s.db, f.owner, product); it.Quantity != 7 {
		t.Errorf("jars left: %v", it.Quantity)
	}
	if _, err := s.UpdateStockItem(ctx, f.owner, product, StockItemChange{Category: ref("OTHER")}); err != errHoneyCategory {
		t.Errorf("HONEY to OTHER: %v", err)
	}
	if _, err := s.UpdateStockItem(ctx, f.owner, product, StockItemChange{Category: ref(CategoryHoney), Name: ref("Frühtracht 500")}); err != nil {
		t.Errorf("HONEY stays HONEY: %v", err)
	}
	if _, err := s.UpdateStockItem(ctx, f.owner, f.glass.ID, StockItemChange{Category: ref(CategoryHoney)}); !errors.As(err, &stockErr) {
		t.Errorf("PACKAGING to HONEY: %v", err)
	}
	if err := s.DeleteStockItem(ctx, f.owner, product); !errors.Is(err, ErrStockItemUsed) {
		t.Errorf("delete finished goods: %v", err)
	}
}

// TestTrace: harvests with their apiary, hives with the copy of their
// names, treatments of the 365 days up to the day of each harvest with
// their conflict, a hive deleted for good without treatments, fillings
// with the jars left.
func TestTrace(t *testing.T) {
	ctx := context.Background()
	f := newFillingFixture(t)
	s := f.s
	p7, err := s.CreateTreatmentProduct(ctx, f.owner, TreatmentProduct{Name: "Mittel 7", PhysicalForm: "LIQUID", WithdrawalPeriodDays: ref(7)})
	if err != nil {
		t.Fatal(err)
	}
	day := f.first.Date // 2026-06-20
	for _, a := range []Action{
		treatment(f.hive.ID, day.AddDate(0, 0, -3), Treatment{ProductID: &p7.ID, Unit: "ml"}),         // conflict
		treatment(f.hive.ID, day.AddDate(0, 0, -30), Treatment{ProductID: &p7.ID, Unit: "ml"}),        // in the window
		treatment(f.hive.ID, day.AddDate(0, 0, -365), Treatment{Product: "Ameisensäure", Unit: "ml"}), // first day of the window
		treatment(f.hive.ID, day.AddDate(0, 0, -366), Treatment{Product: "Alt", Unit: "ml"}),          // before
		treatment(f.hive.ID, day.AddDate(0, 0, 1), Treatment{Product: "Später", Unit: "ml"}),          // after
		treatment(f.hive2.ID, day.AddDate(0, 0, -2), Treatment{Product: "Weg", Unit: "ml"}),           // hive deleted
	} {
		if _, err := s.CreateAction(ctx, f.owner, a); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.ConfirmWithdrawal(ctx, f.owner, f.lot.ID, "geprüft"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.fill(4); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteHive(ctx, f.owner, f.hive2.ID); err != nil {
		t.Fatal(err)
	}
	tr, err := s.Trace(ctx, f.owner, f.lot.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.Harvests) != 2 || tr.Harvests[0].ApiaryName != "Garten" || len(tr.Harvests[0].Hives) != 1 || len(tr.Harvests[1].Hives) != 1 {
		t.Fatalf("harvests: %+v", tr.Harvests)
	}
	hive := tr.Harvests[0].Hives[0]
	if hive.HiveID == nil || hive.HiveName != "Volk" || hive.FramesTaken != 4 || hive.HoneyAmount == nil || *hive.HoneyAmount != 20 {
		t.Fatalf("hive: %+v", hive)
	}
	var got []string
	for _, tt := range hive.Treatments {
		got = append(got, tt.Product)
	}
	if !slices.Equal(got, []string{"Ameisensäure", "Mittel 7", "Mittel 7"}) {
		t.Fatalf("treatments in the window: %v", got)
	}
	if c := hive.Treatments[2]; !c.Conflict || c.WithdrawalUntil == nil || c.WithdrawalPeriodDays == nil || *c.WithdrawalPeriodDays != 7 {
		t.Errorf("treatment in conflict: %+v", c)
	}
	if c := hive.Treatments[1]; c.Conflict || c.WithdrawalUntil == nil {
		t.Errorf("treatment before the period: %+v", c)
	}
	if c := hive.Treatments[0]; c.Conflict || c.WithdrawalUntil != nil {
		t.Errorf("treatment without a period: %+v", c)
	}
	gone := tr.Harvests[1].Hives[0]
	if gone.HiveID != nil || gone.HiveName != "Volk 2" || len(gone.Treatments) != 0 {
		t.Errorf("deleted hive: %+v", gone)
	}
	if len(tr.Fillings) != 1 || tr.Fillings[0].JarCount != 4 || tr.Fillings[0].StockLeft != 4 {
		t.Errorf("fillings: %+v", tr.Fillings)
	}
	if _, err := s.Trace(ctx, f.editor, f.lot.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("trace for a helper: %v", err)
	}
	if TraceWindowDays != 365 {
		t.Errorf("TraceWindowDays = %d", TraceWindowDays)
	}
}

// TestEraseHoney: /vos/erase takes lots, fillings, jar types and finished
// goods of the keeper; the apiary going first leaves the lot without its
// harvests. Others keep theirs.
func TestEraseHoney(t *testing.T) {
	ctx := context.Background()
	f := newFillingFixture(t)
	s := f.s
	if _, _, err := f.fill(3); err != nil {
		t.Fatal(err)
	}
	theirs, err := s.CreateJarType(ctx, f.otherOwner, JarType{Name: "Fremd", FillWeightG: 250})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateHoneyLot(ctx, f.otherOwner, newLot("W-1"), []string{f.foreign.ID}); err != nil {
		t.Fatal(err)
	}
	// An apiary deleted first leaves the lot without its harvests (R4).
	if _, err := s.DeleteApiary(ctx, f.owner, f.a.ID); err != nil {
		t.Fatal(err)
	}
	lot, err := s.HoneyLot(ctx, f.owner, f.lot.ID)
	if err != nil || len(lot.Harvests) != 0 || len(lot.Fillings) != 1 {
		t.Fatalf("lot without its apiary: %+v, %v", lot, err)
	}
	if err := s.Erase(ctx, f.owner.Sub); err != nil {
		t.Fatal(err)
	}
	for table, want := range map[string]int{"honey_lots": 1, "honey_fillings": 0, "jar_types": 1, "jar_type_parts": 0,
		"stock_items WHERE owner_sub = 'o'": 0, "stock_movements WHERE filling_id IS NOT NULL": 0} {
		if n := countRows(t, s, table); n != want {
			t.Errorf("%s: %d rows, want %d", table, n, want)
		}
	}
	if list, err := s.JarTypes(ctx, f.otherOwner); err != nil || len(list) != 1 || list[0].ID != theirs.ID {
		t.Errorf("jar types of another person: %+v, %v", list, err)
	}
	if n := foreignKeyCheck(t, s); n != 0 {
		t.Fatalf("foreign_key_check: %d rows", n)
	}
	ex, err := s.Export(ctx, f.owner.Sub)
	if err != nil || len(ex.HoneyLots) != 0 || len(ex.JarTypes) != 0 {
		t.Fatalf("export after erase: %+v, %v", ex, err)
	}
}

// TestMigration0015 runs migration 0015 on a database of stage 3b
// (version 14) with a completed harvest and stock: every row stays, the
// foreign keys hold, a second start changes nothing, and the old harvest
// goes into a lot.
func TestMigration0015(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "imkerei.db")
	old := fstest.MapFS{}
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	names = slices.DeleteFunc(names, func(n string) bool { return n >= "migrations/0015" })
	if len(names) != 14 {
		t.Fatalf("migrations 1 to 14: %v", names)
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
		apiary  = "00000000-0000-4000-8000-000000000001"
		hive    = "00000000-0000-4000-8000-000000000003"
		harvest = "00000000-0000-4000-8000-000000000020"
		item    = "00000000-0000-4000-8000-000000000030"
	)
	for _, q := range []string{
		`INSERT INTO apiaries VALUES ('` + apiary + `', 'sub-a', 'Garten', 'Chemnitz', 50.83, 12.92, 'data_driven', '2026-10-01T10:00:00.000Z', '2026-10-02T10:00:00.000Z')`,
		`INSERT INTO hives VALUES ('` + hive + `', '` + apiary + `', 'Volk 1', 'sanft', '2026-04-15T00:00:00.000Z', 'ACTIVE', 0, 2, '{}', '2026-10-01T10:00:00.000Z', '2026-10-01T10:00:00.000Z', NULL)`,
		`INSERT INTO harvests VALUES ('` + harvest + `', '` + apiary + `', '2026-07-01T08:00:00.000Z', 'COMPLETED', 12, 'kg', 'Linde', 17.5, NULL, '2026-07-01T08:00:00.000Z', '2026-07-01T09:00:00.000Z')`,
		`INSERT INTO harvest_hives VALUES ('00000000-0000-4000-8000-000000000021', '` + harvest + `', '` + hive + `', 'Volk 1', 4, 12, 'kg', 100)`,
		`INSERT INTO stock_items VALUES ('` + item + `', 'sub-a', 'Deckel', 'PACKAGING', 'pcs', NULL, NULL, NULL, NULL, 0, '2026-10-01T10:00:00.000Z', '2026-10-01T10:00:00.000Z', NULL)`,
		`INSERT INTO stock_movements VALUES ('00000000-0000-4000-8000-000000000031', '` + item + `', 'PURCHASE', 100, '2026-09-01T10:00:00.000Z', 'Imkerei-Bedarf', NULL, NULL, 12.5, NULL, NULL, '2026-09-01T10:00:00.000Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	before := &Store{db: db}
	if v := userVersion(t, before); v != 14 {
		t.Fatalf("user_version of the old database = %d", v)
	}
	tables, err := before.Tables(ctx)
	if err != nil {
		t.Fatal(err)
	}
	was := map[string]string{}
	for _, table := range tables {
		was[table] = dump(t, before, table)
	}
	_ = db.Close()

	now := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)
	for range 2 {
		s, err := Open(ctx, path, Options{Now: func() time.Time { return now }})
		if err != nil {
			t.Fatal(err)
		}
		if v := userVersion(t, s); v != latest(t) {
			t.Fatalf("user_version after migration = %d", v)
		}
		for _, table := range tables {
			if got := dump(t, s, table); got != was[table] {
				t.Errorf("%s changed:\n%s\nwas\n%s", table, got, was[table])
			}
		}
		if n := foreignKeyCheck(t, s); n != 0 {
			t.Fatalf("foreign_key_check: %d rows", n)
		}
		_ = s.Close()
	}
	s, err := Open(ctx, path, Options{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	keeper := Actor{Sub: "sub-a"}
	lot, err := s.CreateHoneyLot(ctx, keeper, HoneyLot{LotNumber: "2026-LI-01", HoneyType: "Linde", HarvestDate: time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC),
		QuantityKg: 12}, []string{harvest})
	if err != nil || len(lot.Harvests) != 1 {
		t.Fatalf("lot of the old harvest: %+v, %v", lot, err)
	}
	jar, err := s.CreateJarType(ctx, keeper, JarType{Name: "500 g", FillWeightG: 500, Parts: []JarTypePart{{ItemID: item, Quantity: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.CreateFillings(ctx, keeper, lot.ID, FillingInput{Date: now, BestBefore: DefaultBestBefore(now),
		Lines: []FillingLine{{JarTypeID: jar.ID, JarCount: 5}}}); err != nil {
		t.Fatal(err)
	}
	if n := foreignKeyCheck(t, s); n != 0 {
		t.Fatalf("foreign_key_check after a filling: %d rows", n)
	}
}
