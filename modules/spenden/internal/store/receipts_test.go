package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/vereinos/vereinos/modules/spenden/internal/exemption"
)

// receiptStore is a store on day with the data key 1, complete club data,
// a confirmed backup and a Freistellung of 2025.
func receiptStore(t *testing.T, day string) *clockStore {
	t.Helper()
	c := openClock(t, day, key(t, 1))
	setUpReceipts(t, c)
	return c
}

func setUpReceipts(t *testing.T, c *clockStore) {
	t.Helper()
	ctx := context.Background()
	name, office, tax := "SV Grün-Weiß", "Chemnitz-Süd", "214/123/45678"
	if _, err := c.PutSettings(ctx, SettingsInput{ClubName: &name, ClubAddress: &ClubAddress{Street: "Sportweg 1", Postcode: "09111", City: "Chemnitz"},
		TaxOffice: &office, TaxNumber: &tax, FeeClause: yes()}, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ConfirmBackup(ctx, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	year := c.Today().Year() - 1
	if _, err := c.CreateExemption(ctx, ExemptionInput{Kind: exemption.Freistellung, Office: office,
		IssuedOn: fmt.Sprintf("%d-03-15", year), PeriodTo: &year, Purposes: []string{"des Sports"}}, "sub-setup"); err != nil {
		t.Fatal(err)
	}
}

// give enters a money donation of member received on the day of the
// store and returns its ID.
func (c *clockStore) give(member string, cents int64) string {
	c.t.Helper()
	added, err := c.AddDonations(context.Background(), []NewDonation{memberDonation(member, c.Today().Format(time.DateOnly), cents)}, "sub-k")
	if err != nil {
		c.t.Fatal(err)
	}
	return added[0].ID
}

var testRecipient = Recipient{Name: "Hilde Spenderin", Address: Address{Street: "Lindenallee 7", Postcode: "09112", City: "Chemnitz"}}

// render is a page that names number and recipient.
func render(n Numbered) ([]byte, error) {
	return fmt.Appendf(nil, "<p>%s %s %s %d</p>", n.Number, n.Recipient.Name, n.Recipient.Address.Street, n.Draft.TotalCents), nil
}

func (c *clockStore) issue(donationID string) (Receipt, error) {
	r, _, err := c.IssueReceipt(context.Background(), IssueInput{Kind: SingleMoney, DonationIDs: []string{donationID},
		Recipient: testRecipient, Source: AddressManual}, render, "sub-k")
	return r, err
}

func (c *clockStore) mustIssue(donationID string) Receipt {
	c.t.Helper()
	r, err := c.issue(donationID)
	if err != nil {
		c.t.Fatal(err)
	}
	return r
}

// TestMigrationFromS1c: a database of S1c with data gets the tables of
// S2a and keeps its rows (AK 1).
func TestMigrationFromS1c(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "spenden.db")
	old := fstest.MapFS{}
	for _, name := range []string{"0001_init.sql", "0002_donors_donations.sql", "0003_imports.sql"} {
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
	for _, q := range []string{
		`INSERT INTO settings (id, club_name) VALUES (1, 'TSV')`,
		`INSERT INTO donors (id, member, created_at, retain_until) VALUES ('` + donorMember + `', '` + pseudo("m1") + `', '2026-01-01T10:00:00.000000Z', '2027-01-01')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	s := open(t, path, Options{Key: key(t, 1)})
	var version, strict, donors int
	var club string
	if err := s.db.QueryRow(`SELECT max(version) FROM schema_migrations`).Scan(&version); err != nil || version != schemaVersion {
		t.Fatalf("version %d %v", version, err)
	}
	if err := s.db.QueryRow(`SELECT count(*) FROM pragma_table_list WHERE name IN ('receipts', 'receipt_items', 'number_floors') AND strict = 1`).Scan(&strict); err != nil || strict != 3 {
		t.Fatalf("strict %d %v", strict, err)
	}
	if err := s.db.QueryRow(`SELECT club_name FROM settings`).Scan(&club); err != nil || club != "TSV" {
		t.Fatalf("settings %q %v", club, err)
	}
	if err := s.db.QueryRow(`SELECT count(*) FROM donors`).Scan(&donors); err != nil || donors != 1 {
		t.Fatalf("donors %d %v", donors, err)
	}
	st, err := s.Settings(ctx)
	if err != nil || st.FeeClause != nil || st.BackupConfirmedAt != nil {
		t.Fatalf("settings %+v %v", st, err)
	}
}

// TestReceiptTriggers: the database refuses every change of a receipt
// but those of a revocation, an erasure and a longer period (AK 1).
func TestReceiptTriggers(t *testing.T) {
	c := receiptStore(t, "2026-03-10")
	first := c.mustIssue(c.give(pseudo("m1"), 5000))
	second := c.mustIssue(c.give(pseudo("m2"), 7000))
	donation := c.give(pseudo("m3"), 100)
	for _, tc := range []struct {
		name string
		q    string
		ok   bool
	}{
		{"html_enc", `UPDATE receipts SET html_enc = zeroblob(64) WHERE id = '` + first.ID + `'`, false},
		{"recipient_enc", `UPDATE receipts SET recipient_enc = zeroblob(64) WHERE id = '` + first.ID + `'`, false},
		{"number", `UPDATE receipts SET number = '2026-0009', seq = 9 WHERE id = '` + first.ID + `'`, false},
		{"seq", `UPDATE receipts SET seq = 7 WHERE id = '` + first.ID + `'`, false},
		{"html_sha256", `UPDATE receipts SET html_sha256 = '` + strings.Repeat("0", 64) + `' WHERE id = '` + first.ID + `'`, false},
		{"prev_sha256", `UPDATE receipts SET prev_sha256 = '` + strings.Repeat("0", 64) + `' WHERE id = '` + first.ID + `'`, false},
		{"total_cents", `UPDATE receipts SET total_cents = 1 WHERE id = '` + first.ID + `'`, false},
		{"shorter period", `UPDATE receipts SET retain_until = '2030-12-31' WHERE id = '` + first.ID + `'`, false},
		{"revoked without reason", `UPDATE receipts SET state = 'REVOKED' WHERE id = '` + first.ID + `'`, false},
		{"reason without revocation", `UPDATE receipts SET revoked_reason = 'x' WHERE id = '` + first.ID + `'`, false},
		{"other sub", `UPDATE receipts SET issued_by_sub = 'sub-x' WHERE id = '` + first.ID + `'`, false},
		{"delete before retain_until", `DELETE FROM receipts WHERE id = '` + second.ID + `'`, false},
		{"delete item before retain_until", `DELETE FROM receipt_items WHERE receipt_id = '` + second.ID + `'`, false},
		{"second active item", `INSERT INTO receipt_items (receipt_id, donation_id, active) SELECT '` + second.ID + `', donation_id, 1
			FROM receipt_items WHERE receipt_id = '` + first.ID + `'`, false},
		{"item of another donation", `UPDATE receipt_items SET donation_id = '` + donation + `' WHERE receipt_id = '` + first.ID + `'`, false},
		{"clear sub", `UPDATE receipts SET issued_by_sub = NULL WHERE id = '` + first.ID + `'`, true},
		{"longer period", `UPDATE receipts SET retain_until = '2040-12-31' WHERE id = '` + first.ID + `'`, true},
		{"revoke", `UPDATE receipts SET state = 'REVOKED', revoked_reason = 'Betrag falsch' WHERE id = '` + first.ID + `'`, true},
		{"deactivate", `UPDATE receipt_items SET active = 0 WHERE receipt_id = '` + first.ID + `'`, true},
		{"reactivate", `UPDATE receipt_items SET active = 1 WHERE receipt_id = '` + first.ID + `'`, false},
		{"issue again", `UPDATE receipts SET state = 'ISSUED', revoked_reason = NULL WHERE id = '` + first.ID + `'`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := c.db.Exec(tc.q)
			if (err == nil) != tc.ok {
				t.Fatalf("err %v, want ok %v", err, tc.ok)
			}
		})
	}
}

// TestIssueReceipt: one receipt seals page and recipient, chains to the
// start of its year, names its donation, extends the periods and writes
// RECEIPT_ISSUED (AK 2).
func TestIssueReceipt(t *testing.T) {
	c := receiptStore(t, "2026-03-10")
	ctx := context.Background()
	id := c.give(pseudo("m1"), 132200)
	r, page, err := c.IssueReceipt(ctx, IssueInput{Kind: SingleMoney, DonationIDs: []string{id}, Recipient: testRecipient,
		Source: AddressManual}, render, "sub-k")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(page)
	if r.Number != "2026-0001" || r.SHA256 != hex.EncodeToString(sum[:]) || r.SHA256Prefix != r.SHA256[:12] || r.TotalCents != 132200 ||
		r.IssuedOn != "2026-03-10" || r.RetainUntil != "2036-12-31" || r.State != ReceiptIssued {
		t.Fatalf("receipt %+v", r)
	}
	var prev string
	var htmlEnc, recipientEnc []byte
	if err := c.db.QueryRow(`SELECT prev_sha256, html_enc, recipient_enc FROM receipts`).Scan(&prev, &htmlEnc, &recipientEnc); err != nil {
		t.Fatal(err)
	}
	if prev != ChainStart(2026) || ChainStart(2026) != hex.EncodeToString(func() []byte { s := sha256.Sum256([]byte("vereinos spenden receipt chain v1 2026")); return s[:] }()) {
		t.Fatalf("prev %s", prev)
	}
	for _, secret := range []string{"Hilde", "Lindenallee"} {
		if strings.Contains(string(htmlEnc), secret) || strings.Contains(string(recipientEnc), secret) {
			t.Errorf("sealed copy holds %q", secret)
		}
	}
	got, copyPage, rec, err := c.OpenReceipt(ctx, r.ID)
	if err != nil || string(copyPage) != string(page) || rec != testRecipient || got.Number != r.Number {
		t.Fatalf("open %+v %q %+v %v", got, copyPage, rec, err)
	}
	if n := c.count(`SELECT count(*) FROM audit WHERE action = 'RECEIPT_ISSUED' AND object_id = ? AND detail = 'SINGLE_MONEY' AND sub = 'sub-k'`, r.ID); n != 1 {
		t.Fatalf("audit %d", n)
	}
	if n := c.count(`SELECT count(*) FROM receipt_items WHERE receipt_id = ? AND donation_id = ? AND active = 1`, r.ID, id); n != 1 {
		t.Fatalf("items %d", n)
	}
	if n := c.count(`SELECT count(*) FROM donations WHERE id = ? AND retain_until = '2036-12-31'`, id); n != 1 {
		t.Fatal("donation period not extended")
	}
	if n := c.count(`SELECT count(*) FROM donors WHERE member = ? AND retain_until = '2036-12-31'`, pseudo("m1")); n != 1 {
		t.Fatal("donor period not extended")
	}
	// The donation in a valid receipt: no second receipt, no cancellation.
	if _, err := c.issue(id); !errors.Is(err, ErrDonationReceipted) {
		t.Fatalf("second receipt: %v", err)
	}
	if _, err := c.CancelDonation(ctx, id, "ENTRY_ERROR", "sub-k"); !errors.Is(err, ErrDonationReceipted) {
		t.Fatalf("cancel: %v", err)
	}
	if err := c.DeleteExemption(ctx, r.ExemptionID, "sub-k"); !errors.Is(err, ErrInUse) {
		t.Fatalf("delete exemption: %v", err)
	}
	list, err := c.Receipts(ctx, ReceiptFilter{Year: 2026, DonorID: r.DonorID})
	if err != nil || len(list) != 1 || list[0].ID != r.ID || list[0].SHA256Prefix != r.SHA256Prefix {
		t.Fatalf("list %+v %v", list, err)
	}
	if list, err := c.Receipts(ctx, ReceiptFilter{Year: 2025}); err != nil || len(list) != 0 {
		t.Fatalf("list 2025 %+v %v", list, err)
	}
}

// TestIssueRenderFails: a page that fails or is too large saves nothing.
func TestIssueRenderFails(t *testing.T) {
	c := receiptStore(t, "2026-03-10")
	id := c.give(pseudo("m1"), 5000)
	for _, fn := range []func(Numbered) ([]byte, error){
		func(Numbered) ([]byte, error) { return nil, errors.New("boom") },
		func(Numbered) ([]byte, error) { return make([]byte, MaxPageBytes+1), nil },
	} {
		if _, _, err := c.IssueReceipt(context.Background(), IssueInput{Kind: SingleMoney, DonationIDs: []string{id}, Recipient: testRecipient,
			Source: AddressManual}, fn, "sub-k"); err == nil {
			t.Fatal("no error")
		}
	}
	if n := c.count(`SELECT count(*) FROM receipts`) + c.count(`SELECT count(*) FROM receipt_items`) +
		c.count(`SELECT count(*) FROM audit WHERE action = 'RECEIPT_ISSUED'`); n != 0 {
		t.Fatalf("%d rows saved", n)
	}
	if r := c.mustIssue(id); r.Number != "2026-0001" {
		t.Fatalf("number %s", r.Number)
	}
}

// TestIssueInvalid: kinds, sources and recipients the store refuses.
func TestIssueInvalid(t *testing.T) {
	c := receiptStore(t, "2026-03-10")
	id := c.give(pseudo("m1"), 5000)
	other := c.give(pseudo("m2"), 5000)
	for _, in := range []IssueInput{
		{Kind: SingleInKind, DonationIDs: []string{id}, Recipient: testRecipient, Source: AddressManual},
		{Kind: SingleMoney, DonationIDs: []string{id, other}, Recipient: testRecipient, Source: AddressManual},
		{Kind: SingleMoney, Recipient: testRecipient, Source: AddressManual},
		{Kind: SingleMoney, DonationIDs: []string{id}, Recipient: testRecipient, Source: "PAPER"},
		{Kind: SingleMoney, DonationIDs: []string{id}, Recipient: Recipient{Name: " ", Address: testRecipient.Address}, Source: AddressManual},
		{Kind: SingleMoney, DonationIDs: []string{id}, Recipient: Recipient{Name: "X", Address: Address{Street: "S", City: "C"}}, Source: AddressManual},
		{Kind: Collective, DonationIDs: []string{id, other}, Recipient: testRecipient, Source: AddressManual},
		{Kind: Collective, DonationIDs: []string{id, id}, Recipient: testRecipient, Source: AddressManual},
	} {
		if _, _, err := c.IssueReceipt(context.Background(), in, render, "sub-k"); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: %v", in, err)
		}
	}
}

// TestNumbering: numbers follow without gaps, a new year starts at 0001
// with its own start of the chain, 20 receipts at once get 20 numbers
// and one chain (AK 3).
func TestNumbering(t *testing.T) {
	c := receiptStore(t, "2026-12-31")
	ctx := context.Background()
	for i, want := range []string{"2026-0001", "2026-0002", "2026-0003"} {
		if r := c.mustIssue(c.give(pseudo(fmt.Sprintf("a%d", i)), 1000)); r.Number != want {
			t.Fatalf("number %s, want %s", r.Number, want)
		}
	}
	c.setDay("2027-01-01")
	var ids []string
	for i := range 20 {
		ids = append(ids, c.give(pseudo(fmt.Sprintf("b%d", i)), int64(100+i)))
	}
	var wg sync.WaitGroup
	numbers := make(chan string, len(ids))
	for _, id := range ids {
		wg.Go(func() {
			r, err := c.issue(id)
			if err != nil {
				t.Error(err)
				return
			}
			numbers <- r.Number
		})
	}
	wg.Wait()
	close(numbers)
	seen := map[string]bool{}
	for n := range numbers {
		seen[n] = true
	}
	for i := 1; i <= 20; i++ {
		if !seen[ReceiptNumber(2027, i)] {
			t.Errorf("number %s missing", ReceiptNumber(2027, i))
		}
	}
	var prev string
	if err := c.db.QueryRow(`SELECT prev_sha256 FROM receipts WHERE number = '2027-0001'`).Scan(&prev); err != nil || prev != ChainStart(2027) {
		t.Fatalf("start of 2027 %s %v", prev, err)
	}
	for _, year := range []int{2026, 2027} {
		if res, err := c.VerifyChain(ctx, year); err != nil || res.State != ChainComplete || !res.CopiesChecked {
			t.Fatalf("chain %d %+v %v", year, res, err)
		}
	}
	next, err := c.NextNumbers(ctx)
	if err != nil || next[2026] != 4 || next[2027] != 21 || len(next) != 2 {
		t.Fatalf("next %v %v", next, err)
	}
	// A deleted last receipt of 2026 breaks 2026, not 2027.
	c.dropRetention()
	c.deleteReceipt("2026-0003")
	if res, err := c.VerifyChain(ctx, 2026); err != nil || res.State != ChainBroken || res.BrokenAt != "2026-0003" {
		t.Fatalf("chain 2026 %+v %v", res, err)
	}
	if res, err := c.VerifyChain(ctx, 2027); err != nil || res.State != ChainComplete {
		t.Fatalf("chain 2027 %+v %v", res, err)
	}
}

// dropRetention removes the triggers against an early DELETE, as an
// attacker with the file could.
func (c *clockStore) dropRetention() {
	c.t.Helper()
	for _, q := range []string{`DROP TRIGGER receipts_retained`, `DROP TRIGGER receipt_items_retained`, `DROP TRIGGER receipts_immutable`} {
		if _, err := c.db.Exec(q); err != nil {
			c.t.Fatal(err)
		}
	}
}

func (c *clockStore) deleteReceipt(number string) {
	c.t.Helper()
	for _, q := range []string{`DELETE FROM receipt_items WHERE receipt_id = (SELECT id FROM receipts WHERE number = ?)`,
		`DELETE FROM receipts WHERE number = ?`} {
		if _, err := c.db.Exec(q, number); err != nil {
			c.t.Fatal(err)
		}
	}
}

// TestVerifyChain: a complete chain, and the breaks it finds (AK 4).
func TestVerifyChain(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name     string
		tamper   func(c *clockStore)
		state    string
		brokenAt string
	}{
		{"complete", func(*clockStore) {}, ChainComplete, ""},
		{"last deleted", func(c *clockStore) { c.deleteReceipt("2026-0003") }, ChainBroken, "2026-0003"},
		{"middle deleted", func(c *clockStore) { c.deleteReceipt("2026-0002") }, ChainBroken, "2026-0002"},
		{"first deleted", func(c *clockStore) { c.deleteReceipt("2026-0001") }, ChainBroken, "2026-0001"},
		{"html_enc changed", func(c *clockStore) {
			if _, err := c.db.Exec(`UPDATE receipts SET html_enc = (SELECT html_enc FROM receipts WHERE number = '2026-0001') WHERE number = '2026-0002'`); err != nil {
				t.Fatal(err)
			}
		}, ChainBroken, "2026-0002"},
		{"prev_sha256 changed", func(c *clockStore) {
			if _, err := c.db.Exec(`UPDATE receipts SET prev_sha256 = ? WHERE number = '2026-0003'`, strings.Repeat("a", 64)); err != nil {
				t.Fatal(err)
			}
		}, ChainBroken, "2026-0003"},
		{"page and hash replaced together", func(c *clockStore) {
			if _, err := c.db.Exec(`UPDATE receipts SET html_sha256 = ? WHERE number = '2026-0002'`, strings.Repeat("b", 64)); err != nil {
				t.Fatal(err)
			}
		}, ChainBroken, "2026-0002"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := receiptStore(t, "2026-03-10")
			for i := range 3 {
				c.mustIssue(c.give(pseudo(fmt.Sprintf("m%d", i)), 1000))
			}
			c.dropRetention()
			tc.tamper(c)
			res, err := c.VerifyChain(ctx, 2026)
			if err != nil || res.State != tc.state || res.BrokenAt != tc.brokenAt {
				t.Fatalf("%+v %v, want %s at %q", res, err, tc.state, tc.brokenAt)
			}
		})
	}
}

// TestVerifyChainWithoutKey: without the data key the chain is still
// checked, the copies are not.
func TestVerifyChainWithoutKey(t *testing.T) {
	c := receiptStore(t, "2026-03-10")
	c.mustIssue(c.give(pseudo("m1"), 1000))
	c.Close()
	s := open(t, c.path, Options{Now: func() time.Time { return c.now }})
	res, err := s.VerifyChain(context.Background(), 2026)
	if err != nil || res.State != ChainComplete || res.CopiesChecked {
		t.Fatalf("%+v %v", res, err)
	}
	if _, _, _, err := s.OpenReceipt(context.Background(), "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("open unknown: %v", err)
	}
	list, _ := s.Receipts(context.Background(), ReceiptFilter{})
	if _, _, _, err := s.OpenReceipt(context.Background(), list[0].ID); !errors.Is(err, ErrKeyUnavailable) {
		t.Fatalf("open without key: %v", err)
	}
}

// writeMarker writes the restore marker of the supervisor.
func writeMarker(t *testing.T, path, at string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(at+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestRestore: a restore locks receipts until the numbers are confirmed;
// the next number is then the one set, the gap is explained (AK 6, AK 4).
func TestRestore(t *testing.T) {
	ctx := context.Background()
	marker := filepath.Join(t.TempDir(), "restored_at")
	writeMarker(t, marker, "") // no restore yet
	c := &clockStore{t: t, path: filepath.Join(t.TempDir(), "spenden.db")}
	c.setDay("2026-03-10")
	c.Store = open(t, c.path, Options{Key: key(t, 1), Now: func() time.Time { return c.now }, RestoredAtFile: marker})
	setUpReceipts(t, c)
	for i := range 3 {
		c.mustIssue(c.give(pseudo(fmt.Sprintf("m%d", i)), 1000))
	}
	writeMarker(t, marker, "2026-03-01T02:00:00Z")
	id := c.give(pseudo("late"), 2000) // entering goes on
	if _, err := c.issue(id); !errors.Is(err, ErrRestoreUnconfirmed) {
		t.Fatalf("issue while locked: %v", err)
	}
	for _, tc := range []struct {
		name string
		at   string
		next map[int]int
	}{
		{"other time", "2026-03-01T03:00:00Z", map[int]int{2026: 10}},
		{"no time", "gestern", map[int]int{2026: 10}},
		{"year missing", "2026-03-01T02:00:00Z", map[int]int{}},
		{"extra year", "2026-03-01T02:00:00Z", map[int]int{2025: 1, 2026: 10}},
		{"below MAX+1", "2026-03-01T02:00:00Z", map[int]int{2026: 3}},
		{"too large", "2026-03-01T02:00:00Z", map[int]int{2026: MaxSeq + 1}},
	} {
		if err := c.AckRestore(ctx, tc.at, tc.next, "sub-k"); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	if locked, err := c.RestoreLocked(ctx); err != nil || !locked {
		t.Fatalf("locked %v %v", locked, err)
	}
	if err := c.AckRestore(ctx, "2026-03-01T03:00:00+01:00", map[int]int{2026: 7}, "sub-k"); err != nil {
		t.Fatal(err)
	}
	if locked, err := c.RestoreLocked(ctx); err != nil || locked {
		t.Fatalf("locked after ack %v %v", locked, err)
	}
	// The same restore a second time: no floors without a restore.
	if err := c.AckRestore(ctx, "2026-03-01T02:00:00Z", map[int]int{2026: 20}, "sub-k"); !errors.Is(err, ErrRestoreNotPending) {
		t.Fatalf("second ack: %v", err)
	}
	if r := c.mustIssue(id); r.Number != "2026-0007" {
		t.Fatalf("number %s", r.Number)
	}
	if n := c.count(`SELECT count(*) FROM number_floors WHERE year = 2026 AND floor = 7 AND prev_next = 4 AND set_by_sub = 'sub-k'`); n != 1 {
		t.Fatalf("floors %d", n)
	}
	if n := c.count(`SELECT count(*) FROM audit WHERE action = 'RESTORE_ACK' AND object_id = 'settings'`); n != 1 {
		t.Fatalf("audit %d", n)
	}
	res, err := c.VerifyChain(ctx, 2026)
	if err != nil || res.State != ChainComplete || len(res.Gaps) != 1 || res.Gaps[0] != (Gap{From: "2026-0004", To: "2026-0006", RestoredAt: "2026-03-01T02:00:00Z"}) {
		t.Fatalf("chain %+v %v", res, err)
	}
	// A later gap the floors do not explain is a break.
	c.dropRetention()
	c.mustIssue(c.give(pseudo("x1"), 1000))
	c.mustIssue(c.give(pseudo("x2"), 1000))
	c.deleteReceipt("2026-0008")
	if res, err := c.VerifyChain(ctx, 2026); err != nil || res.State != ChainBroken || res.BrokenAt != "2026-0008" {
		t.Fatalf("chain %+v %v", res, err)
	}
	if !strings.Contains(*c.RestoredAt(), "2026-03-01T02:00:00") {
		t.Fatalf("restored at %v", c.RestoredAt())
	}
}

// TestPrepareLocks: the checks before a number, in their order.
func TestPrepareLocks(t *testing.T) {
	ctx := context.Background()
	c := openClock(t, "2026-03-10", key(t, 1))
	id := c.give(pseudo("m1"), 1000)
	check := func(want error) {
		t.Helper()
		if _, err := c.PrepareReceipt(ctx, SingleMoney, "", []string{id}); !errors.Is(err, want) {
			t.Fatalf("%v, want %v", err, want)
		}
	}
	check(ErrBackupUnconfirmed)
	if _, err := c.ConfirmBackup(ctx, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	check(ErrSettingsIncomplete)
	name, office, tax := "TSV", "Chemnitz-Süd", "1/2/3"
	if _, err := c.PutSettings(ctx, SettingsInput{ClubName: &name, ClubAddress: &ClubAddress{Street: "S", Postcode: "1", City: "C"},
		TaxOffice: &office, TaxNumber: &tax}, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	check(ErrSettingsIncomplete) // fee_clause not answered
	if _, err := c.PutSettings(ctx, SettingsInput{ClubName: &name, ClubAddress: &ClubAddress{Street: "S", Postcode: "1", City: "C"},
		TaxOffice: &office, TaxNumber: &tax, FeeClause: no()}, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	check(exemption.ErrExemptionExpired)
	if _, err := c.CreateExemption(ctx, ExemptionInput{Kind: exemption.Freistellung, Office: office, IssuedOn: "2020-03-01",
		Purposes: []string{"des Sports"}}, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	check(exemption.ErrExemptionExpired) // more than 5 years
	if _, err := c.CreateExemption(ctx, ExemptionInput{Kind: exemption.AnlageKSt, Office: office, IssuedOn: "2025-03-01",
		Purposes: []string{"des Sports"}}, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	check(ErrExemptionIncomplete)
	y := 2023
	if _, err := c.CreateExemption(ctx, ExemptionInput{Kind: exemption.AnlageKSt, Office: office, IssuedOn: "2025-04-01", PeriodTo: &y,
		Purposes: []string{"des Sports"}}, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.PrepareReceipt(ctx, SingleMoney, "", []string{"no-such"}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := c.PrepareReceipt(ctx, SingleMoney, donorExternal, []string{id}); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	d, err := c.PrepareReceipt(ctx, SingleMoney, "", []string{id})
	if err != nil || d.TotalCents != 1000 || d.Exemption.Kind != exemption.AnlageKSt || d.Donor.Member == nil || len(d.Donations) != 1 {
		t.Fatalf("draft %+v %v", d, err)
	}
	if _, err := c.EraseMember(ctx, pseudo("m1")); err != nil {
		t.Fatal(err)
	}
	check(ErrDonorBlocked)
	for _, nd := range []NewDonation{
		func() NewDonation {
			d := memberDonation(pseudo("m2"), "2026-03-01", 1000)
			d.Consideration = yes()
			return d
		}(),
		func() NewDonation {
			d := memberDonation(pseudo("m3"), "2026-03-01", 1000)
			d.MemberObligation = yes()
			return d
		}(),
	} {
		added, err := c.AddDonations(ctx, []NewDonation{nd}, "sub-k")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.PrepareReceipt(ctx, SingleMoney, "", []string{added[0].ID}); !errors.Is(err, ErrNotReceiptable) {
			t.Fatalf("%v", err)
		}
	}
	cancelled := c.give(pseudo("m4"), 1000)
	storno, err := c.CancelDonation(ctx, cancelled, "ENTRY_ERROR", "sub-k")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{cancelled, storno.ID} {
		if _, err := c.PrepareReceipt(ctx, SingleMoney, "", []string{id}); !errors.Is(err, ErrNotReceiptable) {
			t.Fatalf("%v", err)
		}
	}
}

// TestPurgeReceipts: after retain_until the daily purge deletes receipt,
// items, donation and donor in this order without a trigger stopping it
// (AK 10).
func TestPurgeReceipts(t *testing.T) {
	ctx := context.Background()
	c := receiptStore(t, "2015-06-30")
	c.mustIssue(c.give(pseudo("m1"), 1000))
	if n, _, err := c.PurgeReceipts(ctx); err != nil || n != 0 {
		t.Fatalf("purged early %d %v", n, err)
	}
	c.setDay("2025-12-31")
	if n, _, err := c.PurgeReceipts(ctx); err != nil || n != 0 {
		t.Fatalf("purged on the last day %d %v", n, err)
	}
	c.setDay("2026-01-01")
	receipts, floors, err := c.PurgeReceipts(ctx)
	if err != nil || receipts != 1 || floors != 0 {
		t.Fatalf("purge %d %d %v", receipts, floors, err)
	}
	donations, donors, err := c.PurgeDonations(ctx)
	if err != nil || donations != 1 || donors != 1 {
		t.Fatalf("purge donations %d %d %v", donations, donors, err)
	}
	if n := c.count(`SELECT count(*) FROM receipt_items`); n != 0 {
		t.Fatalf("items %d", n)
	}
}

// TestPurgeFloors: rows of number_floors go with the receipts of their
// year.
func TestPurgeFloors(t *testing.T) {
	c := openClock(t, "2026-01-01", nil)
	if err := insertRow(c.Store, "number_floors", map[string]any{"id": donorMember, "year": 2015, "floor": 5, "prev_next": 1,
		"restored_at": "2015-03-01T00:00:00Z", "set_at": "2015-03-02T00:00:00Z", "retain_until": "2025-12-31"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.db.Exec(`UPDATE number_floors SET floor = 6`); err == nil {
		t.Fatal("floor changed")
	}
	if _, err := c.db.Exec(`UPDATE number_floors SET set_by_sub = NULL`); err != nil {
		t.Fatal(err)
	}
	if _, floors, err := c.PurgeReceipts(context.Background()); err != nil || floors != 1 {
		t.Fatalf("floors %d %v", floors, err)
	}
}

// TestReceiptSubjects: export and erasure of the account that issued and
// of the member a receipt is for.
func TestReceiptSubjects(t *testing.T) {
	ctx := context.Background()
	c := receiptStore(t, "2026-03-10")
	r := c.mustIssue(c.give(pseudo("m1"), 1000))
	acc, err := c.ExportAccount(ctx, "sub-k")
	if err != nil || len(acc.ReceiptsIssued) != 1 || acc.ReceiptsIssued[0].ID != r.ID || len(acc.NumberFloorsSet) != 0 {
		t.Fatalf("account %+v %v", acc, err)
	}
	mem, err := c.ExportMember(ctx, pseudo("m1"))
	if err != nil || len(mem.Receipts) != 1 || mem.Receipts[0].HTML == nil || !strings.Contains(*mem.Receipts[0].HTML, "Hilde") {
		t.Fatalf("member %+v %v", mem, err)
	}
	if _, _, err := c.EraseAccount(ctx, "sub-k"); err != nil {
		t.Fatal(err)
	}
	if n := c.count(`SELECT count(*) FROM receipts WHERE issued_by_sub IS NOT NULL`); n != 0 {
		t.Fatal("issued_by_sub left")
	}
	e, err := c.EraseMember(ctx, pseudo("m1"))
	if err != nil || !e.Blocked || !e.Receipts {
		t.Fatalf("erase %+v %v", e, err)
	}
	if n := c.count(`SELECT count(*) FROM receipts`); n != 1 {
		t.Fatal("receipt gone")
	}
}
