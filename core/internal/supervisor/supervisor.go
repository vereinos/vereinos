// Package supervisor installs and starts modules as hardened containers,
// one Docker Compose project per module. It is the only part of VereinOS
// that talks to Docker (docs/architektur.md, section 2) and keeps its state
// in its own directory, never in the core database.
package supervisor

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"vereinos.org/vereinos/core/internal/backup"
	"vereinos.org/vereinos/core/internal/manifest"
)

const (
	exitOK      = 0
	exitRuntime = 1
	exitUsage   = 2

	// DefaultDir is the state directory unless --dir or VOS_SUPERVISOR_DIR say otherwise.
	DefaultDir = "/var/lib/vereinos-supervisor"

	defaultWait = 30 * time.Second
	defaultPoll = 500 * time.Millisecond
)

const usage = `vos-supervisor – runs VereinOS modules as containers

  vos-supervisor install --manifest <module.json> [--digest sha256:…]
                         [--no-pull] [--allow-rootful] [--ingress-dir <dir>]
                         [--dev-relay-port <port>] [--relay-binary <file>]
                         [--dir <dir>]
  vos-supervisor install --catalog-id <id> [--publisher <name>] [--catalog <dir>]
                         [--signers <file>] [--publisher-signers <file>]
                         [--no-pull] …
      Pulls the module's image, pins it to its digest, writes a hardened
      Compose file and starts the container. A module with database
      "postgres" also gets its own PostgreSQL container and credentials. A
      module with a surface (ingress) also gets its relay, which makes it
      reachable at <ingress-dir>/<id>/http.sock. With --catalog-id the
      manifest comes from the catalog and the image is pulled by the
      digest in its image.json, never by the tag. A module of another
      publisher than VereinOS installs only with --publisher <name>.
  vos-supervisor update <id> [--catalog <dir>] [--signers <file>] [--publisher-signers <file>]
                        [--no-pull] [--allow-rootful]
                        [--recipients <file>] [--out-dir <dir>] [--dir <dir>]
  vos-supervisor update <id> --rollback [--yes] [--abandon-snapshot --yes] [--dir <dir>]
      Brings the module to the version of the catalog: pulls its image by
      digest, backs up its database (encrypted, like backup create) and
      keeps a local snapshot of it, keeps the old files in
      modules/<id>/previous/, starts the new version and checks that it
      keeps running. If not, the old version comes back with the data of
      the snapshot. Without a usable snapshot a module with a database
      stays stopped, and start, update and backup create refuse it until
      backup restore restored the backup named.
      Only name and resources may change; new permissions, ingress, egress
      or database are refused. Only the catalog of the publisher the
      module was installed from may update it (else publisher_differs).
      --rollback finishes an interrupted update. If putting back the
      snapshot of a sqlite module keeps failing, --abandon-snapshot --yes
      deletes it instead; the module then waits for backup restore.
      A succeeded update keeps previous/ and the snapshot for 7 days:
      until then --rollback --yes takes it back to the old version with
      the data from before the update (later changes are lost).
  vos-supervisor list [--dir <dir>]
      Shows the installed modules and the state of their containers.
  vos-supervisor serve --socket <path> [--socket-group <group>] [--dir <dir>]
                       [--catalog <dir>] [--signers <file>] [--publisher-signers <file>]
                       [--no-pull] [--allow-rootful] [--allow-unverified-peer] [--dev-relay-ports <base>]
                       [--relay-binary <file>]
      Answers vos-core on a unix socket (never TCP): the state and resource
      usage of the installed modules, the module catalog (with the modules
      of other publishers in --publisher-signers), and jobs, one at a
      time: install a module of the catalog, bound to version, manifest
      and publisher; remove, start, stop or back up one (backup also all,
      with the defaults of backup create). At most 2 terminals: throwaway
      containers with a shell and vos, without network (/bin/busybox from
      busybox-static). Only the own
      user and the --socket-group may connect (SO_PEERCRED on Linux).
      Stops on SIGTERM, cancels a running job, removes the socket.
  vos-supervisor stop <id> [--dir <dir>]
      Stops the module's container; it stays stopped until start.
  vos-supervisor start <id> [--dir <dir>]
      Starts a stopped module again.
  vos-supervisor remove <id> [--purge] [--yes] [--ingress-dir <dir>] [--dir <dir>]
      Removes the module's containers, networks, state, the socket of its
      relay and its client secret. Its data volume (or database and
      credentials) is kept, so installing the module again finds the data,
      unless --purge deletes it too.
  vos-supervisor catalog import <file> [--signers <file>] [--publisher-signers <file>] [--dir <dir>]
      Checks the signed module catalog <file> and its signature <file>.sig.
      A catalog of vereinos is checked against --signers (principal
      release@vereinos, namespace vereinos-catalog) and kept in
      <dir>/catalog/, one of another publisher <p> against
      --publisher-signers (principal <p>, namespace vereinos-catalog-<p>)
      and kept in <dir>/catalogs/<p>/. A catalog not issued after the one
      of the same publisher imported before is refused. Its modules count
      next to those of the package: a newer version wins; vereinos goes
      before other publishers.
  vos-supervisor catalog show [<publisher>] [--signers <file>] [--publisher-signers <file>] [--dir <dir>]
      Checks the imported signed catalogs again and shows their modules.
  vos-supervisor backup create <id>|--all [--out-dir <dir>] [--keep-days N]
                        [--recipients <file>] [--dir <dir>]
      Dumps the PostgreSQL database of the module (pg_dump in its db
      container), encrypts it to the keys in the recipients file and
      deletes its backups older than N days (default 14; the 3 newest
      stay). Prints the path of the new file. --all does this for every
      installed module with database "postgres", one after the other;
      a module whose db is stopped is skipped, a failure does not stop
      the others.
  vos-supervisor backup verify <file> [--identity <file>|-]
      Checks the .sha256 file; with the identity the whole backup.
  vos-supervisor backup restore <file> --identity <file>|- [--yes] [--dir <dir>]
      Replaces the module's database with the backup. The module must be
      installed, in the version of the backup or a newer one.
  vos-supervisor compose refresh <id>|--all [--dir <dir>]
      Writes the module's Compose file anew as this version writes it, so
      it gets the current container settings (hardening) without an
      update; image, data and secrets stay. A running module is brought
      to it with compose up, which recreates only changed containers, and
      must keep running, else the previous file comes back. A stopped one
      gets it at its next start. Refused while an update of the module is
      unfinished. --all does this for every installed module, one after
      the other; a failure does not stop the others.
  vos-supervisor relay --listen <socket>|--listen-tcp <addr> --to <host>:<port>
                       [--core-listen <addr> --core-to <socket>|--core-to-tcp <addr>]
      Internal: what the relay container of a module runs. Passes the
      connections of the socket on to the module, and those of the module
      to the core.
  vos-supervisor terminal-agent
      Internal: what the container of a terminal runs. Serves one session
      of a shell on /run/vos-terminal/pty.sock.

Flags:
  --manifest <file>  the module manifest (module.json) to install
  --catalog-id <id>  install: the module of the catalog to install
  --publisher <name> install --catalog-id: the publisher of the module, needed
                     for one not published by VereinOS
  --digest sha256:…  refuse the image unless it has exactly this digest
  --no-pull          use the image already present locally, do not pull
                     (serve: for every job)
  --allow-rootful    accept a Docker daemon running as root (development
                     only; serve: for every job)
  --purge            remove: also delete the module's data, irrevocably
  --yes              remove --purge, backup restore: do not ask for confirmation
  --out-dir <dir>    backup, update: directory of the backups (or VOS_BACKUP_DIR),
                     default /var/backups/vereinos/modules; mode 0700
  --all              backup create: every installed module with database
                     "postgres" instead of one <id>; compose refresh:
                     every installed module
  --keep-days N      backup create: delete backups older than N days
  --recipients <f>   backup create, update: public keys, default
                     /etc/vereinos/backup-recipients.txt
  --identity <f>|-   backup verify, restore: private key file, - for stdin
  --socket <path>    serve: absolute path of the socket; its directory must
                     belong to you and not be writable by group or others
  --socket-group <g> serve: group of the socket (mode 0660), e.g. the group
                     vos-core runs as; a name or the numeric group ID
  --catalog <dir>    serve, install --catalog-id, update: the module catalog,
                     <dir>/<id>/module.json and image.json, default
                     /usr/share/vereinos/catalog
  --signers <file>   serve, install --catalog-id, update, catalog: the trust
                     anchor of the signed catalog, default
                     /usr/share/vereinos/allowed_signers
  --publisher-signers <file>
                     serve, install --catalog-id, update, catalog: the trust
                     anchor of the catalogs of other publishers, default
                     /etc/vereinos/allowed_signers (without it there are none)
  --rollback         update: go back to the version before an interrupted
                     update, or before one that succeeded within 7 days
  --abandon-snapshot update --rollback, sqlite only: delete the snapshot
                     instead of putting it back; the module then needs the
                     backup from before the update (and its identity)
  --yes              update --abandon-snapshot, or --rollback of a succeeded
                     update: confirm it
  --ingress-dir <d>  install, remove: directory of the relay sockets, default
                     /run/vereinos-supervisor/ingress (serve: next to its
                     socket); its parent must exist
  --allow-unverified-peer
                     serve: accept jobs on systems without SO_PEERCRED
                     (not Linux), development only
  --dev-relay-ports <base>
                     serve, with --allow-rootful, development only (Docker
                     Desktop): the relays use TCP; the core gives each
                     module a port <base>+2k (k < 100), published on
                     127.0.0.1, and listens on the next one
  --dev-relay-port <port>
                     install: the same for one module, on <port>
  --relay-binary <f> install, serve, with --allow-rootful, development only:
                     the static Linux build of vos-supervisor the relay
                     runs (GOOS=linux CGO_ENABLED=0 go build)
  --dir <dir>        state directory (or VOS_SUPERVISOR_DIR), default
                     /var/lib/vereinos-supervisor; must belong to you, mode 0700

Docker is called through the docker CLI; DOCKER_HOST selects the daemon
(e.g. the rootless socket). See docs/supervisor.md.

Exit codes: 0 success, 1 Docker or runtime error, 2 wrong usage, invalid
manifest or configuration, no matching identity, invalid or older signed
catalog, 3 damaged backup.
`

// Env is what a command needs from its surroundings.
type Env struct {
	Docker Docker
	Stdout io.Writer
	Stderr io.Writer
	// Stdin answers the confirmation of remove --purge; Interactive says
	// whether it is a terminal. Without a terminal, --purge needs --yes.
	Stdin       io.Reader
	Interactive bool
	Getenv      func(string) string
	Now         func() time.Time
	// WaitTimeout is how long install waits for the container to run;
	// zero means 30 seconds. PollInterval is the pause between checks.
	WaitTimeout  time.Duration
	PollInterval time.Duration
	// Executable returns the path of the own binary, which install imports
	// as the relay image; nil means os.Executable.
	Executable func() (string, error)
	// SettleTime is how long update watches the new version after it runs
	// before it counts as started; zero means 10 seconds.
	SettleTime time.Duration
}

// usageError marks a wrong call, an invalid manifest or configuration (exit 2).
type usageError struct{ msg string }

func (e *usageError) Error() string { return e.msg }

func usagef(format string, args ...any) error {
	return &usageError{msg: fmt.Sprintf(format, args...)}
}

// commands are the subcommands of vos-supervisor.
var commands = []string{"install", "update", "list", "serve", "stop", "start", "remove", "catalog", "backup", "compose", "relay", "terminal-agent"}

func isFlagHelp(arg string) bool { return arg == "-h" || arg == "--help" }

// Main runs one vos-supervisor command and returns the exit code. It follows
// the rule shared with vos-core and vos: -h, --help or help as the only
// argument, and -h or --help right after a command (install --help), show
// the usage on stderr with exit 0. A bare help after a command is the
// argument it reads as: stop help stops the module with the id help. An
// unknown command prints `vos-supervisor: unknown command "<x>"` and the
// usage, exit 2.
func Main(ctx context.Context, args []string, env Env) int {
	if env.Getenv == nil {
		env.Getenv = os.Getenv
	}
	if env.Now == nil {
		env.Now = time.Now
	}
	log := slog.New(slog.NewTextHandler(env.Stderr, nil))
	var err error
	switch {
	case len(args) == 1 && (args[0] == "help" || isFlagHelp(args[0])),
		len(args) == 2 && isFlagHelp(args[1]) && slices.Contains(commands, args[0]):
		err = flag.ErrHelp
	case len(args) >= 1 && args[0] == "install":
		err = install(ctx, args[1:], env, log)
	case len(args) >= 1 && args[0] == "update":
		err = update(ctx, args[1:], env, log)
	case len(args) >= 1 && args[0] == "list":
		err = list(ctx, args[1:], env, log)
	case len(args) >= 1 && args[0] == "serve":
		err = serve(ctx, args[1:], env, log)
	case len(args) >= 1 && args[0] == "stop":
		err = stop(ctx, args[1:], env, log)
	case len(args) >= 1 && args[0] == "start":
		err = start(ctx, args[1:], env, log)
	case len(args) >= 1 && args[0] == "remove":
		err = remove(ctx, args[1:], env, log)
	case len(args) >= 1 && args[0] == "catalog":
		err = catalogCmd(args[1:], env, log)
	case len(args) >= 1 && args[0] == "backup":
		err = backupCmd(ctx, args[1:], env, log)
	case len(args) >= 1 && args[0] == "compose":
		err = composeCmd(ctx, args[1:], env, log)
	case len(args) >= 1 && args[0] == "relay":
		err = relay(ctx, args[1:], env, log)
	case len(args) >= 1 && args[0] == "terminal-agent":
		err = terminalAgent(ctx, args[1:], env, log)
	case len(args) == 0:
		fmt.Fprint(env.Stderr, usage)
		return exitUsage
	default:
		fmt.Fprintf(env.Stderr, "vos-supervisor: unknown command %q\n\n%s", args[0], usage)
		return exitUsage
	}
	var ue *usageError
	switch {
	case err == nil:
		return exitOK
	case errors.Is(err, flag.ErrHelp):
		fmt.Fprint(env.Stderr, usage)
		return exitOK
	case errors.Is(err, backup.ErrCorrupt):
		fmt.Fprintf(env.Stderr, "vos-supervisor: %s\n", err)
		return exitCorrupt
	case errors.As(err, &ue):
		fmt.Fprintf(env.Stderr, "vos-supervisor: %s\n", err)
		return exitUsage
	default:
		fmt.Fprintf(env.Stderr, "vos-supervisor: %s\n", err)
		return exitRuntime
	}
}

func newFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func parseFlags(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return usagef("%s: %v", fs.Name(), err)
	}
	if fs.NArg() > 0 {
		return usagef("%s: unexpected argument %q", fs.Name(), fs.Arg(0))
	}
	return nil
}

func stateDir(flagDir string, env Env) (string, error) {
	dir := flagDir
	if dir == "" {
		dir = env.Getenv("VOS_SUPERVISOR_DIR")
	}
	if dir == "" {
		dir = DefaultDir
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", usagef("--dir %q: %v", dir, err)
	}
	return abs, nil
}

type installOptions struct {
	// manifest is the path of module.json, only for the sign-in hint.
	manifest     string
	digest       string
	noPull       bool
	allowRootful bool
	dir          string
	// ingressDir is <ingress_dir> (absolute): the relay of a module with
	// ingress gets <ingressDir>/<id>.
	ingressDir string
	// signIn is set by serve when the core set up sign-in; never by the CLI.
	signIn *SignIn
	// dataKey is the data key the core derived for a module with
	// "data_key": true; never set by the CLI.
	dataKey []byte
	// relayPort is h of the relay over TCP (development), 0 for the
	// sockets in ingressDir.
	relayPort int
	// fromCatalog: the manifest comes from the catalog (serve, install
	// --catalog-id), whose image.json is imagePin; nil without one.
	fromCatalog bool
	imagePin    *imagePin
	// ownCatalog: see the function ownCatalog; never set by serve.
	ownCatalog bool
	// publisher is the publisher of the catalog entry; "" for vereinos
	// and for --manifest.
	publisher string
}

func install(ctx context.Context, args []string, env Env, log *slog.Logger) error {
	var o installOptions
	fs := newFlags("install")
	fs.StringVar(&o.manifest, "manifest", "", "path of the module manifest (module.json)")
	catalogID := fs.String("catalog-id", "", "install this module of the catalog")
	catalogDir := fs.String("catalog", DefaultCatalog, "directory of the module catalog (with --catalog-id)")
	signers := signerFlags(fs)
	publisher := fs.String("publisher", "", "with --catalog-id: the publisher of the module, if not vereinos")
	fs.StringVar(&o.digest, "digest", "", "expected image digest (sha256:…)")
	fs.BoolVar(&o.noPull, "no-pull", false, "use the local image, do not pull")
	fs.BoolVar(&o.allowRootful, "allow-rootful", false, "accept a Docker daemon running as root (development only)")
	fs.StringVar(&o.dir, "dir", "", "state directory")
	fs.StringVar(&o.ingressDir, "ingress-dir", DefaultIngressDir, "directory of the relay sockets")
	fs.IntVar(&o.relayPort, "dev-relay-port", 0, "the relay listens on 127.0.0.1:<port> instead of a socket (development only)")
	relayBinary := fs.String("relay-binary", "", "static Linux binary for the relay instead of the own one (development only)")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	switch {
	case o.manifest == "" && *catalogID == "":
		return usagef("install: --manifest <module.json> or --catalog-id <id> is required")
	case o.manifest != "" && *catalogID != "":
		return usagef("install: either --manifest or --catalog-id, not both")
	case *catalogID != "" && o.digest != "":
		return usagef("install: --digest is for --manifest; a module of the catalog is pinned by its image.json")
	case *catalogID != "" && !manifest.ValidID(*catalogID):
		return usagef("install: --catalog-id %q is not a module ID", *catalogID)
	case *publisher != "" && *catalogID == "":
		return usagef("install: --publisher is for --catalog-id")
	case *publisher != "" && *publisher != catalogPublisher && !validPublisher(*publisher):
		return usagef("install: --publisher %q is not vereinos or the name of a publisher", *publisher)
	}
	if (o.relayPort != 0 || *relayBinary != "") && !o.allowRootful {
		return usagef("install: --dev-relay-port and --relay-binary are for development only and need --allow-rootful")
	}
	if o.relayPort != 0 && !relayPortOK(o.relayPort) {
		return usagef("install: --dev-relay-port %d: a port from 1024 to 65534 expected (the core listens on the next one)", o.relayPort)
	}
	if *relayBinary != "" {
		if err := useRelayBinary(&env, *relayBinary); err != nil {
			return err
		}
	}
	if o.relayPort != 0 || *relayBinary != "" {
		warnDevelopment(log, "dev_relay_port", o.relayPort, "relay_binary", *relayBinary != "")
	}
	if o.digest != "" && !digestPattern.MatchString(o.digest) {
		return usagef("install: --digest %q: sha256:<64 hex digits> expected", o.digest)
	}
	dir, err := stateDir(o.dir, env)
	if err != nil {
		return err
	}
	o.dir = dir
	if o.ingressDir, err = absDir("--ingress-dir", o.ingressDir); err != nil {
		return err
	}
	if *catalogID != "" {
		catalog, err := absDir("--catalog", *catalogDir)
		if err != nil {
			return err
		}
		entry, ok := findCatalog(readCatalog(newCatalogSource(catalog, dir, signers.vereinos, signers.publishers), log), *catalogID)
		if !ok {
			return usagef("install: module %s is not in the catalog %s (or its entry was left out, see the log)", *catalogID, catalog)
		}
		if err := checkPublisher(entry, *publisher); err != nil {
			return err
		}
		fmt.Fprintf(env.Stdout, "Module %s %s, publisher %s.\n", entry.m.ID, entry.m.Version, publisherLabel(entry.publisherName()))
		o.manifest, o.fromCatalog, o.imagePin, o.ownCatalog = entry.path, true, entry.pin, ownCatalog(*catalogDir, signers)
		if p := entry.publisherName(); p != catalogPublisher {
			o.publisher = p
		}
		return installFromManifest(ctx, env, log, entry.raw, o)
	}
	raw, err := os.ReadFile(o.manifest)
	if err != nil {
		return usagef("manifest %s: %v", o.manifest, err)
	}
	return installFromManifest(ctx, env, log, raw, o)
}

// checkPublisher checks that --publisher (flag, "" for none) names the
// publisher of the catalog entry: a module of another publisher installs
// only as a deliberate step.
func checkPublisher(entry catalogEntry, flag string) error {
	p := entry.publisherName()
	switch {
	case p == cmp.Or(flag, catalogPublisher):
		return nil
	case p == catalogPublisher:
		return usagef("install: module %s of the catalog is published by vereinos, not by %s; leave out --publisher. Nothing was installed", entry.m.ID, flag)
	case flag == "":
		return usagef("install: module %s of the catalog is published by %s, not by VereinOS. To install it anyway: --publisher %s. Nothing was installed", entry.m.ID, p, p)
	}
	return usagef("install: module %s of the catalog is published by %s, not by %s. Nothing was installed", entry.m.ID, p, flag)
}

// installFromManifest installs the module of the manifest raw into the
// state directory o.dir (absolute). install and the jobs of serve share it;
// serve takes raw only from its catalog.
func installFromManifest(ctx context.Context, env Env, log *slog.Logger, raw []byte, o installOptions) (err error) {
	dir := o.dir
	m, err := manifest.Parse(raw)
	if err != nil {
		return usagef("manifest %s: %v", o.manifest, err)
	}
	// Checked here, before the lock and Docker, and again in Compose.
	if err := checkDatabase(m); err != nil {
		return err
	}
	if o.fromCatalog && o.imagePin == nil && !o.noPull {
		return withCode(CodeNotPinned, usagef("module %s: the catalog has no image.json for it, so its image is not pinned to a digest and is not pulled. Only for development with a locally built image: --no-pull", m.ID))
	}
	var relayBin relayBinary
	switch {
	case m.Ingress != nil:
		if relayBin, err = checkRelayBinary(env); err != nil {
			return err
		}
	case o.signIn != nil:
		return usagef("module %s has no surface (ingress); sign-in cannot be set up for it", m.ID)
	case o.relayPort != 0:
		return usagef("module %s has no surface (ingress), so it has no relay; leave out --dev-relay-port", m.ID)
	}
	switch {
	case m.DataKey && o.dataKey == nil:
		return needsCore(m.ID)
	case !m.DataKey && o.dataKey != nil:
		return usagef("module %s asks for no data key (data_key); nothing was installed", m.ID)
	}

	if err := ensurePrivateDir(dir); err != nil {
		return err
	}
	unlock, err := lock(dir)
	if err != nil {
		return err
	}
	defer func() {
		if uerr := unlock(); uerr != nil {
			err = errors.Join(err, fmt.Errorf("remove lock: %w", uerr))
		}
	}()

	mdir := moduleDir(dir, m.ID)
	pg := m.Database == "postgres"
	dirs := []string{modulesDir(dir), mdir}
	sdir := moduleSecretsDir(dir, m.ID)
	if pg || o.signIn != nil || m.DataKey {
		dirs = append(dirs, secretsDir(dir), sdir)
	}
	for _, d := range dirs {
		if err := ensurePrivateDir(d); err != nil {
			return err
		}
	}
	var ing *Ingress
	switch {
	case m.Ingress != nil && o.relayPort != 0:
		// Over TCP the relay needs no socket directory.
		ing = &Ingress{Port: o.relayPort}
	case m.Ingress != nil:
		idir, err := ensureIngressDir(o.ingressDir, m.ID)
		if err != nil {
			return err
		}
		ing = &Ingress{Dir: idir}
	}
	prev, err := readState(mdir)
	if err != nil {
		return err
	}
	if err := refuseWhileUpdating(dir, m.ID); err != nil {
		return err
	}
	want := cmp.Or(o.publisher, catalogPublisher)
	if prev != nil && prev.publisherName() != want {
		return withCode(CodePublisherDiffers, usagef("module %s is installed from publisher %s; installing it from %s would change the publisher, which needs vos-supervisor remove %s --purge first (this deletes the module's data)",
			m.ID, prev.publisherName(), want, m.ID))
	}
	// unmarked: a third party installs a module that has neither state.json
	// nor a publisher mark; data kept without a mark is checked below.
	unmarked := false
	if prev == nil {
		kept, err := readPublisherMark(dir, m.ID)
		if err != nil {
			return err
		}
		if kept != "" && kept != want {
			return keptDataDiffers(m.ID, kept, want)
		}
		unmarked = kept == "" && want != catalogPublisher
	}
	if prev != nil && prev.Version != m.Version {
		return withCode(CodeUpdateNotSupported, usagef("module %s: version %s is installed; installing %s would be an update, which install does not do: vos-supervisor update %s", m.ID, prev.Version, m.Version, m.ID))
	}
	var keys *DataKeyFiles
	if m.DataKey {
		// Before Docker: a key that differs stops the install before any change.
		if err := writeDataKey(dir, m.ID, o.dataKey); err != nil {
			return err
		}
		if err := ensureRestoredAt(dir, m.ID); err != nil {
			return err
		}
		keys = dataKeyFiles(dir, m.ID)
	}

	info, err := env.Docker.Info(ctx)
	if err != nil {
		return withCode(CodeDockerUnavailable, fmt.Errorf("%w\nIs Docker installed and running? DOCKER_HOST selects the daemon, e.g. the rootless socket (docs/supervisor.md)", err))
	}
	if !info.Rootless() {
		if !o.allowRootful {
			return withCode(CodeRootful, usagef("the Docker daemon runs as root; the supervisor needs rootless Docker (docs/supervisor.md). For development only: --allow-rootful"))
		}
		log.Warn("Docker daemon runs as root; allowed by --allow-rootful, use this only for development")
	}

	if unmarked {
		legacy, err := hasUnmarkedData(ctx, env.Docker, dir, m.ID)
		if err != nil {
			return err
		}
		// Before 20b-iii-a only vereinos installed modules, and remove did
		// not mark the data it kept.
		if legacy {
			return keptDataDiffers(m.ID, catalogPublisher, want)
		}
	}

	want, byDigest := o.digest, false
	if o.imagePin != nil {
		want, byDigest = o.imagePin.Digest, true
	}
	pinnedRef, digest, err := fetchImage(ctx, env, log, m, want, byDigest, o.noPull)
	if err != nil {
		return err
	}
	if prev != nil && prev.Digest != digest {
		return withCode(CodeUpdateNotSupported, usagef("module %s %s is installed with image %s, but the image now has digest %s; a changed image is an update, which install does not do: vos-supervisor update %s", m.ID, m.Version, prev.Digest, digest, m.ID))
	}

	existing, err := checkOwnership(ctx, env.Docker, m, o.relayPort != 0)
	if err != nil {
		return err
	}
	if unmarked {
		// Data this attempt creates stays with the publisher if it fails;
		// a successful install removes the mark again.
		if err := writePublisherMark(dir, m.ID, cmp.Or(o.publisher, catalogPublisher)); err != nil {
			return err
		}
	}
	var db DBFiles
	if pg {
		if db, err = preparePostgres(ctx, env, log, dir, m.ID, o.noPull, existing[dockerObject{kindVolume, DBVolume(m.ID)}]); err != nil {
			return err
		}
	}

	if ing != nil {
		if ing.RelayImage, err = relayImage(ctx, env.Docker, relayBin, log); err != nil {
			return err
		}
		if ing.SignIn, err = writeSignIn(dir, m.ID, o.signIn); err != nil {
			return err
		}
	}

	compose, err := Compose(m, pinnedRef, db, ing, keys)
	if err != nil {
		return err
	}
	if prev != nil && prev.Origin != o.origin() && o.origin() != OriginCatalog {
		// The manifest changes now, state.json only once the module runs: a
		// failure in between must not leave the better origin of before.
		lower := *prev
		lower.Origin = o.origin()
		if err := writeState(mdir, lower); err != nil {
			return err
		}
	}
	if err := writeFileAtomic(manifestPath(dir, m.ID), raw); err != nil {
		return err
	}
	file := composePath(dir, m.ID)
	if err := writeFileAtomic(file, compose); err != nil {
		return err
	}
	if m.Egress {
		log.Warn("module may connect to the internet (egress: true)", "module", m.ID)
	}

	project := Project(m.ID)
	log.Info("starting module", "module", m.ID, "version", m.Version, "image", pinnedRef)
	if err := env.Docker.ComposeUp(ctx, project, file); err != nil {
		return err
	}
	if err := waitRunning(ctx, env, project, file, m.ID, pg, ing != nil); err != nil {
		return withCode(CodeStartTimeout, fmt.Errorf("%w; see docker compose -p %s -f %s logs", err, project, file))
	}

	st := State{ID: m.ID, Version: m.Version, Image: pinnedRef, Digest: digest, InstalledAt: env.Now().UTC().Truncate(time.Second), Ingress: ing != nil,
		Publisher: o.publisher, Origin: o.origin()}
	if pg {
		st.Database = m.Database
	}
	if prev != nil {
		st.InstalledAt = prev.InstalledAt
	}
	if err := writeState(mdir, st); err != nil {
		return err
	}
	// state.json binds the module to its publisher again.
	if err := removeSecretFile(dir, m.ID, publisherMarkName); err != nil {
		return err
	}
	log.Info("module running", "module", m.ID, "version", m.Version, "digest", digest, "publisher", st.publisherName(), "origin", st.Origin)
	fmt.Fprintf(env.Stdout, "Module %s %s is running.\n", m.ID, m.Version)
	if m.Ingress != nil && o.signIn == nil {
		upstream := "unix:" + filepath.Join(ing.Dir, RelaySocketName)
		if ing.Port != 0 {
			upstream = "http://127.0.0.1:" + strconv.Itoa(ing.Port)
		}
		log.Info("next step: register the module for sign-in and make its surface reachable in the core",
			"command", "vos-core oidc-client set --manifest "+cmp.Or(o.manifest, manifestPath(dir, m.ID))+" --redirect-uri /callback",
			"then", "vos-core ingress set "+m.ID+" --upstream "+upstream)
	}
	return nil
}

// writeSignIn writes the client secret of s for module id, or deletes an
// old one when s is nil (an install without the core). It returns what
// the Compose file needs.
func writeSignIn(dir, id string, s *SignIn) (*SignInFiles, error) {
	if s == nil {
		return nil, removeSignInSecret(dir, id)
	}
	rev, err := newRev()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(moduleSecretsDir(dir, id), oidcSecretName)
	// 0644 like db_password: the module reads the bind mount; the 0700
	// directory protects it on the host.
	if err := writeFileAtomicMode(path, []byte(s.ClientSecret), 0o644); err != nil {
		return nil, err
	}
	return &SignInFiles{ModuleURL: s.ModuleURL, Issuer: s.Issuer, SecretFile: path, Rev: rev}, nil
}

// absDir makes the directory of flag name absolute.
func absDir(name, dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", usagef("%s %q: %v", name, dir, err)
	}
	return abs, nil
}

// fetchImage pulls the image of module m (unless noPull) and returns the
// reference to start and its digest. With want (sha256:…) it refuses an
// image that does not have this digest (digest_mismatch); byDigest pulls
// <image>@<want> instead of the tag, so a moved tag changes nothing.
func fetchImage(ctx context.Context, env Env, log *slog.Logger, m *manifest.Manifest, want string, byDigest, noPull bool) (ref, digest string, err error) {
	src := m.Image + ":" + m.Version
	if byDigest {
		src = m.Image + "@" + want
	}
	if !noPull {
		log.Info("pulling image", "image", src)
		if err := env.Docker.Pull(ctx, src); err != nil {
			return "", "", withCode(pullCode(err), err)
		}
	}
	img, err := env.Docker.ImageInspect(ctx, src)
	if err != nil {
		return "", "", withCode(CodePullFailed, err)
	}
	if want != "" && hasRepoDigest(m.Image, img, want) {
		return m.Image + "@" + want, want, nil
	}
	ref, digest, err = pin(m.Image, img)
	if err != nil {
		return "", "", err
	}
	if want != "" && digest != want {
		return "", "", withCode(CodeDigestMismatch, usagef("image %s has digest %s, expected %s; it was not started", src, digest, want))
	}
	return ref, digest, nil
}

// hasRepoDigest reports whether img is known as repo@digest.
func hasRepoDigest(repo string, img Image, digest string) bool {
	want := normalizeRepo(repo)
	for _, rd := range img.RepoDigests {
		name, d, ok := strings.Cut(rd, "@")
		if ok && d == digest && normalizeRepo(name) == want {
			return true
		}
	}
	return false
}

// pin returns the reference to start (repo@sha256:… or, for an image built
// locally without a repo digest, its ID) and its digest.
func pin(repo string, img Image) (ref, digest string, err error) {
	want := normalizeRepo(repo)
	for _, rd := range img.RepoDigests {
		name, d, ok := strings.Cut(rd, "@")
		if ok && normalizeRepo(name) == want && digestPattern.MatchString(d) {
			return repo + "@" + d, d, nil
		}
	}
	if digestPattern.MatchString(img.ID) {
		return img.ID, img.ID, nil
	}
	return "", "", fmt.Errorf("image %s: neither a repo digest nor an image ID found", repo)
}

// normalizeRepo makes "busybox" and "docker.io/library/busybox" compare equal.
func normalizeRepo(name string) string {
	first, rest, ok := strings.Cut(name, "/")
	if !ok {
		return "docker.io/library/" + name
	}
	if !strings.ContainsAny(first, ".:") && first != "localhost" {
		return "docker.io/" + name
	}
	if first == "index.docker.io" {
		return "docker.io/" + rest
	}
	return name
}

// dockerObject is a network or volume a module's Compose file names.
type dockerObject struct{ kind, name string }

// moduleObjects lists the networks and volumes of module m; tcp adds the
// network of its relay over TCP (development).
func moduleObjects(m *manifest.Manifest, tcp bool) []dockerObject {
	objs := []dockerObject{{kindNetwork, Network(m.ID)}}
	if tcp {
		objs = append(objs, dockerObject{kindNetwork, RelayNetwork(m.ID)})
	}
	switch m.Database {
	case "sqlite":
		objs = append(objs, dockerObject{kindVolume, Volume(m.ID)})
	case "postgres":
		objs = append(objs, dockerObject{kindNetwork, DBNetwork(m.ID)}, dockerObject{kindVolume, DBVolume(m.ID)})
	}
	return objs
}

// keptDataDiffers refuses to hand data kept for publisher kept to want.
func keptDataDiffers(id, kept, want string) error {
	return withCode(CodePublisherDiffers, usagef("the kept data of module %s belongs to publisher %s; installing it from %s would hand that data over. To delete the data first: vos-supervisor remove %s --purge. Nothing was installed",
		id, kept, want, id))
}

// hasUnmarkedData reports whether module id has kept data without a
// publisher mark: database credentials in secrets/<id>, or its data or
// database volume.
func hasUnmarkedData(ctx context.Context, d Docker, dir, id string) (bool, error) {
	if creds, err := hasDBCredentials(dir, id); err != nil || creds {
		return creds, err
	}
	for _, name := range []string{Volume(id), DBVolume(id)} {
		_, exists, err := d.ComposeProject(ctx, kindVolume, name)
		if err != nil || exists {
			return exists, err
		}
	}
	return false, nil
}

// checkOwnership refuses (exit 2) a network or volume of module m that
// already exists but does not belong to its Compose project: Compose would
// only warn and use it, and the module would share it with whoever made
// it. It returns the objects that exist. tcp: see moduleObjects.
func checkOwnership(ctx context.Context, d Docker, m *manifest.Manifest, tcp bool) (map[dockerObject]bool, error) {
	want := Project(m.ID)
	existing := map[dockerObject]bool{}
	for _, o := range moduleObjects(m, tcp) {
		project, exists, err := d.ComposeProject(ctx, o.kind, o.name)
		if err != nil {
			return nil, err
		}
		if !exists {
			continue
		}
		if project != want {
			owner := "no Compose project"
			if project != "" {
				owner = "Compose project " + project
			}
			return nil, withCode(CodeForeignObject, usagef("module %s: the %s %s already exists, but belongs to %s, not to %s; nothing was changed. %s", m.ID, o.kind, o.name, owner, want, ownershipHint(o)))
		}
		existing[o] = true
	}
	return existing, nil
}

// ownershipHint tells how to clear a foreign network or volume. Docker cannot
// rename volumes, and a volume may hold data the admin wants to keep, so the
// hint for a volume points to copying before anything is deleted.
func ownershipHint(o dockerObject) string {
	if o.kind == kindVolume {
		return fmt.Sprintf("Docker cannot rename volumes. If it holds data you need, do not delete it yet: copy the data out first, see \"Fremdes Volume\" in docs/supervisor.md. If it is not needed, remove it with docker volume rm -- %s, then install again", o.name)
	}
	return fmt.Sprintf("If nothing uses it, remove it with docker network rm -- %s, then install again", o.name)
}

// preparePostgres gets everything the db service of module id needs before
// Compose starts it: the pinned PostgreSQL image, the credentials and the
// init script.
func preparePostgres(ctx context.Context, env Env, log *slog.Logger, dir, id string, noPull, volumeExists bool) (DBFiles, error) {
	if noPull {
		if _, err := env.Docker.ImageInspect(ctx, postgresPullRef); err != nil {
			return DBFiles{}, withCode(CodePullFailed, fmt.Errorf("%w\nWith --no-pull the PostgreSQL image must be present: docker pull %s", err, postgresPullRef))
		}
	} else {
		log.Info("pulling image", "image", postgresPullRef)
		if err := env.Docker.Pull(ctx, postgresPullRef); err != nil {
			return DBFiles{}, withCode(CodePullFailed, err)
		}
	}
	sdir := moduleSecretsDir(dir, id)
	if err := ensureCredentials(sdir, id, volumeExists); err != nil {
		return DBFiles{}, err
	}
	script := initScriptPath(dir, id)
	// 0644 like the credentials: the db container reads the bind mount.
	if err := writeFileAtomicMode(script, []byte(initScript), 0o644); err != nil {
		return DBFiles{}, err
	}
	return DBFiles{
		AdminPassword: filepath.Join(sdir, adminPasswordName),
		Password:      filepath.Join(sdir, passwordName),
		InitScript:    script,
	}, nil
}

// serviceState returns the state of service in cs, "not created" if it
// has no container.
func serviceState(cs []Container, service string) Container {
	for _, c := range cs {
		if c.Service == service {
			return c
		}
	}
	return Container{Service: service, State: "not created"}
}

// waitRunning waits until the module's container runs and, with withDB,
// its db container runs and is healthy, and with withRelay, its relay runs.
func waitRunning(ctx context.Context, env Env, project, file, id string, withDB, withRelay bool) error {
	timeout := orDefault(env.WaitTimeout, defaultWait)
	poll := orDefault(env.PollInterval, defaultPoll)
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	notCreated := Container{State: "not created"}
	mod, db, rel := notCreated, notCreated, notCreated
	for {
		cs, err := env.Docker.ComposePS(ctx, project, file)
		if err != nil && ctx.Err() == nil {
			return err
		}
		if err == nil {
			mod, db, rel = serviceState(cs, id), serviceState(cs, dbService), serviceState(cs, relayService)
			if mod.State == "running" && (!withDB || db.State == "running" && db.Health == "healthy") && (!withRelay || rel.State == "running") {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			if !withDB && !withRelay {
				return fmt.Errorf("container not running after %s (state: %s)", timeout, mod.State)
			}
			msg := fmt.Sprintf("containers not running after %s (module: %s", timeout, mod.State)
			if withDB {
				msg += ", db: " + describe(db)
			}
			if withRelay {
				msg += ", relay: " + rel.State
			}
			return errors.New(msg + ")")
		case <-time.After(poll):
		}
	}
}

// describe returns the state of c with its health, if it has one.
func describe(c Container) string {
	if c.Health != "" {
		return c.State + ", " + c.Health
	}
	return c.State
}

func list(ctx context.Context, args []string, env Env, log *slog.Logger) error {
	fs := newFlags("list")
	dirFlag := fs.String("dir", "", "state directory")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	dir, err := stateDir(*dirFlag, env)
	if err != nil {
		return err
	}
	mods, complete, err := collect(ctx, env.Docker, dir, false, env.Now(), log)
	if err != nil {
		return err
	}
	if len(mods) == 0 {
		fmt.Fprintln(env.Stdout, "no modules installed; install one with: vos-supervisor install --manifest <module.json>")
		return nil
	}
	tw := tabwriter.NewWriter(env.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tVERSION\tDIGEST\tSTATE")
	for _, m := range mods {
		state := m.State
		if m.Update == updateRestorePending {
			state = "restore pending"
		} else if m.Update != updateNone {
			// The containers may be of either version until update --rollback.
			state = "updating"
		} else if m.Database == "postgres" && m.State != stateUnknown {
			// A running db is shown only while it is not healthy (yet).
			db := Container{State: m.DBState, Health: m.DBHealth}
			switch {
			case db.State != "running":
				state += " (db: " + db.State + ")"
			case db.Health != "" && db.Health != "healthy":
				state += " (db: " + describe(db) + ")"
			}
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", m.ID, m.Version, m.Digest, state)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	if !complete {
		return errors.New("could not read the state of every module")
	}
	return nil
}

// parseWithID parses flags that may come before or after the one module
// ID and checks the ID, so it can safely become part of a path or a
// Docker name.
func parseWithID(fs *flag.FlagSet, args []string) (string, error) {
	ids, err := parseArgs(fs, args)
	if err != nil {
		return "", err
	}
	return oneID(fs, ids)
}

// parseArgs parses flags that may come before or after the positional
// arguments and returns those.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var rest []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, err
			}
			return nil, usagef("%s: %v", fs.Name(), err)
		}
		if fs.NArg() == 0 {
			return rest, nil
		}
		rest = append(rest, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

// oneID requires exactly one valid module ID in ids.
func oneID(fs *flag.FlagSet, ids []string) (string, error) {
	if len(ids) != 1 {
		return "", usagef("%s: exactly one module ID expected, e.g. vos-supervisor %s <id>", fs.Name(), fs.Name())
	}
	if !manifest.ValidID(ids[0]) {
		return "", usagef("%s: %q is not a module ID (2–32 lowercase letters, digits and dashes, starting with a letter; not \"core\")", fs.Name(), ids[0])
	}
	return ids[0], nil
}

// lockModule checks the state directory, takes the lock and checks
// modules/<id> without creating it. exists reports whether modules/<id>
// is there. On success the caller must call unlock.
func lockModule(dir, id string) (exists bool, unlock func() error, err error) {
	if err := ensurePrivateDir(dir); err != nil {
		return false, nil, err
	}
	unlock, err = lock(dir)
	if err != nil {
		return false, nil, err
	}
	fail := func(err error) (bool, func() error, error) {
		if uerr := unlock(); uerr != nil {
			err = errors.Join(err, fmt.Errorf("remove lock: %w", uerr))
		}
		return false, nil, err
	}
	if err := ensurePrivateDir(modulesDir(dir)); err != nil {
		return fail(err)
	}
	exists, err = existingPrivateDir(moduleDir(dir, id))
	if err != nil {
		return fail(err)
	}
	return exists, unlock, nil
}

func releaseLock(unlock func() error, err *error) {
	if uerr := unlock(); uerr != nil {
		*err = errors.Join(*err, fmt.Errorf("remove lock: %w", uerr))
	}
}

// removeStub deletes the Compose stub of remove and adds a failure to *err,
// the named result of remove (like releaseLock).
func removeStub(file string, err *error) {
	if rerr := os.Remove(file); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
		*err = errors.Join(*err, fmt.Errorf("remove %s: %w", file, rerr))
	}
}

// installedID parses the arguments of stop and start: the module ID and
// the state directory.
func installedID(name string, args []string, env Env) (dir, id string, err error) {
	fs := newFlags(name)
	dirFlag := fs.String("dir", "", "state directory")
	if id, err = parseWithID(fs, args); err != nil {
		return "", "", err
	}
	dir, err = stateDir(*dirFlag, env)
	return dir, id, err
}

// lockInstalled takes the lock and returns the state of module id; a
// module without state.json is not installed (exit 2, code
// not_installed). With refuseUpdating a module amid an update is refused
// too.
func lockInstalled(dir, id string, refuseUpdating bool) (st *State, unlock func() error, err error) {
	exists, unlock, err := lockModule(dir, id)
	if err != nil {
		return nil, nil, err
	}
	if exists {
		st, err = readState(moduleDir(dir, id))
	}
	if err == nil && st == nil {
		err = withCode(CodeNotInstalled, usagef("module %s is not installed (installed modules: vos-supervisor list)", id))
	}
	if err == nil && refuseUpdating {
		err = refuseWhileUpdating(dir, id)
	}
	if err != nil {
		releaseLock(unlock, &err)
		return nil, nil, err
	}
	return st, unlock, nil
}

func stop(ctx context.Context, args []string, env Env, log *slog.Logger) error {
	dir, id, err := installedID("stop", args, env)
	if err != nil {
		return err
	}
	if err := stopInstalled(ctx, env, log, dir, id); err != nil {
		return err
	}
	fmt.Fprintf(env.Stdout, "Module %s is stopped.\n", id)
	return nil
}

// stopInstalled stops module id until start; stop and the jobs of serve
// share it. It writes nothing to stdout.
func stopInstalled(ctx context.Context, env Env, log *slog.Logger, dir, id string) (err error) {
	st, unlock, err := lockInstalled(dir, id, false)
	if err != nil {
		return err
	}
	defer releaseLock(unlock, &err)
	log.Info("stopping module", "module", st.ID)
	if err := env.Docker.ComposeStop(ctx, Project(st.ID), composePath(dir, st.ID)); err != nil {
		return err
	}
	// Stopped on purpose: an interrupted backup's mark must not start it.
	return clearStopMark(dir, st.ID)
}

func start(ctx context.Context, args []string, env Env, log *slog.Logger) error {
	dir, id, err := installedID("start", args, env)
	if err != nil {
		return err
	}
	version, err := startInstalled(ctx, env, log, dir, id)
	if err != nil {
		return err
	}
	fmt.Fprintf(env.Stdout, "Module %s %s is running.\n", id, version)
	return nil
}

// startInstalled starts the stopped module id again and returns its
// version; start and the jobs of serve share it. It writes nothing to
// stdout.
func startInstalled(ctx context.Context, env Env, log *slog.Logger, dir, id string) (version string, err error) {
	st, unlock, err := lockInstalled(dir, id, true)
	if err != nil {
		return "", err
	}
	defer releaseLock(unlock, &err)
	project, file := Project(st.ID), composePath(dir, st.ID)
	// After a reboot the socket directory of the relay is gone.
	if st.Ingress {
		if err := ensureRelayDir(dir, st.ID); err != nil {
			return "", err
		}
	}
	log.Info("starting module", "module", st.ID, "version", st.Version)
	if err := env.Docker.ComposeUp(ctx, project, file); err != nil {
		return "", err
	}
	if err := waitRunning(ctx, env, project, file, st.ID, st.Database == "postgres", st.Ingress); err != nil {
		return "", fmt.Errorf("%w; see docker compose -p %s -f %s logs", err, project, file)
	}
	return st.Version, nil
}

// purgeStep deletes one kind of a module's data. remove --purge runs all
// steps in order; a step must treat data that is already gone as success,
// so an interrupted remove can be repeated.
type purgeStep struct {
	what string
	run  func(ctx context.Context, d Docker, dir, id string) error
}

// purgeSteps lists every kind of module data. The database volume holds
// the PostgreSQL database and role; its credentials go last, so a failed
// step never leaves a database without them.
var purgeSteps = []purgeStep{
	{what: "data volume", run: func(ctx context.Context, d Docker, _, id string) error {
		return d.VolumeRemove(ctx, Volume(id))
	}},
	{what: "database volume", run: func(ctx context.Context, d Docker, _, id string) error {
		return d.VolumeRemove(ctx, DBVolume(id))
	}},
	{what: "database credentials", run: func(_ context.Context, _ Docker, dir, id string) error {
		return removeSecretsDir(dir, id)
	}},
}

func remove(ctx context.Context, args []string, env Env, log *slog.Logger) error {
	fs := newFlags("remove")
	purge := fs.Bool("purge", false, "also delete the module's data")
	yes := fs.Bool("yes", false, "do not ask before deleting data")
	dirFlag := fs.String("dir", "", "state directory")
	ingressFlag := fs.String("ingress-dir", DefaultIngressDir, "directory of the relay sockets")
	id, err := parseWithID(fs, args)
	if err != nil {
		return err
	}
	dir, err := stateDir(*dirFlag, env)
	if err != nil {
		return err
	}
	ingressDir, err := absDir("--ingress-dir", *ingressFlag)
	if err != nil {
		return err
	}
	if *purge && !*yes {
		if err := confirmPurge(id, env); err != nil {
			return err
		}
	}
	if err := removeModule(ctx, env, log, dir, ingressDir, id, *purge); err != nil {
		return err
	}
	// Only here: a job of serve comes from the core, which removes the
	// client itself.
	fmt.Fprintf(env.Stdout, "If the module was registered for sign-in, also remove its client in the core: vos-core oidc-client remove %s\n", id)
	log.Info("if the module was registered for sign-in, remove its client in the core",
		"command", "vos-core oidc-client remove "+id)
	return nil
}

// removeModule removes module id from the state directory dir (absolute)
// and, with purge, its data. The socket of its relay in ingressDir
// (absolute) and its client secret go in any case: they are no data of
// the module. The caller has checked id and, for purge, the confirmation.
// remove and the jobs of serve share it.
func removeModule(ctx context.Context, env Env, log *slog.Logger, dir, ingressDir, id string, purge bool) (err error) {
	exists, unlock, err := lockModule(dir, id)
	if err != nil {
		return err
	}
	defer releaseLock(unlock, &err)
	if !exists && !purge {
		return withCode(CodeNotInstalled, usagef("module %s is not installed (installed modules: vos-supervisor list)", id))
	}
	// Checked before anything is deleted, like modules/<id>.
	hasDB, err := hasDBCredentials(dir, id)
	if err != nil {
		return err
	}

	mdir := moduleDir(dir, id)
	if exists {
		// While db still runs; a snapshot/ goes with the module directory.
		if st, err := readState(mdir); err == nil && st != nil && st.Database == "postgres" {
			removeOrphanSnapshot(ctx, env, log, dir, st, true)
		}
	}
	file := composePath(dir, id)
	if _, lerr := os.Lstat(file); lerr != nil {
		if !errors.Is(lerr, os.ErrNotExist) {
			return lerr
		}
		// No compose.json (interrupted install, or already removed): a stub
		// in the private state directory, never Compose's own file search.
		file = downStubPath(dir, id)
		stub, serr := downStub(id)
		if serr != nil {
			return serr
		}
		if werr := writeFileAtomic(file, stub); werr != nil {
			return werr
		}
		defer removeStub(file, &err)
	}
	retry := "vos-supervisor remove " + id
	if purge {
		retry += " --purge"
	}
	log.Info("removing module", "module", id, "purge", purge)
	if err := env.Docker.ComposeDown(ctx, Project(id), file); err != nil {
		return fmt.Errorf("%w\nNothing was deleted from the state directory; once Docker works, run %s again to continue", err, retry)
	}
	if err := removeIngressDir(ingressDir, id); err != nil {
		return err
	}
	if err := removeSignInSecret(dir, id); err != nil {
		return err
	}
	// Derived from core.key, the same at the next install; the restore
	// mark stays with the data.
	if err := removeSecretFile(dir, id, dataKeyName); err != nil {
		return err
	}
	if err := clearStopMark(dir, id); err != nil {
		return err
	}
	if purge {
		for _, s := range purgeSteps {
			log.Info("deleting module data", "module", id, "data", s.what)
			if err := s.run(ctx, env.Docker, dir, id); err != nil {
				return fmt.Errorf("delete %s of module %s: %w\nThe containers are removed, the state directory is unchanged; run %s again to continue", s.what, id, err, retry)
			}
		}
	}
	if exists {
		if !purge {
			if err := keepPublisher(dir, mdir, id); err != nil {
				return err
			}
		}
		if err := removeModuleDir(mdir); err != nil {
			return err
		}
	}

	switch {
	case purge:
		fmt.Fprintf(env.Stdout, "Module %s and its data removed.\n", id)
	case hasDB:
		fmt.Fprintf(env.Stdout, "Module %s removed; its database was kept (volume %s, credentials in %s). Delete them with: vos-supervisor remove %s --purge\n", id, DBVolume(id), moduleSecretsDir(dir, id), id)
	default:
		fmt.Fprintf(env.Stdout, "Module %s removed; its data was kept (volume %s). Delete it with: vos-supervisor remove %s --purge\n", id, Volume(id), id)
	}
	log.Info("module removed", "module", id, "purge", purge)
	return nil
}

// keepPublisher writes the publisher mark for the data that remove keeps,
// so a later install from another publisher cannot take it over. Without
// state.json (interrupted install) there is no publisher to keep.
func keepPublisher(dir, mdir, id string) error {
	st, err := readState(mdir)
	if err != nil || st == nil {
		return err
	}
	return writePublisherMark(dir, id, st.publisherName())
}

// confirmPurge asks for the module ID on stdin before data is deleted.
func confirmPurge(id string, env Env) error {
	if !env.Interactive || env.Stdin == nil {
		return usagef("remove --purge deletes the data of module %s; stdin is not a terminal to confirm it, pass --yes to confirm", id)
	}
	fmt.Fprintf(env.Stderr, "This permanently deletes the data of module %s. Type the module ID to confirm: ", id)
	line, err := bufio.NewReader(env.Stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("read confirmation: %w", err)
	}
	if strings.TrimRight(line, "\r\n") != id {
		return usagef("confirmation did not match the module ID; nothing was changed")
	}
	return nil
}
