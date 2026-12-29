package clubimport

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/importgate"
	"vereinos.org/vereinos/core/internal/ingress"
	"vereinos.org/vereinos/core/internal/manifest"
	"vereinos.org/vereinos/core/internal/members"
	"vereinos.org/vereinos/sdk/vosconform"
	"vereinos.org/vereinos/sdk/vostable"
)

// Import into the lists of modules (provides.imports, docs/import.md). The
// core reads the file, finds the members it names and checks every row; the
// module gets only the mapped columns, and for a member only its pseudonym
// (callModule).

// Error codes of a row of a list.
const (
	CodeInvalidDate     = "invalid_date"
	CodeMemberNotFound  = "member_not_found"
	CodeMemberAmbiguous = "member_ambiguous"
	CodeDuplicateRow    = "duplicate_row"
	// CodeModule: the module refuses the row, ListError.Message says why.
	CodeModule = "module"
	// CodeNameDiffers is a warning: the row names another member than its
	// membership number, which alone counts.
	CodeNameDiffers = "name_differs"
)

// Limits of the preview of a list.
const (
	MaxListErrors   = 500
	MaxListWarnings = 100
)

// Reasons in ListInfo.Blocked.
const (
	BlockedMembersRead = "members_read_missing"
	BlockedConsent     = "consent_missing"
)

// Errors of a request about a list.
var (
	errListUnknown       = errors.New("clubimport: no such list of an active module")
	errConsentMissing    = errors.New("clubimport: the list has no consent for members")
	errListChanged       = errors.New("clubimport: file, list, members or module changed since the preview")
	errTooLargeForModule = errors.New("clubimport: the request is too large for the module")
	errModuleUnavailable = errors.New("clubimport: the module cannot be reached")
	errUnclear           = errors.New("clubimport: the result of the save is unclear")
)

// ListRights tells what an account may do now, read in tx (roles.Service).
type ListRights interface {
	HasRightTx(ctx context.Context, tx *sql.Tx, principalID string, right access.Right) (bool, error)
	ScopeTx(ctx context.Context, tx *sql.Tx, principalID string, right access.Right) (access.Scope, error)
}

// ListOptions configures the import into lists of modules; all are
// required but Sources.
type ListOptions struct {
	// Identifier must refuse guests (auth.Service).
	Identifier access.Identifier
	Rights     ListRights
	Caller     ModuleCaller
	Subjects   Subjects
	Audit      importgate.Auditor
	// Locks are those of the core, shared with package erasure.
	Locks *importgate.Locks
	// Sources returns where each installed module comes from now, as the
	// supervisor says. Only it tells whether a consent still belongs to the
	// module; nil or an error means unknown, and then no consent counts.
	Sources func(ctx context.Context) (map[string]importgate.Source, error)
}

func (o *ListOptions) check() error {
	if o.Identifier == nil || o.Rights == nil || o.Caller == nil || o.Subjects == nil || o.Audit == nil || o.Locks == nil {
		return errors.New("clubimport: lists need identifier, rights, caller, subjects, audit log and locks")
	}
	return nil
}

// moduleList is a list of an active module.
type moduleList struct {
	Module   string
	Name     map[string]string
	Upstream string
	// Rights is provides.rights of the module.
	Rights []string
	Kind   manifest.ImportKind
}

// fingerprint tells whether two readings are the same list.
func (l moduleList) fingerprint() string {
	b, err := json.Marshal(l)
	if err != nil {
		panic(err) // a manifest that was JSON before
	}
	return string(b)
}

// moduleLists returns the lists of the modules with a route, sorted by
// module, each module's in the order of its manifest.
func moduleLists(ctx context.Context, tx *sql.Tx) ([]moduleList, error) {
	routes, err := ingress.ListTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	up := map[string]string{}
	for _, r := range routes {
		up[r.ModuleID] = r.Upstream
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, manifest FROM oidc_clients ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("clubimport: read modules: %w", err)
	}
	defer rows.Close()
	var out []moduleList
	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, fmt.Errorf("clubimport: read modules: %w", err)
		}
		m, _, err := manifest.ParseInstalled([]byte(raw))
		if err != nil || m.ID != id || up[id] == "" {
			continue
		}
		for _, k := range m.Provides.Imports {
			out = append(out, moduleList{Module: id, Name: m.Name, Upstream: up[id], Rights: m.Provides.Rights, Kind: k})
		}
	}
	return out, rows.Err()
}

// listAccess is a list an account may import into now.
type listAccess struct {
	moduleList
	// held are the rights of the module the account has.
	held []string
	// scope is where the account may read members, for a list with a
	// member field.
	scope access.Scope
}

// openList checks in tx everything account needs for the list: a regular
// account that is not locked, the right of the list and, with withData and
// a member field, core.members.read and the consent of the administration.
// Every request asks it before it reads the file, and callModule again
// right before it sends. from is the answer of s.source from just
// before tx.
func (s *Service) openList(ctx context.Context, tx *sql.Tx, account, module, kind string, from importgate.Source, withData bool) (listAccess, error) {
	var a listAccess
	if err := activeAccount(ctx, tx, account); err != nil {
		return a, err
	}
	all, err := moduleLists(ctx, tx)
	if err != nil {
		return a, err
	}
	i := slices.IndexFunc(all, func(l moduleList) bool { return l.Module == module && l.Kind.Kind == kind })
	if i < 0 {
		return a, errListUnknown
	}
	a.moduleList = all[i]
	for _, r := range a.Rights {
		ok, err := s.lists.Rights.HasRightTx(ctx, tx, account, access.Right(r))
		if err != nil {
			return a, err
		}
		if ok {
			a.held = append(a.held, r)
		}
	}
	var missing []access.Right
	if !slices.Contains(a.held, a.Kind.Right) {
		missing = append(missing, access.Right(a.Kind.Right))
	}
	member := withData && a.Kind.HasMemberField()
	if member {
		if a.scope, err = s.lists.Rights.ScopeTx(ctx, tx, account, access.MembersRead); err != nil {
			return a, err
		}
		if a.scope.Empty() {
			missing = append(missing, access.MembersRead)
		}
	}
	if len(missing) > 0 {
		return a, access.Forbidden(missing...)
	}
	if member {
		state, _, err := importgate.Read(ctx, tx, module, a.Kind, from)
		if err != nil {
			return a, err
		}
		if state != importgate.StateGiven {
			return a, errConsentMissing
		}
	}
	return a, nil
}

// source returns where module comes from as far as the consent for its list
// kind needs it, empty if it is unknown.
func (s *Service) source(ctx context.Context, module, kind string) importgate.Source {
	return s.sources(ctx, func(c importgate.Consent) bool { return c.Module == module && c.Kind == kind })[module]
}

// sources asks the supervisor where the modules come from if there
// is a consent that matches; nil if that is unknown. Never call it in a
// transaction: the answer may take seconds.
func (s *Service) sources(ctx context.Context, matches func(importgate.Consent) bool) map[string]importgate.Source {
	all, err := importgate.Consents(ctx, s.st.DB())
	if err != nil || !slices.ContainsFunc(all, matches) || s.lists.Sources == nil {
		return nil // importgate.Read reports the error
	}
	out, err := s.lists.Sources(ctx)
	if err != nil {
		s.log.WarnContext(ctx, "clubimport: the origin of the modules is unavailable; until the supervisor answers no consent for members counts", "err", err)
		return nil
	}
	return out
}

// activeAccount returns access.ErrUnauthenticated unless account is a
// regular one that is not locked: a direct role counts for a locked account
// too, and it may have been locked since the request began.
func activeAccount(ctx context.Context, tx *sql.Tx, account string) error {
	var ok bool
	err := tx.QueryRowContext(ctx, `SELECT kind = 'regular' AND disabled_at IS NULL FROM accounts WHERE id = ?`, account).Scan(&ok)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !ok) {
		return access.ErrUnauthenticated
	}
	if err != nil {
		return fmt.Errorf("clubimport: read account: %w", err)
	}
	return nil
}

// ListInfo is a list an account has the right for, and what it lacks for
// an import, so it learns that before it chooses a file.
type ListInfo struct {
	Module      string            `json:"module"`
	ModuleName  map[string]string `json:"module_name"`
	Kind        string            `json:"kind"`
	Name        map[string]string `json:"name"`
	Description map[string]string `json:"description,omitempty"`
	Right       string            `json:"right"`
	After       []string          `json:"after"`
	Fields      []ListField       `json:"fields"`
	Unique      []string          `json:"unique"`
	Blocked     []Blocked         `json:"blocked"`
	// Members is there for a list with a member field.
	Members *ListMembers `json:"members,omitempty"`
}

// ListField is a field of a list for the person who imports.
type ListField struct {
	Key         string            `json:"key"`
	Name        map[string]string `json:"name"`
	Description map[string]string `json:"description,omitempty"`
	Type        string            `json:"type"`
	Required    bool              `json:"required"`
	MaxLength   int               `json:"max_length,omitempty"`
	// Targets are the keys of the mapping: the key itself, for a member
	// those of number, name, given name and family name.
	Targets []string `json:"targets"`
}

// Blocked is something an import has to wait for and the right of who can
// help, never a person.
type Blocked struct {
	Reason string       `json:"reason"`
	Right  access.Right `json:"right"`
}

// ListMembers says what the core can find members by.
type ListMembers struct {
	// CanConsent: the account may give the consent itself.
	CanConsent bool `json:"can_consent"`
	// Consent is the state of the consent (package importgate).
	Consent string `json:"consent"`
	// Numbers: membership numbers are turned on.
	Numbers bool `json:"numbers"`
	// Visible: the account sees at least one member; null without
	// core.members.read.
	Visible *bool `json:"visible"`
}

// allowedLists returns the lists of the active modules whose right account
// has now. It asks only the database.
func (s *Service) allowedLists(ctx context.Context, account string) (out []moduleList, err error) {
	err = s.st.ReadTx(ctx, func(tx *sql.Tx) error {
		out, err = s.allowedListsTx(ctx, tx, account)
		return err
	})
	return out, err
}

func (s *Service) allowedListsTx(ctx context.Context, tx *sql.Tx, account string) ([]moduleList, error) {
	if err := activeAccount(ctx, tx, account); err != nil {
		return nil, err
	}
	all, err := moduleLists(ctx, tx)
	if err != nil {
		return nil, err
	}
	var out []moduleList
	for _, l := range all {
		ok, err := s.lists.Rights.HasRightTx(ctx, tx, account, access.Right(l.Kind.Right))
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, l)
		}
	}
	return out, nil
}

// Lists returns the lists of the active modules whose right account has.
func (s *Service) Lists(ctx context.Context, account string) ([]ListInfo, error) {
	cfg, err := s.members.Fields(ctx)
	if err != nil {
		return nil, err
	}
	sources := s.sources(ctx, func(importgate.Consent) bool { return true })
	out := []ListInfo{}
	err = s.st.ReadTx(ctx, func(tx *sql.Tx) error {
		allowed, err := s.allowedListsTx(ctx, tx, account)
		if err != nil {
			return err
		}
		var common *ListMembers
		for _, l := range allowed {
			info := listInfo(l)
			if l.Kind.HasMemberField() {
				if common == nil {
					if common, err = s.listMembers(ctx, tx, account, cfg.Has(members.FieldMemberNumber)); err != nil {
						return err
					}
				}
				m := *common
				if m.Consent, _, err = importgate.Read(ctx, tx, l.Module, l.Kind, sources[l.Module]); err != nil {
					return err
				}
				if m.Visible == nil {
					info.Blocked = append(info.Blocked, Blocked{BlockedMembersRead, access.RolesWrite})
				}
				if m.Consent != importgate.StateGiven {
					info.Blocked = append(info.Blocked, Blocked{BlockedConsent, access.ModulesManage})
				}
				info.Members = &m
			}
			out = append(out, info)
		}
		return nil
	})
	return out, err
}

func (s *Service) listMembers(ctx context.Context, tx *sql.Tx, account string, numbers bool) (*ListMembers, error) {
	m := &ListMembers{Numbers: numbers}
	var err error
	if m.CanConsent, err = s.lists.Rights.HasRightTx(ctx, tx, account, access.ModulesManage); err != nil {
		return nil, err
	}
	sc, err := s.lists.Rights.ScopeTx(ctx, tx, account, access.MembersRead)
	if err != nil || sc.Empty() {
		return m, err
	}
	active, err := s.members.ActiveIn(ctx, tx, sc)
	if err != nil {
		return nil, err
	}
	visible := len(active) > 0
	m.Visible = &visible
	return m, nil
}

func listInfo(l moduleList) ListInfo {
	k := l.Kind
	info := ListInfo{Module: l.Module, ModuleName: l.Name, Kind: k.Kind, Name: k.Name, Description: k.Description, Right: k.Right,
		After: append([]string{}, k.After...), Unique: k.Unique, Blocked: []Blocked{}}
	for _, f := range k.Fields {
		lf := ListField{Key: f.Key, Name: f.Name, Description: f.Description, Type: f.Type, Required: f.Required, Targets: fieldTargets(f)}
		if f.Type == manifest.ImportText {
			lf.MaxLength = f.TextLimit()
		}
		info.Fields = append(info.Fields, lf)
	}
	return info
}

func numberTarget(key string) string { return key + ".number" }
func nameTarget(key string) string   { return key + ".name" }
func givenTarget(key string) string  { return key + "." + FieldGivenName }
func familyTarget(key string) string { return key + "." + FieldFamilyName }

func fieldTargets(f manifest.ImportField) []string {
	if f.Type == manifest.ImportMember {
		return []string{numberTarget(f.Key), nameTarget(f.Key), givenTarget(f.Key), familyTarget(f.Key)}
	}
	return []string{f.Key}
}

// listTargets are the targets of a mapping of k with the column names of
// the manifest. Synonyms are compared by suggestList, not by Suggest.
func listTargets(k manifest.ImportKind) []Target {
	var out []Target
	for _, f := range k.Fields {
		names := append([]string{f.Name["de"], f.Name["en"]}, f.Headers...)
		if f.Type == manifest.ImportMember {
			out = append(out, Target{Key: numberTarget(f.Key), Synonyms: f.NumberHeaders}, Target{Key: nameTarget(f.Key), Synonyms: names},
				Target{Key: givenTarget(f.Key)}, Target{Key: familyTarget(f.Key)})
			continue
		}
		out = append(out, Target{Key: f.Key, Synonyms: names})
	}
	return out
}

// checkListMapping is Mapping.check for k; a member with both the whole
// name and a part of it is an error as well: it would be unclear which
// counts.
func checkListMapping(k manifest.ImportKind, m Mapping, header []string) error {
	fields := m.check(listTargets(k), header)
	for _, f := range k.Fields {
		if f.Type == manifest.ImportMember && m[nameTarget(f.Key)] != "" && (m[givenTarget(f.Key)] != "" || m[familyTarget(f.Key)] != "") {
			fields[nameTarget(f.Key)] = CodeInvalid
		}
	}
	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
}

// mappedFields returns the fields of k with a column in m, in the order of
// k, and what is missing: the keys of the required ones without, and the
// target of the other half of a name of which only one is mapped, also for
// a field that is not required. Number, name or both halves of the name are
// enough for a member.
func mappedFields(k manifest.ImportKind, m Mapping) (fields []manifest.ImportField, missing []string) {
	missing = []string{}
	for _, f := range k.Fields {
		mapped := slices.ContainsFunc(fieldTargets(f), func(t string) bool { return m[t] != "" })
		if mapped {
			fields = append(fields, f)
		} else if f.Required {
			missing = append(missing, f.Key)
		}
		if given, family := givenTarget(f.Key), familyTarget(f.Key); (m[given] == "") != (m[family] == "") {
			if m[given] == "" {
				missing = append(missing, given)
			} else {
				missing = append(missing, family)
			}
		}
	}
	return fields, missing
}

// ListError is an error of a row, or a warning: its line, the target it is
// about ("" for the whole row, the key of the field for a member without
// number and name or whose name is in two columns), a code and the cell as it is in the file, cut to MaxCell
// characters. Only the browser of the person who imports gets it.
type ListError struct {
	Line  int    `json:"line"`
	Field string `json:"field"`
	Code  string `json:"code"`
	Value string `json:"value"`
	// Message is the text of the module for CodeModule, by language.
	Message map[string]string `json:"message,omitempty"`
}

// ListSample is one of the first rows: its cells and, by field, the name
// of the member the core found.
type ListSample struct {
	Line    int               `json:"line"`
	Cells   []string          `json:"cells"`
	Members map[string]string `json:"members"`
}

// ListPreview is what an import of a file into a list would do. Without a
// mapping in the request it only describes the file and suggests one.
type ListPreview struct {
	Format  string   `json:"format"`
	Sheets  []string `json:"sheets"`
	Sheet   int      `json:"sheet"`
	Sep     string   `json:"sep"`
	Header  []string `json:"header"`
	Mapping Mapping  `json:"mapping"`
	// Missing are the required fields without a column and the other half
	// of a name (mappedFields); while there are any, no row is checked.
	Missing []string `json:"missing"`
	Rows    int      `json:"rows"`
	// Checked: every row was checked, and those without an error of the
	// core also by the module.
	Checked  bool `json:"checked"`
	New      int  `json:"new"`
	Existing int  `json:"existing"`
	Failed   int  `json:"failed"`
	// Errors holds at most MaxListErrors, Warnings MaxListWarnings entries.
	Errors            []ListError  `json:"errors"`
	ErrorsTruncated   bool         `json:"errors_truncated"`
	Warnings          []ListError  `json:"warnings"`
	WarningsTruncated bool         `json:"warnings_truncated"`
	Sample            []ListSample `json:"sample"`
	// State and Digest are there once every row is fine; a save wants both.
	State  string `json:"state"`
	Digest string `json:"digest"`
}

// listCell is a checked cell: its text, or for a member its id, never
// both; nil and "" for an empty cell.
type listCell struct {
	text   *string
	member string
}

// listRow is a row the core has nothing against.
type listRow struct {
	line  int
	cells []listCell
}

// listCheck is what the core itself found out about the rows.
type listCheck struct {
	fields   []manifest.ImportField
	rows     []listRow
	failed   map[int]bool
	errors   []ListError
	warnings []ListError
	// names are the found members of the first rows for the sample, by line
	// and field; values the cells of every row by line and field, for the
	// errors of the module.
	names  map[int]map[string]string
	values map[int]map[string]string
}

// checkList checks the rows of t for the list of a with the mapping m,
// which has a column for every required field.
func (s *Service) checkList(ctx context.Context, a listAccess, t *vostable.Table, m Mapping) (*listCheck, error) {
	fields, _ := mappedFields(a.Kind, m)
	c := &listCheck{fields: fields, failed: map[int]bool{}, names: map[int]map[string]string{}, values: map[int]map[string]string{}}
	var find *memberIndex
	if slices.ContainsFunc(fields, func(f manifest.ImportField) bool { return f.Type == manifest.ImportMember }) {
		cfg, err := s.members.Fields(ctx)
		if err != nil {
			return nil, err
		}
		var active []members.Member
		if err := s.st.ReadTx(ctx, func(tx *sql.Tx) error {
			active, err = s.members.ActiveIn(ctx, tx, a.scope)
			return err
		}); err != nil {
			return nil, err
		}
		find = newMemberIndex(active, cfg.Has(members.FieldMemberNumber))
	}
	column := map[string]int{}
	for target, h := range m {
		column[target] = slices.Index(t.Header, h)
	}
	seen := map[string]bool{}
	for i, r := range t.Rows {
		row := listRow{line: r.Line}
		values := map[string]string{}
		c.values[r.Line] = values
		cell := func(target string) string {
			n, ok := column[target]
			if !ok {
				return ""
			}
			v := strings.TrimSpace(undefuse(strings.TrimSpace(r.Cell(n))))
			values[target] = v
			return v
		}
		fail := func(field, code, value string) {
			c.failed[r.Line] = true
			c.errors = append(c.errors, ListError{Line: r.Line, Field: field, Code: code, Value: cutText(value)})
		}
		unique := map[string]string{}
		for _, f := range fields {
			var out listCell
			bad := true
			switch f.Type {
			case manifest.ImportMember:
				number := cell(numberTarget(f.Key))
				name := memberName{whole: cell(nameTarget(f.Key)), given: cell(givenTarget(f.Key)), family: cell(familyTarget(f.Key))}
				values[f.Key] = number
				if number == "" {
					values[f.Key] = name.String()
				}
				if number == "" && name.String() == "" {
					bad = false
					break
				}
				if number == "" && name.half() {
					empty := givenTarget(f.Key)
					if name.given != "" {
						empty = familyTarget(f.Key)
					}
					fail(empty, CodeRequired, "")
					break
				}
				mem, target, code := find.member(f.Key, number, name)
				if code != "" {
					fail(target, code, values[f.Key])
					break
				}
				bad = false
				out.member, unique[f.Key] = mem.ID, mem.ID
				if i < SampleRows {
					if c.names[r.Line] == nil {
						c.names[r.Line] = map[string]string{}
					}
					c.names[r.Line][f.Key] = strings.TrimSpace(mem.GivenName + " " + mem.FamilyName)
				}
				if number != "" && name.String() != "" && !name.half() && !slices.Contains(find.names(name), mem.ID) {
					c.warnings = append(c.warnings, ListError{Line: r.Line, Field: name.target(f.Key), Code: CodeNameDiffers, Value: cutText(name.String())})
				}
			case manifest.ImportDate:
				v := cell(f.Key)
				if v == "" {
					bad = false
					break
				}
				d, ok := parseDate(v)
				if _, err := time.Parse(time.DateOnly, d); !ok || err != nil {
					fail(f.Key, CodeInvalidDate, v)
					break
				}
				bad = false
				out.text, unique[f.Key] = &d, d
			default:
				v := cell(f.Key)
				if v == "" {
					bad = false
					break
				}
				if utf8.RuneCountInString(v) > min(f.TextLimit(), manifest.MaxImportTextLen) {
					fail(f.Key, CodeTooLong, v)
					break
				}
				bad = false
				out.text, unique[f.Key] = &v, v
			}
			if !bad && f.Required && out.text == nil && out.member == "" {
				fail(f.Key, CodeRequired, "")
			}
			row.cells = append(row.cells, out)
		}
		if key, ok := uniqueKey(a.Kind.Unique, unique); ok {
			if seen[key] {
				field := ""
				if len(a.Kind.Unique) == 1 {
					field = a.Kind.Unique[0]
				}
				fail(field, CodeDuplicateRow, values[field])
			}
			seen[key] = true
		}
		if !c.failed[r.Line] {
			c.rows = append(c.rows, row)
		}
	}
	return c, nil
}

// uniqueKey joins the values of the unique fields; false if one is empty
// or wrong, which is an error of its own.
func uniqueKey(fields []string, values map[string]string) (string, bool) {
	parts := make([]string, len(fields))
	for i, f := range fields {
		v, ok := values[f]
		if !ok {
			return "", false
		}
		parts[i] = v
	}
	b, _ := json.Marshal(parts)
	return string(b), true
}

func cutText(v string) string { return cut([]string{v})[0] }

// memberIndex finds the members a table names, among those the account
// sees. Another member with the same name elsewhere is not in it, so the
// answer never tells of it.
type memberIndex struct {
	byNumber map[string]members.Member
	byName   map[string][]string
	byParts  map[[2]string][]string
	byID     map[string]members.Member
}

// memberName is the name of a member in a row: whole in one cell, or given
// and family name in one each, never both (checkListMapping).
type memberName struct{ whole, given, family string }

func (n memberName) String() string {
	if n.whole != "" {
		return n.whole
	}
	return strings.TrimSpace(n.given + " " + n.family)
}

// half reports whether only one of the two cells is filled.
func (n memberName) half() bool { return (n.given == "") != (n.family == "") }

// target is what an error about the name of the field key names.
func (n memberName) target(key string) string {
	if n.whole != "" {
		return nameTarget(key)
	}
	return key
}

func newMemberIndex(active []members.Member, numbers bool) *memberIndex {
	x := &memberIndex{byNumber: map[string]members.Member{}, byName: map[string][]string{}, byParts: map[[2]string][]string{}, byID: map[string]members.Member{}}
	for _, m := range active {
		x.byID[m.ID] = m
		if n := m.Details.MemberNumber; numbers && n != "" {
			x.byNumber[members.NumberKey(n)] = m
		}
		for _, k := range []string{members.FoldName(m.GivenName + " " + m.FamilyName), familyFirst(m.FamilyName, m.GivenName)} {
			x.byName[k] = append(x.byName[k], m.ID)
		}
		parts := nameParts(m.GivenName, m.FamilyName)
		x.byParts[parts] = append(x.byParts[parts], m.ID)
	}
	return x
}

func familyFirst(family, given string) string {
	return members.FoldName(family) + ", " + members.FoldName(given)
}

func nameParts(given, family string) [2]string {
	return [2]string{members.FoldName(given), members.FoldName(family)}
}

// names returns the ids of the members called n, each once: a whole name is
// "given family" or "family, given"; of two parts each has to fit its own,
// they are never joined and split anew.
func (x *memberIndex) names(n memberName) []string {
	if n.whole == "" {
		return x.byParts[nameParts(n.given, n.family)]
	}
	ids := slices.Clone(x.byName[members.FoldName(n.whole)])
	if family, given, ok := strings.Cut(n.whole, ","); ok {
		ids = append(ids, x.byName[familyFirst(family, given)]...)
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// member finds the member of the field key by number, or by name when the
// row has no number. A number nobody has is an error even if the name fits.
// On an error it returns the target and the code.
func (x *memberIndex) member(key, number string, name memberName) (m members.Member, target, code string) {
	if number != "" {
		m, ok := x.byNumber[members.NumberKey(number)]
		if !ok {
			return m, numberTarget(key), CodeMemberNotFound
		}
		return m, "", ""
	}
	switch ids := x.names(name); len(ids) {
	case 0:
		return m, name.target(key), CodeMemberNotFound
	case 1:
		return x.byID[ids[0]], "", ""
	}
	return m, name.target(key), CodeMemberAmbiguous
}

// PreviewList says what an import of file (read as t) into the list of a
// would do. With mapping nil it calls no module.
func (s *Service) PreviewList(ctx context.Context, account string, a listAccess, file []byte, t *vostable.Table, m Mapping) (*ListPreview, error) {
	p := &ListPreview{Format: t.Format, Sheets: append([]string{}, t.Sheets...), Sheet: t.Sheet, Header: t.Header, Rows: len(t.Rows),
		Errors: []ListError{}, Warnings: []ListError{}, Sample: []ListSample{}}
	if t.Sep != 0 {
		p.Sep = string(t.Sep)
	}
	for _, r := range t.Rows[:min(len(t.Rows), SampleRows)] {
		p.Sample = append(p.Sample, ListSample{Line: r.Line, Cells: cut(r.Cells), Members: map[string]string{}})
	}
	if m == nil {
		cfg, err := s.members.Fields(ctx)
		if err != nil {
			return nil, err
		}
		p.Mapping = suggestList(a.Kind, t.Header, cfg.Has(members.FieldMemberNumber))
		_, p.Missing = mappedFields(a.Kind, p.Mapping)
		return p, nil
	}
	if err := checkListMapping(a.Kind, m, t.Header); err != nil {
		return nil, err
	}
	p.Mapping = m
	if _, p.Missing = mappedFields(a.Kind, m); len(p.Missing) > 0 {
		return p, nil
	}
	c, err := s.checkList(ctx, a, t, m)
	if err != nil {
		return nil, err
	}
	for i := range p.Sample {
		if names := c.names[p.Sample[i].Line]; names != nil {
			p.Sample[i].Members = names
		}
	}
	var state string
	if len(c.rows) > 0 {
		res, err := s.callModule(ctx, listCall{account: account, access: a, check: c})
		if err != nil {
			return nil, err
		}
		p.New, p.Existing = res.check.New, len(res.check.Existing)
		c.addModuleErrors(res.check.Errors)
		p.Failed = res.check.Failed
		// A full list of the module may leave errors out.
		p.ErrorsTruncated = len(res.check.Errors) >= vosconform.MaxImportErrors
		if res.check.State != nil {
			state = *res.check.State
		}
	}
	p.Checked = true
	// The module counts the failed rows itself: it lists at most 500 errors.
	p.Failed += len(t.Rows) - len(c.rows)
	slices.SortStableFunc(c.errors, func(a, b ListError) int { return a.Line - b.Line })
	p.ErrorsTruncated = p.ErrorsTruncated || len(c.errors) > MaxListErrors
	p.WarningsTruncated = len(c.warnings) > MaxListWarnings
	p.Errors = append(p.Errors, c.errors[:min(len(c.errors), MaxListErrors)]...)
	p.Warnings = append(p.Warnings, c.warnings[:min(len(c.warnings), MaxListWarnings)]...)
	if p.Failed == 0 && state != "" {
		p.State, p.Digest = state, listDigest(a, file, t, m, c, state)
	}
	return p, nil
}

// SaveList imports file (read as t) into the list of a if digest is the
// one of the preview with state. It never sends twice. The caller passes a
// context that outlives the request.
func (s *Service) SaveList(ctx context.Context, account string, a listAccess, file []byte, t *vostable.Table, m Mapping, state, digest string) (created, existing int, err error) {
	if err := checkListMapping(a.Kind, m, t.Header); err != nil {
		return 0, 0, err
	}
	if _, missing := mappedFields(a.Kind, m); len(missing) > 0 {
		return 0, 0, errListChanged
	}
	c, err := s.checkList(ctx, a, t, m)
	if err != nil {
		return 0, 0, err
	}
	if len(c.failed) > 0 || len(c.rows) == 0 || listDigest(a, file, t, m, c, state) != digest {
		return 0, 0, errListChanged
	}
	res, err := s.callModule(ctx, listCall{account: account, access: a, check: c, state: state, save: true})
	if err != nil {
		return 0, 0, err
	}
	return res.save.Created, res.save.Existing, nil
}

// listDigest identifies what a preview showed: the file and how it was
// read, the mapping, the list, the members found in each row and the state
// of the module.
func listDigest(a listAccess, file []byte, t *vostable.Table, m Mapping, c *listCheck, state string) string {
	sum := sha256.Sum256(file)
	found := make([][]string, len(c.rows))
	for i, r := range c.rows {
		found[i] = []string{}
		for _, cell := range r.cells {
			if cell.member != "" {
				found[i] = append(found[i], cell.member)
			}
		}
	}
	b, err := json.Marshal(struct {
		File    string
		Sep     rune
		Sheet   int
		Mapping Mapping
		Module  string
		Kind    manifest.ImportKind
		Members [][]string
		State   string
	}{hex.EncodeToString(sum[:]), t.Sep, t.Sheet, m, a.Module, a.Kind, found, state})
	if err != nil {
		panic(err) // strings and numbers only
	}
	d := sha256.Sum256(b)
	return hex.EncodeToString(d[:])
}
