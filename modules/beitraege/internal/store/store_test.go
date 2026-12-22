package store

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"vereinos.org/vereinos/modules/beitraege/internal/store/storetest"
)

func open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), storetest.Migrated(t, filepath.Join(t.TempDir(), "beitraege.db")), Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func ptr[T any](v T) *T { return &v }

// schema returns the SQL of every object and the rows of
// schema_migrations, to compare two starts.
func schema(t *testing.T, s *Store) string {
	t.Helper()
	rows, err := s.db.Query(`SELECT type || ' ' || name || ' ' || coalesce(sql, '') FROM sqlite_schema ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var b strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		b.WriteString(line + "\n")
	}
	mig, err := s.db.Query(`SELECT version, name FROM schema_migrations ORDER BY version`)
	if err != nil {
		t.Fatal(err)
	}
	defer mig.Close()
	for mig.Next() {
		var v int
		var n string
		if err := mig.Scan(&v, &n); err != nil {
			t.Fatal(err)
		}
		b.WriteString(n + "\n")
	}
	return b.String()
}

func TestSchema(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "beitraege.db")
	s, err := Open(ctx, path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	first := schema(t, s)
	if !strings.Contains(first, "0001_init.sql") || !strings.Contains(first, "0002_charges.sql") || !strings.Contains(first, "0003_mandates.sql") ||
		!strings.Contains(first, "0004_creditor_amend.sql") || !strings.Contains(first, "0005_setup.sql") || !strings.Contains(first, "0006_collections.sql") {
		t.Fatalf("migrations not recorded:\n%s", first)
	}
	// Every table is STRICT.
	rows, err := s.db.Query(`SELECT name, strict FROM pragma_table_list WHERE schema = 'main' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		t.Fatal(err)
	}
	tables := map[string]bool{}
	for rows.Next() {
		var name string
		var strict bool
		if err := rows.Scan(&name, &strict); err != nil {
			t.Fatal(err)
		}
		tables[name] = strict
	}
	rows.Close()
	for _, want := range []string{"schema_migrations", "settings", "fee_rates", "reductions", "member_reductions", "payers",
		"charges", "payments", "member_holds", "mandates", "mandate_holds", "audit", "prenotices", "setup",
		"collections", "collection_items", "collection_item_charges", "ledger_state", "ledger_feed"} {
		strict, ok := tables[want]
		if !ok || !strict {
			t.Errorf("table %s: present %v, strict %v", want, ok, strict)
		}
	}
	if len(tables) != 19 {
		t.Errorf("tables %v", tables)
	}
	var mandate int
	if err := s.db.QueryRow(`SELECT count(*) FROM pragma_table_info('payers') WHERE name = 'mandate_id'`).Scan(&mandate); err != nil || mandate != 1 {
		t.Errorf("payers.mandate_id: %d %v", mandate, err)
	}
	if !strings.Contains(first, "trigger audit_retained") {
		t.Errorf("no audit trigger:\n%s", first)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(ctx, path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if second := schema(t, s); second != first {
		t.Fatalf("second start changed the schema:\n%s\n---\n%s", first, second)
	}
}

func TestSchemaTooNew(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "beitraege.db")
	s, err := Open(ctx, path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO schema_migrations (version, name) VALUES (99, '0099_future.sql')`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := Open(ctx, path, Options{}); !errors.Is(err, ErrSchemaTooNew) {
		t.Fatalf("err %v", err)
	}
}

func TestMigrationsInSequence(t *testing.T) {
	db, err := openDB(context.Background(), filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	gap := fstest.MapFS{"migrations/0001_a.sql": {Data: []byte("SELECT 1")}, "migrations/0003_c.sql": {Data: []byte("SELECT 1")}}
	if err := migrate(context.Background(), db, gap); err == nil || !strings.Contains(err.Error(), "out of sequence") {
		t.Fatalf("err %v", err)
	}
}

func TestSettings(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	got, err := s.Settings(ctx)
	if err != nil || got != DefaultSettings {
		t.Fatalf("defaults %+v %v", got, err)
	}
	want := Settings{Proration: "FULL", LeadDays: 10, PrenoticeDays: 1, MandatePrefix: ptr("VFL1")}
	if err := s.PutSettings(ctx, want); err != nil {
		t.Fatal(err)
	}
	got, err = s.Settings(ctx)
	if err != nil || got.Proration != "FULL" || got.LeadDays != 10 || got.PrenoticeDays != 1 || *got.MandatePrefix != "VFL1" {
		t.Fatalf("got %+v %v", got, err)
	}
	for _, bad := range []Settings{
		{Proration: "HALF", LeadDays: 2, PrenoticeDays: 14},
		{Proration: "MONTHS", LeadDays: 0, PrenoticeDays: 14},
		{Proration: "MONTHS", LeadDays: 11, PrenoticeDays: 14},
		{Proration: "MONTHS", LeadDays: 2, PrenoticeDays: 0},
		{Proration: "MONTHS", LeadDays: 2, PrenoticeDays: 61},
		{Proration: "MONTHS", LeadDays: 2, PrenoticeDays: 14, MandatePrefix: ptr("")},
		{Proration: "MONTHS", LeadDays: 2, PrenoticeDays: 14, MandatePrefix: ptr("vfl")},
		{Proration: "MONTHS", LeadDays: 2, PrenoticeDays: 14, MandatePrefix: ptr("ABCDEFGHIJK")},
	} {
		if err := s.PutSettings(ctx, bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	// The database refuses what the API refuses.
	if _, err := s.db.Exec(`UPDATE settings SET mandate_prefix = 'a-b'`); err == nil {
		t.Error("CHECK of mandate_prefix")
	}
}

func rate(ft, from string, cents int64, kind string, offset int) FeeRate {
	return FeeRate{FeeTypeID: ft, ValidFrom: from, AmountCents: cents, PeriodKind: kind, DueOffsetDays: offset}
}

func TestFeeRateValidate(t *testing.T) {
	for _, tc := range []struct {
		name string
		r    FeeRate
		ok   bool
	}{
		{"year", rate("ft", "2027-01-01", 12000, "YEAR", 364), true},
		{"zero amount", rate("ft", "2027-01-01", 0, "YEAR", 0), true},
		{"max amount", rate("ft", "2027-01-01", 10_000_000, "MONTH", 27), true},
		{"quarter", rate("ft", "2027-04-01", 1, "QUARTER", 89), true},
		{"half", rate("ft", "2027-07-01", 1, "HALF", 180), true},
		{"negative", rate("ft", "2027-01-01", -1, "YEAR", 0), false},
		{"too much", rate("ft", "2027-01-01", 10_000_001, "YEAR", 0), false},
		{"second of month", rate("ft", "2027-01-02", 1, "YEAR", 0), false},
		{"no date", rate("ft", "2027-1-01", 1, "YEAR", 0), false},
		{"month 13", rate("ft", "2027-13-01", 1, "YEAR", 0), false},
		{"year offset", rate("ft", "2027-01-01", 1, "YEAR", 365), false},
		{"half offset", rate("ft", "2027-01-01", 1, "HALF", 181), false},
		{"quarter offset", rate("ft", "2027-01-01", 1, "QUARTER", 90), false},
		{"month offset", rate("ft", "2027-01-01", 1, "MONTH", 28), false},
		{"negative offset", rate("ft", "2027-01-01", 1, "MONTH", -1), false},
		{"kind", rate("ft", "2027-01-01", 1, "WEEK", 0), false},
		{"no fee type", rate("", "2027-01-01", 1, "YEAR", 0), false},
		{"space in fee type", rate("a b", "2027-01-01", 1, "YEAR", 0), false},
		{"long fee type", rate(strings.Repeat("a", 65), "2027-01-01", 1, "YEAR", 0), false},
	} {
		if err := tc.r.Validate(); (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}

func TestFeeRates(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	b, err := s.CreateFeeRate(ctx, rate("b", "2027-01-01", 100, "YEAR", 0))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateFeeRate(ctx, rate("a", "2028-01-01", 200, "YEAR", 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateFeeRate(ctx, rate("a", "2027-01-01", 150, "YEAR", 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateFeeRate(ctx, rate("b", "2027-01-01", 1, "MONTH", 0)); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate: %v", err)
	}
	got, err := s.FeeRates(ctx)
	if err != nil || len(got) != 3 || got[0].FeeTypeID != "a" || got[0].ValidFrom != "2027-01-01" || got[1].ValidFrom != "2028-01-01" || got[2].FeeTypeID != "b" {
		t.Fatalf("order %+v %v", got, err)
	}
	// Moving a onto b's start conflicts, keeping its own start does not.
	moved := got[0]
	moved.FeeTypeID = "b"
	if _, err := s.UpdateFeeRate(ctx, moved); !errors.Is(err, ErrConflict) {
		t.Fatalf("update onto other: %v", err)
	}
	b.AmountCents = 999
	if _, err := s.UpdateFeeRate(ctx, b); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateFeeRate(ctx, FeeRate{ID: "none", FeeTypeID: "x", ValidFrom: "2027-01-01", PeriodKind: "YEAR"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update unknown: %v", err)
	}
	if err := s.DeleteFeeRate(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteFeeRate(ctx, b.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
}

func TestReductionValidate(t *testing.T) {
	for _, tc := range []struct {
		r  Reduction
		ok bool
	}{
		{Reduction{Name: "Schüler", Kind: "PERCENT", Value: 50}, true},
		{Reduction{Name: strings.Repeat("ä", 64), Kind: "PERCENT", Value: 100}, true},
		{Reduction{Name: "x", Kind: "FIXED", Value: 10_000_000}, true},
		{Reduction{Name: "", Kind: "PERCENT", Value: 50}, false},
		{Reduction{Name: "   ", Kind: "PERCENT", Value: 50}, false},
		{Reduction{Name: strings.Repeat("ä", 65), Kind: "PERCENT", Value: 50}, false},
		{Reduction{Name: "a‮b", Kind: "PERCENT", Value: 50}, false},
		{Reduction{Name: "a\nb", Kind: "PERCENT", Value: 50}, false},
		{Reduction{Name: "x", Kind: "PERCENT", Value: 0}, false},
		{Reduction{Name: "x", Kind: "PERCENT", Value: 101}, false},
		{Reduction{Name: "x", Kind: "FIXED", Value: 0}, false},
		{Reduction{Name: "x", Kind: "FIXED", Value: 10_000_001}, false},
		{Reduction{Name: "x", Kind: "OTHER", Value: 1}, false},
	} {
		if err := tc.r.Validate(); (err == nil) != tc.ok {
			t.Errorf("%+v: %v", tc.r, err)
		}
	}
}

const (
	anna = "AnnaAnnaAnnaAnnaAnnaAnnaAnnaAnnaAnnaAnnaAnn"
	ben  = "BenBenBenBenBenBenBenBenBenBenBenBenBenBenB"
	cleo = "CleoCleoCleoCleoCleoCleoCleoCleoCleoCleoCle"
	dora = "DoraDoraDoraDoraDoraDoraDoraDoraDoraDoraDor"
)

func TestReductions(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	student, err := s.CreateReduction(ctx, Reduction{Name: "Schüler", Kind: "PERCENT", Value: 50, NeedsProof: true})
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.CreateReduction(ctx, Reduction{Name: "Ehrenamt", Kind: "FIXED", Value: 1000})
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.Reductions(ctx)
	if err != nil || len(list) != 2 || list[0].Name != "Ehrenamt" {
		t.Fatalf("%+v %v", list, err)
	}
	mr, err := s.CreateMemberReduction(ctx, MemberReduction{Member: anna, ReductionID: student.ID, ValidFrom: "2027-01-01", ProofCheckedOn: ptr("2026-12-01")})
	if err != nil {
		t.Fatal(err)
	}
	// Proof only where one is needed.
	if _, err := s.CreateMemberReduction(ctx, MemberReduction{Member: ben, ReductionID: other.ID, ValidFrom: "2027-01-01", ProofCheckedOn: ptr("2026-12-01")}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("proof without need: %v", err)
	}
	if _, err := s.CreateMemberReduction(ctx, MemberReduction{Member: ben, ReductionID: "none", ValidFrom: "2027-01-01"}); !errors.Is(err, ErrUnknownReduction) {
		t.Fatalf("unknown reduction: %v", err)
	}
	// Taking the proof away while a member has a checked proof.
	student.NeedsProof = false
	if _, err := s.UpdateReduction(ctx, student); !errors.Is(err, ErrInUse) {
		t.Fatalf("needs_proof off: %v", err)
	}
	if err := s.DeleteReduction(ctx, student.ID); !errors.Is(err, ErrInUse) {
		t.Fatalf("delete in use: %v", err)
	}
	if err := s.DeleteMemberReduction(ctx, mr.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteReduction(ctx, student.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteReduction(ctx, student.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
}

func TestMemberReductionOverlap(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	r, err := s.CreateReduction(ctx, Reduction{Name: "Familie", Kind: "PERCENT", Value: 20})
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.CreateMemberReduction(ctx, MemberReduction{Member: anna, ReductionID: r.ID, ValidFrom: "2027-01-01", ValidTo: ptr("2027-06-30")})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		from     string
		to       *string
		overlaps bool
	}{
		{"before", "2026-01-01", ptr("2026-12-31"), false},
		{"touching end", "2026-01-01", ptr("2027-01-01"), true},
		{"inside", "2027-03-01", ptr("2027-03-31"), true},
		{"open start before", "2026-06-01", nil, true},
		{"after", "2027-07-01", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, err := s.CreateMemberReduction(ctx, MemberReduction{Member: anna, ReductionID: r.ID, ValidFrom: tc.from, ValidTo: tc.to})
			if tc.overlaps {
				if !errors.Is(err, ErrOverlap) {
					t.Fatalf("err %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := s.DeleteMemberReduction(ctx, m.ID); err != nil {
				t.Fatal(err)
			}
		})
	}
	// Another member may overlap; the row itself does not count.
	if _, err := s.CreateMemberReduction(ctx, MemberReduction{Member: ben, ReductionID: r.ID, ValidFrom: "2027-01-01"}); err != nil {
		t.Fatal(err)
	}
	first.ValidTo = ptr("2027-12-31")
	if _, err := s.UpdateMemberReduction(ctx, first); err != nil {
		t.Fatal(err)
	}
	bad := first
	bad.ValidTo = ptr("2026-12-31")
	if _, err := s.UpdateMemberReduction(ctx, bad); !errors.Is(err, ErrInvalid) {
		t.Fatalf("valid_to < valid_from: %v", err)
	}
	list, err := s.MemberReductions(ctx, anna)
	if err != nil || len(list) != 1 || *list[0].ValidTo != "2027-12-31" {
		t.Fatalf("%+v %v", list, err)
	}
}

func TestPayerChains(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	put := func(member string, payer *string) error {
		_, err := s.PutPayer(ctx, Payer{Member: member, PayerMember: payer, Method: "DEBIT"}, "sub-kasse")
		return err
	}
	if err := put(anna, nil); err != nil {
		t.Fatal(err)
	}
	if err := put(ben, ptr(anna)); err != nil {
		t.Fatal(err)
	}
	if err := put(cleo, ptr(anna)); err != nil {
		t.Fatal(err)
	}
	// Dora would pay through Ben, who has a payer himself.
	if err := put(dora, ptr(ben)); !errors.Is(err, ErrPayerChain) {
		t.Fatalf("payer has a payer: %v", err)
	}
	// Anna pays for others and cannot get a payer herself.
	if err := put(anna, ptr(dora)); !errors.Is(err, ErrPayerChain) {
		t.Fatalf("member pays for others: %v", err)
	}
	if err := put(anna, ptr(anna)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("self as payer: %v", err)
	}
	// Anna paying herself stays possible.
	if _, err := s.PutPayer(ctx, Payer{Member: anna, Method: "TRANSFER"}, "sub-other"); err != nil {
		t.Fatal(err)
	}
	list, err := s.Payers(ctx, "")
	if err != nil || len(list) != 3 || list[0].Member != anna || *list[0].UpdatedBySub != "sub-other" || list[0].Method != "TRANSFER" {
		t.Fatalf("%+v %v", list, err)
	}
	if err := s.DeletePayer(ctx, cleo, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeletePayer(ctx, cleo, "sub-kasse"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
}

// TestEraseMember: a parent paying for two children leaves the module;
// the children keep their rows without payer.
func TestEraseMember(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	r, err := s.CreateReduction(ctx, Reduction{Name: "Familie", Kind: "PERCENT", Value: 20})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{anna, ben} {
		if _, err := s.CreateMemberReduction(ctx, MemberReduction{Member: m, ReductionID: r.ID, ValidFrom: "2027-01-01"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.PutPayer(ctx, Payer{Member: anna, Method: "DEBIT"}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	for _, child := range []string{ben, cleo} {
		if _, err := s.PutPayer(ctx, Payer{Member: child, PayerMember: ptr(anna), Method: "DEBIT"}, "sub-kasse"); err != nil {
			t.Fatal(err)
		}
	}
	ex, err := s.ExportMember(ctx, anna)
	if err != nil || len(ex.Reductions) != 1 || ex.Reductions[0].Name != "Familie" || ex.Payer == nil || ex.Payer.PaidByOtherMember || ex.PaysForCount != 2 {
		t.Fatalf("export %+v %v", ex, err)
	}
	ex, err = s.ExportMember(ctx, ben)
	if err != nil || ex.Payer == nil || !ex.Payer.PaidByOtherMember || ex.PaysForCount != 0 {
		t.Fatalf("export child %+v %v", ex, err)
	}
	e, err := s.EraseMember(ctx, anna)
	if err != nil || e.Rows != 4 || e.Held || len(e.Retained()) != 0 {
		t.Fatalf("erase %+v %v", e, err)
	}
	ex, err = s.ExportMember(ctx, anna)
	if err != nil || len(ex.Reductions) != 0 || ex.Payer != nil || ex.PaysForCount != 0 {
		t.Fatalf("export after erase %+v %v", ex, err)
	}
	payers, err := s.Payers(ctx, "")
	if err != nil || len(payers) != 2 {
		t.Fatalf("%+v %v", payers, err)
	}
	for _, p := range payers {
		if p.PayerMember != nil {
			t.Errorf("%s still has payer %s", p.Member, *p.PayerMember)
		}
	}
	if mr, err := s.MemberReductions(ctx, ben); err != nil || len(mr) != 1 {
		t.Fatalf("Ben's reduction %+v %v", mr, err)
	}
	if e, err := s.EraseMember(ctx, anna); err != nil || e != (Erased{}) {
		t.Fatalf("second erase %+v %v", e, err)
	}
}

func TestAccount(t *testing.T) {
	ctx := context.Background()
	s := open(t)
	if _, err := s.PutPayer(ctx, Payer{Member: anna, Method: "DEBIT"}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutPayer(ctx, Payer{Member: ben, PayerMember: ptr(anna), Method: "TRANSFER"}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutPayer(ctx, Payer{Member: cleo, Method: "DEBIT"}, "sub-other"); err != nil {
		t.Fatal(err)
	}
	ex, err := s.ExportAccount(ctx, "sub-kasse")
	if err != nil || len(ex.PayersUpdated) != 2 || !ex.PayersUpdated[0].PaysSelf || ex.PayersUpdated[1].PaysSelf || ex.PayersUpdated[1].UpdatedBySub != "sub-kasse" {
		t.Fatalf("%+v %v", ex, err)
	}
	if n, audit, err := s.EraseAccount(ctx, "sub-kasse"); err != nil || n != 2 || audit {
		t.Fatalf("erase %d %v %v", n, audit, err)
	}
	if ex, err := s.ExportAccount(ctx, "sub-kasse"); err != nil || len(ex.PayersUpdated) != 0 {
		t.Fatalf("%+v %v", ex, err)
	}
	payers, _ := s.Payers(ctx, "")
	if len(payers) != 3 || payers[0].UpdatedBySub != nil || *payers[2].UpdatedBySub != "sub-other" {
		t.Fatalf("%+v", payers)
	}
}
