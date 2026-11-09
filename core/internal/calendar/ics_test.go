package calendar

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// update rewrites the golden files: go test -run TestFeedBytesUnchanged -update
var update = flag.Bool("update", false, "rewrite the golden files in testdata")

// goldenEvents cover every branch of the feed writer: timed and all-day,
// with and without text, location and URL, relative and absolute URL,
// characters to escape and a line to fold inside a UTF-8 sequence.
func goldenEvents() []Event {
	at := time.Date(2026, 10, 20, 7, 30, 0, 0, time.UTC)
	return []Event{
		{
			ID: "11111111-1111-4111-8111-111111111111", Source: "imkerei",
			Title:    map[string]string{"de": "Völkerschau, Stand 3; mit \\ Brot", "en": "Hive check"},
			Text:     map[string]string{"de": "Erste Zeile\r\nZweite Zeile\nDritte: " + strings.Repeat("äöü", 30)},
			Location: "Vereinsheim, Raum 2", URL: "/kalender?datum=2026-11-09",
			Start: time.Date(2026, 11, 9, 17, 30, 0, 0, time.UTC), End: time.Date(2026, 11, 9, 19, 0, 0, 0, time.UTC),
			UpdatedAt: at,
		},
		{
			ID: "22222222-2222-4222-8222-222222222222", Source: "brett",
			Title:  map[string]string{"en": "Summer party"},
			AllDay: true, StartDate: "2026-07-04", EndDate: "2026-07-06",
			URL:       "https://imkerei-k7m2qx9a.verein.example/fest",
			UpdatedAt: at.Add(time.Hour),
		},
		{
			ID: "33333333-3333-4333-8333-333333333333", Source: "brett",
			Title:     map[string]string{"fr": "Réunion"},
			Start:     time.Date(2026, 3, 29, 0, 30, 0, 0, time.UTC),
			End:       time.Date(2026, 3, 29, 1, 30, 0, 0, time.UTC),
			UpdatedAt: at,
		},
	}
}

// The feed must give the same bytes as before the writer could stream:
// testdata/feed.ics was written by the writer before the change.
func TestFeedBytesUnchanged(t *testing.T) {
	e := newEnv(t)
	path := filepath.Join("testdata", "feed.ics")
	for _, lang := range []string{"de", "en"} {
		got := e.s.writeICS(goldenEvents(), lang)
		file := strings.TrimSuffix(path, ".ics") + "-" + lang + ".ics"
		if *update {
			if err := os.MkdirAll("testdata", 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, got, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("%s: feed changed:\n%s\nwant:\n%s", lang, got, want)
		}
	}
}
