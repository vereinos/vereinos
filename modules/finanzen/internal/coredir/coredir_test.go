package coredir

import (
	"context"
	"errors"
	"net/http"
	"slices"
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
