// vos-supervisor installs and starts VereinOS modules as hardened
// containers. It is the only VereinOS program that talks to Docker; the
// core never does (see docs/supervisor.md).
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"codeberg.org/oerm/vereinos/core/internal/supervisor"
)

func main() {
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
