package stand

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Kinds of a Step, in the order a plan has them.
const (
	StepBackup        = "backup"
	StepCoreUpdate    = "core_update"
	StepConfigSet     = "config_set"
	StepModuleUpdate  = "module_update"
	StepModuleInstall = "module_install"
	StepRoleCreate    = "role_create"
	StepRoleUpdate    = "role_update"
	StepVerify        = "verify"
)

// Codes of a Blocker.
const (
	// BlockDowngrade: the target has an older version than the current
	// stand.
	BlockDowngrade = "downgrade"
	// BlockDigestDiffers: same module version, but both stands know the
	// image digest and it differs.
	BlockDigestDiffers = "digest_differs"
	// BlockSchemaDiffers: same core version, other database schema.
	BlockSchemaDiffers = "schema_differs"
	// BlockNotARelease: a version is not a calendar version YYYY.M.N,
	// such as a development build "dev+abc".
	BlockNotARelease = "not_a_release"
	// BlockModulesUnknown: a stand has "modules": null; its core had no
	// supervisor and does not know the modules.
	BlockModulesUnknown = "modules_unknown"
	// BlockInvalidID: a module id, role id, right or configuration key
	// does not look like one. Decode refuses invalid ids and keys, so
	// mostly a Stand built elsewhere has it; a right of a role step or the
	// id of a new role is checked only here.
	BlockInvalidID = "invalid_id"
	// BlockInvalidConfigValue: a key of TransportableConfig differs, but
	// the value of Side is no whole number in its range, without leading
	// zeros; Key names the key.
	BlockInvalidConfigValue = "invalid_config_value"
)

// Codes of a Note.
const (
	// NoteOnlyCurrent: a module is installed only in the current stand.
	// A transport never removes modules.
	NoteOnlyCurrent = "only_current"
	// NoteConfig: a configuration key outside TransportableConfig
	// differs: an instance value, never transported.
	NoteConfig = "config"
	// NoteRetentionShorter: the plan shortens member_retention_years;
	// after the restart the core erases at once the members whose shorter
	// period has ended.
	NoteRetentionShorter = "retention_shorter"
	// NoteRoleOnlyCurrent: a role exists only in the current stand. A
	// transport never deletes roles.
	NoteRoleOnlyCurrent = "role_only_current"
	// NoteRoleBuiltin: a built-in role differs, or the builtin flag; they
	// come with the core version.
	NoteRoleBuiltin = "role_builtin"
)

// Sides of a Blocker.
const (
	SideTarget  = "target"
	SideCurrent = "current"
)

// Step is one step of a transport. Module is "" for the core, the backup,
// the verification and the role and configuration steps. From and To are
// calendar versions Plan has parsed; From is "" for an install.
//
// A config_set step names a key of TransportableConfig in Key; From and
// To are then its current and its target value, whole numbers in the
// range of the key without leading zeros (ConfigValue).
//
// A role step names the role in Role. Name is the name of a new role or
// the new name of a changed one, "" if the name stays; it comes from the
// file and may hold any character, so it is shown only as a JSON string.
// Add and Remove are the rights the role gains and loses, sorted, nil if
// none.
type Step struct {
	Kind        string
	Module      string
	From, To    string
	Role, Name  string
	Add, Remove []string
	Key         string
}

// Blocker is a reason why there is no plan. Module is "" for the core and
// for BlockModulesUnknown. Side names the stand of BlockNotARelease,
// BlockModulesUnknown and BlockInvalidConfigValue, "" otherwise. From and
// To are the current and the target version when both are calendar
// versions, "" otherwise. Key is the key of BlockInvalidConfigValue, ""
// otherwise; it is always one of TransportableConfig.
type Blocker struct {
	Code     string
	Module   string
	Side     string
	From, To string
	Key      string
}

// Note is a difference the plan does not transport. Path is a path as in
// Diff, such as "config.log_level", "roles.kasse.rights" or
// "modules.chat"; it never carries a value.
type Note struct {
	Code string
	Path string
}

// Result is the plan to bring the current stand to the target. Steps is
// nil when there is nothing to do or when Blockers is not empty.
type Result struct {
	Steps    []Step
	Blockers []Blocker
	Notes    []Note
}

// Plan returns the steps that bring the programs, the keys of
// TransportableConfig and the own roles of current (production) to those
// of target (test): backup, core_update, config_set (sorted by key),
// module_update and module_install (each sorted by module id), role_create
// and role_update (each sorted by role id), verify. Only a plan with a
// program or configuration step has the backup: a shorter retention
// erases for good. Other configuration keys, roles only in production
// and built-in roles are notes. Every id and version in the result
// matches namePattern or is a parsed calendar version, every key of a
// step is on TransportableConfig and its values pass ConfigValue, so the
// CLI may put them into a command line; rights match rightPattern; role
// names never go into one. Plan is deterministic and changes neither
// stand.
func Plan(target, current Stand) Result {
	target, current = normalize(target), normalize(current)
	var r Result
	block := func(b Blocker) { r.Blockers = append(r.Blockers, b) }

	coreStep, ok := compare("", target.Core.Version, current.Core.Version, block)
	if ok && coreStep == nil && target.Core.Schema != current.Core.Schema {
		block(Blocker{Code: BlockSchemaDiffers, From: current.Core.Version, To: target.Core.Version})
	}

	var updates, installs []Step
	switch {
	case target.Modules == nil || current.Modules == nil:
		if target.Modules == nil {
			block(Blocker{Code: BlockModulesUnknown, Side: SideTarget})
		}
		if current.Modules == nil {
			block(Blocker{Code: BlockModulesUnknown, Side: SideCurrent})
		}
	default:
		have := byID(current.Modules, moduleID)
		want := byID(target.Modules, moduleID)
		for _, m := range target.Modules {
			if !namePattern.MatchString(m.ID) {
				block(Blocker{Code: BlockInvalidID, Side: SideTarget})
				continue
			}
			cur, installed := have[m.ID]
			if !installed {
				if _, ok := parseRelease(m.Version); !ok {
					block(Blocker{Code: BlockNotARelease, Module: m.ID, Side: SideTarget})
					continue
				}
				installs = append(installs, Step{Kind: StepModuleInstall, Module: m.ID, To: m.Version})
				continue
			}
			step, ok := compare(m.ID, m.Version, cur.Version, block)
			switch {
			case step != nil:
				updates = append(updates, *step)
			case ok && m.Digest != "" && cur.Digest != "" && m.Digest != cur.Digest:
				block(Blocker{Code: BlockDigestDiffers, Module: m.ID, From: cur.Version, To: m.Version})
			}
		}
		for _, m := range current.Modules {
			if !namePattern.MatchString(m.ID) {
				block(Blocker{Code: BlockInvalidID, Side: SideCurrent})
				continue
			}
			if _, ok := want[m.ID]; !ok {
				r.Notes = append(r.Notes, Note{Code: NoteOnlyCurrent, Path: "modules." + m.ID})
			}
		}
	}

	notes, configs, valid := settingNotes(target, current, block)
	r.Notes = append(r.Notes, notes...)
	var creates, changes []Step
	if valid {
		creates, changes = roleSteps(target, current, block)
	}
	slices.SortFunc(r.Notes, func(a, b Note) int { return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Code, b.Code)) })
	r.Blockers = slices.CompactFunc(r.Blockers, func(a, b Blocker) bool { return a == b })
	if len(r.Blockers) > 0 {
		return r
	}
	backup := coreStep != nil || len(configs) > 0 || len(updates) > 0 || len(installs) > 0
	if !backup && len(creates) == 0 && len(changes) == 0 {
		return r
	}
	if backup {
		r.Steps = append(r.Steps, Step{Kind: StepBackup})
	}
	if coreStep != nil {
		r.Steps = append(r.Steps, *coreStep)
	}
	r.Steps = append(r.Steps, configs...)
	r.Steps = append(r.Steps, updates...)
	r.Steps = append(r.Steps, installs...)
	r.Steps = append(r.Steps, creates...)
	r.Steps = append(r.Steps, changes...)
	r.Steps = append(r.Steps, Step{Kind: StepVerify})
	return r
}

// roleSteps returns role_create for every own role (not built in) only in
// target and role_update for every own role on both sides whose name or
// rights differ, each sorted by id. A new role id must match
// newRolePattern, every right of a step rightPattern; else it blocks.
func roleSteps(target, current Stand, block func(Blocker)) (creates, changes []Step) {
	have := byID(current.Roles, roleID)
	for _, t := range target.Roles {
		if t.Builtin {
			continue
		}
		cur, ok := have[t.ID]
		var step Step
		switch {
		case !ok:
			if !newRolePattern.MatchString(t.ID) || t.ID == reservedRoleID {
				block(Blocker{Code: BlockInvalidID, Side: SideTarget})
				continue
			}
			step = Step{Kind: StepRoleCreate, Role: t.ID, Name: t.Name, Add: listOrNil(t.Rights)}
		case cur.Builtin:
			continue
		default:
			add, remove := difference(t.Rights, cur.Rights), difference(cur.Rights, t.Rights)
			name := ""
			if t.Name != cur.Name {
				name = t.Name
			}
			if name == "" && add == nil && remove == nil {
				continue
			}
			step = Step{Kind: StepRoleUpdate, Role: t.ID, Name: name, Add: add, Remove: remove}
		}
		if slices.ContainsFunc(step.Add, notRight) || slices.ContainsFunc(step.Remove, notRight) {
			block(Blocker{Code: BlockInvalidID})
			continue
		}
		if step.Kind == StepRoleCreate {
			creates = append(creates, step)
		} else {
			changes = append(changes, step)
		}
	}
	return creates, changes
}

// difference returns the rights of a that b lacks, sorted (a is), nil if
// none.
func difference(a, b []string) []string {
	in := set(b)
	var out []string
	for _, r := range a {
		if !in[r] {
			out = append(out, r)
		}
	}
	return out
}

func listOrNil(list []string) []string {
	if len(list) == 0 {
		return nil
	}
	return slices.Clone(list)
}

// compare checks one version pair of the core (module "") or of a
// module. It returns the update step when the target is newer, and ok
// false when it reported a blocker.
func compare(module, target, current string, block func(Blocker)) (step *Step, ok bool) {
	t, okT := parseRelease(target)
	c, okC := parseRelease(current)
	if !okT {
		block(Blocker{Code: BlockNotARelease, Module: module, Side: SideTarget})
	}
	if !okC {
		block(Blocker{Code: BlockNotARelease, Module: module, Side: SideCurrent})
	}
	if !okT || !okC {
		return nil, false
	}
	switch slices.Compare(t[:], c[:]) {
	case -1:
		block(Blocker{Code: BlockDowngrade, Module: module, From: current, To: target})
		return nil, false
	case 1:
		kind := StepModuleUpdate
		if module == "" {
			kind = StepCoreUpdate
		}
		return &Step{Kind: kind, Module: module, From: current, To: target}, true
	}
	return nil, true
}

// settingNotes are the paths of config.* and of the roles Plan does not
// transport that differ, each once and sorted, without values: keys
// outside TransportableConfig (NoteConfig), roles only in current
// (NoteRoleOnlyCurrent) and roles built in on either side
// (NoteRoleBuiltin). configs are the config_set steps of the keys of
// TransportableConfig that differ, sorted by key; a shorter retention
// adds NoteRetentionShorter. valid is false when it
// reported an invalid id or key.
func settingNotes(target, current Stand, block func(Blocker)) (notes []Note, configs []Step, valid bool) {
	valid = true
	for k := range target.Config {
		valid = valid && namePattern.MatchString(k)
	}
	for k := range current.Config {
		valid = valid && namePattern.MatchString(k)
	}
	for _, list := range [][]Role{target.Roles, current.Roles} {
		for _, role := range list {
			valid = valid && namePattern.MatchString(role.ID)
		}
	}
	if !valid {
		block(Blocker{Code: BlockInvalidID})
		return nil, nil, false
	}
	want, have := byID(target.Roles, roleID), byID(current.Roles, roleID)
	for _, c := range Diff(target, current) {
		code := ""
		switch {
		case strings.HasPrefix(c.Path, "config."):
			key := strings.TrimPrefix(c.Path, "config.")
			if _, ok := transportable[key]; !ok {
				code = NoteConfig
				break
			}
			step, shorter, ok := configStep(key, target.Config, current.Config, block)
			if !ok {
				continue
			}
			configs = append(configs, step)
			if key == keyRetention && shorter {
				code = NoteRetentionShorter
				break
			}
			continue
		case strings.HasPrefix(c.Path, "roles."):
			id, _, _ := strings.Cut(strings.TrimPrefix(c.Path, "roles."), ".")
			t, inTarget := want[id]
			cur, inCurrent := have[id]
			switch {
			case !inTarget:
				code = NoteRoleOnlyCurrent
			case t.Builtin || (inCurrent && cur.Builtin):
				code = NoteRoleBuiltin
			default:
				// An own role in target: a role step.
				continue
			}
		default:
			continue
		}
		notes = append(notes, Note{Code: code, Path: c.Path})
	}
	// Diff sorts by path; a role with several changed rights has one note.
	return slices.Compact(notes), configs, true
}

// configStep is the config_set step of key, whose values differ; shorter
// is true when the target value is the smaller one. ok is false when it
// reported that a value is missing or invalid.
func configStep(key string, target, current map[string]string, block func(Blocker)) (step Step, shorter, ok bool) {
	to, okT := ConfigValue(key, target[key])
	from, okC := ConfigValue(key, current[key])
	if !okT {
		block(Blocker{Code: BlockInvalidConfigValue, Side: SideTarget, Key: key})
	}
	if !okC {
		block(Blocker{Code: BlockInvalidConfigValue, Side: SideCurrent, Key: key})
	}
	if !okT || !okC {
		return Step{}, false, false
	}
	return Step{Kind: StepConfigSet, Key: key, From: strconv.Itoa(from), To: strconv.Itoa(to)}, to < from, true
}

// releasePattern is a calendar version YYYY.M.N as scripts/release takes
// it: year, month 1 to 12, number, no leading zeros. It allows no other
// characters, so a version that matches is safe in a command line.
var releasePattern = regexp.MustCompile(`^(20[0-9]{2})\.([1-9]|1[0-2])\.(0|[1-9][0-9]{0,8})$`)

func parseRelease(v string) ([3]int, bool) {
	m := releasePattern.FindStringSubmatch(v)
	if m == nil {
		return [3]int{}, false
	}
	var out [3]int
	for i := range out {
		// At most 9 digits: Atoi cannot fail.
		out[i], _ = strconv.Atoi(m[i+1])
	}
	return out, true
}

// IsRelease reports whether v is a calendar version YYYY.M.N.
func IsRelease(v string) bool {
	_, ok := parseRelease(v)
	return ok
}

// IsID reports whether id is a valid module id, role id or configuration
// key.
func IsID(id string) bool { return namePattern.MatchString(id) }

var (
	// rightPattern is what a right looks like: dotted lower-case words,
	// as the core rights and the rights of module manifests are, at most
	// 128 characters as the roles catalog takes them.
	rightPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]*(\.[a-z][a-z0-9_-]*)+$`)
	// newRolePattern is the id of a role the roles service accepts for a
	// new role: 2 to 32 characters, a letter first.
	newRolePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,31}$`)
)

// reservedRoleID is no role id: it would collide with the path
// /api/v1/roles/rights.
const reservedRoleID = "rights"

func notRight(r string) bool { return !IsRight(r) }

// IsRight reports whether r looks like a right; it is then safe in a
// command line.
func IsRight(r string) bool { return len(r) <= 128 && rightPattern.MatchString(r) }
