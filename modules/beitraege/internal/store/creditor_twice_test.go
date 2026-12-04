package store

import (
	"context"
	"database/sql"
	"encoding/xml"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// The creditor IDs of the tests of a second change: X (that of
// collectStore), Y and Z.
const (
	creditorY = "AT61ZZZ01234567890"
	creditorZ = "DE79ZZZ01234567890"
)

// painIDs are the creditor ID of a file and the original creditor IDs
// its transactions report.
type painIDs struct {
	Creditor string   `xml:"CstmrDrctDbtInitn>PmtInf>CdtrSchmeId>Id>PrvtId>Othr>Id"`
	Original []string `xml:"CstmrDrctDbtInitn>PmtInf>DrctDbtTxInf>DrctDbtTx>MndtRltdInf>AmdmntInfDtls>OrgnlCdtrSchmeId>Id>PrvtId>Othr>Id"`
}

// nextFile creates the next collection, with a new charge of A, and
// returns the creditor IDs of its file.
func nextFile(t *testing.T, s *Store) painIDs {
	t.Helper()
	ctx := context.Background()
	seedCharge(t, s, member("A"), "2027-Q2", "2027-03-01", 100, day("2027-01-02"))
	pv, err := s.PreviewCollection(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	c := confirmCreate(t, s, pv.CollectionDate)
	_, file, err := s.CollectionFile(ctx, c.ID, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	var ids painIDs
	if err := xml.Unmarshal(file, &ids); err != nil {
		t.Fatal(err)
	}
	return ids
}

func oldCreditorOf(t *testing.T, s *Store, mandateID string) *string {
	t.Helper()
	var old *string
	if err := s.db.QueryRow(`SELECT amend_old_creditor_id FROM mandates WHERE id = ?`, mandateID).Scan(&old); err != nil {
		t.Fatal(err)
	}
	return old
}

// TestCreditorChangedTwice: X → Y, a collection L1 with Y, Y → Z. Booking
// L1 notes Y, the ID the bank knows now, and the next file reports Y as
// original; rejecting L1 leaves X (B3a-2, Sammeljob AK 1 and 2).
func TestCreditorChangedTwice(t *testing.T) {
	for _, tc := range []struct {
		to   string
		want string
	}{
		{CollectionBooked, creditorY},
		{CollectionRejected, creditorID},
	} {
		t.Run(tc.to, func(t *testing.T) {
			ctx := context.Background()
			s, now := collectStore(t)
			m := debitMandate(t, s, "2026-01-15", member("A"))
			seedCharge(t, s, member("A"), "2027", "2027-01-31", 12000, day("2027-01-02"))
			tick := func() { *now = now.Add(time.Minute) }
			tick()
			setCreditor(t, s, creditorY)
			tick()
			l1 := submitted(t, s)
			var stored string
			if err := s.db.QueryRow(`SELECT creditor_id FROM collections WHERE id = ?`, l1.ID).Scan(&stored); err != nil || stored != creditorY {
				t.Fatalf("creditor_id of L1 %q %v", stored, err)
			}
			for _, set := range []string{`creditor_id = NULL`, `creditor_id = '` + creditorZ + `'`} {
				if _, err := s.db.Exec(`UPDATE collections SET `+set+` WHERE id = ?`, l1.ID); err == nil || !strings.Contains(err.Error(), "immutable") {
					t.Fatalf("SET %s: %v", set, err)
				}
			}
			tick()
			setCreditor(t, s, creditorZ)
			if old := oldCreditorOf(t, s, m.ID); old == nil || *old != creditorID {
				t.Fatalf("before booking %v", old)
			}
			*now = time.Date(2027, 3, 3, 8, 0, 0, 0, time.UTC)
			if _, err := s.SetCollectionState(ctx, l1.ID, tc.to, true, "sub-kasse"); err != nil {
				t.Fatal(err)
			}
			if old := oldCreditorOf(t, s, m.ID); old == nil || *old != tc.want {
				t.Fatalf("after %s: %v", tc.to, old)
			}
			if mm, err := s.Mandate(ctx, m.ID); err != nil || !mm.AmendPending {
				t.Fatalf("amend_pending %+v %v", mm, err)
			}
			ids := nextFile(t, s)
			if ids.Creditor != creditorZ || !slices.Equal(ids.Original, []string{tc.want}) {
				t.Fatalf("next file %+v", ids)
			}
		})
	}
}

// TestCreditorChangedBackAfterCreating: X → Y, L1 with Y, Y → X. Booking
// L1 notes Y (the bank knows Y now); the next file reports Y → X.
func TestCreditorChangedBackAfterCreating(t *testing.T) {
	ctx := context.Background()
	s, now := collectStore(t)
	m := debitMandate(t, s, "2026-01-15", member("A"))
	seedCharge(t, s, member("A"), "2027", "2027-01-31", 12000, day("2027-01-02"))
	*now = now.Add(time.Minute)
	setCreditor(t, s, creditorY)
	*now = now.Add(time.Minute)
	l1 := submitted(t, s)
	*now = now.Add(time.Minute)
	setCreditor(t, s, creditorID)
	if old := oldCreditorOf(t, s, m.ID); old != nil {
		t.Fatalf("back to X: %v", *old)
	}
	*now = time.Date(2027, 3, 3, 8, 0, 0, 0, time.UTC)
	if _, err := s.SetCollectionState(ctx, l1.ID, CollectionBooked, false, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if old := oldCreditorOf(t, s, m.ID); old == nil || *old != creditorY {
		t.Fatalf("after booking %v", old)
	}
	if ids := nextFile(t, s); ids.Creditor != creditorID || !slices.Equal(ids.Original, []string{creditorY}) {
		t.Fatalf("next file %+v", ids)
	}
}

// TestCreditorDataChangedAfterCreating: only the name changes after L1 was
// created; booking clears the reported old ID as the bank knows the ID
// of L1, which is that of today.
func TestCreditorDataChangedAfterCreating(t *testing.T) {
	ctx := context.Background()
	s, now := collectStore(t)
	m := debitMandate(t, s, "2026-01-15", member("A"))
	seedCharge(t, s, member("A"), "2027", "2027-01-31", 12000, day("2027-01-02"))
	*now = now.Add(time.Minute)
	setCreditor(t, s, creditorY)
	*now = now.Add(time.Minute)
	l1 := submitted(t, s)
	*now = now.Add(time.Minute)
	if _, err := s.PutCreditor(ctx, Creditor{Name: "TSV Musterstadt 1890 e. V.", Address: "Am Platz 1", CreditorID: creditorY, IBAN: clubIBAN}, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	*now = time.Date(2027, 3, 3, 8, 0, 0, 0, time.UTC)
	if _, err := s.SetCollectionState(ctx, l1.ID, CollectionBooked, false, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if old := oldCreditorOf(t, s, m.ID); old != nil {
		t.Fatalf("after booking %v", *old)
	}
	if ids := nextFile(t, s); ids.Creditor != creditorY || len(ids.Original) != 0 {
		t.Fatalf("next file %+v", ids)
	}
}

// TestCreditorBackAndForth: A → B → A without a collection in between
// leaves nothing to report; the audit log keeps MANDATE_CHANGED CREDITOR
// of B (B2b, Sammeljob AK 4).
func TestCreditorBackAndForth(t *testing.T) {
	ctx := context.Background()
	s, now := collectStore(t)
	m := debitMandate(t, s, "2026-01-15", member("A"))
	seedCharge(t, s, member("A"), "2027", "2027-01-31", 12000, day("2027-01-02"))
	*now = now.Add(time.Minute)
	setCreditor(t, s, creditorY)
	if mm, err := s.Mandate(ctx, m.ID); err != nil || !mm.AmendPending {
		t.Fatalf("after A → B %+v %v", mm, err)
	}
	*now = now.Add(time.Minute)
	setCreditor(t, s, creditorID)
	if old := oldCreditorOf(t, s, m.ID); old != nil {
		t.Fatalf("after A → B → A %v", *old)
	}
	if mm, err := s.Mandate(ctx, m.ID); err != nil || mm.AmendPending {
		t.Fatalf("after A → B → A %+v %v", mm, err)
	}
	var n int
	if err := s.db.QueryRow(`SELECT count(*) FROM audit WHERE action = ? AND object_id = ? AND detail = ?`, AuditMandateChanged, m.ID,
		detailCreditor).Scan(&n); err != nil || n != 1 {
		t.Fatalf("MANDATE_CHANGED CREDITOR %d %v", n, err)
	}
	pv, err := s.PreviewCollection(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	c := confirmCreate(t, s, pv.CollectionDate)
	_, file, err := s.CollectionFile(ctx, c.ID, "sub-kasse")
	if err != nil || strings.Contains(string(file), "OrgnlCdtrSchmeId") || strings.Contains(string(file), "<AmdmntInd>true</AmdmntInd>") {
		t.Fatalf("file reports a change: %v\n%s", err, file)
	}
}

// TestCollectionItemMembers: an item names the members of its charges,
// sorted and once each, whoever pays through the mandate today; the fee
// of a return goes to one of them and to nobody else (Sammeljob AK 5, 6).
func TestCollectionItemMembers(t *testing.T) {
	ctx := context.Background()
	s, now := collectStore(t)
	m := debitMandate(t, s, "2026-01-15", member("B"), member("A"))
	seedCharge(t, s, member("A"), "2027", "2027-01-31", 12000, day("2027-01-02"))
	seedCharge(t, s, member("A"), "2027-Q1", "2027-01-31", 500, day("2027-01-02"))
	seedCharge(t, s, member("B"), "2027", "2027-01-31", 6000, day("2027-01-02"))
	c := submitted(t, s)
	if len(c.Items) != 1 || !slices.Equal(c.Items[0].Members, []string{member("A"), member("B")}) {
		t.Fatalf("items %+v", c.Items)
	}
	if list, err := s.Collections(ctx); err != nil || len(list) != 1 || list[0].Items != nil {
		t.Fatalf("list %+v %v", list, err)
	}
	*now = time.Date(2027, 3, 3, 8, 0, 0, 0, time.UTC)
	if _, err := s.SetCollectionState(ctx, c.ID, CollectionBooked, false, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetMandatePayers(ctx, m.ID, []string{member("C")}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	got, err := s.Collection(ctx, c.ID)
	if err != nil || !slices.Equal(got.Items[0].Members, []string{member("A"), member("B")}) {
		t.Fatalf("after the payers changed %+v %v", got.Items, err)
	}
	*now = time.Date(2027, 3, 8, 8, 0, 0, 0, time.UTC)
	fee := int64(350)
	in := func(who string) ReturnInput {
		return ReturnInput{ReturnedOn: "2027-03-08", Reason: "AM04", FeeCents: &fee, FeeMember: &who, FeeActual: true}
	}
	if _, err := s.ReturnItem(ctx, c.Items[0].ID, in(member("C")), "sub-kasse"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("fee of today's payer: %v", err)
	}
	res, err := s.ReturnItem(ctx, c.Items[0].ID, in(member("B")), "sub-kasse")
	if err != nil || res.FeeChargeID == nil || !slices.Equal(res.Item.Members, []string{member("A"), member("B")}) {
		t.Fatalf("return %+v %v", res, err)
	}
	var owner string
	if err := s.db.QueryRow(`SELECT member FROM charges WHERE id = ?`, *res.FeeChargeID).Scan(&owner); err != nil || owner != member("B") {
		t.Fatalf("fee of %q %v", owner, err)
	}
}

// migrationsBefore are the migrations of migrationFiles before the one
// whose name starts with prefix, found by their names.
func migrationsBefore(t *testing.T, prefix string) (fstest.MapFS, string) {
	t.Helper()
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	before, found := fstest.MapFS{}, ""
	for _, name := range names {
		if strings.HasPrefix(name, prefix) {
			found = name
			break
		}
		body, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		before[name] = &fstest.MapFile{Data: body}
	}
	if found == "" {
		t.Fatalf("no migration %s*", prefix)
	}
	return before, found
}

// TestMigration0010 runs 0010 on a database of 0009 with collections in
// every state: their rows stay as they were with creditor_id NULL, the
// submitted one is booked as before 0010, and the trigger keeps every
// column but the state and the subs fixed, creditor_id included.
func TestMigration0010(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "beitraege.db")
	before, name := migrationsBefore(t, "migrations/0010_")
	if len(before) != 9 {
		t.Fatalf("migrations before 0010: %d", len(before))
	}
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, before); err != nil {
		t.Fatal(err)
	}
	keys := testKeys(t, 1)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	// The creditor changed from Y to X before the collections were
	// created; m1 still reports Y, m2 too (it is in no collection).
	exec(`INSERT INTO settings (id, proration, lead_days, prenotice_days, mandate_prefix, key_check, mandate_seq, creditor_name, creditor_address,
			creditor_id, creditor_iban_enc, creditor_iban_head, creditor_iban_last4, creditor_changed_at)
		VALUES (1, 'MONTHS', 2, 14, 'TSV', ?, 2, 'TSV', 'Am Platz 1', ?, ?, 'DE02', '2051', '2027-01-01T00:00:00.000Z')`,
		keys.Check(), creditorID, keys.SealCreditor(clubIBAN))
	for _, id := range []string{"m1", "m2"} {
		exec(`INSERT INTO mandates (id, reference, holder_name, iban_enc, iban_hmac, iban_head, iban_last4, signed_on, status, created_at, updated_at,
				amend_old_creditor_id)
			VALUES (?, ?, 'Hilde', ?, ?, 'DE89', '3000', '2026-01-15', 'ACTIVE', '2026-01-15T00:00:00.000Z', '2027-01-01T00:00:00.000Z', ?)`,
			id, "TSV-"+id, keys.Seal(id, ibanDE), keys.IBANHMAC(ibanDE), creditorY)
	}
	exec(`INSERT INTO payers (member, method, mandate_id) VALUES (?, 'DEBIT', 'm1')`, member("A"))
	states := []string{CollectionCreated, CollectionSubmitted, CollectionBooked, CollectionDiscarded, CollectionRejected}
	for i, state := range states {
		k, c := "k"+state, "c"+state
		exec(`INSERT INTO charges (id, member, fee_type_id, department_id, period, revision, due_on, base_cents, amount_cents, created_at, retain_until)
			VALUES (?, ?, 'fee-a', 'dep-1', ?, 1, '2027-01-31', 12000, 12000, '2027-01-02T00:00:00.000Z', '2035-12-31')`, c, member("A"), "2027-0"+string(rune('1'+i)))
		exec(`INSERT INTO collections (id, msg_id, collection_date, count, total_cents, creditor_iban_last4, file_sha256, state, created_by_sub,
				created_at, state_by_sub, state_at, retain_until)
			VALUES (?, ?, '2027-03-03', 1, 12000, '2051', ?, ?, 'sub-kasse', ?, 'sub-kasse', '2027-02-28T10:05:00.000Z', '2035-12-31')`,
			k, "MSG-"+state, strings.Repeat(string(rune('a'+i)), 64), state, "2027-02-28T10:0"+string(rune('0'+i))+":00.000Z")
		exec(`INSERT INTO collection_items (id, collection_id, mandate_id, mandate_reference, end_to_end_id, amount_cents, holder_name, iban_last4,
				amend_smnda, amend_old_creditor_id, retain_until)
			VALUES (?, ?, 'm1', 'TSV-m1', ?, 12000, 'Hilde', '3000', 0, ?, '2035-12-31')`, "i"+state, k, "E2E-"+state, creditorY)
		exec(`INSERT INTO collection_item_charges (item_id, charge_id, amount_cents) VALUES (?, ?, 12000)`, "i"+state, c)
	}
	const rowsOf = `SELECT group_concat(quote(id) || quote(msg_id) || quote(collection_date) || quote(count) || quote(total_cents) ||
		quote(creditor_iban_last4) || quote(file_sha256) || quote(state) || quote(created_by_sub) || quote(created_at) || quote(state_by_sub) ||
		quote(state_at) || quote(retain_until), '|') FROM (SELECT * FROM collections ORDER BY id)`
	const itemsOf = `SELECT (SELECT group_concat(quote(id) || quote(collection_id) || quote(mandate_id) || quote(amount_cents) ||
		quote(amend_old_creditor_id), '|') FROM (SELECT * FROM collection_items ORDER BY id)) ||
		(SELECT group_concat(item_id || charge_id || amount_cents, '|') FROM (SELECT * FROM collection_item_charges ORDER BY item_id))`
	var rows0009, items0009 string
	if err := db.QueryRow(rowsOf).Scan(&rows0009); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(itemsOf).Scan(&items0009); err != nil {
		t.Fatal(err)
	}
	db.Close()

	now := day("2027-03-01").Add(10 * time.Hour)
	s := keyStore(t, path, 1, &now)
	if first := schema(t, s); !strings.Contains(first, strings.TrimPrefix(name, "migrations/")) || !strings.Contains(first, "NEW.creditor_id IS OLD.creditor_id") {
		t.Fatalf("0010 not run:\n%s", first)
	}
	var rows, items string
	var withID int
	if err := s.db.QueryRow(rowsOf).Scan(&rows); err != nil || rows != rows0009 {
		t.Fatalf("collections changed: %v\n%s\n%s", err, rows0009, rows)
	}
	if err := s.db.QueryRow(itemsOf).Scan(&items); err != nil || items != items0009 {
		t.Fatalf("items changed: %v\n%s\n%s", err, items0009, items)
	}
	if err := s.db.QueryRow(`SELECT count(*) FROM collections WHERE creditor_id IS NOT NULL`).Scan(&withID); err != nil || withID != 0 {
		t.Fatalf("creditor_id set at %d: %v", withID, err)
	}

	// Every column but the state (along its transitions) and the subs
	// (only to NULL) stays, creditor_id included, in every state.
	for _, state := range states {
		for _, set := range []string{
			`creditor_id = 'DE98ZZZ09999999999'`, `msg_id = 'X'`, `collection_date = '2027-03-04'`, `count = 2`,
			`total_cents = 1`, `creditor_iban_last4 = '9999'`, `file_sha256 = '` + strings.Repeat("f", 64) + `'`, `created_at = '2027-01-01'`,
			`retain_until = '2099-12-31'`, `created_by_sub = 'other'`, `id = 'k-other'`,
		} {
			_, err := s.db.Exec(`UPDATE collections SET `+set+` WHERE id = ?`, "k"+state)
			if err == nil || !strings.Contains(err.Error(), "collections are immutable") {
				t.Errorf("%s: SET %s: %v", state, set, err)
			}
		}
	}
	if _, err := s.db.Exec(`UPDATE collections SET creditor_id = 'DE98ZZZ09999999999' WHERE creditor_id IS NULL`); err == nil {
		t.Fatal("creditor_id set afterwards")
	}
	if _, err := s.db.Exec(`UPDATE collections SET created_by_sub = NULL, state_by_sub = NULL WHERE id = ?`, "k"+CollectionBooked); err != nil {
		t.Fatalf("erasure of an account: %v", err)
	}

	// The submitted collection, from before 0010, is booked as before: the
	// creditor did not change since it was created, so the reported old
	// ID is cleared at m1; m2 keeps its own.
	now = day("2027-03-03").Add(8 * time.Hour)
	if _, err := s.SetCollectionState(ctx, "k"+CollectionSubmitted, CollectionBooked, false, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if old := oldCreditorOf(t, s, "m1"); old != nil {
		t.Fatalf("m1 still reports %v", *old)
	}
	if old := oldCreditorOf(t, s, "m2"); old == nil || *old != creditorY {
		t.Fatalf("m2 %v", old)
	}
	var creditor sql.NullString
	if err := s.db.QueryRow(`SELECT creditor_id FROM collections WHERE id = ?`, "k"+CollectionSubmitted).Scan(&creditor); err != nil || creditor.Valid {
		t.Fatalf("booked collection creditor_id %v %v", creditor, err)
	}
}

// TestMigration0010OldCollectionChangedAfter: a collection from before
// 0010 booked after a change of the creditor ID leaves the old ID as it
// is, as before 0010 (it does not know the ID of its file).
func TestMigration0010OldCollectionChangedAfter(t *testing.T) {
	ctx := context.Background()
	s, now := collectStore(t)
	m := debitMandate(t, s, "2026-01-15", member("A"))
	seedCharge(t, s, member("A"), "2027", "2027-01-31", 12000, day("2027-01-02"))
	*now = now.Add(time.Minute)
	setCreditor(t, s, creditorY)
	*now = now.Add(time.Minute)
	l1 := submitted(t, s)
	// As a collection written before 0010.
	undo0010(t, s.db)
	if err := migrate(ctx, s.db, migrationFiles); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(time.Minute)
	setCreditor(t, s, creditorZ)
	*now = time.Date(2027, 3, 3, 8, 0, 0, 0, time.UTC)
	if _, err := s.SetCollectionState(ctx, l1.ID, CollectionBooked, false, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if old := oldCreditorOf(t, s, m.ID); old == nil || *old != creditorID {
		t.Fatalf("after booking %v", old)
	}
}

// undo0010 turns the database back into one of 0009 with the same rows:
// without collections.creditor_id, with the trigger of 0006.
func undo0010(t *testing.T, db *sql.DB) {
	t.Helper()
	body, err := fs.ReadFile(migrationFiles, "migrations/0006_collections.sql")
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Index(string(body), "CREATE TRIGGER collections_immutable")
	if start < 0 {
		t.Fatal("no trigger collections_immutable in 0006")
	}
	end := strings.Index(string(body)[start:], "END;")
	if end < 0 {
		t.Fatal("trigger collections_immutable without END")
	}
	for _, q := range []string{`DROP TRIGGER collections_immutable`, `ALTER TABLE collections DROP COLUMN creditor_id`,
		string(body)[start : start+end+len("END;")], `DELETE FROM schema_migrations WHERE version = 10`} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
}
