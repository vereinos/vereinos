package invitemail

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/i18n"
	"github.com/vereinos/vereinos/core/internal/mail"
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
	// fail, if set, returns the error of the n-th send (1-based).
	fail func(n int) error
	// block, if set, holds every send until it is closed or ctx ends.
	block chan struct{}
	sent  []mail.Message
	tries int
}

func (f *fakeMailbox) Get(context.Context) (mail.Settings, error) { return f.settings, f.getErr }

func (f *fakeMailbox) Send(ctx context.Context, m mail.Message) error {
	if f.block != nil {
		select {
		case <-f.block:
		case <-ctx.Done():
			return &mail.SendError{Code: mail.CodeTimeout, Temporary: true}
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tries++
	if f.fail != nil {
		if err := f.fail(f.tries); err != nil {
			return err
		}
	}
	f.sent = append(f.sent, m)
	return f.sendErr
}

func (f *fakeMailbox) mails() []mail.Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]mail.Message(nil), f.sent...)
}

// clock is a fake clock; sleep advances it.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func (c *clock) sleep(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.advance(d)
	return nil
}

// record is one end result the mailer recorded.
type record struct{ by, member, invite, result string }

// fakeInvites stands in for auth.Service: an invitation is open unless
// revoked; it records the end results.
type fakeInvites struct {
	mu      sync.Mutex
	revoked map[string]bool
	asked   []string
	records []record
	// fail, if set, returns the error of the n-th question (1-based).
	fail func(n int) error
}

func (f *fakeInvites) InviteOpen(_ context.Context, id, l string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, l)
	if f.fail != nil {
		if err := f.fail(len(f.asked)); err != nil {
			return false, err
		}
	}
	return !f.revoked[id], nil
}

func (f *fakeInvites) RecordInviteMail(_ context.Context, by, memberID, inviteID, result string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.records = append(f.records, record{by, memberID, inviteID, result})
}

func (f *fakeInvites) all() []record {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]record(nil), f.records...)
}

func (f *fakeInvites) revoke(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.revoked == nil {
		f.revoked = map[string]bool{}
	}
	f.revoked[id] = true
}

type fixture struct {
	t       *testing.T
	m       *Mailer
	box     *fakeMailbox
	invites *fakeInvites
	clock   *clock
	pacer   *mail.Pacer
	limits  mail.Limits
	logs    *bytes.Buffer
	n       int
}

func newFixture(t *testing.T, addr fakeAddresses, box *fakeMailbox) *fixture {
	t.Helper()
	f := &fixture{t: t, box: box, invites: &fakeInvites{}, clock: &clock{t: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)}, logs: &bytes.Buffer{},
		limits: mail.Limits{PerMinute: mail.MaxPerMinute}}
	f.pacer = mail.NewPacer(func(context.Context) mail.Limits { return f.limits }, f.clock.now)
	var err error
	f.m, err = New(Options{Addresses: addr, Mailbox: box, Invites: f.invites,
		ClubName: func(context.Context) (string, error) { return "TSV Musterstadt", nil },
		Pacer:    f.pacer, Now: f.clock.now, Sleep: f.clock.sleep, Location: time.UTC,
		Logger: slog.New(slog.NewTextHandler(f.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// queue queues an invitation mail of account with a new invitation ID.
func (f *fixture) queue(by string) (string, string) {
	f.n++
	id := fmt.Sprintf("00000000-0000-4000-8000-%012d", f.n)
	return id, f.m.QueueInvite(context.Background(), auth.InviteMail{InviteID: id, By: by, MemberID: member, Link: link, ExpiresAt: expires, Lang: "de"})
}

func (f *fixture) send() string {
	_, r := f.queue(account)
	return r
}

// drain runs steps until none is due.
func (f *fixture) drain() {
	f.t.Helper()
	for range 1000 {
		if busy, _ := f.m.Step(context.Background()); !busy {
			return
		}
	}
	f.t.Fatal("the worker does not finish")
}

func (f *fixture) state(id string) string {
	s, _, _ := f.m.InviteMailState(id)
	return s
}

// noSecrets fails if the log or a record names the address or the link.
func (f *fixture) noSecrets() {
	f.t.Helper()
	dump := fmt.Sprint(f.invites.all())
	for _, secret := range []string{address, link, "c2VjcmV0"} {
		if strings.Contains(f.logs.String(), secret) || strings.Contains(dump, secret) {
			f.t.Fatalf("log or record names %q: %s %s", secret, f.logs, dump)
		}
	}
}

// What QueueInvite answers at once, and how a queued mail ends.
func TestQueueAndSend(t *testing.T) {
	failing := &mail.SendError{Code: mail.CodeAuthFailed}
	for _, tc := range []struct {
		name     string
		addr     fakeAddresses
		box      *fakeMailbox
		want     string
		end      string
		wantSent int
	}{
		{"sent", fakeAddresses{addr: address}, &fakeMailbox{}, auth.InviteMailQueued, auth.InviteMailSent, 1},
		{"no address", fakeAddresses{}, &fakeMailbox{}, auth.InviteMailNoAddress, "", 0},
		{"not configured", fakeAddresses{addr: address}, &fakeMailbox{getErr: mail.ErrNotConfigured}, auth.InviteMailNotConfigured, "", 0},
		{"password missing", fakeAddresses{addr: address}, &fakeMailbox{settings: mail.Settings{Username: "u"}}, auth.InviteMailPasswordMissing, "", 0},
		{"password missing on send", fakeAddresses{addr: address}, &fakeMailbox{sendErr: mail.ErrPasswordMissing}, auth.InviteMailQueued, auth.InviteMailPasswordMissing, 1},
		{"final failure", fakeAddresses{addr: address}, &fakeMailbox{sendErr: failing}, auth.InviteMailQueued, mail.CodeAuthFailed, 1},
		{"invalid recipient", fakeAddresses{addr: address}, &fakeMailbox{sendErr: mail.ErrInvalidMessage}, auth.InviteMailQueued, mail.CodeRecipientRejected, 1},
		{"other error", fakeAddresses{addr: address}, &fakeMailbox{sendErr: errors.New("boom")}, auth.InviteMailQueued, mail.CodeFailed, 1},
		{"address error", fakeAddresses{err: errors.New("db down")}, &fakeMailbox{}, mail.CodeFailed, "", 0},
		{"mailbox error", fakeAddresses{addr: address}, &fakeMailbox{getErr: errors.New("db down")}, mail.CodeFailed, "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			box := tc.box
			f := newFixture(t, tc.addr, box)
			id, got := f.queue(account)
			if got != tc.want {
				t.Fatalf("QueueInvite = %q, want %q", got, tc.want)
			}
			f.drain()
			if len(box.sent) != tc.wantSent {
				t.Fatalf("sent %d mails, want %d", len(box.sent), tc.wantSent)
			}
			if tc.wantSent == 1 && (box.sent[0].To != address || !strings.Contains(box.sent[0].Text, link)) {
				t.Fatalf("mail = %+v", box.sent[0])
			}
			rs := f.invites.all()
			if tc.end == "" {
				if len(rs) != 0 || f.state(id) != "" {
					t.Fatalf("not queued, but records %v, state %q", rs, f.state(id))
				}
			} else if len(rs) != 1 || rs[0] != (record{account, member, id, tc.end}) || f.state(id) != tc.end {
				t.Fatalf("records %v, state %q, want %q", rs, f.state(id), tc.end)
			}
			f.noSecrets()
		})
	}
}

// AC 4: with a sender that blocks, QueueInvite answers at once; the state
// is queued until the mail is out, then sent, recorded once.
func TestQueueDoesNotWaitForSender(t *testing.T) {
	box := &fakeMailbox{block: make(chan struct{})}
	f := newFixture(t, fakeAddresses{addr: address}, box)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { f.m.Run(ctx); close(done) }()
	start := time.Now()
	id, got := f.queue(account)
	if got != auth.InviteMailQueued || time.Since(start) > time.Second {
		t.Fatalf("QueueInvite = %q after %v", got, time.Since(start))
	}
	if s := f.state(id); s != auth.InviteMailQueued {
		t.Fatalf("state = %q", s)
	}
	close(box.block)
	deadline := time.Now().Add(10 * time.Second)
	for f.state(id) != auth.InviteMailSent {
		if time.Now().After(deadline) {
			t.Fatalf("state = %q", f.state(id))
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done
	if rs := f.invites.all(); len(rs) != 1 || rs[0].result != auth.InviteMailSent {
		t.Fatalf("records %v", rs)
	}
}

// AC 5: a 451 waits mail.Backoff and is tried again; the pacer holds every
// mail after a failure of the server.
func TestTemporaryFailureRetried(t *testing.T) {
	box := &fakeMailbox{fail: func(n int) error {
		if n == 1 {
			return &mail.SendError{Code: mail.CodeRecipientRejected, Temporary: true}
		}
		return nil
	}}
	f := newFixture(t, fakeAddresses{addr: address}, box)
	id, _ := f.queue(account)
	f.drain()
	s, retryAt, ok := f.m.InviteMailState(id)
	if !ok || s != auth.InviteMailRetrying || !retryAt.Equal(f.clock.now().Add(mail.Backoff(1))) {
		t.Fatalf("state %q %v %v", s, retryAt, ok)
	}
	if busy, wait := f.m.Step(context.Background()); busy || wait <= 0 || wait > mail.Backoff(1) {
		t.Fatalf("step before the retry: %v %v", busy, wait)
	}
	f.clock.advance(mail.Backoff(1))
	f.drain()
	if s := f.state(id); s != auth.InviteMailSent || len(box.mails()) != 1 {
		t.Fatalf("state %q, %d mails", s, len(box.mails()))
	}
	if rs := f.invites.all(); len(rs) != 1 || rs[0].result != auth.InviteMailSent {
		t.Fatalf("records %v", rs)
	}

	// A failure of the server holds the pacer.
	g := newFixture(t, fakeAddresses{addr: address}, &fakeMailbox{fail: func(n int) error {
		if n == 1 {
			return &mail.SendError{Code: mail.CodeUnreachable, Temporary: true, Server: true}
		}
		return nil
	}})
	g.queue(account)
	g.drain()
	if d := g.pacer.Take(context.Background()); d < mail.Backoff(1)-time.Second {
		t.Fatalf("pacer not held: %v", d)
	}
	// After MaxAttempts the failure is final.
	h := newFixture(t, fakeAddresses{addr: address}, &fakeMailbox{sendErr: &mail.SendError{Code: mail.CodeTimeout, Temporary: true}})
	id, _ = h.queue(account)
	for range mail.MaxAttempts {
		h.drain()
		h.clock.advance(4 * time.Hour)
	}
	if s := h.state(id); s != mail.CodeTimeout || len(h.box.sent) != mail.MaxAttempts {
		t.Fatalf("state %q after %d tries", s, len(h.box.sent))
	}
}

// AC 5: invitation mails go through the pacer shared with club mail: at
// one mail per minute, a mail of a run delays the invitation a minute.
func TestSharedPacer(t *testing.T) {
	box := &fakeMailbox{}
	f := newFixture(t, fakeAddresses{addr: address}, box)
	f.limits = mail.Limits{PerMinute: 1}
	// The mail of a club mail run, through the same pacer.
	f.clock.advance(time.Minute)
	if d := f.pacer.Take(context.Background()); d != 0 {
		t.Fatalf("broadcast mail waits %v", d)
	}
	runMail := f.clock.now()
	f.queue(account)
	f.queue(account)
	var at []time.Time
	box.fail = func(int) error { at = append(at, f.clock.now()); return nil }
	f.drain()
	if len(at) != 2 || at[0].Sub(runMail) < time.Minute || at[1].Sub(at[0]) < time.Minute {
		t.Fatalf("mails at %v after the run's mail at %v", at, runMail)
	}
}

// AC 5: an invitation revoked before its mail went sends nothing; the
// link leaves memory with the end.
func TestRevokedBeforeSend(t *testing.T) {
	box := &fakeMailbox{}
	f := newFixture(t, fakeAddresses{addr: address}, box)
	id, _ := f.queue(account)
	f.invites.revoke(id)
	f.drain()
	if s := f.state(id); s != auth.InviteMailRevoked || len(box.mails()) != 0 {
		t.Fatalf("state %q, %d mails", s, len(box.mails()))
	}
	if rs := f.invites.all(); len(rs) != 1 || rs[0].result != auth.InviteMailRevoked {
		t.Fatalf("records %v", rs)
	}
	f.m.mu.Lock()
	kept := f.m.entries[id].m.Link
	f.m.mu.Unlock()
	if kept != "" {
		t.Fatal("the link stays in memory after the end")
	}

	// Revoked during the wait for the pace.
	g := newFixture(t, fakeAddresses{addr: address}, &fakeMailbox{})
	g.limits = mail.Limits{PerMinute: 1}
	g.clock.advance(time.Minute)
	g.pacer.Take(context.Background())
	id, _ = g.queue(account)
	g.m.sleep = func(ctx context.Context, d time.Duration) error {
		g.invites.revoke(id)
		return g.clock.sleep(ctx, d)
	}
	g.drain()
	if s := g.state(id); s != auth.InviteMailRevoked || len(g.box.mails()) != 0 {
		t.Fatalf("revoked during the wait: %q, %d mails", s, len(g.box.mails()))
	}
	g.noSecrets()
}

// AC 1: if asking whether the invitation is open fails, before or after
// the pace, nothing goes out: the mail keeps its status and is asked again
// after checkRetry. Once the answer comes, it goes out exactly once.
func TestInviteOpenFailsClosed(t *testing.T) {
	for _, tc := range []struct {
		name     string
		failAt   int
		retrying bool
	}{
		{"before the pace", 1, false},
		{"after the pace", 2, false},
		{"retrying, before the pace", 3, true},
		{"retrying, after the pace", 4, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			box := &fakeMailbox{}
			if tc.retrying {
				box.fail = func(n int) error {
					if n == 1 {
						return &mail.SendError{Code: mail.CodeTimeout, Temporary: true}
					}
					return nil
				}
			}
			f := newFixture(t, fakeAddresses{addr: address}, box)
			failing := true
			f.invites.fail = func(n int) error {
				if failing && n >= tc.failAt {
					return errors.New("db down")
				}
				return nil
			}
			id, _ := f.queue(account)
			want := auth.InviteMailQueued
			if tc.retrying {
				f.drain()
				want = auth.InviteMailRetrying
				f.clock.advance(mail.Backoff(1))
			}
			sent := len(box.mails())
			f.drain()
			if len(box.mails()) != sent {
				t.Fatal("sent although the check failed")
			}
			f.m.mu.Lock()
			status, notBefore := f.m.entries[id].status, f.m.entries[id].notBefore
			f.m.mu.Unlock()
			if status != want {
				t.Fatalf("status %q, want %q", status, want)
			}
			if d := notBefore.Sub(f.clock.now()); d <= 0 || d > checkRetry {
				t.Fatalf("asked again in %v", d)
			}
			if rs := f.invites.all(); len(rs) != 0 {
				t.Fatalf("records %v", rs)
			}
			failing = false
			f.clock.advance(checkRetry)
			f.drain()
			if s := f.state(id); s != auth.InviteMailSent || len(box.mails()) != 1 {
				t.Fatalf("state %q, %d mails", s, len(box.mails()))
			}
			if rs := f.invites.all(); len(rs) != 1 || rs[0].result != auth.InviteMailSent {
				t.Fatalf("records %v", rs)
			}
			f.noSecrets()
		})
	}
}

// AC 2: an invitation that expires during the backoff ends as revoked in
// the next step after its expiry; the link leaves memory, the end is
// recorded once, and no wait lies after the expiry.
func TestExpiredDuringBackoff(t *testing.T) {
	box := &fakeMailbox{sendErr: &mail.SendError{Code: mail.CodeTimeout, Temporary: true}}
	f := newFixture(t, fakeAddresses{addr: address}, box)
	f.n++
	id := fmt.Sprintf("00000000-0000-4000-8000-%012d", f.n)
	exp := f.clock.now().Add(3 * time.Minute)
	f.m.QueueInvite(context.Background(), auth.InviteMail{InviteID: id, By: account, MemberID: member, Link: link, ExpiresAt: exp, Lang: "de"})
	for range mail.MaxAttempts {
		f.drain()
		f.m.mu.Lock()
		nb, ended := f.m.entries[id].notBefore, f.m.entries[id].final()
		f.m.mu.Unlock()
		if nb.After(exp) {
			t.Fatalf("notBefore %v after the expiry %v", nb, exp)
		}
		if ended {
			break
		}
		if s, at, _ := f.m.InviteMailState(id); s != auth.InviteMailRetrying || at.After(exp) {
			t.Fatalf("state %q, retry at %v", s, at)
		}
		f.clock.advance(time.Minute)
	}
	f.clock.advance(time.Hour)
	f.drain()
	if s := f.state(id); s != auth.InviteMailRevoked {
		t.Fatalf("state %q", s)
	}
	f.m.mu.Lock()
	kept := f.m.entries[id].m.Link
	f.m.mu.Unlock()
	if kept != "" {
		t.Fatal("the link stays in memory after the expiry")
	}
	if rs := f.invites.all(); len(rs) != 1 || rs[0].result != auth.InviteMailRevoked {
		t.Fatalf("records %v", rs)
	}
	f.noSecrets()

	// A queued mail whose invitation expired is ended without a check.
	g := newFixture(t, fakeAddresses{addr: address}, &fakeMailbox{})
	g.n++
	id = fmt.Sprintf("00000000-0000-4000-8000-%012d", g.n)
	g.m.QueueInvite(context.Background(), auth.InviteMail{InviteID: id, By: account, MemberID: member, Link: link, ExpiresAt: g.clock.now(), Lang: "de"})
	g.drain()
	if s := g.state(id); s != auth.InviteMailRevoked || len(g.box.mails()) != 0 || len(g.invites.asked) != 0 {
		t.Fatalf("state %q, %d mails, %d checks", s, len(g.box.mails()), len(g.invites.asked))
	}
}

// A stop ends every mail not yet out as interrupted, recorded once each.
func TestInterrupted(t *testing.T) {
	f := newFixture(t, fakeAddresses{addr: address}, &fakeMailbox{})
	a, _ := f.queue(account)
	b, _ := f.queue(account)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	f.m.Run(ctx)
	for _, id := range []string{a, b} {
		if s := f.state(id); s != auth.InviteMailInterrupted {
			t.Fatalf("state %q", s)
		}
	}
	if rs := f.invites.all(); len(rs) != 2 || rs[0].result != auth.InviteMailInterrupted || rs[1].result != auth.InviteMailInterrupted {
		t.Fatalf("records %v", rs)
	}
	f.m.Interrupt(context.Background())
	if len(f.invites.all()) != 2 {
		t.Fatal("recorded twice")
	}

	// Stopped during a send that may be tried again.
	g := newFixture(t, fakeAddresses{addr: address}, &fakeMailbox{block: make(chan struct{})})
	id, _ := g.queue(account)
	ctx, cancel = context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { g.m.Run(ctx); close(done) }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	<-done
	if s := g.state(id); s != auth.InviteMailInterrupted || len(g.invites.all()) != 1 {
		t.Fatalf("stopped during send: %q %v", s, g.invites.all())
	}
}

// The end result stays Keep, then the mailer forgets it.
func TestKeep(t *testing.T) {
	f := newFixture(t, fakeAddresses{addr: address}, &fakeMailbox{})
	id, _ := f.queue(account)
	f.drain()
	f.clock.advance(Keep - time.Minute)
	if s := f.state(id); s != auth.InviteMailSent {
		t.Fatalf("state %q", s)
	}
	f.clock.advance(2 * time.Minute)
	if _, _, ok := f.m.InviteMailState(id); ok {
		t.Fatal("kept longer than Keep")
	}
}

// At most MaxQueued mails wait; beyond that a mail is rate_limited.
func TestQueueFull(t *testing.T) {
	f := newFixture(t, fakeAddresses{addr: address}, &fakeMailbox{})
	f.m.limit = newLimiter(func() time.Time { return f.clock.now() })
	for i := range MaxQueued {
		// Many accounts, so no limit per account or for all is reached first.
		f.m.limit.global.tokens = allPerHour
		if _, got := f.queue(fmt.Sprintf("acc-%d", i)); got != auth.InviteMailQueued {
			t.Fatalf("mail %d = %q", i+1, got)
		}
	}
	if _, got := f.queue("acc-x"); got != auth.InviteMailRateLimited {
		t.Fatalf("mail %d = %q", MaxQueued+1, got)
	}
	if d := f.m.InviteRetryAfter("acc-x"); d < queueFullWait {
		t.Fatalf("retry after %v", d)
	}
	f.drain()
	if _, got := f.queue("acc-x"); got != auth.InviteMailQueued {
		t.Fatalf("after the queue emptied = %q", got)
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
		{"mailbox only", fakeAddresses{}, &fakeMailbox{}, "", false},
		{"mailbox only, not configured", fakeAddresses{}, &fakeMailbox{getErr: mail.ErrNotConfigured}, auth.InviteMailNotConfigured, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			box := tc.box
			f := newFixture(t, tc.addr, box)
			id := member
			if strings.HasPrefix(tc.name, "mailbox only") {
				id = ""
			}
			got, err := f.m.InviteMailStatus(context.Background(), id)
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
		if got := f.send(); got != auth.InviteMailQueued {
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
	f.drain()
	if len(box.sent) != perAccountPerHour {
		t.Fatalf("sent %d mails", len(box.sent))
	}
	// Another account still may; after an hour the first one may again.
	if _, got := f.queue("acc-2"); got != auth.InviteMailQueued {
		t.Fatalf("other account = %q", got)
	}
	f.clock.advance(time.Hour)
	if got := f.send(); got != auth.InviteMailQueued {
		t.Fatalf("after an hour = %q", got)
	}
}

func TestRateLimitAll(t *testing.T) {
	box := &fakeMailbox{}
	f := newFixture(t, fakeAddresses{addr: address}, box)
	for i := range allPerHour {
		// Ten accounts of ten mails each stay below the limit per account.
		by := string(rune('a' + i/10))
		if _, got := f.queue(by); got != auth.InviteMailQueued {
			t.Fatalf("mail %d = %q", i+1, got)
		}
	}
	if _, got := f.queue("fresh"); got != auth.InviteMailRateLimited {
		t.Fatalf("mail 101 = %q, want rate_limited", got)
	}
	f.clock.advance(time.Hour)
	if _, got := f.queue("fresh"); got != auth.InviteMailQueued {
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
