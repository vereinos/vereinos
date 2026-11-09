// Command notices writes LICENSE-3RD-PARTY: the licence texts of the Go
// modules and npm packages a release or module image contains, taken from
// the module cache and node_modules. A build tool, never shipped.
//
// Usage:
//
//	go run ./packaging/notices [-exceptions file] [-platforms os/arch,...] \
//		[go <package>...] [npm <pnpm-list.json>...]
//
// go runs `go list -deps -json` on the packages (once per platform) and
// adds the licence of the Go standard library; npm reads the output of
// `pnpm list --prod --json --depth Infinity --filter <package>`. The
// output is the same bytes for the same commit. A component without
// licence file and without entry in exceptions.txt ends with exit 1.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, goList); err != nil {
		fmt.Fprintln(os.Stderr, "notices:", err)
		var u usageError
		if errors.As(err, &u) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

type usageError string

func (u usageError) Error() string {
	return string(u) + "\nusage: notices [-exceptions file] [-platforms os/arch,...] [go <package>...] [npm <pnpm-list.json>...]"
}

// lister runs `go <args>` for a platform ("" for the host's) and returns
// its standard output.
type lister func(platform string, args ...string) ([]byte, error)

func run(args []string, w io.Writer, golist lister) error {
	fs := flag.NewFlagSet("notices", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	excPath := fs.String("exceptions", "packaging/notices/exceptions.txt", "file with the components that ship no licence file")
	platforms := fs.String("platforms", "", "comma-separated GOOS/GOARCH list for go list (default: this system)")
	if err := fs.Parse(args); err != nil {
		return usageError(err.Error())
	}
	var goPkgs, npmFiles []string
	var section *[]string
	for _, a := range fs.Args() {
		switch {
		case a == "go":
			section = &goPkgs
		case a == "npm":
			section = &npmFiles
		case section == nil:
			return usageError("expected go or npm before " + a)
		default:
			*section = append(*section, a)
		}
	}
	if len(goPkgs) == 0 && len(npmFiles) == 0 {
		return usageError("nothing to do")
	}

	f, err := os.Open(*excPath)
	if err != nil {
		return err
	}
	exc, err := readExceptions(f)
	f.Close()
	if err != nil {
		return fmt.Errorf("%s: %w", *excPath, err)
	}

	var comps []component
	if len(goPkgs) > 0 {
		c, err := goDeps(golist, strings.Split(*platforms, ","), goPkgs)
		if err != nil {
			return err
		}
		comps = append(comps, c...)
	}
	for _, name := range npmFiles {
		f, err := os.Open(name)
		if err != nil {
			return err
		}
		c, err := npmComponents(f)
		f.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		comps = append(comps, c...)
	}
	return render(w, comps, exc)
}

// goDeps returns the modules pkgs depend on, on any of the platforms, and
// the standard library as component "std" when they use it.
func goDeps(golist lister, platforms, pkgs []string) ([]component, error) {
	var comps []component
	std := false
	for _, p := range platforms {
		out, err := golist(p, append([]string{"list", "-deps", "-json", "--"}, pkgs...)...)
		if err != nil {
			return nil, err
		}
		c, s, err := goComponents(bytes.NewReader(out))
		if err != nil {
			return nil, err
		}
		comps = append(comps, c...)
		std = std || s
	}
	if std {
		out, err := golist("", "env", "GOVERSION", "GOROOT")
		if err != nil {
			return nil, err
		}
		version, root, ok := strings.Cut(strings.TrimSpace(string(out)), "\n")
		if !ok {
			return nil, fmt.Errorf("go env GOVERSION GOROOT: unexpected output %q", out)
		}
		comps = append(comps, component{Name: "std", Version: version, Kind: "go", Dir: strings.TrimSpace(root)})
	}
	return comps, nil
}

// goList runs the go command; platform "os/arch" sets GOOS and GOARCH.
func goList(platform string, args ...string) ([]byte, error) {
	cmd := exec.Command("go", args...)
	cmd.Stderr = os.Stderr
	cmd.Env = os.Environ()
	if platform != "" {
		goos, goarch, ok := strings.Cut(platform, "/")
		if !ok {
			return nil, usageError("platform " + platform + " is not os/arch")
		}
		cmd.Env = append(cmd.Env, "GOOS="+goos, "GOARCH="+goarch)
	}
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go %s: %w", strings.Join(args, " "), err)
	}
	return out, nil
}
