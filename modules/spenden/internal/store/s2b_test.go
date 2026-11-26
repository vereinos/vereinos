package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"
)

// TestMigrationFromS2a: a database of S2a with a receipt gets the tables
// of S2b; the receipt counts as printed, the audit log keeps its rows and
// takes digits in the detail (AK 1).
func TestMigrationFromS2a(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "spenden.db")
	old := fstest.MapFS{}
	for _, name := range []string{"0001_init.sql", "0002_donors_donations.sql", "0003_imports.sql", "0004_receipts.sql"} {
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
		rcID  = "44444444-4444-4444-8444-444444444444"
	)
	hex64 := strings.Repeat("a", 64)
	for _, q := range []string{
		`INSERT INTO exemptions (id, kind, office, issued_on, period_to, purposes, created_at) VALUES ('` + exID + `', 'FREISTELLUNG', 'Chemnitz', '2025-03-15', 2023, '["des Sports"]', '2026-01-01T10:00:00.000000Z')`,
		`INSERT INTO donors (id, member, created_at, retain_until) VALUES ('` + donID + `', '` + pseudo("m1") + `', '2026-01-01T10:00:00.000000Z', '2036-12-31')`,
		`INSERT INTO donations (id, donor_id, kind, received_on, amount_cents, method, consideration, member_obligation, source, created_at, retain_until)
			VALUES ('` + dnID + `', '` + donID + `', 'MONEY', '2026-03-01', 1000, 'TRANSFER', 0, 0, 'MANUAL', '2026-03-01T10:00:00.000000Z', '2036-12-31')`,
		`INSERT INTO receipts (id, year, seq, number, kind, donor_id, total_cents, issued_on, exemption_id, html_enc, html_sha256, prev_sha256,
			recipient_enc, address_source, state, created_at, retain_until) VALUES ('` + rcID + `', 2026, 1, '2026-0001', 'SINGLE_MONEY', '` + donID + `',
			1000, '2026-03-10', '` + exID + `', zeroblob(40), '` + hex64 + `', '` + hex64 + `', zeroblob(40), 'MANUAL', 'ISSUED', '2026-03-10T10:00:00.000000Z', '2036-12-31')`,
		`INSERT INTO receipt_items (receipt_id, donation_id, active) VALUES ('` + rcID + `', '` + dnID + `', 1)`,
		`INSERT INTO audit (id, at, sub, action, object_id, detail) VALUES ('a1', '2026-03-10T10:00:00.000000Z', 'sub-k', 'RECEIPT_ISSUED', '` + rcID + `', 'SINGLE_MONEY')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%v: %s", err, q)
		}
	}
	db.Close()
	s := open(t, path, Options{Key: key(t, 1)})
	var version, prints, audit int
	var at string
	if err := s.db.QueryRow(`SELECT max(version) FROM schema_migrations`).Scan(&version); err != nil || version != schemaVersion {
		t.Fatalf("version %d %v", version, err)
	}
	if err := s.db.QueryRow(`SELECT count(*), max(printed_at) FROM receipt_prints WHERE receipt_id = ?`, rcID).Scan(&prints, &at); err != nil ||
		prints != 1 || at != "2026-03-10T10:00:00.000000Z" {
		t.Fatalf("prints %d %s %v", prints, at, err)
	}
	if err := s.db.QueryRow(`SELECT count(*) FROM audit WHERE detail = 'SINGLE_MONEY' AND sub = 'sub-k'`).Scan(&audit); err != nil || audit != 1 {
		t.Fatalf("audit %d %v", audit, err)
	}
	if err := s.AddressesRead(ctx, []int{100, 50}, "sub-k"); err != nil {
		t.Fatal(err)
	}
	// The CHECK of the method takes BANK_DEPOSIT, nothing unknown.
	for method, ok := range map[string]bool{"BANK_DEPOSIT": true, "CHEQUE": false} {
		_, err := s.db.Exec(`INSERT INTO donations (id, donor_id, kind, received_on, amount_cents, method, consideration, member_obligation, source,
			created_at, retain_until) VALUES (?, ?, 'MONEY', '2026-03-02', 100, ?, 0, 0, 'MANUAL', 'x', '2034-12-31')`, NewUUID(), donID, method)
		if (err == nil) != ok {
			t.Errorf("%s: %v", method, err)
		}
	}
	var check string
	if err := s.db.QueryRow(`PRAGMA integrity_check`).Scan(&check); err != nil || check != "ok" {
		t.Fatalf("integrity %s %v", check, err)
	}
	for _, q := range []string{`UPDATE audit SET sub = 'x'`, `DELETE FROM audit`} {
		if _, err := s.db.Exec(q); err == nil {
			t.Errorf("%s: audit not protected", q)
		}
	}
}

// TestS2bTriggers: the database keeps proofs, prints and replacements as
// they are (AK 1).
func TestS2bTriggers(t *testing.T) {
	c := receiptStore(t, "2026-03-10")
	ctx := context.Background()
	first := c.mustIssue(c.give(pseudo("m1"), 5000))
	proven := c.give(pseudo("m2"), 5000)
	p, _, err := c.IssueProof(ctx, proven, "Hilde", renderProof, "sub-k")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.RevokeReceipt(ctx, first.ID, "Betrag falsch", "sub-k"); err != nil {
		t.Fatal(err)
	}
	second, _, err := c.IssueReceipt(ctx, IssueInput{Kind: SingleMoney, DonationIDs: []string{c.give(pseudo("m1"), 100)}, Recipient: testRecipient,
		Source: AddressManual, ReplacesID: first.ID}, render, "sub-k")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.db.Exec(`INSERT INTO receipt_prints (receipt_id, printed_at) VALUES (?, 'x')`, second.ID); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		q    string
		ok   bool
	}{
		{"proof html", `UPDATE simple_proofs SET html_enc = zeroblob(64)`, false},
		{"proof hash", `UPDATE simple_proofs SET html_sha256 = '` + strings.Repeat("0", 64) + `'`, false},
		{"proof donation", `UPDATE simple_proofs SET donation_id = '` + first.ID + `'`, false},
		{"proof shorter period", `UPDATE simple_proofs SET retain_until = '2030-12-31'`, false},
		{"proof other sub", `UPDATE simple_proofs SET issued_by_sub = 'sub-x'`, false},
		{"proof delete", `DELETE FROM simple_proofs`, false},
		{"print update", `UPDATE receipt_prints SET printed_at = 'y'`, false},
		{"print delete", `DELETE FROM receipt_prints`, false},
		{"second replacement", `UPDATE receipts SET replaces_id = '` + first.ID + `' WHERE id = '` + first.ID + `'`, false},
		{"item of a proven donation", `INSERT INTO receipt_items (receipt_id, donation_id, active) VALUES ('` + second.ID + `', '` + proven + `', 1)`, false},
		{"proof of a receipted donation", `INSERT INTO simple_proofs (id, donation_id, issued_on, html_enc, html_sha256, created_at, retain_until)
			SELECT '` + NewUUID() + `', donation_id, '2026-03-10', zeroblob(40), '` + strings.Repeat("0", 64) + `', 'x', '2036-12-31'
			FROM receipt_items WHERE receipt_id = '` + second.ID + `'`, false},
		{"cancellation of a proven donation", `INSERT INTO donations (id, donor_id, kind, received_on, amount_cents, method, consideration,
			member_obligation, cancels_id, cancel_reason, source, created_at, retain_until)
			SELECT '` + NewUUID() + `', donor_id, kind, received_on, -amount_cents, method, consideration, member_obligation, id, 'RETURNED', 'MANUAL', 'x',
			retain_until FROM donations WHERE id = '` + proven + `'`, false},
		{"proof clear sub", `UPDATE simple_proofs SET issued_by_sub = NULL`, true},
		{"proof longer period", `UPDATE simple_proofs SET retain_until = '2040-12-31'`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := c.db.Exec(tc.q)
			if (err == nil) != tc.ok {
				t.Fatalf("err %v, want ok %v", err, tc.ok)
			}
		})
	}
	// A second receipt replacing the same one, inserted past the store.
	c.dropRetention()
	if _, err := c.db.Exec(`INSERT INTO receipts SELECT '` + NewUUID() + `', year, 99, '2026-0099', kind, donor_id, total_cents, issued_on, exemption_id,
		html_enc, html_sha256, prev_sha256, recipient_enc, address_source, 'ISSUED', NULL, replaces_id, issued_by_sub, created_at, retain_until
		FROM receipts WHERE id = '` + second.ID + `'`); err == nil || !strings.Contains(err.Error(), "UNIQUE") {
		t.Fatalf("second replacement: %v", err)
	}
	if p.SHA256Prefix != p.SHA256[:12] {
		t.Fatalf("proof %+v", p)
	}
}

// renderProof is a page naming name and amount.
func renderProof(p ProofPage) ([]byte, error) {
	return fmt.Appendf(nil, "<p>%s %d %s</p>", p.Name, p.Draft.TotalCents, p.Nonce), nil
}

// TestCollective: one receipt over the open money donations of a year,
// without cancelled ones, those with something in return, gifts in kind
// and other years (AK 3).
func TestCollective(t *testing.T) {
	c := receiptStore(t, "2026-11-10")
	ctx := context.Background()
	m := pseudo("m1")
	day := func(d string, cents int64) NewDonation { return memberDonation(m, d, cents) }
	sponsored := day("2026-04-01", 7000)
	sponsored.Consideration = yes()
	added, err := c.AddDonations(ctx, []NewDonation{day("2026-09-01", 2500), day("2026-02-01", 1000), day("2026-05-01", 9900), sponsored,
		day("2025-12-31", 4000)}, "sub-k")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.CancelDonation(ctx, added[2].ID, "ENTRY_ERROR", "sub-k"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.db.Exec(`INSERT INTO donations (id, donor_id, kind, received_on, amount_cents, method, consideration, member_obligation, source,
		created_at, retain_until) VALUES (?, ?, 'IN_KIND', '2026-06-01', 3000, 'OTHER', 0, 0, 'MANUAL', 'x', '2034-12-31')`, NewUUID(), added[0].DonorID); err != nil {
		t.Fatal(err)
	}
	donor := added[0].DonorID
	draft, err := c.PrepareCollective(ctx, donor, 2026)
	if err != nil || draft.Kind != Collective || draft.TotalCents != 3500 || len(draft.Donations) != 2 || draft.Donations[0].ReceivedOn != "2026-02-01" {
		t.Fatalf("%+v %v", draft, err)
	}
	var got Numbered
	r, _, err := c.IssueReceipt(ctx, IssueInput{Kind: Collective, DonorID: donor, Year: 2026, Recipient: testRecipient, Source: AddressManual},
		func(n Numbered) ([]byte, error) { got = n; return render(n) }, "sub-k")
	if err != nil || r.Kind != Collective || r.TotalCents != 3500 || len(got.Nonce) != 32 {
		t.Fatalf("%+v %v", r, err)
	}
	if n := c.count(`SELECT count(*) FROM receipt_items WHERE receipt_id = ? AND active = 1`, r.ID); n != 2 {
		t.Fatalf("items %d", n)
	}
	if n := c.count(`SELECT count(*) FROM receipt_prints`); n != 0 {
		t.Fatal("a receipt without page counts as printed")
	}
	if _, err := c.PrepareCollective(ctx, donor, 2026); !errors.Is(err, ErrNothingToReceipt) {
		t.Fatalf("again: %v", err)
	}
	if _, _, err := c.IssueReceipt(ctx, IssueInput{DonorID: donor, Year: 2026, Recipient: testRecipient, Source: AddressManual}, render, "sub-k"); !errors.Is(err, ErrNothingToReceipt) {
		t.Fatalf("issue again: %v", err)
	}
	if _, err := c.PrepareCollective(ctx, NewUUID(), 2026); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown donor: %v", err)
	}
	// One open donation of the previous year: kind "" chooses a single
	// receipt; explicit donations of two years are no collective receipt.
	other := c.give(pseudo("m2"), 100)
	r, _, err = c.IssueReceipt(ctx, IssueInput{DonorID: added[4].DonorID, Year: 2025, Recipient: testRecipient, Source: AddressManual}, render, "sub-k")
	if err != nil || r.Kind != SingleMoney || r.TotalCents != 4000 {
		t.Fatalf("%+v %v", r, err)
	}
	c.setDay("2027-01-10")
	late := c.give(pseudo("m2"), 100)
	if _, err := c.PrepareReceipt(ctx, Collective, "", []string{other, late}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("two years: %v", err)
	}
}

// TestRevokeAndReplace: a revocation keeps the number and frees the
// donations; a replacement names a revoked receipt of the same donor,
// once (AK 7, AK 8).
func TestRevokeAndReplace(t *testing.T) {
	c := receiptStore(t, "2026-03-10")
	ctx := context.Background()
	d := c.give(pseudo("m1"), 5000)
	first := c.mustIssue(d)
	foreign := c.mustIssue(c.give(pseudo("m2"), 100))
	if _, err := c.RevokeReceipt(ctx, first.ID, " ", "sub-k"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("no reason: %v", err)
	}
	if _, err := c.RevokeReceipt(ctx, first.ID, strings.Repeat("x", 201), "sub-k"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("long reason: %v", err)
	}
	if _, err := c.RevokeReceipt(ctx, NewUUID(), "x", "sub-k"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}
	replace := func(id string) (Numbered, error) {
		var got Numbered
		_, _, err := c.IssueReceipt(ctx, IssueInput{Kind: SingleMoney, DonationIDs: []string{d}, Recipient: testRecipient, Source: AddressManual,
			ReplacesID: id}, func(n Numbered) ([]byte, error) { got = n; return render(n) }, "sub-k")
		return got, err
	}
	if _, err := replace(first.ID); !errors.Is(err, ErrDonationReceipted) {
		t.Fatalf("donation still in the receipt: %v", err)
	}
	r, err := c.RevokeReceipt(ctx, first.ID, "Betrag falsch", "sub-k")
	if err != nil || r.State != ReceiptRevoked || r.Number != "2026-0001" {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := c.RevokeReceipt(ctx, first.ID, "nochmal", "sub-k"); !errors.Is(err, ErrAlreadyRevoked) {
		t.Fatalf("again: %v", err)
	}
	if n := c.count(`SELECT count(*) FROM receipt_items WHERE receipt_id = ? AND active = 0`, first.ID); n != 1 {
		t.Fatalf("items %d", n)
	}
	if n := c.count(`SELECT count(*) FROM audit WHERE action = 'RECEIPT_REVOKED' AND object_id = ? AND detail = 'SINGLE_MONEY'`, first.ID); n != 1 {
		t.Fatalf("audit %d", n)
	}
	if _, err := replace(foreign.ID); !errors.Is(err, ErrReplaceInvalid) {
		t.Fatalf("valid receipt: %v", err)
	}
	if _, err := c.RevokeReceipt(ctx, foreign.ID, "x", "sub-k"); err != nil {
		t.Fatal(err)
	}
	if _, err := replace(foreign.ID); !errors.Is(err, ErrReplaceInvalid) {
		t.Fatalf("other donor: %v", err)
	}
	if _, err := replace(NewUUID()); !errors.Is(err, ErrReplaceInvalid) {
		t.Fatalf("unknown: %v", err)
	}
	got, err := replace(first.ID)
	if err != nil || got.ReplacesNumber != "2026-0001" || got.ReplacesIssuedOn != "2026-03-10" {
		t.Fatalf("%+v %v", got, err)
	}
	if _, _, err := c.CheckReplacement(ctx, first.DonorID, first.ID); !errors.Is(err, ErrAlreadyReplaced) {
		t.Fatalf("second: %v", err)
	}
	// The list names both ends of the replacement.
	list, err := c.Receipts(ctx, ReceiptFilter{DonorID: first.DonorID})
	if err != nil || len(list) != 2 {
		t.Fatalf("%+v %v", list, err)
	}
	if old, repl := list[0], list[1]; old.ReplacedBy == nil || *old.ReplacedBy != repl.ID || repl.ReplacesID == nil || *repl.ReplacesID != old.ID ||
		repl.ReplacedBy != nil || old.ReplacesID != nil {
		t.Fatalf("replacement: %+v %+v", old, repl)
	}
	// A revoked receipt frees its donation for a cancellation too.
	if _, err := c.CancelDonation(ctx, c.mustIssue(c.give(pseudo("m3"), 10)).ID, "ENTRY_ERROR", "sub-k"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cancel a receipt id: %v", err)
	}
	if _, err := c.CancelDonation(ctx, foreignDonation(c, foreign.ID), "ENTRY_ERROR", "sub-k"); err != nil {
		t.Fatalf("cancel after revocation: %v", err)
	}
}

func foreignDonation(c *clockStore, receiptID string) string {
	c.t.Helper()
	var id string
	if err := c.db.QueryRow(`SELECT donation_id FROM receipt_items WHERE receipt_id = ?`, receiptID).Scan(&id); err != nil {
		c.t.Fatal(err)
	}
	return id
}

// TestRevokeLocked: a restore locks revocations and proofs, not prints.
func TestRevokeLocked(t *testing.T) {
	ctx := context.Background()
	marker := filepath.Join(t.TempDir(), "restored_at")
	writeMarker(t, marker, "")
	c := &clockStore{t: t, path: filepath.Join(t.TempDir(), "spenden.db")}
	c.setDay("2026-03-10")
	c.Store = open(t, c.path, Options{Key: key(t, 1), Now: func() time.Time { return c.now }, RestoredAtFile: marker})
	setUpReceipts(t, c)
	r := c.mustIssue(c.give(pseudo("m1"), 1000))
	d := c.give(pseudo("m2"), 1000)
	writeMarker(t, marker, "2026-03-01T02:00:00Z")
	if _, err := c.RevokeReceipt(ctx, r.ID, "x", "sub-k"); !errors.Is(err, ErrRestoreUnconfirmed) {
		t.Fatalf("revoke: %v", err)
	}
	if _, _, err := c.IssueProof(ctx, d, "Hilde", renderProof, "sub-k"); !errors.Is(err, ErrRestoreUnconfirmed) {
		t.Fatalf("proof: %v", err)
	}
	if _, err := c.PrintReceipts(ctx, []string{r.ID}, "sub-k"); err != nil {
		t.Fatalf("print: %v", err)
	}
	if _, err := c.Numbers(ctx, 2026); err != nil {
		t.Fatalf("numbers: %v", err)
	}
}

// TestPrintReceipts: the first output is the original, every later one a
// second copy; revoked receipts and too many IDs are refused (AK 9).
func TestPrintReceipts(t *testing.T) {
	c := receiptStore(t, "2026-03-10")
	ctx := context.Background()
	a, _, err := c.IssueReceipt(ctx, IssueInput{Kind: SingleMoney, DonationIDs: []string{c.give(pseudo("m1"), 1000)}, Recipient: testRecipient,
		Source: AddressManual}, render, "sub-k")
	if err != nil {
		t.Fatal(err)
	}
	b, page, err := c.IssueReceipt(ctx, IssueInput{Kind: SingleMoney, DonationIDs: []string{c.give(pseudo("m2"), 1000)}, Recipient: testRecipient,
		Source: AddressManual, Printed: true}, render, "sub-k")
	if err != nil {
		t.Fatal(err)
	}
	out, err := c.PrintReceipts(ctx, []string{a.ID, b.ID}, "sub-p")
	if err != nil || len(out) != 2 || out[0].Duplicate || !out[1].Duplicate || string(out[1].Page) != string(page) {
		t.Fatalf("%+v %v", out, err)
	}
	if out, err = c.PrintReceipts(ctx, []string{a.ID}, "sub-p"); err != nil || !out[0].Duplicate {
		t.Fatalf("%+v %v", out, err)
	}
	if n := c.count(`SELECT count(*) FROM audit WHERE action = 'RECEIPT_PRINTED' AND sub = 'sub-p'`); n != 1 {
		t.Fatalf("printed %d", n)
	}
	if n := c.count(`SELECT count(*) FROM audit WHERE action = 'RECEIPT_REPRINTED' AND sub = 'sub-p'`); n != 2 {
		t.Fatalf("reprinted %d", n)
	}
	many := make([]string, MaxPrints+1)
	for i := range many {
		many[i] = NewUUID()
	}
	for name, ids := range map[string][]string{"none": nil, "too many": many, "twice": {a.ID, a.ID}} {
		if _, err := c.PrintReceipts(ctx, ids, "sub-p"); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := c.RevokeReceipt(ctx, a.ID, "x", "sub-k"); err != nil {
		t.Fatal(err)
	}
	prints := c.count(`SELECT count(*) FROM receipt_prints`)
	if _, err := c.PrintReceipts(ctx, []string{b.ID, a.ID}, "sub-p"); !errors.Is(err, ErrRevoked) {
		t.Fatalf("revoked: %v", err)
	}
	if c.count(`SELECT count(*) FROM receipt_prints`) != prints {
		t.Fatal("a refused print was recorded")
	}
	if _, err := c.PrintReceipts(ctx, []string{NewUUID()}, "sub-p"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}
}

// TestCheckProof: the rule of the simplified proof (AK 10).
func TestCheckProof(t *testing.T) {
	ok := Donation{Kind: KindMoney, Method: "TRANSFER", AmountCents: SimpleProofLimitCents, Receiptable: true}
	for _, tc := range []struct {
		name   string
		change func(*Donation)
		want   error
	}{
		{"transfer at the limit", func(*Donation) {}, nil},
		{"debit", func(d *Donation) { d.Method = "DEBIT" }, nil},
		{"cash paid in at a bank", func(d *Donation) { d.Method = "BANK_DEPOSIT" }, nil},
		{"cash", func(d *Donation) { d.Method = "CASH" }, ErrMethodNotAllowed},
		{"other", func(d *Donation) { d.Method = "OTHER" }, ErrMethodNotAllowed},
		{"no method", func(d *Donation) { d.Method = "" }, ErrMethodNotAllowed},
		{"over the limit", func(d *Donation) { d.AmountCents = SimpleProofLimitCents + 1 }, ErrOverLimit},
		{"not receiptable", func(d *Donation) { d.Receiptable = false }, ErrNotReceiptable},
	} {
		d := ok
		tc.change(&d)
		if err := CheckProof(d); !errors.Is(err, tc.want) || (tc.want == nil && err != nil) {
			t.Errorf("%s: %v, want %v", tc.name, err, tc.want)
		}
	}
}

// TestSimpleProof: a proof seals its page, extends the periods, excludes
// a receipt and the other way round; after a revocation it is possible
// (AK 10).
func TestSimpleProof(t *testing.T) {
	c := receiptStore(t, "2026-03-10")
	ctx := context.Background()
	d := c.give(pseudo("m1"), 30000)
	p, page, err := c.IssueProof(ctx, d, "Hilde Spenderin", renderProof, "sub-k")
	if err != nil || p.IssuedOn != "2026-03-10" || !strings.Contains(string(page), "Hilde Spenderin 30000") {
		t.Fatalf("%+v %v", p, err)
	}
	if strings.Contains(c.dbText(), "Hilde") {
		t.Fatal("name in plain text")
	}
	if n := c.count(`SELECT count(*) FROM simple_proofs WHERE retain_until = '2036-12-31'`); n != 1 {
		t.Fatal("proof period")
	}
	if n := c.count(`SELECT count(*) FROM donations WHERE id = ? AND retain_until = '2036-12-31'`, d); n != 1 {
		t.Fatal("donation period")
	}
	if n := c.count(`SELECT count(*) FROM audit WHERE action = 'SIMPLE_PROOF_ISSUED' AND object_id = ?`, p.ID); n != 1 {
		t.Fatal("audit")
	}
	if _, err := c.issue(d); !errors.Is(err, ErrAlreadyProven) {
		t.Fatalf("receipt of a proven donation: %v", err)
	}
	if _, _, err := c.IssueProof(ctx, d, "Hilde", renderProof, "sub-k"); !errors.Is(err, ErrAlreadyProven) {
		t.Fatalf("second proof: %v", err)
	}
	if _, err := c.CancelDonation(ctx, d, "RETURNED", "sub-k"); !errors.Is(err, ErrAlreadyProven) {
		t.Fatalf("cancel a proven donation: %v", err)
	}
	if n := c.count(`SELECT count(*) FROM donations WHERE cancels_id = ?`, d); n != 0 {
		t.Fatal("cancellation written")
	}
	if _, err := c.PrepareCollective(ctx, p.DonorID, 2026); !errors.Is(err, ErrNothingToReceipt) {
		t.Fatalf("collective: %v", err)
	}
	receipted := c.give(pseudo("m2"), 100)
	r := c.mustIssue(receipted)
	if _, _, err := c.IssueProof(ctx, receipted, "Hilde", renderProof, "sub-k"); !errors.Is(err, ErrDonationReceipted) {
		t.Fatalf("proof of a receipted donation: %v", err)
	}
	if _, err := c.RevokeReceipt(ctx, r.ID, "x", "sub-k"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.IssueProof(ctx, receipted, "Hilde", renderProof, "sub-k"); err != nil {
		t.Fatalf("proof after revocation: %v", err)
	}
	if _, _, err := c.IssueProof(ctx, c.give(pseudo("m3"), 30001), "Hilde", renderProof, "sub-k"); !errors.Is(err, ErrOverLimit) {
		t.Fatalf("over limit: %v", err)
	}
	again, reprint, err := c.ReprintProof(ctx, p.ID, "sub-p")
	if err != nil || string(reprint) != string(page) || again.SHA256 != p.SHA256 {
		t.Fatalf("reprint %v", err)
	}
	if n := c.count(`SELECT count(*) FROM audit WHERE action = 'SIMPLE_PROOF_REPRINTED' AND sub = 'sub-p'`); n != 1 {
		t.Fatal("reprint audit")
	}
	if _, _, err := c.ReprintProof(ctx, NewUUID(), "sub-p"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}
	list, err := c.SimpleProofs(ctx, 2026)
	i := slices.IndexFunc(list, func(x SimpleProof) bool { return x.ID == p.ID })
	if err != nil || len(list) != 2 || i < 0 || list[i].DonorID != p.DonorID || list[i].DonationID != d {
		t.Fatalf("%+v %v", list, err)
	}
	if list, _ := c.SimpleProofs(ctx, 2025); len(list) != 0 {
		t.Fatalf("2025: %+v", list)
	}
}

// TestProofRace: 20 parallel receipts and proofs of one donation, one
// wins (AK 10).
func TestProofRace(t *testing.T) {
	c := receiptStore(t, "2026-03-10")
	ctx := context.Background()
	d := c.give(pseudo("m1"), 1000)
	var wg sync.WaitGroup
	var mu sync.Mutex
	won, lost := 0, 0
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var err error
			if i%2 == 0 {
				_, err = c.issue(d)
			} else {
				_, _, err = c.IssueProof(ctx, d, "Hilde", renderProof, "sub-k")
			}
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				won++
			case errors.Is(err, ErrDonationReceipted), errors.Is(err, ErrAlreadyProven):
				lost++
			default:
				t.Errorf("unexpected: %v", err)
			}
		}()
	}
	wg.Wait()
	if won != 1 || lost != 19 {
		t.Fatalf("won %d lost %d", won, lost)
	}
	if n := c.count(`SELECT (SELECT count(*) FROM simple_proofs) + (SELECT count(*) FROM receipt_items WHERE active = 1)`); n != 1 {
		t.Fatalf("rows %d", n)
	}
}

// TestNumbers: issued, revoked, the replacement, a gap after a restore
// and the end; a broken chain names its number (AK 11).
func TestNumbers(t *testing.T) {
	ctx := context.Background()
	marker := filepath.Join(t.TempDir(), "restored_at")
	writeMarker(t, marker, "")
	c := &clockStore{t: t, path: filepath.Join(t.TempDir(), "spenden.db")}
	c.setDay("2026-03-10")
	c.Store = open(t, c.path, Options{Key: key(t, 1), Now: func() time.Time { return c.now }, RestoredAtFile: marker})
	setUpReceipts(t, c)
	d := c.give(pseudo("m1"), 1000)
	first := c.mustIssue(d)
	c.mustIssue(c.give(pseudo("m2"), 2000))
	if _, err := c.RevokeReceipt(ctx, first.ID, "Name falsch", "sub-k"); err != nil {
		t.Fatal(err)
	}
	writeMarker(t, marker, "2026-03-05T02:00:00Z")
	if err := c.AckRestore(ctx, "2026-03-05T02:00:00Z", map[int]int{2026: 5}, "sub-k"); err != nil {
		t.Fatal(err)
	}
	third, _, err := c.IssueReceipt(ctx, IssueInput{Kind: SingleMoney, DonationIDs: []string{d}, Recipient: testRecipient, Source: AddressManual,
		ReplacesID: first.ID}, render, "sub-k")
	if err != nil || third.Number != "2026-0005" {
		t.Fatalf("%+v %v", third, err)
	}
	list, err := c.Numbers(ctx, 2026)
	if err != nil || list.Chain.State != ChainComplete || len(list.Rows) != 4 {
		t.Fatalf("%+v %v", list, err)
	}
	r0, gap, r2 := list.Rows[0].Receipt, list.Rows[2].Gap, list.Rows[3].Receipt
	if r0 == nil || r0.State != ReceiptRevoked || r0.ReplacedBy == nil || *r0.ReplacedBy != "2026-0005" || r0.TotalCents != 1000 {
		t.Fatalf("first %+v", r0)
	}
	if gap == nil || gap.From != "2026-0003" || gap.To != "2026-0004" || !gap.Explained || *gap.Next != "2026-0005" || !strings.HasPrefix(*gap.SetAt, "2026-03-10") {
		t.Fatalf("gap %+v", gap)
	}
	if r2 == nil || r2.Replaces == nil || *r2.Replaces != "2026-0001" {
		t.Fatalf("third %+v", r2)
	}
	// A floor beyond the last receipt is a gap at the end.
	writeMarker(t, marker, "2026-03-09T02:00:00Z")
	if err := c.AckRestore(ctx, "2026-03-09T02:00:00Z", map[int]int{2026: 9}, "sub-k"); err != nil {
		t.Fatal(err)
	}
	if list, _ = c.Numbers(ctx, 2026); len(list.Rows) != 5 || list.Rows[4].Gap == nil || list.Rows[4].Gap.To != "2026-0008" || *list.Rows[4].Gap.Next != "2026-0009" {
		t.Fatalf("end %+v", list.Rows)
	}
	c.dropRetention()
	c.deleteReceipt("2026-0002")
	list, err = c.Numbers(ctx, 2026)
	if err != nil || list.Chain.State != ChainBroken || list.Chain.BrokenAt != "2026-0002" || list.Rows[1].Gap == nil || list.Rows[1].Gap.Explained {
		t.Fatalf("broken %+v %v", list, err)
	}
	if empty, err := c.Numbers(ctx, 2025); err != nil || len(empty.Rows) != 0 || empty.Chain.State != ChainComplete {
		t.Fatalf("2025 %+v %v", empty, err)
	}
}

// TestRunDonors: every donor with open donations, with what the run needs
// and no address.
func TestRunDonors(t *testing.T) {
	c := receiptStore(t, "2026-03-10")
	ctx := context.Background()
	c.give(pseudo("m1"), 1000)
	c.give(pseudo("m1"), 500)
	c.mustIssue(c.give(pseudo("m2"), 100))
	if _, err := c.AddDonations(ctx, []NewDonation{externalDonation("Erika", &Address{Street: "Weg 1", Postcode: "09111", City: "Chemnitz"}, "2026-03-01", 700),
		externalDonation("Otto", nil, "2026-03-01", 300)}, "sub-k"); err != nil {
		t.Fatal(err)
	}
	list, err := c.RunDonors(ctx, 2026)
	if err != nil || len(list) != 3 {
		t.Fatalf("%+v %v", list, err)
	}
	byKind := map[string]RunDonor{}
	for _, d := range list {
		switch {
		case d.Member != nil:
			byKind["member"] = d
		case d.HasAddress:
			byKind["with"] = d
		default:
			byKind["without"] = d
		}
	}
	if m := byKind["member"]; m.Donations != 2 || m.TotalCents != 1500 || *m.Member != pseudo("m1") {
		t.Fatalf("member %+v", m)
	}
	if w := byKind["with"]; *w.Name != "Erika" || w.TotalCents != 700 || byKind["without"].HasAddress {
		t.Fatalf("external %+v", byKind)
	}
}

// TestProofSubjects: export and erasure of member and account cover the
// proofs; the purge deletes them and the prints after their period.
func TestProofSubjects(t *testing.T) {
	c := receiptStore(t, "2026-03-10")
	ctx := context.Background()
	m := pseudo("m1")
	p, page, err := c.IssueProof(ctx, c.give(m, 1000), "Hilde", renderProof, "sub-k")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.IssueReceipt(ctx, IssueInput{Kind: SingleMoney, DonationIDs: []string{c.give(m, 500)}, Recipient: testRecipient,
		Source: AddressManual, Printed: true}, render, "sub-k"); err != nil {
		t.Fatal(err)
	}
	exp, err := c.ExportMember(ctx, m)
	if err != nil || len(exp.SimpleProofs) != 1 || exp.SimpleProofs[0].HTML == nil || *exp.SimpleProofs[0].HTML != string(page) {
		t.Fatalf("%+v %v", exp, err)
	}
	acc, err := c.ExportAccount(ctx, "sub-k")
	if err != nil || len(acc.ProofsIssued) != 1 || acc.ProofsIssued[0].ID != p.ID {
		t.Fatalf("%+v %v", acc, err)
	}
	erased, err := c.EraseMember(ctx, m)
	if err != nil || !erased.SimpleProofs || !erased.Receipts {
		t.Fatalf("%+v %v", erased, err)
	}
	if _, _, err := c.EraseAccount(ctx, "sub-k"); err != nil {
		t.Fatal(err)
	}
	if n := c.count(`SELECT count(*) FROM simple_proofs WHERE issued_by_sub IS NULL`); n != 1 {
		t.Fatal("sub kept")
	}
	if n, err := c.PurgeSimpleProofs(ctx); err != nil || n != 0 {
		t.Fatalf("early purge %d %v", n, err)
	}
	// Past their period (set back past the triggers), proofs go, and the
	// prints with their receipts.
	c.dropRetention()
	for _, q := range []string{`DROP TRIGGER simple_proofs_immutable`, `UPDATE simple_proofs SET retain_until = '2001-12-31'`,
		`UPDATE receipts SET retain_until = '2001-12-31'`} {
		if _, err := c.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := c.PurgeSimpleProofs(ctx); err != nil || n != 1 {
		t.Fatalf("purge %d %v", n, err)
	}
	if n, _, err := c.PurgeReceipts(ctx); err != nil || n != 1 || c.count(`SELECT count(*) FROM receipt_prints`) != 0 {
		t.Fatalf("purge receipts %d %v", n, err)
	}
}

// dbText is the database file with its WAL, as text.
func (c *clockStore) dbText() string {
	c.t.Helper()
	text := ""
	for _, suffix := range []string{"", "-wal"} {
		raw, err := os.ReadFile(c.path + suffix)
		if err == nil {
			text += string(raw)
		}
	}
	return text
}

// TestPageTooLarge: a page over MaxPageBytes is its own error and saves
// nothing.
func TestPageTooLarge(t *testing.T) {
	c := receiptStore(t, "2026-03-10")
	d := c.give(pseudo("m1"), 100)
	big := func(Numbered) ([]byte, error) { return make([]byte, MaxPageBytes+1), nil }
	if _, _, err := c.IssueReceipt(context.Background(), IssueInput{Kind: SingleMoney, DonationIDs: []string{d}, Recipient: testRecipient,
		Source: AddressManual}, big, "sub-k"); !errors.Is(err, ErrPageTooLarge) {
		t.Fatalf("%v", err)
	}
	if c.count(`SELECT count(*) FROM receipts`) != 0 {
		t.Fatal("saved")
	}
}

// TestDonationCovered: Donations names the valid receipt or the proof a
// donation is in; a revocation frees it again.
func TestDonationCovered(t *testing.T) {
	c := receiptStore(t, "2026-03-10")
	ctx := context.Background()
	open := c.give(pseudo("m1"), 1000)
	receipted := c.give(pseudo("m2"), 2000)
	issued := c.mustIssue(receipted)
	revoked := c.give(pseudo("m3"), 3000)
	gone := c.mustIssue(revoked)
	if _, err := c.RevokeReceipt(ctx, gone.ID, "Betrag falsch", "sub-k"); err != nil {
		t.Fatal(err)
	}
	proven := c.give(pseudo("m4"), 4000)
	proof, _, err := c.IssueProof(ctx, proven, "Hilde", renderProof, "sub-k")
	if err != nil {
		t.Fatal(err)
	}
	list, err := c.Donations(ctx, DonationFilter{Year: 2026})
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]Donation{}
	for _, d := range list {
		byID[d.ID] = d
	}
	for _, tc := range []struct {
		name string
		id   string
		want *Coverage
	}{
		{"open", open, nil},
		{"receipted", receipted, &Coverage{Kind: CoveredReceipt, ID: issued.ID, Number: issued.Number}},
		{"revoked", revoked, nil},
		{"proven", proven, &Coverage{Kind: CoveredProof, ID: proof.ID}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := byID[tc.id].Covered
			if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Fatalf("covered %+v, want %+v", got, tc.want)
			}
		})
	}
}
