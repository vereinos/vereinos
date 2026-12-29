package members

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/store"
)

// Field error codes only an import returns.
const (
	// CodeRetentionExpired: the retention period after leaving has run
	// out, so the register must not hold the person any more.
	CodeRetentionExpired = "retention_expired"
	// CodeDuplicateInFile: the same person (ImportKey) or the same member
	// id is in the import twice.
	CodeDuplicateInFile = "duplicate_in_file"
	// CodeNamesakeInRegister: the import has several people with the same
	// ImportKey (ImportMember.Distinct), and the register has some of them
	// but not all; the import does not guess who is missing.
	CodeNamesakeInRegister = "namesake_in_register"
	// CodeDuplicateMember: after an update, a member would have the
	// ImportKey of another member or of a new one.
	CodeDuplicateMember = "duplicate_member"
	// CodeAlreadyLeft: an update would change a leaving that has taken
	// effect; a returning person joins anew.
	CodeAlreadyLeft = "already_left"
	// CodeBeforeBirth: an update would move the joining date before the
	// date of birth of the member.
	CodeBeforeBirth = "before_birth"
	// CodeBirthDateHidden: the date of birth is turned on and the actor may
	// not see it, so no update of theirs moves a joining date back,
	// whatever date is stored (Changes.BirthDateHidden).
	CodeBirthDateHidden = "birth_date_hidden"
	// CodeInvalidID: a member id that does not have the form of the ids
	// of the register.
	CodeInvalidID = "invalid_id"
)

// DetailSource is the detail of member.create, member.update and
// member.leave that tells where a change came from; SourceImport is its
// value for Import.
const (
	DetailSource = "source"
	SourceImport = "import"
)

// ImportMember is one member of an import. Dates are YYYY-MM-DD; LeftOn
// is "" while the member has not left. Details are the optional fields of
// ImportOptional; "" means no value. Distinct says that the member is another
// person than those of the import with the same ImportKey; it counts only if
// all of them have it, and it is not stored.
type ImportMember struct {
	GivenName  string
	FamilyName string
	JoinedOn   string
	LeftOn     string
	Details    Details
	Distinct   bool
}

// ImportOptional are the optional fields an import takes: all but the date
// of birth, in the order of OptionalFields.
var ImportOptional = slices.DeleteFunc(slices.Clone(OptionalFields), func(f string) bool { return f == FieldBirthDate })

// ImportUpdate is a change of a member by an import. Nil fields of
// Changes stay as they are; LeftOn "" keeps the leaving date, any other
// date sets or replaces it (as Leave). An import never removes a value:
// neither a leaving date nor an optional field (Changes.Optional holds no
// ""). Expect holds the values the preview saw; one that no longer
// holds when the transaction reads the member is ErrImportStale.
type ImportUpdate struct {
	ID      string
	Changes Changes
	LeftOn  string
	Expect  ImportExpect
}

// ImportExpect are values of a member an update relies on; nil ones are
// not compared.
type ImportExpect struct {
	GivenName  *string
	FamilyName *string
	JoinedOn   *string
	LeftOn     *string
	Optional   map[string]string
}

// holds reports whether m still has the expected values.
func (e ImportExpect) holds(m Member) bool {
	same := func(want *string, got string) bool { return want == nil || *want == got }
	for f, v := range e.Optional {
		if v != m.Details.Get(f) {
			return false
		}
	}
	return same(e.GivenName, m.GivenName) && same(e.FamilyName, m.FamilyName) &&
		same(e.JoinedOn, m.JoinedOn) && same(e.LeftOn, m.LeftOn)
}

// ErrImportStale means a member to change has changed since the preview.
var ErrImportStale = errors.New("members: import: member changed since the preview")

// ImportResult counts what Import did: members created, members changed
// and members skipped, because the register has them already or an
// update changes nothing.
type ImportResult struct {
	Created int
	Updated int
	Skipped int
}

// ImportSummary returns the audit entry Import records last, in the same
// transaction, with what it did.
type ImportSummary func(ImportResult) audit.Entry

// ImportAfter runs in the transaction of ImportWith after the members are
// written and before the summary. ids holds the member of every entry of
// ms: the new one, or the one of the register with the same ImportKey;
// "" when more than one member of the register has that key.
// Its error rolls everything back. The department memberships of an import
// go this way, so the member register does not know departments.
type ImportAfter func(ctx context.Context, tx *sql.Tx, ids []string) error

// CheckImport validates im with the rules of Create and Leave and, for a
// member that left, the retention period: one whose period has run out
// would be erased by the next purge and must not be created. The optional
// fields are checked as by Create, but not whether they are turned on. It
// returns im with the values in their stored form and the codes per field,
// nil if it is valid.
func (s *Service) CheckImport(im ImportMember) (ImportMember, map[string]string) {
	fields := map[string]string{}
	im.GivenName = checkName(fields, "given_name", im.GivenName)
	im.FamilyName = checkName(fields, "family_name", im.FamilyName)
	checkDate(fields, "joined_on", im.JoinedOn)
	if im.LeftOn != "" {
		switch left, err := time.Parse(time.DateOnly, im.LeftOn); {
		case err != nil || left.Format(time.DateOnly) != im.LeftOn:
			fields["left_on"] = CodeInvalidDate
		case fields["joined_on"] == "" && im.LeftOn < im.JoinedOn:
			fields["left_on"] = CodeBeforeJoined
		case left.Year()+s.retention < s.now().Year():
			fields["left_on"] = CodeRetentionExpired
		}
	}
	for _, f := range im.Details.Set() {
		if !slices.Contains(ImportOptional, f) {
			fields[f] = CodeInvalid
			continue
		}
		im.Details.Put(f, checkOptional(fields, f, im.Details.Get(f), s.today()))
	}
	if len(fields) == 0 {
		return im, nil
	}
	return im, fields
}

// CheckImportOptional checks one optional field of ImportOptional as
// CheckImport does and returns the stored form of v and a code, "" if it is
// valid.
func (s *Service) CheckImportOptional(field, v string) (string, string) {
	fields := map[string]string{}
	v = checkOptional(fields, field, v, s.today())
	return v, fields[field]
}

// ImportKey is what makes two members the same person for an import:
// given and family name with case folded and white space collapsed, and
// the joining date.
func ImportKey(givenName, familyName, joinedOn string) string {
	return foldName(givenName) + "\x00" + foldName(familyName) + "\x00" + joinedOn
}

func (m ImportMember) key() string { return ImportKey(m.GivenName, m.FamilyName, m.JoinedOn) }

// NumberKey is what makes two membership numbers the same: "a-1" and "A-1"
// are, as for the unique index of migration 0045.
func NumberKey(number string) string { return strings.ToLower(number) }

// foldName collapses white space to single spaces and maps every rune to
// the smallest rune of its Unicode simple case folding orbit, so "MÜLLER"
// and "müller" fold alike.
func foldName(v string) string {
	var b strings.Builder
	for i, word := range strings.Fields(v) {
		if i > 0 {
			b.WriteByte(' ')
		}
		for _, r := range word {
			b.WriteRune(foldRune(r))
		}
	}
	return b.String()
}

func foldRune(r rune) rune {
	least := r
	for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
		least = min(least, f)
	}
	return least
}

// ValidID reports whether id has the form of the ids of the register (a
// UUID in lower case).
func ValidID(id string) bool { return validID(id) }

// ImportRegister returns every member of the register, also those who
// left, for the preview of an import. It lives only in the memory of the
// request.
func (s *Service) ImportRegister(ctx context.Context) ([]Member, error) {
	ms, err := allMembers(ctx, s.st.DB())
	if err != nil {
		return nil, fmt.Errorf("members: import register: %w", err)
	}
	return ms, nil
}

// ActiveIn returns, read in q, the members who have not left and whom sc
// covers, for finding the members a table of an import names.
func (s *Service) ActiveIn(ctx context.Context, q Querier, sc access.Scope) ([]Member, error) {
	all, err := allMembers(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("members: active members: %w", err)
	}
	in := map[string]bool{}
	if !sc.All {
		ids, err := s.inScope(ctx, q, sc.Departments)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			in[id] = true
		}
	}
	return slices.DeleteFunc(all, func(m Member) bool { return s.Status(m) != StatusActive || !sc.All && !in[m.ID] }), nil
}

// FoldName is what makes two names the same for an import: case folded and
// white space collapsed.
func FoldName(v string) string { return foldName(v) }

// DiffImport compares the member m with the row im of an import (checked
// with CheckImport) and returns the update that makes m like the row, the
// changed fields in the order given_name, family_name, joined_on, left_on,
// ImportOptional and the codes per field, nil if the update is valid. Only
// the fields in mapped count; an unmapped field stays as it is, and so does
// one the row has no value for: an import never removes a value. For
// left_on: a member without leaving date gets the one of the row; a leaving
// date in the future is replaced by another date; a leaving that has taken
// effect (today or before) cannot change, any other date is
// CodeAlreadyLeft. The update expects the values of m in the mapped fields
// (left_on also for a mapped status, the country also for a mapped postal
// code, which are checked against them). cfg are the turned-on optional fields;
// birthDateHidden tells that the actor may not see the date of birth.
func (s *Service) DiffImport(m Member, im ImportMember, mapped []string, cfg FieldConfig, birthDateHidden bool) (ImportUpdate, []string, map[string]string) {
	u := ImportUpdate{ID: m.ID, Changes: Changes{BirthDateHidden: birthDateHidden}}
	has := func(f string) bool { return slices.Contains(mapped, f) }
	expect := func(f string, v string) *string {
		if has(f) {
			return &v
		}
		return nil
	}
	u.Expect = ImportExpect{
		GivenName:  expect("given_name", m.GivenName),
		FamilyName: expect("family_name", m.FamilyName),
		JoinedOn:   expect("joined_on", m.JoinedOn),
		LeftOn:     expect("left_on", m.LeftOn),
	}
	if u.Expect.LeftOn == nil && has("status") {
		u.Expect.LeftOn = &m.LeftOn
	}
	if has("given_name") && im.GivenName != "" && im.GivenName != m.GivenName {
		u.Changes.GivenName = &im.GivenName
	}
	if has("family_name") && im.FamilyName != "" && im.FamilyName != m.FamilyName {
		u.Changes.FamilyName = &im.FamilyName
	}
	if has("joined_on") && im.JoinedOn != "" && im.JoinedOn != m.JoinedOn {
		u.Changes.JoinedOn = &im.JoinedOn
	}
	if has("left_on") && im.LeftOn != "" && im.LeftOn != m.LeftOn {
		if m.LeftOn != "" && s.Status(m) == StatusLeft {
			return ImportUpdate{}, nil, map[string]string{"left_on": CodeAlreadyLeft}
		}
		u.LeftOn = im.LeftOn
	}
	for _, f := range ImportOptional {
		if has(f) || f == FieldCountry && has(FieldPostalCode) {
			if u.Expect.Optional == nil {
				u.Expect.Optional = map[string]string{}
			}
			u.Expect.Optional[f] = m.Details.Get(f)
		}
		if v := im.Details.Get(f); has(f) && v != "" && v != m.Details.Get(f) {
			if u.Changes.Optional == nil {
				u.Changes.Optional = map[string]string{}
			}
			u.Changes.Optional[f] = v
		}
	}
	_, changed, codes := s.applyUpdate(m, u, cfg)
	if codes != nil {
		return ImportUpdate{}, nil, codes
	}
	return u, changed, nil
}

// applyUpdate returns m with u applied, the changed fields and the codes
// per field, nil if the result is valid: a leaving that has taken effect
// does not change, the leaving date is not before the joining date, and
// the joining date is not before the date of birth. With
// Changes.BirthDateHidden, while cfg has the date of birth, no joining date
// moves back, as in UpdateIn.
func (s *Service) applyUpdate(m Member, u ImportUpdate, cfg FieldConfig) (Member, []string, map[string]string) {
	if j := u.Changes.JoinedOn; j != nil && *j < m.JoinedOn {
		switch {
		case u.Changes.BirthDateHidden && cfg.Has(FieldBirthDate):
			return m, nil, map[string]string{"joined_on": CodeBirthDateHidden}
		case *j < m.Details.BirthDate:
			return m, nil, map[string]string{"joined_on": CodeBeforeBirth}
		}
	}
	for f := range u.Changes.Optional {
		if !cfg.Has(f) {
			return m, nil, map[string]string{f: CodeDisabled}
		}
	}
	var changed []string
	set := func(field string, dst *string, v *string) {
		if v != nil && *v != *dst {
			*dst = *v
			changed = append(changed, field)
		}
	}
	set("given_name", &m.GivenName, u.Changes.GivenName)
	set("family_name", &m.FamilyName, u.Changes.FamilyName)
	set("joined_on", &m.JoinedOn, u.Changes.JoinedOn)
	if u.LeftOn != "" && u.LeftOn != m.LeftOn {
		if m.LeftOn != "" && s.Status(m) == StatusLeft {
			return m, nil, map[string]string{"left_on": CodeAlreadyLeft}
		}
		m.LeftOn = u.LeftOn
		changed = append(changed, "left_on")
	}
	if m.LeftOn != "" && m.LeftOn < m.JoinedOn {
		if slices.Contains(changed, "left_on") {
			return m, nil, map[string]string{"left_on": CodeBeforeJoined}
		}
		return m, nil, map[string]string{"joined_on": CodeAfterLeft}
	}
	for _, f := range ImportOptional {
		if v := u.Changes.Optional[f]; v != "" && v != m.Details.Get(f) {
			m.Details.Put(f, v)
			changed = append(changed, f)
		}
	}
	return m, changed, nil
}

// checkUpdate validates the values of u like CheckImport, and its id.
func (s *Service) checkUpdate(u ImportUpdate) (ImportUpdate, map[string]string) {
	fields := map[string]string{}
	if !validID(u.ID) {
		fields["id"] = CodeInvalidID
	}
	if c := u.Changes.GivenName; c != nil {
		v := checkName(fields, "given_name", *c)
		u.Changes.GivenName = &v
	}
	if c := u.Changes.FamilyName; c != nil {
		v := checkName(fields, "family_name", *c)
		u.Changes.FamilyName = &v
	}
	if c := u.Changes.JoinedOn; c != nil {
		checkDate(fields, "joined_on", *c)
	}
	if len(u.Changes.Optional) > 0 {
		clean := make(map[string]string, len(u.Changes.Optional))
		for f, v := range u.Changes.Optional {
			if !slices.Contains(ImportOptional, f) {
				fields[f] = CodeInvalid
				continue
			}
			if clean[f] = checkOptional(fields, f, v, s.today()); clean[f] == "" {
				fields[f] = CodeRequired
			}
		}
		u.Changes.Optional = clean
	}
	if u.LeftOn != "" {
		switch left, err := time.Parse(time.DateOnly, u.LeftOn); {
		case err != nil || left.Format(time.DateOnly) != u.LeftOn:
			fields["left_on"] = CodeInvalidDate
		case left.Year()+s.retention < s.now().Year():
			fields["left_on"] = CodeRetentionExpired
		}
	}
	if len(fields) == 0 {
		return u, nil
	}
	return u, fields
}

// NamesIn returns the given and family names of all members, also of
// those who left, that occur in one of texts without regard to case
// (Unicode simple folding), each once. The list of all names lives only
// in memory; what it returns is no more than the texts hold. It never
// returns nil.
func (s *Service) NamesIn(ctx context.Context, texts []string) ([]string, error) {
	out := []string{}
	folded := make([]string, 0, len(texts))
	for _, t := range texts {
		if t = strings.Map(foldRune, t); t != "" {
			folded = append(folded, t)
		}
	}
	if len(folded) == 0 {
		return out, nil
	}
	rows, err := s.st.DB().QueryContext(ctx, `SELECT given_name, family_name FROM members`)
	if err != nil {
		return nil, fmt.Errorf("members: names: %w", err)
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var given, family string
		if err := rows.Scan(&given, &family); err != nil {
			return nil, fmt.Errorf("members: names: %w", err)
		}
		for _, name := range []string{given, family} {
			name = strings.TrimSpace(name)
			key := strings.Map(foldRune, name)
			if name == "" || seen[key] {
				continue
			}
			if slices.ContainsFunc(folded, func(t string) bool { return strings.Contains(t, key) }) {
				seen[key] = true
				out = append(out, name)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("members: names: %w", err)
	}
	return out, nil
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func allMembers(ctx context.Context, q querier) ([]Member, error) {
	rows, err := q.QueryContext(ctx, selectMember)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Member
	for rows.Next() {
		m, err := scanMember(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Import creates the members of ms that are not yet in the register and
// applies the updates us, all or none.
//
// Before anything changes it checks every member again with CheckImport
// and every update with the rules of Update and Leave; it refuses two
// members with the same ImportKey, unless all of that key are Distinct, or two updates of the same id
// (CodeDuplicateInFile). For every update with a leaving date the hook of
// SetLeaveGuard runs, as for Leave; its error stops the import. The hook of
// SetLeaveCheckTx runs in the transaction for every changed leaving date.
//
// Then one transaction reads the register, refuses an update whose member
// is gone (ErrNotFound) or no longer has the values of Expect
// (ErrImportStale), applies the updates in memory and refuses an update
// that gives a member the ImportKey of another member or of a new one
// (CodeDuplicateMember). It refuses an optional field that is not turned on
// (CodeDisabled) and a membership number another member would have as well
// (CodeTaken); two members may swap theirs. It skips the members of
// ms the register has (by ImportKey, after the updates); of Distinct ones it
// must have all or none (CodeNamesakeInRegister). It inserts the
// others with their leaving date and records member.create (detail fields
// for the optional ones), then writes
// the updates with member.update (detail fields) and the leaving dates
// with member.leave (detail replaced=true if it replaces one), all with
// the detail source=import. An update that changes nothing is skipped.
// summary, if not nil, gives the entry recorded last. Any error rolls
// everything back; the trigger of migration 0036 refuses the leaving of
// the last effective administrator (ErrLastAdmin). After the commit the
// hook of SetAfterLeave runs for every leaving date; its errors are only
// logged.
//
// A ValidationError names the fields as "<index>.<field>" for ms and
// "update.<index>.<field>" for us, never a value. No error names an id.
func (s *Service) Import(ctx context.Context, by audit.Actor, ms []ImportMember, us []ImportUpdate, summary ImportSummary) (ImportResult, error) {
	return s.ImportWith(ctx, by, ms, us, nil, summary, nil)
}

// ImportWith is Import that first turns on the optional fields of enable in
// its transaction, so they stay off if the import fails, and with after,
// which runs in it as well (see ImportAfter); nil for both is Import. The
// caller checks the right to change the fields. A joining date an update moves past the
// start of a department membership is the field code
// CodeAfterDepartmentStart of that update.
func (s *Service) ImportWith(ctx context.Context, by audit.Actor, ms []ImportMember, us []ImportUpdate, enable []string, summary ImportSummary, after ImportAfter) (ImportResult, error) {
	if err := checkActor(by); err != nil {
		return ImportResult{}, err
	}
	if err := checkFieldNames(enable); err != nil {
		return ImportResult{}, err
	}
	fields := map[string]string{}
	clean := make([]ImportMember, len(ms))
	newKeys := make(map[string]int, len(ms))
	plain := map[string]bool{} // keys with a member that is not Distinct
	for i, m := range ms {
		var codes map[string]string
		clean[i], codes = s.CheckImport(m)
		for f, code := range codes {
			fields[fmt.Sprintf("%d.%s", i, f)] = code
		}
		key := clean[i].key()
		newKeys[key]++
		plain[key] = plain[key] || !m.Distinct
	}
	seen := make(map[string]bool, len(newKeys))
	for i, m := range clean {
		key := m.key()
		if seen[key] && plain[key] {
			fields[fmt.Sprintf("%d.member", i)] = CodeDuplicateInFile
		}
		seen[key] = true
	}
	updates := make([]ImportUpdate, len(us))
	ids := make(map[string]bool, len(us))
	for i, u := range us {
		var codes map[string]string
		updates[i], codes = s.checkUpdate(u)
		for f, code := range codes {
			fields[fmt.Sprintf("update.%d.%s", i, f)] = code
		}
		if ids[u.ID] {
			fields[fmt.Sprintf("update.%d.member", i)] = CodeDuplicateInFile
		}
		ids[u.ID] = true
	}
	if len(fields) > 0 {
		return ImportResult{}, &ValidationError{Fields: fields}
	}
	if s.leaveGuard != nil {
		for _, u := range updates {
			if u.LeftOn == "" {
				continue
			}
			if err := s.leaveGuard(ctx, by, u.ID, u.LeftOn); err != nil {
				return ImportResult{}, fmt.Errorf("members: import: leave guard: %w", err)
			}
		}
	}

	var res ImportResult
	var left []string
	ts := s.timestamp()
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		res, left = ImportResult{}, nil
		register, err := allMembers(ctx, tx)
		if err != nil {
			return err
		}
		if err := s.enableTx(ctx, tx, by, enable); err != nil {
			return err
		}
		cfg, err := readFields(ctx, tx)
		if err != nil {
			return err
		}
		byID := make(map[string]Member, len(register))
		for _, m := range register {
			byID[m.ID] = m
		}
		type change struct {
			old, m  Member
			changed []string
			index   int
		}
		var changes []change
		for i, u := range updates {
			old, ok := byID[u.ID]
			if !ok {
				return ErrNotFound
			}
			// The digest of the preview is checked before the leave guard
			// runs; a change in between must not be overwritten.
			if !u.Expect.holds(old) {
				return ErrImportStale
			}
			m, changed, codes := s.applyUpdate(old, u, cfg)
			if codes != nil {
				verr := &ValidationError{Fields: map[string]string{}}
				for f, code := range codes {
					verr.Fields[fmt.Sprintf("update.%d.%s", i, f)] = code
				}
				return verr
			}
			if len(changed) == 0 {
				res.Skipped++
				continue
			}
			byID[u.ID] = m
			changes = append(changes, change{old, m, changed, i})
		}
		// clubimport.matchKeys does the same for the preview; here it runs
		// again on the register the transaction reads.
		keys := make(map[string]int, len(byID))
		idOf := make(map[string]string, len(byID))
		for _, m := range byID {
			k := ImportKey(m.GivenName, m.FamilyName, m.JoinedOn)
			keys[k]++
			idOf[k] = m.ID
		}
		for i, c := range changes {
			key := ImportKey(c.m.GivenName, c.m.FamilyName, c.m.JoinedOn)
			if key != ImportKey(c.old.GivenName, c.old.FamilyName, c.old.JoinedOn) && (keys[key] > 1 || newKeys[key] > 0) {
				return &ValidationError{Fields: map[string]string{fmt.Sprintf("update.%d.member", i): CodeDuplicateMember}}
			}
		}
		partly := map[string]string{}
		for i, m := range clean {
			if n := keys[m.key()]; n > 0 && n < newKeys[m.key()] {
				partly[fmt.Sprintf("%d.member", i)] = CodeNamesakeInRegister
			}
		}
		if len(partly) > 0 {
			return &ValidationError{Fields: partly}
		}
		// The unique index would refuse a number twice without telling the
		// row; clubimport.matchNumbers names the rows in the preview.
		numbers := map[string]int{}
		for _, m := range byID {
			numbers[NumberKey(m.Details.MemberNumber)]++
		}
		isNew := func(m ImportMember) bool { return keys[m.key()] == 0 }
		for _, m := range clean {
			if isNew(m) {
				numbers[NumberKey(m.Details.MemberNumber)]++
			}
		}
		delete(numbers, "")
		taken := map[string]string{}
		for _, c := range changes {
			if slices.Contains(c.changed, FieldMemberNumber) && numbers[NumberKey(c.m.Details.MemberNumber)] > 1 {
				taken[fmt.Sprintf("update.%d.%s", c.index, FieldMemberNumber)] = CodeTaken
			}
		}
		for i, m := range clean {
			if isNew(m) && numbers[NumberKey(m.Details.MemberNumber)] > 1 {
				taken[fmt.Sprintf("%d.%s", i, FieldMemberNumber)] = CodeTaken
			}
		}
		if len(taken) > 0 {
			return &ValidationError{Fields: taken}
		}
		// The numbers that change go first, so two members can swap theirs
		// and a new one can take a number that becomes free.
		for _, c := range changes {
			if !slices.Contains(c.changed, FieldMemberNumber) || c.old.Details.MemberNumber == "" {
				continue
			}
			if _, err := tx.ExecContext(ctx, `UPDATE members SET member_number = NULL WHERE id = ?`, c.m.ID); err != nil {
				return err
			}
		}

		ids := make([]string, len(clean))
		for i, m := range clean {
			if k := m.key(); keys[k] > 0 {
				if keys[k] == 1 {
					ids[i] = idOf[k]
				}
				res.Skipped++
				continue
			}
			id := newID()
			ids[i] = id
			var leftOn any
			if m.LeftOn != "" {
				leftOn = m.LeftOn
			}
			set := m.Details.Set()
			for _, f := range set {
				if !cfg.Has(f) {
					return &ValidationError{Fields: map[string]string{fmt.Sprintf("%d.%s", i, f): CodeDisabled}}
				}
			}
			args := append([]any{id, m.GivenName, m.FamilyName, m.JoinedOn, leftOn, ts, ts}, optionalArgs(Member{Details: m.Details})...)
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO members (id, given_name, family_name, joined_on, left_on, created_at, updated_at, `+optionalColumns+`)
				 VALUES (?, ?, ?, ?, ?, ?, ?, `+optionalMarks+`)`, args...); err != nil {
				return err
			}
			details := map[string]string{DetailSource: SourceImport}
			if len(set) > 0 {
				details["fields"] = strings.Join(set, ",")
			}
			if err := s.record(ctx, tx, by, ActionCreate, id, details); err != nil {
				return err
			}
			res.Created++
		}
		for _, c := range changes {
			fields := slices.DeleteFunc(slices.Clone(c.changed), func(f string) bool { return f == "left_on" })
			if len(fields) == 0 {
				continue
			}
			args := append([]any{c.m.GivenName, c.m.FamilyName, c.m.JoinedOn, ts}, optionalArgs(c.m)...)
			if _, err := tx.ExecContext(ctx,
				`UPDATE members SET given_name = ?, family_name = ?, joined_on = ?, updated_at = ?, `+optionalSets+` WHERE id = ?`,
				append(args, c.m.ID)...); err != nil {
				if store.IsJoinedAfterDepartmentStart(err) {
					return &ValidationError{Fields: map[string]string{fmt.Sprintf("update.%d.joined_on", c.index): CodeAfterDepartmentStart}}
				}
				return err
			}
			slices.Sort(fields)
			if err := s.record(ctx, tx, by, ActionUpdate, c.m.ID, map[string]string{"fields": strings.Join(fields, ","), DetailSource: SourceImport}); err != nil {
				return err
			}
		}
		for _, c := range changes {
			if c.m.LeftOn == c.old.LeftOn {
				continue
			}
			if _, err := tx.ExecContext(ctx, `UPDATE members SET left_on = ?, updated_at = ? WHERE id = ?`, c.m.LeftOn, ts, c.m.ID); err != nil {
				if store.IsLastEffectiveAdmin(err) {
					// The guard checked before this transaction; the trigger of
					// migration 0036 catches what changed in between.
					return ErrLastAdmin
				}
				return err
			}
			if s.leaveCheckTx != nil {
				if err := s.leaveCheckTx(ctx, tx, by, c.m.ID, c.old.LeftOn); err != nil {
					return err
				}
			}
			details := map[string]string{DetailSource: SourceImport}
			if c.old.LeftOn != "" {
				details["replaced"] = "true"
			}
			if err := s.record(ctx, tx, by, ActionLeave, c.m.ID, details); err != nil {
				return err
			}
			if s.leaveTx != nil {
				if err := s.leaveTx(ctx, tx, by, c.m.ID); err != nil {
					return err
				}
			}
			left = append(left, c.m.ID)
		}
		res.Updated = len(changes)
		if after != nil {
			if err := after(ctx, tx, ids); err != nil {
				return err
			}
		}
		if summary == nil {
			return nil
		}
		_, err = s.log.AppendTx(ctx, tx, summary(res))
		return err
	})
	if err != nil {
		return ImportResult{}, fmt.Errorf("members: import: %w", err)
	}
	if s.afterLeave != nil {
		for _, id := range left {
			// As in Leave: the leaving dates are stored; the caller of the
			// hook catches up later.
			if err := s.afterLeave(context.WithoutCancel(ctx), id); err != nil {
				slog.ErrorContext(ctx, "members: after-leave hook failed after an import", "err", err)
			}
		}
	}
	return res, nil
}
