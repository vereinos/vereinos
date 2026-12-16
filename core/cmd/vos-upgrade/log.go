package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/updateproto"
)

// runLog is the log of one update, log/<id>.log: time, step, program,
// exit code and the output of apt and dpkg, printable ASCII only and at
// most updateproto.MaxLog bytes. It never holds what the core writes to
// its journal, only the hint to journalctl.
type runLog struct {
	now  func() time.Time
	b    strings.Builder
	full bool
}

const truncated = "… (log truncated)\n"

func (l *runLog) write(s string) {
	if l.full {
		return
	}
	s = printable(s)
	if room := updateproto.MaxLog - len(truncated) - l.b.Len(); len(s) > room {
		l.b.WriteString(s[:max(room, 0)])
		l.b.WriteString(truncated)
		l.full = true
		return
	}
	l.b.WriteString(s)
}

// linef writes one line with the time and the step.
func (l *runLog) linef(step, format string, a ...any) {
	l.write(fmt.Sprintf("%s %s: %s\n", l.now().UTC().Format(time.RFC3339), step, fmt.Sprintf(format, a...)))
}

// program records a program run in step: its command line, exit code and,
// with output, what it printed.
func (l *runLog) program(step string, c command, o outcome, output bool) {
	switch {
	case o.err != nil:
		l.linef(step, "%s %s: could not run (%v)", c.prog, strings.Join(c.args, " "), o.err)
	default:
		l.linef(step, "%s %s: exit %d", c.prog, strings.Join(c.args, " "), o.code)
	}
	if !output {
		return
	}
	for _, out := range [][]byte{o.stdout, o.stderr} {
		text := strings.TrimRight(string(out), "\n")
		if text == "" {
			continue
		}
		for line := range strings.SplitSeq(text, "\n") {
			l.write("    " + line + "\n")
		}
	}
}

// printable keeps printable ASCII and newlines; a tab becomes a blank,
// anything else '?'.
func printable(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\n' || (c >= 0x20 && c < 0x7f):
			b.WriteByte(c)
		case c == '\t':
			b.WriteByte(' ')
		case c == '\r':
		default:
			b.WriteByte('?')
		}
	}
	return b.String()
}

// saveLog writes the log of update id as log/<id>.log (0640
// root:vereinos) and keeps the newest updateproto.KeepLogs logs.
func (s *system) saveLog(id, text string, gid int) error {
	dir := filepath.Join(s.stateDir, updateproto.LogDir)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	if err := s.chown(dir, 0, gid); err != nil {
		return err
	}
	if err := s.writeShared(filepath.Join(dir, id+".log"), []byte(text), gid); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	type logFile struct {
		name string
		mod  time.Time
	}
	var logs []logFile
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() || !strings.HasSuffix(e.Name(), ".log") {
			continue
		}
		logs = append(logs, logFile{e.Name(), info.ModTime()})
	}
	slices.SortFunc(logs, func(a, b logFile) int {
		if c := b.mod.Compare(a.mod); c != 0 {
			return c
		}
		return strings.Compare(b.name, a.name)
	})
	for _, f := range logs[min(len(logs), updateproto.KeepLogs):] {
		if f.name == id+".log" {
			continue
		}
		if err := os.Remove(filepath.Join(dir, f.name)); err != nil {
			return err
		}
	}
	return nil
}
