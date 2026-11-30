package manifest

import (
	"maps"
	"regexp"
	"slices"
)

// LedgerRead lets a module fetch the booking suggestions of the modules
// with provides.ledger through the core (GET /api/v1/module/ledger,
// sdk/kern-erreichen.md, package ledgerfwd). A source needs no
// permission of the core.
const LedgerRead = "core.ledger.read"

// Ledger is provides.ledger: the kinds of entries the module offers in
// its feed GET /vos/ledger (vos-ledger.v1, sdk/pflicht-endpunkte.md).
type Ledger struct {
	Kinds []LedgerKind `json:"kinds"`
}

// LedgerKind is one kind of provides.ledger. Personal marks kinds whose
// entries are single items of a person; it is required, so a module
// decides it for every kind.
type LedgerKind struct {
	Kind     string            `json:"kind"`
	Name     map[string]string `json:"name"`
	Personal *bool             `json:"personal"`
}

// MaxLedgerKinds is how many kinds provides.ledger may list, and
// maxLedgerKindLen how many characters a kind may have.
const (
	MaxLedgerKinds   = 10
	maxLedgerKindLen = 64
)

// LedgerKindPattern is the pattern of a kind in provides.ledger and in
// the entries of vos-ledger.v1, at most 64 characters.
var LedgerKindPattern = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z][a-z0-9-]*)*$`)

// KindNames returns the kinds of provides.ledger in their order.
func (l *Ledger) KindNames() []string {
	if l == nil {
		return nil
	}
	out := make([]string, len(l.Kinds))
	for i, k := range l.Kinds {
		out[i] = k.Kind
	}
	return out
}

// validateLedger checks provides.ledger: 1–MaxLedgerKinds kinds, each
// once and of LedgerKindPattern, a name in de and en (and no other
// language) by the rules of validLabel, and personal set.
func (m *Manifest) validateLedger(fail func(format string, args ...any)) {
	l := m.Provides.Ledger
	if l == nil {
		return
	}
	if len(l.Kinds) == 0 || len(l.Kinds) > MaxLedgerKinds {
		fail("provides.ledger.kinds: 1–%d kinds, got %d", MaxLedgerKinds, len(l.Kinds))
	}
	validateLedgerKinds(l.Kinds, fail)
}

// validateLedgerKinds checks each kind of provides.ledger for
// validateLedger and ValidLedgerKinds.
func validateLedgerKinds(kinds []LedgerKind, fail func(format string, args ...any)) {
	seen := make(map[string]bool, len(kinds))
	for _, k := range kinds {
		switch {
		case len(k.Kind) > maxLedgerKindLen || !LedgerKindPattern.MatchString(k.Kind):
			fail("provides.ledger: kind %q: 1–64 characters, lowercase letters, digits and dashes in parts separated by dots, each starting with a letter", k.Kind)
		case seen[k.Kind]:
			fail("provides.ledger: kind %q is listed twice", k.Kind)
		}
		seen[k.Kind] = true
		for _, lang := range []string{"de", "en"} {
			if !validLabel(k.Name[lang], maxKindNameLen) {
				fail("provides.ledger: kind %q: the name in %q must have 1–%d characters, not only spaces, and no control or format characters", k.Kind, lang, maxKindNameLen)
			}
		}
		for _, lang := range slices.Sorted(maps.Keys(k.Name)) {
			if lang != "de" && lang != "en" {
				fail("provides.ledger: kind %q: names in de and en only, not %q", k.Kind, lang)
			}
		}
		if k.Personal == nil {
			fail("provides.ledger: kind %q: personal is required (true or false)", k.Kind)
		}
	}
}

// ValidLedgerKinds reports whether kinds could be provides.ledger.kinds
// by the rules of validateLedger; no kinds stand for a module without
// provides.ledger. The core checks the kinds in the catalog of the
// supervisor with it; the supervisor checked the whole manifest.
func ValidLedgerKinds(kinds []LedgerKind) bool {
	if len(kinds) > MaxLedgerKinds {
		return false
	}
	ok := true
	validateLedgerKinds(kinds, func(string, ...any) { ok = false })
	return ok
}
