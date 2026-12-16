package coredir

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/beitraege/internal/fakecore"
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
	entries, next, err := decodeMembers([]byte(`{"members":[{"member":"a","given_name":"Erika","family_name":"Muster","joined_on":"2020-01-01",` +
		`"left_on":null,"member_number":"17","sub":"sub-a"}],"next":"5"}`))
	if err != nil || len(entries) != 1 || entries[0].id != "a" || next != "5" {
		t.Fatalf("%v %q %v", entries, next, err)
	}
	if m := entries[0].member; m.GivenName != "Erika" || m.FamilyName != "Muster" || m.MemberNumber == nil || *m.MemberNumber != "17" {
		t.Fatalf("member %+v", m)
	}
	fts, _, err := decodeFeeTypes([]byte(`{"departments":[{"id":"d","parent_id":null,"key":"d","name":"Tennis"}],` +
		`"fee_types":[{"id":"f","department_id":"d","key":"f","name":"Jugend"},{"id":"g","department_id":"x","key":"g","name":"Gast"}]}`))
	if err != nil || len(fts) != 2 || fts[0].feeType != (FeeType{ID: "f", Name: "Jugend", DepartmentID: "d", DepartmentName: "Tennis"}) ||
		fts[1].feeType.DepartmentName != "" {
		t.Fatalf("fee types %+v %v", fts, err)
	}
}

// TestMembersList: the names come from the cache while it is fresh, the
// stale cache answers while the core fails, an empty one gives
// ErrUnavailable; a forgotten member is gone at once.
func TestMembersList(t *testing.T) {
	ctx := context.Background()
	core := fakecore.New(t, "https://verein.example", "beitraege", "secret")
	core.SetMembers(1, "m-b", "m-a")
	core.SetFeeTypes("ft-a")
	clk := newClock()
	c := client(core, clk)
	ms, err := c.Members(ctx)
	if err != nil || len(ms) != 2 || ms[0].GivenName != "Vorname0" || ms[1].Member != "m-a" {
		t.Fatalf("%+v %v", ms, err)
	}
	const path = "/api/v1/module/register"
	if _, err := c.Members(ctx); err != nil || core.Fetches(path) != 2 {
		t.Fatalf("fresh cache: %d fetches, %v", core.Fetches(path), err)
	}
	core.SetStatus(http.StatusBadGateway)
	clk.advance(FreshFor)
	if ms, err := c.Members(ctx); err != nil || len(ms) != 2 {
		t.Fatalf("stale cache: %+v %v", ms, err)
	}
	c.ForgetMember("m-b")
	if ms, err := c.Members(ctx); err != nil || len(ms) != 1 || ms[0].Member != "m-a" {
		t.Fatalf("after forget: %+v %v", ms, err)
	}
	fts, err := c.FeeTypes(ctx)
	if !errors.Is(err, ErrUnavailable) || fts != nil {
		t.Fatalf("empty cache: %+v %v", fts, err)
	}
	if _, err := client(core, clk).Members(ctx); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("empty cache: %v", err)
	}
	core.SetStatus(0)
	fts, err = c.FeeTypes(ctx)
	if err != nil || len(fts) != 1 || fts[0].DepartmentName != "Fußball" || fts[0].Name != "Beitragsart 0" {
		t.Fatalf("fee types %+v %v", fts, err)
	}
}

// TestMembersStale: the cache bridges an outage of the core (5xx, no
// answer) for at most StaleFor since the last usable answer, never a 401
// or 403; after it or such an answer it is dropped and the core must
// answer again.
func TestMembersStale(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name   string
		status int
		after  time.Duration
		cached bool
	}{
		{"500 within", http.StatusInternalServerError, FreshFor, true},
		{"503 just before", http.StatusServiceUnavailable, StaleFor - time.Second, true},
		{"502 at limit", http.StatusBadGateway, StaleFor, false},
		{"504 after", http.StatusGatewayTimeout, StaleFor + time.Hour, false},
		{"401", http.StatusUnauthorized, FreshFor, false},
		{"403", http.StatusForbidden, FreshFor, false},
		{"404", http.StatusNotFound, FreshFor, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			core := fakecore.New(t, "https://verein.example", "beitraege", "secret")
			core.SetMembers(10, "m-a", "m-b")
			clk := newClock()
			c := client(core, clk)
			if _, err := c.Members(ctx); err != nil {
				t.Fatal(err)
			}
			core.SetStatus(tc.status)
			clk.advance(tc.after)
			ms, err := c.Members(ctx)
			if tc.cached {
				if err != nil || len(ms) != 2 {
					t.Fatalf("want cache: %+v %v", ms, err)
				}
				return
			}
			if !errors.Is(err, ErrUnavailable) || ms != nil {
				t.Fatalf("want ErrUnavailable: %+v %v", ms, err)
			}
			// Dropped: going back in time does not bring it back.
			clk.t = clk.t.Add(-tc.after)
			if ms, err := c.Members(ctx); !errors.Is(err, ErrUnavailable) || ms != nil {
				t.Fatalf("cache not dropped: %+v %v", ms, err)
			}
		})
	}
}

// TestMembersStaleTransport: no connection is an outage too, bounded by
// StaleFor; a failed check drops a cache past it as well.
func TestMembersStaleTransport(t *testing.T) {
	ctx := context.Background()
	core := fakecore.New(t, "https://verein.example", "beitraege", "secret")
	core.SetMembers(10, "m-a")
	clk := newClock()
	c := client(core, clk)
	if _, err := c.Members(ctx); err != nil {
		t.Fatal(err)
	}
	core.Server.Close()
	clk.advance(StaleFor - time.Minute)
	if ms, err := c.Members(ctx); err != nil || len(ms) != 1 {
		t.Fatalf("no connection: %+v %v", ms, err)
	}
	clk.advance(time.Minute)
	if _, err := c.MembersKnown(ctx, "m-a"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("known: %v", err)
	}
	if n := len(c.members.ids); n != 0 {
		t.Fatalf("cache kept %d entries", n)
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

// TestMemberships: every page, fresh on every call, without If-None-Match;
// the register is read fresh too, with it.
func TestMemberships(t *testing.T) {
	ctx := context.Background()
	core := fakecore.New(t, "https://verein.example", "beitraege", "secret")
	ft, end := "ft-a", "2027-06-30"
	var ms []fakecore.Membership
	for i := range 5 {
		ms = append(ms, fakecore.Membership{Member: "m" + strconv.Itoa(i), DepartmentID: "dep-1", FeeTypeID: &ft, StartedOn: "2020-01-01", EndedOn: &end})
	}
	ms = append(ms, fakecore.Membership{Member: "m9", DepartmentID: "dep-2", StartedOn: "2021-02-03"})
	core.SetMembers(2, "m0", "m1", "m2")
	core.SetMemberships(ms...)
	c := client(core, newClock())
	for range 2 {
		got, err := c.Memberships(ctx)
		if err != nil || len(got) != 6 || got[5].FeeTypeID != nil || got[0].EndedOn == nil || *got[0].FeeTypeID != "ft-a" || got[5].StartedOn != "2021-02-03" {
			t.Fatalf("%+v %v", got, err)
		}
		reg, err := c.RegisterMembers(ctx)
		if err != nil || len(reg) != 3 || !reg["m2"] {
			t.Fatalf("register %v %v", reg, err)
		}
	}
	if n := core.Fetches("/api/v1/module/memberships"); n != 6 {
		t.Fatalf("memberships fetched %d times, want 2 × 3 pages", n)
	}
	if n, inm := core.Fetches("/api/v1/module/register"), core.IfNoneMatch(); n != 4 || len(inm) != 2 {
		t.Fatalf("register fetched %d times, If-None-Match %v", n, inm)
	}
	core.SetStatus(http.StatusBadGateway)
	if _, err := c.Memberships(ctx); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err %v", err)
	}
	if _, err := c.RegisterMembers(ctx); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err %v", err)
	}
}

func TestDecodeMemberships(t *testing.T) {
	for _, tc := range []struct {
		body string
		ok   bool
	}{
		{`{"memberships":[],"next":null}`, true},
		{`{"memberships":[{"member":"Qm3","department_id":"d","fee_type_id":null,"started_on":"2020-01-01","ended_on":null}],"next":"x"}`, true},
		{`{"next":null}`, false},
		{`[]`, false},
		{`{"memberships":[{"member":"a b","department_id":"d","fee_type_id":null,"started_on":"2020-01-01","ended_on":null}],"next":null}`, false},
		{`{"memberships":[{"member":"Qm3","department_id":"","fee_type_id":null,"started_on":"2020-01-01","ended_on":null}],"next":null}`, false},
		{`{"memberships":[{"member":"Qm3","department_id":"d","fee_type_id":"","started_on":"2020-01-01","ended_on":null}],"next":null}`, false},
		{`{"memberships":[{"member":"Qm3","department_id":"d","fee_type_id":null,"started_on":"2020-02-30","ended_on":null}],"next":null}`, false},
		{`{"memberships":[{"member":"Qm3","department_id":"d","fee_type_id":null,"started_on":"2020-01-01","ended_on":"x"}],"next":null}`, false},
	} {
		if _, _, err := decodeMemberships([]byte(tc.body)); (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.body, err)
		}
	}
}
