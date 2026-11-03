package main

import (
	"net/http"
	"strings"
)

// GeocoderHost is the made-up Nominatim of the browser check: the test
// network has no way out, and the policy of nominatim.openstreetmap.org
// forbids automated searches. Its own origin checks the CSP of the module
// with a foreign geocoder (IMKEREI_GEOCODER in scripts/browsercheck).
const GeocoderHost = "geocoder-test2345.localhost:8399"

// geocodeAnswer is the one answer of GET /search, in the shape of
// Nominatim's jsonv2: a street (place_rank 26) and a town (16) in Chemnitz.
const geocodeAnswer = `[` +
	`{"place_id":1,"licence":"Data © OpenStreetMap contributors, ODbL 1.0. http://osm.org/copyright","osm_type":"way","osm_id":1,` +
	`"lat":"50.8336","lon":"12.9247","category":"highway","type":"residential","place_rank":26,"importance":0.1,` +
	`"addresstype":"road","name":"Waldweg","display_name":"Waldweg, Kaßberg, Chemnitz, Sachsen, 09112, Deutschland",` +
	`"boundingbox":["50.833","50.834","12.924","12.925"]},` +
	`{"place_id":2,"licence":"Data © OpenStreetMap contributors, ODbL 1.0. http://osm.org/copyright","osm_type":"relation","osm_id":2,` +
	`"lat":"50.8322608","lon":"12.9252977","category":"boundary","type":"administrative","place_rank":16,"importance":0.7,` +
	`"addresstype":"city","name":"Chemnitz","display_name":"Chemnitz, Sachsen, Deutschland",` +
	`"boundingbox":["50.7","50.9","12.7","13.1"]}` +
	`]`

// isGeocoderHost reports a request to GeocoderHost.
func isGeocoderHost(host string) bool {
	return strings.EqualFold(strings.TrimSuffix(host, "."), GeocoderHost)
}

// geocoder serves GET /search on GeocoderHost with the same answer for any
// query, readable by every origin as at Nominatim; 404 for anything else.
func geocoder(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	if r.Method != http.MethodGet || r.URL.Path != "/search" {
		http.NotFound(w, r)
		return
	}
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(geocodeAnswer))
}
