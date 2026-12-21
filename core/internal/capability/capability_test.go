package capability

import (
	"slices"
	"testing"

	"vereinos.org/vereinos/core/internal/manifest"
)

func TestRequested(t *testing.T) {
	cases := []struct {
		name     string
		m        *manifest.Manifest
		want     []string
		isLegacy bool
	}{
		{"nil", nil, []string{}, false},
		{"other module, contract 1", &manifest.Manifest{ID: "chat"}, []string{}, false},
		{"imkerei, contract 1", &manifest.Manifest{ID: "imkerei"}, []string{"offline"}, true},
		{"spenden, explicit contract 1", &manifest.Manifest{ID: "spenden", Contract: 1}, []string{"offline"}, true},
		{"imkerei, contract 2 without capabilities", &manifest.Manifest{ID: "imkerei", Contract: 2}, []string{}, false},
		{"imkerei, contract 2 with offline", &manifest.Manifest{ID: "imkerei", Contract: 2, Capabilities: []string{"offline"}}, []string{"offline"}, false},
		{"other, both, order of the names", &manifest.Manifest{ID: "acme-pdf", Contract: 2, Capabilities: []string{"wasm", "offline"}}, []string{"offline", "wasm"}, false},
		{"other, wasm", &manifest.Manifest{ID: "acme-pdf", Contract: 2, Capabilities: []string{"wasm"}}, []string{"wasm"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Requested(tc.m); !slices.Equal(got, tc.want) || got == nil {
				t.Errorf("Requested %q, want %q", got, tc.want)
			}
			if got := LegacyOffline(tc.m); got != tc.isLegacy {
				t.Errorf("LegacyOffline %v, want %v", got, tc.isLegacy)
			}
		})
	}
}
