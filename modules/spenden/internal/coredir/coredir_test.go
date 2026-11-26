package coredir

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/modules/spenden/internal/fakecore"
)

func pseudo(name string) string { return name + strings.Repeat("_", 43-len(name)) }

func newClient(t *testing.T) (*Client, *fakecore.Core, *time.Time) {
	t.Helper()
	core := fakecore.New(t, "https://verein.example", "spenden", "secret")
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	c := New(Config{CoreURL: core.URL(), ClientID: "spenden", ClientSecret: "secret", Client: &http.Client{Timeout: 5 * time.Second},
		Now: func() time.Time { return now }})
	return c, core, &now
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
	*now = now.Add(RetryAfter)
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
	*now = now.Add(FreshFor)
	if list, err := c.Members(ctx); err != nil || len(list) != 1 {
		t.Fatalf("stale %v %v", list, err)
	}
	*now = now.Add(StaleFor)
	if _, err := c.Members(ctx); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("past StaleFor: %v", err)
	}
	core.SetRegisterStatus(0)
	if _, err := c.Members(ctx); err != nil {
		t.Fatal(err)
	}
	core.SetRegisterStatus(http.StatusUnauthorized)
	*now = now.Add(FreshFor)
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
	*now = now.Add(FreshFor)
	if _, ok, err := c.MemberOfSub(ctx, "sub-member-1"); ok || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("older than FreshFor: %v %v", ok, err)
	}
	if list, err := c.Members(ctx); err != nil || len(list) != 3 {
		t.Fatalf("Members within StaleFor: %v %v", list, err)
	}
	core.SetRegisterStatus(0)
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
	*now = now.Add(FreshFor - time.Second)
	if got, err := c.AccountOf(ctx, pseudo("a")); !got || err != nil {
		t.Fatalf("fresh: %v %v", got, err)
	}
	*now = now.Add(time.Second)
	if got, err := c.AccountOf(ctx, pseudo("a")); got || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("older than FreshFor: %v %v", got, err)
	}
	core.SetRegisterStatus(0)
	core.SetNoAccount(pseudo("a"))
	if got, err := c.AccountOf(ctx, pseudo("a")); got || err != nil {
		t.Fatalf("account gone: %v %v", got, err)
	}
}
