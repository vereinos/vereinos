package reconcile

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"vereinos.org/vereinos/modules/chat/internal/counter"
	"vereinos.org/vereinos/modules/chat/internal/directory"
	"vereinos.org/vereinos/modules/chat/internal/events"
	"vereinos.org/vereinos/modules/chat/internal/fakecore"
	"vereinos.org/vereinos/modules/chat/internal/files"
	"vereinos.org/vereinos/modules/chat/internal/roles"
	"vereinos.org/vereinos/modules/chat/internal/store"
	"vereinos.org/vereinos/modules/chat/internal/store/storetest"
)

const secret = "reconcile-secret-K4"

// Subjects, role ID and names are distinct words, so the log check
// cannot hit them by chance.
const (
	ada  = "sub-ada-Wq3"
	bob  = "sub-bob-Zr8"
	cem  = "sub-cem-Lp5"
	dora = "sub-dora-Tx2"
	role = "uebungsleitung"
)

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type lockedWriter struct {
	mu  *sync.Mutex
	buf *bytes.Buffer
}

func (w lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Write(p)
}

type env struct {
	t    *testing.T
	ctx  context.Context
	st   *store.Store
	hub  *events.Hub
	core *fakecore.Core
	clk  *clock
	rep  *counter.Reporter
	r    *Reconciler
	srv  *httptest.Server
	logs *bytes.Buffer
	db   string // path of the database file
}

// newEnv has a fake core whose directory lists ada, bob, cem and dora and
// whose role is held by ada and bob. client, if set, replaces the
// client of the fake core (time limits).
func newEnv(t *testing.T, client ...*http.Client) *env {
	t.Helper()
	var mu sync.Mutex
	logs := &bytes.Buffer{}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(lockedWriter{&mu, logs}, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })

	ctx := context.Background()
	data := t.TempDir()
	st, err := store.Open(ctx, storetest.Migrated(t, filepath.Join(data, store.FileName)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	dir, err := files.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	clk := &clock{now: time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)}
	hub := events.NewHub(events.Options{Now: clk.Now})
	t.Cleanup(hub.Close)
	core := fakecore.New(t, "https://verein.example", "chat", secret)
	core.SetMembers(fakecore.Member{Sub: ada, Name: "Ada"}, fakecore.Member{Sub: bob, Name: "Bob"},
		fakecore.Member{Sub: cem, Name: "Cem"}, fakecore.Member{Sub: dora, Name: "Dora"})
	core.SetRoles(fakecore.Role{ID: role, Name: "Übungsleitung", Members: []string{ada, bob}})
	cl := core.Server.Client()
	if len(client) > 0 {
		cl = client[0]
	}
	people := directory.New(directory.Options{CoreURL: core.URL(), ClientID: "chat", ClientSecret: secret, Client: cl, Now: clk.Now})
	held := roles.New(roles.Options{CoreURL: core.URL(), ClientID: "chat", ClientSecret: secret, Client: cl, Now: clk.Now})
	rep := counter.New(counter.Options{CoreURL: core.URL(), ClientID: "chat", ClientSecret: secret, Store: st, Client: core.Server.Client(), Now: clk.Now, Interval: time.Hour})
	t.Cleanup(rep.Close)
	rep.Flush(ctx) // the first full run, so later touches count
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hub.Serve(w, r, r.URL.Query().Get("s"), nil)
	}))
	t.Cleanup(srv.Close)
	for _, s := range []string{ada, bob, cem, dora} {
		now := clk.Now()
		if err := st.SignIn(ctx, s, store.HashToken(s), now, now.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	return &env{t: t, ctx: ctx, st: st, hub: hub, core: core, clk: clk, rep: rep, srv: srv, logs: logs, db: filepath.Join(data, store.FileName),
		r: New(Options{Store: st, Hub: hub, Files: dir, People: people, Roles: held, Counter: rep, Now: clk.Now})}
}

// run reconciles once, then lets 5 minutes pass, so the next run fetches.
func (e *env) run() Result {
	e.t.Helper()
	res := e.r.Once(e.ctx)
	e.clk.advance(Interval)
	return res
}

func (e *env) members(id int64) []string {
	e.t.Helper()
	groups, err := e.st.RoleGroups(e.ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, g := range groups {
		if g.ID == id {
			return g.Members
		}
	}
	return nil
}

// conversations returns the IDs of subject's conversations and whether
// subject leads them.
func (e *env) conversations(subject string) map[int64]string {
	e.t.Helper()
	list, err := e.st.Conversations(e.ctx, subject)
	if err != nil {
		e.t.Fatal(err)
	}
	out := map[int64]string{}
	for _, c := range list {
		for _, m := range c.Members {
			if m.Subject == subject {
				out[c.ID] = m.Role
			}
		}
	}
	return out
}

func (e *env) roleGroup() store.Conversation {
	e.t.Helper()
	c, err := e.st.CreateRoleGroup(e.ctx, ada, "Alle Übungsleiter", "", role, []string{ada, bob}, e.clk.Now())
	if err != nil {
		e.t.Fatal(err)
	}
	return c
}

func (e *env) post(subject string, id int64, body string) {
	e.t.Helper()
	if _, _, err := e.st.PostMessage(e.ctx, subject, id, body, 0, e.clk.Now()); err != nil {
		e.t.Fatal(err)
	}
}

// listen collects the events of subject until the hub closes.
func (e *env) listen(subject string) func() []string {
	e.t.Helper()
	var wg sync.WaitGroup
	var got []string
	wg.Add(1)
	go func() {
		defer wg.Done()
		resp, err := e.srv.Client().Get(e.srv.URL + "?s=" + subject)
		if err != nil {
			e.t.Error(err)
			return
		}
		defer resp.Body.Close()
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			if v, ok := strings.CutPrefix(sc.Text(), "event: "); ok {
				got = append(got, v)
			}
		}
	}()
	deadline := time.Now().Add(5 * time.Second)
	for !e.hub.Present(subject) {
		if time.Now().After(deadline) {
			e.t.Fatal("stream did not open")
		}
		time.Sleep(time.Millisecond)
	}
	return func() []string { e.hub.Close(); wg.Wait(); return got }
}

// unread flushes the counter and returns the numbers reported.
func (e *env) unread() map[string]int {
	e.t.Helper()
	before := len(e.core.Counters())
	e.rep.Flush(e.ctx)
	out := map[string]int{}
	for _, c := range e.core.Counters()[before:] {
		for _, n := range c.Counts {
			out[n.Subject] = n.Unread
		}
	}
	return out
}

// noPersonalData fails if the log holds a subject, a name or the role.
func (e *env) noPersonalData() {
	e.t.Helper()
	log := e.logs.String()
	for _, s := range []string{ada, bob, cem, dora, "Ada", "Bob", "Cem", "Dora", role, "Übungsleitung", "Alle Übungsleiter", secret} {
		if strings.Contains(log, s) {
			e.t.Errorf("log holds %q:\n%s", s, log)
		}
	}
}

// Acceptance 6 and 10: who loses the role leaves after two fetches at
// least 10 minutes apart, not after one; a new holder joins with the next
// run, reads the old messages and is counted; events go to whom it
// concerns.
func TestRoleFollows(t *testing.T) {
	e := newEnv(t)
	g := e.roleGroup()
	e.post(ada, g.ID, "Hallen-Schlüssel liegt im Kasten")
	e.post(bob, g.ID, "Danke")
	e.core.SetRoles(fakecore.Role{ID: role, Name: "Übungsleitung", Members: []string{ada, cem}})
	stopBob, stopCem := e.listen(bob), e.listen(cem)

	if res := e.run(); res != (Result{Joined: 1}) {
		t.Fatalf("first run %+v", res)
	}
	if got := e.members(g.ID); !slices.Equal(got, []string{ada, bob, cem}) {
		t.Fatalf("after one fetch %v", got)
	}
	msgs, err := e.st.Messages(e.ctx, cem, g.ID, store.Page{Limit: 10})
	if err != nil || len(msgs) != 2 {
		t.Fatalf("cem reads %v %v", msgs, err)
	}
	if got := e.unread(); got[cem] != 2 {
		t.Errorf("unread %v, want cem 2", got)
	}
	// Five minutes later bob is missing from the second fetch: too soon.
	if res := e.run(); res != (Result{}) {
		t.Fatalf("second run %+v", res)
	}
	if res := e.run(); res != (Result{Left: 1}) {
		t.Fatalf("third run %+v", res)
	}
	if got := e.members(g.ID); !slices.Equal(got, []string{ada, cem}) {
		t.Fatalf("after 10 minutes %v", got)
	}
	if got := e.unread(); got[bob] != 0 {
		t.Errorf("unread %v, want bob 0", got)
	}
	evBob, evCem := stopBob(), stopCem()
	// bob saw cem join, then the group go.
	if !slices.Equal(evBob, []string{"conversation.updated", "conversation.removed"}) {
		t.Errorf("bob got %v", evBob)
	}
	if !slices.Equal(evCem, []string{"conversation.updated", "conversation.updated"}) {
		t.Errorf("cem got %v", evCem)
	}
	e.noPersonalData()
}

// A holder who is back in time stays: the two misses must be in a row.
func TestRoleBackInBetween(t *testing.T) {
	e := newEnv(t)
	g := e.roleGroup()
	e.core.SetRoles(fakecore.Role{ID: role, Name: "Übungsleitung", Members: []string{ada}})
	e.run()
	e.core.SetRoles(fakecore.Role{ID: role, Name: "Übungsleitung", Members: []string{ada, bob}})
	e.run()
	e.core.SetRoles(fakecore.Role{ID: role, Name: "Übungsleitung", Members: []string{ada}})
	e.run()
	if got := e.members(g.ID); !slices.Equal(got, []string{ada, bob}) {
		t.Fatalf("members %v", got)
	}
	e.run()
	if res := e.run(); res.Left != 1 {
		t.Fatalf("no removal after two misses in a row: %+v", res)
	}
}

// Acceptance 7: a locked account leaves all groups after two fetches, but
// no direct conversation; the lead goes on, an empty group goes. Back in
// the directory, it returns to role groups only.
func TestLockedLeaves(t *testing.T) {
	e := newEnv(t)
	rg := e.roleGroup()
	led, err := e.st.CreateGroup(e.ctx, bob, "Vorstand", "", []string{cem}, e.clk.Now(), store.KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	alone, err := e.st.CreateGroup(e.ctx, bob, "Notizen", "", nil, e.clk.Now(), store.KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	e.post(bob, alone.ID, "nur für mich")
	direct, _, _, err := e.st.CreateDirect(e.ctx, bob, ada, e.clk.Now(), store.KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	// The core leaves bob out of the directory; the role list still has
	// him for a moment, which must not bring him back.
	e.core.SetMembers(fakecore.Member{Sub: ada, Name: "Ada"}, fakecore.Member{Sub: cem, Name: "Cem"}, fakecore.Member{Sub: dora, Name: "Dora"})
	stopCem := e.listen(cem)
	e.run()
	e.run()
	if got := e.conversations(bob); len(got) != 4 {
		t.Fatalf("after 5 minutes bob is in %v", got)
	}
	res := e.run()
	if res != (Result{Left: 3, Deleted: 1, SignedOut: 1}) {
		t.Fatalf("run %+v", res)
	}
	got := e.conversations(bob)
	if len(got) != 1 || got[direct.ID] == "" {
		t.Fatalf("bob is in %v, want only the direct conversation", got)
	}
	if e.conversations(cem)[led.ID] != store.RoleLead {
		t.Errorf("cem does not lead %v", e.conversations(cem))
	}
	if _, err := e.st.Messages(e.ctx, bob, alone.ID, store.Page{Limit: 1}); err == nil {
		t.Error("the empty group is still there")
	}
	if got := e.members(rg.ID); !slices.Equal(got, []string{ada}) {
		t.Fatalf("role group %v", got)
	}
	e.run()
	if got := e.members(rg.ID); !slices.Equal(got, []string{ada}) {
		t.Fatalf("a stale role list brought bob back: %v", got)
	}
	if evs := stopCem(); !slices.Equal(evs, []string{"conversation.updated"}) {
		t.Errorf("cem got %v", evs)
	}

	// Unlocked: back in the role group, not in the others.
	e.core.SetMembers(fakecore.Member{Sub: ada, Name: "Ada"}, fakecore.Member{Sub: bob, Name: "Bob"}, fakecore.Member{Sub: cem, Name: "Cem"})
	if res := e.run(); res != (Result{Joined: 1}) {
		t.Fatalf("after unlocking %+v", res)
	}
	got = e.conversations(bob)
	if len(got) != 2 || got[rg.ID] != store.RoleMember || got[direct.ID] == "" {
		t.Fatalf("bob is in %v", got)
	}
	e.noPersonalData()
}

// Acceptance 8: an empty directory, errors, time-outs and 403 remove
// nobody, however long they last.
func TestUnavailableRemovesNobody(t *testing.T) {
	short := func() *http.Client { return &http.Client{Timeout: 100 * time.Millisecond} }
	for _, tc := range []struct {
		name   string
		client bool
		break_ func(*fakecore.Core)
	}{
		{"empty directory and role list", false, func(c *fakecore.Core) { c.SetMembers(); c.SetRoles() }},
		{"5xx", false, func(c *fakecore.Core) {
			c.SetMembersStatus(http.StatusBadGateway)
			c.SetRolesStatus(http.StatusServiceUnavailable)
		}},
		{"403", false, func(c *fakecore.Core) { c.RemoveDirectory(); c.RemoveRoles() }},
		{"time-out", true, func(c *fakecore.Core) { c.SetMembersDelay(time.Second); c.SetRolesDelay(time.Second) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var e *env
			if tc.client {
				e = newEnv(t, short())
			} else {
				e = newEnv(t)
			}
			rg := e.roleGroup()
			g, err := e.st.CreateGroup(e.ctx, bob, "Vorstand", "", []string{cem}, e.clk.Now(), store.KnownOnly)
			if err != nil {
				t.Fatal(err)
			}
			tc.break_(e.core)
			for range 6 {
				if res := e.run(); res != (Result{}) {
					t.Fatalf("run %+v", res)
				}
			}
			if got := e.members(rg.ID); !slices.Equal(got, []string{ada, bob}) {
				t.Errorf("role group %v", got)
			}
			if got := e.conversations(cem); got[g.ID] == "" {
				t.Errorf("cem left the group: %v", got)
			}
			if got := e.signedIn(); len(got) != 4 {
				t.Errorf("signed in %v", got)
			}
			e.noPersonalData()
		})
	}
}

// Acceptance 9: a role deleted in the core leaves a normal group with all
// members and messages, after two fetches.
func TestRoleDeleted(t *testing.T) {
	e := newEnv(t)
	g := e.roleGroup()
	e.post(bob, g.ID, "Trainingsplan steht")
	e.core.SetRoles(fakecore.Role{ID: "kassenwart", Name: "Kassenwart", Members: []string{cem}})
	stopAda := e.listen(ada)
	e.run()
	e.run()
	if groups, _ := e.st.RoleGroups(e.ctx); len(groups) != 1 {
		t.Fatalf("unbound too soon: %v", groups)
	}
	if res := e.run(); res != (Result{Unbound: 1}) {
		t.Fatalf("run %+v", res)
	}
	list, err := e.st.Conversations(e.ctx, bob)
	if err != nil || len(list) != 1 || list[0].Role != nil || len(list[0].Members) != 2 || list[0].LastMessage == nil {
		t.Fatalf("after deleting the role %+v %v", list, err)
	}
	if evs := stopAda(); !slices.Equal(evs, []string{"conversation.updated"}) {
		t.Errorf("ada got %v", evs)
	}
	// Later runs leave the normal group alone.
	e.run()
	e.run()
	if got := e.conversations(bob); got[g.ID] == "" {
		t.Errorf("bob left: %v", got)
	}
	e.noPersonalData()
}

// An erasure removes the person from role groups; with the person gone
// from the directory, the next runs do not bring them back.
func TestErasedStaysOut(t *testing.T) {
	e := newEnv(t)
	g := e.roleGroup()
	if _, err := e.st.Erase(e.ctx, bob, e.clk.Now()); err != nil {
		t.Fatal(err)
	}
	e.core.SetMembers(fakecore.Member{Sub: ada, Name: "Ada"})
	for range 3 {
		e.run()
	}
	if got := e.members(g.ID); !slices.Equal(got, []string{ada}) {
		t.Fatalf("members %v", got)
	}
}

func (e *env) signedIn() []string {
	e.t.Helper()
	got, err := e.st.SessionSubjects(e.ctx, e.clk.Now())
	if err != nil {
		e.t.Fatal(err)
	}
	return got
}

// Acceptance 5: a signed-in subject missing from the directory, in no
// group, loses its sessions after two fetches at least 10 minutes apart,
// and its streams end; after one fetch nothing happens.
func TestMissingSignedOut(t *testing.T) {
	e := newEnv(t)
	e.core.SetMembers(fakecore.Member{Sub: ada, Name: "Ada"}, fakecore.Member{Sub: bob, Name: "Bob"}, fakecore.Member{Sub: cem, Name: "Cem"})
	e.listen(dora)
	for i := range 2 {
		if res := e.run(); res != (Result{}) {
			t.Fatalf("run %d: %+v", i+1, res)
		}
		if got := e.signedIn(); !slices.Contains(got, dora) || e.hub.Streams() != 1 {
			t.Fatalf("run %d: signed in %v, %d streams", i+1, got, e.hub.Streams())
		}
	}
	if res := e.run(); res != (Result{SignedOut: 1}) {
		t.Fatalf("third run %+v", res)
	}
	if got := e.signedIn(); slices.Contains(got, dora) || len(got) != 3 {
		t.Fatalf("signed in %v", got)
	}
	deadline := time.Now().Add(5 * time.Second)
	for e.hub.Streams() != 0 {
		if time.Now().After(deadline) {
			t.Fatal("stream of dora still open")
		}
		time.Sleep(time.Millisecond)
	}
	if e.hub.Present(dora) {
		t.Fatal("dora still present")
	}
	if res := e.run(); res != (Result{}) {
		t.Fatalf("later run %+v", res)
	}
	if !strings.Contains(e.logs.String(), `"signed_out":1`) {
		t.Errorf("log without count:\n%s", e.logs.String())
	}
	e.noPersonalData()
}

// TestSignOutRetried: if deleting the sessions fails, the subject stays
// due and the next run signs it out, without waiting for two fetches again.
func TestSignOutRetried(t *testing.T) {
	e := newEnv(t)
	e.core.SetMembers(fakecore.Member{Sub: ada, Name: "Ada"}, fakecore.Member{Sub: bob, Name: "Bob"}, fakecore.Member{Sub: cem, Name: "Cem"})
	for i := range 2 {
		if res := e.run(); res != (Result{}) {
			t.Fatalf("run %d: %+v", i+1, res)
		}
	}
	db, err := sql.Open("sqlite", e.db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`CREATE TRIGGER keep BEFORE DELETE ON sessions BEGIN SELECT RAISE(ABORT, 'kept'); END`); err != nil {
		t.Fatal(err)
	}
	if res := e.run(); res.SignedOut != 0 || !slices.Contains(e.signedIn(), dora) {
		t.Fatalf("third run with failing delete: %+v, signed in %v", res, e.signedIn())
	}
	if _, err := db.Exec(`DROP TRIGGER keep`); err != nil {
		t.Fatal(err)
	}
	if res := e.run(); res != (Result{SignedOut: 1}) {
		t.Fatalf("run after the failure: %+v", res)
	}
	if slices.Contains(e.signedIn(), dora) {
		t.Fatal("dora still signed in")
	}
	e.noPersonalData()
}

func TestRunStops(t *testing.T) {
	e := newEnv(t)
	ctx, cancel := context.WithCancel(e.ctx)
	done := make(chan struct{})
	go func() { defer close(done); e.r.Run(ctx) }()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop")
	}
}
