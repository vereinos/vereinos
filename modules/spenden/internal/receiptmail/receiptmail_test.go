package receiptmail

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"vereinos.org/vereinos/modules/spenden/internal/coredir"
	"vereinos.org/vereinos/modules/spenden/internal/exemption"
	"vereinos.org/vereinos/modules/spenden/internal/fakecore"
	"vereinos.org/vereinos/modules/spenden/internal/store"
	"vereinos.org/vereinos/modules/spenden/internal/store/storetest"
	"vereinos.org/vereinos/sdk/vosdatakey"
)

const (
	moduleID  = "spenden"
	secret    = "client-secret-for-tests"
	moduleURL = "https://spenden-k7m2qx9a.verein.example"
)

func pseudo(name string) string { return name + strings.Repeat("_", 43-len(name)) }

var (
	withAccount = pseudo("withAccount")
	noAccount   = pseudo("noAccount")
)

type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// env is a store with club data, a notice and member_mail on, a fake core
// whose register has withAccount (with an account) and noAccount
// (without), and a worker on both.
type env struct {
	t     *testing.T
	st    *store.Store
	core  *fakecore.Core
	w     *Worker
	logs  *logBuffer
	now   time.Time
	cents int64
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, now: time.Date(2026, 12, 10, 11, 0, 0, 0, time.UTC), cents: 1000}
	k, err := vosdatakey.New(bytes.Repeat([]byte{1}, vosdatakey.KeySize))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	e.st, err = store.Open(ctx, storetest.Migrated(t, filepath.Join(t.TempDir(), "spenden.db")), store.Options{Key: k, Now: func() time.Time { return e.now }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.st.Close() })
	name, office, tax, on := "SV Grün-Weiß", "Chemnitz-Süd", "214/123/45678", true
	if _, err := e.st.PutSettings(ctx, store.SettingsInput{ClubName: &name, TaxOffice: &office, TaxNumber: &tax, FeeClause: &on, MemberMail: &on,
		ClubAddress: &store.ClubAddress{Street: "Sportweg 1", Postcode: "09111", City: "Chemnitz"}}, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.ConfirmBackup(ctx, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	year := 2025
	if _, err := e.st.CreateExemption(ctx, store.ExemptionInput{Kind: exemption.Freistellung, Office: office, IssuedOn: "2025-03-15",
		PeriodTo: &year, Purposes: []string{"des Sports"}}, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	e.core = fakecore.New(t, "https://verein.example", moduleID, secret)
	e.core.SetMembers(1000, withAccount, noAccount)
	e.core.SetNoAccount(noAccount)
	client := &http.Client{Timeout: 5 * time.Second}
	e.logs = &logBuffer{}
	e.w = &Worker{
		Store: e.st,
		Directory: coredir.New(coredir.Config{CoreURL: e.core.URL(), ClientID: moduleID, ClientSecret: secret, Client: client,
			Now: func() time.Time { return e.now }}),
		Mailer:    New(Config{CoreURL: e.core.URL(), ClientID: moduleID, ClientSecret: secret, Client: client}),
		ModuleURL: moduleURL,
		Log:       slog.New(slog.NewJSONHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	}
	return e
}

// issue gives a donation of member (or of an external donor for "") and
// issues its receipt; each has another amount.
func (e *env) issue(member string) store.Receipt {
	e.t.Helper()
	ctx := context.Background()
	no := false
	e.cents++
	d := store.NewDonation{Donor: store.DonorInput{Member: member}, ReceivedOn: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), AmountCents: e.cents,
		Method: "TRANSFER", Consideration: &no, MemberObligation: &no, Source: store.SourceManual}
	if member == "" {
		d.Donor = store.DonorInput{External: &store.ExternalDonor{Name: "Erika Extern",
			Address: &store.Address{Street: "Weg 1", Postcode: "09111", City: "Chemnitz"}}}
		d.MemberObligation = nil
	}
	added, err := e.st.AddDonations(ctx, []store.NewDonation{d}, "sub-k")
	if err != nil {
		e.t.Fatal(err)
	}
	r, _, err := e.st.IssueReceipt(ctx, store.IssueInput{Kind: store.SingleMoney, DonationIDs: []string{added[0].ID},
		Recipient: store.Recipient{Name: "Hilde Spenderin", Address: store.Address{Street: "Lindenallee 7", Postcode: "09112", City: "Chemnitz"}},
		Source:    store.AddressManual}, func(n store.Numbered) ([]byte, error) { return []byte("<p>" + n.Number + "</p>"), nil }, "sub-k")
	if err != nil {
		e.t.Fatal(err)
	}
	return r
}

// state is the mail_state of the receipt r in the export of member.
func (e *env) state(member string, r store.Receipt) string {
	e.t.Helper()
	exp, err := e.st.ExportMember(context.Background(), member)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, x := range exp.Receipts {
		if x.ID == r.ID {
			if x.MailState == nil {
				return ""
			}
			return *x.MailState
		}
	}
	e.t.Fatalf("receipt %s not exported", r.Number)
	return ""
}

// pending returns the pending row of r, also one not due yet.
func (e *env) pending(r store.Receipt) (store.PendingMail, bool) {
	e.t.Helper()
	saved := e.now
	e.now = e.now.Add(48 * time.Hour)
	defer func() { e.now = saved }()
	list, err := e.st.PendingMails(context.Background(), 1000)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, p := range list {
		if p.ReceiptID == r.ID {
			return p, true
		}
	}
	return store.PendingMail{}, false
}

// noSecrets fails if the log holds a pseudonym, a receipt ID or a key
// (S5-ii AK 11).
func (e *env) noSecrets(receipts ...store.Receipt) {
	e.t.Helper()
	logs := e.logs.String()
	secrets := []string{withAccount, noAccount, "receipt-ready/", moduleURL}
	for _, r := range receipts {
		secrets = append(secrets, r.ID, r.Number)
	}
	for _, s := range secrets {
		if strings.Contains(logs, s) {
			e.t.Errorf("log holds %q", s)
		}
	}
}

// TestText: subject and text in German and English word for word, with
// the link and without number, amount, name or HTML (S5-ii AK 7).
func TestText(t *testing.T) {
	wantSubject := map[string]string{"de": "Deine Zuwendungsbestätigung liegt bereit", "en": "Your donation receipt is ready"}
	wantText := map[string]string{
		"de": "Hallo,\n\nder Verein hat dir eine Zuwendungsbestätigung ausgestellt.\n\nEine Abschrift für deine Unterlagen findest du nach der Anmeldung unter „Meine Spenden“:\nhttps://spenden-k7m2qx9a.verein.example/mine\n\nDas unterschriebene Original bekommst du vom Verein.",
		"en": "Hello,\n\nthe club has issued a donation receipt for you.\n\nAfter signing in, you can view a copy for your records under “My donations”:\nhttps://spenden-k7m2qx9a.verein.example/mine\n\nThe club will give you the signed original.",
	}
	subject, text := Subject(), Text(moduleURL)
	for _, lang := range []string{"de", "en"} {
		if subject[lang] != wantSubject[lang] {
			t.Errorf("%s subject %q", lang, subject[lang])
		}
		if text[lang] != wantText[lang] {
			t.Errorf("%s text %q", lang, text[lang])
		}
	}
	if len(subject) != 2 || len(text) != 2 {
		t.Fatalf("languages %v %v", subject, text)
	}

	e := newEnv(t)
	r := e.issue(withAccount)
	e.w.Run(context.Background())
	mails := e.core.Mails()
	if len(mails) != 1 {
		t.Fatalf("%d mails", len(mails))
	}
	m := mails[0]
	for _, lang := range []string{"de", "en"} {
		body := m.Subject[lang] + "\n" + m.Text[lang]
		if !strings.Contains(body, moduleURL+"/mine\n") {
			t.Errorf("%s: no link", lang)
		}
		for _, bad := range []string{r.Number, "1001", "10,01", "10.01", "Hilde", "Spenderin", "Lindenallee", "Vorname", "Nachname", "M-4711", "<", ">"} {
			if strings.Contains(body, bad) {
				t.Errorf("%s holds %q", lang, bad)
			}
		}
	}
}

// TestRun: a member with an account gets one call with kind and key, then
// QUEUED and RECEIPT_MAIL_QUEUED; one without an account, one no longer
// in the register and a revoked receipt get none; an external donor has
// no row (S5-ii AK 3, 4).
func TestRun(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	gone := pseudo("gone")
	sent := e.issue(withAccount)
	without := e.issue(noAccount)
	left := e.issue(gone)
	revoked := e.issue(withAccount)
	external := e.issue("")
	if _, err := e.st.RevokeReceipt(ctx, revoked.ID, "Fehler", "sub-k"); err != nil {
		t.Fatal(err)
	}
	if _, ok := e.pending(external); ok {
		t.Fatal("external donor has a row")
	}
	c := e.w.Run(ctx)
	if c != (Counts{Queued: 1, Skipped: 2}) {
		t.Fatalf("%+v", c)
	}
	mails := e.core.Mails()
	if len(mails) != 1 || mails[0].Kind != "spenden.receipt-ready" || mails[0].Key != "receipt-ready/"+sent.ID || mails[0].To.Member != withAccount {
		t.Fatalf("%+v", mails)
	}
	for _, tc := range []struct {
		member string
		r      store.Receipt
		want   string
	}{
		{withAccount, sent, store.MailQueued},
		{noAccount, without, store.MailSkipped},
		{gone, left, store.MailSkipped},
		{withAccount, revoked, store.MailSkipped},
	} {
		if got := e.state(tc.member, tc.r); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.r.Number, got, tc.want)
		}
	}
	if c := e.w.Run(ctx); c != (Counts{}) || len(e.core.Mails()) != 1 {
		t.Fatalf("second tick %+v", c)
	}
	if !strings.Contains(e.logs.String(), `"queued":1,"skipped":2`) {
		t.Fatalf("log %s", e.logs.String())
	}
	e.noSecrets(sent, without, left, revoked, external)
}

// TestCrashAfterAccept: a worker stopped after the 202 and before the
// commit sends the same key again; the core counts one key (S5-ii AK 5).
func TestCrashAfterAccept(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	r := e.issue(withAccount)
	e.w.accepted = func() bool { return false }
	if c := e.w.Run(ctx); c != (Counts{}) {
		t.Fatalf("%+v", c)
	}
	if got := e.state(withAccount, r); got != store.MailPending {
		t.Fatalf("after the crash: %s", got)
	}
	e.w.accepted = nil
	if c := e.w.Run(ctx); c.Queued != 1 {
		t.Fatalf("%+v", c)
	}
	keys := e.core.MailKeys()
	if len(keys) != 1 || keys["receipt-ready/"+r.ID] != 2 {
		t.Fatalf("keys %v", keys)
	}
	if got := e.state(withAccount, r); got != store.MailQueued {
		t.Fatal(got)
	}
	e.noSecrets(r)
}

// TestBackoff: 429, 503 and no network keep the row PENDING with a
// growing not_before; after MaxAttempts it fails as unavailable. A 4xx
// fails at once with its code (S5-ii AK 6).
func TestBackoff(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		down   bool
	}{
		{"rate limited", http.StatusTooManyRequests, false},
		{"unavailable", http.StatusServiceUnavailable, false},
		{"no network", 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			e := newEnv(t)
			r := e.issue(withAccount)
			if tc.down {
				dead := httptest.NewServer(http.NotFoundHandler())
				dead.Close()
				e.w.Mailer = New(Config{CoreURL: dead.URL, ClientID: moduleID, ClientSecret: secret, Client: &http.Client{Timeout: time.Second}})
			}
			e.core.SetMailStatus(tc.status)
			start := e.now
			var last time.Duration
			for i := 1; i < MaxAttempts; i++ {
				if c := e.w.Run(ctx); c.Retried != 1 {
					t.Fatalf("try %d: %+v", i, c)
				}
				p, ok := e.pending(r)
				if !ok || p.Attempts != i {
					t.Fatalf("try %d: %+v %v", i, p, ok)
				}
				wait := Backoff[min(i, len(Backoff))-1]
				if wait < last {
					t.Fatalf("wait shrank %v", wait)
				}
				last = wait
				// Not due before the wait is over.
				e.now = e.now.Add(wait - time.Second)
				if c := e.w.Run(ctx); c != (Counts{}) {
					t.Fatalf("early try %d: %+v", i, c)
				}
				e.now = e.now.Add(time.Second)
			}
			if c := e.w.Run(ctx); c.Failed != 1 {
				t.Fatalf("last try %+v", c)
			}
			if got := e.state(withAccount, r); got != store.MailFailed {
				t.Fatal(got)
			}
			if e.now.Sub(start) < 6*time.Hour {
				t.Fatalf("gave up after %v", e.now.Sub(start))
			}
			e.noSecrets(r)
		})
	}
	for _, status := range []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound} {
		e := newEnv(t)
		r := e.issue(withAccount)
		e.core.SetMailStatus(status)
		if c := e.w.Run(context.Background()); c.Failed != 1 {
			t.Fatalf("%d: %+v", status, c)
		}
		if got := e.state(withAccount, r); got != store.MailFailed {
			t.Fatalf("%d: %s", status, got)
		}
		if !strings.Contains(e.logs.String(), `"status":`+strconv.Itoa(status)) {
			t.Fatal("no status in the log")
		}
		e.noSecrets(r)
	}
}

// TestFailedCode: the codes of a final refusal.
func TestFailedCode(t *testing.T) {
	for status, want := range map[int]string{http.StatusBadRequest: "invalid", http.StatusUnauthorized: "unauthorized",
		http.StatusForbidden: "forbidden", http.StatusNotFound: "not_found", http.StatusRequestEntityTooLarge: "invalid"} {
		if got := refusal(status); got != want {
			t.Errorf("%d: %s", status, got)
		}
	}
}

// TestRegisterDown: without a fresh register the mail waits with backoff
// and the core gets no mail.
func TestRegisterDown(t *testing.T) {
	e := newEnv(t)
	r := e.issue(withAccount)
	e.core.SetRegisterStatus(http.StatusServiceUnavailable)
	if c := e.w.Run(context.Background()); c.Retried != 1 {
		t.Fatalf("%+v", c)
	}
	if p, ok := e.pending(r); !ok || p.Attempts != 1 || len(e.core.Mails()) != 0 {
		t.Fatalf("%+v %v", p, ok)
	}
	e.core.SetRegisterStatus(0)
	e.now = e.now.Add(Backoff[0])
	if c := e.w.Run(context.Background()); c.Queued != 1 {
		t.Fatalf("%+v", c)
	}
	e.noSecrets(r)
}

// TestBatch: one tick sends at most Batch mails (S5-ii AK 6).
func TestBatch(t *testing.T) {
	e := newEnv(t)
	for range 120 {
		e.issue(withAccount)
	}
	if c := e.w.Run(context.Background()); c.Queued != Batch || len(e.core.Mails()) != Batch {
		t.Fatalf("%+v %d", c, len(e.core.Mails()))
	}
	e.w.Run(context.Background())
	e.w.Run(context.Background())
	if n := len(e.core.MailKeys()); n != 120 {
		t.Fatalf("%d keys", n)
	}
	e.noSecrets()
}

// TestNewSender: without core URL, client ID or secret nothing is sent.
func TestNewSender(t *testing.T) {
	client := &http.Client{Timeout: time.Second}
	for _, cfg := range []Config{{ClientID: "a", ClientSecret: "b", Client: client}, {CoreURL: "x", ClientSecret: "b", Client: client},
		{CoreURL: "x", ClientID: "a", Client: client}, {CoreURL: "x", ClientID: "a", ClientSecret: "b"}} {
		if New(cfg) != nil {
			t.Errorf("%+v", cfg)
		}
	}
}

// cancelMailer stands for a core that is still sending when the module
// shuts down: it ends ctx and fails like the cancelled request.
type cancelMailer struct{ cancel context.CancelFunc }

func (m cancelMailer) Send(ctx context.Context, _ Mail) (int, string, error) {
	m.cancel()
	return 0, "", ctx.Err()
}

// panicMailer panics on every mail.
type panicMailer struct{}

func (panicMailer) Send(context.Context, Mail) (int, string, error) { panic("boom") }

// TestShutdown: a mail cut off by shutting down is no try and logs no
// error; the next start sends it with the same key.
func TestShutdown(t *testing.T) {
	e := newEnv(t)
	r := e.issue(withAccount)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e.w.Mailer = cancelMailer{cancel}
	if c := e.w.Run(ctx); c != (Counts{}) {
		t.Fatalf("%+v", c)
	}
	if p, ok := e.pending(r); !ok || p.Attempts != 0 {
		t.Fatalf("%+v %v", p, ok)
	}
	if logs := e.logs.String(); strings.Contains(logs, `"level":"ERROR"`) || strings.Contains(logs, `"level":"WARN"`) {
		t.Fatalf("log: %s", logs)
	}
}

// TestLoopRecovers: a panic in a tick is logged and the loop goes on.
func TestLoopRecovers(t *testing.T) {
	e := newEnv(t)
	e.issue(withAccount)
	e.w.Mailer = panicMailer{}
	ctx, cancel := context.WithCancel(context.Background())
	tick := make(chan time.Time)
	done := make(chan struct{})
	go func() {
		e.w.Loop(ctx, tick)
		close(done)
	}()
	// Each send waits until the loop is back in its select, so the run
	// before it is over.
	tick <- e.now
	tick <- e.now
	cancel()
	<-done
	if n := strings.Count(e.logs.String(), "tick panicked"); n < 2 {
		t.Fatalf("%d panics logged: %s", n, e.logs.String())
	}
	e.noSecrets()
}
