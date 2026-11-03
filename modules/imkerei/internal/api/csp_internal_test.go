package api

import "testing"

// TestShellCSP: <core> is the origin of the public address of the core,
// the images come from the origin of the tile server, requests may go to
// the origin of the geocoder.
func TestShellCSP(t *testing.T) {
	osm := &MapConfig{Tiles: "https://tile.openstreetmap.org/{z}/{x}/{y}.png", Origin: "https://tile.openstreetmap.org"}
	nominatim := &GeocoderConfig{URL: "https://nominatim.openstreetmap.org", Origin: "https://nominatim.openstreetmap.org"}
	for _, tc := range []struct {
		name, core string
		m          *MapConfig
		g          *GeocoderConfig
		want       string
	}{
		{"osm", "https://verein.example", osm, nil,
			"default-src 'self'; script-src 'self' https://verein.example; connect-src 'self' https://verein.example; img-src 'self' https://tile.openstreetmap.org; frame-ancestors 'none'"},
		{"osm with nominatim", "https://verein.example", osm, nominatim,
			"default-src 'self'; script-src 'self' https://verein.example; connect-src 'self' https://verein.example https://nominatim.openstreetmap.org; img-src 'self' https://tile.openstreetmap.org; frame-ancestors 'none'"},
		{"own instance with path", "https://verein.example", osm, &GeocoderConfig{URL: "https://geo.verein.example/nominatim", Origin: "https://geo.verein.example"},
			"default-src 'self'; script-src 'self' https://verein.example; connect-src 'self' https://verein.example https://geo.verein.example; img-src 'self' https://tile.openstreetmap.org; frame-ancestors 'none'"},
		{"issuer with path", "https://verein.example:8443/", nil, nil,
			"default-src 'self'; script-src 'self' https://verein.example:8443; connect-src 'self' https://verein.example:8443; img-src 'self'; frame-ancestors 'none'"},
		{"no issuer", "", nil, nil,
			"default-src 'self'; script-src 'self'; connect-src 'self'; img-src 'self'; frame-ancestors 'none'"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := uiCSP(tc.core, tc.m, tc.g); got != tc.want {
				t.Fatalf("uiCSP = %q\nwant    %q", got, tc.want)
			}
		})
	}
}
