package clubexport

import (
	"bufio"
	"context"
	"encoding/csv"
	"encoding/json"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"vereinos.org/vereinos/core/internal/calendar"
	"vereinos.org/vereinos/core/internal/departments"
	"vereinos.org/vereinos/core/internal/members"
	"vereinos.org/vereinos/core/internal/roles"
	"vereinos.org/vereinos/core/internal/xlsx"
)

// maxLine is the most octets of a vCard line before folding (RFC 6350 3.2).
const maxLine = 75

// row is one line of an export: a member, a role, an assignment or an
// event.
type row interface {
	// text is the value of col in a cell of CSV or XLSX.
	text(col string) string
	// json is the value of col in JSON.
	json(col string) any
}

// writer writes one format: begin once, row per row, end once.
type writer interface {
	begin() error
	row(r row) error
	end() error
}

// Stages of write at which an error happened; logs name them instead of
// the error, which may name a person.
const (
	stageRead  = "read"
	stageWrite = "write"
)

// write reads the rows of req page by page and writes them to out in the
// format of req; it never holds more than one page. It returns how many
// rows it wrote and, with an error, the stage it failed at.
func (s *Service) write(ctx context.Context, out io.Writer, req Request, at time.Time) (int, string, error) {
	buf := bufio.NewWriter(out)
	wr := s.newWriter(buf, req, at)
	if err := wr.begin(); err != nil {
		return 0, stageWrite, err
	}
	n := 0
	emit := func(r row) error {
		if err := wr.row(r); err != nil {
			return err
		}
		n++
		return nil
	}
	if stage, err := s.rows(ctx, req, emit); err != nil {
		return n, stage, err
	}
	if err := wr.end(); err != nil {
		return n, stageWrite, err
	}
	if err := buf.Flush(); err != nil {
		return n, stageWrite, err
	}
	return n, "", nil
}

// rows reads the rows of the kind of req and hands each to emit; with an
// error it returns the stage it failed at.
func (s *Service) rows(ctx context.Context, req Request, emit func(row) error) (string, error) {
	if req.Kind.Module != "" {
		return s.moduleRows(ctx, req, emit)
	}
	switch req.Kind.Key {
	case KindRoles:
		rs := req.roles
		if rs == nil {
			var err error
			if rs, err = s.roles.ListRoles(ctx); err != nil {
				return stageRead, err
			}
		}
		for _, r := range rs {
			if err := emit(roleRow(r)); err != nil {
				return stageWrite, err
			}
		}
	case KindRoleAssignments:
		for offset := 0; ; offset += s.pageSize {
			page, err := s.roles.ListAssignments(ctx, s.pageSize, offset)
			if err != nil {
				return stageRead, err
			}
			for _, a := range page {
				if err := emit(assignmentRow(a)); err != nil {
					return stageWrite, err
				}
			}
			if len(page) < s.pageSize {
				break
			}
		}
	case KindCalendar:
		loc := s.calendar.Location("")
		var werr error
		err := s.calendar.ClubEvents(ctx, req.Account, s.pageSize, func(e calendar.Event) error {
			werr = emit(eventRow{e: e, lang: req.Lang, loc: loc})
			return werr
		})
		switch {
		case err != nil && err == werr:
			return stageWrite, err
		case err != nil:
			return stageRead, err
		}
	case KindDepartments:
		nodes, err := s.depts.Structure(ctx)
		if err != nil {
			return stageRead, err
		}
		for _, n := range nodes {
			if err := emit(departmentRow(n)); err != nil {
				return stageWrite, err
			}
		}
	case KindMemberships:
		for offset := 0; ; offset += s.pageSize {
			page, err := s.depts.MembershipRows(ctx, scopeOf(req.Status), s.pageSize, offset)
			if err != nil {
				return stageRead, err
			}
			for _, m := range page {
				if err := emit(membershipRow(m)); err != nil {
					return stageWrite, err
				}
			}
			if len(page) < s.pageSize {
				break
			}
		}
	case KindGroups:
		return s.groupRows(ctx, req, emit)
	case KindGroupMembers:
		return s.groupMemberRows(ctx, emit)
	default:
		withDepts := s.depts != nil && slices.Contains(req.Columns, "departments")
		withGroups := s.groups != nil && slices.Contains(req.Columns, "groups")
		day := ""
		if withGroups {
			day = s.groups.Today()
		}
		for offset := 0; ; offset += s.pageSize {
			page, err := s.members.List(ctx, members.ListOptions{Status: req.Status, Limit: s.pageSize, Offset: offset})
			if err != nil {
				return stageRead, err
			}
			ids := make([]string, len(page))
			for i, m := range page {
				ids[i] = m.ID
			}
			var paths, names map[string][]string
			if withDepts {
				if paths, err = s.depts.CurrentPaths(ctx, ids); err != nil {
					return stageRead, err
				}
			}
			if withGroups && len(ids) > 0 {
				if names, err = s.groups.GroupNamesOf(ctx, ids, day); err != nil {
					return stageRead, err
				}
			}
			for _, m := range page {
				if err := emit(memberRow{m: m, status: s.members.Status(m), departments: paths[m.ID], groups: names[m.ID]}); err != nil {
					return stageWrite, err
				}
			}
			if len(page) < s.pageSize {
				break
			}
		}
	}
	return "", nil
}

// count is the number of rows req will export at this moment. It keeps
// the role list in req, so a download reads it once.
func (s *Service) count(ctx context.Context, req *Request) (int, error) {
	switch req.Kind.Key {
	case KindRoles:
		rs, err := s.roles.ListRoles(ctx)
		if err != nil {
			return 0, err
		}
		// Not nil, so rows knows the list was read.
		req.roles = append([]roles.Role{}, rs...)
		return len(rs), nil
	case KindRoleAssignments:
		return s.roles.CountAssignments(ctx)
	case KindCalendar:
		return s.calendar.CountClubEvents(ctx, req.Account)
	case KindDepartments:
		nodes, err := s.depts.Structure(ctx)
		return len(nodes), err
	case KindMemberships:
		return s.depts.CountMemberships(ctx, scopeOf(req.Status))
	case KindGroups, KindGroupMembers:
		return s.groupCount(ctx, req.Kind.Key == KindGroupMembers)
	default:
		return s.members.Count(ctx, req.Status)
	}
}

// disabled are the columns of k whose optional field is turned off.
func (s *Service) disabled(ctx context.Context, k Kind) ([]string, error) {
	if k.Key != KindMembers {
		return nil, nil
	}
	cfg, err := s.members.Fields(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(slices.Clone(members.ImportOptional), cfg.Has), nil
}

func (s *Service) newWriter(w *bufio.Writer, req Request, at time.Time) writer {
	switch req.Format {
	case FormatICS:
		return &icsWriter{ics: s.calendar.NewICS(w), lang: req.Lang, fields: calendar.ICSFields{
			Description: slices.Contains(req.Columns, "description"),
			Location:    slices.Contains(req.Columns, "location"),
			URL:         slices.Contains(req.Columns, "url"),
		}}
	case FormatXLSX:
		return &xlsxWriter{x: xlsx.NewWriter(w, sheetName(req.Kind)), cols: req.Columns, header: req.header()}
	case FormatJSON:
		return &jsonWriter{w: w, kind: req.Kind, cols: req.Columns, at: at}
	case FormatVCard:
		return &vcardWriter{w: w, uid: slices.Contains(req.Columns, "id")}
	default:
		c := csv.NewWriter(w)
		c.Comma = req.Sep
		c.UseCRLF = true
		return &csvWriter{w: w, c: c, cols: req.Columns, header: req.header()}
	}
}

// memberRow is a member with its status on the day of the export, the
// paths of the departments and the names of the groups it is in that day.
type memberRow struct {
	m           members.Member
	status      members.Status
	departments []string
	groups      []string
}

// text is "" for left_on while the member has not left.
func (r memberRow) text(col string) string {
	switch col {
	case "given_name":
		return r.m.GivenName
	case "family_name":
		return r.m.FamilyName
	case "joined_on":
		return r.m.JoinedOn
	case "left_on":
		return r.m.LeftOn
	case "status":
		return string(r.status)
	case "departments":
		return strings.Join(r.departments, "; ")
	case "groups":
		return strings.Join(r.groups, "; ")
	case "id":
		return r.m.ID
	}
	return r.m.Details.Get(col)
}

// json is null for left_on while the member has not left and for a
// contact field without a value; departments is
// a list of paths, groups a list of names.
func (r memberRow) json(col string) any {
	switch {
	case col == "left_on" && r.m.LeftOn == "":
		return nil
	case col == "departments":
		return nonNil(r.departments)
	case col == "groups":
		return nonNil(r.groups)
	case slices.Contains(members.ImportOptional, col) && r.m.Details.Get(col) == "":
		return nil
	}
	return r.text(col)
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// departmentRow is a department with its path and fee types.
type departmentRow departments.Node

// text joins the names of the fee types with "; ".
func (r departmentRow) text(col string) string {
	switch col {
	case "id":
		return r.ID
	case "key":
		return r.Key
	case "name":
		return r.Name
	case "parent_id":
		return r.ParentID
	case "path":
		return r.Path
	case "fee_types":
		return strings.Join(r.feeTypes(), "; ")
	}
	return ""
}

// json is null for parent_id at the top; fee_types is a list of names.
func (r departmentRow) json(col string) any {
	switch col {
	case "parent_id":
		if r.ParentID == "" {
			return nil
		}
	case "fee_types":
		return r.feeTypes()
	}
	return r.text(col)
}

func (r departmentRow) feeTypes() []string {
	out := make([]string, len(r.FeeTypes))
	for i, f := range r.FeeTypes {
		out[i] = f.Name
	}
	return out
}

// membershipRow is a membership with the names of member, department and
// fee type.
type membershipRow departments.MembershipRow

func (r membershipRow) text(col string) string {
	switch col {
	case "member_id":
		return r.MemberID
	case "given_name":
		return r.GivenName
	case "family_name":
		return r.FamilyName
	case "department":
		return r.Department
	case "path":
		return r.Path
	case "fee_type":
		return r.FeeType
	case "started_on":
		return r.StartedOn
	case "ended_on":
		return r.EndedOn
	case "status":
		return string(r.Status)
	}
	return ""
}

// json is null for an empty fee type and an open end.
func (r membershipRow) json(col string) any {
	if (col == "fee_type" || col == "ended_on") && r.text(col) == "" {
		return nil
	}
	return r.text(col)
}

// roleRow is a role with its stored rights, like the role API: the
// built-in admin has none stored.
type roleRow roles.Role

func (r roleRow) text(col string) string {
	switch col {
	case "id":
		return r.ID
	case "name":
		return r.Name
	case "builtin":
		return strconv.FormatBool(r.Builtin)
	case "rights":
		return strings.Join(r.rights(), " ")
	}
	return ""
}

func (r roleRow) json(col string) any {
	switch col {
	case "builtin":
		return r.Builtin
	case "rights":
		return r.rights()
	}
	return r.text(col)
}

// rights are the stored rights, sorted, never nil.
func (r roleRow) rights() []string {
	out := make([]string, len(r.Rights))
	for i, right := range r.Rights {
		out[i] = string(right)
	}
	slices.Sort(out)
	return out
}

// assignmentRow is a role held by an account, with the name of its member.
type assignmentRow roles.Assignment

func (r assignmentRow) text(col string) string {
	switch col {
	case "role_id":
		return r.RoleID
	case "role_name":
		return r.RoleName
	case "given_name":
		return r.GivenName
	case "family_name":
		return r.FamilyName
	case "member_id":
		return r.MemberID
	case "account_id":
		return r.PrincipalID
	}
	return ""
}

func (r assignmentRow) json(col string) any { return r.text(col) }

// eventRow is a club event with its texts in lang and its times in loc,
// the club's zone.
type eventRow struct {
	e    calendar.Event
	lang string
	loc  *time.Location
}

// Layouts of the times in CSV and XLSX.
const (
	cellTime = "2006-01-02 15:04"
	dateOnly = "2006-01-02"
)

// text has the times in the club's zone, of an all-day event the dates
// with the last day as end.
func (r eventRow) text(col string) string {
	switch col {
	case "start":
		if r.e.AllDay {
			return r.e.StartDate
		}
		return r.e.Start.In(r.loc).Format(cellTime)
	case "end":
		if r.e.AllDay {
			return r.lastDay()
		}
		return r.e.End.In(r.loc).Format(cellTime)
	case "all_day":
		return strconv.FormatBool(r.e.AllDay)
	case "title":
		return calendar.InLang(r.e.Title, r.lang)
	case "location":
		return r.e.Location
	case "description":
		return calendar.InLang(r.e.Text, r.lang)
	case "url":
		return r.e.URL
	case "source":
		return r.e.Source
	}
	return ""
}

// json has the times in RFC 3339 with the offset of the club's zone, of
// an all-day event the dates as in text; all_day is a bool and an empty
// location, description or url is null.
func (r eventRow) json(col string) any {
	switch col {
	case "start":
		if !r.e.AllDay {
			return r.e.Start.In(r.loc).Format(time.RFC3339)
		}
	case "end":
		if !r.e.AllDay {
			return r.e.End.In(r.loc).Format(time.RFC3339)
		}
	case "all_day":
		return r.e.AllDay
	case "location", "description", "url":
		if v := r.text(col); v != "" {
			return v
		}
		return nil
	}
	return r.text(col)
}

// lastDay is the last day of an all-day event: the store keeps the end
// exclusive, as iCalendar does.
func (r eventRow) lastDay() string {
	d, err := time.Parse(dateOnly, r.e.EndDate)
	if err != nil {
		return r.e.EndDate
	}
	return d.AddDate(0, 0, -1).Format(dateOnly)
}

// icsWriter writes the club events with the writer of the subscription
// link; only the chosen optional properties go in.
type icsWriter struct {
	ics    *calendar.ICS
	lang   string
	fields calendar.ICSFields
}

func (w *icsWriter) begin() error { return w.ics.Begin() }

func (w *icsWriter) row(r row) error {
	// Only the club events offer iCalendar.
	return w.ics.Event(r.(eventRow).e, w.lang, w.fields)
}

func (w *icsWriter) end() error { return w.ics.End() }

// xlsxWriter writes the rows into the one sheet of a workbook.
type xlsxWriter struct {
	x      *xlsx.Writer
	cols   []string
	header []string
}

func (w *xlsxWriter) begin() error { return w.x.Begin(w.header) }

func (w *xlsxWriter) row(r row) error {
	cells := make([]string, len(w.cols))
	for i, col := range w.cols {
		cells[i] = r.text(col)
	}
	return w.x.Row(cells)
}

func (w *xlsxWriter) end() error { return w.x.End() }

// csvWriter writes UTF-8 with a byte order mark (Excel needs it to read
// UTF-8) and header as first row.
type csvWriter struct {
	w      *bufio.Writer
	c      *csv.Writer
	cols   []string
	header []string
}

func (c *csvWriter) begin() error {
	if _, err := c.w.WriteString("\ufeff"); err != nil {
		return err
	}
	return c.c.Write(c.header)
}

func (c *csvWriter) row(r row) error {
	rec := make([]string, len(c.cols))
	num, _ := r.(interface{ number(col string) bool })
	for i, col := range c.cols {
		if num != nil && num.number(col) {
			rec[i] = r.text(col)
			continue
		}
		rec[i] = defuse(r.text(col))
	}
	return c.c.Write(rec)
}

func (c *csvWriter) end() error {
	c.c.Flush()
	return c.c.Error()
}

// defuse keeps a spreadsheet from reading a cell as a formula (CSV
// injection): a cell that starts with =, +, -, @, tab or carriage return
// gets a leading apostrophe.
func defuse(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}

// jsonWriter writes {"format":…,"exported_at":…,"columns":[…],"<key>":[…]}
// with only the chosen keys per row, in the order of the columns; format
// and key come from the kind.
type jsonWriter struct {
	w     *bufio.Writer
	kind  Kind
	cols  []string
	at    time.Time
	count int
}

func (j *jsonWriter) begin() error {
	cols, err := json.Marshal(j.cols)
	if err != nil {
		return err
	}
	_, err = j.w.WriteString(`{"format":"` + j.kind.JSONFormat + `","exported_at":"` + j.at.UTC().Format(time.RFC3339) + `","columns":` + string(cols) + `,"` + j.kind.JSONKey + `":[`)
	return err
}

func (j *jsonWriter) row(r row) error {
	if j.count > 0 {
		if err := j.w.WriteByte(','); err != nil {
			return err
		}
	}
	j.count++
	if _, err := j.w.WriteString("\n{"); err != nil {
		return err
	}
	for i, col := range j.cols {
		if i > 0 {
			if err := j.w.WriteByte(','); err != nil {
				return err
			}
		}
		raw, err := json.Marshal(r.json(col))
		if err != nil {
			return err
		}
		if _, err := j.w.WriteString(`"` + col + `":` + string(raw)); err != nil {
			return err
		}
	}
	return j.w.WriteByte('}')
}

func (j *jsonWriter) end() error {
	_, err := j.w.WriteString("\n]}\n")
	return err
}

// vcardWriter writes one vCard 4.0 (RFC 6350) per member with the name
// only: the core keeps no contact data. UID only if the column id is
// chosen. Only members offer vCard.
type vcardWriter struct {
	w   *bufio.Writer
	uid bool
}

func (v *vcardWriter) begin() error { return nil }

func (v *vcardWriter) row(r row) error {
	given, family := r.text("given_name"), r.text("family_name")
	lines := []string{
		"BEGIN:VCARD",
		"VERSION:4.0",
		"KIND:individual",
		"FN:" + vcardText(strings.TrimSpace(given+" "+family)),
		"N:" + vcardText(family) + ";" + vcardText(given) + ";;;",
	}
	if v.uid {
		lines = append(lines, "UID:urn:uuid:"+r.text("id"))
	}
	lines = append(lines, "END:VCARD")
	for _, l := range lines {
		if _, err := v.w.WriteString(fold(l)); err != nil {
			return err
		}
	}
	return nil
}

func (v *vcardWriter) end() error { return nil }

// vcardText escapes a text value (RFC 6350 3.4): backslash, comma,
// semicolon and line breaks.
var vcardEscaper = strings.NewReplacer(`\`, `\\`, `,`, `\,`, `;`, `\;`, "\r\n", `\n`, "\n", `\n`, "\r", `\n`)

func vcardText(s string) string { return vcardEscaper.Replace(s) }

// fold ends a content line with CRLF and folds it after at most maxLine
// octets (RFC 6350 3.2); a continuation line starts with a space, which
// counts toward its octets. A multi-octet character is never split.
func fold(line string) string {
	var b strings.Builder
	limit := maxLine
	for len(line) > limit {
		cut := limit
		for cut > 0 && !utf8.RuneStart(line[cut]) {
			cut--
		}
		b.WriteString(line[:cut])
		b.WriteString("\r\n ")
		line = line[cut:]
		limit = maxLine - 1
	}
	b.WriteString(line)
	b.WriteString("\r\n")
	return b.String()
}
