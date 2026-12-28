package clubimport

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"vereinos.org/vereinos/core/internal/members"
	"vereinos.org/vereinos/sdk/vostable"
)

const (
	// MaxOptions is the most bytes of the answers of a request.
	MaxOptions = 32 << 10
	// MaxListed is the most entries of each list of rows in a preview.
	MaxListed = 100
	// maxExamples is the most examples of a question.
	maxExamples = 3
	// maxEmailCell is the most characters of an email cell: the limit of
	// the register is above MaxCell.
	maxEmailCell = 254
)

// CodePostalFourDigits: a German postal code of four digits, where a
// spreadsheet most likely dropped the leading zero, and Answers do not say
// to add it.
const CodePostalFourDigits = "postal_code_four_digits"

// Answers are what the person said to the questions of a preview.
type Answers struct {
	// JoinedOn (YYYY-MM-DD) is the joining date of the rows without one
	// that are no member of the register by their id.
	JoinedOn string `json:"joined_on,omitempty"`
	// FillPostal and FillPhone add the leading zero; nil is not answered
	// and does the same as false.
	FillPostal *bool `json:"fill_postal,omitempty"`
	FillPhone  *bool `json:"fill_phone,omitempty"`
	// Enable are the optional fields the import turns on in the club if they
	// are off and a row brings a value. It needs access.ClubWrite.
	Enable []string `json:"enable,omitempty"`
	// Rows answers for single duplicate rows, by line.
	Rows map[string]RowAnswer `json:"rows,omitempty"`
}

// RowAnswer is either leaving the row out, or an own joining date, or that
// the row is another person than the rows with the same name and date, or
// both of the latter. Distinct solves duplicates only if all of them that
// stay have it.
type RowAnswer struct {
	JoinedOn string `json:"joined_on,omitempty"`
	Omit     bool   `json:"omit,omitempty"`
	Distinct bool   `json:"distinct,omitempty"`
}

var errOptions = &ValidationError{Fields: map[string]string{"options": CodeInvalid}}

// decodeAnswers reads the form field options. Whether the rows are ones of
// the file is checked by Analyze.
func decodeAnswers(data []byte) (Answers, error) {
	var a *Answers
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil || a == nil {
		return Answers{}, errOptions
	}
	if _, err := dec.Token(); err != io.EOF {
		return Answers{}, errOptions
	}
	if a.JoinedOn != "" && !isDate(a.JoinedOn) {
		return Answers{}, errOptions
	}
	for _, f := range a.Enable {
		if !slices.Contains(members.ImportOptional, f) {
			return Answers{}, errOptions
		}
	}
	for line, r := range a.Rows {
		if n, err := strconv.Atoi(line); err != nil || strconv.Itoa(n) != line {
			return Answers{}, errOptions
		}
		if (r.JoinedOn != "" || r.Distinct) == r.Omit || r.JoinedOn != "" && !isDate(r.JoinedOn) {
			return Answers{}, errOptions
		}
	}
	return *a, nil
}

func isDate(v string) bool {
	_, err := time.Parse(time.DateOnly, v)
	return err == nil
}

// Questions are what a preview asks the person once for all rows. A
// question stays when it is answered, so the answer can change; nil is
// nothing to ask.
type Questions struct {
	// JoinedOn: rows have no joining date.
	JoinedOn *Question `json:"joined_on"`
	// PostalCode: German postal codes have four digits.
	PostalCode *Question `json:"postal_code"`
	// Phone: numbers start neither with 0 nor with +.
	Phone *Question `json:"phone"`
}

// Question counts the rows it is about, with up to three examples of what
// yes would do.
type Question struct {
	Count    int       `json:"count"`
	Examples []Example `json:"examples"`
}

// Example is a value of the file and what yes would make of it.
type Example struct {
	From string `json:"from"`
	To   string `json:"to"`
}

func ask(q **Question, from, to string) {
	if *q == nil {
		*q = &Question{Examples: []Example{}}
	}
	(*q).Count++
	e := Example{from, to}
	if to != "" && len((*q).Examples) < maxExamples && !slices.Contains((*q).Examples, e) {
		(*q).Examples = append((*q).Examples, e)
	}
}

// DuplicateRow is a row whose name and joining date another row of the
// file has as well, or had before the answers: the rows stay listed when
// they are answered. Rows of the same Group have the same name.
type DuplicateRow struct {
	Line     int    `json:"line"`
	Group    int    `json:"group"`
	Name     string `json:"name"`
	JoinedOn string `json:"joined_on"`
	// BaseJoinedOn is the date before the answers for single rows. Of the
	// rows of a Group with the same one, one has to stay.
	BaseJoinedOn string `json:"base_joined_on"`
	// Details are the cells by field in which the rows of the Group differ,
	// also the empty ones, each cut to MaxCell characters.
	Details map[string]string `json:"details"`
	// Shared: the date comes from Answers.JoinedOn, so the row can get its
	// own.
	Shared bool `json:"shared"`
	// Omitted: the row is left out. Open: it still is a duplicate.
	Omitted bool `json:"omitted"`
	Open    bool `json:"open"`
	// More: a row of the same person that stays is not in the list, so this
	// one can be left out whatever the answers for the listed ones are.
	More bool `json:"more"`

	distinct bool
}

// ContactRow is a row with contact data the import does not take.
type ContactRow struct {
	Line int    `json:"line"`
	Name string `json:"name"`
}

// PhoneRow is a phone number that starts with 49, which may be the
// country code without + or an area code without 0.
type PhoneRow struct {
	Line  int    `json:"line"`
	Phone string `json:"phone"`
}

// NameWarning is a new row whose name the register has with another
// joining date.
type NameWarning struct {
	Line             int    `json:"line"`
	Name             string `json:"name"`
	JoinedOn         string `json:"joined_on"`
	RegisterJoinedOn string `json:"register_joined_on"`
}

// combinedAddress finds a postal code and a place in one cell.
var combinedAddress = regexp.MustCompile(`(^|[^\pL\d])\d{4,5}\s+\pL{2}`)

var fourDigits = regexp.MustCompile(`^\d{4}$`)

// contactRun checks the contact data of the rows and collects what the
// preview says about them.
type contactRun struct {
	s   *Service
	m   Mapping
	col map[string]int
	// club are the fields that are turned on, cfg those and the ones the
	// import turns on.
	club, cfg members.FieldConfig
	answers   Answers
	p         *Preview
}

// check puts the optional fields of a row into res.im and the codes of
// the wrong ones into res.codes. A value the register already has for the
// member raises neither a question nor an error.
func (c contactRun) check(res *rowResult) {
	register := members.Details{}
	if res.member != nil {
		register = res.member.Details
	}
	country := c.country(res, register.Country)
	for _, f := range members.ImportOptional {
		v := res.values[f]
		if v == "" || !c.cfg.Has(f) {
			continue
		}
		limit := MaxCell
		if f == FieldEmail {
			limit = maxEmailCell
		}
		if vostable.RuneOffset(v, limit) < len(v) {
			res.codes[f] = CodeCellTooLong
			continue
		}
		if f == FieldCountry {
			if code, ok := members.CountryCode(v); ok {
				v = code
			}
		}
		stored, code := c.s.members.CheckImportOptional(f, v)
		if old := register.Get(f); old != "" && (v == old || code == "" && stored == old) {
			res.im.Details.Put(f, old)
			continue
		}
		switch f {
		case FieldPostalCode:
			if fourDigits.MatchString(v) && (country == "" || country == "DE") {
				ask(&c.p.Questions.PostalCode, v, "0"+v)
				if !isTrue(c.answers.FillPostal) {
					res.codes[f] = CodePostalFourDigits
					continue
				}
				v = "0" + v
			}
		case FieldPhone:
			v = c.phone(res.r.Line, v)
		case FieldMemberNumber:
			c.p.NumberHint = c.p.NumberHint || res.r.IsNumber(c.col[f])
		}
		if stored, code = c.s.members.CheckImportOptional(f, v); code != "" {
			res.codes[f] = code
			continue
		}
		res.im.Details.Put(f, stored)
	}
	for _, f := range []string{FieldStreet, FieldPostalCode, FieldCity} {
		if v := res.values[f]; c.cfg.Has(f) && v != register.Get(f) && combinedAddress.MatchString(v) {
			c.p.CombinedAddress++
			break
		}
	}
}

// country is the code of the country of a row, also while the field is
// turned off: "" is none, "?" one that is not known.
func (c contactRun) country(res *rowResult, register string) string {
	v := res.values[FieldCountry]
	if v == "" {
		return register
	}
	if code, ok := members.CountryCode(v); ok {
		return code
	}
	return "?"
}

// phone returns v with a leading zero if one is missing and the person
// wants it. Spaces, brackets, - and / before the first digit do not count.
func (c contactRun) phone(line int, v string) string {
	i := strings.IndexFunc(v, func(r rune) bool { return !strings.ContainsRune(" ()-/", r) })
	if i < 0 || v[i] < '1' || v[i] > '9' {
		return v
	}
	if strings.HasPrefix(v[i:], "49") {
		c.p.CheckPhones, c.p.CheckPhonesTruncated = list(c.p.CheckPhones, PhoneRow{line, v}, c.p.CheckPhonesTruncated)
		return v
	}
	filled := v[:i] + "0" + v[i:]
	ask(&c.p.Questions.Phone, v, filled)
	if isTrue(c.answers.FillPhone) {
		return filled
	}
	return v
}

// dropped notes the fields with a value that are turned off and lists the
// row if it has contact data that the import does not take: all of a member
// recognized without its id, else that of fields that stay off.
func (c contactRun) dropped(res *rowResult) {
	drops := false
	for _, f := range members.ImportOptional {
		if res.values[f] == "" {
			continue
		}
		drops = drops || res.existing || !c.cfg.Has(f)
		off := &c.p.Disabled
		if res.existing {
			off = &c.p.ExistingDisabled
		}
		if !c.club.Has(f) && !slices.Contains(*off, f) {
			*off = append(*off, f)
		}
	}
	if !drops {
		return
	}
	c.p.WithoutContacts++
	c.p.ContactRows, c.p.ContactRowsTruncated = list(c.p.ContactRows, ContactRow{res.r.Line, rowName(res.values)}, c.p.ContactRowsTruncated)
	if res.existing {
		c.p.ExistingContacts++
	}
}

// inFieldOrder sorts optional fields like members.ImportOptional.
func inFieldOrder(fields []string) {
	slices.SortFunc(fields, func(x, y string) int {
		return slices.Index(members.ImportOptional, x) - slices.Index(members.ImportOptional, y)
	})
}

// list appends v unless the list is full; the second result is whether it
// was cut.
func list[T any](l []T, v T, truncated bool) ([]T, bool) {
	if len(l) == MaxListed {
		return l, true
	}
	return append(l, v), truncated
}

func isTrue(b *bool) bool { return b != nil && *b }

// joinDates sets the joining date of every row without one, checks the
// answers for single rows and lists the duplicate ones. It runs before
// checkRow, on the cells as they are.
//
// Duplicates are found twice: with the common date alone (base) and with
// the answers for the rows (joined). A row counts with either, so it
// stays listed, and its answer allowed, once it is solved.
func (a Answers) joinDates(p *Preview, results []rowResult) error {
	type key struct{ name, date string }
	base, now := map[key]int{}, map[key]int{}
	kept := map[key]int{}
	baseKey := make([]key, len(results))
	nowKey := make([]key, len(results))
	answered := 0
	for i := range results {
		res := &results[i]
		answer, ok := a.Rows[strconv.Itoa(res.r.Line)]
		if ok {
			answered++
		}
		if res.member != nil {
			if ok {
				return errOptions
			}
			continue
		}
		date, _ := parseDate(res.values[FieldJoinedOn])
		if date == "" {
			ask(&p.Questions.JoinedOn, "", "")
			date, res.shared = a.JoinedOn, a.JoinedOn != ""
		}
		res.values[FieldJoinedOn] = date
		given, family := res.values[FieldGivenName], res.values[FieldFamilyName]
		if given == "" || family == "" || !isDate(date) || res.codes[""] != "" {
			if ok {
				return errOptions
			}
			continue
		}
		name := members.ImportKey(given, family, "")
		baseKey[i] = key{name, date}
		if answer.JoinedOn != "" {
			if !res.shared {
				return errOptions
			}
			res.values[FieldJoinedOn] = answer.JoinedOn
		}
		res.omit, res.distinct = answer.Omit, answer.Distinct
		nowKey[i] = key{name, res.values[FieldJoinedOn]}
		base[baseKey[i]]++
		now[nowKey[i]]++
		if !res.omit {
			kept[baseKey[i]]++
			if nowKey[i] != baseKey[i] {
				kept[nowKey[i]]++
			}
		}
	}
	if answered != len(a.Rows) {
		// An answer for a line the file does not have.
		return errOptions
	}

	sets := map[key]rowSet{}
	for i, res := range results {
		if nowKey[i].name != "" && !res.omit {
			set := sets[nowKey[i]]
			set.count++
			if res.distinct {
				set.distinct++
			}
			sets[nowKey[i]] = set
		}
	}
	groups := map[string]int{}
	var rows [][]DuplicateRow // by group
	for i, res := range results {
		own := nowKey[i] != baseKey[i]
		inBase, inNow := base[baseKey[i]] > 1, now[nowKey[i]] > 1
		if nowKey[i].name == "" || !inBase && !inNow {
			if res.omit || own || res.distinct {
				return errOptions
			}
			continue
		}
		if own && !inBase || res.omit && kept[baseKey[i]] == 0 {
			return errOptions
		}
		group := groups[nowKey[i].name]
		if group == 0 {
			rows = append(rows, nil)
			group = len(rows)
			groups[nowKey[i].name] = group
		}
		set := sets[nowKey[i]]
		rows[group-1] = append(rows[group-1], DuplicateRow{Line: res.r.Line, Group: group, Name: rowName(res.values),
			JoinedOn: res.values[FieldJoinedOn], BaseJoinedOn: baseKey[i].date, Details: duplicateDetails(res.values),
			Shared: res.shared, Omitted: res.omit, Open: !res.omit && set.count > 1 && !set.solved(), distinct: res.distinct})
	}
	p.listDuplicates(rows)
	return nil
}

// duplicateDetails are the cells that can tell two rows of the same name
// and date apart.
func duplicateDetails(values map[string]string) map[string]string {
	out := map[string]string{}
	for _, f := range append([]string{FieldID, FieldLeftOn, FieldStatus, FieldDepartment, FieldFeeType}, members.ImportOptional...) {
		if v, ok := values[f]; ok {
			out[f] = cut([]string{v})[0]
		}
	}
	return out
}

// listDuplicates lists whole groups, as a row without the others of its
// person can be neither judged nor solved. Groups with open rows go first
// into a list that is too long, or it could not be solved to the end. Only
// a group longer than the list is cut itself, again with its open rows
// first, those that still lack an answer before the others.
func (p *Preview) listDuplicates(groups [][]DuplicateRow) {
	isOpen := func(d DuplicateRow) bool { return d.Open }
	openFirst := func(x, y bool) int {
		switch {
		case x == y:
			return 0
		case x:
			return -1
		}
		return 1
	}
	slices.SortStableFunc(groups, func(x, y []DuplicateRow) int {
		return openFirst(slices.ContainsFunc(x, isOpen), slices.ContainsFunc(y, isOpen))
	})
	for _, g := range groups {
		for f, v := range g[0].Details {
			if !slices.ContainsFunc(g, func(d DuplicateRow) bool { return d.Details[f] != v }) {
				for _, d := range g {
					delete(d.Details, f)
				}
			}
		}
		if len(p.Duplicates)+len(g) > MaxListed {
			p.DuplicatesTruncated = true
			if len(p.Duplicates) > 0 {
				break
			}
			slices.SortStableFunc(g, func(x, y DuplicateRow) int {
				return cmp.Or(openFirst(x.Open && !x.distinct, y.Open && !y.distinct), openFirst(x.Open, y.Open))
			})
			rest := g[MaxListed:]
			g = g[:MaxListed]
			for i, d := range g {
				g[i].More = slices.ContainsFunc(rest, func(r DuplicateRow) bool {
					return !r.Omitted && (r.BaseJoinedOn == d.BaseJoinedOn || r.JoinedOn == d.BaseJoinedOn)
				})
			}
		}
		p.Duplicates = append(p.Duplicates, g...)
	}
	slices.SortFunc(p.Duplicates, func(x, y DuplicateRow) int {
		if x.Group != y.Group {
			return x.Group - y.Group
		}
		return x.Line - y.Line
	})
}

func rowName(values map[string]string) string {
	return cut([]string{strings.Join(strings.Fields(values[FieldGivenName]+" "+values[FieldFamilyName]), " ")})[0]
}

// warnNames marks and lists the new rows whose name a member has with
// another joining date. For the digest it returns a checksum of those dates for
// every row, also beyond the list, "" without any. The dates themselves
// would grow with rows times members of the same name.
func (p *Preview) warnNames(register []members.Member, results []rowResult) []string {
	joined := map[string][]string{}
	for _, mem := range register {
		k := members.ImportKey(mem.GivenName, mem.FamilyName, "")
		joined[k] = append(joined[k], mem.JoinedOn)
	}
	type namesake struct{ first, sum string }
	namesakes := make(map[string]namesake, len(joined))
	for k, dates := range joined {
		slices.Sort(dates)
		h := sha256.New()
		for _, d := range dates {
			_, _ = io.WriteString(h, d+"\n")
		}
		namesakes[k] = namesake{dates[0], hex.EncodeToString(h.Sum(nil))}
	}
	out := make([]string, len(results))
	for i := range results {
		res := &results[i]
		if res.member != nil || res.existing || res.im.GivenName == "" || res.im.FamilyName == "" {
			continue
		}
		if res.codes[""] == members.CodeNamesakeInRegister {
			// It has the date of a member, too.
			continue
		}
		if have, ok := namesakes[members.ImportKey(res.im.GivenName, res.im.FamilyName, "")]; ok {
			out[i] = have.sum
			res.namesake = true
			p.NameWarnings, p.NameWarningsTruncated = list(p.NameWarnings,
				NameWarning{Line: res.r.Line, Name: rowName(res.values), JoinedOn: res.im.JoinedOn, RegisterJoinedOn: have.first}, p.NameWarningsTruncated)
		}
	}
	return out
}

// matchNumbers refuses a membership number that two rows, or a row and
// another member, would have after the import, whatever its case. The
// numbers of rows that take effect count, those of the members they change
// do not, so two members can swap theirs. members.ImportWith checks the
// same in its transaction.
func matchNumbers(register []members.Member, results []rowResult) {
	changes := func(res *rowResult) string {
		n := res.im.Details.MemberNumber
		if res.existing || res.member != nil && n == res.member.Details.MemberNumber {
			return ""
		}
		return members.NumberKey(n)
	}
	rows := map[string]int{}
	changed := map[string]bool{}
	for i := range results {
		if n := changes(&results[i]); n != "" {
			rows[n]++
			if mem := results[i].member; mem != nil {
				changed[mem.ID] = true
			}
		}
	}
	held := map[string]bool{}
	for _, mem := range register {
		if !changed[mem.ID] {
			held[members.NumberKey(mem.Details.MemberNumber)] = true
		}
	}
	for i := range results {
		res := &results[i]
		switch n := changes(res); {
		case n == "":
		case rows[n] > 1:
			res.codes[FieldMemberNumber] = members.CodeDuplicateInFile
		case held[n]:
			res.codes[FieldMemberNumber] = members.CodeTaken
		}
	}
}
