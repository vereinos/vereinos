package invitemail

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/auth"
	"codeberg.org/oerm/vereinos/core/internal/i18n"
	"codeberg.org/oerm/vereinos/core/internal/mail"
)

var update = flag.Bool("update", false, "write the golden files of the invitation mail to testdata")

// Test values only.
const (
	member  = "aaaaaaaa-0000-4000-8000-000000000001"
	address = "erika.test@example.net"
	link    = "https://verein.example.org/einladung#c2VjcmV0LXRva2VuLWZvci10ZXN0cw"
	account = "acc-1"
)

var expires = time.Date(2026, 11, 26, 9, 30, 0, 0, time.UTC)

type fakeAddresses struct {
	addr string
	err  error
}

func (f fakeAddresses) EmailOf(context.Context, string) (string, error) { return f.addr, f.err }

type fakeMailbox struct {
	mu       sync.Mutex
	settings mail.Settings
	getErr   error
	sendErr  error
	sent     []mail.Message
}

func (f *fakeMailbox) Get(context.Context) (mail.Settings, error) { return f.settings, f.getErr }

func (f *fakeMailbox) Send(_ context.Context, m mail.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, m)
	return f.sendErr
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

type fixture struct {
	m     *Mailer
	box   *fakeMailbox
	clock *clock
	logs  *bytes.Buffer
}

func newFixture(t *testing.T, addr fakeAddresses, box *fakeMailbox) *fixture {
	t.Helper()
	f := &fixture{box: box, clock: &clock{t: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)}, logs: &bytes.Buffer{}}
	var err error
	f.m, err = New(Options{Addresses: addr, Mailbox: box,
		ClubName: func(context.Context) (string, error) { return "TSV Musterstadt", nil },
		Now:      f.clock.now, Location: time.UTC,
		Logger: slog.New(slog.NewTextHandler(f.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) send() string {
	return f.m.SendInvite(context.Background(), account, member, link, expires, "de")
}

func TestSendInvite(t *testing.T) {
	failing := &mail.SendError{Code: mail.CodeTimeout}
	for _, tc := range []struct {
		name     string
		addr     fakeAddresses
		box      *fakeMailbox
		want     string
		wantSent int
	}{
		{"sent", fakeAddresses{addr: address}, &fakeMailbox{}, auth.InviteMailSent, 1},
		{"no address", fakeAddresses{}, &fakeMailbox{}, auth.InviteMailNoAddress, 0},
		{"not configured", fakeAddresses{addr: address}, &fakeMailbox{getErr: mail.ErrNotConfigured}, auth.InviteMailNotConfigured, 0},
		{"password missing", fakeAddresses{addr: address}, &fakeMailbox{settings: mail.Settings{Username: "u"}}, auth.InviteMailPasswordMissing, 0},
		{"password missing on send", fakeAddresses{addr: address}, &fakeMailbox{sendErr: mail.ErrPasswordMissing}, auth.InviteMailPasswordMissing, 1},
		{"timeout", fakeAddresses{addr: address}, &fakeMailbox{sendErr: failing}, mail.CodeTimeout, 1},
		{"invalid recipient", fakeAddresses{addr: address}, &fakeMailbox{sendErr: mail.ErrInvalidMessage}, mail.CodeRecipientRejected, 1},
		{"other error", fakeAddresses{addr: address}, &fakeMailbox{sendErr: errors.New("boom")}, mail.CodeFailed, 1},
		{"address error", fakeAddresses{err: errors.New("db down")}, &fakeMailbox{}, mail.CodeFailed, 0},
		{"mailbox error", fakeAddresses{addr: address}, &fakeMailbox{getErr: errors.New("db down")}, mail.CodeFailed, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			box := tc.box
			f := newFixture(t, tc.addr, box)
			if got := f.send(); got != tc.want {
				t.Fatalf("SendInvite = %q, want %q", got, tc.want)
			}
			if len(box.sent) != tc.wantSent {
				t.Fatalf("sent %d mails, want %d", len(box.sent), tc.wantSent)
			}
			if tc.wantSent == 1 && (box.sent[0].To != address || !strings.Contains(box.sent[0].Text, link)) {
				t.Fatalf("mail = %+v", box.sent[0])
			}
			for _, secret := range []string{address, link, "c2VjcmV0"} {
				if strings.Contains(f.logs.String(), secret) {
					t.Fatalf("log names %q: %s", secret, f.logs)
				}
			}
		})
	}
}

func TestInviteMailStatus(t *testing.T) {
	for _, tc := range []struct {
		name    string
		addr    fakeAddresses
		box     *fakeMailbox
		want    string
		wantErr bool
	}{
		{"available", fakeAddresses{addr: address}, &fakeMailbox{}, "", false},
		{"no address", fakeAddresses{}, &fakeMailbox{}, auth.InviteMailNoAddress, false},
		{"not configured", fakeAddresses{addr: address}, &fakeMailbox{getErr: mail.ErrNotConfigured}, auth.InviteMailNotConfigured, false},
		{"password missing", fakeAddresses{addr: address}, &fakeMailbox{settings: mail.Settings{Username: "u"}}, auth.InviteMailPasswordMissing, false},
		{"mailbox error", fakeAddresses{addr: address}, &fakeMailbox{getErr: errors.New("db down")}, "", true},
		{"address error", fakeAddresses{err: errors.New("db down")}, &fakeMailbox{}, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			box := tc.box
			f := newFixture(t, tc.addr, box)
			got, err := f.m.InviteMailStatus(context.Background(), member)
			if (err != nil) != tc.wantErr || got != tc.want {
				t.Fatalf("InviteMailStatus = %q, %v; want %q (error %v)", got, err, tc.want, tc.wantErr)
			}
			if len(box.sent) != 0 {
				t.Fatal("the status sent a mail")
			}
		})
	}
}

func TestRateLimit(t *testing.T) {
	box := &fakeMailbox{}
	f := newFixture(t, fakeAddresses{addr: address}, box)
	for i := range perAccountPerHour {
		if got := f.send(); got != auth.InviteMailSent {
			t.Fatalf("mail %d = %q", i+1, got)
		}
	}
	if got := f.send(); got != auth.InviteMailRateLimited {
		t.Fatalf("mail 31 = %q, want rate_limited", got)
	}
	// AC 10: one token comes back after an hour / 30.
	if d := f.m.InviteRetryAfter(account); d < 119*time.Second || d > 120*time.Second {
		t.Fatalf("retry after = %v", d)
	}
	if d := f.m.InviteRetryAfter("acc-unknown"); d != 0 {
		t.Fatalf("retry after of a fresh account = %v", d)
	}
	if len(box.sent) != perAccountPerHour {
		t.Fatalf("sent %d mails", len(box.sent))
	}
	// Another account still may; after an hour the first one may again.
	if got := f.m.SendInvite(context.Background(), "acc-2", member, link, expires, "de"); got != auth.InviteMailSent {
		t.Fatalf("other account = %q", got)
	}
	f.clock.t = f.clock.t.Add(time.Hour)
	if got := f.send(); got != auth.InviteMailSent {
		t.Fatalf("after an hour = %q", got)
	}
}

func TestRateLimitAll(t *testing.T) {
	box := &fakeMailbox{}
	f := newFixture(t, fakeAddresses{addr: address}, box)
	for i := range allPerHour {
		// Ten accounts of ten mails each stay below the limit per account.
		by := string(rune('a' + i/10))
		if got := f.m.SendInvite(context.Background(), by, member, link, expires, "de"); got != auth.InviteMailSent {
			t.Fatalf("mail %d = %q", i+1, got)
		}
	}
	if got := f.m.SendInvite(context.Background(), "fresh", member, link, expires, "de"); got != auth.InviteMailRateLimited {
		t.Fatalf("mail 101 = %q, want rate_limited", got)
	}
	f.clock.t = f.clock.t.Add(time.Hour)
	if got := f.m.SendInvite(context.Background(), "fresh", member, link, expires, "de"); got != auth.InviteMailSent {
		t.Fatalf("after an hour = %q", got)
	}
}

// TestNoTokenForUnsent: without address or mailbox no token is taken.
func TestNoTokenForUnsent(t *testing.T) {
	f := newFixture(t, fakeAddresses{}, &fakeMailbox{})
	for range perAccountPerHour + 5 {
		if got := f.send(); got != auth.InviteMailNoAddress {
			t.Fatalf("= %q", got)
		}
	}
	if !f.m.limit.allow(account) {
		t.Fatal("unsent mails used up the limit")
	}
}

func TestMessageGolden(t *testing.T) {
	for _, tc := range []struct{ name, lang, club, golden string }{
		{"de", "de", "TSV Musterstadt", "de"},
		{"en", "en", "TSV Musterstadt", "en"},
		{"de-AT", "de-AT", "TSV Musterstadt", "de"},
		{"unknown falls back to English", "xx", "TSV Musterstadt", "en"},
		{"de without club", "de", "", "de-noclub"},
		{"en without club", "en", "", "en-noclub"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := Message(tc.lang, tc.club, link, expires)
			got := "Subject: " + m.Subject + "\n\n" + m.Text + "\n"
			path := filepath.Join("testdata", "invite-"+tc.golden+".golden.txt")
			if *update && tc.lang == strings.TrimSuffix(tc.golden, "-noclub") {
				if err := os.MkdirAll("testdata", 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("message differs from %s:\n%s", path, got)
			}
			if m.To != "" || !strings.Contains(m.Text, link) || !strings.Contains(m.Text, "#c2VjcmV0") {
				t.Fatalf("message %+v", m)
			}
		})
	}
}

func TestMessageClubNameInjection(t *testing.T) {
	for _, club := range []string{"TSV\r\nBcc: victim@example.net", "TSV\nX-Evil: 1", "TSV\u2028Bcc: x", "TSV\u0085Bcc: x"} {
		m := Message("de", club, link, expires)
		if strings.ContainsAny(m.Subject, "\r\n\u2028\u0085") {
			t.Fatalf("subject %q holds a line break", m.Subject)
		}
		if !strings.HasPrefix(m.Subject, "Einladung zu TSV ") {
			t.Fatalf("subject %q", m.Subject)
		}
		if strings.Contains(m.Text, "\r") || strings.Contains(m.Text, "TSV\n") {
			t.Fatalf("text %q keeps the break of the name", m.Text)
		}
	}
	// A placeholder in the name stays text.
	if m := Message("de", "{{link}}", "L", expires); strings.Count(m.Text, "L\n") != 1 || !strings.Contains(m.Subject, "{{link}}") {
		t.Fatalf("placeholder in the name: %+v", m)
	}
}

func TestMessageTextsExist(t *testing.T) {
	for _, key := range []string{"subject", "subjectNoClub", "intro", "introNoClub", "body"} {
		for _, lang := range []string{"de", "en"} {
			if !i18n.Has(lang, "mail.invite."+key) {
				t.Errorf("%s.json misses mail.invite.%s", lang, key)
			}
		}
	}
}

func TestLanguage(t *testing.T) {
	for in, want := range map[string]string{"de": "de", "en": "en", "de-AT": "de", "fr-CA": "fr", "zh-Hans": "zh-Hans", "xx": "", "": ""} {
		if got := language(in); got != want {
			t.Errorf("language(%q) = %q, want %q", in, got, want)
		}
	}
}
