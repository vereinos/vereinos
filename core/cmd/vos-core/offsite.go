package main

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
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/backup"
	"github.com/vereinos/vereinos/core/internal/offsite"
)

const offsiteUsage = `usage:
  vos-core backup offsite setup --url <https-url> --user <name> --password-stdin [--keep-days N] [--replace]
      Root only. Sets up the nightly copy of the backups to a WebDAV
      folder (Nextcloud, Storage Box, NAS): reads the password as one line
      from stdin, checks the connection (PROPFIND) and writes
      /etc/vereinos/backup-offsite.json (mode 0600). Copies older than N
      days (default 30, 1 to 3650) are deleted there; the 3 newest of
      each kind stay. An existing file is only replaced with --replace.
  vos-core backup offsite push
      Run by vos-backup-offsite.service: copies every complete backup of
      the core and the modules that is missing on the target. Reads the
      config from $CREDENTIALS_DIRECTORY/offsite.
  vos-core backup offsite status
      Prints the result of the last copy.
  vos-core backup offsite install-request --request <file> [--owner <user>]
      Run by vos-backup-offsite-setup.service (root) only: carries out the
      setup the web UI asked for in <file> (set a target or switch the
      copy off), which must belong to <owner> (default vereinos). Refuses
      everything while /etc/vereinos/backup-offsite.lock exists. The
      request is removed in any case; the result goes to
      $RUNTIME_DIRECTORY/result.json.

Exit codes: 0 success, 1 connection or copy failed (with a code),
2 usage, configuration or not root. See docs/backup.md.
`

// offsiteClientOptions lets tests trust their own TLS server; production
// uses the CAs of the system and has no way to skip the check. Setup and
// push never connect to loopback, link-local or multicast, checked at
// connect time (DNS rebinding included); the unit does not deny loopback
// so a local resolver on 127.0.0.1 or ::1 keeps working.
var offsiteClientOptions = offsite.ClientOptions{CheckAddress: offsite.CheckPublicAddress}

// offsiteEnv are the paths of the copy off-site; tests set their own.
var offsiteEnv = struct {
	config, statusDir, coreDir, modulesDir, target, lock, resultDir string
}{offsite.DefaultConfig, offsite.DefaultStatusDir, backup.DefaultCoreDir, backup.DefaultModulesDir,
	offsite.DefaultTarget, offsite.DefaultLock, offsite.DefaultResultDir}

// maxPasswordLine bounds the line read from stdin.
const maxPasswordLine = 4 << 10

func runBackupOffsite(ctx context.Context, args []string, env recoverEnv) int {
	if len(args) == 0 {
		fmt.Fprint(env.stderr, offsiteUsage)
		return exitConfig
	}
	if isFlagHelp(args[0]) {
		fmt.Fprint(env.stdout, offsiteUsage)
		return 0
	}
	switch args[0] {
	case "setup":
		return runOffsiteSetup(ctx, args[1:], env)
	case "push":
		return runOffsitePush(ctx, args[1:], env)
	case "status":
		return runOffsiteStatus(args[1:], env)
	case "install-request":
		return runOffsiteInstallRequest(args[1:], env)
	}
	fmt.Fprint(env.stderr, offsiteUsage)
	return exitConfig
}

func newOffsiteFlags(name string, env recoverEnv) *flag.FlagSet {
	fset := flag.NewFlagSet("vos-core backup offsite "+name, flag.ContinueOnError)
	fset.SetOutput(env.stderr)
	fset.Usage = func() { fmt.Fprint(env.stderr, offsiteUsage) }
	return fset
}

// configMessage is the text of a config error without the sentinel.
func configMessage(err error) string {
	return strings.TrimPrefix(err.Error(), offsite.ErrConfig.Error()+": ")
}

func runOffsiteSetup(ctx context.Context, args []string, env recoverEnv) int {
	errf := backupErrf(env, "offsite setup")
	fset := newOffsiteFlags("setup", env)
	rawURL := fset.String("url", "", "https URL of the WebDAV folder")
	user := fset.String("user", "", "user name at the target")
	pwStdin := fset.Bool("password-stdin", false, "read the password from stdin")
	keepDays := fset.Int("keep-days", offsite.DefaultKeepDays, "delete copies older than this many days")
	replace := fset.Bool("replace", false, "replace an existing configuration")
	rest, err := parseBackupFlags(fset, args)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil || len(rest) > 0 {
		fmt.Fprint(env.stderr, offsiteUsage)
		return exitConfig
	}
	if env.euid() != 0 {
		errf("run as root (sudo): the configuration holds the password and belongs to root")
		return exitConfig
	}
	if _, err := offsite.CheckURL(*rawURL); err != nil {
		errf("--url: %s", configMessage(err))
		return exitConfig
	}
	if err := offsite.CheckUser(*user); err != nil {
		errf("--user: %s", configMessage(err))
		return exitConfig
	}
	if err := offsite.CheckKeepDays(*keepDays); err != nil {
		errf("--keep-days must be between 1 and %d", offsite.MaxKeepDays)
		return exitConfig
	}
	if !*pwStdin {
		errf("give the password on stdin with --password-stdin, never as an argument")
		return exitConfig
	}
	if !*replace && offsite.Configured(offsiteEnv.config) {
		errf("%s exists already and is left unchanged; to replace it, add --replace", offsiteEnv.config)
		return exitConfig
	}
	pw, err := readPassword(cmp.Or[io.Reader](env.stdin, os.Stdin))
	if err != nil {
		errf("%v", err)
		return exitConfig
	}
	cfg := offsite.Config{Type: offsite.TypeWebDAV, URL: *rawURL, User: *user, Password: pw, KeepDays: *keepDays}
	if err := cfg.Check(); err != nil {
		errf("%s", configMessage(err))
		return exitConfig
	}
	c, err := offsite.NewClient(cfg, offsiteClientOptions)
	if err != nil {
		errf("%s", configMessage(err))
		return exitConfig
	}
	defer c.Close()
	if err := c.CheckFolder(ctx); err != nil {
		errf("the connection test failed: %s (%s); nothing was written", offsite.CodeOf(err), offsiteHint(offsite.CodeOf(err)))
		return exitRuntime
	}
	if err := offsite.WriteConfig(offsiteEnv.config, cfg, *replace); err != nil {
		if errors.Is(err, offsite.ErrConfigExists) {
			errf("%s exists already and is left unchanged; to replace it, add --replace", offsiteEnv.config)
			return exitConfig
		}
		errf("writing %s failed: %v", offsiteEnv.config, errors.Unwrap(err))
		return exitRuntime
	}
	// The overview for the web UI: host and retention, nothing else.
	if t, err := offsite.TargetOf(cfg, env.now()); err == nil {
		if err := offsite.WriteTarget(offsiteEnv.target, t); err != nil {
			errf("warning: writing %s failed, the web UI shows no host: %v", offsiteEnv.target, errors.Unwrap(err))
		}
	}
	fmt.Fprintf(env.stderr, `vos-core backup offsite setup: the connection works; wrote %s (root, 0600).
The next copy runs tonight (vos-backup-offsite.timer, 5:00 to 6:00); now: sudo systemctl start vos-backup-offsite
`, offsiteEnv.config)
	return 0
}

// readPassword reads one line; the line break goes.
func readPassword(r io.Reader) (offsite.Secret, error) {
	br := bufio.NewReaderSize(io.LimitReader(r, maxPasswordLine+1), maxPasswordLine+1)
	line, err := br.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", errors.New("reading the password from stdin failed")
	}
	if len(line) > maxPasswordLine {
		return "", errors.New("the password on stdin is too long")
	}
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	if line == "" {
		return "", errors.New("no password on stdin")
	}
	return offsite.Secret(line), nil
}

// offsiteHint is what to look at for a code.
func offsiteHint(code string) string {
	switch code {
	case offsite.CodeAuth:
		return "user or password wrong, or no rights on the folder"
	case offsite.CodeNotFound:
		return "the folder does not exist; create it on the target first"
	case offsite.CodeUnreachable:
		return "host not found or not reachable"
	case offsite.CodeTLS:
		return "the certificate of the target is not valid"
	case offsite.CodeTimeout:
		return "the target did not answer in time"
	case offsite.CodeRedirect:
		return "the target redirects; give the final URL of the folder"
	case offsite.CodeQuota:
		return "the target is full"
	case offsite.CodeServer:
		return "the target reported an error"
	case offsite.CodeAddressRefused:
		return "the address points to this server or an internal address; a tunnel to 127.0.0.1 is not accepted, give the address of the storage in the club network (NAS) or over a VPN"
	}
	return "see docs/backup.md"
}

func runOffsitePush(ctx context.Context, args []string, env recoverEnv) int {
	errf := backupErrf(env, "offsite push")
	fset := newOffsiteFlags("push", env)
	rest, err := parseBackupFlags(fset, args)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil || len(rest) > 0 {
		fmt.Fprint(env.stderr, offsiteUsage)
		return exitConfig
	}
	getenv := getenv(env.environ)
	creds := getenv("CREDENTIALS_DIRECTORY")
	if creds == "" {
		errf("$CREDENTIALS_DIRECTORY is not set; this command is run by vos-backup-offsite.service (sudo systemctl start vos-backup-offsite)")
		return exitConfig
	}
	statusDir := cmp.Or(getenv("STATE_DIRECTORY"), offsiteEnv.statusDir)
	log := slog.New(slog.NewTextHandler(env.stderr, nil))
	start := env.now()
	prev, _, perr := offsite.ReadStatus(filepath.Join(statusDir, offsite.StatusFile))
	if perr != nil {
		log.Warn("offsite: the old status file is unreadable; last_ok starts over")
	}

	var res offsite.Result
	cfg, err := offsite.ReadConfig(filepath.Join(creds, offsite.CredentialName))
	if err == nil {
		var c *offsite.Client
		c, err = offsite.NewClient(cfg, offsiteClientOptions)
		if err == nil {
			res, err = offsite.Push(ctx, c, []string{offsiteEnv.coreDir, offsiteEnv.modulesDir}, cfg.KeepDays, start, log)
			c.Close()
		}
	}
	st := offsite.NewStatus(env.now(), err, res.Uploaded, &prev)
	if werr := offsite.WriteStatus(statusDir, st); werr != nil {
		log.Error("offsite: writing the status file failed", "err", werr)
	}
	duration := env.now().Sub(start).Round(time.Second).String()
	if err != nil {
		log.Error("offsite: copy failed", "code", st.Code, "uploaded", res.Uploaded, "bytes", res.Bytes, "duration", duration)
		if st.Code == offsite.CodeConfigInvalid {
			return exitConfig
		}
		return exitRuntime
	}
	log.Info("offsite: copy done", "uploaded", res.Uploaded, "bytes", res.Bytes, "deleted", res.Deleted, "duration", duration)
	return 0
}

func runOffsiteStatus(args []string, env recoverEnv) int {
	fset := newOffsiteFlags("status", env)
	rest, err := parseBackupFlags(fset, args)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil || len(rest) > 0 {
		fmt.Fprint(env.stderr, offsiteUsage)
		return exitConfig
	}
	w := env.stdout
	if offsite.Configured(offsiteEnv.config) {
		fmt.Fprintln(w, "configured:   yes")
	} else {
		fmt.Fprintln(w, "configured:   no (sudo vos-core backup offsite setup, docs/backup.md)")
	}
	st, ok, err := offsite.ReadStatus(filepath.Join(offsiteEnv.statusDir, offsite.StatusFile))
	switch {
	case err != nil:
		fmt.Fprintln(w, "last run:     unknown (the status file is unreadable)")
		return exitRuntime
	case !ok:
		fmt.Fprintln(w, "last run:     none yet")
		return 0
	}
	result := st.Result
	if st.Code != "" {
		result += " (" + st.Code + ": " + offsiteHint(st.Code) + ")"
	}
	fmt.Fprintf(w, "last run:     %s, %s\n", st.At.Local().Format(time.DateTime), result)
	if st.LastOK != nil {
		fmt.Fprintf(w, "last success: %s\n", st.LastOK.Local().Format(time.DateTime))
	} else {
		fmt.Fprintln(w, "last success: never")
	}
	fmt.Fprintf(w, "uploaded:     %d\n", st.Uploaded)
	return 0
}

// runOffsiteInstallRequest is the root part of setting up the copy in the
// web UI (offsite.InstallRequest).
func runOffsiteInstallRequest(args []string, env recoverEnv) int {
	errf := backupErrf(env, "offsite install-request")
	fset := newOffsiteFlags("install-request", env)
	request := fset.String("request", "", "request file the core wrote")
	owner := fset.String("owner", defaultKeyOwner, "user the request must belong to")
	rest, err := parseBackupFlags(fset, args)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil || len(rest) > 0 || *request == "" {
		fmt.Fprint(env.stderr, offsiteUsage)
		return exitConfig
	}
	if env.euid() != 0 {
		errf("run by vos-backup-offsite-setup.service (root) only")
		return exitConfig
	}
	uid, err := lookupUID(*owner)
	if err != nil {
		errf("user %s: %v", *owner, err)
		return exitConfig
	}
	res, err := offsite.InstallRequest(offsite.InstallPaths{
		Request: *request, Config: offsiteEnv.config, Lock: offsiteEnv.lock, Target: offsiteEnv.target,
		ResultDir: cmp.Or(getenv(env.environ)("RUNTIME_DIRECTORY"), offsiteEnv.resultDir), StatusDir: offsiteEnv.statusDir,
	}, uid, env.now())
	if err != nil {
		errf("%s %s: %v", cmp.Or(res.Action, "request"), res.Code, err)
		if res.Code == offsite.SetupFailed {
			return exitRuntime
		}
		return exitConfig
	}
	fmt.Fprintf(env.stderr, "vos-core backup offsite install-request: %s done\n", res.Action)
	return 0
}
