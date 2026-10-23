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
		Docker: &supervisor.CLI{},
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		Getenv: os.Getenv,
	})
	stop()
	os.Exit(code)
}
