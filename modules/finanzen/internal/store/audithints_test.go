package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// hintFixture is clockFixture on 2026-06-01 with the cash boxes K
// (LEDGER), K2 (LEDGER, "Kasse Jugend") and the open till T ("Theke"),
// each opening 2026 with 1000.00, and the bank B with 1000.00.
type hintFixture struct {
	fixture
	clock    *clock
	k2, till string
}

func newHintFixture(t *testing.T) hintFixture {
	t.Helper()
	f, c := clockFixture(t, noon("2026-06-01"), Options{})
	ctx := context.Background()
	hf := hintFixture{fixture: f, clock: c}
	for _, a := range []struct {
		code, name, mode string
		id               *string
	}{{"KJ", "Kasse Jugend", CashLedger, &hf.k2}, {"T", "Theke", CashOpenTill, &hf.till}} {
		acc, err := f.s.CreateAccount(ctx, AccountInput{Code: a.code, Name: a.name, Kind: KindCash, CashMode: ptr(a.mode)}, "sub-setup")
		if err != nil {
			t.Fatal(err)
		}
		*a.id = acc.ID
	}
	for _, id := range []string{f.bank, f.cash, hf.k2, hf.till} {
		f.opening(t, id, 2026, 100_000)
	}
	return hf
}

// at sets the clock to the time hh:mm of day in Berlin (summer, UTC+2).
func (f hintFixture) at(day string, hh, mm int) {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		panic(err)
	}
	f.clock.set(d.Add(time.Duration(hh-2)*time.Hour + time.Duration(mm)*time.Minute))
}

// transfer books 10.00 from one account to another on day, as now.
func (f hintFixture) transfer(t *testing.T, from, to, day string) Entry {
	t.Helper()
	out := f.book(t, NewEntry{Kind: BookTransfer, AccountID: from, ToAccountID: &to, BookedOn: day, Text: "Wechselgeld", AmountCents: 1_000})
	for _, e := range out {
		if e.Kind == KindTransferOut {
			return e
		}
	}
	t.Fatalf("%+v", out)
	return Entry{}
}

// countAt counts account on day as now with diff cents against the book;
// a difference of a ledger box goes to cash_difference with a reason.
func (f hintFixture) countAt(t *testing.T, account, day string, diff int64) Count {
	t.Helper()
	ctx := context.Background()
	p, err := f.s.CountPreview(ctx, account, day)
	if err != nil {
		t.Fatal(err)
	}
	in := CountInput{CountedOn: day, Denominations: coins(p.BookCents + diff), BookCents: p.BookCents}
	if diff != 0 {
		in.Lines, in.Reason = []NewLine{{Area: "IDEELL", CategoryID: f.both, AmountCents: max(diff, -diff)}}, ptr("Fehlbetrag")
	}
	c, err := f.s.SaveCount(ctx, account, in, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func (f hintFixture) hints(t *testing.T, year int) AuditList[AuditHint] {
	t.Helper()
	p, err := f.s.AuditPage(context.Background(), year)
	if err != nil {
		t.Fatal(err)
	}
	return p.Hints
}

// hintShort is a hint as "RULE DOC_NO amount [to counted_on]".
func hintShort(h AuditHint) string {
	s := fmt.Sprintf("%s %s %d", h.Rule, h.DocNo, h.AmountCents)
	if h.ToAccountID != "" || h.CountedOn != "" {
		s += " " + h.ToAccountID + " " + h.CountedOn
	}
	return s
}

func hintList(l AuditList[AuditHint]) []string {
	out := []string{}
	for _, h := range l.Items {
		out = append(out, hintShort(h))
	}
	return out
}

// hintBefore is the TRANSFER_BEFORE_COUNT hint of e to the account to and the
// count on counted.
func hintBefore(e Entry, to, counted string) string {
	return hintShort(AuditHint{Rule: HintTransferBeforeCount, DocNo: e.DocNo, AmountCents: -e.AmountCents, ToAccountID: to, CountedOn: counted})
}

// hintCategory is the CASH_DIFFERENCE_CATEGORY hint of e.
func hintCategory(e Entry) string {
	cents := e.AmountCents
	if e.Kind == KindOut {
		cents = -cents
	}
	return hintShort(AuditHint{Rule: HintCashDifferenceCategory, DocNo: e.DocNo, AmountCents: cents})
}

// The day of the counts of TestHintTransferBeforeCount and the days
// around it.
const (
	hintDay = "2026-06-15"
)

// hintDayAt is hintDay plus offset days.
func hintDayAt(offset int) string {
	d, _ := time.Parse(time.DateOnly, hintDay)
	return d.AddDate(0, 0, offset).Format(time.DateOnly)
}

// TestHintTransferBeforeCount: rule (b) with its limits (AK 2).
func TestHintTransferBeforeCount(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		// setup returns the hints expected for 2026.
		setup func(t *testing.T, f hintFixture) []string
	}{
		{"on the day of the count", func(t *testing.T, f hintFixture) []string {
			f.at(hintDay, 9, 0)
			e := f.transfer(t, f.cash, f.till, hintDay)
			f.at(hintDay, 18, 0)
			f.countAt(t, f.cash, hintDay, 0)
			return []string{hintBefore(e, f.till, hintDay)}
		}},
		{"3 days before", func(t *testing.T, f hintFixture) []string {
			f.at(hintDayAt(-3), 12, 0)
			e := f.transfer(t, f.cash, f.till, hintDayAt(-3))
			f.at(hintDay, 12, 0)
			f.countAt(t, f.cash, hintDay, 0)
			return []string{hintBefore(e, f.till, hintDay)}
		}},
		{"4 days before", func(t *testing.T, f hintFixture) []string {
			f.at(hintDayAt(-4), 12, 0)
			f.transfer(t, f.cash, f.till, hintDayAt(-4))
			f.at(hintDay, 12, 0)
			f.countAt(t, f.cash, hintDay, 0)
			return nil
		}},
		{"booked 10 days back, written the day before", func(t *testing.T, f hintFixture) []string {
			f.at(hintDayAt(-1), 12, 0)
			e := f.transfer(t, f.cash, f.till, hintDayAt(-10))
			f.at(hintDay, 12, 0)
			f.countAt(t, f.cash, hintDay, 0)
			return []string{hintBefore(e, f.till, hintDay)}
		}},
		{"written at 00:30 in Berlin 3 days before (the day before in UTC)", func(t *testing.T, f hintFixture) []string {
			f.at(hintDayAt(-3), 0, 30)
			e := f.transfer(t, f.cash, f.till, hintDayAt(-10))
			f.at(hintDay, 12, 0)
			f.countAt(t, f.cash, hintDay, 0)
			return []string{hintBefore(e, f.till, hintDay)}
		}},
		{"written at 23:30 in Berlin 4 days before", func(t *testing.T, f hintFixture) []string {
			f.at(hintDayAt(-4), 23, 30)
			f.transfer(t, f.cash, f.till, hintDayAt(-10))
			f.at(hintDay, 12, 0)
			f.countAt(t, f.cash, hintDay, 0)
			return nil
		}},
		{"written after the count", func(t *testing.T, f hintFixture) []string {
			f.at(hintDay, 12, 0)
			f.countAt(t, f.cash, hintDay, 0)
			f.at(hintDay, 12, 30)
			f.transfer(t, f.cash, f.till, hintDay)
			return nil
		}},
		{"booked after the day of the count", func(t *testing.T, f hintFixture) []string {
			f.at(hintDayAt(1), 12, 0)
			f.transfer(t, f.cash, f.till, hintDayAt(1))
			f.at(hintDayAt(2), 12, 0)
			f.countAt(t, f.cash, hintDay, 0)
			return nil
		}},
		{"to the bank", func(t *testing.T, f hintFixture) []string {
			f.at(hintDayAt(-1), 12, 0)
			f.transfer(t, f.cash, f.bank, hintDayAt(-1))
			f.at(hintDay, 12, 0)
			f.countAt(t, f.cash, hintDay, 0)
			return nil
		}},
		{"to another ledger cash box", func(t *testing.T, f hintFixture) []string {
			f.at(hintDayAt(-1), 12, 0)
			e := f.transfer(t, f.cash, f.k2, hintDayAt(-1))
			f.at(hintDay, 12, 0)
			f.countAt(t, f.cash, hintDay, 0)
			return []string{hintBefore(e, f.k2, hintDay)}
		}},
		{"from the bank", func(t *testing.T, f hintFixture) []string {
			f.at(hintDayAt(-1), 12, 0)
			f.transfer(t, f.bank, f.cash, hintDayAt(-1))
			f.at(hintDay, 12, 0)
			f.countAt(t, f.cash, hintDay, 0)
			return nil
		}},
		{"count of an open till", func(t *testing.T, f hintFixture) []string {
			f.at(hintDayAt(-1), 12, 0)
			f.transfer(t, f.till, f.cash, hintDayAt(-1))
			f.at(hintDay, 12, 0)
			f.countAt(t, f.till, hintDay, 0)
			return nil
		}},
		{"open till at the count, ledger today", func(t *testing.T, f hintFixture) []string {
			f.at(hintDayAt(-1), 12, 0)
			f.transfer(t, f.till, f.cash, hintDayAt(-1))
			f.at(hintDay, 12, 0)
			f.countAt(t, f.till, hintDay, 0)
			f.at(hintDay, 13, 0)
			if _, err := f.s.PatchAccount(ctx, f.till, AccountPatch{CashMode: Opt[string]{Set: true, Value: ptr(CashLedger)}}, "sub-setup"); err != nil {
				t.Fatal(err)
			}
			return nil
		}},
		{"ledger at the count, open till today", func(t *testing.T, f hintFixture) []string {
			f.at(hintDayAt(-1), 12, 0)
			e := f.transfer(t, f.cash, f.till, hintDayAt(-1))
			f.at(hintDay, 12, 0)
			f.countAt(t, f.cash, hintDay, 0)
			f.at(hintDay, 13, 0)
			if _, err := f.s.PatchAccount(ctx, f.cash, AccountPatch{CashMode: Opt[string]{Set: true, Value: ptr(CashOpenTill)}}, "sub-setup"); err != nil {
				t.Fatal(err)
			}
			return []string{hintBefore(e, f.till, hintDay)}
		}},
		{"return of a cash box closing", func(t *testing.T, f hintFixture) []string {
			f.at(hintDay, 9, 0)
			e := f.transfer(t, f.cash, f.till, hintDay)
			// The mark CloseCashBox writes, on an entry that would be a hit
			// without it.
			if _, err := f.s.db.Exec(`INSERT INTO cash_box_closings (entry_id, account_id, closed_on, created_at, retain_until)
				SELECT id, account_id, booked_on, created_at, retain_until FROM entries WHERE id = ?`, e.ID); err != nil {
				t.Fatal(err)
			}
			f.at(hintDay, 18, 0)
			f.countAt(t, f.cash, hintDay, 0)
			return nil
		}},
		{"reversal", func(t *testing.T, f hintFixture) []string {
			f.at(hintDayAt(-20), 12, 0)
			e := f.transfer(t, f.cash, f.k2, hintDayAt(-20))
			f.at(hintDayAt(-1), 12, 0)
			// The reversal books 10.00 from K2 back to K.
			if _, err := f.s.ReverseEntry(ctx, e.ID, hintDayAt(-1), "Falsche Kasse", "sub-kasse"); err != nil {
				t.Fatal(err)
			}
			f.at(hintDay, 12, 0)
			f.countAt(t, f.k2, hintDay, 0)
			return nil
		}},
		{"reversed original", func(t *testing.T, f hintFixture) []string {
			f.at(hintDayAt(-1), 12, 0)
			e := f.transfer(t, f.cash, f.till, hintDayAt(-1))
			if _, err := f.s.ReverseEntry(ctx, e.ID, hintDayAt(-1), "Doppelt", "sub-kasse"); err != nil {
				t.Fatal(err)
			}
			f.at(hintDay, 12, 0)
			f.countAt(t, f.cash, hintDay, 0)
			return []string{hintBefore(e, f.till, hintDay)}
		}},
		{"count with a difference", func(t *testing.T, f hintFixture) []string {
			f.at(hintDayAt(-1), 12, 0)
			e := f.transfer(t, f.cash, f.till, hintDayAt(-1))
			f.at(hintDay, 12, 0)
			f.countAt(t, f.cash, hintDay, -500)
			return []string{hintBefore(e, f.till, hintDay)}
		}},
		{"two counts", func(t *testing.T, f hintFixture) []string {
			f.at(hintDayAt(-3), 12, 0)
			e := f.transfer(t, f.cash, f.till, hintDayAt(-3))
			f.at(hintDayAt(-2), 12, 0)
			f.countAt(t, f.cash, hintDayAt(-2), 0)
			f.at(hintDay, 12, 0)
			f.countAt(t, f.cash, hintDay, 0)
			return []string{hintBefore(e, f.till, hintDayAt(-2))}
		}},
		{"two transfers in order of the chain", func(t *testing.T, f hintFixture) []string {
			f.at(hintDayAt(-1), 12, 0)
			e1 := f.transfer(t, f.cash, f.k2, hintDayAt(-1))
			e2 := f.transfer(t, f.cash, f.till, hintDayAt(-2))
			f.at(hintDay, 12, 0)
			f.countAt(t, f.cash, hintDay, 0)
			return []string{hintBefore(e1, f.k2, hintDay), hintBefore(e2, f.till, hintDay)}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newHintFixture(t)
			want := tc.setup(t, f)
			if want == nil {
				want = []string{}
			}
			got := f.hints(t, 2026)
			if g := hintList(got); !slices.Equal(g, want) || got.Count != len(want) || got.Truncated {
				t.Fatalf("got %v (%d), want %v", g, got.Count, want)
			}
		})
	}
}

// TestHintAcrossYears: a transfer on 2026-12-30 and a count of the box on
// 2027-01-02 are not linked, in neither year (AK 2).
func TestHintAcrossYears(t *testing.T) {
	f := newHintFixture(t)
	f.at("2026-12-30", 12, 0)
	f.transfer(t, f.cash, f.till, "2026-12-30")
	if _, err := f.s.OpenYear(context.Background(), 2027, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	f.opening(t, f.cash, 2027, 99_000)
	f.at("2027-01-02", 12, 0)
	f.countAt(t, f.cash, "2027-01-02", 0)
	for _, year := range []int{2026, 2027} {
		if got := f.hints(t, year); got.Count != 0 || len(got.Items) != 0 {
			t.Fatalf("%d: %+v", year, got)
		}
	}
}

// TestHintCashDifferenceCategory: rule (a) (AK 1).
func TestHintCashDifferenceCategory(t *testing.T) {
	ctx := context.Background()
	line := func(category string, cents int64) NewLine {
		return NewLine{Area: "IDEELL", CategoryID: category, AmountCents: cents}
	}
	entry := func(kind, account string, lines ...NewLine) NewEntry {
		return NewEntry{Kind: kind, AccountID: account, BookedOn: "2026-06-01", Text: "Ausgleich", Lines: lines}
	}
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, f hintFixture) []string
	}{
		{"expense", func(t *testing.T, f hintFixture) []string {
			return []string{hintCategory(f.book(t, entry(BookOut, f.cash, line(f.both, 500)))[0])}
		}},
		{"income on the bank", func(t *testing.T, f hintFixture) []string {
			return []string{hintCategory(f.book(t, entry(BookIn, f.bank, line(f.both, 500)))[0])}
		}},
		{"category renamed and deactivated", func(t *testing.T, f hintFixture) []string {
			e := f.book(t, entry(BookOut, f.cash, line(f.both, 500)))[0]
			if _, err := f.s.PatchCategory(ctx, f.both, CategoryPatch{NameDe: Opt[string]{Set: true, Value: ptr("Sonstiges")},
				Active: Opt[bool]{Set: true, Value: ptr(false)}}, "sub-setup"); err != nil {
				t.Fatal(err)
			}
			return []string{hintCategory(e)}
		}},
		{"another category named Kassendifferenz", func(t *testing.T, f hintFixture) []string {
			if _, err := f.s.PatchCategory(ctx, f.both, CategoryPatch{NameDe: Opt[string]{Set: true, Value: ptr("Differenz der Kasse")}}, "sub-setup"); err != nil {
				t.Fatal(err)
			}
			other, err := f.s.CreateCategory(ctx, CategoryInput{Key: "shortfall", NameDe: "Kassendifferenz", Direction: DirOut, DefaultArea: "IDEELL"}, "sub-setup")
			if err != nil {
				t.Fatal(err)
			}
			f.book(t, entry(BookOut, f.cash, line(other.ID, 500)))
			return nil
		}},
		{"several lines", func(t *testing.T, f hintFixture) []string {
			return []string{hintCategory(f.book(t, entry(BookOut, f.cash, line(f.out, 300), line(f.both, 200), line(f.both, 100)))[0])}
		}},
		{"difference of a count", func(t *testing.T, f hintFixture) []string {
			f.countAt(t, f.cash, "2026-06-01", -500)
			return nil
		}},
		{"difference of a count confirmed under four eyes", func(t *testing.T, f hintFixture) []string {
			f.setFourEyes(t, true)
			p, err := f.s.CountPreview(ctx, f.cash, "2026-06-01")
			if err != nil {
				t.Fatal(err)
			}
			a, err := f.s.RequestCountDifference(ctx, f.cash, CountInput{CountedOn: "2026-06-01", Denominations: coins(p.BookCents - 500),
				BookCents: p.BookCents, Lines: []NewLine{line(f.both, 500)}, Reason: ptr("Fehlbetrag")}, "sub-kasse")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-zweite"); err != nil {
				t.Fatal(err)
			}
			if n := f.count(t, `SELECT count(*) FROM cash_counts WHERE entry_id IS NOT NULL`); n != 1 {
				t.Fatalf("%d counts with an entry", n)
			}
			return nil
		}},
		{"reversal", func(t *testing.T, f hintFixture) []string {
			e := f.book(t, entry(BookOut, f.cash, line(f.both, 500)))[0]
			if _, err := f.s.ReverseEntry(ctx, e.ID, "2026-06-01", "Doppelt", "sub-kasse"); err != nil {
				t.Fatal(err)
			}
			// The reversal is under "Stornos"; the original stays a hit.
			return []string{hintCategory(e)}
		}},
		{"other categories", func(t *testing.T, f hintFixture) []string {
			f.book(t, entry(BookOut, f.cash, line(f.out, 500)), entry(BookIn, f.bank, line(f.in, 500)))
			return nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newHintFixture(t)
			want := tc.setup(t, f)
			if want == nil {
				want = []string{}
			}
			got := f.hints(t, 2026)
			if g := hintList(got); !slices.Equal(g, want) || got.Count != len(want) {
				t.Fatalf("got %v, want %v", g, want)
			}
		})
	}
}

// TestHintCarryCorrection: the carry correction on cash_difference is no
// hint of the year it lies in (AK 1).
func TestHintCarryCorrection(t *testing.T) {
	f := newClosingFixture(t)
	conflictCounted(t, f)
	f.clock.set(noon("2026-01-05"))
	got, err := f.closeWith(t, CarryCorrectionInput{AccountID: f.cash, Area: "WGB", Reason: "Anfangsbestand geschätzt"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.CarryCorrections) != 1 {
		t.Fatalf("%+v", got.CarryCorrections)
	}
	e, err := f.s.Entry(context.Background(), got.CarryCorrections[0].EntryID)
	if err != nil || e.Lines[0].CategoryID != f.both {
		t.Fatalf("%+v %v", e, err)
	}
	for _, year := range []int{2025, 2026} {
		p, err := f.s.AuditPage(context.Background(), year)
		if err != nil {
			t.Fatal(err)
		}
		if p.Hints.Count != 0 {
			t.Fatalf("%d: %+v", year, p.Hints)
		}
	}
}

// TestHintsOutsideFacts: in a closed year with hints of both rules,
// facts_sha256 is the hash of the facts alone, the snapshot of a draft
// has no hints, and the draft takes both signatures (AK 3).
func TestHintsOutsideFacts(t *testing.T) {
	ctx := context.Background()
	f := newClosingFixture(t)
	till, err := f.s.CreateAccount(ctx, AccountInput{Code: "T", Name: "Theke", Kind: KindCash, CashMode: ptr(CashOpenTill)}, "sub-setup")
	if err != nil {
		t.Fatal(err)
	}
	f.opening(t, till.ID, 2025, 0)
	f.clock.set(noon("2026-01-02"))
	f.book(t, NewEntry{Kind: BookIn, AccountID: f.bank, BookedOn: "2025-12-30", Text: "Ausgleich",
		Lines: []NewLine{{Area: "IDEELL", CategoryID: f.both, AmountCents: 100}}})
	f.book(t, NewEntry{Kind: BookTransfer, AccountID: f.cash, ToAccountID: &till.ID, BookedOn: "2025-12-31", Text: "Wechselgeld", AmountCents: 500})
	// The count of K on 2025-12-31 came before both: a second one after.
	f.clock.set(noon("2026-01-02").Add(time.Hour))
	f.countCash(t, f.cash, "2025-12-31", 3_500)
	f.countCash(t, till.ID, "2025-12-31", 500)
	if _, err := f.closeWith(t); err != nil {
		t.Fatal(err)
	}
	af := auditFixture{fixture: f.fixture, clock: f.clock}
	p := af.page(t)
	if p.Hints.Count != 2 || p.Hints.Items[0].Rule != HintCashDifferenceCategory || p.Hints.Items[1].Rule != HintTransferBeforeCount {
		t.Fatalf("%+v", p.Hints)
	}
	body, err := json.Marshal(p.AuditFacts)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	if p.FactsSHA256 != hex.EncodeToString(sum[:]) || strings.Contains(string(body), "hints") || strings.Contains(string(body), HintTransferBeforeCount) {
		t.Fatalf("%s %s", p.FactsSHA256, body)
	}
	if _, ok := reflect.TypeOf(AuditFacts{}).FieldByName("Hints"); ok {
		t.Fatal("AuditFacts has Hints")
	}
	d := af.draft(t)
	var snapshot string
	if err := f.s.db.QueryRow(`SELECT snapshot FROM audit_drafts WHERE id = ?`, d.ID).Scan(&snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot != string(body) {
		t.Fatalf("snapshot %s\nfacts %s", snapshot, body)
	}
	if _, _, err := f.s.SignAuditDraft(ctx, d.ID, "Erika Muster", nil, "sub-pruefer"); err != nil {
		t.Fatal(err)
	}
	_, note, err := f.s.SignAuditDraft(ctx, d.ID, "Max Beispiel", nil, "sub-pruefer-2")
	if err != nil || note == nil || note.SnapshotSHA256 != p.FactsSHA256 {
		t.Fatalf("%+v %v", note, err)
	}
	r, err := f.s.YearAuditReport(ctx, 2025)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := json.Marshal(r.Facts); err != nil || string(again) != string(body) {
		t.Fatalf("%s %v", again, err)
	}
}

// TestHintsMany: a year with 4,000 entries and a count per day takes the
// hints in a few queries; more than MaxAuditList hits are cut (AK 4).
func TestHintsMany(t *testing.T) {
	f := newHintFixture(t)
	f.at("2026-06-01", 12, 0)
	var in []NewEntry
	for i := range 1_500 {
		in = append(in, NewEntry{Kind: BookIn, AccountID: f.bank, BookedOn: "2026-06-01", Text: "Ausgleich",
			Lines: []NewLine{{Area: "IDEELL", CategoryID: f.both, AmountCents: int64(i + 1)}}})
		in = append(in, f.income(f.bank, "2026-06-01", 100))
	}
	for range 500 {
		in = append(in, NewEntry{Kind: BookTransfer, AccountID: f.cash, ToAccountID: &f.till, BookedOn: "2026-06-01", Text: "Wechselgeld", AmountCents: 1})
	}
	f.book(t, in...)
	for d := 1; d <= 20; d++ {
		day := fmt.Sprintf("2026-06-%02d", d)
		f.at(day, 18, 0)
		f.countAt(t, f.cash, day, 0)
	}
	start := time.Now()
	got := f.hints(t, 2026)
	took := time.Since(start)
	t.Logf("audit page with %d hits: %v", got.Count, took)
	if got.Count != 2_000 || !got.Truncated || len(got.Items) != MaxAuditList {
		t.Fatalf("%d %v %d", got.Count, got.Truncated, len(got.Items))
	}
	if last := got.Items[MaxAuditList-1]; last.Rule != HintCashDifferenceCategory || last.AmountCents != MaxAuditList {
		t.Fatalf("%+v", last)
	}
	if took > 10*time.Second {
		t.Fatalf("took %v", took)
	}
}
