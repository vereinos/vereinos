package coredir

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/modules/finanzen/internal/fakecore"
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

// TestRolesOfHanging: while a fetch hangs, other calls wait for it only as
// long as their context lives and never get holders older than MaxAge;
// after it fails they get ErrUnavailable at once for RetryAfter. A caller
// that gives up does not start that pause.
func TestRolesOfHanging(t *testing.T) {
	release := make(chan struct{})
	var mu sync.Mutex
	hang, calls := false, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		h := hang
		mu.Unlock()
		if h {
			select {
			case <-release:
			case <-r.Context().Done():
			}
			w.WriteHeader(http.StatusGatewayTimeout)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"roles":[{"id":"festkasse","members":["sub-a"]}]}`))
	}))
	t.Cleanup(srv.Close)
	var clock sync.Mutex
	now := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	c := New(Config{CoreURL: srv.URL, ClientID: "finanzen", ClientSecret: "secret", Client: &http.Client{Timeout: 5 * time.Second},
		Now: func() time.Time { clock.Lock(); defer clock.Unlock(); return now }})
	if r, err := c.RolesOf(context.Background(), "sub-a"); err != nil || !r["festkasse"] {
		t.Fatalf("%v %v", r, err)
	}
	mu.Lock()
	hang = true
	mu.Unlock()
	clock.Lock()
	now = now.Add(MaxAge)
	clock.Unlock()

	// A caller that gives up neither waits on nor starts the pause.
	short, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	if _, err := c.RolesOf(short, "sub-a"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("leader gave up: %v", err)
	}
	cancel()

	first := make(chan error, 1)
	go func() {
		_, err := c.RolesOf(context.Background(), "sub-a")
		first <- err
	}()
	for {
		mu.Lock()
		n := calls
		mu.Unlock()
		if n == 3 {
			break
		}
		time.Sleep(time.Millisecond)
	}
	short, cancel = context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := c.RolesOf(short, "sub-a"); !errors.Is(err, ErrUnavailable) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("waiter: %v", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("waiter took %v", d)
	}
	close(release)
	if err := <-first; !errors.Is(err, ErrUnavailable) {
		t.Fatalf("hanging fetch: %v", err)
	}
	mu.Lock()
	hang = false
	mu.Unlock()
	if _, err := c.RolesOf(context.Background(), "sub-a"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("within RetryAfter: %v", err)
	}
	mu.Lock()
	if calls != 3 {
		t.Fatalf("%d calls", calls)
	}
	mu.Unlock()
	clock.Lock()
	now = now.Add(RetryAfter)
	clock.Unlock()
	if r, err := c.RolesOf(context.Background(), "sub-a"); err != nil || !r["festkasse"] {
		t.Fatalf("after RetryAfter: %v %v", r, err)
	}
}
