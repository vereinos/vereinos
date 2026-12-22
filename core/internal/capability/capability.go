// Package capability decides what a module may do beyond the ceiling of
// the ingress (docs/modul-faehigkeiten.md): a capability is effective
// when the stored manifest of the module asks for it and the
// administration allowed it (module_capability_grants, migration 0057).
// It also keeps the one rest of the old list of names, legacyOffline, and
// the takeover of the modules of the project catalog that used it
// (grandfather.go), until the release after the interface release
// (factory spec "Fähigkeiten im Manifest", Umfang 13).
package capability

import (
	"slices"

	"vereinos.org/vereinos/core/internal/manifest"
)

// legacyOffline are the four modules of the project whose offline mode
// 2026.12.6 allowed by their ID alone. For a manifest of contract 1 with
// one of these IDs offline counts as asked for; it is still only
// effective with a grant (the takeover or the administration) or within
// the grace period (Grace). Nothing else depends on the IDs.
var legacyOffline = map[string]bool{"beitraege": true, "finanzen": true, "imkerei": true, "spenden": true}

// LegacyID reports whether id is one of the four modules of legacyOffline.
func LegacyID(id string) bool { return legacyOffline[id] }

// LegacyOffline reports whether m asks for offline by the old list of
// names: one of the four IDs with a manifest of contract 1.
func LegacyOffline(m *manifest.Manifest) bool {
	return m != nil && m.ContractNumber() < manifest.CapabilitiesContract && legacyOffline[m.ID]
}

// Requested are the capabilities m asks for, in the order of
// manifest.CapabilityNames: those of its manifest and offline by
// LegacyOffline. Never nil.
func Requested(m *manifest.Manifest) []string {
	out := []string{}
	if m == nil {
		return out
	}
	for _, c := range manifest.CapabilityNames {
		if slices.Contains(m.Capabilities, c) || (c == manifest.CapabilityOffline && LegacyOffline(m)) {
			out = append(out, c)
		}
	}
	return out
}
