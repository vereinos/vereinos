package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestValidCreditorID(t *testing.T) {
	for _, tc := range []struct {
		in, want string
	}{
		{"DE98ZZZ09999999999", "DE98ZZZ09999999999"},
		{"de98zzz09999999999", "DE98ZZZ09999999999"},
		{"DE98 ZZZ 0999 9999 999", "DE98ZZZ09999999999"},
		// The business code (positions 5–7) is not part of the check.
		{"DE98ABC09999999999", "DE98ABC09999999999"},
		{"AT61ZZZ01234567890", "AT61ZZZ01234567890"},
		{"DE97ZZZ09999999999", ""},  // check digits
		{"DE98ZZZ09999999998", ""},  // national identifier
		{"DE98ZZZ0999999999", ""},   // 17 characters in DE
		{"DE98ZZZ099999999999", ""}, // 19 characters in DE
		{"AT61ZZZ", ""},             // too short
		{"DE98ZZZ0999999999-", ""},  // special character
		{"DE98ZZZ09999999ä99", ""},  // not ASCII
		{"D198ZZZ09999999999", ""},  // country
		{"DEAAZZZ09999999999", ""},  // check digits not digits
		{"DE98ZZZ\t9999999999", ""}, // tab
		{"", ""},
		{strings.Repeat("A", 36), ""},
	} {
		got, err := ValidCreditorID(tc.in)
		if got != tc.want || (tc.want == "") != errors.Is(err, ErrInvalid) {
			t.Errorf("%q: %q %v, want %q", tc.in, got, err, tc.want)
		}
		if err != nil && len(tc.in) > 4 && strings.Contains(err.Error(), tc.in) {
			t.Errorf("%q: the error holds the input", tc.in)
		}
	}
}

func TestMandateExpiresOn(t *testing.T) {
	d := func(s string) *time.Time { v := day(s); return &v }
	for _, tc := range []struct {
		signed string
		last   *time.Time
		want   string
	}{
		{"2027-03-15", nil, "2030-03-15"},
		{"2027-03-15", d("2028-08-31"), "2031-08-31"},
		{"2028-02-29", nil, "2031-02-28"},
		{"2027-03-15", d("2026-01-01"), "2030-03-15"}, // a collection before the signature does not count
		{"2026-01-31", d("2027-05-31"), "2030-05-31"},
	} {
		if got := MandateExpiresOn(day(tc.signed), tc.last).Format(time.DateOnly); got != tc.want {
			t.Errorf("%s %v: %s, want %s", tc.signed, tc.last, got, tc.want)
		}
	}
}

// TestExpiryMonthsOnlyHere: the number of months a mandate lives without
// a collection is written once, at MandateExpiryMonths.
func TestExpiryMonthsOnlyHere(t *testing.T) {
	number := regexp.MustCompile(`\b36\b`)
	var found []string
	err := filepath.WalkDir(filepath.Join("..", ".."), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(body), "\n") {
			if number.MatchString(line) {
				found = append(found, strings.TrimSpace(line))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0] != "const MandateExpiryMonths = 36" {
		t.Fatalf("36 found at %q", found)
	}
}

// TestExpireMandates: on its last day a mandate is active, the day after
// it has expired with an audit row of the module; a second run changes
// nothing.
func TestExpireMandates(t *testing.T) {
	ctx := context.Background()
	now := day("2027-03-20").Add(10 * time.Hour)
	s := keyStore(t, filepath.Join(t.TempDir(), "beitraege.db"), 1, &now)
	setPrefix(t, s)
	in := newMandate(ibanDE, anna)
	in.SignedOn = "2027-03-15"
	m := mustCreate(t, s, in)
	collected := mustCreate(t, s, newMandate(ibanAT, ben))
	if _, err := s.db.Exec(`UPDATE mandates SET last_collected_on = '2028-08-31' WHERE id = ?`, collected.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Mandate(ctx, m.ID); got.ExpiresOn == nil || *got.ExpiresOn != "2030-03-15" {
		t.Fatalf("expires_on %v", got.ExpiresOn)
	}
	expire := func(want int) {
		t.Helper()
		if n, err := s.ExpireMandates(ctx); err != nil || n != want {
			t.Fatalf("expired %d %v, want %d", n, err, want)
		}
	}
	now = day("2030-03-15").Add(22 * time.Hour) // 23:00 in Berlin, still the 15th
	expire(0)
	now = day("2030-03-16").Add(10 * time.Hour)
	expire(1)
	expire(0)
	got, err := s.Mandate(ctx, m.ID)
	if err != nil || got.Status != "EXPIRED" || got.EndedOn == nil || *got.EndedOn != "2030-03-16" || got.ExpiresOn != nil {
		t.Fatalf("mandate %+v %v", got, err)
	}
	var retain string
	var sub *string
	if err := s.db.QueryRow(`SELECT retain_until FROM mandates WHERE id = ?`, m.ID).Scan(&retain); err != nil || retain != "2031-05-16" {
		t.Fatalf("retain_until %q %v", retain, err)
	}
	if err := s.db.QueryRow(`SELECT sub FROM audit WHERE object_id = ? AND action = 'MANDATE_CHANGED' AND detail = 'EXPIRED'`, m.ID).Scan(&sub); err != nil || sub != nil {
		t.Fatalf("audit %v %v", sub, err)
	}
	if got, _ := s.Mandate(ctx, collected.ID); got.Status != "ACTIVE" {
		t.Fatalf("collected mandate %+v", got)
	}
	now = day("2031-09-01")
	expire(1)
}

// TestMigration0004 runs 0004 on a database of B2a with a mandate: it
// stays and reads as before, a second start changes nothing.
func TestMigration0004(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "beitraege.db")
	now := day("2027-02-01")
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	b2a := fstest.MapFS{}
	for _, name := range []string{"migrations/0001_init.sql", "migrations/0002_charges.sql", "migrations/0003_mandates.sql"} {
		body, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		b2a[name] = &fstest.MapFile{Data: body}
	}
	if err := migrate(ctx, db, b2a); err != nil {
		t.Fatal(err)
	}
	keys := testKeys(t, 1)
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO settings (id, proration, lead_days, prenotice_days, mandate_prefix, key_check, mandate_seq) VALUES (1, 'MONTHS', 2, 14, 'TSV', ?, 1)`, []any{keys.Check()}},
		{`INSERT INTO mandates (id, reference, holder_name, iban_enc, iban_hmac, iban_head, iban_last4, signed_on, status, created_at, updated_at)
			VALUES ('m1', 'TSV-1', 'Hilde', ?, ?, 'DE89', '3000', '2026-01-15', 'ACTIVE', '2026-01-15T00:00:00.000Z', '2026-01-15T00:00:00.000Z')`,
			[]any{keys.Seal("m1", ibanDE), keys.IBANHMAC(ibanDE)}},
		{`INSERT INTO payers (member, method, mandate_id) VALUES (?, 'DEBIT', 'm1')`, []any{anna}},
	} {
		if _, err := db.Exec(q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	s := keyStore(t, path, 1, &now)
	first := schema(t, s)
	m, err := s.Mandate(ctx, "m1")
	if err != nil || m.Reference != "TSV-1" || m.AmendPending || m.IBANChangedOn != nil || m.ExpiresOn == nil || *m.ExpiresOn != "2029-01-15" ||
		fmt.Sprint(m.Payers) != fmt.Sprint([]string{anna}) {
		t.Fatalf("mandate %+v %v", m, err)
	}
	if c, err := s.Creditor(ctx); err != nil || c != nil {
		t.Fatalf("creditor %+v %v", c, err)
	}
	var strict bool
	if err := s.db.QueryRow(`SELECT strict FROM pragma_table_list WHERE name = 'prenotices'`).Scan(&strict); err != nil || !strict {
		t.Fatalf("prenotices strict %v %v", strict, err)
	}
	if s.KeyState() != KeyOK {
		t.Fatalf("key state %v", s.KeyState())
	}
	s.Close()
	s = keyStore(t, path, 1, &now)
	if second := schema(t, s); second != first {
		t.Fatalf("second start changed the schema:\n%s\n---\n%s", first, second)
	}
}

// TestMandateColumnChecks: the database refuses half a creditor, an old
// IBAN without SMNDA and an IBAN as old creditor ID's form breaks.
func TestMandateColumnChecks(t *testing.T) {
	now := day("2027-02-01")
	s := keyStore(t, filepath.Join(t.TempDir(), "beitraege.db"), 1, &now)
	setPrefix(t, s)
	m := mustCreate(t, s, newMandate(ibanDE, anna))
	for _, q := range []string{
		`UPDATE settings SET creditor_id = 'DE98ZZZ09999999999'`,
		`UPDATE mandates SET old_iban_enc = x'00' WHERE id = '` + m.ID + `'`,
		`UPDATE mandates SET amend_smnda = 1 WHERE id = '` + m.ID + `'`,
		`UPDATE mandates SET amend_old_creditor_id = 'DE89 3704 0044' WHERE id = '` + m.ID + `'`,
		`INSERT INTO prenotices (id, mandate_id, created_at, amount_cents, due_on, source) VALUES ('p', '` + m.ID + `', 'x', 0, '2027-03-01', 'FORM')`,
		`INSERT INTO prenotices (id, mandate_id, created_at, amount_cents, due_on, source) VALUES ('p', '` + m.ID + `', 'x', 1, '2027-03-01', 'POST')`,
	} {
		if _, err := s.db.Exec(q); err == nil {
			t.Errorf("accepted: %s", q)
		}
	}
}

// TestMandatePlan: two children on one mandate of a parent, a yearly and
// a quarterly fee: from today the open charges and what the next runs
// would create, summed per day; past due days and charges already there
// are not counted twice, members of another mandate not at all.
func TestMandatePlan(t *testing.T) {
	ctx := context.Background()
	now := day("2027-05-10").Add(9 * time.Hour)
	s := keyStore(t, filepath.Join(t.TempDir(), "beitraege.db"), 1, &now)
	setPrefix(t, s)
	for _, r := range []FeeRate{
		{FeeTypeID: "fee-a", ValidFrom: "2020-01-01", AmountCents: 12000, PeriodKind: "YEAR", DueOffsetDays: 30},
		{FeeTypeID: "fee-q", ValidFrom: "2020-01-01", AmountCents: 3000, PeriodKind: "QUARTER", DueOffsetDays: 14},
	} {
		if _, err := s.CreateFeeRate(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	family := mustCreate(t, s, newMandate(ibanDE, ben, cleo))
	other := mustCreate(t, s, newMandate(ibanAT, dora))
	var snap Snapshot
	for _, m := range []string{ben, cleo, dora} {
		for _, ft := range []string{"fee-a", "fee-q"} {
			snap.Memberships = append(snap.Memberships, Membership{Member: m, DepartmentID: "dep-1", FeeTypeID: ft, StartedOn: "2020-01-01"})
		}
	}
	sub := "sub-kasse"
	charge := func(member, ft, period, due string, amount int64) Charge {
		c := Charge{Member: member, FeeTypeID: ft, DepartmentID: "dep-1", Period: period, Revision: 1, DueOn: due,
			BaseCents: amount, AmountCents: amount, CreatedBySub: &sub}
		if err := s.insertCharge(ctx, s.db, &c, now); err != nil {
			t.Fatal(err)
		}
		return c
	}
	part := charge(ben, "fee-q", "2027-Q3", "2027-07-15", 3000)
	if _, err := s.CreatePayment(ctx, Payment{ChargeID: part.ID, AmountCents: 1000, PaidOn: "2027-05-01", Method: "TRANSFER"}, sub); err != nil {
		t.Fatal(err)
	}
	paid := charge(cleo, "fee-q", "2027-Q3", "2027-07-15", 3000)
	if _, err := s.CreatePayment(ctx, Payment{ChargeID: paid.ID, AmountCents: 3000, PaidOn: "2027-05-01", Method: "TRANSFER"}, sub); err != nil {
		t.Fatal(err)
	}
	charge(cleo, "fee-a", "2027", "2027-01-31", 12000) // open, but due before today
	charge(cleo, "fee-a", "2026", "2027-07-15", 5000)  // late, on a day with another item

	if _, err := s.PutCreditor(ctx, Creditor{Name: "TSV", Address: "Weg 1\n12345 Ort", CreditorID: "DE98ZZZ09999999999", IBAN: ibanAT}, sub); err != nil {
		t.Fatal(err)
	}
	var form MandateForm
	if err := s.MandatePrintForm(ctx, family.ID, snap, sub, func(f MandateForm) error { form = f; return nil }); err != nil {
		t.Fatal(err)
	}
	want := "[{2027-07-15 7000 [{fee-a 2026 1 5000} {fee-q 2027-Q3 1 2000}]} {2027-10-15 6000 [{fee-q 2027-Q4 2 6000}]} " +
		"{2028-01-15 6000 [{fee-q 2028-Q1 2 6000}]} {2028-01-31 24000 [{fee-a 2028 2 24000}]} {2028-04-15 6000 [{fee-q 2028-Q2 2 6000}]} " +
		"{2028-07-15 6000 [{fee-q 2028-Q3 2 6000}]} {2028-10-15 6000 [{fee-q 2028-Q4 2 6000}]}]"
	if got := fmt.Sprint(form.Plan); got != want {
		t.Fatalf("plan %s\nwant %s", got, want)
	}
	if fmt.Sprint(form.Members) != fmt.Sprint([]string{ben, cleo}) || form.IBAN != ibanDE || form.HolderIsMember || form.CreditorID != "DE98ZZZ09999999999" {
		t.Fatalf("form %+v", form)
	}
	pn, err := s.Prenotices(ctx, family.ID)
	if err != nil || len(pn) != len(form.Plan) {
		t.Fatalf("prenotices %+v %v", pn, err)
	}
	for i, p := range pn {
		if p.DueOn != form.Plan[i].DueOn || p.AmountCents != form.Plan[i].AmountCents || p.Source != "FORM" {
			t.Errorf("prenotice %+v, plan %+v", p, form.Plan[i])
		}
	}
	if pn, _ := s.Prenotices(ctx, other.ID); len(pn) != 0 {
		t.Fatalf("other mandate %+v", pn)
	}
	// A failing render keeps nothing.
	boom := errors.New("render")
	if err := s.MandatePrintForm(ctx, family.ID, snap, sub, func(MandateForm) error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("render error %v", err)
	}
	if pn, _ := s.Prenotices(ctx, family.ID); len(pn) != len(form.Plan) {
		t.Fatalf("prenotices after a failed render %d", len(pn))
	}
}
