package datev

// Replacement is the byte of a character Windows-1252 cannot hold.
const Replacement = '_'

// cp1252High maps the characters of 0x80–0x9F of Windows-1252 (the rest
// of that range is undefined there). Source: unicode.org/Public/MAPPINGS/
// VENDORS/MICSFT/WINDOWS/CP1252.TXT.
var cp1252High = map[rune]byte{
	'€': 0x80, '‚': 0x82, 'ƒ': 0x83, '„': 0x84, '…': 0x85, '†': 0x86, '‡': 0x87, 'ˆ': 0x88,
	'‰': 0x89, 'Š': 0x8A, '‹': 0x8B, 'Œ': 0x8C, 'Ž': 0x8E, '‘': 0x91, '’': 0x92, '“': 0x93,
	'”': 0x94, '•': 0x95, '–': 0x96, '—': 0x97, '˜': 0x98, '™': 0x99, 'š': 0x9A, '›': 0x9B,
	'œ': 0x9C, 'ž': 0x9E, 'Ÿ': 0x9F,
}

// AppendCP1252 appends s in Windows-1252, the code page of the DATEV
// format, to dst. Control characters, invalid UTF-8 and characters the
// code page lacks become Replacement, one byte each.
func AppendCP1252(dst []byte, s string) []byte {
	for _, r := range s {
		switch {
		case r >= 0x20 && r < 0x7F:
			dst = append(dst, byte(r))
		case r >= 0xA0 && r <= 0xFF:
			dst = append(dst, byte(r))
		default:
			if b, ok := cp1252High[r]; ok {
				dst = append(dst, b)
			} else {
				dst = append(dst, Replacement)
			}
		}
	}
	return dst
}
