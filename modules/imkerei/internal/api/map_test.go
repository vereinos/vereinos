package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/imkerei/internal/api"
	"github.com/vereinos/vereinos/modules/imkerei/internal/webui"
)

// TestMeMap: GET /api/me names the tile server and the attribution, or
// "map": null when the map is off.
func TestMeMap(t *testing.T) {
	const tiles = "https://tile.openstreetmap.org/{z}/{x}/{y}.png"
	for _, tc := range []struct {
		name string
		cfg  *api.MapConfig
		want string
	}{
		{"off", nil, `null`},
		{"osm", &api.MapConfig{Tiles: tiles, Origin: "https://tile.openstreetmap.org"},
			`{"tiles":"https://tile.openstreetmap.org/{z}/{x}/{y}.png","attribution":null}`},
		{"own host", &api.MapConfig{Tiles: "https://karte.verein.example/{z}/{x}/{y}.png", Origin: "https://karte.verein.example", Attribution: "<b>Verein</b> & OSM"},
			`{"tiles":"https://karte.verein.example/{z}/{x}/{y}.png","attribution":"<b>Verein</b> & OSM"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, func(c *api.Config) { c.Map = tc.cfg })
			w := e.call(e.signIn(anna), "GET", "/api/me", nil)
			mustStatus(t, w, http.StatusOK)
			var me map[string]json.RawMessage
			decodeBody(t, w, &me)
			raw, ok := me["map"]
			if !ok {
				t.Fatalf("no map in %s", w.Body.String())
			}
			var got, want any
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(tc.want), &want); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("map = %s, want %s", raw, tc.want)
			}
		})
	}
}

// TestMeGeocoder: GET /api/me names the base URL of the address search
// online, or "geocoder": null when it is off.
func TestMeGeocoder(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  *api.GeocoderConfig
		want string
	}{
		{"off", nil, `null`},
		{"nominatim", &api.GeocoderConfig{URL: "https://nominatim.openstreetmap.org", Origin: "https://nominatim.openstreetmap.org"},
			`{"url":"https://nominatim.openstreetmap.org"}`},
		{"own instance", &api.GeocoderConfig{URL: "https://geo.verein.example/nominatim", Origin: "https://geo.verein.example"},
			`{"url":"https://geo.verein.example/nominatim"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, func(c *api.Config) { c.Geocoder = tc.cfg })
			w := e.call(e.signIn(anna), "GET", "/api/me", nil)
			mustStatus(t, w, http.StatusOK)
			var me map[string]json.RawMessage
			decodeBody(t, w, &me)
			raw, ok := me["geocoder"]
			if !ok {
				t.Fatalf("no geocoder in %s", w.Body.String())
			}
			var got, want any
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(tc.want), &want); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("geocoder = %s, want %s", raw, tc.want)
			}
		})
	}
}

// TestUICSP: when the UI is built, the shell carries the CSP with the
// core from the issuer, the tile server and the geocoder; without a build
// the ingress sets its default.
func TestUICSP(t *testing.T) {
	m := &api.MapConfig{Tiles: "https://tile.openstreetmap.org/{z}/{x}/{y}.png", Origin: "https://tile.openstreetmap.org"}
	g := &api.GeocoderConfig{URL: "https://nominatim.openstreetmap.org", Origin: "https://nominatim.openstreetmap.org"}
	e := newEnv(t, func(c *api.Config) { c.Map = m; c.Geocoder = g })
	want := webui.CSP(issuer, m.Origin, g.Origin)
	for _, path := range []string{"/", "/apiaries/x"} {
		w := e.do(httptest.NewRequest("GET", path, nil))
		csp := w.Header().Get("Content-Security-Policy")
		switch {
		case w.Code == http.StatusOK && csp != want:
			t.Errorf("%s: CSP %q, want %q", path, csp, want)
		case w.Code == http.StatusNotFound && (!strings.Contains(w.Body.String(), "ui_not_built") || csp != ""):
			t.Errorf("%s: %d %s, CSP %q", path, w.Code, w.Body.String(), csp)
		}
	}
}
