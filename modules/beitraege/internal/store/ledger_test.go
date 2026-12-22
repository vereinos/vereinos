package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/modules/beitraege/internal/store/storetest"
)

// feedRow is an entry of ledger_feed with its internal columns.
type feedRow struct {
	seq                         int64
	id                          string
	rev                         int
	kind, date, direction, text string
	amount                      int64
	count                       int
	account                     string
	category                    *string
	msgID, pmtInfID, endToEnd   *string
	reverses                    *string
	src, retainUntil            string
}

func feedRows(t *testing.T, db *sql.DB) []feedRow {
	t.Helper()
	rows, err := db.Query(`SELECT seq, id, rev, kind, date, direction, text, amount_cents, count, account_hint, category_hint,
		msg_id, pmt_inf_id, end_to_end_id, reverses, src, retain_until FROM ledger_feed ORDER BY seq`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []feedRow
	for rows.Next() {
		var r feedRow
		if err := rows.Scan(&r.seq, &r.id, &r.rev, &r.kind, &r.date, &r.direction, &r.text, &r.amount, &r.count, &r.account, &r.category,
			&r.msgID, &r.pmtInfID, &r.endToEnd, &r.reverses, &r.src, &r.retainUntil); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func str(p *string) string {
	if p == nil {
		return "-"
	}
	return *p
}

// String is what an entry says, without seq and id.
func (r feedRow) String() string {
	return fmt.Sprintf("%s %s %s rev%d %s %d×%d %s %s %q msg=%s pmt=%s e2e=%s rev?%v", r.kind, r.date, r.src, r.rev, r.direction, r.amount, r.count,
		r.account, str(r.category), r.text, str(r.msgID), str(r.pmtInfID), str(r.endToEnd), r.reverses != nil)
}

type total struct {
	amount int64
	count  int
}

func keyOf(kind, date, src string) string { return kind + "|" + date + "|" + src }

// latest is the total of every key whose newest entry is not a reversal.
func latest(rows []feedRow) map[string]total {
	last := map[string]feedRow{}
	for _, r := range rows {
		last[keyOf(r.kind, r.date, r.src)] = r
	}
	out := map[string]total{}
	for k, r := range last {
		if r.reverses == nil {
			out[k] = total{r.amount, r.count}
		}
	}
	return out
}

// expected sums collections, payments and fees without the code of the
// feed.
func expected(t *testing.T, s *Store) map[string]total {
	t.Helper()
	out := map[string]total{}
	add := func(k string, amount int64) {
		v := out[k]
		out[k] = total{v.amount + amount, v.count + 1}
	}
	scan := func(query string, row func(r *sql.Rows) error) {
		t.Helper()
		rows, err := s.db.Query(query)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			if err := row(rows); err != nil {
				t.Fatal(err)
			}
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
	}
	scan(`SELECT id, collection_date, count, total_cents FROM collections WHERE state = 'BOOKED'`, func(r *sql.Rows) error {
		var id, date string
		var n int
		var cents int64
		err := r.Scan(&id, &date, &n, &cents)
		out[keyOf("fees.collection", date, id)] = total{cents, n}
		return err
	})
	scan(`SELECT collection_item_id, paid_on, sum(-amount_cents) FROM payments WHERE method = 'RETURN' GROUP BY 1, 2`, func(r *sql.Rows) error {
		var id, date string
		var cents int64
		err := r.Scan(&id, &date, &cents)
		add(keyOf("fees.return", date, id), cents)
		return err
	})
	scan(`SELECT c.fee_type_id, c.due_on, c.amount_cents FROM charges c JOIN collection_items i ON 'rf:' || i.id = c.fee_type_id
		WHERE c.revision = 1 AND c.cancels_charge_id IS NULL`,
		func(r *sql.Rows) error {
			var feeType, date string
			var cents int64
			err := r.Scan(&feeType, &date, &cents)
			add(keyOf("fees.return-fee", date, strings.TrimPrefix(feeType, "rf:")), cents)
			return err
		})
	scan(`SELECT c.fee_type_id, p.method, p.paid_on, p.amount_cents FROM payments p JOIN charges c ON c.id = p.charge_id`, func(r *sql.Rows) error {
		var feeType, method, date string
		var cents int64
		if err := r.Scan(&feeType, &method, &date, &cents); err != nil {
			return err
		}
		switch {
		case method == "REFUND":
			add(keyOf("fees.refund", date, "REFUND"), -cents)
		case method != "TRANSFER" && method != "CASH" && method != "OTHER":
		case strings.HasPrefix(feeType, "rf:"):
			add(keyOf("fees.fee-recovery", date, method), cents)
		default:
			add(keyOf("fees.payment", date, method), cents)
		}
		return nil
	})
	return out
}

func epochHead(t *testing.T, s *Store) (string, int64) {
	t.Helper()
	p, err := s.Ledger(context.Background(), 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	return p.Epoch, p.Head
}

// msgID is the MsgId of the file of collection id.
func (s *Store) msgID(t *testing.T, id string) string {
	t.Helper()
	var m string
	if err := s.db.QueryRow(`SELECT msg_id FROM collections WHERE id = ?`, id).Scan(&m); err != nil {
		t.Fatal(err)
	}
	return m
}

// endToEnd is the end-to-end ID of the item id.
func (s *Store) endToEnd(t *testing.T, id string) string {
	t.Helper()
	var m string
	if err := s.db.QueryRow(`SELECT end_to_end_id FROM collection_items WHERE id = ?`, id).Scan(&m); err != nil {
		t.Fatal(err)
	}
	return m
}

// ledgerScenario has the booked collection of 2027-03-03 (bookedFamily)
// with a return of the family's item with a fee on 2027-03-08, that fee
// paid in cash, transfers on two days and the same day, a refund, an
// offset and collections DISCARDED, REJECTED, SUBMITTED and CREATED.
func ledgerScenario(t *testing.T) (*Store, *time.Time, Collection) {
	t.Helper()
	ctx := context.Background()
	s, now, c, _, _ := bookedFamily(t)
	res, err := s.ReturnItem(ctx, c.Items[0].ID, ReturnInput{ReturnedOn: "2027-03-08", Reason: "AM04", FeeCents: ptr(int64(350)),
		FeeMember: ptr(member("A")), FeeActual: true}, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	pay := func(charge string, cents int64, on, method string) {
		t.Helper()
		if _, err := s.CreatePayment(ctx, Payment{ChargeID: charge, AmountCents: cents, PaidOn: on, Method: method}, "sub-kasse"); err != nil {
			t.Fatal(err)
		}
	}
	pay(*res.FeeChargeID, 350, "2027-03-09", "CASH")
	a := s.mustCurrent(t, member("A"), "2027")
	pay(a, 6000, "2027-03-09", "TRANSFER")
	pay(a, 7000, "2027-03-09", "TRANSFER")
	pay(s.mustCurrent(t, member("B"), "2027"), 6000, "2027-03-10", "OTHER")
	if _, err := s.Refund(ctx, a, 500, "2027-03-10", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	d := seedCharge(t, s, member("A"), "2027-H2", "2027-03-10", 500, *now)
	if _, err := s.Offset(ctx, a, d.ID, 500, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	for i, to := range []string{CollectionDiscarded, CollectionRejected, CollectionSubmitted, CollectionCreated} {
		seedCharge(t, s, member("C"), fmt.Sprintf("2028-Q%d", i+1), "2027-03-10", 3000, *now)
		*now = now.Add(time.Minute)
		next := confirmCreate(t, s, "2027-03-15")
		switch to {
		case CollectionDiscarded:
			_, err = s.SetCollectionState(ctx, next.ID, to, false, "sub-kasse")
		case CollectionRejected, CollectionSubmitted:
			if _, err = s.SetCollectionState(ctx, next.ID, CollectionSubmitted, false, "sub-kasse"); err == nil && to == CollectionRejected {
				_, err = s.SetCollectionState(ctx, next.ID, to, true, "sub-kasse")
			}
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return s, now, c
}

// scenarioWant is the feed of ledgerScenario, in order.
func scenarioWant(t *testing.T, s *Store, c Collection) []string {
	msg, e2e := s.msgID(t, c.ID), s.endToEnd(t, c.Items[0].ID)
	return []string{
		fmt.Sprintf(`fees.collection 2027-03-03 %s rev1 IN 21000×2 BANK membership_fees "Beitragseinzug vom 03.03.2027, 2 Lastschriften" msg=%s pmt=%s e2e=- rev?false`, c.ID, msg, msg),
		fmt.Sprintf(`fees.return 2027-03-08 %s rev1 OUT 18000×1 BANK - "Rücklastschrift aus Beitragseinzug vom 03.03.2027" msg=- pmt=- e2e=%s rev?false`, c.Items[0].ID, e2e),
		fmt.Sprintf(`fees.return-fee 2027-03-08 %s rev1 OUT 350×1 BANK bank_fees "Bankgebühr für Rücklastschrift aus Beitragseinzug vom 03.03.2027" msg=- pmt=- e2e=%s rev?false`, c.Items[0].ID, e2e),
		`fees.fee-recovery 2027-03-09 CASH rev1 IN 350×1 CASH - "Ersatz Rücklastschriftgebühren, bar, 1 Zahlung" msg=- pmt=- e2e=- rev?false`,
		`fees.payment 2027-03-09 TRANSFER rev1 IN 6000×1 BANK membership_fees "Mitgliedsbeiträge, Überweisung, 1 Zahlung" msg=- pmt=- e2e=- rev?false`,
		`fees.payment 2027-03-09 TRANSFER rev2 IN 13000×2 BANK membership_fees "Mitgliedsbeiträge, Überweisung, 2 Zahlungen" msg=- pmt=- e2e=- rev?false`,
		`fees.payment 2027-03-10 OTHER rev1 IN 6000×1 BANK membership_fees "Mitgliedsbeiträge, sonstiger Zahlweg, 1 Zahlung" msg=- pmt=- e2e=- rev?false`,
		`fees.refund 2027-03-10 REFUND rev1 OUT 500×1 BANK - "Erstattung Mitgliedsbeiträge, 1 Erstattung" msg=- pmt=- e2e=- rev?false`,
	}
}

func rowStrings(rows []feedRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.String()
	}
	return out
}

// TestLedgerScenario: the events write the entries one by one, in the
// transaction of each; OFFSET and collections not booked write nothing
// (B9-i AK 4–6).
func TestLedgerScenario(t *testing.T) {
	s, _, c := ledgerScenario(t)
	rows := feedRows(t, s.db)
	if got, want := rowStrings(rows), scenarioWant(t, s, c); !slices.Equal(got, want) {
		t.Fatalf("feed\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if rows[5].id != rows[4].id {
		t.Fatal("a revision with a new id")
	}
	for _, r := range rows {
		if r.retainUntil != "2035-12-31" {
			t.Fatalf("retain_until %s", r.retainUntil)
		}
	}
	if !maps.Equal(latest(rows), expected(t, s)) {
		t.Fatalf("feed %v, rows %v", latest(rows), expected(t, s))
	}
}

// downgrade turns the database at path back into one of migration 0008
// with the same rows: without 0010 (undo0010), the feed, its index and
// its row in schema_migrations.
func downgrade(t *testing.T, path string) {
	t.Helper()
	db, err := openDB(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	undo0010(t, db)
	for _, q := range []string{`DROP TABLE ledger_feed`, `DROP TABLE ledger_state`, `DROP INDEX payments_paid_on`, `DROP INDEX charges_fee_type`,
		`DELETE FROM sqlite_sequence WHERE name = 'ledger_feed'`, `DELETE FROM schema_migrations WHERE version = 9`} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
}

// copyDB writes the database of s to a new file.
func copyDB(t *testing.T, s *Store) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "copy.db")
	if _, err := s.db.Exec(`VACUUM INTO ?`, path); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestMigration0009: a database of 0008 with collections in every state,
// a return with a fee and payments gets at the first start one entry
// rev 1 per key, by day, the same as the running feed; the triggers stop
// UPDATE and an early DELETE; a second start changes neither epoch nor
// head (B9-i AK 2, AK 9).
func TestMigration0009(t *testing.T) {
	s, now, _ := ledgerScenario(t)
	running := feedRows(t, s.db)
	path := copyDB(t, s)
	downgrade(t, path)
	m := keyStore(t, path, 1, now)
	got := feedRows(t, m.db)
	// By day and kind, the transfers of 2027-03-09 as one entry rev 1.
	byKind := func(r feedRow) int {
		return slices.IndexFunc(ledgerKinds, func(k ledgerKind) bool { return k.kind == r.kind })
	}
	rebuilt := slices.DeleteFunc(slices.Clone(running), func(r feedRow) bool { return r.kind == "fees.payment" && r.amount == 6000 && r.src == "TRANSFER" })
	slices.SortStableFunc(rebuilt, func(a, b feedRow) int {
		return cmp.Or(strings.Compare(a.date, b.date), cmp.Compare(byKind(a), byKind(b)))
	})
	want := rowStrings(rebuilt)
	for i := range want {
		want[i] = strings.Replace(want[i], " rev2 ", " rev1 ", 1)
	}
	if g := rowStrings(got); !slices.Equal(g, want) {
		t.Fatalf("first start\n%s\nwant\n%s", strings.Join(g, "\n"), strings.Join(want, "\n"))
	}
	if !maps.Equal(latest(got), latest(running)) {
		t.Fatal("first start and running feed differ")
	}
	for _, q := range []string{
		`UPDATE ledger_feed SET text = 'x' WHERE seq = 1`,
		`UPDATE ledger_feed SET retain_until = '2000-12-31' WHERE seq = 1`,
		`DELETE FROM ledger_feed WHERE seq = 1`,
	} {
		if _, err := m.db.Exec(q); err == nil {
			t.Errorf("%s passed", q)
		}
	}
	epoch, head := epochHead(t, m)
	if len(epoch) < 16 || head != int64(len(want)) {
		t.Fatalf("epoch %q head %d", epoch, head)
	}
	m.Close()
	m = keyStore(t, path, 1, now)
	if e, h := epochHead(t, m); e != epoch || h != head || len(feedRows(t, m.db)) != len(want) {
		t.Fatalf("second start: epoch %q head %d", e, h)
	}
}

// TestLedgerStartInterrupted: a first start that fails half-way through
// the entries leaves neither an epoch nor an entry; the next one writes
// them all, the one after that nothing (B9-i AK 9).
func TestLedgerStartInterrupted(t *testing.T) {
	ctx := context.Background()
	s, now, _ := ledgerScenario(t)
	running := latest(feedRows(t, s.db))
	path := copyDB(t, s)
	downgrade(t, path)
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, migrationFiles); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TRIGGER stop_ledger BEFORE INSERT ON ledger_feed WHEN (SELECT count(*) FROM ledger_feed) >= 3
		BEGIN SELECT RAISE(ABORT, 'stop'); END`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	opts := Options{Keys: testKeys(t, 1), Now: func() time.Time { return *now }}
	if _, err := Open(ctx, path, opts); err == nil {
		t.Fatal("start with a failing entry passed")
	}
	db, err = openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	var states, entries int
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM ledger_state), (SELECT count(*) FROM ledger_feed)`).Scan(&states, &entries); err != nil {
		t.Fatal(err)
	}
	if states != 0 || entries != 0 {
		t.Fatalf("%d states %d entries after the failed start", states, entries)
	}
	if _, err := db.Exec(`DROP TRIGGER stop_ledger`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	m := keyStore(t, path, 1, now)
	epoch, head := epochHead(t, m)
	if head != 7 || !maps.Equal(latest(feedRows(t, m.db)), running) {
		t.Fatalf("head %d", head)
	}
	m.Close()
	m = keyStore(t, path, 1, now)
	if e, h := epochHead(t, m); e != epoch || h != head {
		t.Fatalf("third start: epoch %q head %d", e, h)
	}
}

// TestLedgerStartLarge: the first start with many collections, returns
// and payments writes them in one transaction, by day.
func TestLedgerStartLarge(t *testing.T) {
	s, now, _ := ledgerScenario(t)
	ctx := context.Background()
	charges, err := s.Charges(ctx, ChargeFilter{})
	if err != nil {
		t.Fatal(err)
	}
	methods := []string{"TRANSFER", "CASH", "OTHER"}
	for i := range 3000 {
		on := day("2027-01-01").AddDate(0, 0, i%60).Format(dateLayout)
		if _, err := s.CreatePayment(ctx, Payment{ChargeID: charges[i%len(charges)].ID, AmountCents: int64(100 + i), PaidOn: on,
			Method: methods[i%3]}, "sub-kasse"); err != nil {
			t.Fatal(err)
		}
	}
	running := latest(feedRows(t, s.db))
	path := copyDB(t, s)
	downgrade(t, path)
	m := keyStore(t, path, 1, now)
	rows := feedRows(t, m.db)
	if !maps.Equal(latest(rows), running) {
		t.Fatal("first start and running feed differ")
	}
	for i, r := range rows {
		if r.rev != 1 || (i > 0 && r.date < rows[i-1].date) {
			t.Fatalf("entry %d %+v", i, r)
		}
	}
}

// TestLedgerCollection: only SUBMITTED → BOOKED writes an entry, the total
// of its debits; a failed booking writes none (B9-i AK 4).
func TestLedgerCollection(t *testing.T) {
	ctx := context.Background()
	s, now := collectStore(t)
	debitMandate(t, s, "2026-01-15", member("A"), member("B"))
	debitMandate(t, s, "2026-01-15", member("C"))
	seedCharge(t, s, member("A"), "2027", "2027-01-31", 12000, day("2027-01-02"))
	seedCharge(t, s, member("B"), "2027", "2027-01-31", 6000, day("2027-01-02"))
	seedCharge(t, s, member("C"), "2027", "2027-01-31", 3000, day("2027-01-02"))
	c := submitted(t, s)
	if n := len(feedRows(t, s.db)); n != 0 {
		t.Fatalf("%d entries before booking", n)
	}
	*now = time.Date(2027, 3, 3, 8, 0, 0, 0, time.UTC)
	if _, err := s.db.Exec(`CREATE TRIGGER fails BEFORE INSERT ON audit BEGIN SELECT RAISE(ABORT, 'disk full'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetCollectionState(ctx, c.ID, CollectionBooked, false, "sub-kasse"); err == nil {
		t.Fatal("booked")
	}
	if n := len(feedRows(t, s.db)); n != 0 {
		t.Fatalf("%d entries after a failed booking", n)
	}
	if _, err := s.db.Exec(`DROP TRIGGER fails`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetCollectionState(ctx, c.ID, CollectionBooked, false, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	// Again: unchanged.
	if _, err := s.SetCollectionState(ctx, c.ID, CollectionBooked, false, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	rows := feedRows(t, s.db)
	booked, err := bookedCents(ctx, s.db, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	msg := s.msgID(t, c.ID)
	if len(rows) != 1 || rows[0].kind != "fees.collection" || rows[0].amount != 21000 || booked != 21000 || rows[0].count != 2 ||
		str(rows[0].msgID) != msg || str(rows[0].pmtInfID) != msg || rows[0].endToEnd != nil || rows[0].date != "2027-03-03" {
		t.Fatalf("entries %v", rows)
	}
}

// TestLedgerReturn: a return writes its entry and with a fee the fee's;
// cancelling or correcting the fee leaves head as it is (B9-i AK 5).
func TestLedgerReturn(t *testing.T) {
	ctx := context.Background()
	s, _, c, _, _ := bookedFamily(t)
	if _, err := s.ReturnItem(ctx, c.Items[1].ID, ReturnInput{ReturnedOn: "2027-03-09", Reason: "MD01"}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	res, err := s.ReturnItem(ctx, c.Items[0].ID, ReturnInput{ReturnedOn: "2027-03-08", Reason: "AM04", FeeCents: ptr(int64(350)),
		FeeMember: ptr(member("B")), FeeActual: true}, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	rows := feedRows(t, s.db)
	if len(rows) != 4 {
		t.Fatalf("entries %v", rows)
	}
	ret, retFee, alone := rows[2], rows[3], rows[1]
	if alone.kind != "fees.return" || alone.amount != 3000 || alone.date != "2027-03-09" || str(alone.endToEnd) != s.endToEnd(t, c.Items[1].ID) {
		t.Fatalf("return without fee %v", alone)
	}
	if ret.kind != "fees.return" || ret.amount != 18000 || ret.date != "2027-03-08" || str(ret.endToEnd) != s.endToEnd(t, c.Items[0].ID) ||
		ret.msgID != nil || ret.direction != "OUT" || ret.category != nil {
		t.Fatalf("return %v", ret)
	}
	if retFee.kind != "fees.return-fee" || retFee.amount != 350 || str(retFee.endToEnd) != str(ret.endToEnd) || str(retFee.category) != "bank_fees" {
		t.Fatalf("fee %v", retFee)
	}
	_, head := epochHead(t, s)
	corr, err := s.CorrectCharge(ctx, *res.FeeChargeID, 300, nil, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CancelCharge(ctx, corr.Charge.ID, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if _, h := epochHead(t, s); h != head {
		t.Fatalf("head %d after cancelling the fee, was %d", h, head)
	}
	// A rebuild still takes the fee as first entered.
	path := copyDB(t, s)
	downgrade(t, path)
	m := keyStore(t, path, 1, s.nowPtr(t))
	if !maps.Equal(latest(feedRows(t, m.db)), latest(rows)) {
		t.Fatalf("rebuild %v", feedRows(t, m.db))
	}
}

// nowPtr is the clock of s as a pointer, for a second store.
func (s *Store) nowPtr(t *testing.T) *time.Time {
	t.Helper()
	n := s.now()
	return &n
}

// TestLedgerDayTotals: per method and kind of charge one day total, a
// second payment a revision, OFFSET never (B9-i AK 6).
func TestLedgerDayTotals(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2027, 3, 10, 9, 0, 0, 0, time.UTC)
	s := clockStore(t, &now)
	fee := seedCharge(t, s, member("D"), "2027", "2027-01-31", 1000, day("2027-01-02"))
	other := seedCharge(t, s, member("D"), "2028", "2027-01-31", 1000, day("2027-01-02"))
	rf := Charge{Member: member("D"), FeeTypeID: "rf:item", DepartmentID: "dep-1", Period: "2027", Revision: 1, DueOn: "2027-03-01",
		BaseCents: 350, AmountCents: 350}
	if err := s.insertCharge(ctx, s.db, &rf, now); err != nil {
		t.Fatal(err)
	}
	pay := func(charge string, cents int64, on, method string) func() error {
		return func() error {
			_, err := s.CreatePayment(ctx, Payment{ChargeID: charge, AmountCents: cents, PaidOn: on, Method: method}, "sub-kasse")
			return err
		}
	}
	for _, tc := range []struct {
		name string
		do   func() error
		// want is the new entry, "" none.
		want   string
		sameID int // index of the entry whose id the new one has, -1 a new id
	}{
		{"transfer", pay(fee.ID, 1000, "2027-03-09", "TRANSFER"),
			`fees.payment 2027-03-09 TRANSFER rev1 IN 1000×1 BANK membership_fees "Mitgliedsbeiträge, Überweisung, 1 Zahlung" msg=- pmt=- e2e=- rev?false`, -1},
		{"second the same day", pay(fee.ID, 500, "2027-03-09", "TRANSFER"),
			`fees.payment 2027-03-09 TRANSFER rev2 IN 1500×2 BANK membership_fees "Mitgliedsbeiträge, Überweisung, 2 Zahlungen" msg=- pmt=- e2e=- rev?false`, 0},
		{"cash", pay(fee.ID, 700, "2027-03-09", "CASH"),
			`fees.payment 2027-03-09 CASH rev1 IN 700×1 CASH membership_fees "Mitgliedsbeiträge, bar, 1 Zahlung" msg=- pmt=- e2e=- rev?false`, -1},
		{"other", pay(fee.ID, 300, "2027-03-09", "OTHER"),
			`fees.payment 2027-03-09 OTHER rev1 IN 300×1 BANK membership_fees "Mitgliedsbeiträge, sonstiger Zahlweg, 1 Zahlung" msg=- pmt=- e2e=- rev?false`, -1},
		{"transfer another day", pay(other.ID, 200, "2027-03-10", "TRANSFER"),
			`fees.payment 2027-03-10 TRANSFER rev1 IN 200×1 BANK membership_fees "Mitgliedsbeiträge, Überweisung, 1 Zahlung" msg=- pmt=- e2e=- rev?false`, -1},
		{"fee recovered", pay(rf.ID, 350, "2027-03-09", "TRANSFER"),
			`fees.fee-recovery 2027-03-09 TRANSFER rev1 IN 350×1 BANK - "Ersatz Rücklastschriftgebühren, Überweisung, 1 Zahlung" msg=- pmt=- e2e=- rev?false`, -1},
		{"refund", func() error { _, err := s.Refund(ctx, fee.ID, 1200, "2027-03-10", "sub-kasse"); return err },
			`fees.refund 2027-03-10 REFUND rev1 OUT 1200×1 BANK - "Erstattung Mitgliedsbeiträge, 1 Erstattung" msg=- pmt=- e2e=- rev?false`, -1},
		{"second refund", func() error { _, err := s.Refund(ctx, fee.ID, 100, "2027-03-10", "sub-kasse"); return err },
			`fees.refund 2027-03-10 REFUND rev2 OUT 1300×2 BANK - "Erstattung Mitgliedsbeiträge, 2 Erstattungen" msg=- pmt=- e2e=- rev?false`, 6},
		{"offset", func() error { _, err := s.Offset(ctx, fee.ID, other.ID, 200, "sub-kasse"); return err }, "", -1},
		{"payment failing", pay("nope", 100, "2027-03-09", "TRANSFER"), "", -1},
	} {
		before := feedRows(t, s.db)
		err := tc.do()
		rows := feedRows(t, s.db)
		if tc.name == "payment failing" {
			if err == nil {
				t.Fatal("paid an unknown charge")
			}
		} else if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if tc.want == "" {
			if len(rows) != len(before) {
				t.Errorf("%s: wrote %v", tc.name, rows[len(before):])
			}
			continue
		}
		if len(rows) != len(before)+1 {
			t.Fatalf("%s: %d new entries", tc.name, len(rows)-len(before))
		}
		r := rows[len(rows)-1]
		if r.String() != tc.want {
			t.Errorf("%s:\n%s\nwant\n%s", tc.name, r, tc.want)
		}
		switch {
		case tc.sameID >= 0 && r.id != rows[tc.sameID].id:
			t.Errorf("%s: a new id", tc.name)
		case tc.sameID < 0 && slices.ContainsFunc(before, func(o feedRow) bool { return o.id == r.id }):
			t.Errorf("%s: the id of an earlier entry", tc.name)
		}
	}
	if got, want := latest(feedRows(t, s.db)), expected(t, s); !maps.Equal(got, want) {
		t.Fatalf("feed %v, payments %v", got, want)
	}
}

// TestLedgerFullID: after rev 1000 the id is reversed and a new one
// starts, so the cash book never books both (B9-i AK 6).
func TestLedgerFullID(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2027, 3, 10, 9, 0, 0, 0, time.UTC)
	s := clockStore(t, &now)
	c := seedCharge(t, s, member("D"), "2027", "2027-01-31", 1000, day("2027-01-02"))
	pay := func(cents int64) {
		t.Helper()
		if _, err := s.CreatePayment(ctx, Payment{ChargeID: c.ID, AmountCents: cents, PaidOn: "2027-03-09", Method: "CASH"}, "sub-kasse"); err != nil {
			t.Fatal(err)
		}
	}
	pay(1000)
	first := feedRows(t, s.db)[0]
	if _, err := s.db.Exec(`INSERT INTO ledger_feed (id, rev, kind, date, direction, amount_cents, account_hint, area_hint, category_hint, text, count,
		src, retain_until) SELECT id, 1000, kind, date, direction, amount_cents, account_hint, area_hint, category_hint, text, count, src, retain_until
		FROM ledger_feed WHERE seq = 1`); err != nil {
		t.Fatal(err)
	}
	pay(500)
	rows := feedRows(t, s.db)
	if len(rows) != 4 {
		t.Fatalf("%d entries", len(rows))
	}
	rev, fresh := rows[2], rows[3]
	if rev.reverses == nil || *rev.reverses != first.id || rev.direction != "OUT" || rev.amount != 1000 || rev.id == first.id ||
		rev.text != "Storno: Mitgliedsbeiträge, bar, 1 Zahlung" {
		t.Fatalf("reversal %v", rev)
	}
	if fresh.reverses != nil || fresh.rev != 1 || fresh.amount != 1500 || fresh.count != 2 || fresh.id == first.id || fresh.id == rev.id {
		t.Fatalf("new id %v", fresh)
	}
}

// TestLedgerZero: a day total that falls to zero is reversed (it cannot
// happen with payments that never change, but the feed would stay right).
func TestLedgerZero(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2027, 3, 10, 9, 0, 0, 0, time.UTC)
	s := clockStore(t, &now)
	c := seedCharge(t, s, member("D"), "2027", "2027-01-31", 1000, day("2027-01-02"))
	if _, err := s.CreatePayment(ctx, Payment{ChargeID: c.ID, AmountCents: 800, PaidOn: "2027-03-09", Method: "TRANSFER"}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	k := ledgerKey{kind: kindPayment, date: "2027-03-09", src: "TRANSFER"}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DROP TRIGGER payments_retained`); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM payments`); err != nil {
			return err
		}
		return s.updateLedger(ctx, tx, []ledgerKey{k, k})
	})
	if err != nil {
		t.Fatal(err)
	}
	rows := feedRows(t, s.db)
	if len(rows) != 2 || rows[1].reverses == nil || *rows[1].reverses != rows[0].id || rows[1].direction != "OUT" || rows[1].amount != 800 {
		t.Fatalf("entries %v", rows)
	}
}

// TestLedgerText: numbers in words, dates German.
func TestLedgerText(t *testing.T) {
	for _, tc := range []struct {
		key      ledgerKey
		count    int
		reversal bool
		want     string
	}{
		{ledgerKey{kind: kindCollection}, 182, false, "Beitragseinzug vom 15.03.2027, 182 Lastschriften"},
		{ledgerKey{kind: kindCollection}, 1, false, "Beitragseinzug vom 15.03.2027, 1 Lastschrift"},
		{ledgerKey{kind: kindReturn}, 1, false, "Rücklastschrift aus Beitragseinzug vom 15.03.2027"},
		{ledgerKey{kind: kindReturnFee}, 1, false, "Bankgebühr für Rücklastschrift aus Beitragseinzug vom 15.03.2027"},
		{ledgerKey{kind: kindPayment, src: "TRANSFER"}, 3, false, "Mitgliedsbeiträge, Überweisung, 3 Zahlungen"},
		{ledgerKey{kind: kindPayment, src: "OTHER"}, 1, false, "Mitgliedsbeiträge, sonstiger Zahlweg, 1 Zahlung"},
		{ledgerKey{kind: kindFeeRecovery, src: "CASH"}, 1, false, "Ersatz Rücklastschriftgebühren, bar, 1 Zahlung"},
		{ledgerKey{kind: kindRefund, src: "REFUND"}, 2, false, "Erstattung Mitgliedsbeiträge, 2 Erstattungen"},
		{ledgerKey{kind: kindPayment, src: "CASH"}, 2, true, "Storno: Mitgliedsbeiträge, bar, 2 Zahlungen"},
	} {
		if got := ledgerText(tc.key, "2027-03-15", tc.count, tc.reversal); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

// TestLedgerIndexes: the day totals and the bank fee of a return are
// found by index, not by reading every payment or charge.
func TestLedgerIndexes(t *testing.T) {
	s := open(t)
	for _, tc := range []struct{ query, index string }{
		{`SELECT count(*) FROM payments p JOIN charges c ON c.id = p.charge_id WHERE p.paid_on = '2027-01-01' AND p.method = 'CASH'`, "payments_paid_on"},
		{`SELECT amount_cents FROM charges WHERE fee_type_id = 'rf:x' AND revision = 1`, "charges_fee_type"},
	} {
		rows, err := s.db.Query(`EXPLAIN QUERY PLAN ` + tc.query)
		if err != nil {
			t.Fatal(err)
		}
		var plan []string
		for rows.Next() {
			var id, parent, unused int
			var detail string
			if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
				t.Fatal(err)
			}
			plan = append(plan, detail)
		}
		rows.Close()
		if !strings.Contains(strings.Join(plan, "; "), tc.index) {
			t.Errorf("%s: plan %q", tc.index, plan)
		}
	}
}

// TestLedgerKinds: six kinds in the order of the constants, all personal,
// every key of a payment by hand one of them.
func TestLedgerKinds(t *testing.T) {
	kinds := LedgerKinds()
	want := []string{"fees.collection", "fees.return", "fees.return-fee", "fees.payment", "fees.fee-recovery", "fees.refund"}
	if len(kinds) != len(want) {
		t.Fatalf("%d kinds", len(kinds))
	}
	for i, k := range kinds {
		if k.Kind != want[i] || !k.Personal || k.Name["de"] == "" || k.Name["en"] == "" {
			t.Errorf("%+v", k)
		}
	}
	for _, tc := range []struct {
		feeType, method string
		kind            int
		ok              bool
	}{
		{"fee-a", "TRANSFER", kindPayment, true}, {"fee-a", "CASH", kindPayment, true}, {"fee-a", "OTHER", kindPayment, true},
		{"rf:x", "CASH", kindFeeRecovery, true}, {"rf:x", "REFUND", kindRefund, true}, {"fee-a", "REFUND", kindRefund, true},
		{"fee-a", "OFFSET", 0, false}, {"fee-a", "DEBIT", 0, false}, {"fee-a", "RETURN", 0, false},
	} {
		k, ok := paymentKey(tc.feeType, tc.method, "2027-01-01")
		if ok != tc.ok || (ok && k.kind != tc.kind) {
			t.Errorf("%s %s: %+v %v", tc.feeType, tc.method, k, ok)
		}
	}
}

// TestLedgerProperty: over random sequences of collections (booked,
// rejected, discarded), returns with and without fee, payments, refunds
// and offsets, the newest entry of every key that is not a reversal is
// what the rows sum to, a fixed kind has one entry per key, no event
// writes more than one entry per key, and a fresh start of the feed from
// the same rows gives the same (B9-i AK 7, AK 9).
func TestLedgerProperty(t *testing.T) {
	for seed := range uint64(3) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) { ledgerProperty(t, seed) })
	}
}

func ledgerProperty(t *testing.T, seed uint64) {
	ctx := context.Background()
	rnd := rand.New(rand.NewPCG(seed, 9))
	s, now := collectStore(t)
	debitMandate(t, s, "2026-01-15", member("A"), member("B"))
	debitMandate(t, s, "2026-01-15", member("C"))
	members := []string{member("A"), member("B"), member("C"), member("D")}
	periods := 0
	methods := []string{"TRANSFER", "CASH", "OTHER"}
	// someCharge picks a charge, a bank fee only when fee is true. The
	// order of Charges depends on random IDs, so a fee is picked on
	// purpose to have every kind in every run.
	someCharge := func(fee ...bool) (Charge, bool) {
		all, err := s.Charges(ctx, ChargeFilter{})
		if err != nil {
			t.Fatal(err)
		}
		all = slices.DeleteFunc(all, func(c Charge) bool {
			return c.CancelsChargeID != nil || (len(fee) > 0 && fee[0] && !strings.HasPrefix(c.FeeTypeID, "rf:"))
		})
		if len(all) == 0 {
			return Charge{}, false
		}
		return all[rnd.IntN(len(all))], true
	}
	someDay := func() string {
		return s.today().AddDate(0, 0, -rnd.IntN(3)).Format(dateLayout)
	}
	for op := range 160 {
		before := feedRows(t, s.db)
		var err error
		switch rnd.IntN(8) {
		case 0, 1: // a collection
			periods++
			for _, m := range members {
				if rnd.IntN(3) > 0 {
					seedCharge(t, s, m, fmt.Sprintf("%04d", 2027+periods), s.today().Format(dateLayout), int64(100+rnd.IntN(20000)), s.now())
				}
			}
			pv, perr := s.PreviewCollection(ctx, "")
			if perr != nil {
				t.Fatal(perr)
			}
			if pv.NbOfTxs == 0 {
				break
			}
			c := confirmCreate(t, s, pv.CollectionDate)
			switch rnd.IntN(4) {
			case 0:
				_, err = s.SetCollectionState(ctx, c.ID, CollectionDiscarded, false, "sub-kasse")
			case 1:
				if _, err = s.SetCollectionState(ctx, c.ID, CollectionSubmitted, false, "sub-kasse"); err == nil {
					_, err = s.SetCollectionState(ctx, c.ID, CollectionRejected, true, "sub-kasse")
				}
			default:
				if _, err = s.SetCollectionState(ctx, c.ID, CollectionSubmitted, false, "sub-kasse"); err == nil {
					d := day(c.CollectionDate)
					*now = time.Date(d.Year(), d.Month(), d.Day(), 8, 0, 0, 0, time.UTC)
					_, err = s.SetCollectionState(ctx, c.ID, CollectionBooked, false, "sub-kasse")
				}
			}
		case 2: // a return
			var items []struct{ id, date string }
			rows, qerr := s.db.Query(`SELECT i.id, c.collection_date FROM collection_items i JOIN collections c ON c.id = i.collection_id
				WHERE c.state = 'BOOKED' AND NOT EXISTS (SELECT 1 FROM payments p WHERE p.collection_item_id = i.id AND p.method = 'RETURN')`)
			if qerr != nil {
				t.Fatal(qerr)
			}
			for rows.Next() {
				var it struct{ id, date string }
				if err := rows.Scan(&it.id, &it.date); err != nil {
					t.Fatal(err)
				}
				items = append(items, it)
			}
			rows.Close()
			if len(items) == 0 {
				break
			}
			it := items[rnd.IntN(len(items))]
			in := ReturnInput{ReturnedOn: max(it.date, someDay()), Reason: "MS02"}
			if rnd.IntN(2) == 0 {
				in.FeeCents, in.FeeActual = ptr(int64(1+rnd.IntN(MaxReturnFeeCents))), true
				var m string
				if err := s.db.QueryRow(`SELECT c.member FROM collection_item_charges ic JOIN charges c ON c.id = ic.charge_id
					WHERE ic.item_id = ? LIMIT 1`, it.id).Scan(&m); err != nil {
					t.Fatal(err)
				}
				in.FeeMember = &m
			}
			_, err = s.ReturnItem(ctx, it.id, in, "sub-kasse")
		case 3, 4: // a payment
			if c, ok := someCharge(rnd.IntN(3) == 0); ok {
				_, err = s.CreatePayment(ctx, Payment{ChargeID: c.ID, AmountCents: int64(1 + rnd.IntN(20000)), PaidOn: someDay(),
					Method: methods[rnd.IntN(len(methods))]}, "sub-kasse")
			}
		case 5: // a refund
			if c, ok := someCharge(); ok {
				b, berr := balance(ctx, s.db, c)
				if berr != nil {
					t.Fatal(berr)
				}
				extra := int64(1 + rnd.IntN(5000))
				if b+extra > 0 {
					_, err = s.CreatePayment(ctx, Payment{ChargeID: c.ID, AmountCents: b + extra, PaidOn: someDay(), Method: "TRANSFER"}, "sub-kasse")
				}
				if err == nil {
					_, err = s.Refund(ctx, c.ID, extra, someDay(), "sub-kasse")
				}
			}
		case 6: // an offset
			a, okA := someCharge()
			b, okB := someCharge()
			if okA && okB && a.ID != b.ID {
				_, err = s.Offset(ctx, a.ID, b.ID, int64(1+rnd.IntN(5000)), "sub-kasse")
				if errors.Is(err, ErrInsufficient) || errors.Is(err, ErrDifferentMembers) {
					err = nil
				}
			}
		case 7:
			*now = now.Add(time.Duration(rnd.IntN(36)) * time.Hour)
		}
		if err != nil {
			t.Fatalf("op %d: %v", op, err)
		}
		after := feedRows(t, s.db)
		perKey := map[string]int{}
		for _, r := range after[len(before):] {
			if r.reverses == nil {
				perKey[keyOf(r.kind, r.date, r.src)]++
			}
		}
		for k, n := range perKey {
			if n > 1 {
				t.Fatalf("op %d: %d entries for %s", op, n, k)
			}
		}
		if got, want := latest(after), expected(t, s); !maps.Equal(got, want) {
			t.Fatalf("op %d: feed %v, rows %v", op, got, want)
		}
	}
	final := feedRows(t, s.db)
	fixed := map[string]int{}
	seen := map[string]bool{}
	for _, r := range final {
		seen[r.kind] = true
		if slices.Contains([]string{"fees.collection", "fees.return", "fees.return-fee"}, r.kind) {
			fixed[r.src+r.kind]++
			if fixed[r.src+r.kind] > 1 || r.rev != 1 {
				t.Fatalf("a fixed entry twice: %v", r)
			}
		}
	}
	for _, k := range ledgerKinds {
		if !seen[k.kind] {
			t.Errorf("the sequence has no %s", k.kind)
		}
	}
	if !slices.ContainsFunc(final, func(r feedRow) bool { return r.rev > 1 }) {
		t.Error("the sequence has no revision")
	}
	path := copyDB(t, s)
	downgrade(t, path)
	c := keyStore(t, path, 1, now)
	rows := feedRows(t, c.db)
	if got := latest(rows); !maps.Equal(got, latest(final)) {
		t.Fatalf("first start %v, running %v", got, latest(final))
	}
}

// TestLedgerPurge: the daily purge deletes entries only after their
// period and writes no revision; purging charges and collections leaves
// the feed as it is, and a key past its period gets no entry (B9-i
// AK 11).
func TestLedgerPurge(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2017, 3, 10, 9, 0, 0, 0, time.UTC)
	s := clockStore(t, &now)
	c := seedCharge(t, s, member("D"), "2017", "2017-01-31", 1000, now)
	for _, on := range []string{"2017-03-09", "2017-03-10", "2018-01-02"} {
		if _, err := s.CreatePayment(ctx, Payment{ChargeID: c.ID, AmountCents: 400, PaidOn: on, Method: "TRANSFER"}, "sub-kasse"); err != nil {
			t.Fatal(err)
		}
	}
	before := feedRows(t, s.db)
	if len(before) != 3 {
		t.Fatalf("%d entries", len(before))
	}
	for _, step := range []struct {
		day     string
		purged  int
		entries int
	}{{"2025-12-31", 0, 3}, {"2026-01-01", 2, 1}} {
		now = day(step.day).Add(10 * time.Hour)
		if _, err := s.PurgeCharges(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := s.PurgeCollections(ctx); err != nil {
			t.Fatal(err)
		}
		if n := len(feedRows(t, s.db)); n != step.entries+step.purged {
			t.Fatalf("%s: purging charges changed the feed to %d entries", step.day, n)
		}
		n, err := s.PurgeLedger(ctx)
		if err != nil || n != step.purged {
			t.Fatalf("%s: purged %d %v, want %d", step.day, n, err, step.purged)
		}
		rows := feedRows(t, s.db)
		if len(rows) != step.entries {
			t.Fatalf("%s: %d entries", step.day, len(rows))
		}
		for _, r := range rows {
			if !slices.ContainsFunc(before, func(b feedRow) bool { return b.seq == r.seq }) {
				t.Fatalf("%s: a new entry %v", step.day, r)
			}
		}
	}
	// A payment on a day past its period gets no entry.
	d := seedCharge(t, s, member("D"), "2026", "2026-01-31", 1000, now)
	if _, err := s.CreatePayment(ctx, Payment{ChargeID: d.ID, AmountCents: 400, PaidOn: "2017-03-09", Method: "CASH"}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if n := len(feedRows(t, s.db)); n != 1 {
		t.Fatalf("%d entries after a payment past the period", n)
	}
}

// TestLedgerPages: pages after a seq up to limit, head the highest seq,
// IDs by year.
func TestLedgerPages(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2027, 3, 10, 9, 0, 0, 0, time.UTC)
	s := clockStore(t, &now)
	c := seedCharge(t, s, member("D"), "2027", "2027-01-31", 1000, now)
	for _, on := range []string{"2026-12-31", "2027-01-01", "2027-01-02"} {
		if _, err := s.CreatePayment(ctx, Payment{ChargeID: c.ID, AmountCents: 100, PaidOn: on, Method: "TRANSFER"}, "sub-kasse"); err != nil {
			t.Fatal(err)
		}
	}
	p, err := s.Ledger(ctx, 1, 1)
	if err != nil || p.Head != 3 || len(p.Entries) != 1 || p.Entries[0].Seq != 2 || p.Entries[0].Date != "2027-01-01" || p.Entries[0].BankRef != nil {
		t.Fatalf("%+v %v", p, err)
	}
	if p, err := s.Ledger(ctx, 3, 200); err != nil || p.Head != 3 || len(p.Entries) != 0 || p.Epoch == "" {
		t.Fatalf("after head %+v %v", p, err)
	}
	ids, err := s.LedgerIDs(ctx, 2027, 0, 2000)
	if err != nil || len(ids.IDs) != 2 || ids.IDs[0].Seq != 2 || ids.IDs[1].Seq != 3 || ids.Epoch != p.Epoch {
		t.Fatalf("%+v %v", ids, err)
	}
	if ids, err := s.LedgerIDs(ctx, 2027, 2, 1); err != nil || len(ids.IDs) != 1 || ids.IDs[0].Seq != 3 {
		t.Fatalf("%+v %v", ids, err)
	}
	if ids, err := s.LedgerIDs(ctx, 2025, 0, 2000); err != nil || len(ids.IDs) != 0 {
		t.Fatalf("%+v %v", ids, err)
	}
}

// TestLedgerBankRef: a collection carries msg_id and pmt_inf_id, a return
// only end_to_end_id.
func TestLedgerBankRef(t *testing.T) {
	ctx := context.Background()
	s, _, c := ledgerScenario(t)
	p, err := s.Ledger(ctx, 0, 200)
	if err != nil {
		t.Fatal(err)
	}
	msg, e2e := s.msgID(t, c.ID), s.endToEnd(t, c.Items[0].ID)
	for _, e := range p.Entries {
		want := map[string]*BankRef{"fees.collection": {MsgID: msg, PmtInfID: msg}, "fees.return": {EndToEndID: e2e}, "fees.return-fee": {EndToEndID: e2e}}[e.Kind]
		if (want == nil) != (e.BankRef == nil) || (want != nil && *want != *e.BankRef) {
			t.Errorf("%s: %+v", e.Kind, e.BankRef)
		}
	}
}

// TestAckRestoreEpoch: confirming a restore sets a new epoch and leaves
// the entries as they are (B9-i AK 10).
func TestAckRestoreEpoch(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	marker := filepath.Join(dir, "restored_at")
	if err := os.WriteFile(marker, []byte("2027-03-01T02:00:00Z\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2027, 3, 10, 9, 0, 0, 0, time.UTC)
	s, err := Open(ctx, storetest.Migrated(t, filepath.Join(dir, "beitraege.db")), Options{RestoredAtFile: marker, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c := seedCharge(t, s, member("D"), "2027", "2027-01-31", 1000, now)
	if _, err := s.CreatePayment(ctx, Payment{ChargeID: c.ID, AmountCents: 100, PaidOn: "2027-03-09", Method: "CASH"}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	epoch, head := epochHead(t, s)
	rows := feedRows(t, s.db)
	if _, err := s.AckRestore(ctx, "2027-03-01T02:00:00Z", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	e, h := epochHead(t, s)
	if e == epoch || h != head || !slices.EqualFunc(rows, feedRows(t, s.db), func(a, b feedRow) bool { return a.String() == b.String() && a.id == b.id }) {
		t.Fatalf("epoch %q→%q head %d→%d", epoch, e, head, h)
	}
}
