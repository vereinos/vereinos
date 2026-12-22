package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"vereinos.org/vereinos/modules/imkerei/internal/store/storetest"
)

// salesNow is the clock of the sales tests.
var salesNow = time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)

type salesFixture struct {
	s     *Store
	now   time.Time
	owner Actor
	other Actor
	n     int
}

func newSalesFixture(t *testing.T) *salesFixture {
	t.Helper()
	f := &salesFixture{now: salesNow, owner: Actor{Sub: "o"}, other: Actor{Sub: "x"}}
	s, err := Open(context.Background(), storetest.Migrated(t, filepath.Join(t.TempDir(), "imkerei.db")), Options{Now: func() time.Time { return f.now }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	f.s = s
	return f
}

// item inserts an item of owner with a price of 500 cents.
func (f *salesFixture) item(t *testing.T, owner, category, unit, name string) string {
	t.Helper()
	f.n++
	id := fmt.Sprintf("00000000-0000-4000-8000-%012d", f.n)
	if _, err := f.s.db.Exec(`INSERT INTO stock_items (id, owner_sub, name, category, unit, sale_price_cents, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, 500, '2026-10-01T10:00:00.000Z', '2026-10-01T10:00:00.000Z')`, id, owner, name, category, unit); err != nil {
		t.Fatal(err)
	}
	return id
}

// stock books quantity of item under lot (nil: none) with expiry.
func (f *salesFixture) stock(t *testing.T, item string, lot *string, expiry string, quantity float64) {
	t.Helper()
	f.n++
	var exp *string
	if expiry != "" {
		exp = &expiry
	}
	if _, err := f.s.db.Exec(`INSERT INTO stock_movements (id, item_id, type, quantity, date, lot_number, expiry_date, created_at)
		VALUES (?, ?, 'ADJUSTMENT', ?, '2026-09-01T10:00:00.000Z', ?, ?, '2026-09-01T10:00:00.000Z')`,
		fmt.Sprintf("10000000-0000-4000-8000-%012d", f.n), item, quantity, lot, exp); err != nil {
		t.Fatal(err)
	}
}

func (f *salesFixture) lotStock(t *testing.T, item, lot string) float64 {
	t.Helper()
	n, err := lotStock(context.Background(), f.s.db, item, lot)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func sell(item string, quantity float64) SaleInput {
	return SaleInput{Channel: "MARKET", Payment: "CASH", Lines: []SaleLineInput{{ItemID: item, Quantity: quantity}}}
}

type lineWant struct {
	lot      string
	quantity float64
}

func linesOf(x Sale) []lineWant {
	var out []lineWant
	for _, l := range x.Lines {
		lot := ""
		if l.LotNumber != nil {
			lot = *l.LotNumber
		}
		out = append(out, lineWant{lot, l.Quantity})
	}
	return out
}

// TestSaleAllocation: without a lot a line spreads over the lots by
// best-before date, a line per lot; stock short is a warning, booked on
// the last lot or without one (E13).
func TestSaleAllocation(t *testing.T) {
	ctx := context.Background()
	early, late := "L-EARLY", "L-LATE"
	for _, tc := range []struct {
		name      string
		lots      int
		loose     float64
		category  string
		quantity  float64
		lot       *string
		want      []lineWant
		available float64
		warning   bool
		err       error
	}{
		{name: "no lot", lots: 0, quantity: 2, want: []lineWant{{"", 2}}, warning: true},
		{name: "one lot, enough", lots: 1, quantity: 3, want: []lineWant{{late, 3}}},
		{name: "one lot, short", lots: 1, quantity: 7, want: []lineWant{{late, 7}}, warning: true, available: 5},
		{name: "two lots, earliest first", lots: 2, quantity: 6, want: []lineWant{{early, 3}, {late, 3}}},
		{name: "two lots, short", lots: 2, quantity: 10, want: []lineWant{{early, 3}, {late, 7}}, warning: true, available: 8},
		{name: "explicit lot", lots: 2, quantity: 4, lot: &late, want: []lineWant{{late, 4}}},
		{name: "explicit lot, short", lots: 2, quantity: 4, lot: &early, want: []lineWant{{early, 4}}, warning: true, available: 3},
		{name: "unknown lot", lots: 2, quantity: 1, lot: new(string), err: errSaleLot},
		{name: "other without lots", category: "OTHER", loose: 10, quantity: 4, want: []lineWant{{"", 4}}},
		{name: "other, lot and loose", category: "OTHER", lots: 1, loose: 2, quantity: 6, want: []lineWant{{late, 5}, {"", 1}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newSalesFixture(t)
			category := tc.category
			if category == "" {
				category = CategoryHoney
			}
			item := f.item(t, "o", category, "pcs", "Glas")
			if tc.lots >= 1 {
				f.stock(t, item, &late, "2028-01-01T00:00:00.000Z", 5)
			}
			if tc.lots >= 2 {
				f.stock(t, item, &early, "2027-06-01T00:00:00.000Z", 3)
			}
			if tc.loose > 0 {
				f.stock(t, item, nil, "", tc.loose)
			}
			in := sell(item, tc.quantity)
			in.Lines[0].LotNumber = tc.lot
			x, warnings, created, err := f.s.CreateSale(ctx, f.owner, in)
			if tc.err != nil {
				if !errors.Is(err, tc.err) {
					t.Fatalf("err = %v, want %v", err, tc.err)
				}
				return
			}
			if err != nil || !created {
				t.Fatal(created, err)
			}
			if got := linesOf(x); !slices.Equal(got, tc.want) {
				t.Errorf("lines %v, want %v", got, tc.want)
			}
			if tc.warning != (len(warnings) == 1) {
				t.Fatalf("warnings %+v", warnings)
			}
			if tc.warning && (warnings[0].Needed != tc.quantity || warnings[0].Available != tc.available || warnings[0].ItemID != item) {
				t.Errorf("warning %+v", warnings[0])
			}
			// Every line booked a SALE on its lot.
			for _, l := range tc.want {
				if l.lot == "" {
					continue
				}
				var booked float64
				if err := f.s.db.QueryRow(`SELECT COALESCE(sum(m.quantity), 0) FROM stock_movements m JOIN sale_lines sl ON sl.id = m.sale_line_id
					WHERE m.type = 'SALE' AND m.lot_number = ? AND sl.sale_id = ?`, l.lot, x.ID).Scan(&booked); err != nil {
					t.Fatal(err)
				}
				if booked != -l.quantity {
					t.Errorf("lot %s: booked %v", l.lot, booked)
				}
			}
		})
	}
}

// TestSaleRetention: without a setting a sale of 2026 is kept until
// 2029-12-31, while commercial until 2036-12-31; switching changes no
// sale written, and a reversal keeps at least the period of its sale.
func TestSaleRetention(t *testing.T) {
	ctx := context.Background()
	f := newSalesFixture(t)
	item := f.item(t, "o", "OTHER", "pcs", "Kerze")
	f.stock(t, item, nil, "", 100)
	write := func() Sale {
		t.Helper()
		x, _, _, err := f.s.CreateSale(ctx, f.owner, sell(item, 1))
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	retain := func(id string) string {
		t.Helper()
		x, err := f.s.Sale(ctx, f.owner, id)
		if err != nil {
			t.Fatal(err)
		}
		return x.RetainUntil
	}
	hobby := write()
	if c, err := f.s.SalesSettings(ctx, f.owner); err != nil || c {
		t.Fatalf("settings without a row: %v, %v", c, err)
	}
	if _, err := f.s.PutSalesSettings(ctx, f.owner, true); err != nil {
		t.Fatal(err)
	}
	commercial := write()
	steps := []struct {
		name       string
		commercial bool
	}{{"off", false}, {"on", true}, {"off again", false}}
	for _, st := range steps {
		if _, err := f.s.PutSalesSettings(ctx, f.owner, st.commercial); err != nil {
			t.Fatal(err)
		}
		if got := retain(hobby.ID); got != "2029-12-31" {
			t.Errorf("%s: hobby sale %s", st.name, got)
		}
		if got := retain(commercial.ID); got != "2036-12-31" {
			t.Errorf("%s: commercial sale %s", st.name, got)
		}
	}
	// Off now: the reversal of the commercial sale keeps its period, that
	// of the hobby sale takes the hobby one.
	for _, tc := range []struct {
		sale Sale
		want string
	}{{commercial, "2036-12-31"}, {hobby, "2029-12-31"}} {
		r, err := f.s.ReverseSale(ctx, f.owner, tc.sale.ID)
		if err != nil {
			t.Fatal(err)
		}
		if r.RetainUntil != tc.want {
			t.Errorf("reversal of %s: %s, want %s", tc.sale.ReceiptNumber(), r.RetainUntil, tc.want)
		}
	}
	// Another keeper has her own setting.
	if c, err := f.s.SalesSettings(ctx, f.other); err != nil || c {
		t.Errorf("other keeper: %v, %v", c, err)
	}
}

// TestSaleTotals: the tax in the gross per rate, rounded half away from
// zero, negative for a reversal; overflows are errors.
func TestSaleTotals(t *testing.T) {
	for _, tc := range []struct {
		gross int64
		rate  int
		want  int64
	}{{1070, 700, 70}, {-1070, 700, -70}, {1190, 1900, 190}, {500, 0, 0}, {1, 700, 0}, {15, 700, 1}, {0, 700, 0}} {
		if got, err := VatIn(tc.gross, tc.rate); err != nil || got != tc.want {
			t.Errorf("VatIn(%d, %d) = %d, %v; want %d", tc.gross, tc.rate, got, err, tc.want)
		}
	}
	if _, err := VatIn(math.MaxInt64, 700); err == nil {
		t.Error("no overflow")
	}
	if _, err := addChecked(math.MaxInt64, 1); err == nil {
		t.Error("no overflow on add")
	}
	if _, err := addChecked(math.MinInt64, -1); err == nil {
		t.Error("no overflow on negative add")
	}
	x := Sale{Lines: []SaleLine{
		{Quantity: 2, UnitPriceCents: 650, VatRateBp: 700},
		{Quantity: 1, UnitPriceCents: 1190, VatRateBp: 1900},
		{Quantity: 1, UnitPriceCents: 535, VatRateBp: 700},
	}}
	total, vat, err := x.Totals()
	if err != nil || total != 3025 {
		t.Fatalf("total %d, %v", total, err)
	}
	want := []VatTotal{{700, 1835, 120}, {1900, 1190, 190}}
	if !slices.Equal(vat, want) {
		t.Errorf("vat %+v, want %+v", vat, want)
	}
	big := Sale{Lines: []SaleLine{{Quantity: 1e300, UnitPriceCents: 1}}}
	if _, _, err := big.Totals(); err == nil {
		t.Error("no overflow of a line")
	}
}

// TestPurgeSales: sales past retain_until go with their lines, customers
// three years after their last sale or creation; the rest stays.
func TestPurgeSales(t *testing.T) {
	ctx := context.Background()
	f := newSalesFixture(t)
	item := f.item(t, "o", "OTHER", "pcs", "Kerze")
	kept, _, _, err := f.s.CreateSale(ctx, f.owner, sell(item, 1))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO sales (id, owner_sub, receipt_year, receipt_seq, date, channel, payment, retain_until, created_at)
			VALUES ('old', 'o', 2019, 1, '2019-05-01T10:00:00.000Z', 'MARKET', 'CASH', '2022-12-31', '2019-05-01T10:00:00.000Z')`,
		`INSERT INTO sale_lines (id, sale_id, position, item_id, description, unit, quantity, unit_price_cents, vat_rate_bp)
			VALUES ('old-line', 'old', 1, 'gone', 'Kerze', 'pcs', 1, 500, 1900)`,
		`INSERT INTO customers (id, owner_sub, name, created_at, updated_at) VALUES ('c-old', 'o', 'Alt', '2023-01-01T10:00:00.000Z', '2023-01-01T10:00:00.000Z')`,
		`INSERT INTO customers (id, owner_sub, name, created_at, updated_at, last_sale_at)
			VALUES ('c-bought', 'o', 'Kauft', '2023-01-01T10:00:00.000Z', '2023-01-01T10:00:00.000Z', '2025-03-01T10:00:00.000Z')`,
		`INSERT INTO sale_customers (sale_id, customer_id) VALUES ('old', 'c-bought')`,
	} {
		if _, err := f.s.db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	fresh, err := f.s.CreateCustomer(ctx, f.owner, Customer{Name: "Neu"})
	if err != nil {
		t.Fatal(err)
	}
	sales, customers, err := f.s.PurgeSales(ctx)
	if err != nil || sales != 1 || customers != 1 {
		t.Fatalf("purged %d sales, %d customers, %v", sales, customers, err)
	}
	list, _, err := f.s.Sales(ctx, f.owner, nil, nil, 0)
	if err != nil || len(list) != 1 || list[0].ID != kept.ID {
		t.Fatalf("sales left: %+v, %v", list, err)
	}
	cs, err := f.s.Customers(ctx, f.owner)
	if err != nil || len(cs) != 2 || cs[0].ID != "c-bought" || cs[1].ID != fresh.ID {
		t.Fatalf("customers left: %+v, %v", cs, err)
	}
	if got := cs[0].DeleteAfter(); !got.Equal(time.Date(2028, 3, 1, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("delete after %v", got)
	}
	// Three years on the fresh customer goes too; a clock ahead of the
	// database deletes no sale the database still retains.
	f.now = time.Date(2031, 1, 1, 0, 0, 0, 0, time.UTC)
	sales, customers, err = f.s.PurgeSales(ctx)
	if err != nil || customers != 2 {
		t.Fatalf("later: %d customers, %v", customers, err)
	}
	if time.Now().Before(time.Date(2029, 12, 31, 0, 0, 0, 0, time.UTC)) && sales != 0 {
		t.Errorf("a retained sale went: %d", sales)
	}
	if n := foreignKeyCheck(t, f.s); n != 0 {
		t.Fatalf("foreign_key_check: %d rows", n)
	}
}

// TestMigration0018 runs 0018 on a database at version 17 with stock:
// rows stay, sales and their lines never change and go only after
// retain_until, the foreign keys hold.
func TestMigration0018(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "imkerei.db")
	old := fstest.MapFS{}
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	names = slices.DeleteFunc(names, func(n string) bool { return n >= "migrations/0018" })
	if len(names) != 17 {
		t.Fatalf("migrations 1 to 17: %v", names)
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
	for _, q := range []string{
		`INSERT INTO stock_items (id, owner_sub, name, category, unit, created_at, updated_at)
			VALUES ('i1', 'o', 'Kerze', 'OTHER', 'pcs', '2026-10-01T10:00:00.000Z', '2026-10-01T10:00:00.000Z')`,
		`INSERT INTO stock_movements (id, item_id, type, quantity, date, created_at)
			VALUES ('m1', 'i1', 'PURCHASE', 10, '2026-10-01T10:00:00.000Z', '2026-10-01T10:00:00.000Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	before := &Store{db: db}
	was := map[string]string{"stock_items": dump(t, before, "stock_items"), "stock_movements": dump(t, before, "stock_movements")}
	_ = db.Close()

	s := open(t, path)
	if v := userVersion(t, s); v != latest(t) {
		t.Fatalf("user_version = %d", v)
	}
	for table, rows := range was {
		if got := dump(t, s, table); got != rows {
			t.Errorf("%s changed:\n%s\nwas\n%s", table, got, rows)
		}
	}
	for _, q := range []string{
		`INSERT INTO sales (id, owner_sub, receipt_year, receipt_seq, date, channel, payment, retain_until, created_at)
			VALUES ('past', 'o', 2019, 1, '2019-05-01T10:00:00.000Z', 'MARKET', 'CASH', '2022-12-31', '2019-05-01T10:00:00.000Z')`,
		`INSERT INTO sales (id, owner_sub, receipt_year, receipt_seq, date, channel, payment, retain_until, created_at)
			VALUES ('kept', 'o', 2026, 1, '2026-05-01T10:00:00.000Z', 'MARKET', 'CASH', '9999-12-31', '2026-05-01T10:00:00.000Z')`,
		`INSERT INTO sale_lines (id, sale_id, position, item_id, description, unit, quantity, unit_price_cents, vat_rate_bp)
			VALUES ('pl', 'past', 1, 'i1', 'Kerze', 'pcs', 1, 500, 1900)`,
		`INSERT INTO sale_lines (id, sale_id, position, item_id, description, unit, quantity, unit_price_cents, vat_rate_bp)
			VALUES ('kl', 'kept', 1, 'i1', 'Kerze', 'pcs', 1, 500, 1900)`,
		`INSERT INTO stock_movements (id, item_id, type, quantity, date, sale_line_id, created_at)
			VALUES ('m2', 'i1', 'SALE', -1, '2019-05-01T10:00:00.000Z', 'pl', '2019-05-01T10:00:00.000Z')`,
	} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	for _, q := range []string{
		`UPDATE sales SET note = 'x' WHERE id = 'past'`,
		`UPDATE sales SET note = 'x' WHERE id = 'kept'`,
		`UPDATE sale_lines SET quantity = 2 WHERE id = 'pl'`,
		`UPDATE sale_lines SET quantity = 2 WHERE id = 'kl'`,
		`DELETE FROM sale_lines WHERE id = 'kl'`,
		`DELETE FROM sales WHERE id = 'kept'`,
		// A sale with lines cannot go before its lines.
		`DELETE FROM sales WHERE id = 'past'`,
	} {
		if _, err := s.db.Exec(q); err == nil {
			t.Errorf("%s went through", q)
		}
	}
	for _, q := range []string{`DELETE FROM sale_lines WHERE id = 'pl'`, `DELETE FROM sales WHERE id = 'past'`} {
		if _, err := s.db.Exec(q); err != nil {
			t.Errorf("%s: %v", q, err)
		}
	}
	var link *string
	if err := s.db.QueryRow(`SELECT sale_line_id FROM stock_movements WHERE id = 'm2'`).Scan(&link); err != nil || link != nil {
		t.Errorf("movement of the deleted line: %v, %v", link, err)
	}
	if n := foreignKeyCheck(t, s); n != 0 {
		t.Fatalf("foreign_key_check: %d rows", n)
	}
}
