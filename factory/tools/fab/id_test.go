package main

import (
	"regexp"
	"strings"
	"testing"
)

func TestSlug(t *testing.T) {
	tests := []struct{ title, want string }{
		{"Mitglieder als CSV exportieren", "mitglieder-als-csv-exportieren"},
		{"Größe ändern: Übersicht & Füße", "groesse-aendern-uebersicht-fuesse"},
		{"  --Kern/Supervisor: Café 2.0!  ", "kern-supervisor-cafe-2-0"},
		{strings.Repeat("abcdefghij ", 5), "abcdefghij-abcdefghij-abcdefghij-abcdefg"},
		{"Kern Modulseite gliedern Reiter Installiert", "kern-modulseite-gliedern-reiter-installi"},
		{"!!!", "job"},
	}
	for _, tt := range tests {
		got := Slug(tt.title)
		if got != tt.want {
			t.Errorf("Slug(%q) = %q, want %q", tt.title, got, tt.want)
		}
		if len(got) > 40 || strings.HasSuffix(got, "-") {
			t.Errorf("Slug(%q) = %q: too long or trailing dash", tt.title, got)
		}
	}
}

func TestNewID(t *testing.T) {
	re := regexp.MustCompile(`^fabrik-werkzeuge-[0-9a-f]{4}$`)
	a, err := NewID("Fabrik-Werkzeuge")
	if err != nil {
		t.Fatal(err)
	}
	if !re.MatchString(a) {
		t.Errorf("id = %q", a)
	}
}
