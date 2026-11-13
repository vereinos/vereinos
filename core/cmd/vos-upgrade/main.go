// vos-upgrade updates the core as root, started by vos-core-upgrade.path
// when vos-core asks for an update (request.json) or when an update was
// interrupted (inflight). It installs only a package whose SHA256SUMS is
// signed against the installed /usr/share/vereinos/allowed_signers, and
// when the new core does not become healthy it installs the previous
// package and puts the snapshot of core.db back (docs/installation.md,
// "Update").
//
//	vos-upgrade run      handle request.json or an interrupted update
//	vos-upgrade status   show the result of the last update and its log
//
// It runs programs only by absolute path, with a fixed environment and
// without a shell, and has no network (see vos-core-upgrade.service).
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/user"
	"strconv"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/updateproto"
)

const usage = `vos-upgrade – update of the VereinOS core (root, started by systemd)

  vos-upgrade run       handle a request of vos-core or an interrupted update
  vos-upgrade status    show the result of the last update and its log

Exit codes: 0 done (also when the update was refused or rolled back; the
result is in /var/lib/vos-core-upgrade/result.json), 1 runtime error,
2 wrong usage.
`

func main() {
	os.Exit(dispatch(context.Background(), os.Args[1:], realSystem(), os.Stdout, os.Stderr))
}

func dispatch(ctx context.Context, args []string, s *system, stdout, stderr io.Writer) int {
	switch {
	case len(args) == 1 && args[0] == "run":
		return s.run(ctx)
	case len(args) == 1 && args[0] == "status":
		return s.status(stdout)
	case len(args) == 1 && (args[0] == "help" || args[0] == "-h" || args[0] == "--help"):
		fmt.Fprint(stdout, usage)
		return 0
	}
	fmt.Fprint(stderr, usage)
	return 2
}

// realSystem is the system vos-upgrade runs on.
func realSystem() *system {
	return &system{
		dataDir:   updateproto.PackageDataDir,
		stateDir:  updateproto.StateDir,
		lockPath:  "/run/vos-core-upgrade.lock",
		signers:   updateproto.AllowedSigners,
		exec:      runProgram,
		now:       time.Now,
		sleep:     time.Sleep,
		freeSpace: freeSpace,
		lock:      lockFile,
		group:     vereinosGroup,
		chown:     os.Chown,
		bootID:    bootID,
		stderr:    os.Stderr,
		health:    120 * time.Second,
		stable:    30 * time.Second,
		poll:      time.Second,
	}
}

// vereinosGroup is the group of vos-core: it may read state, result and
// log.
func vereinosGroup() (int, error) {
	g, err := user.LookupGroup("vereinos")
	if err != nil {
		return 0, fmt.Errorf("group vereinos: %w", err)
	}
	return strconv.Atoi(g.Gid)
}

// bootID identifies this boot, so the core can tell a state.json of an
// earlier boot.
func bootID() string {
	b, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil || len(b) > 64 {
		return ""
	}
	return string(trimSpace(b))
}

func trimSpace(b []byte) []byte {
	for len(b) > 0 && (b[len(b)-1] == '\n' || b[len(b)-1] == ' ') {
		b = b[:len(b)-1]
	}
	return b
}
