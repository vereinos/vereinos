package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strings"

	"codeberg.org/oerm/vereinos/core/internal/stand"
)

const standPath = "/api/v1/stand"

// errDifferent ends vos stand diff with exit code 1, like diff(1), when
// the stands differ; the changes are printed already.
var errDifferent = errors.New("the stands differ")

// errStandForbidden names the rights vos stand show needs, because the
// core answers a 403 without them.
var errStandForbidden = errors.New("not allowed: vos stand show needs the rights core.system.read and core.roles.read; ask an administrator for the missing one")

// stand runs `vos stand <sub>` (docs/stand.md).
func (c *cli) stand(sub string, args []string) error {
	switch sub {
	case "show":
		return c.standShow(args)
	case "diff":
		return c.standDiff(args)
	}
	return unknownCommand("stand " + sub)
}

// standShow prints the stand of the core, or writes it to a new file.
func (c *cli) standShow(args []string) error {
	set, flagURL := flags("stand show")
	out := set.String("out", "", "file to create")
	if _, err := parse(set, args, 0); err != nil {
		return err
	}
	given := false
	set.Visit(func(f *flag.Flag) { given = given || f.Name == "out" })
	if given && *out == "" {
		return usagef("stand show: --out needs a file name")
	}
	if *out != "" {
		if _, err := os.Lstat(*out); err == nil {
			return fmt.Errorf("%s exists already; vos stand show does not overwrite files", *out)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("cannot use %s: %w", *out, err)
		}
	}
	cl, err := c.signedIn(*flagURL)
	if err != nil {
		return err
	}
	var raw json.RawMessage
	if err := cl.do(c.ctx, "GET", standPath, nil, &raw); err != nil {
		if isAPIError(err, 503, "supervisor_unavailable") {
			return errors.New("the core cannot reach vos-supervisor, so it does not know the modules; try again when the supervisor runs")
		}
		if isAPIError(err, http.StatusForbidden, "forbidden") {
			return errStandForbidden
		}
		return err
	}
	s, err := stand.Decode(raw)
	if err != nil {
		return fmt.Errorf("unexpected answer from the core: %w", err)
	}
	data := stand.Encode(s)
	if *out == "" {
		_, err := c.stdout.Write(data)
		return err
	}
	f, err := os.OpenFile(*out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("cannot create %s: %w", *out, err)
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(*out)
		return fmt.Errorf("cannot write %s: %w; the incomplete file was removed", *out, err)
	}
	fmt.Fprintf(c.stderr, "Saved to %s.\n", *out)
	return nil
}

// standDiff compares two stand files offline: exit 0 when they are the
// same, 1 when they differ, 2 for a wrong call or an invalid file.
func (c *cli) standDiff(args []string) error {
	// No --url: diff reads only local files.
	set := flag.NewFlagSet("stand diff", flag.ContinueOnError)
	set.SetOutput(io.Discard)
	pos, err := parse(set, args, 2)
	if err != nil {
		return err
	}
	a, err := readStand(pos[0])
	if err != nil {
		return err
	}
	b, err := readStand(pos[1])
	if err != nil {
		return err
	}
	changes := stand.Diff(a, b)
	fmt.Fprintf(c.stdout, "%s -> %s\n", pos[0], pos[1])
	if len(changes) == 0 {
		fmt.Fprintln(c.stdout, "no differences")
		return nil
	}
	for _, ch := range changes {
		fmt.Fprintln(c.stdout, ch)
	}
	return errDifferent
}

// readStand reads a stand file; every problem is a usage error (exit 2).
func readStand(path string) (stand.Stand, error) {
	f, err := os.Open(path)
	if err != nil {
		return stand.Stand{}, usagef("stand diff: %v", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, stand.MaxSize+1))
	if err != nil {
		return stand.Stand{}, usagef("stand diff: %s: %v", path, err)
	}
	s, err := stand.Decode(data)
	if err != nil {
		// "vos: stand diff: a.json: not a … file", not "…: stand: not a …".
		return stand.Stand{}, usagef("stand diff: %s: %s", path, strings.TrimPrefix(err.Error(), "stand: "))
	}
	return s, nil
}
