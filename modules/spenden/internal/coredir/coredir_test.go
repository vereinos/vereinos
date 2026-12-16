package coredir

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/spenden/internal/fakecore"
)

func pseudo(name string) string { return name + strings.Repeat("_", 43-len(name)) }

func newClient(t *testing.T) (*Client, *fakecore.Core, *clubClock) {
	t.Helper()
	core := fakecore.New(t, "https://verein.example", "spenden", "secret")
	clock := &clubClock{now: time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)}
	c := New(Config{CoreURL: core.URL(), ClientID: "spenden", ClientSecret: "secret", Client: &http.Client{Timeout: 5 * time.Second},
		Now: clock.Now})
	return c, core, clock
}

// TestMembers: every page, sorted, only the four fields; cached while
// fresh, ETags afterwards.
func TestMembers(t *testing.T) {
	ctx := context.Background()
	c, core, now := newClient(t)
	core.SetMembers(2, pseudo("c"), pseudo("a"), pseudo("b"))
	list, err := c.Members(ctx)
	if err != nil || len(list) != 3 {
		t.Fatalf("%v %v", list, err)
	}
	if list[0].FamilyName != "Nachname0" || list[0].Member != pseudo("c") || *list[0].MemberNumber != "M-4711-0" {
		t.Fatalf("%+v", list[0])
	}
	if core.RegisterFetches() != 2 {
		t.Fatalf("fetches %d", core.RegisterFetches())
	}
	if ok, err := c.MemberKnown(ctx, pseudo("b")); !ok || err != nil {
		t.Fatalf("%v %v", ok, err)
	}
	if core.RegisterFetches() != 2 {
		t.Fatal("fresh cache asked the core")
	}
	// Missing: asked again only after RetryAfter.
	if ok, _ := c.MemberKnown(ctx, pseudo("x")); ok || core.RegisterFetches() != 2 {
		t.Fatal("missing member within RetryAfter")
	}
	now.add(RetryAfter)
	if ok, _ := c.MemberKnown(ctx, pseudo("x")); ok || core.RegisterFetches() != 4 {
		t.Fatalf("fetches %d", core.RegisterFetches())
	}
	c.ForgetMember(pseudo("a"))
	core.SetMembers(2, pseudo("c"), pseudo("b"))
	if ok, _ := c.MemberKnown(ctx, pseudo("a")); ok {
		t.Fatal("forgotten member still known")
	}
}

// TestStale: during an outage the cache answers up to StaleFor; a 401
// drops it at once.
func TestStale(t *testing.T) {
	ctx := context.Background()
	c, core, now := newClient(t)
	core.SetMembers(1000, pseudo("a"))
	if _, err := c.Members(ctx); err != nil {
		t.Fatal(err)
	}
	core.SetRegisterStatus(http.StatusServiceUnavailable)
	now.add(FreshFor)
	if list, err := c.Members(ctx); err != nil || len(list) != 1 {
		t.Fatalf("stale %v %v", list, err)
	}
	now.add(StaleFor)
	if _, err := c.Members(ctx); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("past StaleFor: %v", err)
	}
	core.SetRegisterStatus(0)
	if _, err := c.Members(ctx); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("within FailRetryAfter: %v", err)
	}
	now.add(FailRetryAfter)
	if _, err := c.Members(ctx); err != nil {
		t.Fatal(err)
	}
	core.SetRegisterStatus(http.StatusUnauthorized)
	now.add(FreshFor)
	if _, err := c.MemberKnown(ctx, pseudo("a")); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("401: %v", err)
	}
	if c.members != nil {
		t.Fatal("401 kept the cache")
	}
}

// TestExpire: the timer drops the cache StaleFor after the last answer
// even when nobody asks, but not after a newer answer.
func TestExpire(t *testing.T) {
	ctx := context.Background()
	c, core, _ := newClient(t)
	core.SetMembers(1000, pseudo("a"))
	if _, err := c.Members(ctx); err != nil {
		t.Fatal(err)
	}
	if c.drop == nil {
		t.Fatal("no timer")
	}
	old := c.gen
	c.ForgetMember("")
	if _, err := c.Members(ctx); err != nil {
		t.Fatal(err)
	}
	c.expire(old)
	if c.members == nil {
		t.Fatal("an older timer dropped a newer answer")
	}
	c.expire(c.gen)
	if c.members != nil || c.drop != nil {
		t.Fatal("cache kept")
	}
}

func TestDecodeMembers(t *testing.T) {
	p, err := decodeMembers([]byte(`{"members":[{"member":"p","given_name":"A","family_name":"B","member_number":null,"joined_on":"2020-01-01","left_on":null,"sub":"s"}],"next":"5"}`))
	if err != nil || p.next != "5" || len(p.members) != 1 || p.members[0] != (Member{Member: "p", GivenName: "A", FamilyName: "B"}) || len(p.subs) != 1 ||
		p.subs["s"] != "p" || !p.accounts["p"] {
		t.Fatalf("%+v %v", p, err)
	}
	for _, body := range []string{`[]`, `{}`, `{"members":[{"given_name":"A"}]}`, `not json`} {
		if _, err := decodeMembers([]byte(body)); err == nil {
			t.Errorf("%s accepted", body)
		}
	}
	p, err = decodeMembers([]byte(`{"members":[{"member":"p","sub":"s"},{"member":"q","sub":"s"},{"member":"r","sub":null},{"member":"t","sub":""}],"next":null}`))
	if err != nil || len(p.subs) != 1 || p.subs["s"] != "" {
		t.Fatalf("account of two members: %v %v", p.subs, err)
	}
	// An account of two members still is an account of each; null and ""
	// are none.
	if !p.accounts["p"] || !p.accounts["q"] || p.accounts["r"] || p.accounts["t"] {
		t.Fatalf("accounts %v", p.accounts)
	}
	// The same member twice is still that member, as across pages.
	p, err = decodeMembers([]byte(`{"members":[{"member":"p","sub":"s"},{"member":"p","sub":"s"}],"next":null}`))
	if err != nil || p.subs["s"] != "p" {
		t.Fatalf("one member twice: %v %v", p.subs, err)
	}
}

// TestMemberOfSub: the member of an account over every page; none for an
// unknown account, an empty one or one of two members (also across
// pages); from the cache while fresh, ErrUnavailable as soon as it is
// older than FreshFor and the core is down, while Members still answers
// from it; ForgetMember drops it.
func TestMemberOfSub(t *testing.T) {
	ctx := context.Background()
	c, core, now := newClient(t)
	// fakecore: member i has the account sub-member-<i>.
	core.SetMembers(2, pseudo("a"), pseudo("b"), pseudo("c"))
	for _, tc := range []struct {
		sub, member string
		ok          bool
	}{
		{"sub-member-0", pseudo("a"), true},
		{"sub-member-2", pseudo("c"), true},
		{"sub-member-9", "", false},
		{"", "", false},
		{pseudo("a"), "", false},
	} {
		m, ok, err := c.MemberOfSub(ctx, tc.sub)
		if m != tc.member || ok != tc.ok || err != nil {
			t.Errorf("%q: %q %v %v", tc.sub, m, ok, err)
		}
	}
	if core.RegisterFetches() != 2 {
		t.Fatalf("fresh cache asked the core: %d", core.RegisterFetches())
	}
	core.SetRegisterStatus(http.StatusBadGateway)
	now.add(FreshFor)
	if _, ok, err := c.MemberOfSub(ctx, "sub-member-1"); ok || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("older than FreshFor: %v %v", ok, err)
	}
	if list, err := c.Members(ctx); err != nil || len(list) != 3 {
		t.Fatalf("Members within StaleFor: %v %v", list, err)
	}
	core.SetRegisterStatus(0)
	now.add(FailRetryAfter)
	if _, ok, _ := c.MemberOfSub(ctx, "sub-member-1"); !ok {
		t.Fatal("after the outage")
	}
	c.ForgetMember("")
	if c.subs != nil {
		t.Fatal("ForgetMember kept the accounts")
	}
}

// TestMemberOfSubAcrossPages: an account two pages name for different
// members is none.
func TestMemberOfSubAcrossPages(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("cursor") == "" {
			_, _ = w.Write([]byte(`{"members":[{"member":"p","given_name":"A","family_name":"B","sub":"s"},{"member":"u","given_name":"A","family_name":"B","sub":"t"}],"next":"1"}`))
			return
		}
		_, _ = w.Write([]byte(`{"members":[{"member":"q","given_name":"A","family_name":"B","sub":"s"}],"next":null}`))
	}))
	t.Cleanup(srv.Close)
	c := New(Config{CoreURL: srv.URL, Client: &http.Client{Timeout: 5 * time.Second}})
	if m, ok, err := c.MemberOfSub(context.Background(), "s"); ok || m != "" || err != nil {
		t.Fatalf("ambiguous: %q %v %v", m, ok, err)
	}
	if m, ok, err := c.MemberOfSub(context.Background(), "t"); !ok || m != "u" || err != nil {
		t.Fatalf("%q %v %v", m, ok, err)
	}
}

func TestRoleKnown(t *testing.T) {
	c, core, _ := newClient(t)
	if ok, err := c.RoleKnown(context.Background(), "kassenwart"); !ok || err != nil {
		t.Fatalf("%v %v", ok, err)
	}
	if ok, err := c.RoleKnown(context.Background(), "jugendwart"); ok || err != nil {
		t.Fatalf("%v %v", ok, err)
	}
	core.SetRolesStatus(http.StatusInternalServerError)
	if _, err := c.RoleKnown(context.Background(), "kassenwart"); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}

// TestAccountOf: a member with an account, one without, one not in the
// register; only from a fresh register, never bridging an outage.
func TestAccountOf(t *testing.T) {
	ctx := context.Background()
	c, core, now := newClient(t)
	core.SetMembers(2, pseudo("a"), pseudo("b"), pseudo("c"))
	core.SetNoAccount(pseudo("b"))
	for _, tc := range []struct {
		member string
		want   bool
	}{
		{pseudo("a"), true},
		{pseudo("b"), false},
		{pseudo("c"), true},
		{pseudo("x"), false},
	} {
		if got, err := c.AccountOf(ctx, tc.member); got != tc.want || err != nil {
			t.Errorf("%s: %v %v", tc.member, got, err)
		}
	}
	if core.RegisterFetches() != 2 {
		t.Fatalf("fresh cache asked the core: %d", core.RegisterFetches())
	}
	core.SetRegisterStatus(http.StatusServiceUnavailable)
	now.add(FreshFor - time.Second)
	if got, err := c.AccountOf(ctx, pseudo("a")); !got || err != nil {
		t.Fatalf("fresh: %v %v", got, err)
	}
	now.add(time.Second)
	if got, err := c.AccountOf(ctx, pseudo("a")); got || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("older than FreshFor: %v %v", got, err)
	}
	core.SetRegisterStatus(0)
	core.SetNoAccount(pseudo("a"))
	now.add(FailRetryAfter)
	if got, err := c.AccountOf(ctx, pseudo("a")); got || err != nil {
		t.Fatalf("account gone: %v %v", got, err)
	}
}

// testLimit is Config.Timeout of the tests with a core that hangs; slack
// is the room a call gets beyond it.
const (
	testLimit = 200 * time.Millisecond
	slack     = time.Second
)

// hangSetup is a client with the limit timeout against a fake core with
// the register a, b, c (page size 2), the clock and the log.
func hangSetup(t *testing.T, timeout time.Duration) (*Client, *fakecore.Core, *clubClock, *logBuffer) {
	t.Helper()
	c, core, clock, logs := clubSetup(t, 15*time.Second)
	c.cfg.Timeout = timeout
	core.SetMembers(2, pseudo("a"), pseudo("b"), pseudo("c"))
	return c, core, clock, logs
}

// waitFetches waits until the fake core counted n requests to the
// register.
func waitFetches(t *testing.T, core *fakecore.Core, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for core.RegisterFetches() < n {
		if time.Now().After(deadline) {
			t.Fatalf("the core got no request %d", n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// idle reports whether no fetch of the register runs.
func (c *Client) idle() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.fetching == nil
}

// waitIdle waits until no fetch of the register runs.
func waitIdle(t *testing.T, c *Client, within time.Duration) {
	t.Helper()
	deadline := time.Now().Add(within)
	for !c.idle() {
		if time.Now().After(deadline) {
			t.Fatal("the fetch outlived the limit")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// registerCall is one of the four methods that read the register; got is
// what it answers about member a, for comparing.
type registerCall struct {
	name string
	call func(context.Context, *Client) (got string, err error)
}

var registerCalls = []registerCall{
	{"Members", func(ctx context.Context, c *Client) (string, error) {
		list, err := c.Members(ctx)
		return fmt.Sprint(len(list)), err
	}},
	{"MemberKnown", func(ctx context.Context, c *Client) (string, error) {
		ok, err := c.MemberKnown(ctx, pseudo("a"))
		return fmt.Sprint(ok), err
	}},
	{"MemberOfSub", func(ctx context.Context, c *Client) (string, error) {
		m, _, err := c.MemberOfSub(ctx, "sub-member-0")
		return m, err
	}},
	{"AccountOf", func(ctx context.Context, c *Client) (string, error) {
		ok, err := c.AccountOf(ctx, pseudo("a"))
		return fmt.Sprint(ok), err
	}},
}

// registerWant is what each of registerCalls answers from the register
// of hangSetup.
var registerWant = map[string]string{"Members": "3", "MemberKnown": "true", "MemberOfSub": pseudo("a"), "AccountOf": "true"}

func TestLimits(t *testing.T) {
	if CoreTimeout != 3*time.Second || RegisterTimeout != 10*time.Second || FailRetryAfter != 3*time.Second {
		t.Fatalf("limits %v %v %v", CoreTimeout, RegisterTimeout, FailRetryAfter)
	}
	if c := New(Config{}); c.cfg.Timeout != CoreTimeout {
		t.Fatalf("Config{} has the limit %v", c.cfg.Timeout)
	}
}

// TestRegisterCoreHangs: without a cache each method ends after about the
// limit with ErrUnavailable; for FailRetryAfter from the end of that
// fetch (the clock ran on during it) nobody asks the core, then it is
// asked again (AK 1).
func TestRegisterCoreHangs(t *testing.T) {
	for _, tc := range registerCalls {
		t.Run(tc.name, func(t *testing.T) {
			c, core, clock, _ := hangSetup(t, testLimit)
			defer core.HoldRegister()()
			start := time.Now()
			res := make(chan error, 1)
			go func() { _, err := tc.call(context.Background(), c); res <- err }()
			waitFetches(t, core, 1)
			clock.add(10 * time.Second)
			if err := <-res; !errors.Is(err, ErrUnavailable) {
				t.Fatalf("%v", err)
			}
			if d := time.Since(start); d > testLimit+slack {
				t.Fatalf("took %v", d)
			}
			clock.add(FailRetryAfter - time.Second)
			for _, other := range registerCalls {
				start := time.Now()
				if _, err := other.call(context.Background(), c); !errors.Is(err, ErrUnavailable) {
					t.Fatalf("%s within the pause: %v", other.name, err)
				}
				if d := time.Since(start); d > testLimit/2 {
					t.Fatalf("%s within the pause took %v", other.name, d)
				}
			}
			if n := core.RegisterFetches(); n != 1 {
				t.Fatalf("%d fetches within the pause", n)
			}
			clock.add(time.Second)
			if _, err := tc.call(context.Background(), c); !errors.Is(err, ErrUnavailable) {
				t.Fatalf("after the pause: %v", err)
			}
			if n := core.RegisterFetches(); n != 2 {
				t.Fatalf("%d fetches after the pause", n)
			}
		})
	}
}

// TestRegisterShared: concurrent calls of all four methods share one
// fetch, whether the core answers or hangs past the limit (AK 2).
func TestRegisterShared(t *testing.T) {
	for _, tc := range []struct {
		name    string
		timeout time.Duration
		answers bool
	}{
		{"core answers", 10 * time.Second, true},
		{"core hangs", testLimit, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, core, _, _ := hangSetup(t, tc.timeout)
			release := core.HoldRegister()
			defer release()
			const n = 20
			type result struct {
				name, got string
				err       error
				took      time.Duration
			}
			results := make(chan result, n)
			start := time.Now()
			for i := range n {
				rc := registerCalls[i%len(registerCalls)]
				go func() {
					got, err := rc.call(context.Background(), c)
					results <- result{rc.name, got, err, time.Since(start)}
				}()
			}
			waitFetches(t, core, 1)
			if tc.answers {
				release()
			}
			for range n {
				r := <-results
				switch {
				case tc.answers && (r.err != nil || r.got != registerWant[r.name]):
					t.Errorf("%s: %q %v", r.name, r.got, r.err)
				case !tc.answers && (!errors.Is(r.err, ErrUnavailable) || r.took > testLimit+slack):
					t.Errorf("%s: %v after %v", r.name, r.err, r.took)
				}
			}
			// Page size 2: one fetch is two requests when the core answers.
			want := 1
			if tc.answers {
				want = 2
			}
			if got := core.RegisterFetches(); got != want {
				t.Fatalf("%d requests, want %d", got, want)
			}
		})
	}
}

// TestRegisterManyGiveUp: 200 callers that give up share one fetch, and
// no goroutine is left once it ended (AK 2).
func TestRegisterManyGiveUp(t *testing.T) {
	c, core, _, _ := hangSetup(t, time.Second)
	defer core.HoldRegister()()
	base := runtime.NumGoroutine()
	const n = 200
	var wg sync.WaitGroup
	for i := range n {
		rc := registerCalls[i%len(registerCalls)]
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
			defer cancel()
			if _, err := rc.call(ctx, c); !errors.Is(err, ErrUnavailable) {
				t.Errorf("%s: %v", rc.name, err)
			}
		})
	}
	wg.Wait()
	waitFetches(t, core, 1)
	if got := core.RegisterFetches(); got != 1 {
		t.Fatalf("%d requests to the core", got)
	}
	// The one fetch, its HTTP connection and the handler of the fake core.
	if g := runtime.NumGoroutine() - base; g > 10 {
		t.Fatalf("%d goroutines more after %d callers gave up", g, n)
	}
	waitIdle(t, c, c.cfg.Timeout+slack)
	deadline := time.Now().Add(slack)
	for runtime.NumGoroutine() > base+2 {
		if time.Now().After(deadline) {
			t.Fatalf("%d goroutines, %d before", runtime.NumGoroutine(), base)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestRegisterFailClosed: with a register older than FreshFor and a core
// that hangs, MemberOfSub, AccountOf and MemberKnown refuse, Members
// answers from it; a 401 drops it at once (AK 3).
func TestRegisterFailClosed(t *testing.T) {
	for _, tc := range []struct {
		name   string
		break_ func(*fakecore.Core) (release func())
		want   map[string]bool // method → answers
	}{
		{"core hangs", (*fakecore.Core).HoldRegister,
			map[string]bool{"Members": true, "MemberKnown": false, "MemberOfSub": false, "AccountOf": false}},
		{"401", func(core *fakecore.Core) func() {
			core.SetRegisterStatus(http.StatusUnauthorized)
			return func() {}
		}, map[string]bool{"Members": false, "MemberKnown": false, "MemberOfSub": false, "AccountOf": false}},
	} {
		for _, rc := range registerCalls {
			t.Run(tc.name+"/"+rc.name, func(t *testing.T) {
				c, core, clock, _ := hangSetup(t, testLimit)
				if _, err := c.Members(context.Background()); err != nil {
					t.Fatal(err)
				}
				defer tc.break_(core)()
				clock.add(FreshFor + time.Second)
				start := time.Now()
				got, err := rc.call(context.Background(), c)
				if tc.want[rc.name] {
					if err != nil || got != registerWant[rc.name] {
						t.Fatalf("%q %v", got, err)
					}
				} else if !errors.Is(err, ErrUnavailable) || got == registerWant[rc.name] {
					t.Fatalf("answered from the register of before: %q %v", got, err)
				}
				if d := time.Since(start); d > testLimit+slack {
					t.Fatalf("took %v", d)
				}
				if tc.name == "401" {
					c.mu.Lock()
					kept := c.members != nil
					c.mu.Unlock()
					if kept {
						t.Fatal("401 kept the cache")
					}
				}
			})
		}
	}
}

// TestRegisterFreshFromStart: a register counts as fetched when its
// fetch started, not when it ended.
func TestRegisterFreshFromStart(t *testing.T) {
	c, core, clock, _ := hangSetup(t, 10*time.Second)
	release := core.HoldRegister()
	res := make(chan error, 1)
	go func() { _, _, err := c.MemberOfSub(context.Background(), "sub-member-0"); res <- err }()
	waitFetches(t, core, 1)
	clock.add(FreshFor - time.Second)
	release()
	if err := <-res; err != nil {
		t.Fatal(err)
	}
	if _, ok, err := c.MemberOfSub(context.Background(), "sub-member-0"); !ok || err != nil {
		t.Fatalf("within FreshFor of the start: %v %v", ok, err)
	}
	fetches := core.RegisterFetches()
	clock.add(time.Second)
	if _, ok, err := c.MemberOfSub(context.Background(), "sub-member-0"); !ok || err != nil {
		t.Fatalf("%v %v", ok, err)
	}
	if core.RegisterFetches() == fetches {
		t.Fatal("a register older than FreshFor from the start of its fetch answered")
	}
}

// TestRegisterPanic: a fetch that panics counts as a failure, frees the
// fetch, keeps the module alive and logs type and stack of the panic but
// not its value (AK 4).
func TestRegisterPanic(t *testing.T) {
	c, _, clock, logs := hangSetup(t, testLimit)
	good := c.cfg.Client
	c.cfg.Client = &http.Client{Timeout: 15 * time.Second, Transport: panicTransport{}}
	if ok, err := c.MemberKnown(context.Background(), pseudo("a")); ok || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("%v %v", ok, err)
	}
	if !c.idle() {
		t.Fatal("the fetch was not freed")
	}
	log := logs.String()
	for _, want := range []string{"panicked", "type=string", "stack=", "refreshRegister"} {
		if !strings.Contains(log, want) {
			t.Errorf("log lacks %q: %s", want, log)
		}
	}
	if strings.Contains(log, "broken transport") {
		t.Fatalf("log holds the panic value: %s", log)
	}
	c.cfg.Client = good
	if _, err := c.Members(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("within FailRetryAfter: %v", err)
	}
	clock.add(FailRetryAfter)
	if list, err := c.Members(context.Background()); err != nil || len(list) != 3 {
		t.Fatalf("after FailRetryAfter: %v %v", list, err)
	}
}

// TestForgetDuringFetch: a fetch that started before ForgetMember writes
// nothing, its callers get ErrUnavailable, and the next call fetches
// afresh at once (AK 5).
func TestForgetDuringFetch(t *testing.T) {
	c, core, _, _ := hangSetup(t, 10*time.Second)
	release := core.HoldRegister()
	defer release()
	res := make(chan error, 1)
	go func() { _, err := c.MemberKnown(context.Background(), pseudo("a")); res <- err }()
	waitFetches(t, core, 1)
	c.ForgetMember(pseudo("a"))
	core.SetMembers(2, pseudo("b"), pseudo("c"))
	release()
	if err := <-res; !errors.Is(err, ErrUnavailable) {
		t.Fatalf("waiting caller: %v", err)
	}
	c.mu.Lock()
	kept := c.members != nil
	c.mu.Unlock()
	if kept {
		t.Fatal("the fetch from before ForgetMember wrote the cache")
	}
	fetches := core.RegisterFetches()
	if ok, err := c.MemberKnown(context.Background(), pseudo("a")); ok || err != nil {
		t.Fatalf("erased member: %v %v", ok, err)
	}
	if core.RegisterFetches() == fetches {
		t.Fatal("the core was not asked again")
	}
}

// TestRoleKnownAddressesHang: RoleKnown and Addresses end after about the
// limit with ErrUnavailable when the core hangs; Addresses stops after
// the first batch (AK 6).
func TestRoleKnownAddressesHang(t *testing.T) {
	var addressCalls atomic.Int32
	hang := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		addressCalls.Add(1)
		// Read to the end, so the server notices when the client gives up.
		_, _ = io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
	}))
	t.Cleanup(hang.Close)
	members := make([]string, MaxAddressBatch+1)
	for i := range members {
		members[i] = pseudo(fmt.Sprint("m", i))
	}
	for _, tc := range []struct {
		name  string
		call  func(*Client, *fakecore.Core) (calls func() int, err error)
		calls int
	}{
		{"RoleKnown", func(c *Client, core *fakecore.Core) (func() int, error) {
			defer core.HoldRoles()()
			_, err := c.RoleKnown(context.Background(), "kassenwart")
			return core.RoleCalls, err
		}, 1},
		{"Addresses", func(c *Client, _ *fakecore.Core) (func() int, error) {
			c.cfg.CoreURL = hang.URL
			res, err := c.Addresses(context.Background(), members)
			if len(res.Found) != 0 || len(res.Requests) != 0 {
				t.Errorf("%+v", res)
			}
			return func() int { return int(addressCalls.Load()) }, err
		}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, core, _, _ := hangSetup(t, testLimit)
			start := time.Now()
			calls, err := tc.call(c, core)
			if !errors.Is(err, ErrUnavailable) || !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("%v", err)
			}
			if d := time.Since(start); d < testLimit || d > testLimit+slack {
				t.Fatalf("took %v, want about %v", d, testLimit)
			}
			if n := calls(); n != tc.calls {
				t.Fatalf("%d requests", n)
			}
		})
	}
}

// TestMemberKnownPause: within FailRetryAfter of a failed fetch a fresh
// cache still answers MemberKnown, also for a missing pseudonym (false,
// nil); a cache that is no longer fresh does not (D5, AK 4).
func TestMemberKnownPause(t *testing.T) {
	ctx := context.Background()
	c, core, now := newClient(t)
	core.SetMembers(1000, pseudo("a"))
	if ok, err := c.MemberKnown(ctx, pseudo("a")); !ok || err != nil {
		t.Fatalf("%v %v", ok, err)
	}
	now.add(RetryAfter)
	core.SetRegisterStatus(http.StatusServiceUnavailable)
	if ok, err := c.MemberKnown(ctx, pseudo("x")); ok || err != nil {
		t.Fatalf("after the failed fetch: %v %v", ok, err)
	}
	if core.RegisterFetches() != 2 {
		t.Fatalf("fetches %d", core.RegisterFetches())
	}
	for _, tc := range []struct {
		member string
		want   bool
	}{{pseudo("x"), false}, {pseudo("a"), true}} {
		if ok, err := c.MemberKnown(ctx, tc.member); ok != tc.want || err != nil {
			t.Fatalf("%s within the pause: %v %v", tc.member, ok, err)
		}
	}
	if core.RegisterFetches() != 2 {
		t.Fatalf("the pause asked the core: %d fetches", core.RegisterFetches())
	}
	now.add(FreshFor)
	core.SetRegisterStatus(0)
	if _, err := c.MemberKnown(ctx, pseudo("x")); err != nil {
		t.Fatalf("after the pause: %v", err)
	}
	now.add(FreshFor)
	core.SetRegisterStatus(http.StatusServiceUnavailable)
	if _, err := c.MemberKnown(ctx, pseudo("a")); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("stale cache: %v", err)
	}
	if _, err := c.MemberKnown(ctx, pseudo("a")); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("stale cache within the pause: %v", err)
	}
}
