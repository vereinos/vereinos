package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// prenoticeStore is collectStore with Anna's mandate and her charge of
// 12000 cents due long ago: a collection on any day takes it.
func prenoticeStore(t *testing.T) (*Store, *time.Time, Mandate) {
	t.Helper()
	s, now := collectStore(t)
	m := debitMandate(t, s, "2026-01-15", member("A"))
	seedCharge(t, s, member("A"), "2027", "2027-01-31", 12000, day("2027-01-02"))
	return s, now, m
}

func insertPrenotice(t *testing.T, s *Store, mandateID, createdAt string, cents int64, dueOn, source string) {
	t.Helper()
	if _, err := s.db.Exec(`INSERT INTO prenotices (id, mandate_id, created_at, amount_cents, due_on, source) VALUES (?, ?, ?, ?, ?, ?)`,
		NewUUID(), mandateID, createdAt, cents, dueOn, source); err != nil {
		t.Fatal(err)
	}
}

// TestPrenoticeWarnings: each stage of the check, the first that applies
// wins; prenotice_days is 14, so for 2027-03-03 the latest day is
// 2027-02-17 in the time zone of the club (Europe/Berlin).
func TestPrenoticeWarnings(t *testing.T) {
	type pn struct {
		created string
		cents   int64
		due     string
		source  string
	}
	fit := func(created string) pn { return pn{created, 12000, "2027-03-03", PrenoticeList} }
	for _, tc := range []struct {
		name string
		date string
		pns  []pn
		// ibanAudit is the time of a MANDATE_CHANGED IBAN, ibanColumn
		// that of iban_changed_at ("": none).
		ibanAudit, ibanColumn string
		want                  string
	}{
		{name: "missing", date: "2027-03-03", want: PrenoticeMissing},
		{name: "date", date: "2027-03-03", pns: []pn{{"2027-02-01T10:00:00.000Z", 12000, "2027-03-04", PrenoticeList}}, want: PrenoticeDate},
		{name: "amount", date: "2027-03-03", pns: []pn{{"2027-02-01T10:00:00.000Z", 11000, "2027-03-03", PrenoticeList}}, want: PrenoticeAmount},
		{name: "later stage wins", date: "2027-03-03", pns: []pn{
			{"2027-02-01T10:00:00.000Z", 12000, "2027-03-04", PrenoticeList}, {"2027-02-01T10:00:00.000Z", 11000, "2027-03-03", PrenoticeForm}},
			want: PrenoticeAmount},
		// After a booked collection with SMNDA iban_changed_at is NULL;
		// the audit log still knows.
		{name: "iban changed, column cleared", date: "2027-03-03", pns: []pn{fit("2027-02-01T10:00:00.000Z")}, ibanAudit: "2027-02-10T10:00:00.000Z",
			want: PrenoticeIBANChanged},
		{name: "iban changed (column only)", date: "2027-03-03", pns: []pn{fit("2027-02-01T10:00:00.000Z")}, ibanColumn: "2027-02-10T10:00:00.000Z",
			want: PrenoticeIBANChanged},
		{name: "new one after the iban change", date: "2027-03-03", pns: []pn{fit("2027-02-01T10:00:00.000Z"), fit("2027-02-11T10:00:00.000Z")},
			ibanAudit: "2027-02-10T10:00:00.000Z"},
		{name: "too late", date: "2027-03-03", pns: []pn{fit("2027-02-18T10:00:00.000Z")}, want: PrenoticeTooLate},
		{name: "too late in the zone of the club", date: "2027-03-03", pns: []pn{fit("2027-02-17T23:30:00.000Z")}, want: PrenoticeTooLate},
		{name: "exactly prenotice_days", date: "2027-03-03", pns: []pn{fit("2027-02-17T22:30:00.000Z")}},
		{name: "form on the day", date: "2027-03-03", pns: []pn{{"2027-02-01T10:00:00.000Z", 12000, "2027-03-03", PrenoticeForm}}},
		{name: "form saturday, monday", date: "2027-03-08", pns: []pn{{"2027-02-01T10:00:00.000Z", 12000, "2027-03-06", PrenoticeForm}}},
		{name: "form saturday, tuesday", date: "2027-03-09", pns: []pn{{"2027-02-01T10:00:00.000Z", 12000, "2027-03-06", PrenoticeForm}},
			want: PrenoticeDate},
		{name: "form before easter", date: "2027-03-30", pns: []pn{{"2027-02-01T10:00:00.000Z", 12000, "2027-03-27", PrenoticeForm}}},
		{name: "form before easter, later", date: "2027-03-31", pns: []pn{{"2027-02-01T10:00:00.000Z", 12000, "2027-03-27", PrenoticeForm}},
			want: PrenoticeDate},
		{name: "list saturday, monday", date: "2027-03-08", pns: []pn{{"2027-02-01T10:00:00.000Z", 12000, "2027-03-06", PrenoticeList}},
			want: PrenoticeDate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _, m := prenoticeStore(t)
			for _, p := range tc.pns {
				insertPrenotice(t, s, m.ID, p.created, p.cents, p.due, p.source)
			}
			if tc.ibanAudit != "" {
				if _, err := s.db.Exec(`INSERT INTO audit (id, at, sub, action, object_id, detail) VALUES (?, ?, 'sub-kasse', 'MANDATE_CHANGED', ?, 'IBAN')`,
					NewUUID(), tc.ibanAudit, m.ID); err != nil {
					t.Fatal(err)
				}
			}
			if tc.ibanColumn != "" {
				if _, err := s.db.Exec(`UPDATE mandates SET amend_smnda = 1, iban_changed_on = '2027-02-10', iban_changed_at = ? WHERE id = ?`,
					tc.ibanColumn, m.ID); err != nil {
					t.Fatal(err)
				}
			}
			pv, err := s.PreviewCollection(context.Background(), tc.date)
			if err != nil {
				t.Fatal(err)
			}
			if pv.NbOfTxs != 1 || pv.PrenoticeWarnings == nil {
				t.Fatalf("preview %+v", pv)
			}
			var want []PrenoticeWarning
			if tc.want != "" {
				want = []PrenoticeWarning{{MandateID: m.ID, MandateReference: m.Reference, Reason: tc.want}}
			}
			if fmt.Sprint(pv.PrenoticeWarnings) != fmt.Sprint(want) {
				t.Fatalf("warnings %+v, want %+v", pv.PrenoticeWarnings, want)
			}
		})
	}
}

// TestPrenoticeWarningsAfterBooking: a pre-notification older than a new
// IBAN stays unfit after the collection that reported the change was
// booked and cleared iban_changed_at.
func TestPrenoticeWarningsAfterBooking(t *testing.T) {
	ctx := context.Background()
	s, now, m := prenoticeStore(t)
	insertPrenotice(t, s, m.ID, "2027-02-01T10:00:00.000Z", 12000, "2027-03-31", PrenoticeList)
	iban := ibanAT
	if _, err := s.ChangeMandate(ctx, m.ID, MandateChange{IBAN: &iban}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(time.Minute)
	c := confirmCreate(t, s, "2027-03-03")
	if _, err := s.SetCollectionState(ctx, c.ID, CollectionSubmitted, false, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	*now = time.Date(2027, 3, 3, 10, 0, 0, 0, time.UTC)
	if _, err := s.SetCollectionState(ctx, c.ID, CollectionBooked, false, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	var cleared bool
	if err := s.db.QueryRow(`SELECT iban_changed_at IS NULL FROM mandates WHERE id = ?`, m.ID).Scan(&cleared); err != nil || !cleared {
		t.Fatalf("iban_changed_at not cleared: %v", err)
	}
	seedCharge(t, s, member("A"), "2027-Q2", "2027-03-15", 12000, day("2027-03-01"))
	pv, err := s.PreviewCollection(ctx, "2027-03-31")
	if err != nil {
		t.Fatal(err)
	}
	if len(pv.PrenoticeWarnings) != 1 || pv.PrenoticeWarnings[0].Reason != PrenoticeIBANChanged {
		t.Fatalf("warnings %+v", pv.PrenoticeWarnings)
	}
}

// TestPrenoticeList: one LIST row per mandate with amount and day of the
// collection; a failing render keeps nothing; on the same day the list
// replaces its rows, on the next day it adds.
func TestPrenoticeList(t *testing.T) {
	ctx := context.Background()
	s, now, m := prenoticeStore(t)
	family := debitMandate(t, s, "2026-01-15", member("B"), member("C"))
	seedCharge(t, s, member("B"), "2027", "2027-01-31", 12000, day("2027-01-02"))
	seedCharge(t, s, member("C"), "2027", "2027-01-31", 6000, day("2027-01-02"))
	boom := errors.New("render")
	if err := s.PrenoticeListFor(ctx, "", "sub-kasse", func(PrenoticeListing) error { return boom }); !errors.Is(err, boom) {
		t.Fatalf("render error %v", err)
	}
	if n := rowCounts(t, s)["prenotices"]; n != 0 {
		t.Fatalf("rows after a failed render %d", n)
	}
	var got PrenoticeListing
	list := func() {
		t.Helper()
		if err := s.PrenoticeListFor(ctx, "2027-03-04", "sub-kasse", func(l PrenoticeListing) error { got = l; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	list()
	want := fmt.Sprint([]PrenoticeLine{{m.Reference, "Hilde Kontoinhaberin", "DE89 •••• 3000", 12000}, {family.Reference, "Hilde Kontoinhaberin", "DE89 •••• 3000", 18000}})
	if fmt.Sprint(got.Lines) != want || got.CollectionDate != "2027-03-04" || got.CreditorID != creditorID || got.CreditorName != "TSV Musterstadt e. V." {
		t.Fatalf("listing %+v", got)
	}
	for _, id := range []string{m.ID, family.ID} {
		pns, err := s.Prenotices(ctx, id)
		if err != nil || len(pns) != 1 || pns[0].Source != PrenoticeList || pns[0].DueOn != "2027-03-04" {
			t.Fatalf("prenotices %+v %v", pns, err)
		}
	}
	// Twice the same day, also late in the evening of the club: one row,
	// the latest.
	*now = time.Date(2027, 3, 1, 22, 30, 0, 0, time.UTC)
	list()
	pns, _ := s.Prenotices(ctx, family.ID)
	if len(pns) != 1 || pns[0].CreatedAt != "2027-03-01T22:30:00.000Z" || pns[0].AmountCents != 18000 {
		t.Fatalf("same day %+v", pns)
	}
	// After midnight in Berlin it is the next day: a second row.
	*now = time.Date(2027, 3, 1, 23, 30, 0, 0, time.UTC)
	list()
	if pns, _ := s.Prenotices(ctx, family.ID); len(pns) != 2 {
		t.Fatalf("next day %+v", pns)
	}
	// Another day of collection is another row.
	if err := s.PrenoticeListFor(ctx, "2027-03-05", "sub-kasse", func(PrenoticeListing) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if pns, _ := s.Prenotices(ctx, family.ID); len(pns) != 3 {
		t.Fatalf("other day %+v", pns)
	}
	for _, date := range []string{"2027-03-03", "2027-03-06", "morgen"} {
		if err := s.PrenoticeListFor(ctx, date, "sub-kasse", func(PrenoticeListing) error { return nil }); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", date, err)
		}
	}
}

func TestPrenoticeListNoCreditor(t *testing.T) {
	now := time.Date(2027, 3, 1, 10, 0, 0, 0, time.UTC)
	s := keyStore(t, t.TempDir()+"/b.db", 1, &now)
	err := s.PrenoticeListFor(context.Background(), "", "sub", func(PrenoticeListing) error { return nil })
	if !errors.Is(err, ErrCreditorMissing) {
		t.Fatal(err)
	}
}

// TestFormPrenoticeSameDay: printing the mandate form twice a day leaves
// one row per due day, the latest; the next day adds one.
func TestFormPrenoticeSameDay(t *testing.T) {
	ctx := context.Background()
	s, now, m := prenoticeStore(t)
	seedCharge(t, s, member("A"), "2027-Q2", "2027-04-15", 3000, day("2027-03-01"))
	printForm := func() {
		t.Helper()
		if err := s.MandatePrintForm(ctx, m.ID, Snapshot{}, "sub-kasse", func(MandateForm) error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	printForm()
	*now = now.Add(time.Hour)
	printForm()
	pns, err := s.Prenotices(ctx, m.ID)
	if err != nil || len(pns) != 1 || pns[0].DueOn != "2027-04-15" || pns[0].CreatedAt != "2027-03-01T11:00:00.000Z" {
		t.Fatalf("same day %+v %v", pns, err)
	}
	// A list on the same day is another source and stays beside it.
	insertPrenotice(t, s, m.ID, "2027-03-01T09:00:00.000Z", 3000, "2027-04-15", PrenoticeList)
	*now = now.AddDate(0, 0, 1)
	printForm()
	if pns, _ := s.Prenotices(ctx, m.ID); len(pns) != 3 {
		t.Fatalf("next day %+v", pns)
	}
}

// TestAuditReport: without since from the latest collection not
// discarded or rejected, with since from then, without a collection
// everything; no IBAN, no names.
func TestAuditReport(t *testing.T) {
	ctx := context.Background()
	s, now, before := prenoticeStore(t)
	*now = now.Add(time.Minute)
	c := confirmCreate(t, s, "2027-03-03")
	*now = now.Add(time.Minute)
	after := debitMandate(t, s, "2026-01-15", member("B"))
	iban := ibanAT
	if _, err := s.ChangeMandate(ctx, before.ID, MandateChange{IBAN: &iban}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RevokeMandate(ctx, after.ID, "2027-03-01", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	gone := debitMandate(t, s, "2026-01-15", member("C"))
	if err := s.DeleteMandate(ctx, gone.ID, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PutCreditor(ctx, Creditor{Name: "TSV Neu e. V.", Address: "Am Platz 1", CreditorID: creditorID, IBAN: clubIBAN}, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	summary := func(r AuditReport) string {
		var parts []string
		for _, e := range r.Entries {
			ref := "-"
			if e.MandateReference != nil {
				ref = *e.MandateReference
			}
			parts = append(parts, e.Action+":"+deref(e.Detail)+":"+ref)
		}
		return strings.Join(parts, " ")
	}
	r, err := s.AuditReportSince(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	want := "MANDATE_CHANGED:CREATED:" + after.Reference + " MANDATE_CHANGED:IBAN:" + before.Reference + " MANDATE_CHANGED:REVOKED:" + after.Reference +
		" MANDATE_CHANGED:CREATED:- MANDATE_CHANGED:DELETED:- CREDITOR_CHANGED:CHANGED:-"
	if got := summary(r); got != want || r.Since == nil || *r.Since != c.CreatedAt || r.Created != 2 || r.Changed != 4 {
		t.Fatalf("report %s since %v %d/%d\nwant %s", got, r.Since, r.Created, r.Changed, want)
	}
	if e := r.Entries[1]; e.MandateID == nil || *e.MandateID != before.ID || e.Sub == nil || *e.Sub != "sub-kasse" {
		t.Fatalf("entry %+v", e)
	}
	if e := r.Entries[5]; e.MandateID != nil || *e.Sub != "sub-setup" {
		t.Fatalf("creditor entry %+v", e)
	}
	raw, _ := json.Marshal(r)
	for _, secret := range []string{ibanDE, ibanAT, "Hilde", "Kontoinhaberin"} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("report holds %q", secret)
		}
	}
	// With since: from then on.
	r, err = s.AuditReportSince(ctx, "2027-03-01T10:00:00Z")
	if err != nil || !strings.HasPrefix(summary(r), "CREDITOR_CHANGED:CREATED:- MANDATE_CHANGED:CREATED:"+before.Reference) || *r.Since != "2027-03-01T10:00:00.000Z" {
		t.Fatalf("since %s %v", summary(r), err)
	}
	if _, err := s.AuditReportSince(ctx, "gestern"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid since %v", err)
	}
	// The collection discarded: everything.
	if _, err := s.SetCollectionState(ctx, c.ID, CollectionDiscarded, false, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	r, err = s.AuditReportSince(ctx, "")
	if err != nil || r.Since != nil || len(r.Entries) != 8 {
		t.Fatalf("without a collection %s %v", summary(r), err)
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
