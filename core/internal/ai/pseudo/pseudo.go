// Package pseudo replaces personal data in a text by placeholders before
// the text leaves the server, and maps an answer back. It replaces e-mail
// addresses, IBANs with a valid check sum, telephone numbers and the known
// values a caller passes (names, addresses) by ⟨P1⟩, ⟨P2⟩ … The mapping
// lives only in one Pseudonymizer, that is in the memory of one call.
package pseudo

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// MinKnown is the shortest known value that is replaced; shorter ones
// would match inside ordinary words.
const MinKnown = 2

var (
	emailPattern = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9\-]+(?:\.[A-Za-z0-9\-]+)*\.[A-Za-z]{2,}`)
	// phonePattern starts with +, 0 or (0 and may contain spaces, hyphens,
	// slashes and brackets; Pseudonymize takes those with 7 to 15 digits.
	phonePattern = regexp.MustCompile(`(?:\+\d|\(0|\b0)[\d \-/()]{5,}\d`)
	ibanStart    = regexp.MustCompile(`(?i)\b[a-z]{2}[0-9]{2}`)
	tokenPattern = regexp.MustCompile(`⟨P([0-9]+)⟩`)
)

// Pseudonymizer holds the mapping of one call. It is not safe for
// concurrent use.
type Pseudonymizer struct {
	known   []*regexp.Regexp
	byValue map[string]string
	byToken map[string]string
	next    int
}

// New returns a Pseudonymizer that also replaces the known values, matched
// without regard to case. Values shorter than MinKnown characters or only
// of spaces are ignored.
func New(known ...string) *Pseudonymizer {
	p := &Pseudonymizer{byValue: map[string]string{}, byToken: map[string]string{}, next: 1}
	var values []string
	for _, k := range known {
		k = strings.TrimSpace(k)
		if utf8.RuneCountInString(k) >= MinKnown && !slices.Contains(values, k) {
			values = append(values, k)
		}
	}
	// Longest first, so "Anna Maria" wins over "Anna".
	slices.SortStableFunc(values, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	for _, k := range values {
		p.known = append(p.known, regexp.MustCompile(`(?i)`+regexp.QuoteMeta(k)))
	}
	return p
}

// Count is the number of distinct values replaced so far.
func (p *Pseudonymizer) Count() int { return len(p.byToken) }

type span struct{ start, end int }

// Pseudonymize returns s with every match replaced. The same value gets
// the same placeholder within one Pseudonymizer.
func (p *Pseudonymizer) Pseudonymize(s string) string {
	var spans []span
	taken := func(a, b int) bool {
		for _, sp := range spans {
			if a < sp.end && sp.start < b {
				return true
			}
		}
		return false
	}
	add := func(a, b int) {
		if a < b && !taken(a, b) {
			spans = append(spans, span{a, b})
		}
	}
	// In order of priority: known values, e-mail addresses, IBANs,
	// telephone numbers.
	for _, k := range p.known {
		for _, m := range k.FindAllStringIndex(s, -1) {
			add(m[0], m[1])
		}
	}
	for _, m := range emailPattern.FindAllStringIndex(s, -1) {
		add(m[0], m[1])
	}
	for _, m := range ibanStart.FindAllStringIndex(s, -1) {
		if end, ok := ibanEnd(s, m[0]); ok {
			add(m[0], end)
		}
	}
	for _, m := range phonePattern.FindAllStringIndex(s, -1) {
		if n := countDigits(s[m[0]:m[1]]); n >= 7 && n <= 15 {
			add(m[0], m[1])
		}
	}
	if len(spans) == 0 {
		return s
	}
	slices.SortFunc(spans, func(a, b span) int { return cmp.Compare(a.start, b.start) })
	var b strings.Builder
	last := 0
	for _, sp := range spans {
		b.WriteString(s[last:sp.start])
		b.WriteString(p.token(s[sp.start:sp.end], s))
		last = sp.end
	}
	b.WriteString(s[last:])
	return b.String()
}

// Whole returns one placeholder for all of s, for a text that as a whole
// may be personal data (a value where a header was expected). An empty s
// stays empty.
func (p *Pseudonymizer) Whole(s string) string {
	if s == "" {
		return s
	}
	return p.token(s, s)
}

// token returns the placeholder of value, issuing a new one if needed. A
// placeholder that occurs in the text itself is skipped, so Restore never
// confuses it with one of ours.
func (p *Pseudonymizer) token(value, text string) string {
	if t, ok := p.byValue[value]; ok {
		return t
	}
	t := ""
	for {
		t = "⟨P" + strconv.Itoa(p.next) + "⟩"
		p.next++
		if !strings.Contains(text, t) {
			break
		}
	}
	p.byValue[value] = t
	p.byToken[t] = value
	return t
}

// Restore replaces the placeholders this Pseudonymizer issued by their
// values. Unknown placeholders stay as they are.
func (p *Pseudonymizer) Restore(s string) string {
	return tokenPattern.ReplaceAllStringFunc(s, func(t string) string {
		if v, ok := p.byToken[t]; ok {
			return v
		}
		return t
	})
}

func countDigits(s string) int {
	n := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n++
		}
	}
	return n
}

// ibanEnd returns the end of the longest IBAN with a valid check sum
// starting at start: country code, check digits and up to 30 more letters
// or digits, single spaces allowed between them, not followed by a letter
// or digit.
func ibanEnd(s string, start int) (int, bool) {
	var compact []byte
	var ends []int // ends[i] is the end in s after i+1 characters of compact
	space := false
	for i := start; i < len(s) && len(compact) < 34; i++ {
		c := s[i]
		switch {
		case c == ' ' && !space && len(compact) >= 4:
			space = true
			continue
		case isAlnum(c):
			compact = append(compact, c)
			ends = append(ends, i+1)
			space = false
			continue
		}
		break
	}
	for n := len(compact); n >= 15; n-- {
		end := ends[n-1]
		if end < len(s) && isAlnum(s[end]) {
			continue
		}
		if ValidIBAN(string(compact[:n])) {
			return end, true
		}
	}
	return 0, false
}

func isAlnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// ValidIBAN reports whether s (without spaces) has the form of an IBAN and
// a valid check sum (ISO 13616, modulo 97).
func ValidIBAN(s string) bool {
	s = strings.ToUpper(s)
	if len(s) < 15 || len(s) > 34 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		switch {
		case i < 2 && (c < 'A' || c > 'Z'), i >= 2 && i < 4 && (c < '0' || c > '9'), !isAlnum(c):
			return false
		}
	}
	// Rearranged and with letters as 10…35, the number modulo 97 is 1;
	// computed piecewise, since it has up to 68 digits.
	mod := 0
	for _, r := range s[4:] + s[:4] {
		if r >= 'A' {
			mod = (mod*100 + int(r-'A') + 10) % 97
		} else {
			mod = (mod*10 + int(r-'0')) % 97
		}
	}
	return mod == 1
}
