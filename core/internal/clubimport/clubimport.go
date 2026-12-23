// Package clubimport imports a member list from a CSV, XLSX or ODS file into the
// member register (docs/import.md) and keeps the state of the import
// wizard per account, so "Later" can offer to continue on the desk.
//
// It is the counterpart of package clubexport: a file it exported
// imports again unchanged. The file lives only in the memory of one
// request; nothing of it is stored, cached or written to disk. A preview
// checks every row and answers a digest of what an import would do; the
// import needs core.members.write, a freshly confirmed session and the
// same digest, and creates all new members and changes all recognized
// ones or none. A row is recognized only by the id of the register (the
// column id of the export); name and joining date only skip a row. A row
// may name a department and a fee type: a new member, and a known one
// never in that department, gets a membership from its joining date in
// the same transaction, through the one write of package departments.
// Logs
// and the audit log carry numbers, field names and codes only, never
// names, dates or ids.
package clubimport

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/departments"
	"vereinos.org/vereinos/core/internal/members"
	"vereinos.org/vereinos/core/internal/store"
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
	// MaxChanges is the most changes a preview lists.
	MaxChanges = 100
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
	FieldDepartment = "department"
	FieldFeeType    = "fee_type"
	FieldID         = "id"
)

// Fields are the target fields in the order of the UI; Required those
// every import needs a column for.
var (
	Fields   = []string{FieldGivenName, FieldFamilyName, FieldJoinedOn, FieldLeftOn, FieldStatus, FieldDepartment, FieldFeeType, FieldID}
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
	// The department of a row: no department has that name or path, more
	// than one has the name, or it has no fee type of that name.
	CodeUnknownDepartment   = "unknown_department"
	CodeAmbiguousDepartment = "ambiguous_department"
	CodeUnknownFeeType      = "unknown_fee_type"
	// CodeDepartmentAfterLeft: the membership would start on or after the
	// leaving date of the member.
	CodeDepartmentAfterLeft = "department_after_left"
	// CodeAmbiguousMember: a row without an id names a department, and
	// more than one member has its name and joining date; the import does
	// not guess whose membership it is.
	CodeAmbiguousMember = "ambiguous_member"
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
	FieldDepartment: {"department", "abteilung", "sparte", "section"},
	FieldFeeType:    {"feetype", "beitragsart", "beitragsgruppe", "tarif"},
	FieldID:         {"id", "mitgliedsid", "memberid"},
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
	DiffImport(m members.Member, im members.ImportMember, mapped []string, cfg members.FieldConfig, birthDateHidden bool) (members.ImportUpdate, []string, map[string]string)
	Fields(ctx context.Context) (members.FieldConfig, error)
	ImportRegister(ctx context.Context) ([]members.Member, error)
	ImportWith(ctx context.Context, by audit.Actor, ms []members.ImportMember, us []members.ImportUpdate, summary members.ImportSummary, after members.ImportAfter) (members.ImportResult, error)
	Status(m members.Member) members.Status
	NamesIn(ctx context.Context, texts []string) ([]string, error)
}

// Structure is the club structure (departments.Service): the import
// resolves departments and fee types and adds memberships through it.
type Structure interface {
	ImportView(ctx context.Context) (*departments.ImportView, error)
	AddTx(ctx context.Context, tx *sql.Tx, by audit.Actor, memberID string, nm departments.NewMembership, onlyIfNone bool) (bool, error)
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
	// Departments resolves the columns department and fee type; without it
	// a mapping of them is CodeUnknown.
	Departments Structure
}

// Service previews and runs imports and keeps the wizard states.
type Service struct {
	st        *store.Store
	members   Register
	log       *slog.Logger
	now       func() time.Time
	suggester Suggester
	structure Structure
}

// New returns a service on the options.
func New(opts Options) (*Service, error) {
	if opts.Store == nil || opts.Members == nil {
		return nil, errors.New("clubimport: store and members are required")
	}
	s := &Service{st: opts.Store, members: opts.Members, log: opts.Logger, now: opts.Now, suggester: opts.Suggester, structure: opts.Departments}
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

// Change is one field a recognized member would change: the line of the
// row, the field and the value in the register and in the file, each cut
// to MaxCell characters. Only the browser of the person who imports gets
// it, never a log or the audit log.
type Change struct {
	Line  int    `json:"line"`
	Field string `json:"field"`
	Old   string `json:"old"`
	New   string `json:"new"`
}

// Preview is what an import of a file with a mapping would do.
type Preview struct {
	// Format is csv, xlsx or ods.
	Format string `json:"format"`
	// Sheets are the names of the sheets of an XLSX or ODS file, empty for
	// CSV; Sheet is the index of the one read.
	Sheets []string `json:"sheets"`
	Sheet  int      `json:"sheet"`
	// Sep is the separator of a CSV file, "" for XLSX and ODS.
	Sep     string   `json:"sep"`
	Header  []string `json:"header"`
	Mapping Mapping  `json:"mapping"`
	// Missing are the required fields without a column; while there are
	// any, no row is checked.
	Missing []string `json:"missing"`
	Rows    int      `json:"rows"`
	// New rows would be created, UnknownID of them carry an id the
	// register does not have. Updated rows carry the id of a member and
	// would change it, Unchanged ones match it already. Existing rows
	// (without a known id) have the name and joining date of a member and
	// would be skipped. Invalid ones have errors.
	New       int `json:"new"`
	UnknownID int `json:"unknown_id"`
	Updated   int `json:"updated"`
	Unchanged int `json:"unchanged"`
	Existing  int `json:"existing"`
	Invalid   int `json:"invalid"`
	// Departments rows without errors would add a department membership:
	// new members, and known ones never in the department of the row.
	Departments int `json:"departments"`
	// Errors holds at most MaxErrors entries, ErrorsTruncated tells
	// whether there were more.
	Errors          []RowError `json:"errors"`
	ErrorsTruncated bool       `json:"errors_truncated"`
	// Changes holds at most MaxChanges changes of the updated rows,
	// ChangesTruncated tells whether there were more.
	Changes          []Change `json:"changes"`
	ChangesTruncated bool     `json:"changes_truncated"`
	// Sample are the first SampleRows rows, cut like the cells of errors.
	Sample [][]string `json:"sample"`
	// Digest identifies mapping and rows; an import needs the same.
	Digest string `json:"digest"`

	members []members.ImportMember
	updates []members.ImportUpdate
	// joins are the memberships to add, by index in members or by id of
	// an updated or existing member.
	joins       map[int]departments.NewMembership
	updateJoins map[string]departments.NewMembership
}

// rowResult is what Analyze found out about one row.
type rowResult struct {
	r     Row
	codes map[string]string
	im    members.ImportMember
	// For a row with the id of a member: the member, the update and the
	// fields it changes.
	member  *members.Member
	update  members.ImportUpdate
	changed []string
	// unknownID: the row has a valid id the register does not have.
	unknownID bool
	// existing: a row without a known id whose member the register has;
	// ambiguous: more than one member has its key.
	existing  bool
	ambiguous bool
	// department and feeType are the ids the row names; join tells whether
	// it adds a membership.
	department string
	feeType    string
	join       bool
}

// Input is what a preview and an import take besides the file. Mapping nil
// means the suggestion. BirthDateHidden tells that the actor may not see
// the date of birth (access.MembersBirthdate).
type Input struct {
	Mapping         Mapping
	BirthDateHidden bool
}

// Analyze checks the rows of t with mapping m, or with the suggestion
// when m is nil.
//
// A row with the id of a member is an update of that member; a row
// without an id or with an id the register does not have is new, or
// existing if a member has its name and joining date after the updates.
func (s *Service) Analyze(ctx context.Context, t *Table, in Input) (*Preview, error) {
	m := in.Mapping
	if m == nil {
		m = Suggest(t.Header)
	}
	fields := m.check(t.Header)
	if s.structure == nil {
		for _, f := range []string{FieldDepartment, FieldFeeType} {
			if m[f] != "" {
				fields[f] = CodeUnknown
			}
		}
	}
	if len(fields) > 0 {
		return nil, &ValidationError{Fields: fields}
	}
	sep := ""
	if t.Sep != 0 {
		sep = string(t.Sep)
	}
	sheets := t.Sheets
	if sheets == nil {
		sheets = []string{}
	}
	p := &Preview{Format: t.Format, Sheets: sheets, Sheet: t.Sheet, Sep: sep, Header: t.Header, Mapping: m, Missing: m.Missing(), Rows: len(t.Rows),
		Errors: []RowError{}, Changes: []Change{}, Sample: [][]string{}}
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
	mapped := m.mapped()
	digest := sha256.New()
	// Mapping and values are length-prefixed by JSON, so no two inputs
	// write the same bytes. Format and sheet bind an import to the sheet
	// of the preview.
	enc := json.NewEncoder(digest)
	_ = enc.Encode(struct {
		V       int
		Format  string
		Sheet   int
		Fields  []string
		Headers []string
	}{4, t.Format, t.Sheet, mapped, mappedHeaders(m)})

	if len(p.Missing) > 0 {
		p.Digest = hex.EncodeToString(digest.Sum(nil))
		return p, nil
	}
	register, err := s.members.ImportRegister(ctx)
	if err != nil {
		return nil, fmt.Errorf("clubimport: preview: %w", err)
	}
	cfg, err := s.members.Fields(ctx)
	if err != nil {
		return nil, fmt.Errorf("clubimport: preview: %w", err)
	}
	byID := make(map[string]members.Member, len(register))
	for _, mem := range register {
		byID[mem.ID] = mem
	}
	var view *departments.ImportView
	if s.structure != nil {
		if view, err = s.structure.ImportView(ctx); err != nil {
			return nil, fmt.Errorf("clubimport: preview: %w", err)
		}
	}

	results := make([]rowResult, 0, len(t.Rows))
	seenIDs := map[string]bool{}
	for _, r := range t.Rows {
		values := make([]string, len(Fields))
		byField := map[string]string{}
		for i, f := range Fields {
			if m[f] != "" {
				values[i] = strings.TrimSpace(undefuse(r.Cell(col[f])))
				byField[f] = values[i]
			}
		}
		_ = enc.Encode(values)
		res := rowResult{r: r}
		// checkRow checks the cells as they are, also for a recognized
		// member whose row changes nothing: a leaving date whose retention
		// has run out is retention_expired either way, because the
		// register must not keep that person.
		res.im, res.codes = s.checkRow(byField)
		id := byField[FieldID]
		switch {
		case id == "":
		case !members.ValidID(id):
			if res.codes[FieldID] == "" {
				res.codes[FieldID] = members.CodeInvalidID
			}
		case seenIDs[id]:
			res.codes[""] = members.CodeDuplicateInFile
		default:
			seenIDs[id] = true
			if mem, ok := byID[id]; ok {
				res.member = &mem
				// A change of the register after the preview changes the
				// digest.
				_ = enc.Encode(registerValues(mem, m))
			} else {
				res.unknownID = true
			}
		}
		leftOn := res.im.LeftOn
		if res.member != nil {
			if len(res.codes) == 0 {
				res.update, res.changed, res.codes = s.members.DiffImport(*res.member, res.im, mapped, cfg, in.BirthDateHidden)
				if res.codes == nil {
					res.codes = map[string]string{}
				}
			}
			if m[FieldLeftOn] == "" {
				leftOn = res.member.LeftOn
			}
		}
		if code := s.checkStatus(byField[FieldStatus], leftOn); code != "" && res.codes[FieldLeftOn] == "" && res.codes[FieldStatus] == "" {
			res.codes[FieldStatus] = code
		}
		if view != nil {
			// The trigger of migration 0040 would refuse the whole import.
			if res.member != nil && slices.Contains(res.changed, FieldJoinedOn) {
				if first := view.FirstStart(res.member.ID); first != "" && res.im.JoinedOn > first {
					res.codes[FieldJoinedOn] = members.CodeAfterDepartmentStart
				}
			}
			resolveDepartment(view, byField, &res)
			// The ids, not the names: a renamed department changes no row.
			_ = enc.Encode([]string{res.department, res.feeType})
		}
		results = append(results, res)
	}
	p.Digest = hex.EncodeToString(digest.Sum(nil))
	s.matchKeys(register, results)
	if view != nil {
		planJoins(view, register, results)
	}
	p.joins, p.updateJoins = map[int]departments.NewMembership{}, map[string]departments.NewMembership{}

	for _, res := range results {
		switch {
		case len(res.codes) > 0:
			p.Invalid++
			for _, f := range append([]string{""}, Fields...) {
				if code, ok := res.codes[f]; ok {
					p.addError(res.r, f, code)
				}
			}
		case res.member != nil && len(res.changed) == 0:
			p.Unchanged++
			p.addJoin(res, -1)
		case res.member != nil:
			p.Updated++
			p.addJoin(res, -1)
			p.updates = append(p.updates, res.update)
			for _, f := range res.changed {
				p.addChange(res.r.Line, f, fieldValue(*res.member, f), fieldValue(memberOf(res.im), f))
			}
		case res.existing:
			p.Existing++
			p.addJoin(res, len(p.members))
			p.members = append(p.members, res.im)
		default:
			p.New++
			if res.unknownID {
				p.UnknownID++
			}
			p.addJoin(res, len(p.members))
			p.members = append(p.members, res.im)
		}
	}
	return p, nil
}

// matchKeys compares names and joining dates (members.ImportKey) after
// the updates: a valid row without a known id that is in the file twice
// is CodeDuplicateInFile; an update that gives its member the key of
// another member or of such a row is CodeDuplicateMember; a row without a
// known id whose key a member has is existing, and ambiguous if more than
// one member has it.
//
// members.Import checks the same again in its transaction against the
// register then, which may have changed since the preview; this copy
// lets the preview name the rows.
func (s *Service) matchKeys(register []members.Member, results []rowResult) {
	keyOf := func(given, family, joined string) string { return members.ImportKey(given, family, joined) }
	final := make(map[string]string, len(register))
	for _, mem := range register {
		final[mem.ID] = keyOf(mem.GivenName, mem.FamilyName, mem.JoinedOn)
	}
	for _, res := range results {
		if res.member != nil && len(res.codes) == 0 {
			final[res.member.ID] = keyOf(res.im.GivenName, res.im.FamilyName, res.im.JoinedOn)
		}
	}
	count := make(map[string]int, len(final))
	for _, k := range final {
		count[k]++
	}
	rows := map[string]bool{}
	for i := range results {
		res := &results[i]
		if res.member != nil || len(res.codes) > 0 {
			continue
		}
		key := keyOf(res.im.GivenName, res.im.FamilyName, res.im.JoinedOn)
		if rows[key] {
			res.codes[""] = members.CodeDuplicateInFile
			continue
		}
		rows[key] = true
	}
	var refused []*members.Member
	for i := range results {
		res := &results[i]
		if res.member == nil || len(res.codes) > 0 {
			continue
		}
		mem := res.member
		key := final[mem.ID]
		if key != keyOf(mem.GivenName, mem.FamilyName, mem.JoinedOn) && (count[key] > 1 || rows[key]) {
			res.codes[""] = members.CodeDuplicateMember
			refused = append(refused, mem)
		}
	}
	// A refused update keeps the old key.
	for _, mem := range refused {
		count[final[mem.ID]]--
		count[keyOf(mem.GivenName, mem.FamilyName, mem.JoinedOn)]++
	}
	for i := range results {
		res := &results[i]
		if res.member == nil && len(res.codes) == 0 {
			n := count[keyOf(res.im.GivenName, res.im.FamilyName, res.im.JoinedOn)]
			res.existing, res.ambiguous = n > 0, n > 1
		}
	}
}

// resolveDepartment finds the department and fee type the cells of a row
// name, or sets a code. A fee type needs a department.
func resolveDepartment(view *departments.ImportView, values map[string]string, res *rowResult) {
	dept, fee := values[FieldDepartment], values[FieldFeeType]
	if res.codes[FieldDepartment] != "" || res.codes[FieldFeeType] != "" {
		return
	}
	if dept == "" {
		if fee != "" {
			res.codes[FieldFeeType] = CodeUnknownFeeType
		}
		return
	}
	id, err := view.Resolve(dept)
	switch {
	case errors.Is(err, departments.ErrAmbiguousDepartment):
		res.codes[FieldDepartment] = CodeAmbiguousDepartment
		return
	case err != nil:
		res.codes[FieldDepartment] = CodeUnknownDepartment
		return
	}
	res.department = id
	if fee == "" {
		return
	}
	if res.feeType, err = view.FeeType(id, fee); err != nil {
		res.codes[FieldFeeType] = CodeUnknownFeeType
	}
}

// planJoins decides which valid rows with a department add a membership
// from the joining date: a new member, and a known one (by id or by name
// and joining date) that has never been in the department. A membership
// must start before the leaving date. A row whose name and joining date
// more than one member has is CodeAmbiguousMember: members.ImportWith
// gives it no id either.
func planJoins(view *departments.ImportView, register []members.Member, results []rowResult) {
	key := func(given, family, joined string) string { return members.ImportKey(given, family, joined) }
	byKey := make(map[string]members.Member, len(register))
	for _, mem := range register {
		byKey[key(mem.GivenName, mem.FamilyName, mem.JoinedOn)] = mem
	}
	for _, res := range results {
		if res.member != nil && len(res.codes) == 0 {
			delete(byKey, key(res.member.GivenName, res.member.FamilyName, res.member.JoinedOn))
		}
	}
	for _, res := range results {
		if res.member != nil && len(res.codes) == 0 {
			mem := *res.member
			mem.GivenName, mem.FamilyName, mem.JoinedOn = res.im.GivenName, res.im.FamilyName, res.im.JoinedOn
			byKey[key(mem.GivenName, mem.FamilyName, mem.JoinedOn)] = mem
		}
	}
	for i := range results {
		res := &results[i]
		if res.department == "" || len(res.codes) > 0 {
			continue
		}
		var memberID string
		leftOn := res.im.LeftOn
		switch {
		case res.member != nil:
			memberID = res.member.ID
			if leftOn == "" {
				leftOn = res.member.LeftOn
			}
		case res.ambiguous:
			res.codes[FieldDepartment] = CodeAmbiguousMember
			continue
		case res.existing:
			mem := byKey[key(res.im.GivenName, res.im.FamilyName, res.im.JoinedOn)]
			memberID, leftOn = mem.ID, mem.LeftOn
		}
		switch {
		case memberID != "" && view.HasAny(memberID, res.department):
		case leftOn != "" && res.im.JoinedOn >= leftOn:
			res.codes[FieldDepartment] = CodeDepartmentAfterLeft
		default:
			res.join = true
		}
	}
}

// addJoin keeps the membership a row adds: by index in p.members for a
// new or existing row, else by the id of its member.
func (p *Preview) addJoin(res rowResult, index int) {
	if !res.join {
		return
	}
	p.Departments++
	nm := departments.NewMembership{DepartmentID: res.department, FeeTypeID: res.feeType, StartedOn: res.im.JoinedOn}
	if index >= 0 {
		p.joins[index] = nm
	} else {
		p.updateJoins[res.member.ID] = nm
	}
}

// registerValues are the values of member mem in the register for the
// fields of m; for status the leaving date it is checked against.
func registerValues(mem members.Member, m Mapping) []string {
	out := []string{mem.ID}
	for _, f := range []string{FieldGivenName, FieldFamilyName, FieldJoinedOn, FieldLeftOn} {
		if m[f] != "" || f == FieldLeftOn && m[FieldStatus] != "" {
			out = append(out, fieldValue(mem, f))
		} else {
			out = append(out, "")
		}
	}
	return out
}

func memberOf(im members.ImportMember) members.Member {
	return members.Member{GivenName: im.GivenName, FamilyName: im.FamilyName, JoinedOn: im.JoinedOn, LeftOn: im.LeftOn}
}

// fieldValue is the value of a target field of mem.
func fieldValue(mem members.Member, field string) string {
	switch field {
	case FieldGivenName:
		return mem.GivenName
	case FieldFamilyName:
		return mem.FamilyName
	case FieldJoinedOn:
		return mem.JoinedOn
	case FieldLeftOn:
		return mem.LeftOn
	}
	return ""
}

func mappedHeaders(m Mapping) []string {
	var out []string
	for _, f := range m.mapped() {
		out = append(out, m[f])
	}
	return out
}

// addChange lists a change of a field; the values are cut only when the
// change is listed.
func (p *Preview) addChange(line int, field, from, to string) {
	if len(p.Changes) == MaxChanges {
		p.ChangesTruncated = true
		return
	}
	c := cut([]string{from, to})
	p.Changes = append(p.Changes, Change{Line: line, Field: field, Old: c[0], New: c[1]})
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
// cell length, dates and the rules of members. The status is checked by
// Analyze, which knows the leaving date that results.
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

// Result is what Import did: the counts of members.Import and how many
// department memberships it added.
type Result struct {
	members.ImportResult
	Departments int
}

// Import checks t with in again and imports it if the digest is still
// want and no row has an error: it creates the new members and changes
// the recognized ones. by is recorded as the actor. Skipped counts the
// existing rows and the recognized ones without a change.
func (s *Service) Import(ctx context.Context, by audit.Actor, t *Table, in Input, want string) (Result, error) {
	p, err := s.Analyze(ctx, t, in)
	if err != nil {
		return Result{}, err
	}
	if p.Digest != want {
		return Result{}, ErrDigestMismatch
	}
	if len(p.Missing) > 0 {
		return Result{}, ErrMappingIncomplete
	}
	if p.Invalid > 0 {
		return Result{}, ErrInvalidRows
	}
	columns := strings.Join(p.Mapping.mapped(), ",")
	rows := len(t.Rows)
	joined := 0
	summary := func(r members.ImportResult) audit.Entry {
		details := map[string]string{
			"count_created": strconv.Itoa(r.Created),
			"count_updated": strconv.Itoa(r.Updated),
			"count_skipped": strconv.Itoa(r.Skipped + p.Unchanged),
			"columns":       columns,
			"rows":          strconv.Itoa(rows),
			"format":        t.Format,
			"sheet":         strconv.Itoa(t.Sheet),
		}
		if p.Mapping[FieldDepartment] != "" {
			details["count_departments"] = strconv.Itoa(joined)
		}
		return audit.Entry{Actor: by, Action: ActionMembers, Details: details}
	}
	var after members.ImportAfter
	if len(p.joins)+len(p.updateJoins) > 0 {
		after = func(ctx context.Context, tx *sql.Tx, ids []string) error {
			add := func(memberID string, nm departments.NewMembership) error {
				if memberID == "" {
					// More than one member has the key of the row now; the
					// preview would name it CodeAmbiguousMember.
					return ErrInvalidRows
				}
				added, err := s.structure.AddTx(ctx, tx, by, memberID, nm, true)
				if added {
					joined++
				}
				return err
			}
			for _, i := range slices.Sorted(maps.Keys(p.joins)) {
				if err := add(ids[i], p.joins[i]); err != nil {
					return err
				}
			}
			for _, id := range slices.Sorted(maps.Keys(p.updateJoins)) {
				if err := add(id, p.updateJoins[id]); err != nil {
					return err
				}
			}
			return nil
		}
	}
	res, err := s.members.ImportWith(ctx, by, p.members, p.updates, summary, after)
	if err != nil {
		return Result{}, err
	}
	res.Skipped += p.Unchanged
	return Result{ImportResult: res, Departments: joined}, nil
}

// Errors of Import.
var (
	ErrDigestMismatch    = errors.New("clubimport: file or mapping changed since the preview")
	ErrMappingIncomplete = errors.New("clubimport: a required field has no column")
	ErrInvalidRows       = errors.New("clubimport: rows with errors")
)
