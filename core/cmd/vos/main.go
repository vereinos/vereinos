// vos is the command line for administering a VereinOS system.
package main

import (
	"fmt"
	"io"
	"os"

	"codeberg.org/oerm/vereinos/core/internal/manifest"
	"codeberg.org/oerm/vereinos/core/internal/version"
)

const usage = `vos – VereinOS administration

  vos version                       show the version
  vos module validate <file>...     check module manifests (module.json)
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	switch {
	case len(args) == 1 && args[0] == "version":
		fmt.Fprintln(stdout, version.Version)
		return 0
	case len(args) >= 3 && args[0] == "module" && args[1] == "validate":
		failed := 0
		for _, path := range args[2:] {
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
	default:
		fmt.Fprint(stderr, usage)
		return 2
	}
}
