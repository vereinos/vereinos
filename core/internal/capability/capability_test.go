package capability

import (
	"slices"
	"testing"
	"time"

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

func TestGraceActive(t *testing.T) {
	first := time.Date(2027, 1, 10, 8, 0, 0, 0, time.UTC)
	until := first.Add(GracePeriod)
	running := Grace{Present: true, FirstSeen: first, Until: until}
	expired := running
	expired.Expired = until
	done := running
	done.Done = first.Add(time.Hour)
	for _, c := range []struct {
		name           string
		g              Grace
		now            time.Time
		active, lapsed bool
	}{
		{"no mark", Grace{}, first, false, false},
		{"at the first start", running, first, true, false},
		{"within the period", running, first.Add(23 * time.Hour), true, false},
		{"at the end", running, until, false, true},
		{"clock before the first start", running, first.Add(-time.Minute), false, true},
		{"clock set back after the expiry", expired, first.Add(time.Hour), false, true},
		{"expired", expired, until.Add(time.Hour), false, true},
		{"done", done, first.Add(2 * time.Hour), false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := c.g.Active(c.now); got != c.active {
				t.Errorf("Active = %v, want %v", got, c.active)
			}
			if got := c.g.Lapsed(c.now); got != c.lapsed {
				t.Errorf("Lapsed = %v, want %v", got, c.lapsed)
			}
		})
	}
}
