package words

import (
	"errors"
	"testing"
)

func TestEuro(t *testing.T) {
	for _, tc := range []struct {
		cents int64
		want  string
	}{
		{100, "ein Euro"},
		{1600, "sechzehn Euro"},
		{1700, "siebzehn Euro"},
		{2100, "einundzwanzig Euro"},
		{10000, "einhundert Euro"},
		{10100, "einhunderteins Euro"},
		{100000, "eintausend Euro"},
		{100100, "eintausendeins Euro"},
		{132200, "eintausenddreihundertzweiundzwanzig Euro"},
		{10000000, "einhunderttausend Euro"},
		{10100000, "einhunderteintausend Euro"},
		{2100000, "einundzwanzigtausend Euro"},
		{100000000, "eine Million Euro"},
		{120000000, "eine Million zweihunderttausend Euro"},
		{200000000, "zwei Millionen Euro"},
		{100000100, "eine Million eins Euro"},
		{999999999, "neun Millionen neunhundertneunundneunzigtausendneunhundertneunundneunzig Euro und neunundneunzig Cent"},
		{1250, "zwölf Euro und fünfzig Cent"},
		{1, "ein Cent"},
		{50, "fünfzig Cent"},
		{101, "ein Euro und ein Cent"},
		{3011, "dreißig Euro und elf Cent"},
	} {
		got, err := Euro(tc.cents)
		if err != nil || got != tc.want {
			t.Errorf("Euro(%d) = %q %v, want %q", tc.cents, got, err, tc.want)
		}
	}
	for _, cents := range []int64{0, -1, MaxCents + 1} {
		if _, err := Euro(cents); !errors.Is(err, ErrRange) {
			t.Errorf("Euro(%d): %v", cents, err)
		}
	}
}
