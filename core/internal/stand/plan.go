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
	StepModuleUpdate  = "module_update"
	StepModuleInstall = "module_install"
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
	// BlockInvalidID: a module id, role id or configuration key does not
	// look like one. Decode refuses such files, so only a Stand built
	// elsewhere has it.
	BlockInvalidID = "invalid_id"
)

// Codes of a Note.
const (
	// NoteOnlyCurrent: a module is installed only in the current stand.
	// A transport never removes modules.
	NoteOnlyCurrent = "only_current"
	// NoteConfig: a configuration key differs; not transported yet.
	NoteConfig = "config"
	// NoteRoles: a role definition differs; not transported yet.
	NoteRoles = "roles"
)

// Sides of a Blocker.
const (
	SideTarget  = "target"
	SideCurrent = "current"
)

// Step is one step of a transport. Module is "" for the core, the backup
// and the verification. From and To are calendar versions Plan has parsed;
// From is "" for an install.
type Step struct {
	Kind     string
	Module   string
	From, To string
}

// Blocker is a reason why there is no plan. Module is "" for the core and
// for BlockModulesUnknown. Side names the stand of BlockNotARelease and
// BlockModulesUnknown, "" otherwise. From and To are the current and the
// target version when both are calendar versions, "" otherwise.
type Blocker struct {
	Code     string
	Module   string
	Side     string
	From, To string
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

// Plan returns the steps that bring the programs of current (production)
// to the versions of target (test): backup, core_update, module_update
// and module_install (each sorted by module id), verify. Configuration
// and roles are only notes. Every id and version in the result matches
// namePattern or is a parsed calendar version, so the CLI may put it into
// a command line. Plan is deterministic and changes neither stand.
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

	r.Notes = append(r.Notes, settingNotes(target, current, block)...)
	slices.SortFunc(r.Notes, func(a, b Note) int { return cmp.Compare(a.Path, b.Path) })
	r.Blockers = slices.CompactFunc(r.Blockers, func(a, b Blocker) bool { return a == b })
	if len(r.Blockers) > 0 {
		return r
	}
	if coreStep == nil && len(updates) == 0 && len(installs) == 0 {
		return r
	}
	r.Steps = append(r.Steps, Step{Kind: StepBackup})
	if coreStep != nil {
		r.Steps = append(r.Steps, *coreStep)
	}
	r.Steps = append(r.Steps, updates...)
	r.Steps = append(r.Steps, installs...)
	r.Steps = append(r.Steps, Step{Kind: StepVerify})
	return r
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

// settingNotes are the paths of config.* and roles.* that differ, each
// once and sorted, without values.
func settingNotes(target, current Stand, block func(Blocker)) []Note {
	valid := true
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
		return nil
	}
	var notes []Note
	for _, c := range Diff(target, current) {
		code := ""
		switch {
		case strings.HasPrefix(c.Path, "config."):
			code = NoteConfig
		case strings.HasPrefix(c.Path, "roles."):
			code = NoteRoles
		default:
			continue
		}
		notes = append(notes, Note{Code: code, Path: c.Path})
	}
	// Diff sorts by path; a role with several changed rights has one note.
	return slices.Compact(notes)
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
