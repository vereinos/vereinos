package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/manifest"
)

// supervisorName is the name under which vos runs the commands of this
// file: the image of the web terminal links /usr/bin/vos-supervisor to
// vos. The supervisor itself (/vos-supervisor) stays outside PATH.
const supervisorName = "vos-supervisor"

const (
	modulesPath       = "/api/v1/modules"
	moduleBackupsPath = modulesPath + "/backups"
	createdLayout     = "2006-01-02 15:04 UTC"
)

const supervisorUsage = `vos-supervisor – the modules, from the web terminal

  vos-supervisor list [--json]          the modules with version and state
  vos-supervisor status <id> [--json]   one module: name, version, state,
                                        installed since, address, sign-in,
                                        disturbance, memory and CPU
  vos-supervisor backup list [<id>] [--json]
                                        the module backups, newest first
  vos-supervisor start <id>             start a stopped module
  vos-supervisor stop <id>              stop a module until start
  vos-supervisor backup create <id>|--all
                                        back up a module, or every module
                                        with a database of its own, with
                                        the defaults of the server
  vos-supervisor help                   show this help (also -h, --help)

They go to the core with the rights of your account, never to the
supervisor itself. list, status and backup list only read
(core.system.read or core.modules.manage). start, stop and backup create
need core.modules.manage and a confirmation in the browser next to the
terminal, with a fresh second factor; the command waits for it (until the
time it shows) and then for the end of the job. Ctrl-C before the
confirmation withdraws the request, after it the job continues.

install, update, remove, backup restore, backup verify, logs, serve,
relay and terminal-agent are not available in the web terminal; use the
browser or SSH on the server.

Every command takes --url (or VOS_URL) and uses the session of vos login.
Exit codes: 0 success, 1 error from the core or the network, a rejected,
expired or failed request or job, 2 wrong usage, 130 interrupted (Ctrl-C).
`

// supervisorBlocked are the commands of the real vos-supervisor that the
// web terminal does not offer; they stay with the browser or SSH.
var supervisorBlocked = []string{"install", "update", "remove", "backup restore", "backup verify", "logs", "serve", "relay", "terminal-agent"}

// runSupervisor runs `vos-supervisor <args>` in the web terminal: a fixed
// list of commands, through the API of the core. The core decides what
// the account may see and do; this list is for the user only. Nothing
// outside it sends a request.
func runSupervisor(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, env func(string) string) int {
	c := &cli{ctx: ctx, in: bufio.NewReader(stdin), stdout: stdout, stderr: stderr, getenv: env}
	if len(args) == 0 {
		fmt.Fprint(stderr, supervisorUsage)
		return 2
	}
	if len(args) == 1 && (args[0] == "help" || isFlagHelp(args[0])) {
		fmt.Fprint(stdout, supervisorUsage)
		return 0
	}
	err := c.supervisor(args)
	var ie *interruptedError
	if errors.As(err, &ie) {
		fmt.Fprintf(stderr, "%s: %s\n", supervisorName, ie.msg)
		return 130
	}
	return exitCode(err, supervisorName, supervisorUsage, stderr)
}

func (c *cli) supervisor(args []string) error {
	cmd := args[0]
	if cmd == "backup" && len(args) > 1 {
		cmd += " " + args[1]
	}
	switch {
	case slices.Contains(supervisorBlocked, cmd):
		return usagef("%s is not available in the web terminal; use the browser or SSH on the server", cmd)
	case cmd == "list":
		return c.supervisorList(args[1:])
	case cmd == "status":
		return c.supervisorStatus(args[1:])
	case cmd == "backup list":
		return c.supervisorBackups(args[2:])
	case cmd == "start", cmd == "stop":
		return c.supervisorAction(cmd, args[1:])
	case cmd == "backup create":
		return c.supervisorBackupCreate(args[2:])
	case cmd == "backup":
		return &usageError{msg: `missing subcommand for "backup"`, withUsage: true}
	case strings.HasPrefix(cmd, "-"):
		return &usageError{msg: fmt.Sprintf("unknown option %q; options come after the command", cmd), withUsage: true}
	}
	return unknownCommand(cmd)
}

// moduleInfo is a module in the answer of GET /api/v1/modules.
type moduleInfo struct {
	ID          string            `json:"id"`
	Name        map[string]string `json:"name"`
	Version     string            `json:"version"`
	Managed     bool              `json:"managed"`
	InstalledAt *string           `json:"installed_at"`
	State       string            `json:"state"`
	SignIn      bool              `json:"sign_in"`
	URL         string            `json:"url"`
	Disturbed   bool              `json:"disturbed"`
	Resources   *struct {
		MemoryLimitMB   int64    `json:"memory_limit_mb"`
		CPULimit        float64  `json:"cpu_limit"`
		MemoryUsedBytes *int64   `json:"memory_used_bytes"`
		CPUPercent      *float64 `json:"cpu_percent"`
	} `json:"resources"`
}

// modulesAnswer is the answer of GET /api/v1/modules; Raw keeps each
// module as the core sent it, for --json.
type modulesAnswer struct {
	Supervisor string            `json:"supervisor"`
	Raw        []json.RawMessage `json:"modules"`
	modules    []moduleInfo
}

// readModules asks the core for the modules with the session of vos.
func (c *cli) readModules(flagURL string) (*modulesAnswer, error) {
	cl, err := c.signedIn(flagURL)
	if err != nil {
		return nil, err
	}
	var a modulesAnswer
	if err := cl.do(c.ctx, "GET", modulesPath, nil, &a); err != nil {
		return nil, supervisorAPIError(err)
	}
	for _, raw := range a.Raw {
		var m moduleInfo
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, fmt.Errorf("unexpected answer from the core: %w", err)
		}
		a.modules = append(a.modules, m)
	}
	return &a, nil
}

// supervisorHint explains on stderr why states are unknown.
func (c *cli) supervisorHint(state string) {
	switch state {
	case "off":
		fmt.Fprintln(c.stderr, "vos-supervisor: the core runs without the supervisor (supervisor_socket is not set); states and resources are unknown.")
	case "unavailable":
		fmt.Fprintln(c.stderr, "vos-supervisor: the core cannot reach the supervisor right now; states and resources are unknown.")
	}
}

func (c *cli) supervisorList(args []string) error {
	set, flagURL := flags("list")
	asJSON := set.Bool("json", false, "print JSON")
	if _, err := parse(set, args, 0); err != nil {
		return err
	}
	a, err := c.readModules(*flagURL)
	if err != nil {
		return err
	}
	if *asJSON {
		err = printJSON(c, struct {
			Supervisor string            `json:"supervisor"`
			Modules    []json.RawMessage `json:"modules"`
		}{a.Supervisor, orEmpty(a.Raw)})
	} else {
		tw := tabwriter.NewWriter(c.stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tVERSION\tSTATE")
		for _, m := range a.modules {
			fmt.Fprintf(tw, "%s\t%s\t%s\n", printable(m.ID), printable(orDash(m.Version)), printable(orDash(m.State)))
		}
		err = tw.Flush()
		if err == nil && len(a.modules) == 0 {
			fmt.Fprintln(c.stderr, "vos-supervisor: no modules installed.")
		}
	}
	c.supervisorHint(a.Supervisor)
	return err
}

func (c *cli) supervisorStatus(args []string) error {
	set, flagURL := flags("status")
	asJSON := set.Bool("json", false, "print JSON")
	pos, err := parse(set, args, 1)
	if err != nil {
		return err
	}
	id := pos[0]
	if !manifest.ValidID(id) {
		return usagef("status: %q is not a module ID", printable(id))
	}
	a, err := c.readModules(*flagURL)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(a.modules, func(m moduleInfo) bool { return m.ID == id })
	if i < 0 {
		return fmt.Errorf("module %s is not installed", id)
	}
	if *asJSON {
		err = printJSON(c, a.Raw[i])
	} else {
		err = printModule(c.stdout, a.modules[i])
	}
	c.supervisorHint(a.Supervisor)
	return err
}

func printModule(w io.Writer, m moduleInfo) error {
	name := m.Name["en"]
	if name == "" {
		name = m.Name["de"]
	}
	installed := "-"
	if m.InstalledAt != nil {
		if t, err := time.Parse(time.RFC3339, *m.InstalledAt); err == nil {
			installed = t.UTC().Format(createdLayout)
		}
	}
	memory, cpu := "-", "-"
	if r := m.Resources; r != nil {
		used, percent := "?", "?"
		if r.MemoryUsedBytes != nil {
			used = humanSize(*r.MemoryUsedBytes)
		}
		if r.CPUPercent != nil {
			percent = fmt.Sprintf("%.1f %%", *r.CPUPercent)
		}
		memory = fmt.Sprintf("%s of %d MiB", used, r.MemoryLimitMB)
		cpu = fmt.Sprintf("%s of one core, limit %g CPU", percent, r.CPULimit)
	}
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	for _, row := range [][2]string{
		{"ID", m.ID},
		{"Name", orDash(name)},
		{"Version", orDash(m.Version)},
		{"State", orDash(m.State)},
		{"Installed", installed},
		{"URL", orDash(m.URL)},
		{"Sign-in", yesNo(m.SignIn)},
		{"Disturbed", yesNo(m.Disturbed)},
		{"Memory", memory},
		{"CPU", cpu},
	} {
		fmt.Fprintf(tw, "%s:\t%s\n", row[0], printable(row[1]))
	}
	return tw.Flush()
}

func (c *cli) supervisorBackups(args []string) error {
	set, flagURL := flags("backup list")
	asJSON := set.Bool("json", false, "print JSON")
	pos, err := parseRange(set, args, 0, 1)
	if err != nil {
		return err
	}
	path := moduleBackupsPath
	if len(pos) == 1 {
		if !manifest.ValidID(pos[0]) {
			return usagef("backup list: %q is not a module ID", printable(pos[0]))
		}
		path += "?" + url.Values{"module": {pos[0]}}.Encode()
	}
	cl, err := c.signedIn(*flagURL)
	if err != nil {
		return err
	}
	var out struct {
		Backups []json.RawMessage `json:"backups"`
	}
	if err := cl.do(c.ctx, "GET", path, nil, &out); err != nil {
		return supervisorAPIError(err)
	}
	if *asJSON {
		return printJSON(c, struct {
			Backups []json.RawMessage `json:"backups"`
		}{orEmpty(out.Backups)})
	}
	tw := tabwriter.NewWriter(c.stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "MODULE\tFILE\tSIZE\tCREATED")
	for _, raw := range out.Backups {
		var b struct {
			Module    string    `json:"module"`
			File      string    `json:"file"`
			Size      int64     `json:"size"`
			CreatedAt time.Time `json:"created_at"`
		}
		if err := json.Unmarshal(raw, &b); err != nil {
			return fmt.Errorf("unexpected answer from the core: %w", err)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", printable(b.Module), printable(b.File), humanSize(b.Size), b.CreatedAt.UTC().Format(createdLayout))
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	if len(out.Backups) == 0 {
		fmt.Fprintln(c.stderr, "vos-supervisor: no module backups found.")
	}
	return nil
}

// supervisorAPIError explains the answers of the core about the
// supervisor and a missing right; others stay for describe.
func supervisorAPIError(err error) error {
	switch {
	case isAPIError(err, 503, "supervisor_off"):
		return errors.New("the core runs without the supervisor (supervisor_socket is not set), so it knows no module backups")
	case isAPIError(err, 503, "supervisor_unavailable"):
		return errors.New("the core cannot reach the supervisor right now; try again later")
	case isAPIError(err, 403, "forbidden"):
		return errors.New("not allowed: this needs the right core.system.read or core.modules.manage; ask an administrator")
	}
	return err
}

// humanSize formats n bytes with binary units, e.g. 1.5 MiB.
func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit && exp < 5; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func orEmpty(r []json.RawMessage) []json.RawMessage {
	if r == nil {
		return []json.RawMessage{}
	}
	return r
}
