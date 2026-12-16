package clubexport

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/calendar"
	"github.com/vereinos/vereinos/core/internal/departments"
	"github.com/vereinos/vereinos/core/internal/groups"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// testAuth reads the account from X-Test-Account and the fresh session
// from X-Test-Fresh; rights holds the rights per account.
type testAuth struct{ rights map[string][]access.Right }

func (a testAuth) Authorize(r *http.Request, right access.Right) (access.Principal, error) {
	id := r.Header.Get("X-Test-Account")
	if id == "" {
		return access.Principal{}, access.ErrUnauthenticated
	}
	for _, have := range a.rights[id] {
		if have == right {
			return access.Principal{ID: id, Fresh: r.Header.Get("X-Test-Fresh") == "1"}, nil
		}
	}
	return access.Principal{}, access.ErrForbidden
}

// Identify is Authorize without a right.
func (a testAuth) Identify(r *http.Request) (access.Principal, error) {
	id := r.Header.Get("X-Test-Account")
	if id == "" {
		return access.Principal{}, access.ErrUnauthenticated
	}
	return access.Principal{ID: id, Fresh: r.Header.Get("X-Test-Fresh") == "1"}, nil
}

func (a testAuth) HasRight(_ context.Context, id string, right access.Right) (bool, error) {
	for _, have := range a.rights[id] {
		if have == right {
			return true, nil
		}
	}
	return false, nil
}

func (testAuth) Guest(context.Context, string) (bool, error) { return false, nil }

func (testAuth) GuestHosts(context.Context, string) ([]string, error) { return []string{}, nil }

// countingRoles counts the reads of the role list.
type countingRoles struct {
	*roles.Service
	mu    sync.Mutex
	lists int
}

func (c *countingRoles) ListRoles(ctx context.Context) ([]roles.Role, error) {
	c.mu.Lock()
	c.lists++
	c.mu.Unlock()
	return c.Service.ListRoles(ctx)
}

// countingMembers counts the reads of the member list.
type countingMembers struct {
	*members.Service
	mu    sync.Mutex
	lists int
}

func (c *countingMembers) List(ctx context.Context, opt members.ListOptions) ([]members.Member, error) {
	c.mu.Lock()
	c.lists++
	c.mu.Unlock()
	return c.Service.List(ctx, opt)
}

// syncBuffer is a bytes.Buffer safe for the concurrent writes of a logger.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

const (
	admin  = "aaaaaaaa-0000-4000-8000-000000000001"
	reader = "aaaaaaaa-0000-4000-8000-000000000002"
	other  = "aaaaaaaa-0000-4000-8000-000000000003"
	roler  = "aaaaaaaa-0000-4000-8000-000000000004"
)

type env struct {
	t       *testing.T
	st      *store.Store
	members *members.Service
	roles   *roles.Service
	counted *countingMembers
	roleSrc *countingRoles
	cal     *calendar.Service
	depts   *departments.Service
	groups  *groups.Service
	log     *audit.Log
	logs    *syncBuffer
	now     time.Time
	s       *Service
	auth    testAuth
	h       *Handler
	// modules are those of withHives.
	modules *[]Module
}

// newEnv builds a service on a migrated store with the accounts admin
// (members, roles and groups), reader (core.members.read), roler (core.roles.read)
// and other (no right), and pageSize members, assignments or events per
// read. The calendar has the modules brett (seen by all) and imkerei
// (only with imkerei.lesen).
func newEnv(t *testing.T, pageSize int) *env {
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
	e := &env{t: t, st: st, members: ms, counted: &countingMembers{Service: ms}, log: log, logs: &syncBuffer{},
		now: time.Date(2026, 11, 9, 10, 0, 0, 0, time.UTC)}
	cat, err := roles.NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if e.roles, err = roles.New(st, log, cat); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{admin, reader, other, roler} {
		if _, err := st.DB().Exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, ?, '2026-01-01T00:00:00Z')`, id, id); err != nil {
			t.Fatal(err)
		}
	}
	e.auth = testAuth{rights: map[string][]access.Right{
		admin:  {access.MembersRead, access.MembersWrite, access.RolesRead, access.GroupsRead},
		reader: {access.MembersRead},
		roler:  {access.RolesRead},
	}}
	e.roleSrc = &countingRoles{Service: e.roles}
	e.cal, err = calendar.New(calendar.Options{
		Store: st, Rights: e.auth, PublicURL: "https://verein.example", Now: func() time.Time { return e.now },
		Clients: func(context.Context) ([]oidc.Client, error) {
			return []oidc.Client{{ID: "brett", Manifest: calModule("brett")}, {ID: "imkerei", Manifest: calModule("imkerei", "imkerei.lesen")}}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if e.depts, err = departments.New(st, log, 3); err != nil {
		t.Fatal(err)
	}
	if e.groups, err = groups.New(st, log); err != nil {
		t.Fatal(err)
	}
	e.s, err = New(Options{Store: st, Members: e.counted, Roles: e.roleSrc, Calendar: e.cal, Departments: e.depts, Groups: e.groups, Audit: log, PageSize: pageSize, Now: func() time.Time { return e.now },
		Logger: slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))})
	if err != nil {
		t.Fatal(err)
	}
	if e.h, err = NewHandler(e.s, e.auth, e.auth); err != nil {
		t.Fatal(err)
	}
	return e
}

var by = audit.Actor{Type: audit.ActorUser, ID: admin}

// calModule is a module that writes to the calendar, visible only with one
// of rights if any.
func calModule(id string, rights ...string) *manifest.Manifest {
	return &manifest.Manifest{ID: id, Name: map[string]string{"de": id}, Permissions: []string{manifest.CalendarWrite},
		Provides: manifest.Provides{Rights: rights}}
}

// event stores an event of the calendar.
func (e *env) event(in calendar.Input) {
	e.t.Helper()
	if err := e.cal.Put(context.Background(), in); err != nil {
		e.t.Fatalf("event %s: %v", in.Key, err)
	}
}

// add creates a member, with leftOn "" an active one.
func (e *env) add(given, family, joined, leftOn string) members.Member {
	e.t.Helper()
	m, err := e.members.Create(context.Background(), by, members.NewMember{GivenName: given, FamilyName: family, JoinedOn: joined})
	if err != nil {
		e.t.Fatal(err)
	}
	if leftOn != "" {
		if m, err = e.members.Leave(context.Background(), by, m.ID, leftOn); err != nil {
			e.t.Fatal(err)
		}
	}
	return m
}

// do sends a request as account (none if ""), fresh or not.
func (e *env) do(account string, fresh bool, method, path, body string) *httptest.ResponseRecorder {
	e.t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	r := httptest.NewRequest(method, path, rd)
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if account != "" {
		r.Header.Set("X-Test-Account", account)
	}
	if fresh {
		r.Header.Set("X-Test-Fresh", "1")
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, r)
	if rec.Header().Get("Cache-Control") != "no-store" {
		e.t.Fatalf("%s %s without no-store", method, path)
	}
	return rec
}

// entries returns the audit entries with action, oldest first.
func (e *env) entries(action string) []audit.Record {
	e.t.Helper()
	recs, err := e.log.List(context.Background(), audit.Filter{Action: action, Limit: audit.MaxLimit})
	if err != nil {
		e.t.Fatal(err)
	}
	for i, j := 0, len(recs)-1; i < j; i, j = i+1, j-1 {
		recs[i], recs[j] = recs[j], recs[i]
	}
	return recs
}
