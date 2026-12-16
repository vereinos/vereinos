package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/stand"
)

const standPath = "/api/v1/stand"

// errDifferent ends vos stand diff with exit code 1, like diff(1), when
// the stands differ; the changes are printed already.
var errDifferent = errors.New("the stands differ")

// stand runs `vos stand <sub>` (docs/stand.md).
func (c *cli) stand(sub string, args []string) error {
	switch sub {
	case "show":
		return c.standShow(args)
	case "diff":
		return c.standDiff(args)
	case "plan":
		return c.standPlan(args)
	case "apply":
		return c.standApply(args)
	case "core-update":
		return c.standCoreUpdate(args)
	}
	return unknownCommand("stand " + sub)
}

// standShow prints the stand of the core, or writes it to a new file.
func (c *cli) standShow(args []string) error {
	set, flagURL := flags("stand show")
	out := set.String("out", "", "file to create")
	if _, err := parse(set, args, 0); err != nil {
		return err
	}
	given := false
	set.Visit(func(f *flag.Flag) { given = given || f.Name == "out" })
	if given && *out == "" {
		return usagef("stand show: --out needs a file name")
	}
	if *out != "" {
		if _, err := os.Lstat(*out); err == nil {
			return fmt.Errorf("%s exists already; vos stand show does not overwrite files", *out)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("cannot use %s: %w", *out, err)
		}
	}
	cl, err := c.signedIn(*flagURL)
	if err != nil {
		return err
	}
	var raw json.RawMessage
	if err := cl.do(c.ctx, "GET", standPath, nil, &raw); err != nil {
		if isAPIError(err, 503, "supervisor_unavailable") {
			return errors.New("the core cannot reach vos-supervisor, so it does not know the modules; try again when the supervisor runs")
		}
		return err
	}
	s, err := stand.Decode(raw)
	if err != nil {
		return fmt.Errorf("unexpected answer from the core: %w", err)
	}
	data := stand.Encode(s)
	if *out == "" {
		_, err := c.stdout.Write(data)
		return err
	}
	f, err := os.OpenFile(*out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("cannot create %s: %w", *out, err)
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(*out)
		return fmt.Errorf("cannot write %s: %w; the incomplete file was removed", *out, err)
	}
	fmt.Fprintf(c.stderr, "Saved to %s.\n", *out)
	return nil
}

// standDiff compares two stand files offline: exit 0 when they are the
// same, 1 when they differ, 2 for a wrong call or an invalid file.
func (c *cli) standDiff(args []string) error {
	// No --url: diff reads only local files.
	set := flag.NewFlagSet("stand diff", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	pos, err := parse(set, args, 2)
	if err != nil {
		return err
	}
	a, err := readStand("stand diff", pos[0])
	if err != nil {
		return err
	}
	b, err := readStand("stand diff", pos[1])
	if err != nil {
		return err
	}
	changes := stand.Diff(a, b)
	fmt.Fprintf(c.stdout, "%s -> %s\n", pos[0], pos[1])
	if len(changes) == 0 {
		fmt.Fprintln(c.stdout, "no differences")
		return nil
	}
	for _, ch := range changes {
		fmt.Fprintln(c.stdout, ch)
	}
	return errDifferent
}

// readStand reads a stand file for command cmd; every problem is a usage
// error (exit 2).
func readStand(cmd, path string) (stand.Stand, error) {
	f, err := os.Open(path)
	if err != nil {
		return stand.Stand{}, usagef("%s: %v", cmd, err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, stand.MaxSize+1))
	if err != nil {
		return stand.Stand{}, usagef("%s: %s: %v", cmd, path, err)
	}
	s, err := stand.Decode(data)
	if err != nil {
		// "vos: stand diff: a.json: not a … file", not "…: stand: not a …".
		return stand.Stand{}, usagef("%s: %s: %s", cmd, path, strings.TrimPrefix(err.Error(), "stand: "))
	}
	return s, nil
}

// Exit codes of vos stand plan besides 0 (nothing to transport) and 2
// (wrong usage), like terraform plan -detailed-exitcode.
const (
	exitPlanned exitStatus = 1
	exitBlocked exitStatus = 3
)

// exitStatus ends a command with this exit code after it printed its
// result; there is no further message.
type exitStatus int

func (e exitStatus) Error() string { return fmt.Sprintf("exit status %d", int(e)) }

// Commands of the steps, as in docs/backup.md and docs/supervisor.md.
const (
	cmdCoreBackup    = "sudo -u vereinos vos-core backup create"
	cmdModulesBackup = "sudo -u vereinos-supervisor vos-supervisor backup create --all"
	cmdSupervisor    = "sudo -u vereinos-supervisor vos-supervisor "
	cmdStandShow     = "vos stand show --out NEW.json"
	cmdStandPlan     = "vos stand plan TARGET.json NEW.json"
	cmdRoles         = "no command by hand: vos stand apply TARGET.json, confirmed in the browser"
	// Structure steps are confirmed one by one with the number of people
	// they affect, next to the web terminal or on the transport page.
	cmdStructure   = "by vos stand apply %sTARGET.json, confirmed step by step in the browser"
	adminTransport = "Administration → Transport"
	adminStructure = "Administration → Structure"
	adminRoles     = "Administration → Roles"
	// The unit of the Debian package is vos-core.service.
	cmdConfigSet   = "sudo vos-core config set "
	cmdRestartCore = "sudo systemctl restart vos-core"
)

// retentionWarning are the lines after a config_set that shortens
// member_retention_years to "to" (stand.NoteRetentionShorter); "" when no
// step carries the new value. The backup step of a plan with config_set
// never runs (config_by_hand), so the warning names the core backup.
func retentionWarning(to string) []string {
	what := "erases members whose shorter period has ended"
	if to == "0" {
		what = "erases all members who have left"
	}
	return []string{"warning: after the restart the core at once " + what,
		"warning: back up the core first with " + cmdCoreBackup}
}

// confirmPattern is the confirm key of a step with a reach: role:<id>,
// group:<key> or <role>@<group>.
var confirmPattern = regexp.MustCompile(`^(role:[a-z0-9][a-z0-9_-]{0,63}|group:[a-z0-9-]{1,64}|[a-z0-9][a-z0-9_-]{0,63}@[a-z0-9-]{1,64})$`)

// validStructure reports whether the keys, the kind, the rule, the reach
// and the confirm key of s look like ones; all are empty for a step that
// has none.
func validStructure(s stand.Step) bool {
	key := func(k string) bool { return k == "" || stand.IsKey(k) }
	ok := key(s.Department) && key(s.FeeType) && key(s.Group) && key(s.Parent) &&
		(s.GroupKind == "" || s.GroupKind == stand.KindManual || s.GroupKind == stand.KindRule) &&
		(s.Reach == nil || *s.Reach >= 0) && (s.Confirm == "" || confirmPattern.MatchString(s.Confirm))
	for _, l := range s.Rule {
		ok = ok && stand.IsKey(l.Department) && key(l.FeeType)
	}
	return ok
}

// validStep reports whether every id, version, key, value and right of s
// looks like one: a config_set has a key of stand.TransportableConfig and
// two values stand.ConfigValue takes, every other step no key.
func validStep(s stand.Step) bool {
	if !validStructure(s) {
		return false
	}
	if s.Kind == stand.StepConfigSet {
		_, okFrom := stand.ConfigValue(s.Key, s.From)
		_, okTo := stand.ConfigValue(s.Key, s.To)
		return okFrom && okTo && s.Module == "" && s.Role == "" && s.Name == "" && len(s.Add) == 0 && len(s.Remove) == 0
	}
	ok := s.Key == "" && (s.Module == "" || stand.IsID(s.Module)) && (s.From == "" || stand.IsRelease(s.From)) &&
		(s.To == "" || stand.IsRelease(s.To)) && (s.Role == "" || stand.IsID(s.Role))
	for _, r := range append(slices.Clone(s.Add), s.Remove...) {
		ok = ok && stand.IsRight(r)
	}
	return ok
}

// roleLine describes a role step: the name only as a JSON string, the
// rights to lose before those to gain, as in
//
//	role_update: kasse: name "Kasse" -> "Kassenwart"; rights -kasse.write +kasse.read
//
// old is the current name of the role, "" if unknown; holders is the
// number of accounts holding a role that loses rights, nil if unknown.
func roleLine(s stand.Step, old string, holders *int) string {
	var parts []string
	switch {
	case s.Kind == stand.StepRoleCreate:
		parts = append(parts, "name "+stand.Quote(s.Name))
	case s.Name != "" && old != "":
		parts = append(parts, "name "+stand.Quote(old)+" -> "+stand.Quote(s.Name))
	case s.Name != "":
		parts = append(parts, "name -> "+stand.Quote(s.Name))
	}
	var rights []string
	for _, r := range s.Remove {
		rights = append(rights, "-"+r)
	}
	for _, r := range s.Add {
		rights = append(rights, "+"+r)
	}
	switch {
	case len(rights) > 0:
		parts = append(parts, "rights "+strings.Join(rights, " "))
	case s.Kind == stand.StepRoleCreate:
		parts = append(parts, "no rights")
	}
	line := s.Kind + ": " + s.Role + ": " + strings.Join(parts, "; ")
	if holders != nil {
		line += fmt.Sprintf(" (%d accounts hold this role; they lose the rights marked - unless another role gives them)", *holders)
	}
	return line + reachText(s)
}

// reachText is what a step with a reach adds to its line: how many people
// it reaches and the key it is confirmed under; "" without a reach.
func reachText(s stand.Step) string {
	if s.Reach == nil {
		return ""
	}
	return fmt.Sprintf(" (%s; confirm %s)", affects(*s.Reach), s.Confirm)
}

// affects says how many people a step reaches.
func affects(n int) string {
	switch n {
	case 0:
		return "affects nobody yet"
	case 1:
		return "affects 1 person"
	}
	return fmt.Sprintf("affects %d people", n)
}

// structureCommand is how structure step s comes to production:
// departments and fee types only with --with-departments.
func structureCommand(s stand.Step) string {
	switch s.Kind {
	case stand.StepDepartmentCreate, stand.StepDepartmentUpdate, stand.StepFeeTypeCreate, stand.StepFeeTypeUpdate:
		return fmt.Sprintf(cmdStructure, "--with-departments ")
	}
	return fmt.Sprintf(cmdStructure, "")
}

// structureLine describes a structure step: keys as they are, names only
// as JSON strings, as in
//
//	group_update: jugend: name "Jugend" -> "Jugend alle"; rule fussball (with sub-departments) (affects 3 people; confirm group:jugend)
//
// old is the current name of the entry, "" if unknown.
func structureLine(s stand.Step, old string) string {
	var subject string
	var parts []string
	name := func() {
		switch {
		case s.Name == "":
		case old != "":
			parts = append(parts, "name "+stand.Quote(old)+" -> "+stand.Quote(s.Name))
		default:
			parts = append(parts, "name -> "+stand.Quote(s.Name))
		}
	}
	switch s.Kind {
	case stand.StepDepartmentCreate:
		subject = s.Department
		parts = append(parts, "name "+stand.Quote(s.Name))
		if s.Parent == "" {
			parts = append(parts, "at the top")
		} else {
			parts = append(parts, "below "+s.Parent)
		}
	case stand.StepFeeTypeCreate:
		subject = s.Department + "/" + s.FeeType
		parts = append(parts, "name "+stand.Quote(s.Name))
	case stand.StepDepartmentUpdate:
		subject = s.Department
		name()
	case stand.StepFeeTypeUpdate:
		subject = s.Department + "/" + s.FeeType
		name()
	case stand.StepGroupCreate:
		subject = s.Group
		parts = append(parts, s.GroupKind+" group, name "+stand.Quote(s.Name))
		if s.Rule != nil {
			parts = append(parts, "rule "+ruleText(s.Rule))
		}
	case stand.StepGroupUpdate:
		subject = s.Group
		name()
		if s.Rule != nil {
			parts = append(parts, "rule -> "+ruleText(s.Rule))
		}
	case stand.StepRoleGroupBind:
		subject = s.Role
		parts = append(parts, "bound to group "+s.Group)
	}
	return s.Kind + ": " + subject + ": " + strings.Join(parts, "; ") + reachText(s)
}

// ruleText is a rule by keys: "fussball (with sub-departments), tennis/voll".
func ruleText(rule []stand.RuleLine) string {
	lines := make([]string, 0, len(rule))
	for _, l := range rule {
		switch {
		case l.FeeType != "":
			lines = append(lines, l.Department+"/"+l.FeeType)
		case l.Subtree:
			lines = append(lines, l.Department+" (with sub-departments)")
		default:
			lines = append(lines, l.Department)
		}
	}
	return strings.Join(lines, ", ")
}

// oldName is the name the entry of structure step s has in current, ""
// if it has none there.
func oldName(s stand.Step, current stand.Stand) string {
	for _, d := range current.Departments {
		if d.Key != s.Department {
			continue
		}
		if s.Kind == stand.StepDepartmentUpdate {
			return d.Name
		}
		for _, f := range d.FeeTypes {
			if f.Key == s.FeeType {
				return f.Name
			}
		}
	}
	for _, g := range current.Groups {
		if s.Kind == stand.StepGroupUpdate && g.Key == s.Group {
			return g.Name
		}
	}
	return ""
}

// standPlan prints the transport plan from the target stand (test) to
// the current stand (production) offline: exit 0 nothing to do, 1 a plan,
// 2 a wrong call or an invalid file, 3 blockers (docs/stand.md).
func (c *cli) standPlan(args []string) error {
	set := flag.NewFlagSet("stand plan", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	withDepts := set.Bool("with-departments", false, withDepartmentsHelp)
	pos, err := parse(set, args, 2)
	if err != nil {
		return err
	}
	target, err := readStand("stand plan", pos[0])
	if err != nil {
		return err
	}
	current, err := readStand("stand plan", pos[1])
	if err != nil {
		return err
	}
	res := stand.PlanWith(target, current, stand.Options{WithDepartments: *withDepts})
	var b strings.Builder
	fmt.Fprintf(&b, "%s -> %s\n", pos[0], pos[1])
	shorter := hasNote(res.Notes, stand.NoteRetentionShorter)
	for i, s := range res.Steps {
		lines, err := stepLines(s, current, target, shorter)
		if err != nil {
			return err
		}
		if retentionStep(s) && shorter {
			lines = append(lines, retentionWarning(s.To)...)
		}
		fmt.Fprintf(&b, "%d. %s\n", i+1, lines[0])
		for _, l := range lines[1:] {
			fmt.Fprintf(&b, "   %s\n", l)
		}
	}
	if len(res.Steps) == 0 && len(res.Blockers) == 0 {
		b.WriteString("nothing to transport\n")
	}
	for _, bl := range res.Blockers {
		fmt.Fprintf(&b, "blocked: %s\n", blockerLine(bl))
	}
	writeNotes(&b, res.Notes, len(res.Steps) > 0, *withDepts)
	if reachUnknown(res.Steps) {
		b.WriteString("note: only the core knows how many people the bindings and rules above affect; vos stand apply shows it\n")
	}
	if _, err := io.WriteString(c.stdout, b.String()); err != nil {
		return err
	}
	switch {
	case len(res.Blockers) > 0:
		return exitBlocked
	case len(res.Steps) > 0:
		return exitPlanned
	}
	return nil
}

// stepLines are the description of s and its commands; current is the
// stand the plan starts from, for the old name of a role. Plan validates
// ids, versions, keys and rights; the check here keeps anything else out
// of a command line even if that changes. A role or structure step has no
// command: names from the file never go into one.
func stepLines(s stand.Step, current, target stand.Stand, shorter bool) ([]string, error) {
	if !validStep(s) {
		return nil, fmt.Errorf("stand plan: step %s has an invalid id, version or right", s.Kind)
	}
	switch s.Kind {
	case stand.StepBackup:
		return []string{"backup: back up the core and all modules", cmdCoreBackup, cmdModulesBackup}, nil
	case stand.StepCoreUpdate:
		deb := "vereinos_" + s.To + "_ARCH.deb"
		return []string{fmt.Sprintf("core_update: core %s -> %s, with vos stand apply (rollback included) or by hand:", s.From, s.To),
			fmt.Sprintf("1) download %s (ARCH: amd64 or arm64), SHA256SUMS and SHA256SUMS.sig", deb),
			"2) check them with ssh-keygen -Y verify and sha256sum -c",
			"3) install the package; it brings the module catalog:",
			"sudo apt-get install ./" + deb}, nil
	case stand.StepConfigSet:
		return append([]string{configLine(s)}, configCommands(s, shorter)...), nil
	case stand.StepModuleUpdate:
		return []string{fmt.Sprintf("module_update: %s %s -> %s", s.Module, s.From, s.To),
			cmdSupervisor + "update " + s.Module}, nil
	case stand.StepModuleInstall:
		return []string{fmt.Sprintf("module_install: %s %s", s.Module, s.To),
			cmdSupervisor + "install --catalog-id " + s.Module}, nil
	case stand.StepRoleCreate, stand.StepRoleUpdate:
		old := ""
		for _, r := range current.Roles {
			if r.ID == s.Role {
				old = r.Name
			}
		}
		return []string{roleLine(s, old, nil), cmdRoles}, nil
	case stand.StepDepartmentCreate, stand.StepDepartmentUpdate, stand.StepFeeTypeCreate, stand.StepFeeTypeUpdate,
		stand.StepGroupCreate, stand.StepGroupUpdate, stand.StepRoleGroupBind:
		lines := []string{structureLine(s, oldName(s, current)), structureCommand(s)}
		if rights := sensitiveRights(s, current, target); len(rights) > 0 {
			lines = append(lines, "warning: everyone in group "+s.Group+" gets the sensitive "+strings.Join(rights, ", "))
		}
		return lines, nil
	case stand.StepVerify:
		// Fixed placeholders: a path of the call never goes into a command.
		return []string{`verify: the new plan says "nothing to transport"; vos-supervisor list shows all modules running`,
			cmdStandShow, cmdStandPlan, cmdSupervisor + "list"}, nil
	}
	return nil, fmt.Errorf("stand plan: unknown step %s", s.Kind)
}

// reachUnknown reports whether steps bind roles to groups or change the
// rule of a group, whose reach only the core can count.
func reachUnknown(steps []stand.Step) bool {
	return slices.ContainsFunc(steps, func(s stand.Step) bool {
		return s.Kind == stand.StepRoleGroupBind || (s.Kind == stand.StepGroupUpdate && s.Rule != nil)
	})
}

// sensitiveRights are the rights of the role a role_group_bind step s
// binds that roles.Sensitive marks, as the role is after the plan: as in
// target if it has the role, else as in current.
func sensitiveRights(s stand.Step, current, target stand.Stand) []string {
	if s.Kind != stand.StepRoleGroupBind {
		return nil
	}
	var rights []string
	found := false
	for _, st := range []stand.Stand{target, current} {
		for _, r := range st.Roles {
			if r.ID == s.Role && !found {
				rights, found = r.Rights, true
			}
		}
	}
	var out []string
	for _, r := range rights {
		if roles.Sensitive(access.Right(r)) {
			out = append(out, r)
		}
	}
	return out
}

// configLine describes a config_set step s that validStep took.
func configLine(s stand.Step) string {
	return fmt.Sprintf("config_set: %s %s -> %s, by hand; the core reads the file only at start", s.Key, s.From, s.To)
}

// configCommands are the commands of a config_set step s that validStep
// took: only a key of stand.TransportableConfig and a parsed number. A
// shorter retention erases for good at the restart, so the core backup
// comes first: the backup step of the plan does not run for config_set.
// The lines form one chain with && that stops at the first error, also
// when pasted as a block: no restart after a failed backup, and sudo
// cannot read the next line as its password.
func configCommands(s stand.Step, shorter bool) []string {
	cmds := []string{cmdConfigSet + s.Key + " " + s.To, cmdRestartCore}
	if shorter && retentionStep(s) {
		cmds = append([]string{cmdCoreBackup}, cmds...)
	}
	for i := range cmds[:len(cmds)-1] {
		cmds[i] += " &&"
	}
	return cmds
}

func retentionStep(s stand.Step) bool {
	return s.Kind == stand.StepConfigSet && s.Key == "member_retention_years"
}

func hasNote(notes []stand.Note, code string) bool {
	return slices.ContainsFunc(notes, func(n stand.Note) bool { return n.Code == code })
}

// writeNotes writes a line per note. A shorter retention is a warning;
// with steps it stands under its config_set already. withDepts tells
// whether the plan brings departments and fee types.
func writeNotes(b *strings.Builder, notes []stand.Note, steps, withDepts bool) {
	for _, n := range notes {
		switch {
		case n.Code != stand.NoteRetentionShorter:
			fmt.Fprintf(b, "note: %s\n", noteLine(n, withDepts))
		case !steps:
			b.WriteString(strings.Join(retentionWarning(""), "\n") + "\n")
		}
	}
}

// missingKey explains a key_missing note with path
// groups.<group>.rule.<department>[.<fee type>].
func missingKey(path string, withDepts bool) string {
	parts := strings.Split(path, ".")
	what := "department " + parts[len(parts)-1]
	if len(parts) == 5 {
		what = "fee type " + parts[4] + " of department " + parts[3]
	}
	if withDepts {
		return "neither production nor the stand file has the " + what + "; fix the rule in the test installation"
	}
	return "production has no " + what + "; --with-departments brings it, or create it in " + adminStructure
}

// blockerLine explains b; versions only appear when Plan parsed them.
func blockerLine(b stand.Blocker) string {
	subject := "core"
	if b.Module != "" {
		subject = "module " + b.Module
	}
	switch b.Code {
	case stand.BlockDowngrade:
		return fmt.Sprintf("%s: %s: the target %s is older than the current %s", b.Code, subject, b.To, b.From)
	case stand.BlockDigestDiffers:
		return fmt.Sprintf("%s: %s: same version %s, other image", b.Code, subject, b.To)
	case stand.BlockSchemaDiffers:
		return fmt.Sprintf("%s: %s: same version %s, other database schema", b.Code, subject, b.To)
	case stand.BlockNotARelease:
		return fmt.Sprintf("%s: %s: the %s version is not a release YYYY.M.N", b.Code, subject, b.Side)
	case stand.BlockModulesUnknown:
		return fmt.Sprintf("%s: the %s stand does not know its modules (core without supervisor)", b.Code, b.Side)
	case stand.BlockInvalidID:
		if b.Side != "" {
			return fmt.Sprintf("%s: the %s stand has an invalid module id or id of a new role", b.Code, b.Side)
		}
		return b.Code + ": a stand has an invalid configuration key, role id or right"
	case stand.BlockInvalidConfigValue:
		for _, r := range stand.TransportableConfig() {
			if r.Key == b.Key {
				return fmt.Sprintf("%s: %s: the %s value is not a whole number from %d to %d", b.Code, b.Key, b.Side, r.Min, r.Max)
			}
		}
		return b.Code
	}
	return b.Code
}

func noteLine(n stand.Note, withDepts bool) string {
	switch n.Code {
	case stand.NoteOnlyCurrent:
		return n.Path + ": only in the current stand; a transport never removes modules"
	case stand.NoteConfig:
		return n.Path + ": instance value; not transported"
	case stand.NoteRoleOnlyCurrent:
		return n.Path + ": only in the current stand; a transport never deletes roles"
	case stand.NoteRoleBuiltin:
		return n.Path + ": a built-in role differs; built-in roles come with the core version"
	case stand.NoteDepartmentMoved:
		return n.Path + ": the department lies elsewhere in the target; a transport never moves departments, move it by hand"
	case stand.NoteGroupKindDiffers:
		return n.Path + ": the group is of another kind in the target; the kind never changes, the group and its roles are skipped"
	case stand.NoteKeyMissing:
		return n.Path + ": " + missingKey(n.Path, withDepts) + "; the group and its roles are skipped"
	case stand.NoteBindingOnlyCurrent:
		return n.Path + ": bound only in production; a transport never removes a binding; if it should go, remove it in " + adminRoles
	case stand.NoteBindingAdmin:
		return n.Path + ": admin and built-in roles never come through a group; skipped; if intended, give the role to accounts in " + adminRoles
	case stand.NoteBindingRoleMissing:
		return n.Path + ": the role is neither in production nor in the stand file; skipped; create it in the test installation and take the stand file again"
	}
	return n.Path
}
