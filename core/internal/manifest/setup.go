package manifest

import (
	"regexp"
	"slices"
	"strings"
)

// Setup is provides.setup: the setup wizard of a module with settings it
// needs before it is of use. The module reports the state of the wizard
// at GET /vos/setup (vos-setup.v1); the core shows a card on the desk and
// a button in the module overview that lead to Path below the address of
// the module, for accounts holding Right (docs/schreibtisch.md).
type Setup struct {
	Path  string `json:"path"`
	Right string `json:"right"`
}

// MaxSetupPathLen is the most characters of provides.setup.path.
const MaxSetupPathLen = 128

// setupPathPattern allows letters, digits, "/", "_" and "-" after a
// leading "/": no query, no fragment, no dot, so nothing leads off the
// address of the module.
var setupPathPattern = regexp.MustCompile(`^/[A-Za-z0-9/_-]{0,127}$`)

// ValidSetupPath reports whether p can be provides.setup.path: a path
// below the address of the module of at most MaxSetupPathLen characters,
// without "//" (which a browser would read as another host) and "..".
func ValidSetupPath(p string) bool {
	return setupPathPattern.MatchString(p) && !strings.Contains(p, "//") && !strings.Contains(p, "..")
}

// validateSetup checks provides.setup: a valid path and a right of
// provides.rights, so only the module's own right shows the wizard.
func (m *Manifest) validateSetup(fail func(format string, args ...any)) {
	s := m.Provides.Setup
	if s == nil {
		return
	}
	if !ValidSetupPath(s.Path) {
		fail("provides.setup.path %q: must start with /, have at most %d characters of letters, digits, /, _ and -, and contain neither // nor ..", s.Path, MaxSetupPathLen)
	}
	if !slices.Contains(m.Provides.Rights, s.Right) {
		fail("provides.setup.right %q is not in provides.rights", s.Right)
	}
}

// dropInvalidSetup removes a provides.setup that breaks a rule, for
// ParseInstalled: the module then offers no wizard.
func (m *Manifest) dropInvalidSetup() []string {
	if m.Provides.Setup == nil {
		return nil
	}
	bad := false
	m.validateSetup(func(string, ...any) { bad = true })
	if !bad {
		return nil
	}
	m.Provides.Setup = nil
	return []string{"provides.setup"}
}
