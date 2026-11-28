package sepa

import (
	"math"
	"strings"
)

// Field lengths of the texts in the file (EPC implementation guidelines).
const (
	MaxNameLen    = 70
	MaxPurposeLen = 140
	MaxIDLen      = 35
)

// replacements spell letters outside the basic Latin set of SEPA in it;
// German umlauts as the DK recommends, other accents without them.
var replacements = map[rune]string{
	'ä': "ae", 'ö': "oe", 'ü': "ue", 'Ä': "Ae", 'Ö': "Oe", 'Ü': "Ue", 'ß': "ss", 'ẞ': "SS",
	'&': "+",
	'à': "a", 'á': "a", 'â': "a", 'ã': "a", 'å': "a", 'æ': "ae", 'ç': "c", 'è': "e", 'é': "e", 'ê': "e", 'ë': "e",
	'ì': "i", 'í': "i", 'î': "i", 'ï': "i", 'ñ': "n", 'ò': "o", 'ó': "o", 'ô': "o", 'õ': "o", 'ø': "o", 'œ': "oe",
	'ù': "u", 'ú': "u", 'û': "u", 'ý': "y", 'ÿ': "y",
	'À': "A", 'Á': "A", 'Â': "A", 'Ã': "A", 'Å': "A", 'Æ': "AE", 'Ç': "C", 'È': "E", 'É': "E", 'Ê': "E", 'Ë': "E",
	'Ì': "I", 'Í': "I", 'Î': "I", 'Ï': "I", 'Ñ': "N", 'Ò': "O", 'Ó': "O", 'Ô': "O", 'Õ': "O", 'Ø': "O", 'Œ': "OE",
	'Ù': "U", 'Ú': "U", 'Û': "U", 'Ý': "Y",
	'š': "s", 'Š': "S", 'ž': "z", 'Ž': "Z", 'č': "c", 'Č': "C", 'ł': "l", 'Ł': "L",
}

// IsBasicLatin reports whether r is in the character set of SEPA: a-z,
// A-Z, 0-9 and / - ? : ( ) . , ' + and space.
func IsBasicLatin(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return true
	}
	return strings.ContainsRune("/-?:().,'+ ", r)
}

// isSpace reports whether Text folds r into one space.
func isSpace(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == '\r' }

// Fits reports whether Text keeps s whole in at most max characters:
// every character is in the set of SEPA, a space or spelt out (none
// becomes '.'), and nothing is cut.
func Fits(s string, max int) bool {
	for _, r := range s {
		if !isSpace(r) && !IsBasicLatin(r) && replacements[r] == "" {
			return false
		}
	}
	return len(Text(s, math.MaxInt)) <= max
}

// Text returns s in the character set of SEPA, at most max characters:
// umlauts and ß spelt out (ä→ae), & as +, accented letters without the
// accent, any other character as '.', white space as one space.
func Text(s string, max int) string {
	var b strings.Builder
	space := false
	for _, r := range strings.TrimSpace(s) {
		switch {
		case isSpace(r):
			space = true
			continue
		case space:
			b.WriteByte(' ')
		}
		space = false
		switch {
		case IsBasicLatin(r):
			b.WriteRune(r)
		case replacements[r] != "":
			b.WriteString(replacements[r])
		default:
			b.WriteByte('.')
		}
	}
	out := b.String()
	if len(out) > max {
		out = strings.TrimRight(out[:max], " ")
	}
	return out
}
