package places_test

import (
	"bytes"
	"compress/gzip"
	"runtime"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/imkerei/internal/places"
)

func gz(t *testing.T, rows ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	for _, r := range rows {
		if _, err := zw.Write([]byte(r + "\n")); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func names(ps []places.Place) []string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Name+"/"+p.Region)
	}
	return out
}

// TestSearchEmbedded runs the queries of the spec against the real index.
func TestSearchEmbedded(t *testing.T) {
	x := places.Default()
	for _, tc := range []struct {
		q                       string
		name, country, region   string
		minPopulation, maxIndex int
	}{
		{"chemnitz", "Chemnitz", "DE", "Sachsen", 100000, 0},
		{"Chemn", "Chemnitz", "DE", "Sachsen", 100000, 0},
		{"  CHEMNITZ ", "Chemnitz", "DE", "Sachsen", 100000, 0},
		{"münchen", "München", "DE", "Bayern", 1000000, 0},
		{"muenchen", "München", "DE", "Bayern", 1000000, 0},
		{"munchen", "München", "DE", "Bayern", 1000000, 0},
		{"Munich", "München", "DE", "Bayern", 1000000, 0},
		{"zürich", "Zürich", "CH", "Kanton Zürich", 100000, 0},
		{"zuerich", "Zürich", "CH", "Kanton Zürich", 100000, 0},
		{"wien", "Wien", "AT", "Wien", 1000000, 0},
		{"Weißenborn", "Weißenborn", "DE", "", 0, 9},
		{"weissenborn", "Weißenborn", "DE", "", 0, 9},
	} {
		t.Run(tc.q, func(t *testing.T) {
			got, err := x.Search(tc.q)
			if err != nil {
				t.Fatal(err)
			}
			for i, p := range got {
				if i > tc.maxIndex {
					break
				}
				if p.Name == tc.name && p.Country == tc.country && (tc.region == "" || p.Region == tc.region) && p.Population >= tc.minPopulation {
					return
				}
			}
			t.Fatalf("%q: %v, want %s (%s, %s) within the first %d", tc.q, names(got), tc.name, tc.region, tc.country, tc.maxIndex+1)
		})
	}
}

func TestSearchRankAndLimit(t *testing.T) {
	x := places.New(gz(t,
		"Berg\tDE\tBayern\tLandkreis Hof\t50.1\t11.9\t300\t",
		"Bergen\tDE\tNiedersachsen\tLandkreis Celle\t52.8\t9.96\t13000\t",
		"Berg\tDE\tSachsen\tKreis A\t50.5\t12.5\t0\t",
		"Bergheim\tDE\tNordrhein-Westfalen\tRhein-Erft-Kreis\t50.95\t6.6389\t60000\t",
		"Bergisch Gladbach\tDE\tNordrhein-Westfalen\tRheinisch-Bergischer Kreis\t50.9918\t7.1367\t111000\t",
		"Berg\tDE\tBayern\tLandkreis Hof\t50.1\t11.9\t0\t",
		"Bergedorf\tDE\tHamburg\tHamburg\t53.4893\t10.2157\t35000\t",
		"Bergkamen\tDE\tNordrhein-Westfalen\tKreis Unna\t51.6167\t7.6333\t50000\t",
		"Bergneustadt\tDE\tNordrhein-Westfalen\tOberbergischer Kreis\t51.0249\t7.6566\t19000\t",
		"Bergrheinfeld\tDE\tBayern\tLandkreis Schweinfurt\t50.0\t10.2\t5000\t",
		"Bergtheim\tDE\tBayern\tLandkreis Würzburg\t49.9\t10.07\t3000\t",
		"Bergen auf Rügen\tDE\tMecklenburg-Vorpommern\tVorpommern-Rügen\t54.4\t13.4\t13500\t",
		"Bern\tCH\tCanton de Berne\tBern-Mittelland\t46.9481\t7.4474\t121631\t",
	))
	if x.Loaded() {
		t.Fatal("loaded before the first search")
	}
	got, err := x.Search("berg")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		// Exact first, the larger one first; the twin of Berg/Bayern
		// (same name, region, district) shows once.
		"Berg/Bayern", "Berg/Sachsen",
		// Then the prefix hits by population.
		"Bergisch Gladbach/Nordrhein-Westfalen", "Bergheim/Nordrhein-Westfalen", "Bergkamen/Nordrhein-Westfalen",
		"Bergedorf/Hamburg", "Bergneustadt/Nordrhein-Westfalen", "Bergen auf Rügen/Mecklenburg-Vorpommern",
		"Bergen/Niedersachsen", "Bergrheinfeld/Bayern",
	}
	if strings.Join(names(got), "|") != strings.Join(want, "|") {
		t.Fatalf("berg:\n got %v\nwant %v", names(got), want)
	}
	if len(got) != places.MaxResults {
		t.Fatalf("%d hits", len(got))
	}
	if !x.Loaded() {
		t.Fatal("not loaded after a search")
	}
	if p := got[0]; p.Lat != 50.1 || p.Lng != 11.9 || p.Population != 300 || p.District != "Landkreis Hof" || p.Country != "DE" {
		t.Fatalf("Berg: %+v", p)
	}

	for _, q := range []string{"", " ", "b", " b ", "ü", "xyz", "bergz"} {
		got, err := x.Search(q)
		if err != nil || len(got) != 0 {
			t.Errorf("%q: %v, %v", q, names(got), err)
		}
	}
}

func TestShortQueryLoadsNothing(t *testing.T) {
	x := places.New(gz(t, "Au\tDE\tBayern\tKreis\t48.5\t11.7\t0\t"))
	for _, q := range []string{"", "a", "  a  "} {
		if got, _ := x.Search(q); len(got) != 0 || x.Loaded() {
			t.Fatalf("%q: %v, loaded %v", q, got, x.Loaded())
		}
	}
	if got, _ := x.Search("au"); len(got) != 1 {
		t.Fatalf("au: %v", got)
	}
}

func TestBrokenData(t *testing.T) {
	for name, data := range map[string][]byte{
		"not gzip":    []byte("Berg\tDE"),
		"columns":     gz(t, "Berg\tDE\tBayern"),
		"latitude":    gz(t, "Berg\tDE\tBayern\tKreis\t50.12345\t11.9\t0\t"),
		"population":  gz(t, "Berg\tDE\tBayern\tKreis\t50.1\t11.9\t-1\t"),
		"empty name":  gz(t, "\tDE\tBayern\tKreis\t50.1\t11.9\t0\t"),
		"coordinates": gz(t, "Berg\tDE\tBayern\tKreis\tfifty\t11.9\t0\t"),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := places.New(data).Search("berg"); err == nil {
				t.Fatal("no error")
			}
		})
	}
}

func TestFold(t *testing.T) {
	for _, tc := range []struct{ in, plain, umlautE string }{
		{"München", "munchen", "muenchen"},
		{"Weißenfels", "weissenfels", "weissenfels"},
		{"Zürich", "zurich", "zuerich"},
		{"Genève", "geneve", "geneve"},
		{"Ölsnitz/Erzgeb.", "olsnitz/erzgeb.", "oelsnitz/erzgeb."},
		{"ÄRZEN", "arzen", "aerzen"},
		{"Žatec", "zatec", "zatec"},
	} {
		if got := places.Fold(tc.in, false); got != tc.plain {
			t.Errorf("Fold(%q) = %q, want %q", tc.in, got, tc.plain)
		}
		if got := places.Fold(tc.in, true); got != tc.umlautE {
			t.Errorf("Fold(%q, umlautE) = %q, want %q", tc.in, got, tc.umlautE)
		}
	}
}

// TestBudget: the embedded file stays within 3 MB, loading it within 8 MB
// of heap.
func TestBudget(t *testing.T) {
	if n := places.Embedded(); n > 3<<20 {
		t.Fatalf("embedded data %d bytes, budget 3 MB", n)
	}
	x := places.Fresh()
	if x.Loaded() {
		t.Fatal("loaded before the first search")
	}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	if _, err := x.Search("chemnitz"); err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	grown := int64(after.HeapAlloc) - int64(before.HeapAlloc)
	t.Logf("heap after loading: +%.2f MB", float64(grown)/(1<<20))
	if grown > 8<<20 {
		t.Fatalf("heap grew by %d bytes, budget 8 MB", grown)
	}
	runtime.KeepAlive(x)
}
