package printout

import "testing"

func TestAmount(t *testing.T) {
	for _, tc := range []struct {
		cents  int64
		de, en string
	}{
		{0, "0,00 €", "€0.00"},
		{5, "0,05 €", "€0.05"},
		{3100, "31,00 €", "€31.00"},
		{123456789, "1.234.567,89 €", "€1,234,567.89"},
		{-1550, "-15,50 €", "€-15.50"},
	} {
		if got := catalog["de"].money(tc.cents); got != tc.de {
			t.Errorf("de %d: %q, want %q", tc.cents, got, tc.de)
		}
		if got := catalog["en"].money(tc.cents); got != tc.en {
			t.Errorf("en %d: %q, want %q", tc.cents, got, tc.en)
		}
	}
}

func TestGroupIBAN(t *testing.T) {
	if got := groupIBAN("DE89370400440532013000"); got != "DE89 3704 0044 0532 0130 00" {
		t.Fatal(got)
	}
	if !ValidLang("de") || !ValidLang("en") || ValidLang("fr") || ValidLang("") {
		t.Fatal("ValidLang")
	}
}
