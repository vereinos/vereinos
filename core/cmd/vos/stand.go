package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strings"

	"codeberg.org/oerm/vereinos/core/internal/stand"
)

const standPath = "/api/v1/stand"

// errDifferent ends vos stand diff with exit code 1, like diff(1), when
// the stands differ; the changes are printed already.
var errDifferent = errors.New("the stands differ")

// errStandForbidden names the rights vos stand show needs, because the
// core answers a 403 without them.
var errStandForbidden = errors.New("not allowed: vos stand show needs the rights core.system.read and core.roles.read; ask an administrator for the missing one")

// stand runs `vos stand <sub>` (docs/stand.md).
func (c *cli) stand(sub string, args []string) error {
	switch sub {
	case "show":
		return c.standShow(args)
	case "diff":
		return c.standDiff(args)
	case "plan":
		return c.standPlan(args)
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
		if isAPIError(err, http.StatusForbidden, "forbidden") {
			return errStandForbidden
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
)

// standPlan prints the transport plan from the target stand (test) to
// the current stand (production) offline: exit 0 nothing to do, 1 a plan,
// 2 a wrong call or an invalid file, 3 blockers (docs/stand.md).
func (c *cli) standPlan(args []string) error {
	set := flag.NewFlagSet("stand plan", flag.ContinueOnError)
	set.SetOutput(io.Discard)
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
	res := stand.Plan(target, current)
	var b strings.Builder
	fmt.Fprintf(&b, "%s -> %s\n", pos[0], pos[1])
	for i, s := range res.Steps {
		lines, err := stepLines(s)
		if err != nil {
			return err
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
	for _, n := range res.Notes {
		fmt.Fprintf(&b, "note: %s\n", noteLine(n))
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

// stepLines are the description of s and its commands. Plan validates
// ids and versions; the check here keeps anything else out of a command
// line even if that changes.
func stepLines(s stand.Step) ([]string, error) {
	if (s.Module != "" && !stand.IsID(s.Module)) || (s.From != "" && !stand.IsRelease(s.From)) || (s.To != "" && !stand.IsRelease(s.To)) {
		return nil, fmt.Errorf("stand plan: step %s has an invalid id or version", s.Kind)
	}
	switch s.Kind {
	case stand.StepBackup:
		return []string{"backup: back up the core and all modules", cmdCoreBackup, cmdModulesBackup}, nil
	case stand.StepCoreUpdate:
		deb := "vereinos_" + s.To + "_<arch>.deb"
		return []string{fmt.Sprintf("core_update: core %s -> %s; the package brings the module catalog. Download %s (<arch>: amd64 or arm64) with SHA256SUMS and SHA256SUMS.sig, check them with ssh-keygen -Y verify and sha256sum -c as in docs/installation.md#update, then install it:", s.From, s.To, deb),
			"sudo apt-get install ./" + deb}, nil
	case stand.StepModuleUpdate:
		return []string{fmt.Sprintf("module_update: %s %s -> %s", s.Module, s.From, s.To),
			cmdSupervisor + "update " + s.Module}, nil
	case stand.StepModuleInstall:
		return []string{fmt.Sprintf("module_install: %s %s", s.Module, s.To),
			cmdSupervisor + "install --catalog-id " + s.Module}, nil
	case stand.StepVerify:
		return []string{`verify: 1) save the stand of production to a new file with vos stand show --out; 2) run vos stand plan again with that file as the current stand: it must report "nothing to transport"; 3) this list must show every module running:`,
			cmdSupervisor + "list"}, nil
	}
	return nil, fmt.Errorf("stand plan: unknown step %s", s.Kind)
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
			return fmt.Sprintf("%s: the %s stand has an invalid module id", b.Code, b.Side)
		}
		return b.Code + ": a stand has an invalid configuration key or role id"
	}
	return b.Code
}

func noteLine(n stand.Note) string {
	switch n.Code {
	case stand.NoteOnlyCurrent:
		return n.Path + ": only in the current stand; a transport never removes modules"
	case stand.NoteConfig:
		return n.Path + ": differs; configuration is not transported yet"
	case stand.NoteRoles:
		return n.Path + ": differs; roles are not transported yet"
	}
	return n.Path
}
