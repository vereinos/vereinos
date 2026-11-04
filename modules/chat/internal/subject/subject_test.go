package subject

import (
	"strings"
	"testing"
)

func TestValid(t *testing.T) {
	for _, tc := range []struct {
		name string
		s    string
		ok   bool
	}{
		{"pairwise subject", "Xk2-pairwise_ada.9~", true},
		{"one character", "a", true},
		{"MaxLen characters", strings.Repeat("a", MaxLen), true},
		{"empty", "", false},
		{"too long", strings.Repeat("a", MaxLen+1), false},
		{"space", "a b", false},
		{"tab", "a\tb", false},
		{"newline", "a\nb", false},
		{"NUL", "a\x00b", false},
		{"DEL", "a\x7fb", false},
		{"not ASCII", "adä", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Valid(tc.s); got != tc.ok {
				t.Fatalf("Valid(%q) = %v, want %v", tc.s, got, tc.ok)
			}
		})
	}
}
