package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/vereinos/vereinos/modules/spenden/internal/exemption"
	"github.com/vereinos/vereinos/sdk/vosdatakey"
)

func i64(v int64) *int64 { return &v }

// inKindDetails are details of a gift in kind that pass: a bed from
// private assets, held longer than a year, with an invoice.
func inKindDetails() InKindInput {
	return InKindInput{Description: "Pflegebett Marke Sonnenschein", Age: "3 Jahre", Condition: "gut, gebraucht",
		ValuationNote: ptr("Rechnung vom 12.03.2023"), BusinessAssets: no(), HeldUnderYear: no(), PurchasePriceCents: i64(80000),
		ValuationBasis: ValuationInvoice, ValuationPresent: yes(), NotService: yes()}
}

// inKind is a gift in kind of member worth value on day.
func inKind(member, day string, value int64, d InKindInput) NewInKindDonation {
	t, _ := time.Parse(time.DateOnly, day)
	return NewInKindDonation{Donor: DonorInput{Member: member}, ReceivedOn: t, ValueCents: value, Consideration: no(), MemberObligation: no(),
		Details: d}
}

// giveInKind enters a gift in kind of member received today and returns
// it.
func (c *clockStore) giveInKind(member string, value int64, d InKindInput) Donation {
	c.t.Helper()
	got, err := c.AddInKindDonation(context.Background(), inKind(member, c.Today().Format(time.DateOnly), value, d), "sub-k")
	if err != nil {
		c.t.Fatal(err)
	}
	return got
}

func (c *clockStore) issueKind(kind ReceiptKind, donationID string) (Receipt, []byte, error) {
	return c.IssueReceipt(context.Background(), IssueInput{Kind: kind, DonationIDs: []string{donationID}, Recipient: testRecipient,
		Source: AddressManual}, func(n Numbered) ([]byte, error) {
		if n.Draft.Kind == SingleInKind {
			k := n.Draft.Donations[0].InKind
			if k == nil {
				return nil, errors.New("details not opened")
			}
			return fmt.Appendf(nil, "<p>%s %s %s</p>", n.Number, k.Description, n.Nonce), nil
		}
		return render(n)
	}, "sub-k")
}

// TestMigration0007: a database of 0006 with money donations and a
// receipt migrates to 0007 and keeps every row (AK 1).
func TestMigration0007(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "spenden.db")
	old := fstest.MapFS{}
	for _, name := range []string{"0001_init.sql", "0002_donors_donations.sql", "0003_imports.sql", "0004_receipts.sql", "0005_s2b.sql", "0006_setup.sql"} {
		raw, err := fs.ReadFile(migrationFiles, "migrations/"+name)
		if err != nil {
			t.Fatal(err)
		}
		old["migrations/"+name] = &fstest.MapFile{Data: raw}
	}
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	const (
		exID  = "11111111-1111-4111-8111-111111111111"
		donID = "22222222-2222-4222-8222-222222222222"
		dnID  = "33333333-3333-4333-8333-333333333333"
		dn2ID = "55555555-5555-4555-8555-555555555555"
		rcID  = "44444444-4444-4444-8444-444444444444"
	)
	hex64 := strings.Repeat("a", 64)
	for _, q := range []string{
		`INSERT INTO exemptions (id, kind, office, issued_on, period_to, purposes, created_at) VALUES ('` + exID + `', 'FREISTELLUNG', 'Chemnitz', '2025-03-15', 2023, '["des Sports"]', '2026-01-01T10:00:00.000000Z')`,
		`INSERT INTO donors (id, member, created_at, retain_until) VALUES ('` + donID + `', '` + pseudo("m1") + `', '2026-01-01T10:00:00.000000Z', '2036-12-31')`,
		`INSERT INTO donations (id, donor_id, kind, received_on, amount_cents, method, consideration, member_obligation, source, created_at, retain_until)
			VALUES ('` + dnID + `', '` + donID + `', 'MONEY', '2026-03-01', 1000, 'TRANSFER', 0, 0, 'MANUAL', '2026-03-01T10:00:00.000000Z', '2036-12-31')`,
		`INSERT INTO donations (id, donor_id, kind, received_on, amount_cents, method, consideration, member_obligation, source, created_at, retain_until)
			VALUES ('` + dn2ID + `', '` + donID + `', 'MONEY', '2026-04-01', 2500, 'CASH', 0, 0, 'MANUAL', '2026-04-01T10:00:00.000000Z', '2034-12-31')`,
		`INSERT INTO receipts (id, year, seq, number, kind, donor_id, total_cents, issued_on, exemption_id, html_enc, html_sha256, prev_sha256,
			recipient_enc, address_source, state, created_at, retain_until) VALUES ('` + rcID + `', 2026, 1, '2026-0001', 'SINGLE_MONEY', '` + donID + `',
			1000, '2026-03-10', '` + exID + `', zeroblob(40), '` + hex64 + `', '` + hex64 + `', zeroblob(40), 'MANUAL', 'ISSUED', '2026-03-10T10:00:00.000000Z', '2036-12-31')`,
		`INSERT INTO receipt_items (receipt_id, donation_id, active) VALUES ('` + rcID + `', '` + dnID + `', 1)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%v: %s", err, q)
		}
	}
	db.Close()
	now := time.Date(2026, 11, 26, 11, 0, 0, 0, time.UTC)
	s := open(t, path, Options{Key: key(t, 1), Now: func() time.Time { return now }})
	var version int
	if err := s.db.QueryRow(`SELECT max(version) FROM schema_migrations`).Scan(&version); err != nil || version != schemaVersion {
		t.Fatalf("version %d %v", version, err)
	}
	for table, want := range map[string]int{"donors": 1, "donations": 2, "receipts": 1, "receipt_items": 1, "in_kind_details": 0} {
		var n int
		if err := s.db.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil || n != want {
			t.Errorf("%s: %d rows %v, want %d", table, n, err, want)
		}
	}
	list, err := s.Donations(ctx, DonationFilter{})
	if err != nil || len(list) != 2 || list[0].Covered == nil || !list[1].Receiptable || list[1].InKind != nil || list[1].AmountCents != 2500 {
		t.Fatalf("%+v %v", list, err)
	}
	var check string
	if err := s.db.QueryRow(`PRAGMA integrity_check`).Scan(&check); err != nil || check != "ok" {
		t.Fatalf("integrity %s %v", check, err)
	}
}

// TestAddInKindInvalid: every rule of the details names its field (AK 2).
func TestAddInKindInvalid(t *testing.T) {
	ctx := context.Background()
	c := openClock(t, "2026-11-26", key(t, 1))
	for _, tc := range []struct {
		name   string
		change func(*NewInKindDonation)
		field  string
		err    error
	}{
		{"no description", func(n *NewInKindDonation) { n.Details.Description = " " }, "in_kind.description", ErrInvalid},
		{"long description", func(n *NewInKindDonation) { n.Details.Description = strings.Repeat("x", 301) }, "in_kind.description", ErrInvalid},
		{"no age", func(n *NewInKindDonation) { n.Details.Age = "" }, "in_kind.age", ErrInvalid},
		{"long age", func(n *NewInKindDonation) { n.Details.Age = strings.Repeat("x", 51) }, "in_kind.age", ErrInvalid},
		{"no condition", func(n *NewInKindDonation) { n.Details.Condition = "" }, "in_kind.condition", ErrInvalid},
		{"long condition", func(n *NewInKindDonation) { n.Details.Condition = strings.Repeat("x", 101) }, "in_kind.condition", ErrInvalid},
		{"no origin", func(n *NewInKindDonation) { n.Details.BusinessAssets = nil }, "in_kind.business_assets", ErrQuestionUnanswered},
		{"no holding", func(n *NewInKindDonation) { n.Details.HeldUnderYear = nil }, "in_kind.held_under_year", ErrQuestionUnanswered},
		{"price zero", func(n *NewInKindDonation) { n.Details.PurchasePriceCents = i64(0) }, "in_kind.purchase_price_cents", ErrInvalid},
		{"under a year without price", func(n *NewInKindDonation) {
			n.Details.HeldUnderYear, n.Details.PurchasePriceCents = yes(), nil
		}, "in_kind.purchase_price_cents", ErrInvalid},
		{"no basis", func(n *NewInKindDonation) { n.Details.ValuationBasis = "" }, "in_kind.valuation_basis", ErrInvalid},
		{"unknown basis", func(n *NewInKindDonation) { n.Details.ValuationBasis = "GUESS" }, "in_kind.valuation_basis", ErrInvalid},
		{"long note", func(n *NewInKindDonation) { n.Details.ValuationNote = ptr(strings.Repeat("x", 201)) }, "in_kind.valuation_note", ErrInvalid},
		{"other without note", func(n *NewInKindDonation) {
			n.Details.ValuationBasis, n.Details.ValuationNote = ValuationOther, nil
		}, "in_kind.valuation_note", ErrInvalid},
		{"no documents answer", func(n *NewInKindDonation) { n.Details.ValuationPresent = nil }, "in_kind.valuation_present", ErrQuestionUnanswered},
		{"service", func(n *NewInKindDonation) { n.Details.NotService = no() }, "in_kind.not_service", ErrInvalid},
		{"service unanswered", func(n *NewInKindDonation) { n.Details.NotService = nil }, "in_kind.not_service", ErrInvalid},
		{"above cost", func(n *NewInKindDonation) {
			n.Details.HeldUnderYear, n.ValueCents = yes(), 80001
		}, "amount_cents", ErrValueAboveCost},
		{"no value", func(n *NewInKindDonation) { n.ValueCents = 0 }, "amount_cents", ErrInvalid},
		{"no consideration", func(n *NewInKindDonation) { n.Consideration = nil }, "consideration", ErrQuestionUnanswered},
		{"no obligation", func(n *NewInKindDonation) { n.MemberObligation = nil }, "member_obligation", ErrQuestionUnanswered},
		{"future", func(n *NewInKindDonation) { n.ReceivedOn = n.ReceivedOn.AddDate(0, 0, 30) }, "received_on", ErrInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := inKind(pseudo("m1"), "2026-11-01", 50000, inKindDetails())
			tc.change(&in)
			_, err := c.AddInKindDonation(ctx, in, "sub-k")
			var row *RowError
			if !errors.As(err, &row) || row.Field != tc.field || !errors.Is(err, tc.err) {
				t.Fatalf("%v, want %s %v", err, tc.field, tc.err)
			}
		})
	}
	if n := c.count(`SELECT count(*) FROM donations`) + c.count(`SELECT count(*) FROM in_kind_details`); n != 0 {
		t.Fatalf("%d rows written", n)
	}
	// Held under a year: the value may be the purchase price, not more.
	d := inKindDetails()
	d.HeldUnderYear = yes()
	got, err := c.AddInKindDonation(ctx, inKind(pseudo("m1"), "2026-11-01", 80000, d), "sub-k")
	if err != nil || got.Kind != KindInKind || got.Method != "OTHER" || got.AmountCents != 80000 || !got.Receiptable || got.Notice != nil ||
		got.InKind == nil || got.InKind.Description != "Pflegebett Marke Sonnenschein" || !got.InKind.HeldUnderYear || !got.InKind.NotService {
		t.Fatalf("%+v %+v %v", got, got.InKind, err)
	}
	if n := c.count(`SELECT count(*) FROM audit WHERE action = 'DONATION_CHANGED' AND detail = 'CREATED' AND object_id = ?`, got.ID); n != 1 {
		t.Fatalf("audit %d", n)
	}
	if n := c.count(`SELECT count(*) FROM in_kind_details WHERE donation_id = ? AND retain_until = ?`, got.ID, got.RetainUntil); n != 1 {
		t.Fatalf("details %d", n)
	}
}

// TestInKindNotReceiptable: business assets and missing documents are
// kept, with a notice and no receipt (AK 3).
func TestInKindNotReceiptable(t *testing.T) {
	ctx := context.Background()
	c := receiptStore(t, "2026-11-26")
	for _, tc := range []struct {
		name   string
		change func(*InKindInput)
		notice string
	}{
		{"business assets", func(d *InKindInput) { d.BusinessAssets = yes() }, NoticeInKindBusinessAssets},
		{"no documents", func(d *InKindInput) { d.ValuationPresent = no() }, NoticeInKindValuationMissing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := inKindDetails()
			tc.change(&d)
			got := c.giveInKind(pseudo("m1"), 5000, d)
			if got.Receiptable || got.Notice == nil || *got.Notice != tc.notice {
				t.Fatalf("%+v", got)
			}
			if _, err := c.PrepareReceipt(ctx, SingleInKind, "", []string{got.ID}); !errors.Is(err, ErrNotReceiptable) {
				t.Fatalf("prepare: %v", err)
			}
			if _, _, err := c.issueKind(SingleInKind, got.ID); !errors.Is(err, ErrNotReceiptable) {
				t.Fatalf("issue: %v", err)
			}
		})
	}
	// Sponsoring wins over the notices of a gift in kind.
	in := inKind(pseudo("m2"), "2026-11-01", 100, inKindDetails())
	in.Consideration = yes()
	got, err := c.AddInKindDonation(ctx, in, "sub-k")
	if err != nil || got.Receiptable || *got.Notice != NoticeSponsoring {
		t.Fatalf("%+v %v", got, err)
	}
}

// TestInKindSealed: no free text in the file, and the details of one row
// do not open as those of another (AK 4); without key nothing is entered
// and nothing shown.
func TestInKindSealed(t *testing.T) {
	ctx := context.Background()
	c := openClock(t, "2026-11-26", key(t, 1))
	d := inKindDetails()
	d.ValuationNote = ptr("Gutachten Möbelhaus Quellenstraße")
	a := c.giveInKind(pseudo("m1"), 5000, d)
	b := c.giveInKind(pseudo("m2"), 5000, inKindDetails())
	text := c.dbText()
	for _, secret := range []string{"Pflegebett", "Sonnenschein", "3 Jahre", "gut, gebraucht", "Quellenstraße", "Rechnung vom"} {
		if strings.Contains(text, secret) {
			t.Errorf("file holds %q", secret)
		}
	}
	var sealed []byte
	if err := c.db.QueryRow(`SELECT details_enc FROM in_kind_details WHERE donation_id = ?`, a.ID).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	if _, err := c.inKindKey.Open(sealed, inKindAD(b.ID)); err == nil {
		t.Fatal("opens under another donation")
	}
	foreign := b
	foreign.facts = &inKindFacts{sealed: sealed, basis: ValuationInvoice}
	if _, err := c.openInKind(foreign); !errors.Is(err, ErrKeyChanged) {
		t.Fatalf("foreign: %v", err)
	}
	if k, err := c.openInKind(a); err != nil || k.ValuationNote == nil || *k.ValuationNote != "Gutachten Möbelhaus Quellenstraße" {
		t.Fatalf("%+v %v", k, err)
	}
	c.Close()
	for name, k := range map[string]*Options{"no key": {}, "other key": {Key: key(t, 2)}} {
		s := open(t, c.path, Options{Key: k.Key, Now: func() time.Time { return c.now }})
		list, err := s.Donations(ctx, DonationFilter{})
		if err != nil || len(list) != 2 || list[0].InKind != nil || !list[0].Receiptable {
			t.Fatalf("%s: %+v %v", name, list, err)
		}
		_, err = s.AddInKindDonation(ctx, inKind(pseudo("m1"), "2026-11-01", 100, inKindDetails()), "sub-k")
		if want := map[string]error{"no key": ErrKeyUnavailable, "other key": ErrKeyChanged}[name]; !errors.Is(err, want) {
			t.Fatalf("%s: %v", name, err)
		}
		s.Close()
	}
}

// TestInKindTriggers: the details cannot be changed or deleted before
// their period ends, follow their donation and belong only to an
// original gift in kind; a cancellation leaves no receipt (AK 5).
func TestInKindTriggers(t *testing.T) {
	ctx := context.Background()
	c := receiptStore(t, "2026-11-26")
	g := c.giveInKind(pseudo("m1"), 5000, inKindDetails())
	money := c.give(pseudo("m1"), 100)
	for _, tc := range []struct {
		name string
		q    string
		ok   bool
	}{
		{"change text", `UPDATE in_kind_details SET details_enc = zeroblob(64)`, false},
		{"change origin", `UPDATE in_kind_details SET business_assets = 1`, false},
		{"change documents", `UPDATE in_kind_details SET valuation_present = 0`, false},
		{"change price", `UPDATE in_kind_details SET purchase_price_cents = 1`, false},
		{"service", `UPDATE in_kind_details SET not_service = 0`, false},
		{"shorter period", `UPDATE in_kind_details SET retain_until = '2030-12-31'`, false},
		{"delete", `DELETE FROM in_kind_details`, false},
		{"delete donation", `DELETE FROM donations WHERE id = '` + g.ID + `'`, false},
		{"details of money", `INSERT INTO in_kind_details (donation_id, details_enc, business_assets, held_under_year, valuation_basis,
			valuation_present, not_service, retain_until) SELECT id, zeroblob(40), 0, 0, 'INVOICE', 1, 1, retain_until FROM donations WHERE id = '` + money + `'`, false},
		{"longer period", `UPDATE in_kind_details SET retain_until = '2040-12-31'`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := c.db.Exec(tc.q)
			if (err == nil) != tc.ok {
				t.Fatalf("err %v, want ok %v", err, tc.ok)
			}
		})
	}
	cancel, err := c.CancelDonation(ctx, g.ID, "RETURNED", "sub-k")
	if err != nil || cancel.Kind != KindInKind || cancel.AmountCents != -5000 || cancel.InKind != nil || cancel.Receiptable {
		t.Fatalf("%+v %v", cancel, err)
	}
	if n := c.count(`SELECT count(*) FROM in_kind_details WHERE donation_id = ?`, cancel.ID); n != 0 {
		t.Fatalf("cancellation has details")
	}
	list, err := c.Donations(ctx, DonationFilter{DonorID: g.DonorID})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range list {
		if d.ID == g.ID && (!d.Cancelled || d.Receiptable || d.InKind == nil) {
			t.Fatalf("original %+v", d)
		}
	}
	if _, _, err := c.issueKind(SingleInKind, g.ID); !errors.Is(err, ErrNotReceiptable) {
		t.Fatalf("cancelled: %v", err)
	}
}

// TestInKindReceipt: a receipt over a gift in kind takes the number of
// the year after money and before it, the chain stays complete, the
// details follow the period of the copy; revocation and replacement work
// (AK 7, AK 8).
func TestInKindReceipt(t *testing.T) {
	ctx := context.Background()
	c := receiptStore(t, "2026-11-26")
	g := c.giveInKind(pseudo("m1"), 5000, inKindDetails())
	c.mustIssue(c.give(pseudo("m1"), 100))
	if _, _, err := c.issueKind(SingleMoney, g.ID); !errors.Is(err, ErrInvalid) {
		t.Fatalf("money receipt over a gift in kind: %v", err)
	}
	if _, _, err := c.issueKind(SingleInKind, c.give(pseudo("m1"), 100)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("receipt in kind over money: %v", err)
	}
	r, page, err := c.issueKind(SingleInKind, g.ID)
	if err != nil || r.Number != "2026-0002" || r.Kind != SingleInKind || r.TotalCents != 5000 || !strings.Contains(string(page), "Pflegebett") {
		t.Fatalf("%+v %s %v", r, page, err)
	}
	c.mustIssue(c.give(pseudo("m2"), 100))
	chain, err := c.VerifyChain(ctx, 2026)
	if err != nil || chain.State != ChainComplete || len(chain.Gaps) != 0 {
		t.Fatalf("%+v %v", chain, err)
	}
	if n := c.count(`SELECT count(*) FROM in_kind_details WHERE donation_id = ? AND retain_until = '2036-12-31'`, g.ID); n != 1 {
		t.Fatalf("details period not extended")
	}
	if n := c.count(`SELECT count(*) FROM audit WHERE action = 'RECEIPT_ISSUED' AND detail = 'SINGLE_IN_KIND'`); n != 1 {
		t.Fatalf("audit %d", n)
	}
	if _, err := c.RevokeReceipt(ctx, r.ID, "Wert falsch", "sub-k"); err != nil {
		t.Fatal(err)
	}
	var got Numbered
	repl, _, err := c.IssueReceipt(ctx, IssueInput{Kind: SingleInKind, DonationIDs: []string{g.ID}, Recipient: testRecipient,
		Source: AddressManual, ReplacesID: r.ID}, func(n Numbered) ([]byte, error) { got = n; return render(n) }, "sub-k")
	if err != nil || repl.Number != "2026-0004" || got.ReplacesNumber != "2026-0002" || repl.ReplacesID == nil || *repl.ReplacesID != r.ID {
		t.Fatalf("%+v %+v %v", repl, got, err)
	}
	if chain, err := c.VerifyChain(ctx, 2026); err != nil || chain.State != ChainComplete {
		t.Fatalf("%+v %v", chain, err)
	}
}

// TestInKindMoneyOnly: a gift in kind is never in a collective receipt,
// a run or a simplified proof (AK 9).
func TestInKindMoneyOnly(t *testing.T) {
	ctx := context.Background()
	c := receiptStore(t, "2026-11-26")
	g := c.giveInKind(pseudo("m1"), 5000, inKindDetails())
	money := c.give(pseudo("m1"), 100)
	if _, err := c.PrepareReceipt(ctx, Collective, "", []string{money, g.ID}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("collective: %v", err)
	}
	if _, err := c.PrepareReceipt(ctx, Collective, "", []string{g.ID}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("collective alone: %v", err)
	}
	draft, err := c.PrepareCollective(ctx, g.DonorID, 2026)
	if err != nil || len(draft.Donations) != 1 || draft.Donations[0].ID != money {
		t.Fatalf("collective of the year %+v %v", draft, err)
	}
	runs, err := c.RunDonors(ctx, 2026)
	if err != nil || len(runs) != 1 || runs[0].Donations != 1 || runs[0].TotalCents != 100 {
		t.Fatalf("run %+v %v", runs, err)
	}
	if err := CheckProof(g); !errors.Is(err, ErrNotMoney) {
		t.Fatalf("check proof: %v", err)
	}
	if _, _, err := c.IssueProof(ctx, g.ID, "Hilde", renderProof, "sub-k"); !errors.Is(err, ErrNotMoney) {
		t.Fatalf("proof: %v", err)
	}
	if _, err := c.db.Exec(`INSERT INTO simple_proofs (id, donation_id, issued_on, html_enc, html_sha256, created_at, retain_until)
		VALUES (?, ?, '2026-11-26', zeroblob(40), ?, 'x', '2036-12-31')`, NewUUID(), g.ID, strings.Repeat("0", 64)); err == nil {
		t.Fatal("trigger let a proof of a gift in kind in")
	}
}

// TestInKindExemptionExpired: without a valid notice no receipt in kind
// either (AK 10).
func TestInKindExemptionExpired(t *testing.T) {
	c := receiptStore(t, "2026-11-26")
	g := c.giveInKind(pseudo("m1"), 5000, inKindDetails())
	c.setDay("2031-03-16")
	if _, _, err := c.issueKind(SingleInKind, g.ID); !errors.Is(err, exemption.ErrExemptionExpired) {
		t.Fatalf("%v", err)
	}
}

// TestInKindExportWithoutKey: without a usable data key the export of
// the member still names the details stored in clear, sets the sealed
// ones to nil and says so.
func TestInKindExportWithoutKey(t *testing.T) {
	ctx := context.Background()
	c := openClock(t, "2026-11-26", key(t, 1))
	m := pseudo("m1")
	d := inKindDetails()
	d.HeldUnderYear, d.ValuationBasis = yes(), ValuationComparison
	c.giveInKind(m, 5000, d)
	full := MemberInKind{Description: ptr("Pflegebett Marke Sonnenschein"), Age: ptr("3 Jahre"), Condition: ptr("gut, gebraucht"),
		ValuationNote: ptr("Rechnung vom 12.03.2023"), HeldUnderYear: true, PurchasePriceCents: i64(80000),
		ValuationBasis: ValuationComparison, ValuationPresent: true, NotService: true}
	bare := full
	bare.Description, bare.Age, bare.Condition, bare.ValuationNote, bare.DetailsUnavailable = nil, nil, nil, nil, true
	c.Close()
	for _, tc := range []struct {
		name string
		key  *vosdatakey.Key
		want MemberInKind
	}{
		{"key", key(t, 1), full},
		{"no key", nil, bare},
		{"other key", key(t, 2), bare},
	} {
		s := open(t, c.path, Options{Key: tc.key, Now: func() time.Time { return c.now }})
		exp, err := s.ExportMember(ctx, m)
		if err != nil || len(exp.Donations) != 1 || exp.Donations[0].InKind == nil || !reflect.DeepEqual(*exp.Donations[0].InKind, tc.want) {
			t.Fatalf("%s: %+v %v", tc.name, exp.Donations, err)
		}
		s.Close()
	}
}

// TestInKindPurgeAndExport: the export of the member names the details,
// erasure keeps them, the daily purge deletes them with their donation
// (AK 11).
func TestInKindPurgeAndExport(t *testing.T) {
	ctx := context.Background()
	c := openClock(t, "2016-03-01", key(t, 1))
	m := pseudo("m1")
	g := c.giveInKind(m, 5000, inKindDetails())
	exp, err := c.ExportMember(ctx, m)
	if err != nil || len(exp.Donations) != 1 || exp.Donations[0].InKind == nil || *exp.Donations[0].InKind.Description != "Pflegebett Marke Sonnenschein" {
		t.Fatalf("%+v %v", exp, err)
	}
	e, err := c.EraseMember(ctx, m)
	if err != nil || !e.Blocked || !e.InKind {
		t.Fatalf("%+v %v", e, err)
	}
	if g.RetainUntil != "2024-12-31" {
		t.Fatalf("period %s", g.RetainUntil)
	}
	c.setDay("2024-12-31")
	if d, _, err := c.PurgeDonations(ctx); err != nil || d != 0 || c.count(`SELECT count(*) FROM in_kind_details`) != 1 {
		t.Fatalf("early: %d %v", d, err)
	}
	c.setDay("2025-01-01")
	d, o, err := c.PurgeDonations(ctx)
	if err != nil || d != 1 || o != 1 {
		t.Fatalf("purged %d %d %v", d, o, err)
	}
	if n := c.count(`SELECT count(*) FROM in_kind_details`); n != 0 {
		t.Fatalf("%d details left", n)
	}
}
