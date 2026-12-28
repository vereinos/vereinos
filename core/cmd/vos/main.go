// vos is the command line for administering a VereinOS system. It talks to
// the core only through its HTTP API, like the web interface.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"vereinos.org/vereinos/core/internal/manifest"
	"vereinos.org/vereinos/core/internal/version"
)

const usage = `vos – VereinOS administration

  vos version                       show the version (also --version)
  vos help                          show this help (also -h, --help)
  vos module validate <file>...     check module manifests (module.json)

  vos login                         sign in with a code from the browser
                                    (Security → Command line), read from stdin
  vos logout                        sign out and delete the saved session

  vos account language [<code>|--clear] [--json]
                                    show (none without a choice), set or
                                    remove the language of your account

  vos members list [--status active|left|all] [--json]
  vos members add --given-name <name> --family-name <name>
        --joined-on YYYY-MM-DD [--department <id> [--fee-type <id>]]
                                    with --department also a membership
                                    from the day of joining; needed with
                                    a role for some departments only
  vos members leave <id> --on YYYY-MM-DD
  vos members erase <id> --yes      erase a member at once, on request, with
                                    its account and its data in the modules,
                                    also of a member without an account

  vos roles list [--json]           roles with their rights, then the
                                    assignments with a scope
  vos roles rights                  the catalog of rights
  vos roles assign <role> <principal> [--department <id>]
  vos roles unassign <role> <principal> [--department <id>]
                                    with --department only for that
                                    department and its sub-departments

  vos groups list [--json]          groups with key, name, kind and the
                                    number of members today
  vos groups members <key|id> [--json]
                                    the members of a group today: family
                                    and given name, by hand or by rule

  vos departments list [--json]     departments with id, path ("Fußball /
                                    Jugend") and the number of members
                                    today; "-" where the core does not
                                    count them for your account

  vos mail broadcast (--department <id> | --group <id|name> | --club)
        --subject <subject> --text-file <file|-> [--lang de|en]
        [--mandatory [--basis <basis>]] [--dry-run] [--yes]
                                    write a club mail like Administration →
                                    Club mail: shows the numbers of the
                                    preview on stderr, sends only with
                                    --yes and prints the id of the run
                                    (without --yes nothing is sent and
                                    vos ends with exit 2; --dry-run only
                                    shows the numbers and ends with 0);
                                    the text comes from a file or stdin;
                                    with --yes read the text from a file,
                                    not -; the subject stays in the shell
                                    history, so put no personal data in
                                    it; --club (all members) only with
                                    --mandatory; --lang is the language
                                    of the footer
  vos mail broadcasts [--json]      the runs: target, status, counts and
                                    marks, never subject or text
  vos mail cancel|pause|resume <id> cancel, pause or resume a run

  vos stand show [--out <file>]     the stand of the core: versions, modules,
                                    configuration, roles, departments and
                                    groups, without secrets or personal
                                    data; needs core.system.read,
                                    core.roles.read and core.groups.read;
                                    --out never overwrites
  vos stand diff <a.json> <b.json>  compare two stand files offline; exit 0
                                    same, 1 different, 2 wrong usage or an
                                    invalid file
  vos stand plan [--with-departments] <target.json> <current.json>
                                    plan the transport from test (target) to
                                    production (current) offline: backup,
                                    updates, installs, roles, groups and
                                    their roles, verification, with the
                                    commands; exit 0 nothing to do, 1 a
                                    plan, 2 wrong usage or an invalid file,
                                    3 blocked (no plan)
  vos stand apply [--with-departments] <target.json>
                                    show the plan of the core from its own
                                    stand to the target and apply it: roles
                                    at once, modules with a backup of every
                                    module, then one update after the other;
                                    needs core.transport.apply and a
                                    confirmation in the browser next to the
                                    web terminal; groups, departments and
                                    bindings it shows with how many people
                                    they affect, but cannot apply yet
                                    (docs/stand.md); exit 0 done or nothing
                                    to do, 1 failed, 2 wrong usage or an
                                    invalid file, 3 refused, 130 Ctrl-C (it
                                    continues)
    --with-departments              also transport departments and fee
                                    types (off by default: many clubs
                                    maintain them in production)

  vos system health [--refresh] [--json]
                                    the state of the server as on
                                    Administration → System: backup,
                                    certificates, disk space, modules,
                                    core update, and the error list since
                                    the last start of the core; needs
                                    core.system.read; --refresh checks
                                    again (at most once a minute); exit 0
                                    ok, 1 a warning or an error

  vos export members|roles|role-assignments|departments|
        department-memberships|groups|group-members|calendar|
        <module>.<kind>
        [--format xlsx|csv|json|vcard|ics] [--columns a,b] [--out <file>]
        [--status active|left|all] [--sep ','|';'|tab] [--lang de|en]
                                    download club data like the export in the
                                    browser: CSV by default, the preselected
                                    columns without --columns, to stdout
                                    without --out (XLSX only with --out);
                                    --lang is the language of the texts
                                    (calendar, groups) or, with de, of the
                                    column headers in CSV and XLSX (members);
                                    --out never overwrites and makes the file
                                    readable for its owner only

  vos import members --file <file> [--sep ','|';'|tab] [--sheet N]
        [--map field=Column]... [--joined-on YYYY-MM-DD]
        [--fill-postal] [--fill-phone] [--row-date LINE=YYYY-MM-DD]...
        [--distinct LINE]... [--omit LINE]... [--enable field]...
        [--confirm-names N] [--dry-run]
                                    import a member list (CSV, or sheet N
                                    of an XLSX or ODS file, the first
                                    without --sheet) like the import in the
                                    browser: shows the mapping,
                                    a summary, the changed fields and the
                                    errors by line (never cell contents) on
                                    stderr, then imports if there are none;
                                    rows with the id of a member change it;
                                    --map sets the column of a field
                                    (given_name, family_name, joined_on,
                                    left_on, status, department, fee_type,
                                    member_number, email, phone, street,
                                    postal_code, city, country, id) instead
                                    of the suggestion, field= removes it;
                                    --joined-on is the joining date of rows
                                    without one; --fill-postal and
                                    --fill-phone add leading zeros a
                                    spreadsheet dropped; --row-date gives a
                                    duplicate row its own date, --distinct
                                    takes it as another person (give it for
                                    every row of that name and date), --omit
                                    leaves it out; --confirm-names creates N
                                    new members although their names are in
                                    the member list; --dry-run stops after
                                    the preview, so start with it; details the
                                    club has turned off stop the import:
                                    --enable turns one on with it (only with
                                    the right to change the club's data),
                                    --map field= leaves it out

Every command except version, module, stand diff and stand plan takes
--url (or VOS_URL), default http://127.0.0.1:8300. http:// works only for
loopback addresses. The session is saved in the user's config directory
(vereinos/session.json) and lasts at most 12 hours. Changes to roles, erasing
a member, exports, imports and club mail need a confirmation from the last
10 minutes; vos asks for a code of the authenticator app when the core wants
one.

In the web terminal, vos-supervisor list, status <id> and backup list show
the modules and their backups; start, stop and backup create ask for a
confirmation in the browser next to the terminal (vos-supervisor help).

Exit codes: 0 success, 1 error from the core or the network, 2 wrong usage;
vos stand diff, plan and apply and vos system health as above.
`

func main() {
	// Ctrl+C cancels a request, so an export can remove its partial file.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := runArgv(ctx, os.Args, os.Stdin, os.Stdout, os.Stderr, os.Getenv)
	stop()
	os.Exit(code)
}

// cli holds what a command needs from its surroundings.
type cli struct {
	ctx    context.Context
	in     *bufio.Reader
	stdout io.Writer
	stderr io.Writer
	getenv func(string) string
}

// commands are the first words vos knows; after one of them, -h or --help
// as the only further argument shows the usage like the flag -h does.
var commands = []string{"version", "module", "login", "logout", "account", "members", "roles", "groups", "departments", "mail", "stand", "system", "export", "import"}

// withSubcommand are the commands that need a subcommand.
var withSubcommand = []string{"module", "account", "members", "roles", "groups", "departments", "mail", "stand", "system"}

func isFlagHelp(arg string) bool { return arg == "-h" || arg == "--help" }

// runArgv runs the commands of vos, or under the name vos-supervisor
// (a symlink in the image of the web terminal) those of supervisor.go.
func runArgv(ctx context.Context, argv []string, stdin io.Reader, stdout, stderr io.Writer, env func(string) string) int {
	if len(argv) > 0 && filepath.Base(argv[0]) == supervisorName {
		return runSupervisor(ctx, argv[1:], stdin, stdout, stderr, env)
	}
	return runContext(ctx, argv[min(len(argv), 1):], stdin, stdout, stderr, env)
}

// run follows the rule shared with vos-core and vos-supervisor: -h, --help
// or help as the only argument shows the usage with exit 0, and so does -h
// or --help right after a command (vos members --help). A bare help after a
// command is not caught: there it may be an argument. An unknown command
// prints `vos: unknown command "<x>"` and the usage on stderr, exit 2; a
// command without its subcommand prints `vos: missing subcommand for "<x>"`.
// The top-level help goes to stdout, the help after a command to stderr
// like that of the flags.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer, env func(string) string) int {
	return runContext(context.Background(), args, stdin, stdout, stderr, env)
}

// runContext is run whose requests end with ctx.
func runContext(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, env func(string) string) int {
	c := &cli{ctx: ctx, in: bufio.NewReader(stdin), stdout: stdout, stderr: stderr, getenv: env}
	var err error
	switch {
	case len(args) == 1 && (args[0] == "version" || args[0] == "--version"):
		fmt.Fprintln(stdout, version.Version)
		return 0
	case len(args) == 1 && (args[0] == "help" || isFlagHelp(args[0])):
		fmt.Fprint(stdout, usage)
		return 0
	case len(args) == 2 && isFlagHelp(args[1]) && slices.Contains(commands, args[0]):
		err = flag.ErrHelp
	case len(args) == 1 && slices.Contains(withSubcommand, args[0]):
		err = &usageError{msg: fmt.Sprintf("missing subcommand for %q", args[0]), withUsage: true}
	case len(args) == 2 && args[0] == "module" && args[1] == "validate":
		err = &usageError{msg: `missing file for "module validate"`, withUsage: true}
	case len(args) >= 3 && args[0] == "module" && args[1] == "validate":
		return validateModules(args[2:], stdout, stderr)
	case len(args) >= 1 && args[0] == "login":
		err = c.login(args[1:])
	case len(args) >= 1 && args[0] == "logout":
		err = c.logout(args[1:])
	case len(args) >= 2 && args[0] == "account":
		err = c.account(args[1], args[2:])
	case len(args) >= 2 && args[0] == "members":
		err = c.members(args[1], args[2:])
	case len(args) >= 2 && args[0] == "roles":
		err = c.roles(args[1], args[2:])
	case len(args) >= 2 && args[0] == "groups":
		err = c.groups(args[1], args[2:])
	case len(args) >= 2 && args[0] == "departments":
		err = c.departments(args[1], args[2:])
	case len(args) >= 2 && args[0] == "mail":
		err = c.mail(args[1], args[2:])
	case len(args) >= 2 && args[0] == "stand":
		err = c.stand(args[1], args[2:])
	case len(args) >= 2 && args[0] == "system":
		err = c.system(args[1], args[2:])
	case len(args) >= 1 && args[0] == "export":
		err = c.export(args[1:])
	case len(args) >= 1 && args[0] == "import":
		err = c.importMembers(args[1:])
	case len(args) == 0:
		fmt.Fprint(stderr, usage)
		return 2
	default:
		err = unknownCommand(strings.Join(args[:min(len(args), 2)], " "))
	}
	return exitCode(err, "vos", usage, stderr)
}

// exitCode reports err of program prog with its usage on stderr and
// returns the exit code: 0 success or help, 1 an error of the core or the
// network, 2 wrong usage.
func exitCode(err error, prog, usage string, stderr io.Writer) int {
	var ue *usageError
	var es exitStatus
	var ie *interruptedError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &ie):
		fmt.Fprintf(stderr, "%s: %s\n", prog, ie.msg)
		return 130
	case errors.Is(err, errDifferent):
		return 1
	case errors.As(err, &es):
		return int(es)
	case errors.Is(err, flag.ErrHelp):
		fmt.Fprint(stderr, usage)
		return 0
	case errors.As(err, &ue) && ue.withUsage:
		fmt.Fprintf(stderr, "%s: %s\n\n%s", prog, ue.msg, usage)
		return 2
	case errors.As(err, &ue):
		fmt.Fprintf(stderr, "%s: %s\nRun %s without arguments for help.\n", prog, ue.msg, prog)
		return 2
	default:
		fmt.Fprintf(stderr, "%s: %s\n", prog, describe(err))
		return 1
	}
}

func validateModules(paths []string, stdout, stderr io.Writer) int {
	failed := 0
	for _, path := range paths {
		if _, err := manifest.Load(path); err != nil {
			fmt.Fprintf(stderr, "✗ %s\n%v\n", path, err)
			failed++
			continue
		}
		fmt.Fprintf(stdout, "✓ %s\n", path)
	}
	if failed > 0 {
		return 1
	}
	return 0
}

// flags returns a flag set for a command with the common --url flag.
func flags(name string) (*flag.FlagSet, *string) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs, fs.String("url", "", "address of the core")
}

// parse parses args and allows flags after positional arguments, as in
// `vos members leave <id> --on 2026-12-31`. It returns the positional
// arguments.
func parse(fs *flag.FlagSet, args []string, want int) ([]string, error) {
	return parseRange(fs, args, want, want)
}

// parseRange is parse for minArgs to maxArgs positional arguments.
func parseRange(fs *flag.FlagSet, args []string, minArgs, maxArgs int) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, err
			}
			return nil, usagef("%s: %v", fs.Name(), err)
		}
		args = fs.Args()
		if len(args) == 0 {
			break
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
	switch {
	case minArgs == maxArgs && len(pos) != minArgs:
		return nil, usagef("%s: want %d argument(s), got %d", fs.Name(), minArgs, len(pos))
	case len(pos) < minArgs || len(pos) > maxArgs:
		return nil, usagef("%s: want %d to %d argument(s), got %d", fs.Name(), minArgs, maxArgs, len(pos))
	}
	return pos, nil
}

// address returns the core's address from --url or VOS_URL, and whether
// one of them was given.
func (c *cli) address(flagURL string) (string, bool, error) {
	raw, explicit := flagURL, true
	if raw == "" {
		raw = c.getenv("VOS_URL")
	}
	if raw == "" {
		raw, explicit = defaultURL, false
	}
	base, err := baseURL(raw)
	return base, explicit, err
}

// errNoInput is stdin at its end when vos asks for a line.
var errNoInput = errors.New("no input on stdin")

// readLine reads one line from stdin without the line break.
func (c *cli) readLine() (string, error) {
	line, err := c.in.ReadString('\n')
	if err != nil && !(errors.Is(err, io.EOF) && line != "") {
		if errors.Is(err, io.EOF) {
			return "", errNoInput
		}
		return "", err
	}
	return strings.TrimSpace(line), nil
}

// withReauth runs call. If the core wants a fresh confirmation, it asks
// for a code of the authenticator app, confirms the session with it and
// runs call exactly once more. Accounts without an app have to sign in
// again with a new code from the browser, which carries a fresh
// confirmation.
func (c *cli) withReauth(cl *client, call func() error) error {
	err := call()
	if !isAPIError(err, 403, "reauth_required") {
		return err
	}
	var st struct {
		Authenticated bool `json:"authenticated"`
		Account       *struct {
			Factors *struct {
				TOTP bool `json:"totp"`
			} `json:"factors"`
		} `json:"account"`
	}
	if err := cl.do(c.ctx, "GET", "/api/v1/auth/status", nil, &st); err != nil {
		return err
	}
	if !st.Authenticated {
		return &apiError{status: 401, code: "unauthenticated"}
	}
	if st.Account == nil || st.Account.Factors == nil || !st.Account.Factors.TOTP {
		return errors.New("this command needs a fresh confirmation. To give it without an authenticator app:\n" +
			"  1. In the browser, create a sign-in code (Security → Command line).\n" +
			"  2. Run vos login with it, then the command again.")
	}
	fmt.Fprint(c.stderr, "This command needs a fresh confirmation.\nCode from the authenticator app: ")
	code, err := c.readLine()
	fmt.Fprintln(c.stderr)
	if err != nil {
		return err
	}
	if code == "" {
		return errors.New("no code entered; nothing was done")
	}
	if err := cl.do(c.ctx, "POST", "/api/v1/auth/reauth/totp", map[string]string{"code": code}, nil); err != nil {
		return err
	}
	return call()
}
