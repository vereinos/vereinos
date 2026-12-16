package calendar

import (
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/manifest"
)

// A guest sees no module, not one without rights and not one whose right
// it holds; other accounts see a module without rights
// (access.ModuleVisible).
func TestGuestSeesNoModule(t *testing.T) {
	e := newEnv(t)
	e.rights["guest-tom"] = []access.Right{"x.lesen"}
	open := &manifest.Manifest{ID: "offen"}
	guarded := &manifest.Manifest{ID: "x", Provides: manifest.Provides{Rights: []string{"x.lesen"}}}
	// Confirmed guest rights and a host with a member right: the guest
	// would see the module in the top bar and at its sign-in, but has no
	// calendar.
	e.rights["host-hans"] = []access.Right{"x.lesen"}
	helped := &manifest.Manifest{ID: "x", Provides: manifest.Provides{Rights: []string{"x.lesen", "x.helfen"}, GuestRights: []string{"x.helfen"}}}
	if r, err := access.GuestRights(t.Context(), e.rights, "guest-tom", access.Module{ID: "x", Rights: helped.Provides.Rights, GuestRights: helped.Provides.GuestRights}); err != nil || len(r) != 1 {
		t.Fatalf("GuestRights = %v, %v; the setup gives no guest right", r, err)
	}
	for _, tc := range []struct {
		account string
		m       *manifest.Manifest
		want    bool
	}{
		{"guest-tom", open, false},
		{"guest-tom", guarded, false},
		{"member-erika", open, true},
		{"member-erika", guarded, false},
		{"guest-tom", helped, false},
	} {
		got, err := e.s.visible(t.Context(), tc.account, tc.m)
		if err != nil || got != tc.want {
			t.Errorf("visible(%s, %s) = %v, %v; want %v", tc.account, tc.m.ID, got, err, tc.want)
		}
	}
}
