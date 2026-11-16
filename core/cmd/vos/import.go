package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

const importPath = "/api/v1/club-import/members"

// importFields are the target fields of the member import in the order of
// the core (clubimport.Fields); maxImportFile is clubimport.MaxFileSize,
// maxImportSheets clubimport.MaxSheets.
var importFields = []string{"given_name", "family_name", "joined_on", "left_on", "status", "department", "fee_type", "id"}

const (
	maxImportFile   = 2 << 20
	maxImportSheets = 64
)

// importPreview is what vos reads of a preview. The cells of faulty rows,
// the sample rows, the old and new values of changes and the names of the
// sheets are not decoded: vos never shows cell contents or sheet names, so
// they cannot end up in the terminal's history. Of the sheets it counts
// the entries only.
type importPreview struct {
	Sheets    []json.RawMessage `json:"sheets"`
	Sheet     int               `json:"sheet"`
	Mapping   map[string]string `json:"mapping"`
	Missing   []string          `json:"missing"`
	Rows      int               `json:"rows"`
	New       int               `json:"new"`
	UnknownID int               `json:"unknown_id"`
	Updated   int               `json:"updated"`
	Unchanged int               `json:"unchanged"`
	Existing  int               `json:"existing"`
	Invalid   int               `json:"invalid"`
	// Departments rows add a department membership.
	Departments int `json:"departments"`
	Errors      []struct {
		Line  int    `json:"line"`
		Field string `json:"field"`
		Code  string `json:"code"`
	} `json:"errors"`
	ErrorsTruncated bool `json:"errors_truncated"`
	Changes         []struct {
		Line  int    `json:"line"`
		Field string `json:"field"`
	} `json:"changes"`
	ChangesTruncated bool   `json:"changes_truncated"`
	Digest           string `json:"digest"`
}

// mapFlags collects the repeatable --map field=Column.
type mapFlags []string

func (m *mapFlags) String() string     { return strings.Join(*m, " ") }
func (m *mapFlags) Set(v string) error { *m = append(*m, v); return nil }

// importMembers runs `vos import members`: the same preview and import as
// the import wizard of the web interface. It shows the mapping, the
// summary, the changed fields by line and the errors by line, field and
// code, and imports only a file without errors, after a fresh
// confirmation the core asks for.
func (c *cli) importMembers(args []string) error {
	set, flagURL := flags("import")
	file := set.String("file", "", "CSV, XLSX or ODS file")
	sep := set.String("sep", "", "CSV only: , ; or tab")
	sheet := set.Int("sheet", 1, "XLSX and ODS only: the number of the sheet, from 1")
	var mapArgs mapFlags
	set.Var(&mapArgs, "map", "field=Column, repeatable")
	dryRun := set.Bool("dry-run", false, "stop after the preview")
	pos, err := parse(set, args, 1)
	if err != nil {
		return err
	}
	given := map[string]bool{}
	set.Visit(func(f *flag.Flag) { given[f.Name] = true })
	switch {
	case pos[0] != "members":
		return usagef("import: unknown kind %q: want members", pos[0])
	case *file == "":
		return usagef("import: --file is required")
	case given["sep"] && exportSeps[*sep] == "":
		return usagef(`import: unknown separator %q: want ",", ";" or tab`, *sep)
	case given["sheet"] && (*sheet < 1 || *sheet > maxImportSheets):
		return usagef("import: --sheet %d: want a number from 1 to %d", *sheet, maxImportSheets)
	}
	overrides := map[string]string{}
	for _, m := range mapArgs {
		field, col, ok := strings.Cut(m, "=")
		field = strings.TrimSpace(field)
		switch {
		case !ok:
			return usagef("import: --map %q: want field=Column", m)
		case !slices.Contains(importFields, field):
			return usagef("import: unknown field %q in --map: want %s", field, strings.Join(importFields, ", "))
		}
		if _, twice := overrides[field]; twice {
			return usagef("import: --map names %s twice", field)
		}
		overrides[field] = strings.TrimSpace(col)
	}

	data, err := readImportFile(*file)
	if err != nil {
		return err
	}
	// The core reads a zip archive as XLSX or ODS, anything else as CSV.
	if given["sheet"] && !bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		return usagef("import: --sheet is for XLSX and ODS files only; %s is read as CSV", *file)
	}
	cl, err := c.signedIn(*flagURL)
	if err != nil {
		return err
	}
	upload := formFile{field: "file", name: "members" + strings.ToLower(filepath.Ext(*file)), data: data}
	form := func(mapping map[string]string, digest string) ([][2]string, error) {
		var fields [][2]string
		if given["sep"] {
			fields = append(fields, [2]string{"sep", exportSeps[*sep]})
		}
		if given["sheet"] {
			fields = append(fields, [2]string{"sheet", strconv.Itoa(*sheet - 1)})
		}
		if mapping != nil {
			b, err := json.Marshal(mapping)
			if err != nil {
				return nil, err
			}
			fields = append(fields, [2]string{"mapping", string(b)})
		}
		if digest != "" {
			fields = append(fields, [2]string{"digest", digest})
		}
		return fields, nil
	}
	preview := func(mapping map[string]string) (*importPreview, error) {
		fields, err := form(mapping, "")
		if err != nil {
			return nil, err
		}
		var p importPreview
		if err := cl.upload(c.ctx, importPath+"/preview", fields, upload, &p); err != nil {
			return nil, importError(err)
		}
		return &p, nil
	}

	// The core suggests a mapping; --map changes only the fields it names.
	p, err := preview(nil)
	if err != nil {
		return err
	}
	if len(overrides) > 0 {
		m := maps.Clone(p.Mapping)
		if m == nil {
			m = map[string]string{}
		}
		for field, col := range overrides {
			if col == "" {
				delete(m, field)
			} else {
				m[field] = col
			}
		}
		if p, err = preview(m); err != nil {
			return err
		}
	}
	c.printPreview(p)

	problems := len(p.Missing) > 0 || p.Invalid > 0
	switch {
	case *dryRun && problems:
		return errors.New("the file cannot be imported like this; fix it or the mapping (--map)")
	case *dryRun:
		return nil
	case problems:
		return errors.New("nothing was imported; fix the file or the mapping (--map) first, --dry-run shows the preview only")
	case p.New == 0 && p.Updated == 0 && p.Departments == 0:
		fmt.Fprintln(c.stdout, "Nothing to import: the file has no new or changed members.")
		return nil
	}

	fields, err := form(p.Mapping, p.Digest)
	if err != nil {
		return err
	}
	var res struct {
		Created     int `json:"created"`
		Updated     int `json:"updated"`
		Skipped     int `json:"skipped"`
		Departments int `json:"departments"`
	}
	if err := c.withReauth(cl, func() error { return cl.upload(c.ctx, importPath, fields, upload, &res) }); err != nil {
		if isBareForbidden(err) {
			return errImportLeaveForbidden
		}
		return importError(err)
	}
	fmt.Fprintf(c.stdout, "Imported: %d created, %d updated, %d skipped (already in the register or unchanged).\n", res.Created, res.Updated, res.Skipped)
	if res.Departments > 0 {
		fmt.Fprintf(c.stdout, "Department memberships added: %d.\n", res.Departments)
	}
	return nil
}

// errImportLeaveForbidden explains a 403 of the import that names no
// right: a leaving date in the file is for a member whose account holds
// roles the actor may not withdraw (errLeaveForbidden).
var errImportLeaveForbidden = errors.New("not allowed: a leaving date in the file is for a member whose account holds roles you may not withdraw (such as administration); nothing was imported, ask an administrator to record that leaving")

// readImportFile reads at most one byte more than the core takes, so a
// larger file fails here, before anything is sent.
func readImportFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxImportFile+1))
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", path, err)
	}
	if len(data) > maxImportFile {
		return nil, fmt.Errorf("%s is larger than 2 MiB; split it into several files", path)
	}
	return data, nil
}

// printPreview writes the preview to stderr: the sheet read by number,
// the mapping, the required fields without a column, the summary and the
// errors without contents.
func (c *cli) printPreview(p *importPreview) {
	w := c.stderr
	if len(p.Sheets) > 1 {
		fmt.Fprintf(w, "Sheet %d of %d read; --sheet chooses another.\n", p.Sheet+1, len(p.Sheets))
	}
	fmt.Fprintln(w, "Columns:")
	for _, f := range importFields {
		col := "(none)"
		if h := p.Mapping[f]; h != "" {
			col = printable(h)
		}
		fmt.Fprintf(w, "  %-12s %s\n", f, col)
	}
	if len(p.Missing) > 0 {
		missing := make([]string, len(p.Missing))
		for i, f := range p.Missing {
			missing[i] = printable(f)
		}
		fmt.Fprintf(w, "Required fields without a column: %s\n", strings.Join(missing, ", "))
		fmt.Fprintf(w, "Rows: %d (not checked while a required field has no column)\n", p.Rows)
		return
	}
	unknown := ""
	if p.UnknownID > 0 {
		unknown = fmt.Sprintf(" (%d with an id not in the register)", p.UnknownID)
	}
	fmt.Fprintf(w, "Rows: %d (%d new%s, %d changed, %d unchanged, %d already in the register, %d with errors)\n",
		p.Rows, p.New, unknown, p.Updated, p.Unchanged, p.Existing, p.Invalid)
	if p.UnknownID > 0 {
		fmt.Fprintln(w, "Rows with an id not in the register are created as new members with a new id; they may be people erased on request.")
	}
	if p.Departments > 0 {
		fmt.Fprintf(w, "Department memberships to add: %d\n", p.Departments)
	}
	c.printChanges(p)
	if len(p.Errors) == 0 {
		return
	}
	fmt.Fprintln(w, "Errors:")
	for _, e := range p.Errors {
		field := "(row)"
		if e.Field != "" {
			field = printable(e.Field)
		}
		fmt.Fprintf(w, "  line %-6d %-12s %s\n", e.Line, field, printable(e.Code))
	}
	if p.ErrorsTruncated {
		fmt.Fprintf(w, "Only the first %d errors are listed.\n", len(p.Errors))
	}
}

// printChanges lists the changed fields per line, never their values.
func (c *cli) printChanges(p *importPreview) {
	if len(p.Changes) == 0 {
		return
	}
	w := c.stderr
	fmt.Fprintln(w, "Changes:")
	for i := 0; i < len(p.Changes); {
		line := p.Changes[i].Line
		var fields []string
		for ; i < len(p.Changes) && p.Changes[i].Line == line; i++ {
			fields = append(fields, printable(p.Changes[i].Field))
		}
		fmt.Fprintf(w, "  line %d: %s\n", line, strings.Join(fields, ", "))
	}
	if p.ChangesTruncated {
		fmt.Fprintf(w, "Only the first %d changed fields are listed.\n", len(p.Changes))
	}
}

// printable replaces control and format characters, so a column header
// can neither steer the terminal nor turn the line around (bidi controls).
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == unicode.ReplacementChar {
			return '?'
		}
		return r
	}, s)
}

// importFileErrors are the messages for a file the core refuses.
var importFileErrors = map[string]string{
	"invalid_xlsx":       "the file cannot be read as XLSX; is it damaged, protected with a password or an old .xls file? Save it again as .xlsx, .ods or CSV",
	"xlsx_too_large":     "the XLSX file holds more data than the import reads; delete other sheets or save the list as CSV",
	"invalid_ods":        "the file cannot be read as ODS; is it damaged or protected with a password? Save it again as .ods, .xlsx or CSV",
	"ods_too_large":      "the ODS file holds more data than the import reads; delete repeated or other content or save the list as CSV",
	"invalid_sheet":      "the file has no such sheet (--sheet counts from 1)",
	"empty_file":         "the file is empty",
	"too_many_rows":      "the file has more than 5000 rows; split it into several files",
	"too_many_columns":   "the file has more than 50 columns; delete columns you do not need",
	"header_too_long":    "a column header is longer than 100 characters",
	"duplicate_header":   "two columns have the same header; rename one of them",
	"invalid_csv":        "the file cannot be read as CSV; check quotes and the separator (--sep)",
	"invalid_rows":       "the file has rows with errors; nothing was imported",
	"mapping_incomplete": "a required field has no column; nothing was imported",
}

// importError turns the refusals of the import API into messages for
// people; everything else goes to describe.
func importError(err error) error {
	var ae *apiError
	if !errors.As(err, &ae) {
		return err
	}
	switch {
	case ae.status == http.StatusConflict && ae.code == "last_admin":
		return errors.New("a leaving date in the file is for the last administrator; nothing was imported")
	case ae.status == http.StatusConflict && ae.code == "digest_mismatch":
		return errors.New("the file or the member register changed since the preview; nothing was imported, run the command again")
	case ae.status == http.StatusRequestEntityTooLarge:
		return errors.New("the file is larger than 2 MiB; split it into several files")
	case ae.status == http.StatusUnprocessableEntity && importFileErrors[ae.code] != "":
		msg := importFileErrors[ae.code]
		if line := ae.fields["line"]; line != "" {
			msg += " (line " + printable(line) + ")"
		}
		return errors.New(msg)
	case ae.status == http.StatusBadRequest && ae.code == "invalid" && len(ae.fields) > 0:
		var parts []string
		for _, f := range slices.Sorted(maps.Keys(ae.fields)) {
			switch ae.fields[f] {
			case "unknown":
				parts = append(parts, f+": the file has no such column")
			case "repeated":
				parts = append(parts, f+": the column is mapped to another field too")
			default:
				parts = append(parts, f+": "+ae.fields[f])
			}
		}
		return errors.New("--map does not fit the file (" + printable(strings.Join(parts, "; ")) + ")")
	}
	return err
}
