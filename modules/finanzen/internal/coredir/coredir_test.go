package coredir

import (
	"context"
	"errors"
	"net/http"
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
