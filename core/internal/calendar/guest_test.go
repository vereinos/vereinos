package calendar

import (
	"testing"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/manifest"
)

// A guest sees no module, not one without rights and not one whose right
// it holds; other accounts see a module without rights
// (access.ModuleVisible).
func TestGuestSeesNoModule(t *testing.T) {
	e := newEnv(t)
	e.rights["guest-tom"] = []access.Right{"x.lesen"}
	open := &manifest.Manifest{ID: "offen"}
	guarded := &manifest.Manifest{ID: "x", Provides: manifest.Provides{Rights: []string{"x.lesen"}}}
	for _, tc := range []struct {
		account string
		m       *manifest.Manifest
		want    bool
	}{
		{"guest-tom", open, false},
		{"guest-tom", guarded, false},
		{"member-erika", open, true},
		{"member-erika", guarded, false},
	} {
		got, err := e.s.visible(t.Context(), tc.account, tc.m)
		if err != nil || got != tc.want {
			t.Errorf("visible(%s, %s) = %v, %v; want %v", tc.account, tc.m.ID, got, err, tc.want)
		}
	}
}
