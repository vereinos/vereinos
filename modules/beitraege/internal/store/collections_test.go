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
	"testing"
	"testing/fstest"
	"time"

	"vereinos.org/vereinos/modules/beitraege/internal/sepa"
	"vereinos.org/vereinos/modules/beitraege/internal/store/storetest"
)

const (
	creditorID = "DE98ZZZ09999999999"
	clubIBAN   = "DE02120300000000202051"
)

// member is a pseudonym of the letter c.
func member(c string) string { return strings.Repeat(c, 43) }

// collectStore opens a store with the data key 1 on Monday 2027-03-01
// (earliest collection Wednesday 2027-03-03), the prefix VFL and the
// creditor data.
func collectStore(t *testing.T) (*Store, *time.Time) {
	t.Helper()
	now := time.Date(2027, 3, 1, 10, 0, 0, 0, time.UTC)
	s := keyStore(t, filepath.Join(t.TempDir(), "beitraege.db"), 1, &now)
	setPrefix(t, s)
	setCreditor(t, s, creditorID)
	return s, &now
}

func setCreditor(t *testing.T, s *Store, id string) *CreditorView {
	t.Helper()
	c, err := s.PutCreditor(context.Background(), Creditor{Name: "TSV Musterstadt e. V.", Address: "Am Platz 1", CreditorID: id, IBAN: clubIBAN}, "sub-setup")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// debitMandate creates a mandate of iban signed on signed for members.
func debitMandate(t *testing.T, s *Store, signed string, members ...string) Mandate {
	t.Helper()
	m := newMandate(ibanDE, members...)
	m.SignedOn, m.AllowDuplicate = signed, true
	return mustCreate(t, s, m)
}

// confirmCreate creates a collection on date, confirming the creditor
// change when one is pending.
func confirmCreate(t *testing.T, s *Store, date string) Collection {
	t.Helper()
	ctx := context.Background()
	pv, err := s.PreviewCollection(ctx, date)
	if err != nil {
		t.Fatal(err)
	}
	var at *string
	if pv.CreditorChange != nil {
		at = &pv.CreditorChange.ChangedAt
	}
	c, err := s.CreateCollection(ctx, date, at, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// rowCounts counts the rows of every table.
func rowCounts(t *testing.T, s *Store) map[string]int {
	t.Helper()
	names, err := stringSet(context.Background(), s.db, `SELECT name FROM sqlite_schema WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int{}
	for name := range names {
		var n int
		if err := s.db.QueryRow(`SELECT count(*) FROM ` + name).Scan(&n); err != nil {
			t.Fatal(err)
		}
		out[name] = n
	}
	return out
}

func skippedReasons(pv CollectionPreview) map[string]string {
	out := map[string]string{}
	for _, sk := range pv.Skipped {
		out[sk.Member+" "+sk.Period] = sk.Reason
	}
	return out
}

// TestSelectCollection: which keys a collection takes and why it skips
// the others.
func TestSelectCollection(t *testing.T) {
	ctx := context.Background()
	s, now := collectStore(t)
	at := day("2027-01-02")
	family := debitMandate(t, s, "2026-01-15", member("B"), member("C"))
	anna := debitMandate(t, s, "2026-01-15", member("A"))
	for _, m := range []string{"A", "B", "C", "D", "E", "F", "G", "H", "I"} {
		seedCharge(t, s, member(m), "2027", "2027-01-31", 12000, at)
	}
	// Due after the day of collection: neither taken nor skipped.
	seedCharge(t, s, member("A"), "2027-Q2", "2027-04-15", 3000, at)
	// Anna paid part by transfer: only the rest is collected.
	if _, err := s.CreatePayment(ctx, Payment{ChargeID: s.mustCurrent(t, member("A"), "2027"), AmountCents: 5000, PaidOn: "2027-02-01", Method: "TRANSFER"}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	// Dora pays by transfer: not in the collection, not skipped.
	if _, err := s.PutPayer(ctx, Payer{Member: member("D"), Method: "TRANSFER"}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	// Erik has no payer row, Fritz direct debit without a mandate.
	if _, err := s.PutPayer(ctx, Payer{Member: member("F"), Method: "DEBIT"}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	// Gina's mandate was revoked, Hans's expired on 2027-01-15 and the
	// daily run has not marked it yet.
	gina := debitMandate(t, s, "2026-01-15", member("G"))
	if _, err := s.RevokeMandate(ctx, gina.ID, "2027-02-01", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	debitMandate(t, s, "2024-01-15", member("H"))
	// Ida has more credit on 2026 than is open on 2027.
	seedCharge(t, s, member("I"), "2026", "2026-01-31", 5000, at)
	if _, err := s.CreatePayment(ctx, Payment{ChargeID: s.mustCurrent(t, member("I"), "2026"), AmountCents: 20000, PaidOn: "2027-02-01", Method: "TRANSFER"}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	debitMandate(t, s, "2026-01-15", member("I"))

	before := rowCounts(t, s)
	pv, err := s.PreviewCollection(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if after := rowCounts(t, s); fmt.Sprint(after) != fmt.Sprint(before) {
		t.Fatalf("the preview wrote:\n%v\n%v", before, after)
	}
	if pv.EarliestDate != "2027-03-03" || pv.CollectionDate != "2027-03-03" || pv.NbOfTxs != 2 || pv.CtrlSumCents != 24000+7000 ||
		pv.CreditorIBAN == nil || *pv.CreditorIBAN != "DE02 •••• 2051" || pv.RestoreLocked {
		t.Fatalf("preview %+v", pv)
	}
	want := []PreviewItem{
		{MandateReference: family.Reference, IBAN: "••••3000", AmountCents: 24000, Charges: 2},
		{MandateReference: anna.Reference, IBAN: "••••3000", AmountCents: 7000, Charges: 1},
	}
	if fmt.Sprint(pv.Items) != fmt.Sprint(want) {
		t.Fatalf("items %+v", pv.Items)
	}
	wantSkipped := map[string]string{
		member("E") + " 2027": SkipNoPayer, member("F") + " 2027": SkipNoMandate, member("G") + " 2027": SkipMandateEnded,
		member("H") + " 2027": SkipMandateExpired, member("I") + " 2027": SkipCredit,
	}
	if got := skippedReasons(pv); fmt.Sprint(got) != fmt.Sprint(wantSkipped) {
		t.Fatalf("skipped %v", got)
	}
	// After the daily run Hans's mandate is EXPIRED: the same reason.
	if n, err := s.ExpireMandates(ctx); err != nil || n != 1 {
		t.Fatalf("expire %d %v", n, err)
	}
	if pv, err = s.PreviewCollection(ctx, "2027-03-31"); err != nil || skippedReasons(pv)[member("H")+" 2027"] != SkipMandateExpired {
		t.Fatalf("after expiry %v %v", skippedReasons(pv), err)
	}

	c := confirmCreate(t, s, "2027-03-03")
	if c.NbOfTxs != 2 || c.CtrlSumCents != 31000 || c.State != CollectionCreated || c.CreditorIBAN != "••••2051" || len(c.FileHash) != 12 ||
		c.FileHashHint != FileHashHint || len(c.Items) != 2 {
		t.Fatalf("collection %+v", c)
	}
	var shares []string
	rows, err := s.db.Query(`SELECT c.member, ic.amount_cents FROM collection_item_charges ic JOIN charges c ON c.id = ic.charge_id
		JOIN collection_items i ON i.id = ic.item_id ORDER BY c.member`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var m string
		var n int64
		if err := rows.Scan(&m, &n); err != nil {
			t.Fatal(err)
		}
		shares = append(shares, fmt.Sprintf("%s:%d", m[:1], n))
	}
	rows.Close()
	if fmt.Sprint(shares) != "[A:7000 B:12000 C:12000]" {
		t.Fatalf("shares %v", shares)
	}
	_ = now
}

// mustCurrent returns the ID of the highest revision of member in period.
func (s *Store) mustCurrent(t *testing.T, m, period string) string {
	t.Helper()
	var id string
	if err := s.db.QueryRow(`SELECT id FROM charges WHERE member = ? AND period = ? AND cancels_charge_id IS NULL ORDER BY revision DESC LIMIT 1`, m, period).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// TestCollectionLimit: at most sepa.MaxTransactions mandates, by
// reference; the rest is skipped with limit.
func TestCollectionLimit(t *testing.T) {
	ctx := context.Background()
	s, _ := collectStore(t)
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	for i := range sepa.MaxTransactions + 1 {
		id, m := fmt.Sprintf("m%05d", i), fmt.Sprintf("member%05d", i)
		for _, q := range []struct {
			sql  string
			args []any
		}{
			{`INSERT INTO mandates (id, reference, holder_name, iban_enc, iban_hmac, iban_head, iban_last4, signed_on, status, created_at, updated_at)
				VALUES (?, ?, 'Hilde', ?, ?, 'DE89', '3000', '2026-01-15', 'ACTIVE', '2026-01-15T00:00:00.000Z', '2026-01-15T00:00:00.000Z')`,
				[]any{id, fmt.Sprintf("VFL-%05d", i), s.keys.Seal(id, ibanDE), strings.Repeat("0", 64)}},
			{`INSERT INTO payers (member, method, mandate_id) VALUES (?, 'DEBIT', ?)`, []any{m, id}},
			{`INSERT INTO charges (id, member, fee_type_id, department_id, period, revision, due_on, base_cents, amount_cents, created_at, retain_until)
				VALUES (?, ?, 'fee-a', 'dep-1', '2027', 1, '2027-01-31', 100, 100, '2027-01-02T00:00:00.000Z', '2035-12-31')`, []any{"c" + id, m}},
		} {
			if _, err := tx.Exec(q.sql, q.args...); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	pv, err := s.PreviewCollection(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if pv.NbOfTxs != sepa.MaxTransactions || len(pv.Skipped) != 1 || pv.Skipped[0].Reason != SkipLimit || pv.Skipped[0].Member != "member05000" {
		t.Fatalf("%d transactions, skipped %+v", pv.NbOfTxs, pv.Skipped)
	}
	c := confirmCreate(t, s, pv.CollectionDate)
	if c.NbOfTxs != sepa.MaxTransactions {
		t.Fatalf("collection %d", c.NbOfTxs)
	}
	if _, file, err := s.CollectionFile(ctx, c.ID, "sub-kasse"); err != nil || strings.Count(string(file), "<DrctDbtTxInf>") != sepa.MaxTransactions {
		t.Fatalf("file %v", err)
	}
}

// TestCollectionLifecycle: a collection takes its charges out of the
// next; discarded they are open again; a charge in a collection cannot
// be cancelled or corrected; items and their charges never change.
func TestCollectionLifecycle(t *testing.T) {
	ctx := context.Background()
	s, _ := collectStore(t)
	debitMandate(t, s, "2026-01-15", member("A"))
	seedCharge(t, s, member("A"), "2027", "2027-01-31", 12000, day("2027-01-02"))
	charge := s.mustCurrent(t, member("A"), "2027")
	first := confirmCreate(t, s, "2027-03-03")

	pv, err := s.PreviewCollection(ctx, "2027-03-04")
	if err != nil || pv.NbOfTxs != 0 || skippedReasons(pv)[member("A")+" 2027"] != SkipInCollection {
		t.Fatalf("second preview %+v %v", pv, err)
	}
	if _, err := s.CreateCollection(ctx, "2027-03-04", nil, "sub-kasse"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("second collection without charges: %v", err)
	}
	if _, err := s.CancelCharge(ctx, charge, "sub-kasse"); !errors.Is(err, ErrChargeInCollection) {
		t.Fatalf("cancel: %v", err)
	}
	if _, err := s.CorrectCharge(ctx, charge, 100, nil, "sub-kasse"); !errors.Is(err, ErrChargeInCollection) {
		t.Fatalf("correct: %v", err)
	}
	for _, q := range []string{
		`UPDATE collection_items SET amount_cents = 1`,
		`DELETE FROM collection_items`,
		`UPDATE collection_item_charges SET amount_cents = 1`,
		`DELETE FROM collection_item_charges`,
		`UPDATE collections SET total_cents = 1`,
		`UPDATE collections SET state = 'BOOKED'`,
		`DELETE FROM collections`,
	} {
		if _, err := s.db.Exec(q); err == nil {
			t.Errorf("%s: allowed", q)
		}
	}
	for _, to := range []string{CollectionCreated, CollectionBooked, CollectionRejected} {
		if _, err := s.SetCollectionState(ctx, first.ID, to, true, "sub-kasse"); !errors.Is(err, ErrInvalidTransition) {
			t.Errorf("CREATED → %s: %v", to, err)
		}
	}
	if _, err := s.SetCollectionState(ctx, first.ID, "PAID", false, "sub-kasse"); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown state: %v", err)
	}
	if _, err := s.SetCollectionState(ctx, "nope", CollectionDiscarded, false, "sub-kasse"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown collection: %v", err)
	}
	c, err := s.SetCollectionState(ctx, first.ID, CollectionDiscarded, false, "sub-other")
	if err != nil || c.State != CollectionDiscarded {
		t.Fatalf("discard %+v %v", c, err)
	}
	if _, err := s.SetCollectionState(ctx, first.ID, CollectionSubmitted, false, "sub-kasse"); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("DISCARDED → SUBMITTED: %v", err)
	}
	if _, _, err := s.CollectionFile(ctx, first.ID, "sub-kasse"); !errors.Is(err, ErrNotCreated) {
		t.Fatalf("file of a discarded collection: %v", err)
	}
	// Open again: a new collection takes the charge, which can then be
	// submitted.
	second := confirmCreate(t, s, "2027-03-04")
	if second.NbOfTxs != 1 || second.CtrlSumCents != 12000 {
		t.Fatalf("second %+v", second)
	}
	if c, err := s.SetCollectionState(ctx, second.ID, CollectionSubmitted, false, "sub-kasse"); err != nil || c.State != CollectionSubmitted {
		t.Fatalf("submit %+v %v", c, err)
	}
	if _, err := s.CancelCharge(ctx, charge, "sub-kasse"); !errors.Is(err, ErrChargeInCollection) {
		t.Fatalf("cancel while submitted: %v", err)
	}
	var details []string
	rows, err := s.db.Query(`SELECT action || ' ' || coalesce(detail, '') || ' ' || sub FROM audit WHERE action = 'STATE_CHANGED' ORDER BY rowid`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			t.Fatal(err)
		}
		details = append(details, d)
	}
	rows.Close()
	want := []string{"STATE_CHANGED CREATED sub-kasse", "STATE_CHANGED CREATED_DISCARDED sub-other", "STATE_CHANGED CREATED sub-kasse",
		"STATE_CHANGED CREATED_SUBMITTED sub-kasse"}
	if fmt.Sprint(details) != fmt.Sprint(want) {
		t.Fatalf("audit %v", details)
	}
	list, err := s.Collections(ctx)
	if err != nil || len(list) != 2 || list[0].ID != second.ID || list[0].Items != nil {
		t.Fatalf("list %+v %v", list, err)
	}
}

// TestCollectionDate: from the earliest day to a year ahead, business
// days only.
func TestCollectionDate(t *testing.T) {
	ctx := context.Background()
	s, _ := collectStore(t)
	debitMandate(t, s, "2026-01-15", member("A"))
	seedCharge(t, s, member("A"), "2027", "2027-01-31", 12000, day("2027-01-02"))
	for _, d := range []string{"2027-03-02", "2027-03-06", "2027-03-26", "2028-03-02", "2027-3-3", "x"} {
		if _, err := s.PreviewCollection(ctx, d); !errors.Is(err, ErrInvalid) {
			t.Errorf("preview %s: %v", d, err)
		}
		if _, err := s.CreateCollection(ctx, d, nil, "sub-kasse"); !errors.Is(err, ErrInvalid) && !errors.Is(err, ErrCreditorUnconfirmed) {
			t.Errorf("create %s: %v", d, err)
		}
	}
	if _, err := s.CreateCollection(ctx, "", nil, "sub-kasse"); !errors.Is(err, ErrInvalid) {
		t.Errorf("create without day: %v", err)
	}
	for _, d := range []string{"2027-03-03", "2028-03-01"} {
		if _, err := s.PreviewCollection(ctx, d); err != nil {
			t.Errorf("preview %s: %v", d, err)
		}
	}
}

// TestCollectionCreditor: a change of the creditor data must be
// confirmed with its time once, by the next collection.
func TestCollectionCreditor(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2027, 3, 1, 10, 0, 0, 0, time.UTC)
	s := keyStore(t, filepath.Join(t.TempDir(), "beitraege.db"), 1, &now)
	setPrefix(t, s)
	debitMandate(t, s, "2026-01-15", member("A"))
	seedCharge(t, s, member("A"), "2027", "2027-01-31", 12000, day("2027-01-02"))
	if _, err := s.CreateCollection(ctx, "2027-03-03", nil, "sub-kasse"); !errors.Is(err, ErrCreditorMissing) {
		t.Fatalf("without creditor: %v", err)
	}
	cred := setCreditor(t, s, creditorID)
	pv, err := s.PreviewCollection(ctx, "")
	if err != nil || pv.CreditorChange == nil || *pv.CreditorChange != (CreditorChange{IBANMasked: "DE02 •••• 2051", ChangedAt: cred.ChangedAt, Changed: true}) {
		t.Fatalf("preview %+v %v", pv.CreditorChange, err)
	}
	wrong := "2027-03-01T09:00:00.000Z"
	for _, at := range []*string{nil, &wrong} {
		if _, err := s.CreateCollection(ctx, "2027-03-03", at, "sub-kasse"); !errors.Is(err, ErrCreditorUnconfirmed) {
			t.Fatalf("confirmed with %v: %v", at, err)
		}
	}
	// The creditor changes between preview and create.
	now = now.Add(time.Minute)
	setCreditor(t, s, "AT61ZZZ01234567890")
	if _, err := s.CreateCollection(ctx, "2027-03-03", &pv.CreditorChange.ChangedAt, "sub-kasse"); !errors.Is(err, ErrCreditorUnconfirmed) {
		t.Fatalf("changed since the preview: %v", err)
	}
	now = now.Add(time.Minute)
	c := confirmCreate(t, s, "2027-03-03")
	var confirmed int
	if err := s.db.QueryRow(`SELECT count(*) FROM audit WHERE action = 'CREDITOR_CONFIRMED' AND object_id = ?`, c.ID).Scan(&confirmed); err != nil || confirmed != 1 {
		t.Fatalf("CREDITOR_CONFIRMED %d %v", confirmed, err)
	}
	// The next collection needs no confirmation.
	seedCharge(t, s, member("A"), "2027-Q2", "2027-03-01", 100, day("2027-01-02"))
	now = now.Add(time.Minute)
	if pv, err := s.PreviewCollection(ctx, "2027-03-05"); err != nil || pv.CreditorChange != nil {
		t.Fatalf("after confirmation %+v %v", pv.CreditorChange, err)
	}
	if _, err := s.CreateCollection(ctx, "2027-03-05", nil, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
}

// TestCollectionFile: the file is written anew and must match its hash;
// it reports SMNDA and an old creditor ID, unless it changed back.
func TestCollectionFile(t *testing.T) {
	ctx := context.Background()
	s, now := collectStore(t)
	m := debitMandate(t, s, "2026-01-15", member("A"))
	seedCharge(t, s, member("A"), "2027", "2027-01-31", 12000, day("2027-01-02"))
	newIBAN := ibanAT
	if _, err := s.ChangeMandate(ctx, m.ID, MandateChange{IBAN: &newIBAN}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(time.Minute)
	setCreditor(t, s, "AT61ZZZ01234567890")
	*now = now.Add(time.Minute)
	c := confirmCreate(t, s, "2027-03-03")
	name, file, err := s.CollectionFile(ctx, c.ID, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	again, _, err := s.CollectionFile(ctx, c.ID, "sub-kasse")
	_ = again
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(name, "pain008-2027-03-03-") || !strings.HasSuffix(name, ".xml") {
		t.Fatalf("name %q", name)
	}
	for _, want := range []string{"<Id>SMNDA</Id>", "<Id>" + creditorID + "</Id>", "<IBAN>" + ibanAT + "</IBAN>", "<IBAN>" + clubIBAN + "</IBAN>",
		"<Ustrd>Mitgliedsbeitrag 2027 " + m.Reference + "</Ustrd>", "<Nm>Hilde Kontoinhaberin</Nm>", "<SeqTp>RCUR</SeqTp>",
		"<ReqdColltnDt>2027-03-03</ReqdColltnDt>", "<CreDtTm>2027-03-01T10:02:00.000Z</CreDtTm>"} {
		if !strings.Contains(string(file), want) {
			t.Errorf("file lacks %s", want)
		}
	}
	var downloads int
	if err := s.db.QueryRow(`SELECT count(*) FROM audit WHERE action = 'FILE_DOWNLOADED' AND object_id = ? AND sub = 'sub-kasse'`, c.ID).Scan(&downloads); err != nil || downloads != 2 {
		t.Fatalf("downloads %d %v", downloads, err)
	}
	// A→B→A: the old creditor ID is the current one again.
	*now = now.Add(time.Minute)
	setCreditor(t, s, creditorID)
	if _, _, err := s.CollectionFile(ctx, c.ID, "sub-kasse"); !errors.Is(err, ErrFileChanged) {
		t.Fatalf("after the creditor changed back: %v", err)
	}
	if _, err := s.SetCollectionState(ctx, c.ID, CollectionDiscarded, false, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(time.Minute)
	c2 := confirmCreate(t, s, "2027-03-03")
	_, file, err = s.CollectionFile(ctx, c2.ID, "sub-kasse")
	if err != nil || strings.Contains(string(file), "OrgnlCdtrSchmeId") || !strings.Contains(string(file), "<Id>SMNDA</Id>") {
		t.Fatalf("A→B→A: %v\n%s", err, file)
	}
	// A new IBAN at the mandate changes the file.
	other := makeIBAN("DE", "500105175407324931")
	if _, err := s.ChangeMandate(ctx, m.ID, MandateChange{IBAN: &other, AllowDuplicate: true}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.CollectionFile(ctx, c2.ID, "sub-kasse"); !errors.Is(err, ErrFileChanged) {
		t.Fatalf("after a new IBAN: %v", err)
	}
	// The audit log fails: no file.
	if _, err := s.db.Exec(`CREATE TRIGGER audit_fails BEFORE INSERT ON audit BEGIN SELECT RAISE(ABORT, 'disk full'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetCollectionState(ctx, c2.ID, CollectionDiscarded, false, "sub-kasse"); err == nil {
		t.Fatal("state changed without audit")
	}
}

// makeIBAN returns the IBAN of country and bban with its check digits.
func makeIBAN(country, bban string) string {
	rest := 0
	for _, c := range bban + country + "00" {
		if c >= 'A' {
			rest = (rest*100 + int(c-'A') + 10) % 97
		} else {
			rest = (rest*10 + int(c-'0')) % 97
		}
	}
	return fmt.Sprintf("%s%02d%s", country, 98-rest, bban)
}

// TestCollectionKeys: a missing or changed data key creates no
// collection and no file.
func TestCollectionKeys(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "beitraege.db")
	now := time.Date(2027, 3, 1, 10, 0, 0, 0, time.UTC)
	s := keyStore(t, path, 1, &now)
	setPrefix(t, s)
	setCreditor(t, s, creditorID)
	debitMandate(t, s, "2026-01-15", member("A"))
	seedCharge(t, s, member("A"), "2027", "2027-01-31", 12000, day("2027-01-02"))
	c := confirmCreate(t, s, "2027-03-03")
	s.Close()
	wrong := keyStore(t, path, 2, &now)
	if _, _, err := wrong.CollectionFile(ctx, c.ID, "sub-kasse"); !errors.Is(err, ErrKeyChanged) {
		t.Fatalf("file with another key: %v", err)
	}
	if _, err := wrong.CreateCollection(ctx, "2027-03-04", nil, "sub-kasse"); !errors.Is(err, ErrKeyChanged) {
		t.Fatalf("create with another key: %v", err)
	}
	wrong.Close()
	none, err := Open(ctx, path, Options{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	defer none.Close()
	if _, _, err := none.CollectionFile(ctx, c.ID, "sub-kasse"); !errors.Is(err, ErrKeyUnavailable) {
		t.Fatalf("file without key: %v", err)
	}
	if pv, err := none.PreviewCollection(ctx, ""); err != nil || pv.NbOfTxs != 0 {
		t.Fatalf("preview without key %+v %v", pv, err)
	}
}

// TestRestoreLock: the restore marker locks creating, downloading and
// changing states until its time is confirmed.
func TestRestoreLock(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	mark := filepath.Join(dir, "restored_at")
	write := func(s string) {
		if err := os.WriteFile(mark, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("")
	now := time.Date(2027, 3, 1, 10, 0, 0, 0, time.UTC)
	s, err := Open(ctx, storetest.Migrated(t, filepath.Join(dir, "beitraege.db")), Options{Keys: testKeys(t, 1), Now: func() time.Time { return now }, RestoredAtFile: mark})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	setPrefix(t, s)
	setCreditor(t, s, creditorID)
	debitMandate(t, s, "2026-01-15", member("A"))
	seedCharge(t, s, member("A"), "2027", "2027-01-31", 12000, day("2027-01-02"))
	c := confirmCreate(t, s, "2027-03-03")

	locked := func(want bool) {
		t.Helper()
		st, err := s.Restore(ctx)
		if err != nil || st.Locked != want {
			t.Fatalf("restore %+v %v, want locked %v", st, err, want)
		}
		pv, err := s.PreviewCollection(ctx, "")
		if err != nil || pv.RestoreLocked != want {
			t.Fatalf("preview locked %v %v", pv.RestoreLocked, err)
		}
		wantErr := func(err error) {
			t.Helper()
			if want != errors.Is(err, ErrRestoreUnconfirmed) {
				t.Fatalf("err %v, want locked %v", err, want)
			}
		}
		_, _, err = s.CollectionFile(ctx, c.ID, "sub-kasse")
		wantErr(err)
		_, err = s.CreateCollection(ctx, "2027-03-04", nil, "sub-kasse")
		wantErr(err)
		_, err = s.SetCollectionState(ctx, "unknown", CollectionSubmitted, false, "sub-kasse")
		wantErr(err)
	}
	locked(false)
	write("2027-02-28T03:00:00Z\n")
	locked(true)
	for _, at := range []string{"", "2027-02-28T03:00:01Z", "gestern"} {
		if _, err := s.AckRestore(ctx, at, "sub-kasse"); !errors.Is(err, ErrInvalid) {
			t.Fatalf("ack %q: %v", at, err)
		}
	}
	st, err := s.AckRestore(ctx, "2027-02-28T04:00:00+01:00", "sub-kasse")
	if err != nil || st.Locked || st.RestoredAt == nil || *st.RestoredAt != "2027-02-28T03:00:00Z" || st.AcknowledgedAt == nil {
		t.Fatalf("ack %+v %v", st, err)
	}
	locked(false)
	// A later restore locks again.
	write("2027-03-01T03:00:00Z")
	locked(true)
	if _, err := s.AckRestore(ctx, "2027-03-01T03:00:00Z", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	locked(false)
	// A marker with fractions of a second: the confirmation keeps them,
	// so it unlocks for good.
	write("2027-03-01T04:00:00.25Z")
	locked(true)
	if _, err := s.AckRestore(ctx, "2027-03-01T04:00:00Z", "sub-kasse"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("ack without the fraction: %v", err)
	}
	st, err = s.AckRestore(ctx, "2027-03-01T04:00:00.25Z", "sub-kasse")
	if err != nil || st.Locked || *st.RestoredAt != "2027-03-01T04:00:00.25Z" || *st.AcknowledgedAt != "2027-03-01T04:00:00.25Z" {
		t.Fatalf("ack with fraction %+v %v", st, err)
	}
	locked(false)
	// An older marker than the confirmed one does not lock.
	write("2027-01-01T00:00:00Z")
	locked(false)
	// Garbage, a missing file or a huge one lock; they cannot be confirmed.
	for _, content := range []string{"gestern", "2027-13-01T00:00:00Z", strings.Repeat("2", 200)} {
		write(content)
		locked(true)
		if _, err := s.AckRestore(ctx, "2027-03-01T03:00:00Z", "sub-kasse"); !errors.Is(err, ErrInvalid) {
			t.Fatalf("ack of %q: %v", content, err)
		}
	}
	if err := os.Remove(mark); err != nil {
		t.Fatal(err)
	}
	locked(true)
	var acks int
	if err := s.db.QueryRow(`SELECT count(*) FROM audit WHERE action = 'RESTORE_ACK' AND sub = 'sub-kasse'`).Scan(&acks); err != nil || acks != 3 {
		t.Fatalf("RESTORE_ACK %d %v", acks, err)
	}
}

// TestPurgeCollections: a collection goes with its items once
// retain_until has passed, not before.
func TestPurgeCollections(t *testing.T) {
	ctx := context.Background()
	s, now := collectStore(t)
	debitMandate(t, s, "2026-01-15", member("A"))
	seedCharge(t, s, member("A"), "2027", "2027-01-31", 12000, day("2027-01-02"))
	c := confirmCreate(t, s, "2027-03-03")
	if p, err := s.PurgeCollections(ctx); err != nil || p != (PurgedCollections{}) {
		t.Fatalf("purge before %+v %v", p, err)
	}
	// The trigger reads the clock of the database: move retain_until
	// back for the test, around the trigger.
	for _, q := range []string{
		`DROP TRIGGER collections_immutable`, `DROP TRIGGER collection_items_immutable`,
		`UPDATE collections SET retain_until = '2020-12-31'`, `UPDATE collection_items SET retain_until = '2020-12-31'`,
	} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	*now = time.Date(2036, 1, 1, 0, 0, 0, 0, time.UTC)
	if p, err := s.PurgeCollections(ctx); err != nil || p != (PurgedCollections{Collections: 1, Items: 1}) {
		t.Fatalf("purge %+v %v", p, err)
	}
	if _, err := s.Collection(ctx, c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("still there: %v", err)
	}
	if n := rowCounts(t, s)["collection_item_charges"]; n != 0 {
		t.Fatalf("item charges %d", n)
	}
}

// TestCollectionSubjects: the export of a member lists the shares of
// their charges, that of an account its collections; erasing the
// account clears created_by_sub and state_by_sub.
func TestCollectionSubjects(t *testing.T) {
	ctx := context.Background()
	s, _ := collectStore(t)
	m := debitMandate(t, s, "2026-01-15", member("A"), member("B"))
	seedCharge(t, s, member("A"), "2027", "2027-01-31", 12000, day("2027-01-02"))
	seedCharge(t, s, member("B"), "2027", "2027-01-31", 6000, day("2027-01-02"))
	c := confirmCreate(t, s, "2027-03-03")
	if _, err := s.SetCollectionState(ctx, c.ID, CollectionSubmitted, false, "sub-other"); err != nil {
		t.Fatal(err)
	}
	ex, err := s.ExportMember(ctx, member("B"))
	if err != nil {
		t.Fatal(err)
	}
	want := []CollectionItemExport{{ChargeID: s.mustCurrent(t, member("B"), "2027"), CollectionDate: "2027-03-03", State: CollectionSubmitted,
		MandateReference: m.Reference, IBAN: "••••3000", AmountCents: 6000}}
	if fmt.Sprint(ex.CollectionItems) != fmt.Sprint(want) {
		t.Fatalf("member export %+v", ex.CollectionItems)
	}
	if ex, err := s.ExportMember(ctx, member("Z")); err != nil || ex.CollectionItems == nil || len(ex.CollectionItems) != 0 {
		t.Fatalf("unknown member %+v %v", ex.CollectionItems, err)
	}
	for sub, want := range map[string]CollectionAccountExport{
		"sub-kasse": {ID: c.ID, CollectionDate: "2027-03-03", State: CollectionSubmitted, Created: true},
		"sub-other": {ID: c.ID, CollectionDate: "2027-03-03", State: CollectionSubmitted, LastStateChange: true},
	} {
		ex, err := s.ExportAccount(ctx, sub)
		if err != nil || fmt.Sprint(ex.CollectionsWritten) != fmt.Sprint([]CollectionAccountExport{want}) {
			t.Fatalf("%s: %+v %v", sub, ex.CollectionsWritten, err)
		}
	}
	for _, sub := range []string{"sub-kasse", "sub-other"} {
		if _, _, err := s.EraseAccount(ctx, sub); err != nil {
			t.Fatal(err)
		}
	}
	var by int
	if err := s.db.QueryRow(`SELECT count(*) FROM collections WHERE created_by_sub IS NOT NULL OR state_by_sub IS NOT NULL`).Scan(&by); err != nil || by != 0 {
		t.Fatalf("subs left %d %v", by, err)
	}
	// Erasing the member keeps the items (receipts) and says so.
	e, err := s.EraseMember(ctx, member("B"))
	if err != nil || !slices.Contains(e.Retained(), "collection_items") {
		t.Fatalf("erase %+v %v", e, err)
	}
	if e, err := s.EraseMember(ctx, member("Z")); err != nil || slices.Contains(e.Retained(), "collection_items") {
		t.Fatalf("erase of a stranger %+v %v", e, err)
	}
}

// TestCollectionHolderSubjects: a parent who holds the account of the
// mandate their child pays through finds the debits of their account in
// their export, with the copy of their name; after their erasure the
// items stay (retained) and the export lists them as held, still with the
// name (mandate_holds as_holder); once the mandate is gone they are no
// longer linked to the parent.
func TestCollectionHolderSubjects(t *testing.T) {
	ctx := context.Background()
	s, _ := collectStore(t)
	parent, child := member("P"), member("K")
	nm := newMandate(ibanDE, child)
	nm.SignedOn, nm.AllowDuplicate, nm.HolderMember = "2026-01-15", true, &parent
	m := mustCreate(t, s, nm)
	seedCharge(t, s, child, "2027", "2027-01-31", 12000, day("2027-01-02"))
	confirmCreate(t, s, "2027-03-03")

	holderItems := func(who string) []CollectionHolderItemExport {
		t.Helper()
		ex, err := s.ExportMember(ctx, who)
		if err != nil {
			t.Fatal(err)
		}
		if ex.CollectionItemsAsHolder == nil {
			t.Fatalf("%s: nil", who)
		}
		return ex.CollectionItemsAsHolder
	}
	got := holderItems(parent)
	want := CollectionHolderItemExport{CollectionDate: "2027-03-03", State: CollectionCreated, MandateReference: m.Reference,
		IBAN: "••••3000", AmountCents: 12000, HolderName: nm.HolderName}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("parent %+v", got)
	}
	if ex, err := s.ExportMember(ctx, parent); err != nil || len(ex.CollectionItems) != 0 {
		t.Fatalf("parent has no charges in the collection: %+v %v", ex.CollectionItems, err)
	}
	if got := holderItems(child); len(got) != 0 {
		t.Fatalf("child holds nothing: %+v", got)
	}

	e, err := s.EraseMember(ctx, parent)
	if err != nil || !slices.Contains(e.Retained(), "collection_items") {
		t.Fatalf("erase %+v %v", e, err)
	}
	want.Held = true
	if got = holderItems(parent); len(got) != 1 || got[0] != want {
		t.Fatalf("held %+v", got)
	}

	if _, err := s.db.Exec(`DELETE FROM mandates WHERE id = ?`, m.ID); err != nil {
		t.Fatal(err)
	}
	if got := holderItems(parent); len(got) != 0 {
		t.Fatalf("mandate gone %+v", got)
	}
	if e, err := s.EraseMember(ctx, parent); err != nil || slices.Contains(e.Retained(), "collection_items") {
		t.Fatalf("second erase %+v %v", e, err)
	}
}

// TestCollectionRevokedPayerSubjects: a member who only paid through a
// revoked mandate is held (mandate_holds) but not as account holder: after
// their erasure their export lists no debits of the account for others,
// and collection_items is not retained for them.
func TestCollectionRevokedPayerSubjects(t *testing.T) {
	ctx := context.Background()
	s, _ := collectStore(t)
	x, y := member("X"), member("Y")
	m := mustCreate(t, s, newMandate(ibanDE, x, y))
	seedCharge(t, s, y, "2027", "2027-01-31", 12000, day("2027-01-02"))
	confirmCreate(t, s, "2027-03-03")
	if _, err := s.RevokeMandate(ctx, m.ID, "2027-03-01", "sub-kasse"); err != nil {
		t.Fatal(err)
	}

	e, err := s.EraseMember(ctx, x)
	if err != nil || !e.MandatesKept || slices.Contains(e.Retained(), "collection_items") {
		t.Fatalf("erase payer %+v %v", e, err)
	}
	ex, err := s.ExportMember(ctx, x)
	if err != nil || ex.CollectionItemsAsHolder == nil || len(ex.CollectionItemsAsHolder) != 0 || len(ex.CollectionItems) != 0 {
		t.Fatalf("payer export %+v %v", ex, err)
	}
	if len(ex.Mandates) != 1 || !ex.Mandates[0].Held || ex.Mandates[0].AccountHolder != nil {
		t.Fatalf("payer mandates %+v", ex.Mandates)
	}
	if e, err := s.EraseMember(ctx, y); err != nil || !slices.Contains(e.Retained(), "collection_items") {
		t.Fatalf("erase of the member collected %+v %v", e, err)
	}
}

// TestMigration0006 runs 0006 on a database of B2b with a mandate, a
// creditor and a charge: they stay, a second start changes nothing. Of
// the holds from before, the one on the active mandate becomes one as
// account holder, the one on the revoked mandate (holder or payer, not
// to be told) does not.
func TestMigration0006(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "beitraege.db")
	now := day("2027-03-01")
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	b2b := fstest.MapFS{}
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if name >= "migrations/0005" {
			break
		}
		body, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		b2b[name] = &fstest.MapFile{Data: body}
	}
	if len(b2b) != 4 {
		t.Fatalf("migrations of B2b: %d", len(b2b))
	}
	if err := migrate(ctx, db, b2b); err != nil {
		t.Fatal(err)
	}
	keys := testKeys(t, 1)
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO settings (id, proration, lead_days, prenotice_days, mandate_prefix, key_check, mandate_seq, creditor_name, creditor_address,
				creditor_id, creditor_iban_enc, creditor_iban_head, creditor_iban_last4, creditor_changed_at)
			VALUES (1, 'MONTHS', 2, 14, 'TSV', ?, 1, 'TSV', 'Am Platz 1', ?, ?, 'DE02', '2051', '2027-01-01T00:00:00.000Z')`,
			[]any{keys.Check(), creditorID, keys.SealCreditor(clubIBAN)}},
		{`INSERT INTO mandates (id, reference, holder_name, iban_enc, iban_hmac, iban_head, iban_last4, signed_on, status, created_at, updated_at)
			VALUES ('m1', 'TSV-1', 'Hilde', ?, ?, 'DE89', '3000', '2026-01-15', 'ACTIVE', '2026-01-15T00:00:00.000Z', '2026-01-15T00:00:00.000Z')`,
			[]any{keys.Seal("m1", ibanDE), keys.IBANHMAC(ibanDE)}},
		{`INSERT INTO payers (member, method, mandate_id) VALUES (?, 'DEBIT', 'm1')`, []any{member("A")}},
		{`INSERT INTO mandates (id, reference, holder_name, iban_enc, iban_hmac, iban_head, iban_last4, signed_on, status, ended_on, retain_until,
				created_at, updated_at)
			VALUES ('m2', 'TSV-2', 'Hans', ?, ?, 'DE89', '3000', '2026-01-15', 'REVOKED', '2026-06-01', '2027-08-01',
				'2026-01-15T00:00:00.000Z', '2026-06-01T00:00:00.000Z')`,
			[]any{keys.Seal("m2", ibanDE), keys.IBANHMAC(ibanDE)}},
		{`INSERT INTO mandate_holds (member, mandate_id) VALUES (?1, 'm1'), (?1, 'm2')`, []any{member("H")}},
		{`INSERT INTO charges (id, member, fee_type_id, department_id, period, revision, due_on, base_cents, amount_cents, created_at, retain_until)
			VALUES ('c1', ?, 'fee-a', 'dep-1', '2027', 1, '2027-01-31', 12000, 12000, '2027-01-02T00:00:00.000Z', '2035-12-31')`, []any{member("A")}},
	} {
		if _, err := db.Exec(q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	s := keyStore(t, path, 1, &now)
	first := schema(t, s)
	if !strings.Contains(first, "0006_collections.sql") {
		t.Fatalf("0006 not run:\n%s", first)
	}
	ms, err := s.Mandates(ctx)
	if err != nil || len(ms) != 2 || s.KeyState() != KeyOK {
		t.Fatalf("mandates %+v %v", ms, err)
	}
	var holds string
	if err := s.db.QueryRow(`SELECT group_concat(mandate_id || ':' || as_holder, ' ') FROM (SELECT * FROM mandate_holds ORDER BY mandate_id)`).
		Scan(&holds); err != nil || holds != "m1:1 m2:0" {
		t.Fatalf("holds %q %v", holds, err)
	}
	if st, err := s.Restore(ctx); err != nil || st.Locked || st.AcknowledgedAt != nil {
		t.Fatalf("restore %+v %v", st, err)
	}
	if pv, err := s.PreviewCollection(ctx, ""); err != nil || pv.NbOfTxs != 1 {
		t.Fatalf("preview %+v %v", pv, err)
	}
	s.Close()
	s = keyStore(t, path, 1, &now)
	if second := schema(t, s); second != first {
		t.Fatalf("second start changed the schema:\n%s\n---\n%s", first, second)
	}
}
