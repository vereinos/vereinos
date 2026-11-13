package main

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
)

// The programs vos-upgrade runs, by absolute path (Debian 13, merged /usr).
const (
	progSystemctl = "/usr/bin/systemctl"
	progAptGet    = "/usr/bin/apt-get"
	progDpkg      = "/usr/bin/dpkg"
	progDpkgQuery = "/usr/bin/dpkg-query"
	progDpkgDeb   = "/usr/bin/dpkg-deb"
	progRunuser   = "/usr/sbin/runuser"
	progVosCore   = "/usr/bin/vos-core"
)

// baseEnv is the whole environment of every program: nothing of the
// environment of vos-upgrade gets through.
var baseEnv = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LANG=C", "DEBIAN_FRONTEND=noninteractive"}

// withoutBackup tells preinst (#20d) not to back up: a rollback must not
// save the broken state nor stop because a backup fails.
const withoutBackup = "VOS_UPGRADE_WITHOUT_BACKUP=1"

// maxOutput bounds what vos-upgrade keeps of the output of a program.
const maxOutput = 256 << 10

// command is a program with its arguments and its whole environment.
type command struct {
	prog string
	args []string
	env  []string
}

// outcome is what a program did: its output and exit code, or err when
// it could not run at all.
type outcome struct {
	stdout, stderr []byte
	code           int
	err            error
}

func (o outcome) ok() bool { return o.err == nil && o.code == 0 }

// runProgram runs c without a shell and with c.env only.
func runProgram(ctx context.Context, c command) outcome {
	cmd := exec.CommandContext(ctx, c.prog, c.args...)
	cmd.Env = c.env
	var stdout, stderr limitedBuffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	o := outcome{stdout: stdout.b.Bytes(), stderr: stderr.b.Bytes()}
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		o.code = exit.ExitCode()
	case err != nil:
		o.err, o.code = err, -1
	}
	return o
}

// limitedBuffer keeps the first maxOutput bytes and drops the rest.
type limitedBuffer struct{ b bytes.Buffer }

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if room := maxOutput - l.b.Len(); room > 0 {
		l.b.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}
