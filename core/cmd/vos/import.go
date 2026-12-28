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
	"time"
	"unicode"
)

const importPath = "/api/v1/club-import/members"

// importFields are the target fields of the member import in the order of
// the core (clubimport.Fields); maxImportFile is vostable.MaxFileSize,
// maxImportSheets vostable.MaxSheets.
var importFields = []string{"given_name", "family_name", "joined_on", "left_on", "status", "department", "fee_type",
	"member_number", "email", "phone", "street", "postal_code", "city", "country", "id"}

// importDetails are those of importFields a club turns on or off
// (members.ImportOptional).
var importDetails = []string{"member_number", "email", "phone", "street", "postal_code", "city", "country"}

const (
	maxImportFile   = 2 << 20
	maxImportSheets = 64
)

// importPreview is what vos reads of a preview. The cells of faulty rows,
// the sample rows, the old and new values of changes, the examples of the
// questions, the names, numbers and details in the lists of rows and the names of
// the sheets are not decoded: vos never shows cell contents or sheet names, so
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
	Omitted   int               `json:"omitted"`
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
	ChangesTruncated bool         `json:"changes_truncated"`
	Disabled         []string     `json:"disabled"`
	Enabling         []string     `json:"enabling"`
	WithoutContacts  int          `json:"without_contacts"`
	ExistingContacts int          `json:"existing_contacts"`
	ContactRows      []importLine `json:"contact_rows"`
	Questions        struct {
		JoinedOn   *importQuestion `json:"joined_on"`
		PostalCode *importQuestion `json:"postal_code"`
		Phone      *importQuestion `json:"phone"`
	} `json:"questions"`
	Duplicates []struct {
		Line int  `json:"line"`
		Open bool `json:"open"`
	} `json:"duplicates"`
	CheckPhones     []importLine `json:"check_phones"`
	NameWarnings    []importLine `json:"name_warnings"`
	ConfirmNames    int          `json:"confirm_names"`
	NumberHint      bool         `json:"number_hint"`
	CombinedAddress int          `json:"combined_address"`
	// Lists are cut at 100 rows.
	ContactRowsTruncated  bool   `json:"contact_rows_truncated"`
	DuplicatesTruncated   bool   `json:"duplicates_truncated"`
	CheckPhonesTruncated  bool   `json:"check_phones_truncated"`
	NameWarningsTruncated bool   `json:"name_warnings_truncated"`
	Digest                string `json:"digest"`
}

type importQuestion struct {
	Count int `json:"count"`
}

type importLine struct {
	Line int `json:"line"`
}

// listFlag collects a repeatable flag.
type listFlag []string

func (l *listFlag) String() string     { return strings.Join(*l, " ") }
func (l *listFlag) Set(v string) error { *l = append(*l, v); return nil }

// importAnswers are the answers to the questions of the import
// (clubimport.Answers).
type importAnswers struct {
	JoinedOn   string                     `json:"joined_on,omitempty"`
	FillPostal bool                       `json:"fill_postal,omitempty"`
	FillPhone  bool                       `json:"fill_phone,omitempty"`
	Enable     []string                   `json:"enable,omitempty"`
	Rows       map[string]importRowAnswer `json:"rows,omitempty"`
}

type importRowAnswer struct {
	JoinedOn string `json:"joined_on,omitempty"`
	Omit     bool   `json:"omit,omitempty"`
	Distinct bool   `json:"distinct,omitempty"`
}

// addRows adds the values of --row-date (LINE=DATE), --distinct and --omit
// (LINE). A line may have a date and be distinct.
func (a *importAnswers) addRows(dates, distinct, omit []string) error {
	add := func(flag, line string, r importRowAnswer) error {
		n, err := strconv.Atoi(line)
		if err != nil || n < 1 {
			return usagef("import: %s %q: want the number of a line", flag, line)
		}
		line = strconv.Itoa(n)
		if have, twice := a.Rows[line]; twice {
			if !r.Distinct || have.Distinct {
				return usagef("import: --row-date, --distinct and --omit name line %s twice; only --row-date and --distinct go together", line)
			}
			r.JoinedOn = have.JoinedOn
		}
		if a.Rows == nil {
			a.Rows = map[string]importRowAnswer{}
		}
		a.Rows[line] = r
		return nil
	}
	for _, v := range dates {
		line, date, _ := strings.Cut(v, "=")
		if !isImportDate(date) {
			return usagef("import: --row-date %q: want LINE=YYYY-MM-DD", v)
		}
		if err := add("--row-date", line, importRowAnswer{JoinedOn: date}); err != nil {
			return err
		}
	}
	for _, line := range distinct {
		if err := add("--distinct", line, importRowAnswer{Distinct: true}); err != nil {
			return err
		}
	}
	for _, line := range omit {
		if err := add("--omit", line, importRowAnswer{Omit: true}); err != nil {
			return err
		}
	}
	return nil
}

func isImportDate(v string) bool {
	_, err := time.Parse(time.DateOnly, v)
	return err == nil
}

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
	var mapArgs, rowDates, distinct, omit, enable listFlag
	var answers importAnswers
	set.Var(&mapArgs, "map", "field=Column, repeatable")
	set.StringVar(&answers.JoinedOn, "joined-on", "", "YYYY-MM-DD: the joining date of rows without one")
	set.BoolVar(&answers.FillPostal, "fill-postal", false, "add the leading zero to German postal codes of four digits")
	set.BoolVar(&answers.FillPhone, "fill-phone", false, "add the leading zero to phone numbers that start neither with 0 nor +")
	set.Var(&enable, "enable", "field: turn this detail on in the club with the import, repeatable")
	set.Var(&rowDates, "row-date", "LINE=YYYY-MM-DD: own joining date of a duplicate row, repeatable")
	set.Var(&distinct, "distinct", "LINE: a duplicate row is another person, give it for every one of them, repeatable")
	confirmNames := set.Int("confirm-names", 0, "N: create N new members although their names are in the member list")
	set.Var(&omit, "omit", "LINE: leave out a duplicate row, repeatable")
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
	case given["joined-on"] && !isImportDate(answers.JoinedOn):
		return usagef("import: --joined-on %q: want YYYY-MM-DD", answers.JoinedOn)
	case given["confirm-names"] && *confirmNames < 1:
		return usagef("import: --confirm-names %d: want the number the preview names", *confirmNames)
	}
	if err := answers.addRows(rowDates, distinct, omit); err != nil {
		return err
	}
	for _, f := range enable {
		if !slices.Contains(importDetails, f) {
			return usagef("import: --enable %q: want %s", f, strings.Join(importDetails, ", "))
		}
	}
	answers.Enable = enable
	options, err := json.Marshal(answers)
	if err != nil {
		return err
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
		if string(options) != "{}" {
			fields = append(fields, [2]string{"options", string(options)})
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
	off := p.stayOff()
	switch {
	case problems && p.Questions.JoinedOn != nil && answers.JoinedOn == "":
		return errors.New("nothing was imported; rows have no joining date: give one for all of them with --joined-on")
	case len(off) > 0:
		// The web interface asks for a yes or no.
		yes, no := make([]string, len(off)), make([]string, len(off))
		for i, f := range off {
			yes[i], no[i] = "--enable "+f, "--map "+f+"="
		}
		return fmt.Errorf("nothing was imported; the club has turned off details in the file: turn them on with the import (%s), or leave them out (%s)", strings.Join(yes, " "), strings.Join(no, " "))
	case *dryRun && problems:
		return errors.New("the file cannot be imported like this; fix it or the mapping (--map)")
	case *dryRun:
		return nil
	case problems:
		return errors.New("nothing was imported; fix the file or the mapping (--map) first, --dry-run shows the preview only")
	case p.New == 0 && p.Updated == 0 && p.Departments == 0:
		fmt.Fprintln(c.stdout, "Nothing to import: the file has no new or changed members.")
		return nil
	case p.ConfirmNames > 0 && *confirmNames != p.ConfirmNames:
		return fmt.Errorf("nothing was imported; the names of %d new rows are in the member list already: if they are new members all the same, confirm it with --confirm-names %d", p.ConfirmNames, p.ConfirmNames)
	}

	fields, err := form(p.Mapping, p.Digest)
	if err != nil {
		return err
	}
	if p.ConfirmNames > 0 {
		fields = append(fields, [2]string{"confirm_names", strconv.Itoa(p.ConfirmNames)})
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
	fmt.Fprintf(c.stdout, "Imported: %d created, %d updated, %d skipped (already in the member list or unchanged).\n", res.Created, res.Updated, res.Skipped)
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
		fmt.Fprintf(w, "  %-13s %s\n", f, col)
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
		unknown = fmt.Sprintf(" (%d with an id not in the member list)", p.UnknownID)
	}
	fmt.Fprintf(w, "Rows: %d (%d new%s, %d changed, %d unchanged, %d already in the member list, %d with errors)\n",
		p.Rows, p.New, unknown, p.Updated, p.Unchanged, p.Existing, p.Invalid)
	if p.Omitted > 0 {
		fmt.Fprintf(w, "Rows left out (--omit): %d\n", p.Omitted)
	}
	if p.UnknownID > 0 {
		fmt.Fprintln(w, "Rows with an id not in the member list are created as new members with a new id; they may be people erased on request.")
	}
	if p.Departments > 0 {
		fmt.Fprintf(w, "Department memberships to add: %d\n", p.Departments)
	}
	c.printNotes(p)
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
		fmt.Fprintf(w, "  line %-6d %-13s %s\n", e.Line, field, printable(e.Code))
	}
	if p.ErrorsTruncated {
		fmt.Fprintf(w, "Only the first %d errors are listed.\n", len(p.Errors))
	}
}

// stayOff are the details with values that the import does not turn on.
func (p *importPreview) stayOff() []string {
	var off []string
	for _, f := range p.Disabled {
		if !slices.Contains(p.Enabling, f) {
			off = append(off, printable(f))
		}
	}
	return off
}

// exportToEdit is the way to a file whose rows change members. It runs as
// printed: the contact columns exist only while the club has them turned
// on, so editColumns tells to add them.
const (
	exportToEdit = "vos export members --columns id,given_name,family_name,joined_on --out members-export.csv"
	editColumns  = "add the columns to edit to --columns, such as email if the club has it turned on"
)

// printNotes says what the import asks or warns about, with counts and
// lines, never with a value.
func (c *cli) printNotes(p *importPreview) {
	w := c.stderr
	if off := p.stayOff(); len(off) > 0 {
		fmt.Fprintf(w, "Turned off in the club: %s\n", strings.Join(off, ", "))
	}
	if len(p.Enabling) > 0 {
		fmt.Fprintf(w, "The import turns on in the club: %s\n", printable(strings.Join(p.Enabling, ", ")))
	}
	if p.WithoutContacts > 0 {
		fmt.Fprintf(w, "Rows whose contact data is not imported: %d\n", p.WithoutContacts)
		printLines(w, "Contact data left out", linesOf(p.ContactRows), p.ContactRowsTruncated)
	}
	if p.ExistingContacts > 0 {
		fmt.Fprintf(w, "People already in the member list among them: %d. To add it, export them (%s; %s), fill in the data there and import that file.\n", p.ExistingContacts, exportToEdit, editColumns)
	}
	if q := p.Questions.JoinedOn; q != nil {
		fmt.Fprintf(w, "Rows without a joining date: %d (--joined-on gives one for all)\n", q.Count)
	}
	if q := p.Questions.PostalCode; q != nil {
		fmt.Fprintf(w, "German postal codes of four digits: %d (--fill-postal adds the leading zero)\n", q.Count)
	}
	if q := p.Questions.Phone; q != nil {
		fmt.Fprintf(w, "Phone numbers without 0 or + at the start: %d (--fill-phone adds the leading zero)\n", q.Count)
	}
	var open []int
	for _, d := range p.Duplicates {
		if d.Open {
			open = append(open, d.Line)
		}
	}
	printLines(w, "Same name and joining date, --distinct for all of them, --row-date or --omit solves it", open, p.DuplicatesTruncated)
	var namesakes []int
	for _, e := range p.Errors {
		if e.Code == "namesake_in_register" {
			namesakes = append(namesakes, e.Line)
		}
	}
	printLines(w, "The member list has fewer people with this name and joining date than the file; leave out the lines of those still missing there (--omit), import, and only then add them in the browser", namesakes, p.ErrorsTruncated)
	printLines(w, "Phone numbers that start with 49, please check", linesOf(p.CheckPhones), p.CheckPhonesTruncated)
	printLines(w, "Warning: the name is in the member list with another joining date, these rows would add the person again", linesOf(p.NameWarnings), p.NameWarningsTruncated)
	if p.ConfirmNames > 0 {
		fmt.Fprintf(w, "New rows whose name is in the member list: %d; the import wants --confirm-names %d. To change people of the member list instead, export them (%s; %s), edit that file and import it.\n", p.ConfirmNames, p.ConfirmNames, exportToEdit, editColumns)
	}
	if p.NumberHint {
		fmt.Fprintln(w, "The membership numbers are numbers in the spreadsheet: leading zeros may be missing.")
	}
	if p.CombinedAddress > 0 {
		fmt.Fprintf(w, "Rows with postal code and place in one column: %d; the import does not split them.\n", p.CombinedAddress)
	}
}

func linesOf(rows []importLine) []int {
	out := make([]int, len(rows))
	for i, r := range rows {
		out[i] = r.Line
	}
	return out
}

func printLines(w io.Writer, text string, lines []int, truncated bool) {
	if len(lines) == 0 {
		return
	}
	more := ""
	if truncated {
		more = " and more"
	}
	fmt.Fprintf(w, "%s: line %s%s\n", text, strings.Trim(strings.ReplaceAll(fmt.Sprint(lines), " ", ", "), "[]"), more)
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
	"names_unconfirmed":  "new rows have names of the member list and are not confirmed; nothing was imported, run the command again",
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
		return errors.New("the file or the member list changed since the preview; nothing was imported, run the command again")
	case ae.status == http.StatusRequestEntityTooLarge:
		return errors.New("the file is larger than 2 MiB; split it into several files")
	case ae.status == http.StatusUnprocessableEntity && importFileErrors[ae.code] != "":
		msg := importFileErrors[ae.code]
		if line := ae.fields["line"]; line != "" {
			msg += " (line " + printable(line) + ")"
		}
		return errors.New(msg)
	case ae.status == http.StatusBadRequest && ae.code == "invalid" && ae.fields["options"] != "":
		return errors.New("--joined-on, --row-date, --distinct and --omit do not fit the file: --row-date is for duplicate rows with the date of --joined-on, --distinct and --omit for duplicate rows, and one row of each person stays")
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
