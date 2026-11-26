package store

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// setMemberMail switches settings.member_mail.
func (c *clockStore) setMemberMail(on bool) {
	c.t.Helper()
	st, err := c.Settings(context.Background())
	if err != nil {
		c.t.Fatal(err)
	}
	if _, err := c.PutSettings(context.Background(), SettingsInput{ClubName: st.ClubName, ClubAddress: st.ClubAddress, TaxOffice: st.TaxOffice,
		TaxNumber: st.TaxNumber, FeeClause: st.FeeClause, MemberMail: &on}, "sub-setup"); err != nil {
		c.t.Fatal(err)
	}
}

// mailState is the state and code of the mail of the receipt id, "" when
// there is no row.
func (c *clockStore) mailState(id string) string {
	c.t.Helper()
	var state string
	var code *string
	err := c.db.QueryRow(`SELECT state, code FROM receipt_mails WHERE receipt_id = ?`, id).Scan(&state, &code)
	if err != nil {
		return ""
	}
	if code != nil {
		return state + "/" + *code
	}
	return state
}

// TestMemberMailSetting: off from the start, a PUT without the field
// keeps it, with it changes it.
func TestMemberMailSetting(t *testing.T) {
	c := receiptStore(t, "2026-03-10")
	ctx := context.Background()
	if st, _ := c.Settings(ctx); st.MemberMail {
		t.Fatal("on from the start")
	}
	c.setMemberMail(true)
	st, _ := c.Settings(ctx)
	if !st.MemberMail {
		t.Fatal("not switched on")
	}
	if _, err := c.PutSettings(ctx, SettingsInput{ClubName: st.ClubName, ClubAddress: st.ClubAddress, TaxOffice: st.TaxOffice}, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	if st, _ := c.Settings(ctx); !st.MemberMail {
		t.Fatal("a PUT without member_mail switched it off")
	}
}

// TestIssueQueuesMail: a receipt of a member gets one PENDING row while
// member_mail is on, single and collective; an external donor, member_mail
// off and a failed issue get none (S5-ii AK 2).
func TestIssueQueuesMail(t *testing.T) {
	for _, tc := range []struct {
		name     string
		on       bool
		external bool
		kind     ReceiptKind
		want     string
	}{
		{"member single", true, false, SingleMoney, MailPending},
		{"member collective", true, false, Collective, MailPending},
		{"external", true, true, SingleMoney, ""},
		{"external collective", true, true, Collective, ""},
		{"off", false, false, SingleMoney, ""},
		{"off collective", false, false, Collective, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			c := receiptStore(t, "2026-12-10")
			c.setMemberMail(tc.on)
			d := memberDonation(pseudo("m1"), "2026-03-01", 5000)
			if tc.external {
				d = externalDonation("Erika Extern", &Address{Street: "Weg 1", Postcode: "09111", City: "Chemnitz"}, "2026-03-01", 5000)
			}
			added, err := c.AddDonations(ctx, []NewDonation{d}, "sub-k")
			if err != nil {
				t.Fatal(err)
			}
			in := IssueInput{Kind: tc.kind, DonationIDs: []string{added[0].ID}, Recipient: testRecipient, Source: AddressManual}
			if tc.kind == Collective {
				in = IssueInput{Kind: Collective, DonorID: added[0].DonorID, Year: 2026, Recipient: testRecipient, Source: AddressManual}
			}
			r, _, err := c.IssueReceipt(ctx, in, render, "sub-k")
			if err != nil {
				t.Fatal(err)
			}
			if got := c.mailState(r.ID); got != tc.want {
				t.Fatalf("mail %q, want %q", got, tc.want)
			}
			if n := c.count(`SELECT count(*) FROM receipt_mails`); (n == 1) != (tc.want != "") || n > 1 {
				t.Fatalf("%d rows", n)
			}
		})
	}
}

// TestIssueFailsNoMail: a failed issue leaves no row.
func TestIssueFailsNoMail(t *testing.T) {
	c := receiptStore(t, "2026-03-10")
	c.setMemberMail(true)
	id := c.give(pseudo("m1"), 5000)
	if _, _, err := c.IssueReceipt(context.Background(), IssueInput{Kind: SingleMoney, DonationIDs: []string{id}, Recipient: testRecipient,
		Source: AddressManual}, func(Numbered) ([]byte, error) { return nil, errors.New("boom") }, "sub-k"); err == nil {
		t.Fatal("no error")
	}
	if n := c.count(`SELECT count(*) FROM receipt_mails`); n != 0 {
		t.Fatalf("%d rows", n)
	}
}

// TestRevokeSkipsMail: a revocation ends a PENDING mail as
// SKIPPED/revoked; a QUEUED one stays (S5-ii AK 3).
func TestRevokeSkipsMail(t *testing.T) {
	ctx := context.Background()
	c := receiptStore(t, "2026-03-10")
	c.setMemberMail(true)
	pending := c.mustIssue(c.give(pseudo("m1"), 5000))
	queued := c.mustIssue(c.give(pseudo("m2"), 5000))
	if err := c.MailQueued(ctx, queued.ID, "00000000-0000-4000-8000-000000000001"); err != nil {
		t.Fatal(err)
	}
	for _, r := range []Receipt{pending, queued} {
		if _, err := c.RevokeReceipt(ctx, r.ID, "Fehler", "sub-k"); err != nil {
			t.Fatal(err)
		}
	}
	if got := c.mailState(pending.ID); got != "SKIPPED/revoked" {
		t.Fatalf("pending: %s", got)
	}
	if got := c.mailState(queued.ID); got != MailQueued {
		t.Fatalf("queued: %s", got)
	}
}

// TestMailRows: the worker's view and its transitions; RECEIPT_MAIL_QUEUED
// without account or detail, once.
func TestMailRows(t *testing.T) {
	ctx := context.Background()
	c := receiptStore(t, "2026-03-10")
	c.setMemberMail(true)
	a := c.mustIssue(c.give(pseudo("m1"), 5000))
	c.now = c.now.Add(time.Second)
	b := c.mustIssue(c.give(pseudo("m2"), 5000))
	list, err := c.PendingMails(ctx, 1)
	if err != nil || len(list) != 1 || list[0].ReceiptID != a.ID || list[0].ReceiptState != ReceiptIssued || list[0].Member != pseudo("m1") ||
		list[0].Attempts != 0 {
		t.Fatalf("%+v %v", list, err)
	}
	if err := c.MailRetry(ctx, a.ID, 1, time.Minute); err != nil {
		t.Fatal(err)
	}
	if list, _ := c.PendingMails(ctx, 50); len(list) != 1 || list[0].ReceiptID != b.ID {
		t.Fatalf("not due yet: %+v", list)
	}
	c.now = c.now.Add(time.Minute)
	if list, _ := c.PendingMails(ctx, 50); len(list) != 2 {
		t.Fatalf("due again: %+v", list)
	}
	if err := c.MailQueued(ctx, a.ID, "00000000-0000-4000-8000-000000000001"); err != nil {
		t.Fatal(err)
	}
	if err := c.MailQueued(ctx, a.ID, "00000000-0000-4000-8000-000000000001"); err != nil {
		t.Fatal(err)
	}
	if n := c.count(`SELECT count(*) FROM audit WHERE action = 'RECEIPT_MAIL_QUEUED' AND sub IS NULL AND detail IS NULL AND object_id = '` + a.ID + `'`); n != 1 {
		t.Fatalf("%d audit rows", n)
	}
	if err := c.MailDone(ctx, b.ID, MailFailed, "forbidden"); err != nil {
		t.Fatal(err)
	}
	if err := c.MailDone(ctx, b.ID, MailPending, "x"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("pending as end: %v", err)
	}
	if got := c.mailState(b.ID); got != "FAILED/forbidden" {
		t.Fatal(got)
	}
	if list, _ := c.PendingMails(ctx, 50); len(list) != 0 {
		t.Fatalf("%+v", list)
	}
	c.mustIssue(c.give(pseudo("m3"), 5000))
	e := c.mustIssue(c.give(pseudo("m4"), 5000))
	if err := c.MailDone(ctx, e.ID, MailSkipped, MailNoAccount); err != nil {
		t.Fatal(err)
	}
	if got, err := c.MailCounts(ctx); err != nil || got != (MailCounts{Pending: 1, Queued: 1, Skipped: 1, Failed: 1}) {
		t.Fatalf("counts %+v %v", got, err)
	}
	for _, q := range []string{
		`UPDATE receipt_mails SET state = 'QUEUED', message_id = NULL WHERE receipt_id = '` + b.ID + `'`,
		`UPDATE receipt_mails SET state = 'SKIPPED', code = NULL WHERE receipt_id = '` + b.ID + `'`,
		`UPDATE receipt_mails SET code = 'Name' WHERE receipt_id = '` + b.ID + `'`,
		`UPDATE receipt_mails SET state = 'SENT' WHERE receipt_id = '` + b.ID + `'`,
	} {
		if _, err := c.db.Exec(q); err == nil {
			t.Errorf("accepted: %s", q)
		}
	}
}

// TestMailFollowsReceipt: the export of the member names mail_state, an
// erasure deletes the member's mails, a purged receipt takes its row
// (S5-ii AK 10).
func TestMailFollowsReceipt(t *testing.T) {
	ctx := context.Background()
	c := receiptStore(t, "2015-06-30")
	r := c.mustIssue(c.give(pseudo("m0"), 5000))
	c.setMemberMail(true)
	a := c.mustIssue(c.give(pseudo("m1"), 5000))
	other := c.mustIssue(c.give(pseudo("m2"), 5000))
	exp, err := c.ExportMember(ctx, pseudo("m1"))
	if err != nil || len(exp.Receipts) != 1 || exp.Receipts[0].MailState == nil || *exp.Receipts[0].MailState != MailPending {
		t.Fatalf("%+v %v", exp.Receipts, err)
	}
	if exp, _ := c.ExportMember(ctx, pseudo("m0")); len(exp.Receipts) != 1 || exp.Receipts[0].MailState != nil {
		t.Fatalf("before the switch: %+v", exp.Receipts)
	}
	if _, err := c.EraseMember(ctx, pseudo("m1")); err != nil {
		t.Fatal(err)
	}
	if c.mailState(a.ID) != "" || c.mailState(other.ID) != MailPending {
		t.Fatal("erasure")
	}
	if c.mailState(r.ID) != "" {
		t.Fatal("receipt of before has a row")
	}
	c.setDay("2026-01-01")
	if _, _, err := c.PurgeReceipts(ctx); err != nil {
		t.Fatal(err)
	}
	if n := c.count(`SELECT count(*) FROM receipt_mails`); n != 0 {
		t.Fatalf("%d rows after purge", n)
	}
}

// TestMigration0008: a database of 0007 with a receipt migrates, the
// receipt gets no row, member_mail is off (S5-ii AK 1).
func TestMigration0008(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "spenden.db")
	c := &clockStore{t: t, path: path}
	c.setDay("2026-03-10")
	old := fstest.MapFS{}
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if strings.HasPrefix(filepath.Base(name), "0008") {
			continue
		}
		raw, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		old[name] = &fstest.MapFile{Data: raw}
	}
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	var version int
	if err := db.QueryRow(`SELECT max(version) FROM schema_migrations`).Scan(&version); err != nil || version != 7 {
		t.Fatalf("old version %d %v", version, err)
	}
	const (
		exID  = "11111111-1111-4111-8111-111111111111"
		donID = "22222222-2222-4222-8222-222222222222"
		dnID  = "33333333-3333-4333-8333-333333333333"
		rcID  = "44444444-4444-4444-8444-444444444444"
	)
	hex64 := strings.Repeat("a", 64)
	for _, q := range []string{
		`INSERT INTO settings (id, club_name, fee_clause) VALUES (1, 'SV', 1)`,
		`INSERT INTO exemptions (id, kind, office, issued_on, period_to, purposes, created_at) VALUES ('` + exID + `', 'FREISTELLUNG', 'Chemnitz', '2025-03-15', 2023, '["des Sports"]', '2026-01-01T10:00:00.000000Z')`,
		`INSERT INTO donors (id, member, created_at, retain_until) VALUES ('` + donID + `', '` + pseudo("m1") + `', '2026-01-01T10:00:00.000000Z', '2036-12-31')`,
		`INSERT INTO donations (id, donor_id, kind, received_on, amount_cents, method, consideration, member_obligation, source, created_at, retain_until)
			VALUES ('` + dnID + `', '` + donID + `', 'MONEY', '2026-03-01', 1000, 'TRANSFER', 0, 0, 'MANUAL', '2026-03-01T10:00:00.000000Z', '2036-12-31')`,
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
	r := Receipt{ID: rcID}
	c.Store = open(t, path, Options{Key: key(t, 1), Now: func() time.Time { return c.now }})
	if err := c.db.QueryRow(`SELECT max(version) FROM schema_migrations`).Scan(&version); err != nil || version != schemaVersion {
		t.Fatalf("version %d %v", version, err)
	}
	if n := c.count(`SELECT count(*) FROM receipt_mails`); n != 0 || c.mailState(r.ID) != "" {
		t.Fatalf("%d rows", n)
	}
	if st, err := c.Settings(ctx); err != nil || st.MemberMail || st.ClubName == nil {
		t.Fatalf("%+v %v", st, err)
	}
	if n := c.count(`SELECT count(*) FROM receipts`); n != 1 {
		t.Fatalf("%d receipts", n)
	}
}
