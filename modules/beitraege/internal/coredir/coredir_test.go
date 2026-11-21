package coredir

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/modules/beitraege/internal/fakecore"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }
func newClock() *clock                   { return &clock{t: time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)} }
func client(core *fakecore.Core, c *clock) *Client {
	return New(Config{CoreURL: core.URL(), ClientID: "beitraege", ClientSecret: "secret", Client: &http.Client{Timeout: 5 * time.Second}, Now: c.now})
}

func TestFeeTypes(t *testing.T) {
	ctx := context.Background()
	core := fakecore.New(t, "https://verein.example", "beitraege", "secret")
	core.SetFeeTypes("ft-a", "ft-b")
	clk := newClock()
	c := client(core, clk)
	const path = "/api/v1/module/departments"
	for _, tc := range []struct {
		id    string
		known bool
	}{{"ft-a", true}, {"ft-b", true}, {"ft-x", false}} {
		if ok, err := c.FeeTypeKnown(ctx, tc.id); err != nil || ok != tc.known {
			t.Fatalf("%s: %v %v", tc.id, ok, err)
		}
	}
	if n := core.Fetches(path); n != 1 {
		t.Fatalf("fetches %d, want 1 (fresh cache, missing ID within RetryAfter)", n)
	}
	// A new fee type in the core is found when it is asked for.
	core.SetFeeTypes("ft-a", "ft-b", "ft-c")
	clk.advance(RetryAfter)
	if ok, err := c.FeeTypeKnown(ctx, "ft-c"); err != nil || !ok {
		t.Fatalf("ft-c: %v %v", ok, err)
	}
	// After FreshFor the core is asked again, with the ETag: 304.
	clk.advance(FreshFor)
	if ok, err := c.FeeTypeKnown(ctx, "ft-a"); err != nil || !ok {
		t.Fatalf("ft-a: %v %v", ok, err)
	}
	if n, inm := core.Fetches(path), core.IfNoneMatch(); n != 3 || len(inm) != 2 {
		t.Fatalf("fetches %d, If-None-Match %v", n, inm)
	}
}

func TestRegisterPages(t *testing.T) {
	ctx := context.Background()
	core := fakecore.New(t, "https://verein.example", "beitraege", "secret")
	var members []string
	for i := range 25 {
		members = append(members, "member-"+strconv.Itoa(i))
	}
	core.SetMembers(10, members...)
	clk := newClock()
	c := client(core, clk)
	if ok, err := c.MembersKnown(ctx, "member-0", "member-24"); err != nil || !ok {
		t.Fatalf("known: %v %v", ok, err)
	}
	if ok, err := c.MembersKnown(ctx, "member-3", "nobody"); err != nil || ok {
		t.Fatalf("unknown: %v %v", ok, err)
	}
	const path = "/api/v1/module/register"
	if n := core.Fetches(path); n != 3 {
		t.Fatalf("fetches %d, want 3 pages", n)
	}
	clk.advance(FreshFor)
	if ok, err := c.MembersKnown(ctx, "member-12"); err != nil || !ok {
		t.Fatalf("again: %v %v", ok, err)
	}
	if n, inm := core.Fetches(path), core.IfNoneMatch(); n != 6 || len(inm) != 3 {
		t.Fatalf("fetches %d, If-None-Match %v: each page with its ETag", n, inm)
	}
}

func TestUnavailable(t *testing.T) {
	ctx := context.Background()
	core := fakecore.New(t, "https://verein.example", "beitraege", "secret")
	core.SetFeeTypes("ft-a")
	core.SetMembers(10, "m")
	clk := newClock()
	for _, status := range []int{http.StatusInternalServerError, http.StatusServiceUnavailable, http.StatusForbidden} {
		core.SetStatus(status)
		c := client(core, clk)
		if _, err := c.FeeTypeKnown(ctx, "ft-a"); !errors.Is(err, ErrUnavailable) {
			t.Errorf("%d fee types: %v", status, err)
		}
		if _, err := c.MembersKnown(ctx, "m"); !errors.Is(err, ErrUnavailable) {
			t.Errorf("%d members: %v", status, err)
		}
	}
	core.SetStatus(0)
	wrong := New(Config{CoreURL: core.URL(), ClientID: "beitraege", ClientSecret: "wrong", Client: http.DefaultClient, Now: clk.now})
	if _, err := wrong.FeeTypeKnown(ctx, "ft-a"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("wrong secret: %v", err)
	}
	core.Server.Close()
	if _, err := client(core, clk).MembersKnown(ctx, "m"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("no connection: %v", err)
	}
}

func TestDecode(t *testing.T) {
	for _, body := range []string{`{}`, `[]`, `{"fee_types":[{"id":""}]}`, `x`} {
		if _, _, err := decodeFeeTypes([]byte(body)); err == nil {
			t.Errorf("fee types %s accepted", body)
		}
	}
	for _, body := range []string{`{}`, `{"members":[{"member":""}]}`, `x`} {
		if _, _, err := decodeMembers([]byte(body)); err == nil {
			t.Errorf("members %s accepted", body)
		}
	}
	ids, next, err := decodeMembers([]byte(`{"members":[{"member":"a","given_name":"Erika"}],"next":"5"}`))
	if err != nil || len(ids) != 1 || ids[0] != "a" || next != "5" {
		t.Fatalf("%v %q %v", ids, next, err)
	}
}

// TestForgetMember: a forgotten member is unknown at once and the next
// check asks the core, even while the cache is fresh.
func TestForgetMember(t *testing.T) {
	ctx := context.Background()
	core := fakecore.New(t, "https://verein.example", "beitraege", "secret")
	core.SetMembers(10, "m-a", "m-b")
	c := client(core, newClock())
	const path = "/api/v1/module/register"
	if ok, err := c.MembersKnown(ctx, "m-a", "m-b"); err != nil || !ok {
		t.Fatalf("before: %v %v", ok, err)
	}
	core.SetMembers(10, "m-b")
	c.ForgetMember("m-a")
	if ok, err := c.MembersKnown(ctx, "m-a"); err != nil || ok {
		t.Fatalf("m-a after forget: %v %v", ok, err)
	}
	if n := core.Fetches(path); n != 2 {
		t.Fatalf("fetches %d, want 2", n)
	}
	if ok, err := c.MembersKnown(ctx, "m-b"); err != nil || !ok {
		t.Fatalf("m-b: %v %v", ok, err)
	}
	c.ForgetMember("never-fetched") // before any fetch or twice: no panic
}
