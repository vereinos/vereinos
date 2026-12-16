package api_test

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/imkerei/internal/api"
	"github.com/vereinos/vereinos/modules/imkerei/internal/places"
)

func placeIndex(t *testing.T, rows ...string) *places.Index {
	t.Helper()
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	if _, err := zw.Write([]byte(strings.Join(rows, "\n") + "\n")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return places.New(b.Bytes())
}

type placesJSON struct {
	Places []struct {
		Name     string  `json:"name"`
		Country  string  `json:"country"`
		Region   string  `json:"region"`
		District string  `json:"district"`
		Lat      float64 `json:"lat"`
		Lng      float64 `json:"lng"`
		Zoom     int     `json:"zoom"`
	} `json:"places"`
	Attribution string `json:"attribution"`
}

// TestPlaces: GET /api/places searches the index of the module for the
// signed-in, bounds q, answers with zoom and credit, and keeps the query
// out of the log and of caches.
func TestPlaces(t *testing.T) {
	idx := placeIndex(t,
		"Rabenstein\tDE\tSachsen\tKreisfreie Stadt Chemnitz\t50.8333\t12.8333\t0\t",
		"Rabensteinfeld\tDE\tMecklenburg-Vorpommern\tLandkreis Ludwigslust-Parchim\t53.6\t11.5\t1200\t",
		"Rabenau\tDE\tSachsen\tKreis X\t50.1\t12.1\t150000\t",
	)
	e := newEnv(t, func(c *api.Config) { c.Places = idx })
	get := func(c *http.Cookie, q string) *httptest.ResponseRecorder {
		return e.call(c, "GET", "/api/places?q="+url.QueryEscape(q), nil)
	}

	w := e.do(httptest.NewRequest("GET", "/api/places?q=Rabenst", nil))
	mustStatus(t, w, http.StatusUnauthorized)
	if idx.Loaded() {
		t.Fatal("index loaded for a refused request")
	}

	c := e.signIn(anna)
	for _, q := range []string{"", "R", "  R  ", strings.Repeat("a", 65), strings.Repeat("ä", 65), "\xff"} {
		w := get(c, q)
		mustStatus(t, w, http.StatusBadRequest)
	}
	if w := e.call(c, "GET", "/api/places", nil); w.Code != http.StatusBadRequest {
		t.Fatalf("without q: %d", w.Code)
	}
	if idx.Loaded() {
		t.Fatal("index loaded for an invalid query")
	}
	for _, q := range []string{strings.Repeat("a", 64), strings.Repeat("ä", 64), "Ra"} {
		mustStatus(t, get(c, q), http.StatusOK)
	}

	w = get(c, " Rabenst ")
	mustStatus(t, w, http.StatusOK)
	if cc := w.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control %q", cc)
	}
	var got placesJSON
	decodeBody(t, w, &got)
	if got.Attribution != "GeoNames (CC BY 4.0)" {
		t.Errorf("attribution %q", got.Attribution)
	}
	if len(got.Places) != 2 {
		t.Fatalf("places %+v", got.Places)
	}
	if p := got.Places[0]; p.Name != "Rabensteinfeld" || p.Zoom != 13 || p.Country != "DE" || p.Region != "Mecklenburg-Vorpommern" ||
		p.District != "Landkreis Ludwigslust-Parchim" || p.Lat != 53.6 || p.Lng != 11.5 {
		t.Errorf("first %+v", p)
	}
	if p := got.Places[1]; p.Name != "Rabenstein" || p.Zoom != 13 {
		t.Errorf("second %+v", p)
	}
	w = get(c, "rabenau")
	decodeBody(t, w, &got)
	if len(got.Places) != 1 || got.Places[0].Zoom != 11 {
		t.Errorf("city: %+v", got.Places)
	}
	w = get(c, "Nirgendwo")
	mustStatus(t, w, http.StatusOK)
	if strings.TrimSpace(w.Body.String()) != `{"places":[],"attribution":"GeoNames (CC BY 4.0)"}` {
		t.Errorf("no hit: %s", w.Body.String())
	}

	for _, word := range []string{"Rabenst", "rabenau", "Nirgendwo", "aaaa", "q="} {
		if strings.Contains(e.logs.String(), word) {
			t.Errorf("log holds %q:\n%s", word, e.logs.String())
		}
	}
}

// TestPlacesBrokenIndex: a broken index is a 500, and the query still
// does not reach the log.
func TestPlacesBrokenIndex(t *testing.T) {
	e := newEnv(t, func(c *api.Config) { c.Places = places.New([]byte("kein gzip")) })
	w := e.call(e.signIn(anna), "GET", "/api/places?q=Geheimweiler", nil)
	mustStatus(t, w, http.StatusInternalServerError)
	if !strings.Contains(e.logs.String(), "place index") || strings.Contains(e.logs.String(), "Geheimweiler") {
		t.Fatalf("log:\n%s", e.logs.String())
	}
}

// TestPlacesEmbedded: without an index of its own the module searches the
// embedded one.
func TestPlacesEmbedded(t *testing.T) {
	e := newEnv(t)
	w := e.call(e.signIn(anna), "GET", "/api/places?q=Chemnitz", nil)
	mustStatus(t, w, http.StatusOK)
	var got placesJSON
	decodeBody(t, w, &got)
	if len(got.Places) == 0 || got.Places[0].Name != "Chemnitz" || got.Places[0].Region != "Sachsen" || got.Places[0].Zoom != 11 {
		t.Fatalf("%+v", got.Places)
	}
}
