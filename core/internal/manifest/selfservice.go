package manifest

// SelfService is provides.self_service: the one page of a module meant
// for every member with an account, such as "My donations". The core
// shows a link to Path below the address of the module under "For me" in
// the top bar and as a tile on the desk to accounts with a member that are
// no guests (access.SelfServiceVisible). It grants no right: the page
// checks the member itself (sdk/pflicht-endpunkte.md, "Selbstbedienung").
type SelfService struct {
	Path string          `json:"path"`
	Name SelfServiceName `json:"name"`
}

// SelfServiceName is the name of the page; both languages are required.
type SelfServiceName struct {
	DE string `json:"de"`
	EN string `json:"en"`
}

// MaxSelfServiceNameLen is the most characters of a name of
// provides.self_service.
const MaxSelfServiceNameLen = 40

// validateSelfService checks provides.self_service: a path like that of
// provides.setup (ValidSetupPath) and a name in de and en.
func (m *Manifest) validateSelfService(fail func(format string, args ...any)) {
	s := m.Provides.SelfService
	if s == nil {
		return
	}
	if !ValidSetupPath(s.Path) {
		fail("provides.self_service.path %q: must start with /, have at most %d characters of letters, digits, /, _ and -, and contain neither // nor ..", s.Path, MaxSetupPathLen)
	}
	for _, n := range [][2]string{{"de", s.Name.DE}, {"en", s.Name.EN}} {
		if !validLabel(n[1], MaxSelfServiceNameLen) {
			fail("provides.self_service.name %q: 1–%d characters, not only spaces, and no control or format characters", n[0], MaxSelfServiceNameLen)
		}
	}
}

// dropInvalidSelfService removes a provides.self_service that breaks a
// rule, for ParseInstalled: the module then shows no page for members.
func (m *Manifest) dropInvalidSelfService() []string {
	if m.Provides.SelfService == nil {
		return nil
	}
	bad := false
	m.validateSelfService(func(string, ...any) { bad = true })
	if !bad {
		return nil
	}
	m.Provides.SelfService = nil
	return []string{"provides.self_service"}
}
