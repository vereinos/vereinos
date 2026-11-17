package manifest

import (
	"slices"
	"strings"
)

// HelpersRead lets a module read the helpers of its users over the back
// channel (GET /api/v1/module/helpers, sdk/kern-erreichen.md): who works
// with whom, guests included once the administration confirmed
// provides.guest_rights.
const HelpersRead = "core.helpers.read"

// MaxGuestRights is how many rights provides.guest_rights may list.
const MaxGuestRights = 8

// validateGuestRights checks provides.guest_rights: a present list has
// 1–MaxGuestRights rights of provides.rights, each once, and leaves at
// least one right of provides.rights out. Only a member with such a right
// can host guests in the module (docs/konzept-gastkonten.md, E3); a module
// whose every right is a guest right would have no host.
func (m *Manifest) validateGuestRights(fail func(format string, args ...any)) {
	g := m.Provides.GuestRights
	if g == nil {
		return
	}
	if len(g) == 0 || len(g) > MaxGuestRights {
		fail("provides.guest_rights: 1–%d rights, got %d", MaxGuestRights, len(g))
	}
	seen := make(map[string]bool, len(g))
	for _, r := range g {
		switch {
		case !slices.Contains(m.Provides.Rights, r):
			fail("provides.guest_rights: %q is not in provides.rights", r)
		case seen[r]:
			fail("provides.guest_rights: %q is listed twice", r)
		}
		seen[r] = true
	}
	if len(g) > 0 && !slices.ContainsFunc(m.Provides.Rights, func(r string) bool { return !seen[r] }) {
		fail("provides.guest_rights: at least one right of provides.rights must stay outside, for the members who host guests")
	}
}

// dropInvalidGuestRights removes guest rights that break a rule, as a
// whole, for ParseInstalled.
func (m *Manifest) dropInvalidGuestRights() []string {
	if m.Provides.GuestRights == nil {
		return nil
	}
	bad := false
	m.validateGuestRights(func(string, ...any) { bad = true })
	if !bad {
		return nil
	}
	m.Provides.GuestRights = nil
	return []string{"provides.guest_rights"}
}

// IsGuestRight reports whether provides.guest_rights lists r.
func (m *Manifest) IsGuestRight(r string) bool { return slices.Contains(m.Provides.GuestRights, r) }

// ValidGuestRights reports whether guest could be provides.guest_rights
// of module id as far as the list alone tells: at most MaxGuestRights
// rights of the module, each once. The core checks the guest rights in
// the catalog of the supervisor with it; the supervisor checked the
// whole manifest.
func ValidGuestRights(id string, guest []string) bool {
	if len(guest) > MaxGuestRights {
		return false
	}
	seen := make(map[string]bool, len(guest))
	for _, r := range guest {
		if seen[r] || !rightPattern.MatchString(r) || !strings.HasPrefix(r, id+".") {
			return false
		}
		seen[r] = true
	}
	return true
}

// ValidRightName reports whether names could name a right in
// provides.right_names: in de and en, no other language, each a label
// the core shows (validLabel).
func ValidRightName(names map[string]string) bool {
	if len(names) != 2 {
		return false
	}
	for _, lang := range []string{"de", "en"} {
		if n, ok := names[lang]; !ok || !validLabel(n, maxRightNameLen) {
			return false
		}
	}
	return true
}
