package daily

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/modules/spenden/internal/fakecore"
	"vereinos.org/vereinos/modules/spenden/internal/notify"
	"vereinos.org/vereinos/modules/spenden/internal/store"
	"vereinos.org/vereinos/modules/spenden/internal/store/storetest"
	"vereinos.org/vereinos/sdk/vosdatakey"
)

type env struct {
	t     *testing.T
	core  *fakecore.Core
	store *store.Store
	now   time.Time
	send  *notify.Sender
	logs  bytes.Buffer
	log   *slog.Logger
}

func newEnv(t *testing.T, now string) *env {
	t.Helper()
	e := &env{t: t, core: fakecore.New(t, "https://verein.example", "spenden", "secret")}
	e.setNow(now)
	st, err := store.Open(context.Background(), storetest.Migrated(t, filepath.Join(t.TempDir(), "spenden.db")), store.Options{Now: func() time.Time { return e.now }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	e.store = st
	e.send = notify.New(notify.Config{CoreURL: e.core.URL(), ClientID: "spenden", ClientSecret: "secret", Client: &http.Client{Timeout: 5 * time.Second}})
	e.log = slog.New(slog.NewJSONHandler(&e.logs, nil))
	return e
}

// setNow sets the clock to noon of day in Berlin.
func (e *env) setNow(day string) {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		e.t.Fatal(err)
	}
	e.now = d.Add(11 * time.Hour)
}

func (e *env) run() { Run(context.Background(), e.store, e.send, e.log) }

func (e *env) noticeKey() string {
	k, err := e.store.NoticeKey(context.Background())
	if err != nil {
		e.t.Fatal(err)
	}
	return k
}

func TestNotification(t *testing.T) {
	e := newEnv(t, "2025-09-14")
	ctx := context.Background()
	if _, err := e.store.PutSettings(ctx, store.SettingsInput{ClubName: ptr("SV Grün-Weiß"), ClubAddress: &store.ClubAddress{Street: "Weg 1", Postcode: "09111", City: "Chemnitz"},
		TaxOffice: ptr("Chemnitz-Süd"), TaxNumber: ptr("214/123/45678"), SignerName: ptr("Erika Muster"), NotifyRole: ptr("kassenwart")}, "sub-admin"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.CreateExemption(ctx, store.ExemptionInput{Kind: "FREISTELLUNG", Office: "Chemnitz-Süd", IssuedOn: "2021-03-15",
		Purposes: []string{"Förderung des Sports"}}, "sub-admin"); err != nil {
		t.Fatal(err)
	}
	e.run()
	if n := len(e.core.Notifications()); n != 0 {
		t.Fatalf("ok sent %d", n)
	}
	// Expiring: exactly one call.
	e.setNow("2025-09-15")
	e.run()
	got := e.core.Notifications()
	if len(got) != 1 {
		t.Fatalf("expiring sent %d", len(got))
	}
	n := got[0]
	if n.Kind != "spenden.exemption" || n.To.Role != "kassenwart" || n.To.Subject != "" || n.Key != "spenden-exemption-expiring-2026-03-15" ||
		n.Importance != "normal" || n.Title["de"] == "" || n.Title["en"] == "" || n.URL != "" {
		t.Fatalf("%+v", n)
	}
	for _, secret := range []string{"sub-admin", "Grün-Weiß", "Erika", "214/123", "Förderung"} {
		if strings.Contains(e.core.RawNotifications()[0], secret) {
			t.Errorf("notification holds %q", secret)
		}
	}
	if e.noticeKey() != n.Key {
		t.Fatalf("notice_key %q", e.noticeKey())
	}
	// A second run, also a day later, sends nothing.
	e.run()
	e.setNow("2026-03-15")
	e.run()
	if n := len(e.core.Notifications()); n != 1 {
		t.Fatalf("second run sent, %d in all", n)
	}
	// Expired: once, high.
	e.setNow("2026-03-16")
	e.run()
	e.run()
	got = e.core.Notifications()
	if len(got) != 2 || got[1].Importance != "high" || got[1].Key != "spenden-exemption-expired-2026-03-15" || got[1].To.Role != "kassenwart" {
		t.Fatalf("%+v", got)
	}
	logs := e.logs.String()
	for _, secret := range []string{"sub-admin", "kassenwart", "Grün-Weiß", "Erika", "214/123", "spenden-exemption-"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q: %s", secret, logs)
		}
	}
	if strings.Count(logs, "exemption notification sent") != 2 || !strings.Contains(logs, `"status":202`) {
		t.Fatalf("log %s", logs)
	}
}

// TestNotificationRetried: after 5xx notice_key stays, and the next run
// sends again with the same key.
func TestNotificationRetried(t *testing.T) {
	e := newEnv(t, "2026-07-01")
	ctx := context.Background()
	if _, err := e.store.CreateExemption(ctx, store.ExemptionInput{Kind: "FESTSTELLUNG_60A", Office: "Chemnitz-Süd", IssuedOn: "2023-05-10",
		Purposes: []string{"Sport"}}, ""); err != nil {
		t.Fatal(err)
	}
	e.core.SetNotifyStatus(http.StatusInternalServerError)
	e.run()
	if e.noticeKey() != "" || len(e.core.Notifications()) != 1 {
		t.Fatalf("notice_key %q after 5xx", e.noticeKey())
	}
	if !strings.Contains(e.logs.String(), `"status":500`) {
		t.Fatalf("log %s", e.logs.String())
	}
	e.core.SetNotifyStatus(0)
	e.run()
	got := e.core.Notifications()
	if len(got) != 2 || got[1].Key != got[0].Key || got[1].To.Role != "vorstand" || e.noticeKey() != "spenden-exemption-expiring-2026-12-31" {
		t.Fatalf("%+v %q", got, e.noticeKey())
	}
	// Without sending configured nothing goes and nothing is remembered.
	e.setNow("2027-01-01")
	Run(ctx, e.store, nil, e.log)
	if len(e.core.Notifications()) != 2 || e.noticeKey() != "spenden-exemption-expiring-2026-12-31" {
		t.Fatal("sent without a sender")
	}
}

func TestMissingSendsNothing(t *testing.T) {
	e := newEnv(t, "2026-07-01")
	e.run()
	if len(e.core.Notifications()) != 0 || e.noticeKey() != "" {
		t.Fatal("sent without a notice")
	}
}

func TestLoop(t *testing.T) {
	e := newEnv(t, "2026-07-01")
	ctx, cancel := context.WithCancel(context.Background())
	tick := make(chan time.Time)
	done := make(chan struct{})
	go func() { Loop(ctx, e.store, e.send, e.log, tick); close(done) }()
	tick <- time.Now()
	cancel()
	<-done
}

func ptr(s string) *string { return &s }

// TestPurgeDonations: the run deletes donations and donors past their
// period and logs counts only (AK 10).
func TestPurgeDonations(t *testing.T) {
	e := newEnv(t, "2016-03-01")
	no := false
	member := "memberA" + strings.Repeat("_", 36)
	if _, err := e.store.AddDonations(context.Background(), []store.NewDonation{{Donor: store.DonorInput{Member: member},
		ReceivedOn: time.Date(2015, 6, 30, 0, 0, 0, 0, time.UTC), AmountCents: 7654321, Method: "CASH", Consideration: &no,
		MemberObligation: &no, Source: store.SourceManual}}, "sub-k"); err != nil {
		t.Fatal(err)
	}
	e.setNow("2023-12-31")
	e.run()
	if strings.Contains(e.logs.String(), "donations purged") {
		t.Fatalf("purged on the last day:\n%s", e.logs.String())
	}
	e.setNow("2024-01-01")
	e.run()
	logs := e.logs.String()
	if !strings.Contains(logs, `"msg":"spenden: donations purged","donations":1,"donors":1`) {
		t.Fatalf("log:\n%s", logs)
	}
	for _, secret := range []string{member, "memberA", "7654321", "sub-k"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q", secret)
		}
	}
}

// TestPurgeImports: an import stays while a donation names it and goes
// with the last one (S1c, AK 12); the entry of the ledger feed goes
// after its own period (S7-i AK 11).
func TestPurgeImports(t *testing.T) {
	e := newEnv(t, "2016-03-01")
	no := false
	ctx := context.Background()
	digest := strings.Repeat("ab", 32)
	if _, err := e.store.ImportDonations(ctx, store.Import{FileSHA256: digest}, []store.NewDonation{{Donor: store.DonorInput{Member: "memberA" + strings.Repeat("_", 36)},
		ReceivedOn: time.Date(2015, 6, 30, 0, 0, 0, 0, time.UTC), AmountCents: 100, Method: "CASH", Consideration: &no,
		MemberObligation: &no}}, "sub-k"); err != nil {
		t.Fatal(err)
	}
	feed := func() int {
		t.Helper()
		p, err := e.store.Ledger(ctx, 0, 200)
		if err != nil {
			t.Fatal(err)
		}
		return len(p.Entries)
	}
	if feed() != 1 {
		t.Fatal("no entry in the ledger feed")
	}
	e.setNow("2023-12-31")
	e.run()
	if err := e.store.FindImport(ctx, digest); err == nil {
		t.Fatal("import purged while its donation is kept")
	}
	if feed() != 1 {
		t.Fatal("ledger entry purged on its last day")
	}
	e.setNow("2024-01-01")
	e.run()
	if err := e.store.FindImport(ctx, digest); err != nil {
		t.Fatalf("import kept: %v", err)
	}
	if feed() != 0 {
		t.Fatal("ledger entry kept after its period")
	}
	if !strings.Contains(e.logs.String(), `"msg":"spenden: ledger feed purged","entries":1`) {
		t.Fatalf("log:\n%s", e.logs.String())
	}
	if !strings.Contains(e.logs.String(), `"msg":"spenden: imports purged","imports":1`) || strings.Contains(e.logs.String(), digest) {
		t.Fatalf("log:\n%s", e.logs.String())
	}
}

// TestPurgeReceipts: after its period the run deletes a receipt with its
// item and print and a simplified proof before the donations and the
// donor, without a trigger stopping it (S2a AK 10, S2b AK 12).
func TestPurgeReceipts(t *testing.T) {
	ctx := context.Background()
	e := &env{t: t}
	e.setNow("2015-06-30")
	k, err := vosdatakey.New(bytes.Repeat([]byte{1}, vosdatakey.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(ctx, storetest.Migrated(t, filepath.Join(t.TempDir(), "spenden.db")), store.Options{Key: k, Now: func() time.Time { return e.now }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	e.store = st
	e.log = slog.New(slog.NewJSONHandler(&e.logs, nil))
	name, office, tax, yes, no, period := "TSV", "Chemnitz-Süd", "1/2/3", true, false, 2013
	if _, err := st.PutSettings(ctx, store.SettingsInput{ClubName: &name, ClubAddress: &store.ClubAddress{Street: "S 1", Postcode: "1", City: "C"},
		TaxOffice: &office, TaxNumber: &tax, FeeClause: &yes}, "sub-k"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ConfirmBackup(ctx, "sub-k"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateExemption(ctx, store.ExemptionInput{Kind: "FREISTELLUNG", Office: office, IssuedOn: "2014-03-15", PeriodTo: &period,
		Purposes: []string{"des Sports"}}, "sub-k"); err != nil {
		t.Fatal(err)
	}
	gift := store.NewDonation{Donor: store.DonorInput{Member: "memberA" + strings.Repeat("_", 36)},
		ReceivedOn: time.Date(2015, 6, 30, 0, 0, 0, 0, time.UTC), AmountCents: 100, Method: "TRANSFER", Consideration: &no,
		MemberObligation: &no, Source: store.SourceManual}
	added, err := st.AddDonations(ctx, []store.NewDonation{gift, gift}, "sub-k")
	if err != nil {
		t.Fatal(err)
	}
	r, _, err := st.IssueReceipt(ctx, store.IssueInput{Kind: store.SingleMoney, DonationIDs: []string{added[0].ID},
		Recipient: store.Recipient{Name: "Hilde", Address: store.Address{Street: "Weg 1", Postcode: "09111", City: "Chemnitz"}},
		Source:    store.AddressManual, Printed: true}, func(store.Numbered) ([]byte, error) { return []byte("<p>x</p>"), nil }, "sub-k")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.IssueProof(ctx, added[1].ID, "Hilde", func(store.ProofPage) ([]byte, error) { return []byte("<p>y</p>"), nil }, "sub-k"); err != nil {
		t.Fatal(err)
	}
	e.setNow("2025-12-31")
	Run(ctx, st, nil, e.log)
	if strings.Contains(e.logs.String(), "receipts purged") || strings.Contains(e.logs.String(), "donations purged") {
		t.Fatalf("purged on the last day:\n%s", e.logs.String())
	}
	e.setNow("2026-01-01")
	Run(ctx, st, nil, e.log)
	logs := e.logs.String()
	for _, want := range []string{`"msg":"spenden: receipts purged","receipts":1,"number_floors":0`,
		`"msg":"spenden: simplified proofs purged","simple_proofs":1`, `"msg":"spenden: donations purged","donations":2,"donors":1`} {
		if !strings.Contains(logs, want) {
			t.Errorf("log lacks %s:\n%s", want, logs)
		}
	}
	if strings.Contains(logs, "failed") || strings.Contains(logs, r.Number) {
		t.Fatalf("log:\n%s", logs)
	}
}
