package pseudo

import (
	"strings"
	"testing"
)

func TestPseudonymize(t *testing.T) {
	for name, tc := range map[string]struct {
		known []string
		in    string
		want  string
		count int
	}{
		"nothing":             {nil, "Vorname;Nachname;Eintritt", "Vorname;Nachname;Eintritt", 0},
		"email":               {nil, "Kontakt anna.test@example.org bitte", "Kontakt ⟨P1⟩ bitte", 1},
		"email twice":         {nil, "a@example.org, a@example.org", "⟨P1⟩, ⟨P1⟩", 1},
		"two emails":          {nil, "a@example.org b@example.net", "⟨P1⟩ ⟨P2⟩", 2},
		"iban valid":          {nil, "IBAN DE89370400440532013000 Ende", "IBAN ⟨P1⟩ Ende", 1},
		"iban with spaces":    {nil, "DE89 3704 0044 0532 0130 00, danke", "⟨P1⟩, danke", 1},
		"iban lower case":     {nil, "de89370400440532013000", "⟨P1⟩", 1},
		"iban then word":      {nil, "DE89 3704 0044 0532 0130 00 bei der Bank", "⟨P1⟩ bei der Bank", 1},
		"iban invalid":        {nil, "DE89370400440532013001", "DE89370400440532013001", 0},
		"iban too short":      {nil, "DE8937040044", "DE8937040044", 0},
		"phone national":      {nil, "Tel. 0371 1234567", "Tel. ⟨P1⟩", 1},
		"phone international": {nil, "+49 371 123-4567", "⟨P1⟩", 1},
		"phone brackets":      {nil, "(0371) 123456", "⟨P1⟩", 1},
		"date is no phone":    {nil, "01.02.2020", "01.02.2020", 0},
		"short number":        {nil, "PLZ 09111", "PLZ 09111", 0},
		"known name":          {[]string{"Quirinella", "Zwetschgenbaum"}, "Quirinella Zwetschgenbaum zahlt", "⟨P1⟩ ⟨P2⟩ zahlt", 2},
		"known any case":      {[]string{"Quirinella"}, "QUIRINELLA und quirinella", "⟨P1⟩ und ⟨P2⟩", 2},
		"known longest":       {[]string{"Anna", "Anna Maria"}, "Anna Maria und Anna", "⟨P1⟩ und ⟨P2⟩", 2},
		"known too short":     {[]string{"A", " "}, "A und B", "A und B", 0},
		"known address":       {[]string{"Hauptstraße 1"}, "wohnt Hauptstraße 1, 09111", "wohnt ⟨P1⟩, 09111", 1},
		"token in input":      {nil, "⟨P1⟩ a@example.org", "⟨P1⟩ ⟨P2⟩", 1},
		"mixed":               {[]string{"Musterverein"}, "Musterverein: m@example.org, DE89370400440532013000, 0171 2345678", "⟨P1⟩: ⟨P2⟩, ⟨P3⟩, ⟨P4⟩", 4},
	} {
		t.Run(name, func(t *testing.T) {
			p := New(tc.known...)
			got := p.Pseudonymize(tc.in)
			if got != tc.want {
				t.Fatalf("Pseudonymize(%q) = %q, want %q", tc.in, got, tc.want)
			}
			if p.Count() != tc.count {
				t.Errorf("Count = %d, want %d", p.Count(), tc.count)
			}
			if back := p.Restore(got); back != tc.in {
				t.Errorf("Restore = %q, want %q", back, tc.in)
			}
		})
	}
}

// TestRestoreUnknown: placeholders the Pseudonymizer did not issue stay as
// they are.
func TestRestoreUnknown(t *testing.T) {
	p := New()
	x := p.Pseudonymize("a@example.org")
	got := p.Restore(x + " ⟨P7⟩ ⟨P⟩ ⟨Px⟩")
	if got != "a@example.org ⟨P7⟩ ⟨P⟩ ⟨Px⟩" {
		t.Fatalf("Restore = %q", got)
	}
}

// TestSamePlaceholderAcrossCalls: one Pseudonymizer keeps its mapping over
// several texts, so an answer can name a value from any of them.
func TestSamePlaceholderAcrossCalls(t *testing.T) {
	p := New()
	a := p.Pseudonymize("a@example.org")
	b := p.Pseudonymize("x a@example.org b@example.org")
	if a != "⟨P1⟩" || b != "x ⟨P1⟩ ⟨P2⟩" {
		t.Fatalf("a %q, b %q", a, b)
	}
	if strings.Contains(p.Restore(b), "⟨") {
		t.Fatalf("restore %q", p.Restore(b))
	}
}

func TestValidIBAN(t *testing.T) {
	for _, c := range []struct {
		in   string
		want bool
	}{
		{"DE89370400440532013000", true},
		{"GB82WEST12345698765432", true},
		{"AT611904300234573201", true},
		{"de89370400440532013000", true},
		{"DE89370400440532013001", false},
		{"DE8937040044", false},
		{"1289370400440532013000", false},
		{"DEXX370400440532013000", false},
		{"DE89-370400440532013000", false},
		{"DE89370400440532013000DE89370400440532013000", false},
	} {
		if got := ValidIBAN(c.in); got != c.want {
			t.Errorf("ValidIBAN(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestWhole(t *testing.T) {
	p := New()
	a := p.Whole("Anna")
	if a == "Anna" || p.Whole("Anna") != a || p.Whole("") != "" || p.Count() != 1 {
		t.Fatalf("Whole: %q, count %d", a, p.Count())
	}
	if b := p.Whole("01.02.1980"); b == a || p.Restore(a+" "+b) != "Anna 01.02.1980" {
		t.Fatalf("Restore: %q", p.Restore(a+" "+b))
	}
}
