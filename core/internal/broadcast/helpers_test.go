package broadcast

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/departments"
	"github.com/vereinos/vereinos/core/internal/groups"
	"github.com/vereinos/vereinos/core/internal/mail"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

var (
	sender   = audit.Actor{Type: audit.ActorUser, ID: "acc-sender"}
	everyone = access.Scope{All: true}
)

const publicURL = "https://verein.example"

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

// sent is one mail the fake mailbox took, with the time it took it.
type sent struct {
	msg mail.Message
	at  time.Time
}

// mailbox is a fake mailbox of the club.
type mailbox struct {
	mu         sync.Mutex
	clock      *clock
	configured bool
	// fail returns the error for the next mail; nil sends it.
	fail func(m mail.Message) error
	// onSend runs after a mail went out.
	onSend func(n int)
	sent   []sent
}

func (m *mailbox) Get(context.Context) (mail.Settings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.configured {
		return mail.Settings{}, mail.ErrNotConfigured
	}
	return mail.Settings{Host: "smtp.example", SenderAddress: "verein@verein.example"}, nil
}

func (m *mailbox) Send(_ context.Context, msg mail.Message) error {
	m.mu.Lock()
	if !m.configured {
		m.mu.Unlock()
		return mail.ErrNotConfigured
	}
	if m.fail != nil {
		if err := m.fail(msg); err != nil {
			m.mu.Unlock()
			return err
		}
	}
	m.sent = append(m.sent, sent{msg: msg, at: m.clock.now()})
	n, hook := len(m.sent), m.onSend
	m.mu.Unlock()
	if hook != nil {
		hook(n)
	}
	return nil
}

func (m *mailbox) mails() []sent {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]sent(nil), m.sent...)
}

type fixture struct {
	t       *testing.T
	ctx     context.Context
	st      *store.Store
	log     *audit.Log
	members *members.Service
	depts   *departments.Service
	groups  *groups.Service
	clock   *clock
	box     *mailbox
	svc     *Service
	key     []byte
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: make([]byte, audit.KeySize)})
	if err != nil {
		t.Fatal(err)
	}
	ms, err := members.New(st, log, 3)
	if err != nil {
		t.Fatal(err)
	}
	ds, err := departments.New(st, log, 3)
	if err != nil {
		t.Fatal(err)
	}
	gs, err := groups.New(st, log)
	if err != nil {
		t.Fatal(err)
	}
	day, err := time.ParseInLocation(time.DateOnly, "2026-11-20", time.Local)
	if err != nil {
		t.Fatal(err)
	}
	c := &clock{t: day.Add(12 * time.Hour)}
	f := &fixture{t: t, ctx: context.Background(), st: st, log: log, members: ms, depts: ds, groups: gs, clock: c,
		box: &mailbox{clock: c, configured: true}, key: make([]byte, mail.KeySize)}
	for i := range f.key {
		f.key[i] = byte(i)
	}
	if _, err := st.DB().Exec(`UPDATE member_field_config SET fields = 'email'`); err != nil {
		t.Fatal(err)
	}
	f.svc = f.newService()
	return f
}

// newService is a service on the same store, as after a restart.
func (f *fixture) newService() *Service {
	f.t.Helper()
	s, err := New(f.st, f.log, Options{Addresses: f.members, Mailbox: f.box,
		ClubName: func(context.Context) (string, error) { return "TSV Musterstadt", nil },
		Key:      f.key, PublicURL: publicURL, Now: f.clock.now, Sleep: f.clock.sleep})
	if err != nil {
		f.t.Fatal(err)
	}
	return s
}

// member inserts a member with address email ("" for none) who left on
// left ("" for not) and returns its id.
func (f *fixture) member(given, email, left string) string {
	f.t.Helper()
	id := departments.NewID()
	var e, l any
	if email != "" {
		e = email
	}
	if left != "" {
		l = left
	}
	if _, err := f.st.DB().Exec(`INSERT INTO members (id, given_name, family_name, joined_on, left_on, email, created_at, updated_at)
		VALUES (?, ?, 'Muster', '2020-01-01', ?, ?, '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z')`, id, given, l, e); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *fixture) dept(name, parent string) string {
	f.t.Helper()
	d, err := f.depts.Create(f.ctx, sender, departments.NewDepartment{Name: name, ParentID: parent})
	if err != nil {
		f.t.Fatal(err)
	}
	return d.ID
}

// join gives member a membership in dept from 2020-01-01 on.
func (f *fixture) join(member, dept string) {
	f.t.Helper()
	if _, err := f.st.DB().Exec(`INSERT INTO department_memberships (id, member_id, department_id, started_on, created_at, updated_at)
		VALUES (?, ?, ?, '2020-01-01', '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z')`, departments.NewID(), member, dept); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) object(member string) {
	f.t.Helper()
	if _, err := f.svc.Object(f.ctx, sender, member, SourceAdmin); err != nil {
		f.t.Fatal(err)
	}
}

// club is the department of acceptance 1: "Fußball" with "Jugend", five
// members: two with address, one without, one with objection and one who
// left.
type club struct {
	top, sub                     string
	a, b, noAddr, objected, left string
}

func (f *fixture) club() club {
	f.t.Helper()
	c := club{top: f.dept("Fußball", "")}
	c.sub = f.dept("Jugend", c.top)
	c.a = f.member("Anna", "anna@example.net", "")
	c.b = f.member("Ben", "ben@example.net", "")
	c.noAddr = f.member("Carl", "", "")
	c.objected = f.member("Dora", "dora@example.net", "")
	c.left = f.member("Emil", "emil@example.net", "2026-01-01")
	f.join(c.a, c.top)
	f.join(c.b, c.sub)
	f.join(c.noAddr, c.top)
	f.join(c.objected, c.sub)
	f.join(c.left, c.top)
	f.object(c.objected)
	return c
}

func (f *fixture) create(sc access.Scope, t Target) string {
	f.t.Helper()
	id, err := f.svc.Create(f.ctx, sender, sc, access.Scope{}, NewRun{Target: t, Subject: "Training fällt aus", Text: "Hallo,\nheute kein Training.", Lang: "de"})
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

// drain runs steps until no run is open.
func (f *fixture) drain(s *Service) {
	f.t.Helper()
	for range 10_000 {
		busy, err := s.Step(f.ctx)
		if err != nil {
			f.t.Fatal(err)
		}
		if !busy {
			return
		}
	}
	f.t.Fatal("the worker does not finish")
}

func (f *fixture) run(id string) Run {
	f.t.Helper()
	runs, err := f.svc.List(f.ctx, everyone, "")
	if err != nil {
		f.t.Fatal(err)
	}
	for _, r := range runs {
		if r.ID == id {
			return r
		}
	}
	f.t.Fatalf("no run %s", id)
	return Run{}
}

func (f *fixture) queue(id string) int {
	f.t.Helper()
	var n int
	if err := f.st.DB().QueryRow(`SELECT COUNT(*) FROM mail_broadcast_recipients WHERE broadcast_id = ?`, id).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

// auth is a fake ScopeAuthorizer.
type auth struct {
	p   access.Principal
	sc  access.Scope
	err error
	// per, if set, is the scope of each right; a right missing from it
	// is forbidden. Without it every right has sc.
	per map[access.Right]access.Scope
	// errs fail the check of single rights.
	errs map[access.Right]error
}

func (a auth) Authorize(*http.Request, access.Right) (access.Principal, error) {
	return access.Principal{}, errors.New("not used")
}

func (a auth) Identify(*http.Request) (access.Principal, error) {
	if a.err != nil {
		return access.Principal{}, a.err
	}
	return a.p, nil
}

func (a auth) AuthorizeScope(_ *http.Request, right access.Right) (access.Principal, access.Scope, error) {
	if a.err != nil {
		return access.Principal{}, access.Scope{}, a.err
	}
	if err := a.errs[right]; err != nil {
		return access.Principal{}, access.Scope{}, err
	}
	if a.per != nil {
		sc, ok := a.per[right]
		if !ok {
			return access.Principal{}, access.Scope{}, access.Forbidden(right)
		}
		return a.p, sc, nil
	}
	return a.p, a.sc, nil
}

// gap is the least time between two mails at the default pace.
const gap = time.Minute / mail.DefaultPerMinute
