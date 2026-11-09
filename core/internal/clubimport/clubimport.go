// Package clubimport imports a member list from a CSV or XLSX file into the
// member register (docs/import.md) and keeps the state of the import
// wizard per account, so "Later" can offer to continue on the desk.
//
// It is the counterpart of package clubexport: a file it exported
// imports again unchanged. The file lives only in the memory of one
// request; nothing of it is stored, cached or written to disk. A preview
// checks every row and answers a digest of what an import would do; the
// import needs core.members.write, a freshly confirmed session and the
// same digest, and creates all new members or none. Logs and the audit
// log carry numbers, field names and codes only, never names or dates.
package clubimport

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/members"
	"codeberg.org/oerm/vereinos/core/internal/store"
)

// Paths of the API and of the page in the web UI.
const (
	Prefix   = "/api/v1/club-import"
	PagePath = "/verwaltung/import"
)

// Right is what every endpoint needs; an import also needs a fresh
// session.
const Right = access.MembersWrite

// ActionMembers is the audit action of an import of the member list.
const ActionMembers = "import.members"

// Limits of a file.
const (
	// MaxFileSize is the most bytes of the file.
	MaxFileSize = 2 << 20
	// MaxRows is the most data rows.
	MaxRows = 5000
	// MaxColumns is the most cells of a row.
	MaxColumns = 50
	// MaxCell is the most characters of a cell the import reads.
	MaxCell = 200
	// MaxHeader is the most characters of a column header, which the
	// wizard state may store.
	MaxHeader = 100
	// MaxErrors is the most errors a preview lists.
	MaxErrors = 100
	// SampleRows is how many rows a preview shows as a sample.
	SampleRows = 5
)

// Target fields.
const (
	FieldGivenName  = "given_name"
	FieldFamilyName = "family_name"
	FieldJoinedOn   = "joined_on"
	FieldLeftOn     = "left_on"
	FieldStatus     = "status"
)

// Fields are the target fields in the order of the UI; Required those
// every import needs a column for.
var (
	Fields   = []string{FieldGivenName, FieldFamilyName, FieldJoinedOn, FieldLeftOn, FieldStatus}
	Required = []string{FieldGivenName, FieldFamilyName, FieldJoinedOn}
)

// Separators are the field separators a request may name; "" means
// automatic.
var Separators = []string{"", ";", ",", "\t"}

// Error codes of a request, a mapping or a wizard state.
const (
	CodeUnknown  = "unknown"
	CodeTooLong  = "too_long"
	CodeRepeated = "repeated"
	CodeInvalid  = "invalid"
	CodeRequired = "required"
)

// Error codes of a row besides those of members.
const (
	CodeCellTooLong    = "cell_too_long"
	CodeInvalidStatus  = "invalid_status"
	CodeStatusConflict = "status_conflict"
)

// ValidationError names the invalid fields with a code each; it never
// carries the rejected values.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("clubimport: invalid input in %d field(s)", len(e.Fields))
}

// synonyms are the normalized column headers each field is suggested
// for, in the order of Fields.
var synonyms = map[string][]string{
	FieldGivenName:  {"givenname", "vorname", "vornamen", "rufname", "firstname", "forename", "first"},
	FieldFamilyName: {"familyname", "nachname", "familienname", "name", "zuname", "lastname", "surname", "last"},
	FieldJoinedOn:   {"joinedon", "eintritt", "eintrittsdatum", "eintrittam", "beitritt", "beitrittsdatum", "mitgliedseit", "joined", "joindate", "membersince"},
	FieldLeftOn:     {"lefton", "austritt", "austrittsdatum", "austrittam", "ausgetretenam", "left", "leavedate"},
	FieldStatus:     {"status", "mitgliedsstatus"},
}

// KnownHeader reports whether h is one of the headers Suggest knows for a
// field.
func KnownHeader(h string) bool {
	n := normalize(h)
	for _, f := range Fields {
		if slices.Contains(synonyms[f], n) {
			return true
		}
	}
	return false
}

// normalize lowers a header and keeps only letters and digits.
func normalize(h string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(h) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Mapping maps a target field to the header of its column. A field
// without a column is not in it.
type Mapping map[string]string

// Suggest maps every field to the leftmost header that is one of its
// synonyms and not yet taken. It is deterministic: the same header gives
// the same mapping.
func Suggest(header []string) Mapping {
	m := Mapping{}
	taken := make([]bool, len(header))
	for _, f := range Fields {
		for i, h := range header {
			if !taken[i] && h != "" && slices.Contains(synonyms[f], normalize(h)) {
				m[f] = h
				taken[i] = true
				break
			}
		}
	}
	return m
}

// check returns the codes per field of a mapping that names an unknown
// field, a header of more than MaxHeader characters or one header twice.
// With header it also needs every header to be one of the file.
func (m Mapping) check(header []string) map[string]string {
	fields := map[string]string{}
	used := map[string]string{}
	for f, h := range m {
		switch {
		case !slices.Contains(Fields, f):
			fields["mapping"] = CodeUnknown
		case h == "" || !utf8.ValidString(h) || utf8.RuneCountInString(h) > MaxHeader:
			fields[f] = CodeInvalid
		case header != nil && !slices.Contains(header, h):
			fields[f] = CodeUnknown
		case used[h] != "":
			fields[f] = CodeRepeated
			fields[used[h]] = CodeRepeated
		default:
			used[h] = f
		}
	}
	return fields
}

// Missing returns the required fields without a column.
func (m Mapping) Missing() []string {
	var out []string
	for _, f := range Required {
		if m[f] == "" {
			out = append(out, f)
		}
	}
	return out
}

// mapped returns the fields of m in the order of Fields.
func (m Mapping) mapped() []string {
	var out []string
	for _, f := range Fields {
		if m[f] != "" {
			out = append(out, f)
		}
	}
	return out
}

// Register is the member register (members.Service).
type Register interface {
	CheckImport(im members.ImportMember) (members.ImportMember, map[string]string)
	ImportKeys(ctx context.Context) (map[string]bool, error)
	Import(ctx context.Context, by audit.Actor, ms []members.ImportMember, summary members.ImportSummary) (created, skipped int, err error)
	Status(m members.Member) members.Status
	NamesIn(ctx context.Context, texts []string) ([]string, error)
}

// Rights tells whether an account holds a right (roles.Service); the desk
// source asks it.
type Rights interface {
	HasRight(ctx context.Context, principalID string, right access.Right) (bool, error)
}

// Options configures New.
type Options struct {
	Store   *store.Store
	Members Register
	// Logger defaults to slog.Default().
	Logger *slog.Logger
	// Now replaces time.Now; tests fix it.
	Now func() time.Time
	// Suggester asks the AI for a mapping; without it the suggestion is
	// unavailable.
	Suggester Suggester
}

// Service previews and runs imports and keeps the wizard states.
type Service struct {
	st        *store.Store
	members   Register
	log       *slog.Logger
	now       func() time.Time
	suggester Suggester
}

// New returns a service on the options.
func New(opts Options) (*Service, error) {
	if opts.Store == nil || opts.Members == nil {
		return nil, errors.New("clubimport: store and members are required")
	}
	s := &Service{st: opts.Store, members: opts.Members, log: opts.Logger, now: opts.Now, suggester: opts.Suggester}
	if s.log == nil {
		s.log = slog.Default()
	}
	if s.now == nil {
		s.now = time.Now
	}
	return s, nil
}

// RowError is one error of a row: the line, the target field ("" for the
// row as a whole), the code and the cells of the row as they are in the
// file, each cut to MaxCell characters.
type RowError struct {
	Line  int      `json:"line"`
	Field string   `json:"field"`
	Code  string   `json:"code"`
	Cells []string `json:"cells"`
}

// Preview is what an import of a file with a mapping would do.
type Preview struct {
	// Sep is the separator of a CSV file, "" for XLSX.
	Sep     string   `json:"sep"`
	Header  []string `json:"header"`
	Mapping Mapping  `json:"mapping"`
	// Missing are the required fields without a column; while there are
	// any, no row is checked.
	Missing []string `json:"missing"`
	Rows    int      `json:"rows"`
	// New rows would be created, Existing ones are in the register
	// already and would be skipped, Invalid ones have errors.
	New      int `json:"new"`
	Existing int `json:"existing"`
	Invalid  int `json:"invalid"`
	// Errors holds at most MaxErrors entries, ErrorsTruncated tells
	// whether there were more.
	Errors          []RowError `json:"errors"`
	ErrorsTruncated bool       `json:"errors_truncated"`
	// Sample are the first SampleRows rows, cut like the cells of errors.
	Sample [][]string `json:"sample"`
	// Digest identifies mapping and rows; an import needs the same.
	Digest string `json:"digest"`

	members []members.ImportMember
}

// Analyze checks the rows of t with mapping m, or with the suggestion
// when m is nil.
func (s *Service) Analyze(ctx context.Context, t *Table, m Mapping) (*Preview, error) {
	if m == nil {
		m = Suggest(t.Header)
	}
	if fields := m.check(t.Header); len(fields) > 0 {
		return nil, &ValidationError{Fields: fields}
	}
	sep := ""
	if t.Sep != 0 {
		sep = string(t.Sep)
	}
	p := &Preview{Sep: sep, Header: t.Header, Mapping: m, Missing: m.Missing(), Rows: len(t.Rows),
		Errors: []RowError{}, Sample: [][]string{}}
	if p.Missing == nil {
		p.Missing = []string{}
	}
	for _, r := range t.Rows[:min(SampleRows, len(t.Rows))] {
		p.Sample = append(p.Sample, cut(r.Cells))
	}
	col := map[string]int{}
	for _, f := range Fields {
		col[f] = slices.Index(t.Header, m[f])
	}
	digest := sha256.New()
	// Mapping and values are length-prefixed by JSON, so no two inputs
	// write the same bytes.
	enc := json.NewEncoder(digest)
	_ = enc.Encode(struct {
		V       int
		Fields  []string
		Headers []string
	}{1, m.mapped(), mappedHeaders(m)})

	if len(p.Missing) > 0 {
		p.Digest = hex.EncodeToString(digest.Sum(nil))
		return p, nil
	}
	existing, err := s.members.ImportKeys(ctx)
	if err != nil {
		return nil, fmt.Errorf("clubimport: preview: %w", err)
	}
	seen := map[string]bool{}
	for _, r := range t.Rows {
		values := map[string]string{}
		for _, f := range m.mapped() {
			values[f] = strings.TrimSpace(undefuse(r.Cell(col[f])))
		}
		_ = enc.Encode([]string{values[FieldGivenName], values[FieldFamilyName], values[FieldJoinedOn], values[FieldLeftOn], values[FieldStatus]})
		im, codes := s.checkRow(values)
		key := members.ImportKey(im.GivenName, im.FamilyName, im.JoinedOn)
		if len(codes) == 0 && seen[key] {
			codes = map[string]string{"": members.CodeDuplicateInFile}
		}
		if len(codes) > 0 {
			p.Invalid++
			for _, f := range append([]string{""}, Fields...) {
				if code, ok := codes[f]; ok {
					p.addError(r, f, code)
				}
			}
			continue
		}
		seen[key] = true
		if existing[key] {
			p.Existing++
		} else {
			p.New++
		}
		p.members = append(p.members, im)
	}
	p.Digest = hex.EncodeToString(digest.Sum(nil))
	return p, nil
}

func mappedHeaders(m Mapping) []string {
	var out []string
	for _, f := range m.mapped() {
		out = append(out, m[f])
	}
	return out
}

// addError lists an error of row r; its cells are cut only when the
// error is listed.
func (p *Preview) addError(r Row, field, code string) {
	if len(p.Errors) == MaxErrors {
		p.ErrorsTruncated = true
		return
	}
	p.Errors = append(p.Errors, RowError{Line: r.Line, Field: field, Code: code, Cells: cut(r.Cells)})
}

// checkRow turns the mapped values of a row into a member and checks it:
// cell length, dates, the rules of members and the status against the
// leaving date.
func (s *Service) checkRow(values map[string]string) (members.ImportMember, map[string]string) {
	codes := map[string]string{}
	for f, v := range values {
		if runeOffset(v, MaxCell) < len(v) {
			codes[f] = CodeCellTooLong
		}
	}
	if len(codes) > 0 {
		return members.ImportMember{}, codes
	}
	im := members.ImportMember{GivenName: values[FieldGivenName], FamilyName: values[FieldFamilyName]}
	var ok bool
	if im.JoinedOn, ok = parseDate(values[FieldJoinedOn]); !ok {
		codes[FieldJoinedOn] = members.CodeInvalidDate
	}
	if im.LeftOn, ok = parseDate(values[FieldLeftOn]); !ok {
		codes[FieldLeftOn] = members.CodeInvalidDate
	}
	im, mcodes := s.members.CheckImport(im)
	for f, c := range mcodes {
		if codes[f] == "" {
			codes[f] = c
		}
	}
	if code := s.checkStatus(values[FieldStatus], im.LeftOn); code != "" && codes[FieldLeftOn] == "" {
		codes[FieldStatus] = code
	}
	return im, codes
}

// checkStatus compares a status cell with the status the leaving date
// gives today; an empty cell is fine.
func (s *Service) checkStatus(v, leftOn string) string {
	var st members.Status
	switch strings.ToLower(v) {
	case "":
		return ""
	case "active", "aktiv":
		st = members.StatusActive
	case "left", "ausgetreten":
		st = members.StatusLeft
	default:
		return CodeInvalidStatus
	}
	if st != s.members.Status(members.Member{LeftOn: leftOn}) {
		return CodeStatusConflict
	}
	return ""
}

var germanDate = regexp.MustCompile(`^(\d{1,2})\.(\d{1,2})\.(\d{4})$`)

// parseDate reads YYYY-MM-DD or DD.MM.YYYY (day and month also with one
// digit) and returns YYYY-MM-DD. It only checks the form; members checks
// the calendar day. "" stays "".
func parseDate(v string) (string, bool) {
	if v == "" {
		return "", true
	}
	if m := germanDate.FindStringSubmatch(v); m != nil {
		day, _ := strconv.Atoi(m[1])
		month, _ := strconv.Atoi(m[2])
		return fmt.Sprintf("%s-%02d-%02d", m[3], month, day), true
	}
	if len(v) == len(time.DateOnly) && v[4] == '-' && v[7] == '-' {
		return v, true
	}
	return v, false
}

// undefuse takes off the apostrophe the export puts before a cell that
// starts like a formula (clubexport.defuse), so its files import
// unchanged.
func undefuse(v string) string {
	if len(v) > 1 && v[0] == '\'' && strings.ContainsRune("=+-@\t\r", rune(v[1])) {
		return v[1:]
	}
	return v
}

// cut returns the cells, each with at most MaxCell characters.
func cut(cells []string) []string {
	out := make([]string, len(cells))
	for i, c := range cells {
		if n := runeOffset(c, MaxCell); n < len(c) {
			c = c[:n] + "…"
		}
		out[i] = c
	}
	return out
}

// runeOffset returns the byte offset of the n-th character of s (counting
// from 0), or len(s) if s has no more than n characters. It reads at most
// n characters.
func runeOffset(s string, n int) int {
	for i := range s {
		if n == 0 {
			return i
		}
		n--
	}
	return len(s)
}

// Import checks t with m again and imports it if the digest is still
// want and no row has an error. by is recorded as the actor.
func (s *Service) Import(ctx context.Context, by audit.Actor, t *Table, m Mapping, want string) (created, skipped int, err error) {
	p, err := s.Analyze(ctx, t, m)
	if err != nil {
		return 0, 0, err
	}
	if p.Digest != want {
		return 0, 0, ErrDigestMismatch
	}
	if len(p.Missing) > 0 {
		return 0, 0, ErrMappingIncomplete
	}
	if p.Invalid > 0 {
		return 0, 0, ErrInvalidRows
	}
	columns := strings.Join(p.Mapping.mapped(), ",")
	rows := len(t.Rows)
	return s.members.Import(ctx, by, p.members, func(created, skipped int) audit.Entry {
		return audit.Entry{
			Actor:  by,
			Action: ActionMembers,
			Details: map[string]string{
				"count_created": strconv.Itoa(created),
				"count_skipped": strconv.Itoa(skipped),
				"columns":       columns,
				"rows":          strconv.Itoa(rows),
			},
		}
	})
}

// Errors of Import.
var (
	ErrDigestMismatch    = errors.New("clubimport: file or mapping changed since the preview")
	ErrMappingIncomplete = errors.New("clubimport: a required field has no column")
	ErrInvalidRows       = errors.New("clubimport: rows with errors")
)
