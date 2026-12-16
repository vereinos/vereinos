package daily

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/fakecore"
	"github.com/vereinos/vereinos/modules/finanzen/internal/notify"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// box creates an active cash box code with mode and, unless day is "",
// books 100 € from the bank to it on day.
func (e *env) box(code, mode, day string) string {
	e.t.Helper()
	ctx := context.Background()
	k, err := e.store.CreateAccount(ctx, store.AccountInput{Code: code, Name: "Kasse " + code, Kind: store.KindCash, CashMode: &mode}, "sub-setup")
	if err != nil {
		e.t.Fatal(err)
	}
	if day != "" {
		e.transfer(k.ID, day)
	}
	return k.ID
}

// transfer books 100 € from the bank to account on day.
func (e *env) transfer(account, day string) {
	e.t.Helper()
	if _, err := e.store.BookEntries(context.Background(), []store.NewEntry{{Kind: store.BookTransfer, AccountID: e.bank, ToAccountID: &account,
		BookedOn: day, Text: "Wechselgeld", AmountCents: 10000}}, store.Source{Kind: store.SourceManual}, "sub-kasse"); err != nil {
		e.t.Fatal(err)
	}
}

// countBox counts account on day with its balance in 100 € notes.
func (e *env) countBox(account, day string) {
	e.t.Helper()
	ctx := context.Background()
	p, err := e.store.CountPreview(ctx, account, day)
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.store.SaveCount(ctx, account, store.CountInput{CountedOn: day, Denominations: map[string]int64{"10000": p.BookCents / 10000},
		BookCents: p.BookCents}, "sub-kasse"); err != nil {
		e.t.Fatal(err)
	}
}

// reminders are the reminders to count the core got.
func (e *env) reminders() []fakecore.Notification {
	var out []fakecore.Notification
	for _, n := range e.core.Notifications() {
		if n.Kind == CountKind {
			out = append(out, n)
		}
	}
	return out
}

func keys(list []fakecore.Notification) []string {
	var out []string
	for _, n := range list {
		out = append(out, n.Key)
	}
	return out
}

// TestCountReminderLedger: 31 days after the last count exactly one
// reminder to vorstand, none on the same or the next days, the next one
// 31 days later (AK 7).
func TestCountReminderLedger(t *testing.T) {
	e := newEnv(t, "2026-03-02")
	k := e.box("K1", store.CashLedger, "2026-03-02")
	e.countBox(k, "2026-03-02")
	steps := []struct {
		day  string
		want []string
	}{
		{"2026-04-01", nil},
		{"2026-04-02", []string{"finanzen-count-" + k + "-ledger-2026-04-02-vorstand"}},
		{"2026-04-02", nil},
		{"2026-04-03", nil},
		{"2026-05-02", nil},
		{"2026-05-03", []string{"finanzen-count-" + k + "-ledger-2026-05-03-vorstand"}},
	}
	seen := 0
	for _, s := range steps {
		e.setDay(s.day)
		e.run()
		got := keys(e.reminders()[seen:])
		seen = len(e.reminders())
		if strings.Join(got, ",") != strings.Join(s.want, ",") {
			t.Fatalf("%s: %v, want %v", s.day, got, s.want)
		}
	}
	n := e.reminders()[0]
	if n.To.Role != "vorstand" || n.Importance != "normal" || n.Title["de"] != "Barkasse zählen: K1 Kasse K1" || n.Title["en"] != "Count cash box: K1 Kasse K1" ||
		n.Text["de"] != "Die Kasse wurde seit 31 Tagen nicht gezählt. Bitte zählen und die Zählung in der Vereinskasse speichern." ||
		n.Text["en"] != "The cash box has not been counted for 31 days. Please count it and save the count in the club treasury." {
		t.Fatalf("%+v", n)
	}
	if d := e.reminders()[1].Text["de"]; !strings.Contains(d, "seit 62 Tagen") {
		t.Fatal(d)
	}
}

// TestCountReminderLedgerStart: without a count the first day with
// entries counts, or January 1st with an opening balance; an empty box
// without entries is never reminded (AK 7).
func TestCountReminderLedgerStart(t *testing.T) {
	e := newEnv(t, "2026-01-10")
	booked := e.box("K1", store.CashLedger, "2026-01-10")
	opened := e.box("K2", store.CashLedger, "")
	if _, err := e.store.SetOpening(context.Background(), opened, 2026, 5000, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	e.box("K3", store.CashLedger, "")
	e.setDay("2026-02-01")
	e.run()
	if got := keys(e.reminders()); strings.Join(got, ",") != "finanzen-count-"+opened+"-ledger-2026-02-01-vorstand" {
		t.Fatal(got)
	}
	e.setDay("2026-02-10")
	e.run()
	if got := keys(e.reminders()); len(got) != 2 || got[1] != "finanzen-count-"+booked+"-ledger-2026-02-10-vorstand" {
		t.Fatal(got)
	}
}

// TestCountReminderTill: entries on a day of an open till without a
// count give one reminder on the next day; a count on that day prevents
// it; an empty and an inactive box get none (AK 8).
func TestCountReminderTill(t *testing.T) {
	e := newEnv(t, "2026-06-13")
	open := e.box("F1", store.CashOpenTill, "2026-06-13")
	counted := e.box("F2", store.CashOpenTill, "2026-06-13")
	e.countBox(counted, "2026-06-13")
	e.box("F3", store.CashOpenTill, "")
	inactive := e.box("F4", store.CashOpenTill, "2026-06-13")
	if _, err := e.store.PatchAccount(context.Background(), inactive, store.AccountPatch{Active: store.Opt[bool]{Set: true, Value: ptr(false)}}, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	e.run()
	if got := e.reminders(); len(got) != 0 {
		t.Fatalf("same day: %v", keys(got))
	}
	for range 2 {
		e.setDay("2026-06-14")
		e.run()
	}
	got := e.reminders()
	if len(got) != 1 || got[0].Key != "finanzen-count-"+open+"-till-2026-06-13-vorstand" ||
		got[0].Text["de"] != "Am 13.06.2026 wurde in der Kasse gebucht, aber nicht gezählt. Bitte die Zählung für diesen Tag in der Vereinskasse nachholen." ||
		got[0].Text["en"] != "There are entries in the cash box on 2026-06-13, but no count. Please catch up the count for that day in the club treasury." {
		t.Fatalf("%+v", got)
	}
	// Counted later, then booked again: the next uncounted day.
	e.setDay("2026-06-21")
	e.countBox(open, "2026-06-14")
	e.transfer(open, "2026-06-14")
	e.transfer(open, "2026-06-20")
	e.run()
	if got := keys(e.reminders()); len(got) != 2 || got[1] != "finanzen-count-"+open+"-till-2026-06-20-vorstand" {
		t.Fatal(got)
	}
}

// TestCountReminderYearEnd: from December 27th exactly one reminder per
// cash box with a balance and year, none for a box with balance 0 or one
// counted on December 31st (AK 9).
func TestCountReminderYearEnd(t *testing.T) {
	e := newEnv(t, "2026-12-01")
	full := e.box("K1", store.CashLedger, "2026-12-01")
	e.box("K2", store.CashLedger, "")
	yearEnd := func() []string {
		var out []string
		for _, k := range keys(e.reminders()) {
			if strings.Contains(k, "-year_end-") {
				out = append(out, k)
			}
		}
		return out
	}
	for _, day := range []string{"2026-12-26", "2026-12-27", "2026-12-28", "2026-12-31"} {
		e.setDay(day)
		e.run()
	}
	got := yearEnd()
	if len(got) != 1 || got[0] != "finanzen-count-"+full+"-year_end-2026-12-31-vorstand" {
		t.Fatal(got)
	}
	var n fakecore.Notification
	for _, r := range e.reminders() {
		if r.Key == got[0] {
			n = r
		}
	}
	if n.Text["de"] != "Bitte bis 31.12. zählen: Für den Jahresabschluss muss jede Kasse mit Bestand am 31.12.2026 gezählt sein." {
		t.Fatal(n.Text)
	}

	e = newEnv(t, "2026-12-01")
	k := e.box("K1", store.CashLedger, "2026-12-01")
	e.setDay("2026-12-31")
	e.countBox(k, "2026-12-31")
	e.run()
	if got := yearEnd(); len(got) != 0 {
		t.Fatal(got)
	}
}

// TestCountReminderMidnight: the day of a run is the day in Berlin. At
// 22:30 UTC on December 26th it is still the 26th there (no year-end
// reminder), at 23:30 UTC it is December 27th (the reminder comes).
func TestCountReminderMidnight(t *testing.T) {
	e := newEnv(t, "2026-12-01")
	k := e.box("K1", store.CashLedger, "2026-12-01")
	want := "finanzen-count-" + k + "-year_end-2026-12-31-vorstand"
	for _, tc := range []struct {
		now  time.Time
		want []string
	}{
		{time.Date(2026, 12, 26, 22, 30, 0, 0, time.UTC), nil},
		{time.Date(2026, 12, 26, 23, 30, 0, 0, time.UTC), []string{want}},
	} {
		e.now = tc.now
		e.run()
		var got []string
		for _, key := range keys(e.reminders()) {
			if strings.Contains(key, "-year_end-") {
				got = append(got, key)
			}
		}
		if strings.Join(got, ",") != strings.Join(tc.want, ",") {
			t.Fatalf("%s: %v", tc.now, got)
		}
	}
}

// TestCountReminderRecipients: notify_role and the two roles of the sub
// cash box get it; an answer other than 202 for one role leaves no row,
// and the next run sends again under the same keys; titles, texts, keys
// and logs hold no amount and no person (AK 10).
func TestCountReminderRecipients(t *testing.T) {
	e := newEnv(t, "2026-06-13")
	k := e.box("F1", store.CashOpenTill, "2026-06-13")
	if _, _, err := e.store.SetSubCash(context.Background(), k, []string{"kasse-fest", "jugend"}, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	e.setDay("2026-06-14")
	e.core.SetNotifyStatusFor("jugend", http.StatusServiceUnavailable)
	e.run()
	first := keys(e.reminders())
	if n := e.count(`SELECT count(*) FROM count_reminders`); n != 0 {
		t.Fatalf("%d rows after a refusal", n)
	}
	e.core.SetNotifyStatusFor("jugend", -1)
	e.run()
	all := e.reminders()
	again := keys(all[len(first):])
	want := []string{"vorstand", "jugend", "kasse-fest"}
	if len(again) != 3 {
		t.Fatalf("%v", again)
	}
	for _, role := range want {
		key := "finanzen-count-" + k + "-till-2026-06-13-" + role
		found := false
		for j, got := range again {
			if got == key && all[len(first)+j].To.Role == role {
				found = true
			}
		}
		if !found {
			t.Errorf("no reminder to %s: %v", role, again)
		}
	}
	for i, key := range first {
		if key != again[i] {
			t.Errorf("key %q, then %q", key, again[i])
		}
	}
	if n := e.count(`SELECT count(*) FROM count_reminders WHERE occasion = 'TILL' AND due_on = '2026-06-13'`); n != 1 {
		t.Fatalf("%d rows", n)
	}
	e.run()
	if len(e.reminders()) != len(all) {
		t.Fatal("sent again after every role took it")
	}
	for _, n := range all {
		fields := n.Key + n.Title["de"] + n.Title["en"] + n.Text["de"] + n.Text["en"]
		for _, secret := range []string{"sub-", "10000", "100,00", "Hilde", "€"} {
			if strings.Contains(fields, secret) {
				t.Errorf("%q in %q", secret, fields)
			}
		}
	}
	logs := e.logs.String()
	for _, secret := range []string{k, "F1", "Kasse", "jugend", "kasse-fest", "vorstand", "finanzen-count", "sub-"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q", secret)
		}
	}
	if !strings.Contains(logs, `"msg":"finanzen: count reminders","sent":1,"failed":0`) {
		t.Fatalf("log: %s", logs)
	}
}

// TestCountReminderQuiet: without a sender nothing is sent or remembered.
func TestCountReminderQuiet(t *testing.T) {
	e := newEnv(t, "2026-06-13")
	e.box("F1", store.CashOpenTill, "2026-06-13")
	e.setDay("2026-06-14")
	Run(context.Background(), e.store, nil, nil, e.log)
	if len(e.core.Notifications()) != 0 || e.count(`SELECT count(*) FROM count_reminders`) != 0 {
		t.Fatal("sent without sender")
	}
}

// TestCountReminderPurge: the run deletes rows of count_reminders older
// than one year, not younger ones (AK 11).
func TestCountReminderPurge(t *testing.T) {
	e := newEnv(t, "2026-06-13")
	k := e.box("F1", store.CashOpenTill, "2026-06-13")
	e.setDay("2026-06-14")
	e.run()
	if n := e.count(`SELECT count(*) FROM count_reminders`); n != 1 {
		t.Fatal(n)
	}
	e.countBox(k, "2026-06-14")
	e.setDay("2027-06-14")
	e.run()
	if n := e.count(`SELECT count(*) FROM count_reminders WHERE account_id = '` + k + `' AND due_on = '2026-06-13'`); n != 1 {
		t.Fatal("purged early")
	}
	e.setDay("2027-06-15")
	e.run()
	if n := e.count(`SELECT count(*) FROM count_reminders WHERE due_on = '2026-06-13'`); n != 0 {
		t.Fatal("not purged")
	}
}

// TestCountReminderCoreDown: without an answer of the core the run stops
// after the first call, remembers nothing, and the next run sends every
// reminder.
func TestCountReminderCoreDown(t *testing.T) {
	e := newEnv(t, "2026-06-13")
	e.box("F1", store.CashOpenTill, "2026-06-13")
	e.box("F2", store.CashOpenTill, "2026-06-13")
	e.setDay("2026-06-14")
	down := notify.New(notify.Config{CoreURL: "http://127.0.0.1:1", ClientID: "finanzen", ClientSecret: "secret", Client: &http.Client{Timeout: time.Second}})
	Run(context.Background(), e.store, down, nil, e.log)
	if n := e.count(`SELECT count(*) FROM count_reminders`); n != 0 {
		t.Fatalf("%d rows without the core", n)
	}
	if !strings.Contains(e.logs.String(), `"msg":"finanzen: count reminders","sent":0,"failed":2`) || strings.Count(e.logs.String(), "count reminder not sent") != 1 {
		t.Fatalf("log: %s", e.logs.String())
	}
	e.run()
	if got := e.reminders(); len(got) != 2 || e.count(`SELECT count(*) FROM count_reminders`) != 2 {
		t.Fatalf("%v", keys(got))
	}
}
