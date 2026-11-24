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

	"codeberg.org/oerm/vereinos/modules/spenden/internal/fakecore"
	"codeberg.org/oerm/vereinos/modules/spenden/internal/notify"
	"codeberg.org/oerm/vereinos/modules/spenden/internal/store"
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
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "spenden.db"), store.Options{Now: func() time.Time { return e.now }})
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
	if _, err := e.store.PutSettings(ctx, store.SettingsInput{ClubName: ptr("SV Grün-Weiß"), ClubAddress: &store.Address{Street: "Weg 1", Postcode: "09111", City: "Chemnitz"},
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
