package main

import (
	"slices"
	"testing"

	"codeberg.org/oerm/vereinos/core/internal/ingress"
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
