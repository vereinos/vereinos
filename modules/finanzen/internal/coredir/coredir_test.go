package coredir

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/fakecore"
)

func TestRoleKnown(t *testing.T) {
	core := fakecore.New(t, "https://verein.example", "finanzen", "secret")
	c := New(Config{CoreURL: core.URL(), ClientID: "finanzen", ClientSecret: "secret", Client: &http.Client{Timeout: 5 * time.Second}})
	if ok, err := c.RoleKnown(context.Background(), "kassenwart"); !ok || err != nil {
		t.Fatalf("%v %v", ok, err)
	}
	if ok, err := c.RoleKnown(context.Background(), "jugendwart"); ok || err != nil {
		t.Fatalf("%v %v", ok, err)
	}
	for _, status := range []int{http.StatusInternalServerError, http.StatusForbidden} {
		core.SetRolesStatus(status)
		if _, err := c.RoleKnown(context.Background(), "kassenwart"); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("%d: %v", status, err)
		}
	}
	wrong := New(Config{CoreURL: core.URL(), ClientID: "finanzen", ClientSecret: "wrong", Client: &http.Client{Timeout: 5 * time.Second}})
	core.SetRolesStatus(0)
	if _, err := wrong.RoleKnown(context.Background(), "kassenwart"); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}

// TestRoles: ID and name in the order of the core, never the holders; a
// failing core or a body without roles is ErrUnavailable.
func TestRoles(t *testing.T) {
	core := fakecore.New(t, "https://verein.example", "finanzen", "secret")
	core.SetMembers("kassenwart", "sub-anna")
	c := New(Config{CoreURL: core.URL(), ClientID: "finanzen", ClientSecret: "secret", Client: &http.Client{Timeout: 5 * time.Second}})
	roles, err := c.Roles(context.Background())
	want := []Role{{"kassenwart", "Rolle kassenwart"}, {"vorstand", "Rolle vorstand"}}
	if err != nil || !slices.Equal(roles, want) {
		t.Fatalf("%v %v", roles, err)
	}
	core.SetRolesStatus(http.StatusBadGateway)
	if _, err := c.Roles(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	core.SetRolesStatus(0)
	deps := New(Config{CoreURL: core.URL() + "/api/v1/module/departments?", ClientID: "finanzen", ClientSecret: "secret", Client: &http.Client{Timeout: 5 * time.Second}})
	if _, err := deps.Roles(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}

// TestDepartments: ID and name in the order of the core, nothing else; a
// failing core is ErrUnavailable.
func TestDepartments(t *testing.T) {
	core := fakecore.New(t, "https://verein.example", "finanzen", "secret")
	c := New(Config{CoreURL: core.URL(), ClientID: "finanzen", ClientSecret: "secret", Client: &http.Client{Timeout: 5 * time.Second}})
	deps, err := c.Departments(context.Background())
	want := []Department{{"dep-chor", "Abteilung dep-chor"}, {"dep-fussball", "Abteilung dep-fussball"}}
	if err != nil || !slices.Equal(deps, want) {
		t.Fatalf("%v %v", deps, err)
	}
	core.SetDepartmentsStatus(http.StatusBadGateway)
	if _, err := c.Departments(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}

// TestDepartmentIDs: only the IDs; a failing core or a wrong secret is
// ErrUnavailable.
func TestDepartmentIDs(t *testing.T) {
	core := fakecore.New(t, "https://verein.example", "finanzen", "secret")
	c := New(Config{CoreURL: core.URL(), ClientID: "finanzen", ClientSecret: "secret", Client: &http.Client{Timeout: 5 * time.Second}})
	ids, err := c.DepartmentIDs(context.Background())
	if err != nil || !slices.Equal(ids, []string{"dep-chor", "dep-fussball"}) {
		t.Fatalf("%v %v", ids, err)
	}
	core.SetDepartmentsStatus(http.StatusInternalServerError)
	if _, err := c.DepartmentIDs(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	core.SetDepartmentsStatus(0)
	wrong := New(Config{CoreURL: core.URL(), ClientID: "finanzen", ClientSecret: "wrong", Client: &http.Client{Timeout: 5 * time.Second}})
	if _, err := wrong.DepartmentIDs(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	// A body without departments does not fit the contract.
	roles := New(Config{CoreURL: core.URL() + "/api/v1/module/roles?", ClientID: "finanzen", ClientSecret: "secret", Client: &http.Client{Timeout: 5 * time.Second}})
	if _, err := roles.DepartmentIDs(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}

// TestRolesOf: the holders are read once per MaxAge, then revalidated
// with If-None-Match; a removed holder or a deleted role is gone after
// MaxAge, and a failing core is ErrUnavailable even with holders in the
// cache (AK 9).
func TestRolesOf(t *testing.T) {
	core := fakecore.New(t, "https://verein.example", "finanzen", "secret")
	core.SetRoles("festkasse", "jugend", "vorstand")
	core.SetMembers("festkasse", "sub-a", "sub-b")
	core.SetMembers("jugend", "sub-a")
	now := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	c := New(Config{CoreURL: core.URL(), ClientID: "finanzen", ClientSecret: "secret", Client: &http.Client{Timeout: 5 * time.Second},
		Now: func() time.Time { return now }})
	ctx := context.Background()
	roles := func(sub string) map[string]bool {
		t.Helper()
		r, err := c.RolesOf(ctx, sub)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := roles("sub-a"); len(r) != 2 || !r["festkasse"] || !r["jugend"] {
		t.Fatalf("%v", r)
	}
	if r := roles("sub-b"); len(r) != 1 || !r["festkasse"] {
		t.Fatalf("%v", r)
	}
	if r := roles("holder-of-vorstand"); !r["vorstand"] {
		t.Fatalf("%v", r)
	}
	if calls, _ := core.RoleCalls(); calls != 1 {
		t.Fatalf("%d calls within MaxAge", calls)
	}
	now = now.Add(MaxAge)
	roles("sub-a")
	if calls, notModified := core.RoleCalls(); calls != 2 || notModified != 1 {
		t.Fatalf("%d calls, %d not modified", calls, notModified)
	}
	core.SetMembers("festkasse", "sub-b")
	core.SetRoles("festkasse", "vorstand")
	if r := roles("sub-a"); len(r) != 2 {
		t.Fatalf("cached: %v", r)
	}
	now = now.Add(MaxAge - time.Second)
	if r := roles("sub-a"); len(r) != 2 {
		t.Fatalf("cached: %v", r)
	}
	now = now.Add(time.Second)
	if r := roles("sub-a"); len(r) != 0 {
		t.Fatalf("after MaxAge: %v", r)
	}
	for _, status := range []int{http.StatusForbidden, http.StatusInternalServerError} {
		core.SetRolesStatus(status)
		now = now.Add(MaxAge)
		if _, err := c.RolesOf(ctx, "sub-b"); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("%d: %v", status, err)
		}
	}
	// Within RetryAfter of a failure it does not ask again, not even a
	// core that is back.
	core.SetRolesStatus(0)
	calls, _ := core.RoleCalls()
	now = now.Add(RetryAfter - time.Second)
	if _, err := c.RolesOf(ctx, "sub-b"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("within RetryAfter: %v", err)
	}
	if n, _ := core.RoleCalls(); n != calls {
		t.Fatalf("asked within RetryAfter: %d", n-calls)
	}
	now = now.Add(time.Second)
	if r := roles("sub-b"); !r["festkasse"] {
		t.Fatalf("%v", r)
	}
}

// testLimit is Config.Timeout in the tests of a hanging core; slack is
// the room a test gives a call beyond it on a busy machine.
const (
	testLimit = 200 * time.Millisecond
	slack     = time.Second
)

// newHangClient is a client of core with the time limit testLimit, the
// 15 s of the HTTP client in main.go and clock.
func newHangClient(core *fakecore.Core, clock *clubClock, logs *bytes.Buffer) *Client {
	return New(Config{CoreURL: core.URL(), ClientID: "finanzen", ClientSecret: "secret", Client: &http.Client{Timeout: 15 * time.Second},
		Timeout: testLimit, Now: clock.Now, Logger: slog.New(slog.NewTextHandler(logs, nil))})
}

// waitRoleCalls waits until the fake core counted n requests to the role
// directory.
func waitRoleCalls(t *testing.T, core *fakecore.Core, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if calls, _ := core.RoleCalls(); calls >= n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the core got no request %d", n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// roleCalls is the number of requests to the role directory so far.
func roleCalls(core *fakecore.Core) int {
	n, _ := core.RoleCalls()
	return n
}

// idle reports whether no fetch of the holders runs.
func (c *Client) idle() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.fetching == nil
}

// rolesResult is the answer of one call of RolesOf.
type rolesResult struct {
	roles map[string]bool
	err   error
}

// rolesOfAll calls RolesOf n times at once and returns the answers once
// all have ended.
func rolesOfAll(c *Client, n int, sub string) []rolesResult {
	out := make([]rolesResult, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out[i].roles, out[i].err = c.RolesOf(context.Background(), sub)
		}()
	}
	wg.Wait()
	return out
}

// TestCoreTimeout: the documented limit, and 0 in Config is it.
func TestCoreTimeout(t *testing.T) {
	if CoreTimeout != 3*time.Second {
		t.Fatalf("CoreTimeout = %v", CoreTimeout)
	}
	if c := New(Config{}); c.cfg.Timeout != CoreTimeout {
		t.Fatalf("default Timeout = %v", c.cfg.Timeout)
	}
}

// TestRolesOfCoreHangs: with a core that hangs, 20 calls at once share
// one fetch and end after at most the limit, without rights, unless the
// holders are fresh: within MaxAge from the start of the fetch that read
// them the core is not asked; from MaxAge on the holders of before never
// come back, not even while the fetch hangs (a–c, AK 1, 2, 4).
func TestRolesOfCoreHangs(t *testing.T) {
	for _, tc := range []struct {
		name  string
		prime bool          // a good fetch at t0 first
		at    time.Duration // the clock after t0 while the core hangs
		fresh bool          // the holders of t0 count
	}{
		{"first fetch", false, 0, false},
		{"fresh holders", true, MaxAge - time.Second, true},
		{"just before MaxAge", true, MaxAge - time.Nanosecond, true},
		{"at MaxAge", true, MaxAge, false},
		{"past MaxAge", true, MaxAge + time.Second, false},
		{"long past MaxAge", true, 10 * MaxAge, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			core := fakecore.New(t, "https://verein.example", "finanzen", "secret")
			core.SetRoles("festkasse")
			core.SetMembers("festkasse", "sub-a")
			clock := &clubClock{now: time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)}
			var logs bytes.Buffer
			c := newHangClient(core, clock, &logs)
			if tc.prime {
				if r, err := c.RolesOf(context.Background(), "sub-a"); err != nil || !r["festkasse"] {
					t.Fatalf("prime: %v %v", r, err)
				}
			}
			release := core.HoldRoles()
			defer release()
			// The role is taken away; the hanging core never says so.
			core.SetMembers("festkasse")
			clock.add(tc.at)
			before := roleCalls(core)
			start := time.Now()
			got := rolesOfAll(c, 20, "sub-a")
			if d := time.Since(start); d > testLimit+slack {
				t.Fatalf("took %v", d)
			}
			for i, g := range got {
				switch {
				case tc.fresh && (g.err != nil || len(g.roles) != 1 || !g.roles["festkasse"]):
					t.Fatalf("call %d: %v %v, want the fresh holders", i, g.roles, g.err)
				case !tc.fresh && (!errors.Is(g.err, ErrUnavailable) || g.roles != nil):
					t.Fatalf("call %d: %v %v, want ErrUnavailable", i, g.roles, g.err)
				}
			}
			want := 1
			if tc.fresh {
				want = 0
			}
			if n := roleCalls(core) - before; n != want {
				t.Fatalf("%d requests to the core, want %d", n, want)
			}
			if !c.idle() {
				t.Fatal("a fetch still runs")
			}
			// Within RetryAfter the core is not asked again.
			if !tc.fresh {
				clock.add(RetryAfter - time.Second)
				if _, err := c.RolesOf(context.Background(), "sub-a"); !errors.Is(err, ErrUnavailable) {
					t.Fatalf("within RetryAfter: %v", err)
				}
				if n := roleCalls(core) - before; n != 1 {
					t.Fatalf("asked within RetryAfter: %d", n)
				}
			}
		})
	}
}

// TestRolesOfPauseFromEnd: the pause RetryAfter of a fetch that fails at
// the limit starts at its end, not its start (AK 1).
func TestRolesOfPauseFromEnd(t *testing.T) {
	core := fakecore.New(t, "https://verein.example", "finanzen", "secret")
	core.SetMembers("kassenwart", "sub-a")
	release := core.HoldRoles()
	clock := &clubClock{now: time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)}
	var logs bytes.Buffer
	c := newHangClient(core, clock, &logs)
	first := make(chan error, 1)
	start := time.Now()
	go func() {
		_, err := c.RolesOf(context.Background(), "sub-a")
		first <- err
	}()
	waitRoleCalls(t, core, 1)
	// The clock runs on while the fetch hangs.
	clock.add(10 * time.Second)
	if err := <-first; !errors.Is(err, ErrUnavailable) {
		t.Fatalf("hanging core: %v", err)
	}
	if d := time.Since(start); d < testLimit || d > testLimit+slack {
		t.Fatalf("took %v, want about %v", d, testLimit)
	}
	release()
	clock.add(RetryAfter - time.Second)
	if _, err := c.RolesOf(context.Background(), "sub-a"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("within RetryAfter from the end: %v", err)
	}
	if n := roleCalls(core); n != 1 {
		t.Fatalf("asked within RetryAfter from the end: %d", n)
	}
	clock.add(time.Second)
	if r, err := c.RolesOf(context.Background(), "sub-a"); err != nil || !r["kassenwart"] {
		t.Fatalf("after RetryAfter: %v %v", r, err)
	}
}

// TestRolesOfShared: 20 calls during one held fetch get the same answer
// of that one fetch, with the core back in time or with ErrUnavailable
// after at most the limit when it is not (e, AK 2).
func TestRolesOfShared(t *testing.T) {
	for _, tc := range []struct {
		name    string
		release bool
	}{
		{"core answers", true},
		{"core hangs past the limit", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			core := fakecore.New(t, "https://verein.example", "finanzen", "secret")
			core.SetRoles("festkasse", "jugend")
			core.SetMembers("festkasse", "sub-a")
			core.SetMembers("jugend", "sub-a", "sub-b")
			clock := &clubClock{now: time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)}
			var logs bytes.Buffer
			c := newHangClient(core, clock, &logs)
			// The limit must not end the held fetch before the release.
			if tc.release {
				c.cfg.Timeout = 10 * time.Second
			}
			release := core.HoldRoles()
			defer release()
			const n = 20
			got := make(chan rolesResult, n)
			start := time.Now()
			for range n {
				go func() {
					r, err := c.RolesOf(context.Background(), "sub-a")
					got <- rolesResult{r, err}
				}()
			}
			waitRoleCalls(t, core, 1)
			if tc.release {
				// Let all 20 queue up behind the one fetch.
				time.Sleep(50 * time.Millisecond)
				release()
			}
			for range n {
				g := <-got
				switch {
				case tc.release && (g.err != nil || len(g.roles) != 2 || !g.roles["festkasse"] || !g.roles["jugend"]):
					t.Fatalf("%v %v", g.roles, g.err)
				case !tc.release && (!errors.Is(g.err, ErrUnavailable) || g.roles != nil):
					t.Fatalf("%v %v", g.roles, g.err)
				}
			}
			if d := time.Since(start); !tc.release && d > testLimit+slack {
				t.Fatalf("took %v", d)
			}
			if calls := roleCalls(core); calls != 1 {
				t.Fatalf("%d requests to the core", calls)
			}
		})
	}
}

// TestRolesOfCallerGivesUp: the caller that started the fetch gives up
// and returns at once; the fetch goes on, a second caller gets its
// answer and nobody asks the core again (f, AK 3).
func TestRolesOfCallerGivesUp(t *testing.T) {
	core := fakecore.New(t, "https://verein.example", "finanzen", "secret")
	core.SetMembers("kassenwart", "sub-a")
	release := core.HoldRoles()
	defer release()
	clock := &clubClock{now: time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)}
	var logs bytes.Buffer
	c := newHangClient(core, clock, &logs)
	c.cfg.Timeout = 10 * time.Second
	ctx, cancel := context.WithCancel(context.Background())
	leader := make(chan error, 1)
	go func() {
		_, err := c.RolesOf(ctx, "sub-a")
		leader <- err
	}()
	waitRoleCalls(t, core, 1)
	second := make(chan rolesResult, 1)
	go func() {
		r, err := c.RolesOf(context.Background(), "sub-a")
		second <- rolesResult{r, err}
	}()
	start := time.Now()
	cancel()
	if err := <-leader; !errors.Is(err, ErrUnavailable) || !errors.Is(err, context.Canceled) {
		t.Fatalf("leader: %v", err)
	}
	if d := time.Since(start); d > slack {
		t.Fatalf("the leader took %v to give up", d)
	}
	if c.idle() {
		t.Fatal("giving up ended the fetch")
	}
	release()
	if g := <-second; g.err != nil || !g.roles["kassenwart"] {
		t.Fatalf("second: %v %v", g.roles, g.err)
	}
	if calls := roleCalls(core); calls != 1 {
		t.Fatalf("%d requests to the core", calls)
	}
	if r, err := c.RolesOf(context.Background(), "sub-a"); err != nil || !r["kassenwart"] {
		t.Fatalf("after: %v %v", r, err)
	}
	if calls := roleCalls(core); calls != 1 {
		t.Fatalf("%d requests to the core after", calls)
	}
}

// TestRolesOfManyGiveUp: 200 callers that give up while the core hangs
// leave one fetch behind, no goroutine of their own, and that fetch ends
// with the limit (f).
func TestRolesOfManyGiveUp(t *testing.T) {
	core := fakecore.New(t, "https://verein.example", "finanzen", "secret")
	release := core.HoldRoles()
	defer release()
	clock := &clubClock{now: time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)}
	var logs bytes.Buffer
	c := newHangClient(core, clock, &logs)
	c.cfg.Timeout = time.Second
	base := runtime.NumGoroutine()
	const n = 200
	var wg sync.WaitGroup
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
			defer cancel()
			if _, err := c.RolesOf(ctx, "sub-a"); !errors.Is(err, ErrUnavailable) {
				t.Errorf("%v", err)
			}
		}()
	}
	wg.Wait()
	waitRoleCalls(t, core, 1)
	if calls := roleCalls(core); calls != 1 {
		t.Fatalf("%d requests to the core", calls)
	}
	// The one fetch, its HTTP connection and the handler of the fake core.
	if g := runtime.NumGoroutine() - base; g > 10 {
		t.Fatalf("%d goroutines more after %d callers gave up", g, n)
	}
	deadline := time.Now().Add(c.cfg.Timeout + slack)
	for !c.idle() {
		if time.Now().After(deadline) {
			t.Fatal("the fetch outlived the limit")
		}
		time.Sleep(5 * time.Millisecond)
	}
	deadline = time.Now().Add(slack)
	for runtime.NumGoroutine() > base+2 {
		if time.Now().After(deadline) {
			t.Fatalf("%d goroutines, %d before", runtime.NumGoroutine(), base)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestRolesOfRevoked: a role taken away at the core counts at the latest
// MaxAge after the start of the fetch that read it, even if that fetch
// took nearly the limit and the core hangs from then on (d).
func TestRolesOfRevoked(t *testing.T) {
	for _, tc := range []struct {
		name  string
		hangs bool // the core hangs after the role is taken away
	}{
		{"core answers", false},
		{"core hangs", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			core := fakecore.New(t, "https://verein.example", "finanzen", "secret")
			core.SetRoles("festkasse")
			core.SetMembers("festkasse", "sub-a")
			clock := &clubClock{now: time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)}
			t0 := clock.Now()
			var logs bytes.Buffer
			c := newHangClient(core, clock, &logs)
			c.cfg.Timeout = 10 * time.Second
			// A slow fetch from t0: the core answers late, the role is
			// taken away right after.
			release := core.HoldRoles()
			first := make(chan rolesResult, 1)
			go func() {
				r, err := c.RolesOf(context.Background(), "sub-a")
				first <- rolesResult{r, err}
			}()
			waitRoleCalls(t, core, 1)
			clock.add(CoreTimeout - time.Millisecond)
			release()
			if g := <-first; g.err != nil || !g.roles["festkasse"] {
				t.Fatalf("first: %v %v", g.roles, g.err)
			}
			core.SetMembers("festkasse")
			revoked := clock.Now()
			if tc.hangs {
				defer core.HoldRoles()()
				c.cfg.Timeout = testLimit
			}
			clock.add(t0.Add(MaxAge - time.Millisecond).Sub(clock.Now()))
			if r, err := c.RolesOf(context.Background(), "sub-a"); err != nil || !r["festkasse"] {
				t.Fatalf("before MaxAge: %v %v", r, err)
			}
			clock.add(time.Millisecond)
			r, err := c.RolesOf(context.Background(), "sub-a")
			if r["festkasse"] {
				t.Fatalf("at MaxAge: still %v", r)
			}
			if tc.hangs != errors.Is(err, ErrUnavailable) {
				t.Fatalf("at MaxAge: %v %v", r, err)
			}
			if d := clock.Now().Sub(revoked); d > MaxAge+CoreTimeout {
				t.Fatalf("took effect %v after", d)
			}
		})
	}
}

// panicky is a transport that panics on its first request.
type panicky struct {
	done atomic.Bool
}

func (p *panicky) RoundTrip(r *http.Request) (*http.Response, error) {
	if !p.done.Swap(true) {
		panic("broken transport with secret-holder")
	}
	return http.DefaultTransport.RoundTrip(r)
}

// TestRolesOfPanic: a fetch that panics counts as a failure, frees the
// fetch, keeps the module alive and logs type and stack of the panic but
// not its value.
func TestRolesOfPanic(t *testing.T) {
	core := fakecore.New(t, "https://verein.example", "finanzen", "secret")
	core.SetMembers("kassenwart", "sub-a")
	clock := &clubClock{now: time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)}
	var logs bytes.Buffer
	c := newHangClient(core, clock, &logs)
	c.cfg.Client = &http.Client{Timeout: 15 * time.Second, Transport: &panicky{}}
	if r, err := c.RolesOf(context.Background(), "sub-a"); !errors.Is(err, ErrUnavailable) || r != nil {
		t.Fatalf("%v %v", r, err)
	}
	if !c.idle() {
		t.Fatal("the fetch was not freed")
	}
	log := logs.String()
	for _, want := range []string{"panicked", "type=string", "stack=", "refreshHolders"} {
		if !strings.Contains(log, want) {
			t.Errorf("log lacks %q: %s", want, log)
		}
	}
	if strings.Contains(log, "secret-holder") {
		t.Fatalf("log holds the panic value: %s", log)
	}
	clock.add(RetryAfter)
	if r, err := c.RolesOf(context.Background(), "sub-a"); err != nil || !r["kassenwart"] {
		t.Fatalf("after RetryAfter: %v %v", r, err)
	}
}

// TestDirectoryTimeout: Roles, RoleKnown, Departments and DepartmentIDs
// end after at most the limit with ErrUnavailable when the core hangs
// (AK 5).
func TestDirectoryTimeout(t *testing.T) {
	for _, tc := range []struct {
		name string
		hold func(*fakecore.Core) func()
		call func(*Client) error
	}{
		{"Roles", (*fakecore.Core).HoldRoles, func(c *Client) error { _, err := c.Roles(context.Background()); return err }},
		{"RoleKnown", (*fakecore.Core).HoldRoles, func(c *Client) error { _, err := c.RoleKnown(context.Background(), "kassenwart"); return err }},
		{"Departments", (*fakecore.Core).HoldDepartments, func(c *Client) error { _, err := c.Departments(context.Background()); return err }},
		{"DepartmentIDs", (*fakecore.Core).HoldDepartments, func(c *Client) error { _, err := c.DepartmentIDs(context.Background()); return err }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			core := fakecore.New(t, "https://verein.example", "finanzen", "secret")
			defer tc.hold(core)()
			clock := &clubClock{now: time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)}
			var logs bytes.Buffer
			c := newHangClient(core, clock, &logs)
			start := time.Now()
			if err := tc.call(c); !errors.Is(err, ErrUnavailable) || !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("%v", err)
			}
			if d := time.Since(start); d < testLimit || d > testLimit+slack {
				t.Fatalf("took %v, want about %v", d, testLimit)
			}
		})
	}
}
