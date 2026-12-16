// vos-supervisor installs and starts VereinOS modules as hardened
// containers. It is the only VereinOS program that talks to Docker; the
// core never does (see docs/supervisor.md).
//
// `vos-supervisor version` (or --version) prints the version.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/vereinos/vereinos/core/internal/supervisor"
	"github.com/vereinos/vereinos/core/internal/version"
)

func main() {
	if printVersion(os.Args[1:], os.Stdout) {
		os.Exit(0)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := supervisor.Main(ctx, os.Args[1:], supervisor.Env{
		Docker:      &supervisor.CLI{},
		Stdout:      os.Stdout,
		Stderr:      os.Stderr,
		Stdin:       os.Stdin,
		Interactive: isTerminal(os.Stdin),
		Getenv:      os.Getenv,
	})
	stop()
	os.Exit(code)
}

// isTerminal reports whether f is a character device such as a terminal,
// so remove --purge can ask for confirmation.
func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// printVersion writes the version to w and reports true if args is exactly
// `version` or `--version`, as for vos-core and vos.
func printVersion(args []string, w io.Writer) bool {
	if len(args) != 1 || (args[0] != "version" && args[0] != "--version") {
		return false
	}
	fmt.Fprintln(w, version.Version)
	return true
}
