package sepa

import (
	"strings"
	"testing"
)

func TestFits(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		want bool
	}{
		{"basic Latin", "TSV Muster e. V.", true},
		{"umlaut", "Sportfreunde Köln", true},
		{"ampersand and accents", "Café & Bühne", true},
		{"70 characters", strings.Repeat("a", 70), true},
		{"71 characters", strings.Repeat("a", 71), false},
		{"star", "Verein ★", false},
		{"70 with umlauts, longer spelt out", strings.Repeat("ä", 36) + strings.Repeat("a", 34), false},
		{"35 umlauts, 70 spelt out", strings.Repeat("ä", 35), true},
		{"35 umlauts and one more, 71 spelt out", strings.Repeat("ä", 35) + "a", false},
		{"spaces folded", "TSV   Muster", true},
		{"Greek", "Όμιλος", false},
		{"emoji", "TSV 🙂", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Fits(tc.in, MaxNameLen); got != tc.want {
				t.Fatalf("Fits(%q) = %v, want %v (Text %q)", tc.in, got, tc.want, Text(tc.in, 1000))
			}
		})
	}
}
