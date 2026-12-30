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
// column id of the export); name and joining date only skip a row. The
// contact data (members.ImportOptional) comes along while its fields are
// turned on; what the file leaves open the preview asks once for all rows,
// and the answers go into the digest as well. A row
// may name a department and a fee type: a new member, and a known one
// never in that department, gets a membership from its joining date in
// the same transaction, through the one write of package departments.
// Logs
// and the audit log carry numbers, field names and codes only, never
// names, dates or ids.
//
// The lists modules offer (provides.imports) are imported through the same
// reader; lists.go, modulecall.go and lists_http.go hold what differs.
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

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/departments"
	"vereinos.org/vereinos/core/internal/members"
	"vereinos.org/vereinos/core/internal/store"
	"vereinos.org/vereinos/sdk/vostable"
)

// Paths of the API and of the page in the web UI.
const (
	Prefix   = "/api/v1/club-import"
	PagePath = "/verwaltung/import"
	// MembersPagePath opens the member import there, past the question what
	// to import.
	MembersPagePath = PagePath + "?liste=mitglieder"
)

// Right is what every endpoint needs; an import also needs a fresh
// session.
const Right = access.MembersWrite

// ActionMembers is the audit action of an import of the member list.
const ActionMembers = "import.members"

// Limits of the import; those of the file are in package vostable.
const (
	// MaxCell is the most characters of a cell the import reads.
	MaxCell = 200
	// MaxErrors is the most errors a preview lists.
	MaxErrors = 100
	// MaxChanges is the most changes a preview lists.
	MaxChanges = 100
	// SampleRows is how many rows a preview shows as a sample.
	SampleRows = 5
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

// From confirmMatches new rows on whose name the register has already, or
// from confirmShareMatches on if they are at least half of the new rows, the
// import needs Input.ConfirmNames: that many look like a list of people who
// are members already, with other joining dates.
const (
	confirmMatches      = 5
	confirmShareMatches = 2
)

// confirmNames is the number an import has to confirm for matches out of
// created new rows, 0 for none.
func confirmNames(matches, created int) int {
	if matches >= confirmMatches || matches >= confirmShareMatches && 2*matches >= created {
		return matches
	}
	return 0
}

// ValidationError names the invalid fields with a code each; it never
// carries the rejected values.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("clubimport: invalid input in %d field(s)", len(e.Fields))
}

// Register is the member register (members.Service).
type Register interface {
	CheckImport(im members.ImportMember) (members.ImportMember, map[string]string)
	CheckImportOptional(field, v string) (string, string)
	DiffImport(m members.Member, im members.ImportMember, mapped []string, cfg members.FieldConfig, birthDateHidden bool) (members.ImportUpdate, []string, map[string]string)
	Fields(ctx context.Context) (members.FieldConfig, error)
	ImportRegister(ctx context.Context) ([]members.Member, error)
	ImportWith(ctx context.Context, by audit.Actor, ms []members.ImportMember, us []members.ImportUpdate, enable []string, summary members.ImportSummary, after members.ImportAfter) (members.ImportResult, error)
	Status(m members.Member) members.Status
	NamesIn(ctx context.Context, texts []string) ([]string, error)
	ActiveIn(ctx context.Context, q members.Querier, sc access.Scope) ([]members.Member, error)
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
	// Lists turns on the import into lists of modules; nil serves only the
	// member list.
	Lists *ListOptions
}

// Service previews and runs imports and keeps the wizard states.
type Service struct {
	st        *store.Store
	members   Register
	log       *slog.Logger
	now       func() time.Time
	suggester Suggester
	structure Structure
	lists     *ListOptions
}

// New returns a service on the options.
func New(opts Options) (*Service, error) {
	if opts.Store == nil || opts.Members == nil {
		return nil, errors.New("clubimport: store and members are required")
	}
	s := &Service{st: opts.Store, members: opts.Members, log: opts.Logger, now: opts.Now, suggester: opts.Suggester, structure: opts.Departments, lists: opts.Lists}
	if s.lists != nil {
		if err := s.lists.check(); err != nil {
			return nil, err
		}
	}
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
	// would be skipped. Invalid ones have errors. Omitted rows are left
	// out as the answers say; they count nowhere else.
	New       int `json:"new"`
	UnknownID int `json:"unknown_id"`
	Updated   int `json:"updated"`
	Unchanged int `json:"unchanged"`
	Existing  int `json:"existing"`
	Invalid   int `json:"invalid"`
	Omitted   int `json:"omitted"`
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
	// Disabled are the mapped optional fields the club has not turned on with
	// a value in a row that would take it. The import turns on Enabling of
	// them, as the answers say, and leaves out the others.
	Disabled []string `json:"disabled"`
	Enabling []string `json:"enabling"`
	// WithoutContacts rows have contact data the import does not take: their
	// person is in the register and the row has no id (ExistingContacts of
	// them), or the field stays off. ExistingDisabled are the fields with
	// a value in the former that are turned off; turning them on would not
	// make this import take it.
	WithoutContacts  int       `json:"without_contacts"`
	ExistingContacts int       `json:"existing_contacts"`
	ExistingDisabled []string  `json:"existing_disabled"`
	Questions        Questions `json:"questions"`
	// ContactRows (the rows of WithoutContacts), Duplicates, CheckPhones and
	// NameWarnings hold at most MaxListed entries each; the flag behind tells
	// whether there were more.
	ContactRows           []ContactRow   `json:"contact_rows"`
	ContactRowsTruncated  bool           `json:"contact_rows_truncated"`
	Duplicates            []DuplicateRow `json:"duplicates"`
	DuplicatesTruncated   bool           `json:"duplicates_truncated"`
	CheckPhones           []PhoneRow     `json:"check_phones"`
	CheckPhonesTruncated  bool           `json:"check_phones_truncated"`
	NameWarnings          []NameWarning  `json:"name_warnings"`
	NameWarningsTruncated bool           `json:"name_warnings_truncated"`
	// NameMatches of the New rows have a name the register has with another
	// joining date, also beyond the list. ConfirmNames is the number the
	// import wants confirmed for them (Input.ConfirmNames), 0 for none.
	NameMatches  int `json:"name_matches"`
	ConfirmNames int `json:"confirm_names"`
	// NumberHint: membership numbers come from number cells, so leading
	// zeros may be missing.
	NumberHint bool `json:"number_hint"`
	// CombinedAddress rows have a postal code and a place in one cell; the
	// import does not split them.
	CombinedAddress int `json:"combined_address"`
	// Digest identifies mapping, answers and rows; an import needs the same.
	Digest string `json:"digest"`

	members []members.ImportMember
	updates []members.ImportUpdate
	// joins are the memberships to add, by index in members or by id of
	// an updated or existing member.
	joins       map[int]departments.NewMembership
	updateJoins map[string]departments.NewMembership
	// columns are the mapped fields without those that stay off.
	columns []string
}

// rowResult is what Analyze found out about one row.
type rowResult struct {
	r vostable.Row
	// values are the cells by field, for a recognized member with the
	// values of the register in the empty ones it needs.
	values map[string]string
	codes  map[string]string
	// shared: the joining date is Answers.JoinedOn; omit: the row is left
	// out; distinct: it is a person of its own (RowAnswer.Distinct).
	shared   bool
	omit     bool
	distinct bool
	im       members.ImportMember
	// namesake: the register has the name with another joining date.
	namesake bool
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
// means the suggestion. Answers are those to the questions of the preview
// before. BirthDateHidden tells that the actor may not see
// the date of birth (access.MembersBirthdate). ConfirmNames is the number of
// Preview.ConfirmNames as the person confirmed it; only Import reads it, so
// confirming needs no new preview.
type Input struct {
	Mapping         Mapping
	Answers         Answers
	BirthDateHidden bool
	ConfirmNames    int
}

// Analyze checks the rows of t with the mapping of in, or with the
// suggestion when it is nil.
//
// A row with the id of a member is an update of that member; a row
// without an id or with an id the register does not have is new, or
// existing if a member has its name and joining date after the updates.
// An empty cell of an update changes nothing.
func (s *Service) Analyze(ctx context.Context, t *vostable.Table, in Input) (*Preview, error) {
	m := in.Mapping
	if m == nil {
		m = Suggest(MemberTargets, t.Header)
	}
	fields := m.check(MemberTargets, t.Header)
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
	p := &Preview{Format: t.Format, Sheets: sheets, Sheet: t.Sheet, Sep: sep, Header: t.Header, Mapping: m, Missing: m.missing(MemberTargets), Rows: len(t.Rows),
		Errors: []RowError{}, Changes: []Change{}, Sample: [][]string{}, Disabled: []string{}, Enabling: []string{}, ExistingDisabled: []string{},
		ContactRows: []ContactRow{}, Duplicates: []DuplicateRow{}, CheckPhones: []PhoneRow{}, NameWarnings: []NameWarning{}}
	for _, r := range t.Rows[:min(SampleRows, len(t.Rows))] {
		p.Sample = append(p.Sample, cut(r.Cells))
	}
	club, err := s.members.Fields(ctx)
	if err != nil {
		return nil, fmt.Errorf("clubimport: preview: %w", err)
	}
	cfg := members.FieldConfig{Enabled: slices.Concat(club.Enabled, in.Answers.Enable)}
	col := map[string]int{}
	for _, f := range Fields {
		col[f] = slices.Index(t.Header, m[f])
	}
	mapped := m.mapped(MemberTargets)
	p.columns = slices.DeleteFunc(slices.Clone(mapped), func(f string) bool {
		return slices.Contains(members.ImportOptional, f) && !cfg.Has(f)
	})
	digest := sha256.New()
	// Mapping, answers and values are length-prefixed by JSON, so no two
	// inputs write the same bytes. Format and sheet bind an import to the
	// sheet of the preview, Columns to the fields that were turned on.
	enc := json.NewEncoder(digest)
	_ = enc.Encode(struct {
		V       int
		Format  string
		Sheet   int
		Fields  []string
		Headers []string
		Columns []string
		Answers Answers
	}{8, t.Format, t.Sheet, mapped, mappedHeaders(m), p.columns, in.Answers})

	if len(p.Missing) > 0 {
		p.Digest = hex.EncodeToString(digest.Sum(nil))
		return p, nil
	}
	register, err := s.members.ImportRegister(ctx)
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
		res := rowResult{r: r, values: map[string]string{}, codes: map[string]string{}}
		for i, f := range Fields {
			if m[f] != "" {
				values[i] = strings.TrimSpace(undefuse(r.Cell(col[f])))
				res.values[f] = values[i]
			}
		}
		_ = enc.Encode(values)
		id := res.values[FieldID]
		switch {
		case id == "":
		case !members.ValidID(id):
			res.codes[FieldID] = members.CodeInvalidID
		case seenIDs[id]:
			res.codes[""] = members.CodeDuplicateInFile
		default:
			seenIDs[id] = true
			if mem, ok := byID[id]; ok {
				res.member = &mem
				for _, f := range []string{FieldGivenName, FieldFamilyName, FieldJoinedOn} {
					if res.values[f] == "" {
						res.values[f] = fieldValue(mem, f)
					}
				}
				// A change of the register after the preview changes the
				// digest.
				_ = enc.Encode(registerValues(mem, m))
			} else {
				res.unknownID = true
			}
		}
		results = append(results, res)
	}
	if err := in.Answers.joinDates(p, results); err != nil {
		return nil, err
	}
	results = slices.DeleteFunc(results, func(res rowResult) bool { return res.omit })
	p.Omitted = len(t.Rows) - len(results)

	contacts := contactRun{s: s, m: m, col: col, club: club, cfg: cfg, answers: in.Answers, p: p}
	for i := range results {
		res := &results[i]
		// checkRow checks the cells as they are, also for a recognized
		// member whose row changes nothing: a leaving date whose retention
		// has run out is retention_expired either way, because the
		// register must not keep that person.
		var codes map[string]string
		res.im, codes = s.checkRow(res.values)
		res.im.Distinct = res.distinct
		// A cell that is too long is that, not also an invalid id.
		maps.Copy(res.codes, codes)
		leftOn := res.im.LeftOn
		if res.member != nil {
			contacts.check(res)
			if len(res.codes) == 0 {
				var codes map[string]string
				res.update, res.changed, codes = s.members.DiffImport(*res.member, res.im, p.columns, cfg, in.BirthDateHidden)
				maps.Copy(res.codes, codes)
			}
			if leftOn == "" {
				leftOn = res.member.LeftOn
			}
		}
		if code := s.checkStatus(res.values[FieldStatus], leftOn); code != "" && res.codes[FieldLeftOn] == "" && res.codes[FieldStatus] == "" {
			res.codes[FieldStatus] = code
		}
		if view != nil {
			// The trigger of migration 0040 would refuse the whole import.
			if res.member != nil && slices.Contains(res.changed, FieldJoinedOn) {
				if first := view.FirstStart(res.member.ID); first != "" && res.im.JoinedOn > first {
					res.codes[FieldJoinedOn] = members.CodeAfterDepartmentStart
				}
			}
			resolveDepartment(view, res.values, res)
			// The ids, not the names: a renamed department changes no row.
			_ = enc.Encode([]string{res.department, res.feeType})
		}
	}
	s.matchKeys(register, results)
	existing := make([]bool, len(results))
	for i := range results {
		// The person of an existing row keeps their contact data, so the row
		// raises neither a question nor an error about it.
		if existing[i] = results[i].existing; !existing[i] && results[i].member == nil {
			contacts.check(&results[i])
		}
		contacts.dropped(&results[i])
	}
	inFieldOrder(p.Disabled)
	inFieldOrder(p.ExistingDisabled)
	for _, f := range p.Disabled {
		if cfg.Has(f) {
			p.Enabling = append(p.Enabling, f)
		}
	}
	// An answer for a field no row needs turns nothing on.
	p.columns = slices.DeleteFunc(p.columns, func(f string) bool {
		return slices.Contains(members.ImportOptional, f) && !club.Has(f) && !slices.Contains(p.Enabling, f)
	})
	// A member with the name and date of a row changes what the import does
	// with it, one with the name alone what the preview warns about.
	_ = enc.Encode(existing)
	// Columns do not tell a field that is on from one the import turns on.
	_ = enc.Encode(p.Enabling)
	_ = enc.Encode(p.warnNames(register, results))
	p.Digest = hex.EncodeToString(digest.Sum(nil))
	matchNumbers(register, results)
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
			if res.namesake {
				p.NameMatches++
			}
			p.addJoin(res, len(p.members))
			p.members = append(p.members, res.im)
		}
	}
	p.ConfirmNames = confirmNames(p.NameMatches, p.New)
	return p, nil
}

// rowSet counts the rows without a known id that share a key.
type rowSet struct{ count, distinct int }

// solved: every row says that it is a person of its own.
func (s rowSet) solved() bool { return s.count == s.distinct }

// matchKeys compares names and joining dates (members.ImportKey) after
// the updates: a valid row without a known id that is in the file twice
// is CodeDuplicateInFile, unless all rows with its key are Distinct; an update that gives its member the key of
// another member or of such a row is CodeDuplicateMember; a row without a
// known id whose key a member has is existing, and ambiguous if more than
// one member has it. Distinct rows of which only a part can be members, as
// the register has fewer with their key, are CodeNamesakeInRegister. A row counts as a duplicate, or as existing, also
// with an error in another field.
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
	rows := map[string]rowSet{}
	for _, res := range results {
		if res.member != nil || !res.hasKey() {
			continue
		}
		key := keyOf(res.im.GivenName, res.im.FamilyName, res.im.JoinedOn)
		set := rows[key]
		set.count++
		if res.distinct {
			set.distinct++
		}
		rows[key] = set
	}
	seen := map[string]bool{}
	for i := range results {
		res := &results[i]
		if res.member != nil || !res.hasKey() {
			continue
		}
		key := keyOf(res.im.GivenName, res.im.FamilyName, res.im.JoinedOn)
		if seen[key] && !rows[key].solved() {
			res.codes[""] = members.CodeDuplicateInFile
		}
		seen[key] = true
	}
	var refused []*members.Member
	for i := range results {
		res := &results[i]
		if res.member == nil || len(res.codes) > 0 {
			continue
		}
		mem := res.member
		key := final[mem.ID]
		if key != keyOf(mem.GivenName, mem.FamilyName, mem.JoinedOn) && (count[key] > 1 || rows[key].count > 0) {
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
		if res.member == nil && res.hasKey() {
			key := keyOf(res.im.GivenName, res.im.FamilyName, res.im.JoinedOn)
			n := count[key]
			if set := rows[key]; n > 0 && n < set.count && set.solved() {
				res.codes[""] = members.CodeNamesakeInRegister
				continue
			}
			res.existing, res.ambiguous = n > 0, n > 1
		}
	}
}

// hasKey reports whether name, joining date and id of the row are valid, so
// it can be compared with other rows and members.
func (r *rowResult) hasKey() bool {
	for _, f := range []string{"", FieldGivenName, FieldFamilyName, FieldJoinedOn, FieldID} {
		if r.codes[f] != "" {
			return false
		}
	}
	return r.im.GivenName != "" && r.im.FamilyName != "" && r.im.JoinedOn != ""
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
// more than one member has is CodeAmbiguousMember, as members.ImportWith
// gives it no id either; only if all of them have been in the department
// there is nothing to add, whoever it is.
func planJoins(view *departments.ImportView, register []members.Member, results []rowResult) {
	key := func(given, family, joined string) string { return members.ImportKey(given, family, joined) }
	updated := map[string]members.ImportMember{}
	for _, res := range results {
		if res.member != nil && len(res.codes) == 0 {
			updated[res.member.ID] = res.im
		}
	}
	byKey := make(map[string][]members.Member, len(register))
	for _, mem := range register {
		k := key(mem.GivenName, mem.FamilyName, mem.JoinedOn)
		if im, ok := updated[mem.ID]; ok {
			k = key(im.GivenName, im.FamilyName, im.JoinedOn)
		}
		byKey[k] = append(byKey[k], mem)
	}
	// Once per name and department: rows times namesakes would grow fast.
	type group struct{ key, department string }
	allIn := map[group]bool{}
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
			g := group{key(res.im.GivenName, res.im.FamilyName, res.im.JoinedOn), res.department}
			in, known := allIn[g]
			if !known {
				in = !slices.ContainsFunc(byKey[g.key], func(mem members.Member) bool { return !view.HasAny(mem.ID, g.department) })
				allIn[g] = in
			}
			if !in {
				res.codes[FieldDepartment] = CodeAmbiguousMember
			}
			continue
		case res.existing:
			mem := byKey[key(res.im.GivenName, res.im.FamilyName, res.im.JoinedOn)][0]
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
	for _, f := range members.ImportOptional {
		if m[f] != "" || f == FieldCountry && m[FieldPostalCode] != "" {
			out = append(out, mem.Details.Get(f))
		} else {
			out = append(out, "")
		}
	}
	return out
}

func memberOf(im members.ImportMember) members.Member {
	return members.Member{GivenName: im.GivenName, FamilyName: im.FamilyName, JoinedOn: im.JoinedOn, LeftOn: im.LeftOn, Details: im.Details}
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
	return mem.Details.Get(field)
}

func mappedHeaders(m Mapping) []string {
	var out []string
	for _, f := range m.mapped(MemberTargets) {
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
func (p *Preview) addError(r vostable.Row, field, code string) {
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
		// contactRun.check has the limits of the optional fields.
		if !slices.Contains(members.ImportOptional, f) && vostable.RuneOffset(v, MaxCell) < len(v) {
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
		if n := vostable.RuneOffset(c, MaxCell); n < len(c) {
			c = c[:n] + "…"
		}
		out[i] = c
	}
	return out
}

// Result is what Import did: the counts of members.Import and how many
// department memberships it added.
type Result struct {
	members.ImportResult
	Departments int
}

// Import checks t with in again and imports it if the digest is still
// want, no row has an error and p.ConfirmNames is confirmed: it creates the new members and changes
// the recognized ones, and turns on p.Enabling with it. by is recorded as the actor. Skipped counts the
// existing rows and the recognized ones without a change.
func (s *Service) Import(ctx context.Context, by audit.Actor, t *vostable.Table, in Input, want string) (Result, error) {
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
	if p.ConfirmNames > 0 && in.ConfirmNames != p.ConfirmNames {
		return Result{}, ErrNamesUnconfirmed
	}
	columns := strings.Join(p.columns, ",")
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
		if p.Omitted > 0 {
			details["count_omitted"] = strconv.Itoa(p.Omitted)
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
	res, err := s.members.ImportWith(ctx, by, p.members, p.updates, p.Enabling, summary, after)
	if err != nil {
		return Result{}, err
	}
	res.Skipped += p.Unchanged
	return Result{ImportResult: res, Departments: joined}, nil
}

// Errors of Import.
var (
	ErrDigestMismatch    = errors.New("clubimport: file, mapping, answers or register changed since the preview")
	ErrMappingIncomplete = errors.New("clubimport: a required field has no column")
	ErrInvalidRows       = errors.New("clubimport: rows with errors")
	ErrNamesUnconfirmed  = errors.New("clubimport: new rows with names of the register are not confirmed")
)
