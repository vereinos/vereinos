package api

import "testing"

// TestShellCSP: <core> is the origin of the public address of the core,
// the images come from the origin of the tile server.
func TestShellCSP(t *testing.T) {
	osm := &MapConfig{Tiles: "https://tile.openstreetmap.org/{z}/{x}/{y}.png", Origin: "https://tile.openstreetmap.org"}
	for _, tc := range []struct {
		name, core string
		m          *MapConfig
		want       string
	}{
		{"osm", "https://verein.example", osm,
			"default-src 'self'; script-src 'self' https://verein.example; connect-src 'self' https://verein.example; img-src 'self' https://tile.openstreetmap.org; frame-ancestors 'none'"},
		{"issuer with path", "https://verein.example:8443/", nil,
			"default-src 'self'; script-src 'self' https://verein.example:8443; connect-src 'self' https://verein.example:8443; img-src 'self'; frame-ancestors 'none'"},
		{"no issuer", "", nil,
			"default-src 'self'; script-src 'self'; connect-src 'self'; img-src 'self'; frame-ancestors 'none'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := uiCSP(tc.core, tc.m); got != tc.want {
				t.Fatalf("uiCSP = %q\nwant    %q", got, tc.want)
			}
		})
	}
}
