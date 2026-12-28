package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"slices"
	"strings"
)

const exportPath = "/api/v1/club-export"

// Values vos export knows before it asks the core; the kinds, and which
// values a kind offers, come from the core (GET /api/v1/club-export/kinds).
var (
	exportFormats  = []string{"xlsx", "csv", "json", "vcard", "ics"}
	exportStatuses = []string{"active", "left", "all"}
	exportLangs    = []string{"de", "en"}
	exportSeps     = map[string]string{",": ",", ";": ";", "tab": "\t"}
)

// exportKind is a kind of data as GET /api/v1/club-export/kinds lists it.
type exportKind struct {
	Key         string   `json:"key"`
	Path        string   `json:"path"`
	Columns     []string `json:"columns"`
	Preselected []string `json:"preselected"`
	Formats     []string `json:"formats"`
	Status      bool     `json:"status"`
	Lang        bool     `json:"lang"`
	// Module is set for a kind of a module, such as imkerei.hives.
	Module string `json:"module,omitempty"`
}

// isTerminal tells whether w is a terminal; tests replace it.
var isTerminal = func(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// export runs `vos export <kind>`: the same download as the export wizard
// of the web interface, with its rules: the core checks rights, columns
// and formats, wants a fresh confirmation and records the download in the
// audit log.
func (c *cli) export(args []string) error {
	set, flagURL := flags("export")
	format := set.String("format", "csv", "file format")
	columns := set.String("columns", "", "columns, comma separated")
	status := set.String("status", "", "members only: active, left or all")
	sep := set.String("sep", "", "CSV only: , ; or tab")
	lang := set.String("lang", "", "members, groups and calendar only: de or en")
	out := set.String("out", "", "file to create")
	pos, err := parse(set, args, 1)
	if err != nil {
		return err
	}
	given := map[string]bool{}
	set.Visit(func(f *flag.Flag) { given[f.Name] = true })

	path := pos[0]
	switch {
	case !slices.Contains(exportFormats, *format):
		return usagef("export: unknown format %q: want %s", *format, strings.Join(exportFormats, ", "))
	case given["status"] && !slices.Contains(exportStatuses, *status):
		return usagef("export: unknown status %q: want %s", *status, strings.Join(exportStatuses, ", "))
	case given["lang"] && !slices.Contains(exportLangs, *lang):
		return usagef("export: unknown language %q: want %s", *lang, strings.Join(exportLangs, ", "))
	case given["sep"] && exportSeps[*sep] == "":
		return usagef(`export: unknown separator %q: want ",", ";" or tab`, *sep)
	case given["sep"] && *format != "csv":
		return usagef("export: --sep is for --format csv only")
	case given["out"] && *out == "":
		return usagef("export: --out needs a file name")
	case !given["out"] && *format == "xlsx" && isTerminal(c.stdout):
		return usagef("export: refusing to write XLSX to the terminal; use --out <file>")
	}
	if *out != "" {
		if _, err := os.Lstat(*out); err == nil {
			return fmt.Errorf("%s exists already; vos export does not overwrite files", *out)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("cannot use %s: %w", *out, err)
		}
	}
	var cols []string
	if *columns != "" {
		cols = strings.Split(*columns, ",")
	}

	cl, err := c.signedIn(*flagURL)
	if err != nil {
		return err
	}
	var list struct {
		Kinds []exportKind `json:"kinds"`
	}
	if err := cl.do(c.ctx, "GET", exportPath+"/kinds", nil, &list); err != nil {
		return err
	}
	i := slices.IndexFunc(list.Kinds, func(k exportKind) bool { return k.Path == path })
	if i < 0 {
		// The core lists only what this account may export, so an unknown
		// kind and one without the right look the same.
		paths := make([]string, len(list.Kinds))
		for j, k := range list.Kinds {
			paths[j] = k.Path
		}
		if len(paths) == 0 {
			return usagef("export: unknown kind %q: this account may export none", path)
		}
		return usagef("export: unknown kind %q or not allowed: want %s", path, strings.Join(paths, ", "))
	}
	kind := list.Kinds[i]
	switch {
	case !slices.Contains(kind.Formats, *format):
		return usagef("export: %s offers the formats %s", path, strings.Join(kind.Formats, ", "))
	case given["status"] && !kind.Status:
		return usagef("export: --status is for members and department memberships only")
	case given["lang"] && !kind.Lang:
		return usagef("export: --lang is for members, groups and calendar only")
	}
	if cols == nil {
		cols = kind.Preselected
	}
	for _, col := range cols {
		if !slices.Contains(kind.Columns, col) {
			return usagef("export: unknown column %q for %s: want %s", col, path, strings.Join(kind.Columns, ", "))
		}
	}

	q := url.Values{"format": {*format}, "columns": {strings.Join(cols, ",")}}
	if given["status"] {
		q.Set("status", *status)
	}
	if given["lang"] {
		q.Set("lang", *lang)
	}
	if given["sep"] {
		q.Set("sep", exportSeps[*sep])
	}
	target := exportPath + "/" + url.PathEscape(kind.Path) + "?" + q.Encode()

	var file *os.File
	open := func() (io.Writer, error) {
		if *out == "" {
			return c.stdout, nil
		}
		f, err := os.OpenFile(*out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return nil, fmt.Errorf("cannot create %s: %w", *out, err)
		}
		file = f
		return f, nil
	}
	err = c.withReauth(cl, func() error { return cl.stream(c.ctx, target, open) })
	if file != nil {
		if cerr := file.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			// A part of the file looks complete to whoever opens it.
			_ = os.Remove(*out)
			why := describe(err)
			if c.ctx.Err() != nil {
				why = "cancelled"
			}
			return fmt.Errorf("%s; the incomplete file %s was removed", why, *out)
		}
		fmt.Fprintf(c.stderr, "Saved to %s.\n", *out)
	}
	return err
}
