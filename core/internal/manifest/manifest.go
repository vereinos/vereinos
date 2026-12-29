// Package manifest loads and validates module manifests (modules/<id>/module.json).
package manifest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// CorePermissions are the core API capabilities a module may request.
var CorePermissions = map[string]bool{
	MembersRead:             true,
	"core.members.write":    true,
	RolesRead:               true,
	"core.events.publish":   true,
	"core.events.subscribe": true,
	"core.ai.use":           true,
	MailSend:                true,
	NotificationsSend:       true,
	CalendarWrite:           true,
	TilesWrite:              true,
	InboxDeliver:            true,
	CountersWrite:           true,
	HelpersRead:             true,
	DepartmentsRead:         true,
	MembershipsRead:         true,
	RegisterRead:            true,
	RegisterAddress:         true,
	LedgerRead:              true,
}

// MembersRead lets a module read the member directory over the back
// channel (GET /api/v1/module/members, sdk/kern-erreichen.md).
const MembersRead = "core.members.read"

// RolesRead lets a module read the role directory over the back channel
// (GET /api/v1/module/roles, sdk/kern-erreichen.md).
const RolesRead = "core.roles.read"

// DepartmentsRead lets a module read the departments and fee types over
// the back channel (GET /api/v1/module/departments, sdk/kern-erreichen.md).
const DepartmentsRead = "core.departments.read"

// MembershipsRead and RegisterRead let a module read the department
// memberships and the member register over the back channel
// (GET /api/v1/module/memberships and /register, sdk/kern-erreichen.md).
// A module that ever had one of them, or an import list with a member
// field (HasMemberImport), gets the erasure and the data export of members
// under their pseudonym (erasure_member_modules).
const (
	MembershipsRead = "core.memberships.read"
	RegisterRead    = "core.register.read"
)

// RegisterAddress lets a module read the postal address of single members
// by pseudonym over the back channel (POST /api/v1/module/addresses,
// sdk/kern-erreichen.md), once the administration agreed to it on install
// or update. It needs RegisterRead, so the module knows the pseudonyms
// and gets erasure and access report of members.
const RegisterAddress = "core.register.address"

// MailSend lets a module send mail to a member by pseudonym through the
// mailbox of the club (POST /api/v1/module/mail, sdk/mail.md).
const MailSend = "core.mail.send"

// CalendarWrite lets a module report events to the calendar of the core
// (PUT /api/v1/module/calendar/events/{key}, docs/kalender.md).
const CalendarWrite = "core.calendar.write"

// maxCalendarNameLen is the length limit of the calendar name per
// language, in characters.
const maxCalendarNameLen = 60

// NotificationsSend lets a module send notifications to accounts
// (POST /api/v1/module/notifications, docs/benachrichtigungen.md).
const NotificationsSend = "core.notifications.send"

// TilesWrite lets a module send what its desk tile shows for an account
// (POST /api/v1/module/tiles, sdk/tiles.md).
const TilesWrite = "core.tiles.write"

// InboxDeliver lets a module put PDFs into the inbox of members, with
// proof of delivery (POST /api/v1/module/inbox/documents, docs/postfach.md).
const InboxDeliver = "core.inbox.deliver"

// CountersWrite lets a module report the unread counters of the top bar
// for its accounts (POST /api/v1/module/counters, sdk/counters.md).
const CountersWrite = "core.counters.write"

// TileTypes are the kinds of tile data the core draws (provides.tiles).
var TileTypes = []string{"count", "list", "event"}

// CounterKeys are the counters of the top bar a module may provide
// (provides.counters). Only one registered module may provide a key.
var CounterKeys = []string{"chat"}

// MaxNotificationKinds is how many kinds provides.notifications may list.
const MaxNotificationKinds = 50

// MaxMailKinds is how many kinds provides.mail may list.
const MaxMailKinds = 20

// maxKindNameLen is the length limit of a kind name per language, in characters.
const maxKindNameLen = 64

// ReservedIDs are module IDs no manifest may use: the core owns the
// namespace of its rights and permissions ("core.*"), and "core" is the
// host name of CoreURL in the network of every module.
var ReservedIDs = map[string]bool{"core": true}

// CoreURL is where a module with ingress reaches the core: the relay of
// the module listens under the network alias "core" and passes the
// connection on to the socket of the core for that module (the back
// channel, sdk/kern-erreichen.md). Modules get it as VOS_CORE_URL.
const CoreURL = "http://core:8080"

// ValidID reports whether id is a module ID a manifest may use: it matches
// the ID pattern and is not reserved. Callers that build paths or Docker
// names from an ID given on the command line check it with this first.
func ValidID(id string) bool { return idPattern.MatchString(id) && !ReservedIDs[id] }

// ValidVersion reports whether v is a calendar version YYYY.M.N as a
// manifest writes it.
func ValidVersion(v string) bool { return versionPattern.MatchString(v) }

// Head reads only id and version from a manifest, ignoring everything
// else; for a manifest Parse refuses with ErrContractTooNew, so it can be
// named without being understood.
func Head(data []byte) (id, version string, ok bool) {
	var h struct {
		ID      string `json:"id"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &h); err != nil || !ValidID(h.ID) || !ValidVersion(h.Version) {
		return "", "", false
	}
	return h.ID, h.Version, true
}

// ValidImage reports whether img can be the image of a manifest: a
// repository name without tag or digest.
func ValidImage(img string) bool { return len(img) <= maxImageLen && imagePattern.MatchString(img) }

// ValidIngressPath reports whether p can be ingress.path: a path on the
// module host that starts with one "/". "//x" and "/\x" would make the
// redirect of GET / point to another host; control characters have no
// place in a Location header.
func ValidIngressPath(p string) bool {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.HasPrefix(p, `/\`) {
		return false
	}
	for i := 0; i < len(p); i++ {
		if p[i] < 0x20 || p[i] == 0x7f {
			return false
		}
	}
	return true
}

// MaxContract is the highest module contract this core understands
// (docs/architektur.md, section 4).
const MaxContract = 3

// ErrContractTooNew marks a manifest whose contract is above MaxContract:
// it needs a newer VereinOS, it is not invalid. Find it with errors.Is.
var ErrContractTooNew = errors.New("manifest: needs a newer VereinOS")

// ContractError is the error of a manifest whose contract is above
// MaxContract; Contract is the number as the manifest writes it.
type ContractError struct{ Contract string }

func (e *ContractError) Error() string {
	return fmt.Sprintf("needs a newer VereinOS (contract %s, this core knows %d)", e.Contract, MaxContract)
}

func (e *ContractError) Is(target error) bool { return target == ErrContractTooNew }

type Manifest struct {
	// Contract is the lowest module contract a core must understand to
	// run the module; 0 means absent, which counts as 1 (ContractNumber).
	Contract    int               `json:"contract,omitempty"`
	ID          string            `json:"id"`
	Version     string            `json:"version"`
	Name        map[string]string `json:"name"`
	Image       string            `json:"image"`
	Ingress     *Ingress          `json:"ingress,omitempty"`
	Permissions []string          `json:"permissions"`
	Provides    Provides          `json:"provides"`
	Database    string            `json:"database"`
	Resources   Resources         `json:"resources"`
	Egress      bool              `json:"egress"`
	// BrowserOrigins are the foreign origins the surface of the module
	// loads images from or sends requests to in the browser; the ingress
	// allows them in its ceiling CSP (browserorigins.go, docs/ingress.md).
	// Not under ingress, which no update may change.
	BrowserOrigins []string `json:"browser_origins,omitempty"`
	// DataKey asks for a data key derived from core.key and the restore
	// mark (sdk/datenschluessel.md).
	DataKey bool `json:"data_key,omitempty"`
	// Capabilities are what the module may do beyond the ceiling of the
	// ingress once the administration agrees (capabilities.go); only with
	// contract 2 or higher.
	Capabilities []string `json:"capabilities,omitempty"`
}

type Ingress struct {
	Port int    `json:"port"`
	Path string `json:"path"`
}

type Provides struct {
	Rights []string `json:"rights"`
	// RightNames are the names of the rights in de and en for the role
	// editor: right → language → name. A right without a name shows its
	// ID (docs/rollen.md).
	RightNames map[string]map[string]string `json:"right_names,omitempty"`
	// RightRequires are the direct prerequisites of rights: right → rights
	// a role must hold as well, all of provides.rights (docs/rollen.md,
	// "Voraussetzungen").
	RightRequires map[string][]string `json:"right_requires,omitempty"`
	// Notifications are the kinds of notifications the module sends; the
	// core refuses any other kind (docs/benachrichtigungen.md).
	Notifications []NotificationKind `json:"notifications,omitempty"`
	// Mail are the kinds of mail the module sends to members (needs
	// core.mail.send); a message naming a kind must name one of them
	// (sdk/mail.md). The access report and the record of processing
	// activities show their names.
	Mail []MailKind `json:"mail,omitempty"`
	// Calendar names the events of the module in the calendar of the core:
	// the label of its filter (docs/kalender.md).
	Calendar *CalendarSource `json:"calendar,omitempty"`
	// Tiles declares the kinds of tile data the module sends; the core
	// refuses any other (sdk/tiles.md).
	Tiles *TilesProvides `json:"tiles,omitempty"`
	// Counters are the counters of the top bar the module reports, one of
	// CounterKeys each; the core refuses any other (sdk/counters.md).
	Counters []string `json:"counters,omitempty"`
	// Exports are the kinds of data the export wizard of the core offers
	// from the module (GET /vos/club-export/{kind}, docs/export.md).
	Exports []ExportKind `json:"exports,omitempty"`
	// Imports are the lists the import service of the core may fill in the
	// module (imports.go); only with contract 3 or higher.
	Imports []ImportKind `json:"imports,omitempty"`
	// Tools are the reading tools for AI applications the MCP gateway of
	// the core offers from the module (GET /vos/mcp-tool/{name},
	// docs/mcp.md).
	Tools []Tool `json:"tools,omitempty"`
	// Setup is the setup wizard of the module (setup.go).
	Setup *Setup `json:"setup,omitempty"`
	// Group are pages of the module under a menu group of the core
	// (group.go).
	Group *GroupProvides `json:"group,omitempty"`
	// SelfService is the one page of the module for every member with an
	// account, shown under "For me" (selfservice.go).
	SelfService *SelfService `json:"self_service,omitempty"`
	// Ledger are the kinds of booking suggestions the module offers the
	// cash book over the core (ledger.go).
	Ledger *Ledger `json:"ledger,omitempty"`
	// RoleHints are roles the module suggests; the administration takes
	// them over when it adds the module, never with assignments
	// (sdk/pflicht-endpunkte.md, "Vorgeschlagene Rollen").
	RoleHints []RoleHint `json:"role_hints,omitempty"`
	// GuestRights are rights of provides.rights a host may pass on to a
	// guest, only on things the host shares (guestrights.go).
	GuestRights []string `json:"guest_rights,omitempty"`
}

// RoleHint is one role of provides.role_hints: its ID, its name in de and
// en and rights of provides.rights.
type RoleHint struct {
	Role   string            `json:"role"`
	Name   map[string]string `json:"name"`
	Rights []string          `json:"rights"`
}

// MaxRightRequires is the most prerequisites one right may name in
// provides.right_requires.
const MaxRightRequires = 8

// Limits of provides.role_hints.
const (
	MaxRoleHints      = 10
	MaxRoleHintRights = 32
	maxRoleNameLen    = 64
)

// roleIDPattern is the pattern of a role ID, as package roles has it.
var roleIDPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,31}$`)

// ReservedRoleIDs are the role IDs no suggested role may use: the
// built-in role "admin" and "rights", which package roles reserves.
var ReservedRoleIDs = map[string]bool{"admin": true, "rights": true}

// RoleHint returns the role of provides.role_hints with the ID role.
func (m *Manifest) RoleHint(role string) (RoleHint, bool) {
	i := slices.IndexFunc(m.Provides.RoleHints, func(h RoleHint) bool { return h.Role == role })
	if i < 0 {
		return RoleHint{}, false
	}
	return m.Provides.RoleHints[i], true
}

// ExportKind is one kind of data in provides.exports: its columns in their
// usual order, the right a download needs and the columns chosen at first.
type ExportKind struct {
	Kind        string            `json:"kind"`
	Name        map[string]string `json:"name"`
	Right       string            `json:"right"`
	Columns     []ExportColumn    `json:"columns"`
	Preselected []string          `json:"preselected"`
}

// ExportColumn is a column of an export kind. Personal marks a column
// with personal data; the wizard points it out.
type ExportColumn struct {
	Key      string            `json:"key"`
	Name     map[string]string `json:"name"`
	Personal bool              `json:"personal"`
}

// Limits of provides.exports.
const (
	MaxExportKinds   = 10
	MaxExportColumns = 40
	// maxExportNameLen is the length limit of the name of a kind or column
	// per language, in characters.
	maxExportNameLen = 60
)

// ExportKeyPattern is the pattern of an export kind and of a column key.
var ExportKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

// ExportKind returns the kind of provides.exports named kind.
func (m *Manifest) ExportKind(kind string) (ExportKind, bool) {
	i := slices.IndexFunc(m.Provides.Exports, func(k ExportKind) bool { return k.Kind == kind })
	if i < 0 {
		return ExportKind{}, false
	}
	return m.Provides.Exports[i], true
}

// ColumnKeys are the keys of the columns of k in their order.
func (k ExportKind) ColumnKeys() []string {
	out := make([]string, len(k.Columns))
	for i, c := range k.Columns {
		out[i] = c.Key
	}
	return out
}

// CalendarSource is how the calendar of the core names a module.
type CalendarSource struct {
	Name map[string]string `json:"name"`
}

// TilesProvides is provides.tiles.
type TilesProvides struct {
	Types []string `json:"types"`
}

// HasTileType reports whether provides.tiles lists typ.
func (m *Manifest) HasTileType(typ string) bool {
	return m.Provides.Tiles != nil && slices.Contains(m.Provides.Tiles.Types, typ)
}

// HasCounter reports whether provides.counters lists key.
func (m *Manifest) HasCounter(key string) bool { return slices.Contains(m.Provides.Counters, key) }

// NotificationKind is one kind of notification a module sends, with its
// name for the settings page of the accounts.
type NotificationKind struct {
	Kind string            `json:"kind"`
	Name map[string]string `json:"name"`
}

// HasNotificationKind reports whether provides.notifications lists kind.
func (m *Manifest) HasNotificationKind(kind string) bool {
	return slices.ContainsFunc(m.Provides.Notifications, func(k NotificationKind) bool { return k.Kind == kind })
}

// MailKind is one kind of mail a module sends, with its name for the
// access report and the record of processing activities.
type MailKind struct {
	Kind string            `json:"kind"`
	Name map[string]string `json:"name"`
}

// HasMailKind reports whether provides.mail lists kind.
func (m *Manifest) HasMailKind(kind string) bool {
	return slices.ContainsFunc(m.Provides.Mail, func(k MailKind) bool { return k.Kind == kind })
}

// MailKindName returns the name of kind in lang, else in en, else kind
// itself (a kind the manifest no longer lists).
func (m *Manifest) MailKindName(kind, lang string) string {
	if m != nil {
		for _, k := range m.Provides.Mail {
			if k.Kind != kind {
				continue
			}
			for _, l := range []string{lang, "en"} {
				if n := k.Name[l]; n != "" {
					return n
				}
			}
		}
	}
	return kind
}

type Resources struct {
	MemoryMB int     `json:"memory_mb"`
	CPU      float64 `json:"cpu"`
}

var (
	idPattern      = regexp.MustCompile(`^[a-z][a-z0-9-]{1,31}$`)
	versionPattern = regexp.MustCompile(`^\d{4}\.\d{1,2}\.\d+$`)
	rightPattern   = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z][a-z0-9-]*)+$`)
	// KindPattern is the pattern of a notification kind.
	KindPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,63}$`)
	// imagePattern is a repository name of the Docker reference grammar
	// (distribution/reference): an optional registry host with port, then
	// lowercase path components. Tag and digest are not allowed, the
	// version is the tag. Nothing can start with "-", so the name is never
	// read as an option of the docker CLI.
	imagePattern = regexp.MustCompile(`^(` + domainComponent + `(\.` + domainComponent + `)*(:[0-9]+)?/)?` +
		pathComponent + `(/` + pathComponent + `)*$`)
)

const (
	domainComponent = `([a-zA-Z0-9]|[a-zA-Z0-9][a-zA-Z0-9-]*[a-zA-Z0-9])`
	pathComponent   = `[a-z0-9]+(([._]|__|-+)[a-z0-9]+)*`
	maxImageLen     = 255
)

// Load reads a manifest file, rejecting unknown fields, and validates it.
func Load(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

// Parse decodes and validates a manifest that is to be installed or
// checked: every rule applies.
func Parse(data []byte) (*Manifest, error) {
	m, err := decode(data)
	if err != nil {
		return nil, err
	}
	if err := m.Validate(); err != nil {
		return nil, err
	}
	return m, nil
}

// ParseInstalled decodes and validates a manifest the core or the
// supervisor stored when the module was installed. A module name or right
// name that breaks only the label rules of the role editor (validLabel) does
// not make it invalid, so an installed module keeps working: such a name
// is left out (the module name falls back to the module ID, a right to
// its ID) and ignored lists the fields concerned, without their content,
// for a warning. Suggested roles that break any of their rules are left
// out as a whole and reported as "provides.role_hints": they only matter
// when the module is added. So are prerequisites that break any of their
// rules, reported as "provides.right_requires": the core then checks no
// prerequisite of the module. Guest rights that break a rule are left out
// as a whole and reported as "provides.guest_rights", so the module
// counts as one without guest access (fail closed); so is an invalid
// provides.setup, reported as "provides.setup", an invalid
// provides.group, reported as "provides.group", and an invalid
// provides.self_service, reported as "provides.self_service". Every other rule
// applies as in Parse.
func ParseInstalled(data []byte) (m *Manifest, ignored []string, err error) {
	m, err = decode(data)
	if err != nil {
		return nil, nil, err
	}
	ignored = append(m.dropInvalidLabels(), m.dropInvalidGuestRights()...)
	ignored = append(ignored, m.dropInvalidSetup()...)
	ignored = append(ignored, m.dropInvalidGroup()...)
	ignored = append(ignored, m.dropInvalidSelfService()...)
	if err := m.Validate(); err != nil {
		return nil, nil, err
	}
	return m, ignored, nil
}

// contractPattern is a contract a core may hold in an int; a longer run
// of digits is too new for any core.
var (
	contractPattern     = regexp.MustCompile(`^[1-9][0-9]{0,8}$`)
	longContractPattern = regexp.MustCompile(`^[1-9][0-9]*$`)
)

// ContractNumber is the contract of m: 1 when the manifest names none.
func (m *Manifest) ContractNumber() int { return max(m.Contract, 1) }

// checkContract reads only contract from data, ignoring every other
// field, so a manifest of a newer contract is told apart from an invalid
// one before the strict decode refuses its new fields.
func checkContract(data []byte) error {
	var head struct {
		Contract json.RawMessage `json:"contract"`
	}
	if err := json.Unmarshal(data, &head); err != nil || head.Contract == nil {
		// Without contract it is 1; a broken document fails the strict decode.
		return nil
	}
	n := string(head.Contract)
	switch {
	case contractPattern.MatchString(n):
		var c int
		if _, err := fmt.Sscan(n, &c); err != nil || c > MaxContract {
			return &ContractError{Contract: n}
		}
		return nil
	case longContractPattern.MatchString(n):
		return &ContractError{Contract: n}
	}
	return fmt.Errorf("manifest: contract: a whole number of at least 1 expected")
}

func decode(data []byte) (*Manifest, error) {
	if err := checkContract(data); err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var m Manifest
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	return &m, nil
}

// dropInvalidLabels removes the names ParseInstalled tolerates and
// returns the fields it changed. An English name that is missing or
// empty was refused before validLabel and stays for Validate to refuse.
func (m *Manifest) dropInvalidLabels() []string {
	var ignored []string
	if en := m.Name["en"]; en != "" && !validLabel(en, maxModuleNameLen) {
		m.Name = map[string]string{"en": m.ID}
		ignored = append(ignored, "name")
	} else if en != "" {
		n := len(m.Name)
		maps.DeleteFunc(m.Name, func(_, name string) bool { return !validLabel(name, maxModuleNameLen) })
		if len(m.Name) < n {
			ignored = append(ignored, "name")
		}
	}
	n := len(m.Provides.RightNames)
	maps.DeleteFunc(m.Provides.RightNames, func(r string, names map[string]string) bool {
		bad := false
		m.checkRightName(r, names, func(string, ...any) { bad = true })
		return bad
	})
	if len(m.Provides.RightNames) < n {
		ignored = append(ignored, "provides.right_names")
	}
	if len(m.Provides.RightNames) == 0 {
		m.Provides.RightNames = nil
	}
	if m.dropInvalidNotificationNames() {
		ignored = append(ignored, "provides.notifications")
	}
	if m.Provides.RightRequires != nil {
		bad := false
		m.validateRightRequires(func(string, ...any) { bad = true })
		if bad {
			m.Provides.RightRequires = nil
			ignored = append(ignored, "provides.right_requires")
		}
	}
	if m.Provides.RoleHints != nil {
		bad := false
		m.validateRoleHints(func(string, ...any) { bad = true })
		if bad {
			m.Provides.RoleHints = nil
			ignored = append(ignored, "provides.role_hints")
		}
	}
	return ignored
}

// Validate returns all problems at once so module authors can fix them in one pass.
func (m *Manifest) Validate() error {
	var errs []error
	fail := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	if !idPattern.MatchString(m.ID) {
		fail("id %q: 2–32 characters, lowercase letters, digits and dashes, starting with a letter", m.ID)
	} else if ReservedIDs[m.ID] {
		fail("id %q: reserved for the core, choose another ID", m.ID)
	}
	if !versionPattern.MatchString(m.Version) {
		fail("version %q: calendar version YYYY.M.N expected", m.Version)
	}
	if _, ok := m.Name["en"]; !ok {
		fail("name: an English name (\"en\") is required")
	}
	for _, lang := range slices.Sorted(maps.Keys(m.Name)) {
		if !validLabel(m.Name[lang], maxModuleNameLen) {
			fail("name: the name in %q must have 1–%d characters, not only spaces, and no control or format characters", lang, maxModuleNameLen)
		}
	}
	switch {
	case m.Image == "":
		fail("image: required")
	case !ValidImage(m.Image):
		fail("image %q: repository name like ghcr.io/vereinos/vereinos-imkerei expected (lowercase, no tag or digest; the version is the tag)", m.Image)
	}
	if m.Ingress != nil {
		if m.Ingress.Port < 1 || m.Ingress.Port > 65535 {
			fail("ingress.port %d: must be 1–65535", m.Ingress.Port)
		}
		if !ValidIngressPath(m.Ingress.Path) {
			fail("ingress.path %q: must start with a single / (not // or /\\) and contain no control characters", m.Ingress.Path)
		}
	}
	granted := make(map[string]bool, len(m.Permissions))
	for _, p := range m.Permissions {
		if granted[p] {
			fail("permissions: %q is listed twice", p)
		}
		granted[p] = true
		if !CorePermissions[p] {
			fail("permissions: unknown core permission %q", p)
		}
	}
	if granted[RegisterAddress] && !granted[RegisterRead] {
		fail("permissions: %s needs %s", RegisterAddress, RegisterRead)
	}
	seen := make(map[string]bool, len(m.Provides.Rights))
	for _, r := range m.Provides.Rights {
		if seen[r] {
			fail("provides.rights: %q is listed twice", r)
		}
		seen[r] = true
		if !rightPattern.MatchString(r) || !strings.HasPrefix(r, m.ID+".") {
			fail("provides.rights: %q must be lowercase and start with %q", r, m.ID+".")
		}
	}
	m.validateRightNames(fail)
	m.validateRightRequires(fail)
	m.validateNotifications(fail)
	m.validateMail(fail)
	m.validateCalendar(fail)
	m.validateTiles(fail)
	m.validateCounters(fail)
	m.validateExports(fail)
	m.validateImports(fail)
	m.validateTools(fail)
	m.validateSetup(fail)
	m.validateGroup(fail)
	m.validateSelfService(fail)
	m.validateLedger(fail)
	m.validateRoleHints(fail)
	m.validateGuestRights(fail)
	m.validateBrowserOrigins(fail)
	m.validateCapabilities(fail)
	switch m.Database {
	case "", "postgres", "sqlite":
	default:
		fail("database %q: one of \"postgres\", \"sqlite\" or empty", m.Database)
	}
	if m.Resources.MemoryMB < 16 || m.Resources.MemoryMB > 4096 {
		fail("resources.memory_mb %d: must be 16–4096", m.Resources.MemoryMB)
	}
	if m.Resources.CPU <= 0 || m.Resources.CPU > 4 {
		fail("resources.cpu %g: must be greater than 0 and at most 4", m.Resources.CPU)
	}
	return errors.Join(errs...)
}

// maxRightNameLen and maxModuleNameLen are the length limits of a right
// name and a module name per language, in characters.
const (
	maxRightNameLen  = 64
	maxModuleNameLen = 64
)

// validateRightNames checks provides.right_names: every key is in
// provides.rights and has a name in de and en (and no other language) of
// 1–maxRightNameLen characters (see validLabel).
func (m *Manifest) validateRightNames(fail func(format string, args ...any)) {
	for _, r := range slices.Sorted(maps.Keys(m.Provides.RightNames)) {
		m.checkRightName(r, m.Provides.RightNames[r], fail)
	}
}

// checkRightName checks the names of the right r for validateRightNames.
func (m *Manifest) checkRightName(r string, names map[string]string, fail func(format string, args ...any)) {
	at := fmt.Sprintf("provides.right_names: %q", r)
	if !slices.Contains(m.Provides.Rights, r) {
		fail("%s is not in provides.rights", at)
	}
	for _, lang := range []string{"de", "en"} {
		if _, ok := names[lang]; !ok {
			fail("%s: a name in %q is required", at, lang)
		}
	}
	for _, lang := range slices.Sorted(maps.Keys(names)) {
		switch n := names[lang]; {
		case lang != "de" && lang != "en":
			fail("%s: name in %q: only de and en", at, lang)
		case !validLabel(n, maxRightNameLen):
			fail("%s: the name in %q must have 1–%d characters, not only spaces, and no control or format characters", at, lang, maxRightNameLen)
		}
	}
}

// validateRightRequires checks provides.right_requires: every right and
// every prerequisite is in provides.rights, a right names neither itself
// nor a prerequisite twice and at most MaxRightRequires of them, and the
// prerequisites have no cycle. So a module links only its own rights and
// checking a role stays linear.
func (m *Manifest) validateRightRequires(fail func(format string, args ...any)) {
	reqs := m.Provides.RightRequires
	for _, r := range slices.Sorted(maps.Keys(reqs)) {
		at := fmt.Sprintf("provides.right_requires: %q", r)
		if !slices.Contains(m.Provides.Rights, r) {
			fail("%s is not in provides.rights", at)
		}
		if len(reqs[r]) == 0 || len(reqs[r]) > MaxRightRequires {
			fail("%s: 1–%d prerequisites, got %d", at, MaxRightRequires, len(reqs[r]))
		}
		seen := make(map[string]bool, len(reqs[r]))
		for _, q := range reqs[r] {
			switch {
			case q == r:
				fail("%s requires itself", at)
			case !slices.Contains(m.Provides.Rights, q):
				fail("%s: prerequisite %q is not in provides.rights; a module links only its own rights", at, q)
			case seen[q]:
				fail("%s: prerequisite %q is listed twice", at, q)
			}
			seen[q] = true
		}
	}
	// A depth-first walk; a right met again on its own path closes a cycle.
	const (
		open = 1
		done = 2
	)
	state := make(map[string]int, len(reqs))
	var walk func(r string) bool
	walk = func(r string) bool {
		switch state[r] {
		case open:
			return false
		case done:
			return true
		}
		state[r] = open
		for _, q := range reqs[r] {
			if q != r && !walk(q) {
				return false
			}
		}
		state[r] = done
		return true
	}
	for _, r := range slices.Sorted(maps.Keys(reqs)) {
		if !walk(r) {
			fail("provides.right_requires: the prerequisites of %q form a cycle", r)
			return
		}
	}
}

// validateRoleHints checks provides.role_hints: a present list has
// 1–MaxRoleHints roles, each once, with a role ID that is neither built in
// nor reserved, a name in de and en like a right name (validLabel, also
// without line or paragraph separators, which the role service refuses)
// and 1–MaxRoleHintRights rights of provides.rights, each once, with
// every prerequisite of provides.right_requires. So a suggestion never
// holds a right of the core or of another module and never lacks a
// prerequisite.
func (m *Manifest) validateRoleHints(fail func(format string, args ...any)) {
	hints := m.Provides.RoleHints
	if hints == nil {
		return
	}
	if len(hints) == 0 || len(hints) > MaxRoleHints {
		fail("provides.role_hints: 1–%d roles, got %d", MaxRoleHints, len(hints))
	}
	seen := make(map[string]bool, len(hints))
	for _, h := range hints {
		switch {
		case !roleIDPattern.MatchString(h.Role):
			fail("provides.role_hints: role %q: 2–32 characters, lowercase letters, digits and dashes, starting with a letter", h.Role)
		case ReservedRoleIDs[h.Role]:
			fail("provides.role_hints: role %q is built in or reserved, choose another ID", h.Role)
		case seen[h.Role]:
			fail("provides.role_hints: role %q is listed twice", h.Role)
		}
		seen[h.Role] = true
		at := fmt.Sprintf("provides.role_hints: role %q", h.Role)
		for _, lang := range []string{"de", "en"} {
			if _, ok := h.Name[lang]; !ok {
				fail("%s: a name in %q is required", at, lang)
			}
		}
		for _, lang := range slices.Sorted(maps.Keys(h.Name)) {
			switch n := h.Name[lang]; {
			case lang != "de" && lang != "en":
				fail("%s: name in %q: only de and en", at, lang)
			case !validLabel(n, maxRoleNameLen) || strings.ContainsFunc(n, isSeparator):
				fail("%s: the name in %q must have 1–%d characters, not only spaces, and no control or format characters", at, lang, maxRoleNameLen)
			}
		}
		if len(h.Rights) == 0 || len(h.Rights) > MaxRoleHintRights {
			fail("%s: 1–%d rights, got %d", at, MaxRoleHintRights, len(h.Rights))
		}
		rights := make(map[string]bool, len(h.Rights))
		for _, r := range h.Rights {
			switch {
			case !slices.Contains(m.Provides.Rights, r):
				fail("%s: right %q is not in provides.rights; a suggested role holds only rights of the module", at, r)
			case rights[r]:
				fail("%s: right %q is listed twice", at, r)
			}
			rights[r] = true
		}
		for _, r := range h.Rights {
			for _, q := range m.Provides.RightRequires[r] {
				if !rights[q] {
					fail("%s: right %q requires %q, which the role lacks", at, r, q)
				}
			}
		}
	}
}

// ValidRoleHints reports whether hints, with the names of their rights,
// would pass the checks of a manifest of module id whose provides.rights
// are those of hints: so every right is one of the module. The core
// checks the suggested roles in the catalog of the supervisor with it.
func ValidRoleHints(id string, hints []RoleHint, rightNames map[string]map[string]string) bool {
	m := Manifest{ID: id, Provides: Provides{RoleHints: hints, RightNames: rightNames}}
	for _, h := range hints {
		for _, r := range h.Rights {
			if rightPattern.MatchString(r) && strings.HasPrefix(r, id+".") && !slices.Contains(m.Provides.Rights, r) {
				m.Provides.Rights = append(m.Provides.Rights, r)
			}
		}
	}
	ok := true
	fail := func(string, ...any) { ok = false }
	m.validateRoleHints(fail)
	m.validateRightNames(fail)
	return ok
}

// dropInvalidNotificationNames applies the rules of the names of
// provides.notifications from 2026.11 to an installed manifest without
// refusing it: a name in another language than de and en is left out, a
// name in de or en that breaks validLabel becomes the kind. A missing or
// empty name was refused before and stays for Validate to refuse.
func (m *Manifest) dropInvalidNotificationNames() bool {
	changed := false
	for _, k := range m.Provides.Notifications {
		for lang, n := range k.Name {
			switch {
			case lang != "de" && lang != "en":
				delete(k.Name, lang)
				changed = true
			case n != "" && !validLabel(n, maxKindNameLen):
				k.Name[lang] = k.Kind
				changed = true
			}
		}
	}
	return changed
}

// isSeparator reports line and paragraph separators.
func isSeparator(r rune) bool { return unicode.In(r, unicode.Zl, unicode.Zp) }

// validLabel reports whether n is a name the core shows next to its own
// texts (role editor): 1–maxLen characters, not only spaces, no control
// or format characters.
func validLabel(n string, maxLen int) bool {
	return strings.TrimSpace(n) != "" && validName(n, maxLen) && !strings.ContainsFunc(n, isFormat)
}

// isFormat reports Unicode format characters (Cf) such as bidi overrides
// and zero-width spaces, which would let a name look like another.
func isFormat(r rune) bool { return unicode.Is(unicode.Cf, r) }

func (m *Manifest) validateNotifications(fail func(format string, args ...any)) {
	kinds := m.Provides.Notifications
	if len(kinds) == 0 {
		return
	}
	if !slices.Contains(m.Permissions, NotificationsSend) {
		fail("provides.notifications: needs the permission %q", NotificationsSend)
	}
	if len(kinds) > MaxNotificationKinds {
		fail("provides.notifications: at most %d kinds, got %d", MaxNotificationKinds, len(kinds))
	}
	seen := make(map[string]bool, len(kinds))
	for _, k := range kinds {
		switch {
		case !KindPattern.MatchString(k.Kind):
			fail("provides.notifications: kind %q: 1–64 characters, lowercase letters, digits, dots and dashes, starting with a letter or digit", k.Kind)
		case seen[k.Kind]:
			fail("provides.notifications: kind %q is listed twice", k.Kind)
		}
		seen[k.Kind] = true
		for _, lang := range []string{"de", "en"} {
			if !validLabel(k.Name[lang], maxKindNameLen) {
				fail("provides.notifications: kind %q: the name in %q must have 1–%d characters, not only spaces, and no control or format characters", k.Kind, lang, maxKindNameLen)
			}
		}
		for _, lang := range slices.Sorted(maps.Keys(k.Name)) {
			if lang != "de" && lang != "en" {
				fail("provides.notifications: kind %q: names in de and en only, not %q", k.Kind, lang)
			}
		}
	}
}

// validateMail checks provides.mail: at least one and at most
// MaxMailKinds kinds, each once, with a name in de and en (and no other
// language) of 1–maxKindNameLen characters (see validLabel), and the
// permission core.mail.send. The permission alone stays valid: modules
// of 2026.11.13 send without kinds.
func (m *Manifest) validateMail(fail func(format string, args ...any)) {
	kinds := m.Provides.Mail
	if kinds == nil {
		return
	}
	if !slices.Contains(m.Permissions, MailSend) {
		fail("provides.mail: needs the permission %q", MailSend)
	}
	switch {
	case len(kinds) == 0:
		fail("provides.mail: at least one kind, or leave it out")
	case len(kinds) > MaxMailKinds:
		fail("provides.mail: at most %d kinds, got %d", MaxMailKinds, len(kinds))
	}
	seen := make(map[string]bool, len(kinds))
	for _, k := range kinds {
		switch {
		case !KindPattern.MatchString(k.Kind):
			fail("provides.mail: kind %q: 1–64 characters, lowercase letters, digits, dots and dashes, starting with a letter or digit", k.Kind)
		case seen[k.Kind]:
			fail("provides.mail: kind %q is listed twice", k.Kind)
		}
		seen[k.Kind] = true
		for _, lang := range []string{"de", "en"} {
			if !validLabel(k.Name[lang], maxKindNameLen) {
				fail("provides.mail: kind %q: the name in %q must have 1–%d characters, not only spaces, and no control or format characters", k.Kind, lang, maxKindNameLen)
			}
		}
		for _, lang := range slices.Sorted(maps.Keys(k.Name)) {
			if lang != "de" && lang != "en" {
				fail("provides.mail: kind %q: names in de and en only, not %q", k.Kind, lang)
			}
		}
	}
}

func (m *Manifest) validateTiles(fail func(format string, args ...any)) {
	t := m.Provides.Tiles
	if t == nil {
		return
	}
	if !slices.Contains(m.Permissions, TilesWrite) {
		fail("provides.tiles: needs the permission %q", TilesWrite)
	}
	if len(t.Types) == 0 {
		fail("provides.tiles.types: at least one of %s", strings.Join(TileTypes, ", "))
	}
	seen := make(map[string]bool, len(t.Types))
	for _, typ := range t.Types {
		switch {
		case !slices.Contains(TileTypes, typ):
			fail("provides.tiles.types: unknown type %q, one of %s", typ, strings.Join(TileTypes, ", "))
		case seen[typ]:
			fail("provides.tiles.types: %q is listed twice", typ)
		}
		seen[typ] = true
	}
}

// validateCounters checks provides.counters: a present list is not empty,
// names only CounterKeys, each once, and comes with CountersWrite.
func (m *Manifest) validateCounters(fail func(format string, args ...any)) {
	keys := m.Provides.Counters
	if keys == nil {
		return
	}
	if !slices.Contains(m.Permissions, CountersWrite) {
		fail("provides.counters: needs the permission %q", CountersWrite)
	}
	if len(keys) == 0 {
		fail("provides.counters: at least one of %s", strings.Join(CounterKeys, ", "))
	}
	seen := make(map[string]bool, len(keys))
	for _, k := range keys {
		switch {
		case !slices.Contains(CounterKeys, k):
			fail("provides.counters: unknown counter %q, one of %s", k, strings.Join(CounterKeys, ", "))
		case seen[k]:
			fail("provides.counters: %q is listed twice", k)
		}
		seen[k] = true
	}
}

// validateExports checks provides.exports: 1–MaxExportKinds kinds, each
// once, with a right of provides.rights, names in de and en and
// 1–MaxExportColumns columns with unique keys, of which preselected names
// at least one.
func (m *Manifest) validateExports(fail func(format string, args ...any)) {
	kinds := m.Provides.Exports
	if kinds == nil {
		return
	}
	if len(kinds) == 0 || len(kinds) > MaxExportKinds {
		fail("provides.exports: 1–%d kinds, got %d", MaxExportKinds, len(kinds))
	}
	seen := make(map[string]bool, len(kinds))
	for _, k := range kinds {
		switch {
		case !ExportKeyPattern.MatchString(k.Kind):
			fail("provides.exports: kind %q: 1–32 characters, lowercase letters, digits and underscores, starting with a letter", k.Kind)
		case seen[k.Kind]:
			fail("provides.exports: kind %q is listed twice", k.Kind)
		}
		seen[k.Kind] = true
		at := fmt.Sprintf("provides.exports: kind %q", k.Kind)
		validateExportName(fail, at, k.Name)
		if !slices.Contains(m.Provides.Rights, k.Right) {
			fail("%s: right %q is not in provides.rights", at, k.Right)
		}
		if len(k.Columns) == 0 || len(k.Columns) > MaxExportColumns {
			fail("%s: 1–%d columns, got %d", at, MaxExportColumns, len(k.Columns))
		}
		keys := make(map[string]bool, len(k.Columns))
		for _, c := range k.Columns {
			switch {
			case !ExportKeyPattern.MatchString(c.Key):
				fail("%s: column %q: 1–32 characters, lowercase letters, digits and underscores, starting with a letter", at, c.Key)
			case keys[c.Key]:
				fail("%s: column %q is listed twice", at, c.Key)
			}
			keys[c.Key] = true
			validateExportName(fail, fmt.Sprintf("%s: column %q", at, c.Key), c.Name)
		}
		if len(k.Preselected) == 0 {
			fail("%s: preselected needs at least one column", at)
		}
		chosen := make(map[string]bool, len(k.Preselected))
		for _, p := range k.Preselected {
			switch {
			case !keys[p]:
				fail("%s: preselected column %q is not in columns", at, p)
			case chosen[p]:
				fail("%s: preselected column %q is listed twice", at, p)
			}
			chosen[p] = true
		}
	}
}

// validateExportName wants a name in de and en of 1–maxExportNameLen
// characters each and no other language.
func validateExportName(fail func(format string, args ...any), at string, name map[string]string) {
	for _, lang := range []string{"de", "en"} {
		if name[lang] == "" {
			fail("%s: a name in %q is required", at, lang)
		}
	}
	for lang, n := range name {
		switch {
		case lang != "de" && lang != "en":
			fail("%s: name in %q: only de and en", at, lang)
		case n != "" && !validName(n, maxExportNameLen):
			fail("%s: the name in %q must have at most %d characters and no control characters", at, lang, maxExportNameLen)
		}
	}
}

func validName(n string, maxLen int) bool {
	return utf8.ValidString(n) && utf8.RuneCountInString(n) <= maxLen && !strings.ContainsFunc(n, unicode.IsControl)
}

func (m *Manifest) validateCalendar(fail func(format string, args ...any)) {
	c := m.Provides.Calendar
	if c == nil {
		return
	}
	if !slices.Contains(m.Permissions, CalendarWrite) {
		fail("provides.calendar: needs the permission %q", CalendarWrite)
	}
	for _, lang := range []string{"de", "en"} {
		if c.Name[lang] == "" {
			fail("provides.calendar: a name in %q is required", lang)
		}
	}
	for lang, n := range c.Name {
		if n != "" && !validName(n, maxCalendarNameLen) {
			fail("provides.calendar: the name in %q must have at most %d characters and no control characters", lang, maxCalendarNameLen)
		}
	}
}
