package coredir

import (
	"context"
	"errors"
	"net/http"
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
	members, next, err := decodeMembers([]byte(`{"members":[{"member":"p","given_name":"A","family_name":"B","member_number":null,"joined_on":"2020-01-01","left_on":null,"sub":"s"}],"next":"5"}`))
	if err != nil || next != "5" || len(members) != 1 || members[0] != (Member{Member: "p", GivenName: "A", FamilyName: "B"}) {
		t.Fatalf("%+v %q %v", members, next, err)
	}
	for _, body := range []string{`[]`, `{}`, `{"members":[{"given_name":"A"}]}`, `not json`} {
		if _, _, err := decodeMembers([]byte(body)); err == nil {
			t.Errorf("%s accepted", body)
		}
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
