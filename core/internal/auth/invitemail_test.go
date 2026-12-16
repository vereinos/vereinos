package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
)

const testAddress = "erika.test@example.net"

// fakeMailer stands in for package invitemail. On each queued mail it
// records whether the invitation was already committed, read through the
// store's pool and not the writing transaction.
type fakeMailer struct {
	db     *sql.DB
	mu     sync.Mutex
	result string
	status string
	// asked is the member of the last status query.
	asked string
	calls []mailCall
	// states is what InviteMailState answers, by invitation.
	states map[string]string
}

type mailCall struct {
	by, member, link, lang, invite string
	expires                        time.Time
	committed                      bool
}

func (f *fakeMailer) InviteMailStatus(_ context.Context, memberID string) (string, error) {
	f.asked = memberID
	return f.status, nil
}

func (f *fakeMailer) InviteRetryAfter(string) time.Duration { return 90*time.Second + time.Millisecond }

func (f *fakeMailer) QueueInvite(ctx context.Context, m InviteMail) string {
	var n int
	_ = f.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM invitations WHERE member_id = ?`, m.MemberID).Scan(&n)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, mailCall{by: m.By, member: m.MemberID, link: m.Link, lang: m.Lang, invite: m.InviteID, expires: m.ExpiresAt, committed: n == 1})
	return f.result
}

func (f *fakeMailer) InviteMailState(id string) (string, time.Time, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	st, ok := f.states[id]
	if st == InviteMailRetrying {
		return st, time.Date(2026, 11, 23, 9, 1, 0, 0, time.UTC), true
	}
	return st, time.Time{}, ok
}

func newMailEnv(t *testing.T, result string) (*invEnv, *fakeMailer) {
	t.Helper()
	e := newInvEnv(t)
	m := &fakeMailer{db: e.st.DB(), result: result}
	e.svc.SetInviteMailer(m)
	return e, m
}

func (e *invEnv) inviteMail(member string, body map[string]any) response {
	e.t.Helper()
	if body == nil {
		body = map[string]any{}
	}
	body["member_id"] = member
	return e.accounts("POST", "/invites", body, e.admin)
}

// The mail is queued once, after the commit, with link and expiry of the
// new invitation; the end result is recorded once, by the mailer, without
// address or token.
func TestInviteSendMail(t *testing.T) {
	logs := captureSlog(t)
	e, m := newMailEnv(t, InviteMailQueued)
	r := e.inviteMail(memberA, map[string]any{"send_mail": true, "lang": "en"})
	wantStatus(t, r, http.StatusCreated, "")
	if r.str("mail") != InviteMailQueued {
		t.Fatalf("mail = %v", r.body["mail"])
	}
	if len(m.calls) != 1 {
		t.Fatalf("mailer called %d times", len(m.calls))
	}
	c := m.calls[0]
	if !c.committed || c.by != e.id || c.member != memberA || c.lang != "en" || c.link != r.str("link") || c.invite != r.str("id") ||
		formatTime(c.expires) != r.str("expires_at") {
		t.Fatalf("call = %+v, answer %v", c, r.body)
	}
	if got := e.entries(actionInviteMail); len(got) != 0 {
		t.Fatalf("queued mail recorded at once: %v", got)
	}
	e.svc.RecordInviteMail(context.Background(), c.by, c.member, c.invite, InviteMailSent)
	token := r.str("link")[strings.IndexByte(r.str("link"), '#')+1:]

	mails := e.entries(actionInviteMail)
	want := []audit.Entry{{Actor: audit.Actor{Type: audit.ActorUser, ID: e.id}, Action: actionInviteMail,
		Target: audit.Target{Type: "member", ID: memberA}, Details: map[string]string{"invite": r.str("id"), "result": "sent"}}}
	wantEntries(t, mails, want)
	dump, _ := json.Marshal(e.entries(""))
	for _, secret := range []string{token, testAddress} {
		if strings.Contains(string(dump), secret) || strings.Contains(logs.String(), secret) || strings.Contains(e.logs.String(), secret) {
			t.Fatalf("audit log or log output contains %q", secret)
		}
	}
}

// The state of the mail of an invitation: what the mailer remembers,
// unknown for an open invitation it forgot, 404 for any other; the right
// is core.accounts.invite.
func TestInviteMailResult(t *testing.T) {
	e, m := newMailEnv(t, InviteMailQueued)
	r := e.inviteMail(memberA, map[string]any{"send_mail": true})
	id := r.str("id")
	path := "/invites/" + id + "/mail"
	for _, tc := range []struct {
		state, want string
	}{
		{InviteMailQueued, `{"status":"queued","retry_at":null}`},
		{InviteMailRetrying, `{"status":"retrying","retry_at":"2026-11-23T09:01:00Z"}`},
		{InviteMailSent, `{"status":"sent","retry_at":null}`},
		{"", `{"status":"unknown","retry_at":null}`},
	} {
		m.mu.Lock()
		m.states = map[string]string{}
		if tc.state != "" {
			m.states[id] = tc.state
		}
		m.mu.Unlock()
		got := e.accounts("GET", path, nil, e.admin)
		wantStatus(t, got, http.StatusOK, "")
		if body := strings.TrimSpace(got.Body.String()); body != tc.want {
			t.Fatalf("state %q: %s, want %s", tc.state, body, tc.want)
		}
		if strings.Contains(got.Body.String(), "#") || got.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("answer %s", got.Body.String())
		}
	}
	wantStatus(t, e.accounts("GET", "/invites/00000000-0000-4000-8000-000000000099/mail", nil, e.admin), http.StatusNotFound, "not_found")
	// After a revoke the mailer may still remember the end result.
	wantStatus(t, e.accounts("DELETE", "/invites/"+id, nil, e.admin), http.StatusNoContent, "")
	wantStatus(t, e.accounts("GET", path, nil, e.admin), http.StatusNotFound, "not_found")
	m.mu.Lock()
	m.states = map[string]string{id: InviteMailRevoked}
	m.mu.Unlock()
	if got := e.accounts("GET", path, nil, e.admin); got.str("status") != InviteMailRevoked {
		t.Fatalf("revoked: %v", got.body)
	}
	e.authz.rights[e.id] = []access.Right{access.AccountsRead}
	wantStatus(t, e.accounts("GET", path, nil, e.admin), http.StatusForbidden, "forbidden")
}

// InviteOpen is true for the token of an open invitation only.
func TestInviteOpen(t *testing.T) {
	e, _ := newMailEnv(t, InviteMailQueued)
	ctx := context.Background()
	r, _ := e.invite(memberA)
	link, id := r.str("link"), r.str("id")
	if ok, err := e.svc.InviteOpen(ctx, id, link); err != nil || !ok {
		t.Fatalf("open invitation: %v %v", ok, err)
	}
	for _, l := range []string{"", testOrigin + InvitePath, link + "x", testOrigin + InvitePath + "#AAAA", testOrigin + InvitePath + "#!!"} {
		if ok, err := e.svc.InviteOpen(ctx, id, l); err != nil || ok {
			t.Fatalf("link %q: %v %v", l, ok, err)
		}
	}
	// Replaced by a new invitation of the same member.
	r2, _ := e.invite(memberA)
	if ok, _ := e.svc.InviteOpen(ctx, id, link); ok {
		t.Fatal("replaced invitation is open")
	}
	if ok, _ := e.svc.InviteOpen(ctx, r2.str("id"), r2.str("link")); !ok {
		t.Fatal("new invitation is not open")
	}
	e.clock.advance(InviteTTL)
	if ok, _ := e.svc.InviteOpen(ctx, r2.str("id"), r2.str("link")); ok {
		t.Fatal("expired invitation is open")
	}
}

// AC 2: without send_mail, or with false, there is no mail and no field.
func TestInviteWithoutMail(t *testing.T) {
	for _, body := range []map[string]any{nil, {"send_mail": false}, {"send_mail": false, "lang": "de"}} {
		e, m := newMailEnv(t, InviteMailQueued)
		r := e.inviteMail(memberA, body)
		wantStatus(t, r, http.StatusCreated, "")
		if _, ok := r.body["mail"]; ok || len(m.calls) != 0 || len(e.entries(actionInviteMail)) != 0 {
			t.Fatalf("body %v: answer %v, calls %v", body, r.body, m.calls)
		}
	}
}

// A mail that does not go at once leaves the invitation valid and the
// link in the answer, and is recorded at once.
func TestInviteMailFailureKeepsInvitation(t *testing.T) {
	for _, result := range []string{"failed", InviteMailRateLimited, InviteMailNoAddress, InviteMailNotConfigured, InviteMailPasswordMissing} {
		t.Run(result, func(t *testing.T) {
			e, _ := newMailEnv(t, result)
			r := e.inviteMail(memberA, map[string]any{"send_mail": true})
			wantStatus(t, r, http.StatusCreated, "")
			if r.str("mail") != result || r.str("link") == "" {
				t.Fatalf("answer %v", r.body)
			}
			list := e.accounts("GET", "/invites", nil, e.admin)
			if fmt.Sprint(list.body["invites"]) == "[]" {
				t.Fatal("the invitation is gone")
			}
			if got := e.entries(actionInviteMail); len(got) != 1 || got[0].Details["result"] != result {
				t.Fatalf("invite.mail entries %v", got)
			}
			// AC 10: a limited mail says when the next one may go.
			fields, _ := r.body["fields"].(map[string]any)
			if result == InviteMailRateLimited {
				if r.Header().Get("Retry-After") != "91" || fields["retry_after"] != 91.0 {
					t.Fatalf("Retry-After %q, fields %v", r.Header().Get("Retry-After"), fields)
				}
			} else if fields != nil || r.Header().Get("Retry-After") != "" {
				t.Fatalf("retry_after without limit: %v", r.body)
			}
		})
	}
}

func TestInviteMailWithoutMailer(t *testing.T) {
	e := newInvEnv(t)
	r := e.inviteMail(memberA, map[string]any{"send_mail": true})
	wantStatus(t, r, http.StatusCreated, "")
	if r.str("mail") != InviteMailNotConfigured {
		t.Fatalf("mail = %v", r.body["mail"])
	}
	s := e.accounts("GET", "/invites/mail?member_id="+memberA, nil, e.admin)
	wantStatus(t, s, http.StatusOK, "")
	if fmt.Sprint(s.body) != "map[address_from_scope:false available:false reason:not_configured]" {
		t.Fatalf("status %v", s.body)
	}
}

// AC 4: no refusal sends a mail.
func TestInviteRefusalsSendNoMail(t *testing.T) {
	e, m := newMailEnv(t, InviteMailQueued)
	const (
		left   = "aaaaaaaa-0000-4000-8000-000000000003"
		linked = "aaaaaaaa-0000-4000-8000-000000000005"
	)
	e.addMember(left, "2026-10-22")
	e.addMember(linked, "")
	if _, err := e.st.DB().Exec(`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES (?, 'K', ?, ?)`,
		otherAccount, formatTime(e.clock.now()), linked); err != nil {
		t.Fatal(err)
	}
	g := &groupCheck{refuse: map[string]bool{memberB: true}}
	e.svc.SetGroupRoleCheck(g.check)
	send := map[string]any{"send_mail": true}

	wantStatus(t, e.inviteMail(left, send), http.StatusConflict, "member_left")
	wantStatus(t, e.inviteMail(linked, send), http.StatusConflict, "has_account")
	wantStatus(t, e.inviteMail(memberB, send), http.StatusForbidden, "forbidden")
	// Without the right.
	e.authz.rights[e.id] = []access.Right{access.AccountsRead}
	wantStatus(t, e.inviteMail(memberA, send), http.StatusForbidden, "forbidden")
	e.authz.rights[e.id] = []access.Right{access.AccountsRead, access.AccountsInvite}
	// Without a fresh confirmation.
	e.clock.advance(ReauthWindow + time.Minute)
	wantStatus(t, e.inviteMail(memberA, send), http.StatusForbidden, "reauth_required")

	if len(m.calls) != 0 || len(e.entries(actionInviteMail)) != 0 || e.count("invitations") != 0 {
		t.Fatalf("calls %v, invitations %d", m.calls, e.count("invitations"))
	}
}

// AC 8: the advance query tells only whether a mail can go.
func TestInviteMailStatus(t *testing.T) {
	e, m := newMailEnv(t, InviteMailQueued)
	for _, tc := range []struct {
		status, want string
	}{
		{"", `{"available":true,"reason":null,"address_from_scope":false}`},
		{InviteMailNoAddress, `{"available":false,"reason":"no_address","address_from_scope":false}`},
		{InviteMailNotConfigured, `{"available":false,"reason":"not_configured","address_from_scope":false}`},
	} {
		m.status = tc.status
		r := e.accounts("GET", "/invites/mail?member_id="+memberA, nil, e.admin)
		wantStatus(t, r, http.StatusOK, "")
		if got := strings.TrimSpace(r.Body.String()); got != tc.want {
			t.Fatalf("status %q: %s, want %s", tc.status, got, tc.want)
		}
		if strings.Contains(r.Body.String(), "@") {
			t.Fatal("the answer holds an address")
		}
		if r.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("the answer may be cached")
		}
	}
	wantStatus(t, e.accounts("GET", "/invites/mail?member_id=x", nil, e.admin), http.StatusBadRequest, "invalid")

	// Without a member only the mailbox counts, and nobody's address is looked at.
	m.status = InviteMailNotConfigured
	asked := "none"
	e.svc.SetAddressFromScope(func(_ context.Context, id string) (bool, error) { asked = id; return true, nil })
	r := e.accounts("GET", "/invites/mail", nil, e.admin)
	if got := strings.TrimSpace(r.Body.String()); got != `{"available":false,"reason":"not_configured","address_from_scope":false}` || asked != "none" || m.asked != "" {
		t.Fatalf("mailbox only: %s, scope asked %q, mailer asked %q", got, asked, m.asked)
	}

	// Part 4-iv: the marking of an address a department leader set last.
	m.status = ""
	e.svc.SetAddressFromScope(func(_ context.Context, id string) (bool, error) { asked = id; return true, nil })
	r = e.accounts("GET", "/invites/mail?member_id="+memberA, nil, e.admin)
	if got := strings.TrimSpace(r.Body.String()); got != `{"available":true,"reason":null,"address_from_scope":true}` || asked != memberA {
		t.Fatalf("from scope: %s for %q", got, asked)
	}
	e.svc.SetAddressFromScope(func(context.Context, string) (bool, error) { return false, errors.New("audit down") })
	wantStatus(t, e.accounts("GET", "/invites/mail?member_id="+memberA, nil, e.admin), http.StatusInternalServerError, "internal")
	// Reading accounts is not enough: the query is for inviting.
	e.authz.rights[e.id] = []access.Right{access.AccountsRead}
	wantStatus(t, e.accounts("GET", "/invites/mail?member_id="+memberA, nil, e.admin), http.StatusForbidden, "forbidden")
	if len(m.calls) != 0 {
		t.Fatal("the query sent a mail")
	}
}

func TestRightForInviteMail(t *testing.T) {
	for _, tc := range []struct {
		method, path string
		want         access.Right
	}{
		{"GET", AccountsPrefix + "/invites/mail", access.AccountsInvite},
		{"HEAD", AccountsPrefix + "/invites/mail", access.AccountsInvite},
		{"GET", AccountsPrefix + "/invites", access.AccountsRead},
		{"POST", AccountsPrefix + "/invites", access.AccountsInvite},
		{"GET", AccountsPrefix + "/invites/x/mail", access.AccountsInvite},
		{"DELETE", AccountsPrefix + "/invites/x", access.AccountsInvite},
	} {
		r, _ := http.NewRequest(tc.method, tc.path, nil)
		if got := rightFor(r); got != tc.want {
			t.Errorf("%s %s = %v, want %v", tc.method, tc.path, got, tc.want)
		}
	}
}
