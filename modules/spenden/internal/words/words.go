// Package words writes an amount in German words for the field "in
// Buchstaben" of a donation receipt: one word per number as the official
// form expects it, no filler such as "X" (BMF 07.11.2013, Tz. 5).
package words

import (
	"errors"
	"strings"
)

// MaxCents is the greatest amount Euro writes (9 999 999,99 €).
const MaxCents = 999_999_999

// ErrRange means the amount is not between 1 and MaxCents cents.
var ErrRange = errors.New("words: amount out of range")

var (
	units = [...]string{"", "eins", "zwei", "drei", "vier", "fünf", "sechs", "sieben", "acht", "neun",
		"zehn", "elf", "zwölf", "dreizehn", "vierzehn", "fünfzehn", "sechzehn", "siebzehn", "achtzehn", "neunzehn"}
	tens = [...]string{"", "", "zwanzig", "dreißig", "vierzig", "fünfzig", "sechzig", "siebzig", "achtzig", "neunzig"}
)

// Euro writes cents as "zwölf Euro und fünfzig Cent", "ein Euro",
// "fünfzig Cent"; ErrRange outside 1 to MaxCents.
func Euro(cents int64) (string, error) {
	if cents < 1 || cents > MaxCents {
		return "", ErrRange
	}
	euros, rest := cents/100, cents%100
	var parts []string
	if euros > 0 {
		parts = append(parts, number(euros)+" Euro")
	}
	if rest > 0 {
		parts = append(parts, number(rest)+" Cent")
	}
	return strings.Join(parts, " und "), nil
}

// number writes n (1 to 999 999 999) as a numeral before a unit: 1 is
// "ein", a final 1 of a greater number "eins" (einhunderteins).
func number(n int64) string {
	if n == 1 {
		return "ein"
	}
	var parts []string
	if m := n / 1_000_000; m > 0 {
		if m == 1 {
			parts = append(parts, "eine Million")
		} else {
			parts = append(parts, below1000(m, true)+" Millionen")
		}
	}
	var b strings.Builder
	if k := n / 1000 % 1000; k > 0 {
		b.WriteString(below1000(k, false) + "tausend")
	}
	if r := n % 1000; r > 0 {
		b.WriteString(below1000(r, true))
	}
	if b.Len() > 0 {
		parts = append(parts, b.String())
	}
	return strings.Join(parts, " ")
}

// below1000 writes n (1 to 999); a 1 in the last place is "eins" when
// final, else "ein" (eintausend, einhunderteintausend).
func below1000(n int64, final bool) string {
	var b strings.Builder
	if h := n / 100; h > 0 {
		b.WriteString(stem(h) + "hundert")
	}
	switch r := n % 100; {
	case r == 1 && !final:
		b.WriteString("ein")
	case r > 0 && r < 20:
		b.WriteString(units[r])
	case r >= 20:
		if u := r % 10; u > 0 {
			b.WriteString(stem(u) + "und")
		}
		b.WriteString(tens[r/10])
	}
	return b.String()
}

// stem is a digit before "hundert" or "und": ein, zwei, …
func stem(d int64) string {
	if d == 1 {
		return "ein"
	}
	return units[d]
}
