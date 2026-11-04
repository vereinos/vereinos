// Package subject holds the rule for the subject of an account: the
// pairwise subject the core hands the module at sign-in.
package subject

// MaxLen bounds the subject the module stores; the core's pairwise
// subject has 43 characters.
const MaxLen = 255

// Valid accepts 1 to MaxLen printable ASCII characters without spaces: a
// subject goes into paths and keys and must not carry separators.
func Valid(s string) bool {
	if s == "" || len(s) > MaxLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] <= ' ' || s[i] > '~' {
			return false
		}
	}
	return true
}
