package main

import (
	"slices"
	"testing"

	"github.com/vereinos/vereinos/core/internal/ingress"
	"github.com/vereinos/vereinos/core/internal/manifest"
)

// The app grid gets the guest rights of the stored manifest, so the top
// bar shows a guest its modules.
func TestTopbarModulesGuestRights(t *testing.T) {
	mods := []ingress.Module{{
		ID: "imkerei", Label: "imkerei-k7m2qx9a", Name: map[string]string{"de": "Imkerei"},
		Rights: []string{"imkerei.lesen", "imkerei.helfen"}, GuestRights: []string{"imkerei.helfen"},
	}}
	bar, err := topbarModules(mods, "https://verein.example")
	if err != nil || len(bar) != 1 {
		t.Fatalf("topbarModules = %+v, %v", bar, err)
	}
	if !slices.Equal(bar[0].Rights, mods[0].Rights) || !slices.Equal(bar[0].GuestRights, mods[0].GuestRights) || bar[0].URL == "" {
		t.Fatalf("entry = %+v", bar[0])
	}
}

// The app grid gets provides.group of the stored manifest, for the menu
// groups of the top bar.
func TestTopbarModulesGroup(t *testing.T) {
	g := &manifest.GroupProvides{ID: "finanzen", Pages: []manifest.GroupPage{{Path: "/", Label: manifest.GroupLabel{DE: "Kassenbuch", EN: "Cash book"}, Order: 10}}}
	bar, err := topbarModules([]ingress.Module{{ID: "finanzen", Label: "finanzen-k7m2qx9a", Group: g}}, "https://verein.example")
	if err != nil || len(bar) != 1 || bar[0].Group != g {
		t.Fatalf("topbarModules = %+v, %v", bar, err)
	}
}

// The app grid gets provides.self_service of the stored manifest, for
// "For me" in the top bar.
func TestTopbarModulesSelfService(t *testing.T) {
	self := &manifest.SelfService{Path: "/mine", Name: manifest.SelfServiceName{DE: "Meine Spenden", EN: "My donations"}}
	bar, err := topbarModules([]ingress.Module{{ID: "spenden", Label: "spenden-k7m2qx9a", SelfService: self}}, "https://verein.example")
	if err != nil || len(bar) != 1 || bar[0].SelfService != self {
		t.Fatalf("topbarModules = %+v, %v", bar, err)
	}
}
