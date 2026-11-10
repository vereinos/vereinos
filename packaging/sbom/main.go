// Command sbom writes a CycloneDX 1.6 SBOM (JSON) of one program: the Go
// modules in its binaries (from `go version -m`), the npm packages of its
// user interface (from `pnpm list` and the lockfile) and the Debian
// packages it copies files of at run time (such as busybox-static). A
// build tool, never shipped.
//
// Usage:
//
//	go run ./packaging/sbom -name <program> -version <v> -time <unix> \
//		[go <binary>...] [npm <pnpm-list.json>... -lock <pnpm-lock.yaml>] [deb <package>...]
//
// The output is the same bytes for the same inputs: no serial number,
// timestamp from -time (SOURCE_DATE_EPOCH in a release), components sorted
// by purl. Errors in the inputs end with exit 1, wrong usage with exit 2.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, goVersionM); err != nil {
		fmt.Fprintln(os.Stderr, "sbom:", err)
		var u usageError
		if errors.As(err, &u) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

type usageError string

func (u usageError) Error() string {
	return string(u) + "\nusage: sbom -name <program> -version <v> -time <unix> [go <binary>...] [npm <pnpm-list.json>... -lock <pnpm-lock.yaml>] [deb <package>...]"
}

// buildInfo returns the output of `go version -m` for a binary.
type buildInfo func(binary string) ([]byte, error)

func goVersionM(binary string) ([]byte, error) {
	cmd := exec.Command("go", "version", "-m", binary)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go version -m %s: %w", binary, err)
	}
	return out, nil
}

func run(args []string, w io.Writer, info buildInfo) error {
	fs := flag.NewFlagSet("sbom", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	name := fs.String("name", "", "name of the program, e.g. vos-core")
	version := fs.String("version", "", "version of the program")
	unix := fs.String("time", "", "build time in seconds since 1970 (SOURCE_DATE_EPOCH)")
	lock := fs.String("lock", "", "pnpm-lock.yaml for the hashes of the npm packages")
	if err := fs.Parse(args); err != nil {
		return usageError(err.Error())
	}
	if *name == "" || *version == "" || *unix == "" {
		return usageError("-name, -version and -time are required")
	}
	secs, err := strconv.ParseInt(*unix, 10, 64)
	if err != nil || secs < 0 {
		return usageError("-time " + *unix + " is not a number of seconds")
	}

	var binaries, npmFiles, debs []string
	var section *[]string
	rest := fs.Args()
	for i := 0; i < len(rest); i++ {
		switch a := rest[i]; {
		case a == "go":
			section = &binaries
		case a == "npm":
			section = &npmFiles
		case a == "deb":
			section = &debs
		case a == "-lock":
			if i+1 >= len(rest) {
				return usageError("-lock needs a file")
			}
			i++
			*lock = rest[i]
		case section == nil:
			return usageError("expected go, npm or deb before " + a)
		default:
			*section = append(*section, a)
		}
	}
	if len(binaries) == 0 && len(npmFiles) == 0 && len(debs) == 0 {
		return usageError("nothing to do")
	}
	for _, d := range debs {
		if !debName.MatchString(d) {
			return usageError("deb " + d + " is not a Debian package name")
		}
	}
	if len(npmFiles) > 0 && *lock == "" {
		return usageError("npm needs -lock <pnpm-lock.yaml>")
	}

	var comps []component
	for _, b := range binaries {
		out, err := info(b)
		if err != nil {
			return err
		}
		bi, err := parseBuildInfo(out)
		if err != nil {
			return fmt.Errorf("%s: %w", b, err)
		}
		comps = append(comps, goComponents(bi)...)
	}
	if len(npmFiles) > 0 {
		f, err := os.Open(*lock)
		if err != nil {
			return err
		}
		integrity, err := lockIntegrity(f)
		f.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", *lock, err)
		}
		for _, n := range npmFiles {
			f, err := os.Open(n)
			if err != nil {
				return err
			}
			c, err := npmComponents(f, integrity)
			f.Close()
			if err != nil {
				return fmt.Errorf("%s: %w", n, err)
			}
			comps = append(comps, c...)
		}
	}
	for _, d := range debs {
		comps = append(comps, debComponent(d))
	}
	return write(w, newBOM(*name, *version, secs, comps))
}
