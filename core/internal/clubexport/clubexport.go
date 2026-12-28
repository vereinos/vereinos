// Package clubexport exports the member list, the roles, the role
// assignments, the departments, the department memberships, the groups,
// the members of the groups and the club events of the club as XLSX, CSV,
// JSON, (members only) vCard or (club events only) iCalendar, and the
// kinds of data the modules declare in provides.exports as XLSX, CSV or
// JSON, fetched page by page from the module (docs/export.md); it keeps
// the state of the export wizard per account, so "Later" can offer to
// continue on the desk.
//
// It is apart from package dataexport, which builds the access report of
// one person (Art. 15 GDPR). A download needs the rights of its kind (the
// club events none) and a freshly confirmed session, is written to the
// answer page by page while the data is read, and is recorded in the audit
// log with field names and a count only. Nothing is stored on the server;
// logs never carry names, member or account IDs or file content.
package clubexport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"time"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/calendar"
	"vereinos.org/vereinos/core/internal/departments"
	"vereinos.org/vereinos/core/internal/manifest"
	"vereinos.org/vereinos/core/internal/members"
	"vereinos.org/vereinos/core/internal/roles"
	"vereinos.org/vereinos/core/internal/store"
)

// Paths of the API and of the page in the web UI.
const (
	Prefix   = "/api/v1/club-export"
	PagePath = "/verwaltung/export"
)

// Audit actions, one per kind of data.
const (
	ActionMembers         = "export.members"
	ActionRoles           = "export.roles"
	ActionRoleAssignments = "export.role_assignments"
	ActionCalendar        = "export.calendar"
	ActionDepartments     = "export.departments"
	ActionMemberships     = "export.department_memberships"
	ActionGroups          = "export.groups"
	ActionGroupMembers    = "export.group_members"
)

// Kinds of data the export offers.
const (
	KindMembers         = "members"
	KindRoles           = "roles"
	KindRoleAssignments = "role_assignments"
	KindCalendar        = "calendar"
	KindDepartments     = "departments"
	KindMemberships     = "department_memberships"
	KindGroups          = "groups"
	KindGroupMembers    = "group_members"
)

// Format is a file format of the export.
type Format string

const (
	FormatXLSX  Format = "xlsx"
	FormatCSV   Format = "csv"
	FormatJSON  Format = "json"
	FormatVCard Format = "vcard"
	FormatICS   Format = "ics"
)

// Formats are all formats in the order the UI offers them; a kind offers
// a part of them (Kind.Formats).
var Formats = []Format{FormatXLSX, FormatCSV, FormatJSON, FormatVCard, FormatICS}

// ICSColumns are the columns an iCalendar file cannot do without.
var ICSColumns = []string{"title", "start", "end"}

// Kind describes a kind of data: its columns in their usual order, the
// formats it offers, the rights a download needs and its audit action.
type Kind struct {
	Key     string
	Path    string // path segment of the API and start of the file name
	Columns []string
	// Preselected is as small as makes sense, without IDs.
	Preselected []string
	Formats     []Format
	// Rights may be empty: then a download needs a fresh session only.
	Rights []access.Right
	// ColumnRights are the rights a column needs on top of Rights: GET
	// …/kinds lists it only with them, and a download that chooses it
	// without them is 403.
	ColumnRights map[string][]access.Right
	Action       string
	// Status tells whether the filter status applies.
	Status bool
	// Lang tells whether the texts come in a language of choice.
	Lang bool
	// Headers are the first row of CSV and XLSX by language and column. With
	// them Lang concerns only that row, and without a language, or in one
	// they lack, it holds the keys of the columns.
	Headers map[string]map[string]string
	// JSONFormat and JSONKey name the JSON document and its list.
	JSONFormat string
	JSONKey    string
	// Departments tells whether the kind reads the club structure; without
	// a DepartmentSource it is not offered.
	Departments bool
	// Groups tells whether the kind reads the groups; without a
	// GroupSource it is not offered.
	Groups bool
	// Module is the ID of the module of a module kind, "" for a kind of
	// the core.
	Module string
	// export is the declaration of a module kind in its manifest, upstream
	// where the core reaches its module ("" while it is not active),
	// moduleName the name of the module by language.
	export     manifest.ExportKind
	upstream   string
	moduleName map[string]string
}

// memberHeaders are part of the file format, not texts of the web UI: a
// changed translation must not break importing the file again
// (clubimport.MemberTargets knows them).
var memberHeaders = map[string]map[string]string{
	"de": {
		"given_name": "Vorname", "family_name": "Nachname", "joined_on": "Eintritt", "left_on": "Austritt", "status": "Status",
		"member_number": "Mitgliedsnummer", "email": "E-Mail", "phone": "Telefon", "street": "Straße", "postal_code": "Postleitzahl",
		"city": "Ort", "country": "Land", "departments": "Abteilungen", "groups": "Gruppen", "id": "VereinOS-Kennung",
	},
}

// Kinds are the kinds of data in the order the UI offers them. Role
// assignments name persons, so they need both rights: core.roles.read for
// the roles and core.members.read for the names. Departments and
// memberships need core.members.read, which also reads them in the member
// list. The status filter of the memberships selects by their own status:
// active the effective ones today, left the past ones. Groups and their
// members need core.groups.read and core.members.read, like the groups
// pages; they are as of today, so they have no status filter: a member
// who has left is in no group. The column groups of members needs
// core.groups.read too, so members.read alone does not tell who is in
// which group. The club events need no right: every account sees exactly
// them in its calendar and its subscription link already.
//
// The contact data of the members (members.ImportOptional) needs no right
// of its own: core.members.read for the whole club shows it in the member
// list as well. Only fields that are turned on are offered, and none is
// preselected. The date of birth has its own right and is not exported.
var Kinds = []Kind{
	{
		Key: KindMembers, Path: "members",
		Columns:      []string{"given_name", "family_name", "joined_on", "left_on", "status", "member_number", "email", "phone", "street", "postal_code", "city", "country", "departments", "groups", "id"},
		Preselected:  []string{"given_name", "family_name", "status"},
		Formats:      []Format{FormatXLSX, FormatCSV, FormatJSON, FormatVCard},
		Rights:       []access.Right{access.MembersRead},
		ColumnRights: map[string][]access.Right{"groups": {access.GroupsRead}},
		Action:       ActionMembers, Status: true, Lang: true, Headers: memberHeaders,
		JSONFormat: "vereinos.members-export.v1", JSONKey: "members",
	},
	{
		Key: KindRoles, Path: "roles",
		Columns:     []string{"id", "name", "builtin", "rights"},
		Preselected: []string{"name", "rights"},
		Formats:     []Format{FormatXLSX, FormatCSV, FormatJSON},
		Rights:      []access.Right{access.RolesRead},
		Action:      ActionRoles,
		JSONFormat:  "vereinos.roles-export.v1", JSONKey: "roles",
	},
	{
		Key: KindRoleAssignments, Path: "role-assignments",
		Columns:     []string{"role_id", "role_name", "given_name", "family_name", "member_id", "account_id"},
		Preselected: []string{"role_name", "given_name", "family_name"},
		Formats:     []Format{FormatXLSX, FormatCSV, FormatJSON},
		Rights:      []access.Right{access.RolesRead, access.MembersRead},
		Action:      ActionRoleAssignments,
		JSONFormat:  "vereinos.role-assignments-export.v1", JSONKey: "assignments",
	},
	{
		Key: KindDepartments, Path: "departments",
		Columns:     []string{"id", "key", "name", "parent_id", "path", "fee_types"},
		Preselected: []string{"path", "fee_types"},
		Formats:     []Format{FormatXLSX, FormatCSV, FormatJSON},
		Rights:      []access.Right{access.MembersRead},
		Action:      ActionDepartments, Departments: true,
		JSONFormat: "vereinos.departments-export.v1", JSONKey: "departments",
	},
	{
		Key: KindMemberships, Path: "department-memberships",
		Columns:     []string{"member_id", "given_name", "family_name", "department", "path", "fee_type", "started_on", "ended_on", "status"},
		Preselected: []string{"given_name", "family_name", "path", "fee_type", "started_on", "ended_on"},
		Formats:     []Format{FormatXLSX, FormatCSV, FormatJSON},
		Rights:      []access.Right{access.MembersRead},
		Action:      ActionMemberships, Status: true, Departments: true,
		JSONFormat: "vereinos.department-memberships-export.v1", JSONKey: "memberships",
	},
	{
		Key: KindGroups, Path: "groups",
		Columns:     []string{"id", "key", "name", "kind", "rule", "count"},
		Preselected: []string{"name", "kind", "count"},
		Formats:     []Format{FormatXLSX, FormatCSV, FormatJSON},
		Rights:      []access.Right{access.GroupsRead, access.MembersRead},
		Action:      ActionGroups, Groups: true, Lang: true,
		JSONFormat: "vereinos.groups-export.v1", JSONKey: "groups",
	},
	{
		Key: KindGroupMembers, Path: "group-members",
		Columns:     []string{"group_id", "group_key", "group", "source", "member_id", "given_name", "family_name", "added_at"},
		Preselected: []string{"group", "given_name", "family_name", "source"},
		Formats:     []Format{FormatXLSX, FormatCSV, FormatJSON},
		Rights:      []access.Right{access.GroupsRead, access.MembersRead},
		Action:      ActionGroupMembers, Groups: true,
		JSONFormat: "vereinos.group-members-export.v1", JSONKey: "members",
	},
	{
		Key: KindCalendar, Path: "calendar",
		Columns:     []string{"start", "end", "all_day", "title", "location", "description", "url", "source"},
		Preselected: []string{"start", "end", "title", "location"},
		Formats:     []Format{FormatXLSX, FormatCSV, FormatJSON, FormatICS},
		Action:      ActionCalendar, Lang: true,
		JSONFormat: "vereinos.calendar-export.v1", JSONKey: "events",
	},
}

// offered tells whether the service has the source kind k reads.
func (s *Service) offered(k Kind) bool {
	return (!k.Departments || s.depts != nil) && (!k.Groups || s.groups != nil)
}

// KindOf returns the kind with key.
func KindOf(key string) (Kind, bool) {
	for _, k := range Kinds {
		if k.Key == key {
			return k, true
		}
	}
	return Kind{}, false
}

// Separators are the field separators of CSV; the web UI offers the first
// two, the command line all three.
var Separators = []string{",", ";", "\t"}

// Statuses are the values of the filter status.
var Statuses = []members.Status{members.StatusActive, members.StatusLeft, members.StatusAll}

// Langs are the languages of the texts of a kind with Lang; the first is
// the default, except for a kind with Headers.
var Langs = []string{"de", "en"}

// Error codes per field of a request or a wizard state.
const (
	CodeRequired  = "required"
	CodeUnknown   = "unknown"
	CodeDuplicate = "duplicate"
	CodeEmpty     = "empty"
	CodeRepeated  = "repeated"
	CodeInvalid   = "invalid"
	// CodeDisabled: a column of an optional field the club has turned off.
	CodeDisabled = "disabled"
)

// ValidationError names the invalid fields with a code each; it never
// carries the rejected values.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("clubexport: invalid input in %d field(s)", len(e.Fields))
}

// Request is a checked export request.
type Request struct {
	Kind    Kind
	Format  Format
	Columns []string
	Status  members.Status
	Sep     rune
	// Lang is "" for a kind with Headers and a request without a language.
	Lang string
	// Account is who downloads: the club events are those it may see.
	Account string
	// roles is the role list count read, so write does not read it again.
	roles []roles.Role
	// subject is the pairwise subject of Account for the module of a
	// module kind, first the first page the download fetched.
	subject string
	first   modulePage
	// onPage is called after each further page of a module kind.
	onPage func()
}

// ParseRequest checks the raw query of a download of kind: format
// (required, one of the kind), columns (required, comma separated, each a
// column of the kind and once; for iCalendar with ICSColumns), status
// (members only, default active), lang (kinds with Lang only, default de,
// for a kind with Headers none)
// and sep (default ","). Every parameter may appear once. A query that does
// not parse, such as an unencoded ";", is refused as a whole, so no
// parameter is silently dropped.
func ParseRequest(kind Kind, rawQuery string) (Request, error) {
	q, err := url.ParseQuery(rawQuery)
	if err != nil {
		return Request{}, &ValidationError{Fields: map[string]string{"query": CodeInvalid}}
	}
	fields := map[string]string{}
	one := func(name string) string {
		v := q[name]
		if len(v) > 1 {
			fields[name] = CodeRepeated
			return ""
		}
		if len(v) == 0 {
			return ""
		}
		return v[0]
	}
	req := Request{Kind: kind, Status: members.StatusActive, Sep: ',', Lang: Langs[0]}
	if kind.Headers != nil {
		req.Lang = ""
	}

	switch f := one("format"); {
	case fields["format"] != "":
	case f == "":
		fields["format"] = CodeRequired
	case !slices.Contains(kind.Formats, Format(f)):
		fields["format"] = CodeUnknown
	default:
		req.Format = Format(f)
	}

	if c := one("columns"); fields["columns"] == "" {
		cols, code := parseColumns(kind, c)
		if code == "" && req.Format == FormatICS && slices.ContainsFunc(ICSColumns, func(c string) bool { return !slices.Contains(cols, c) }) {
			code = CodeRequired
		}
		if code != "" {
			fields["columns"] = code
		}
		req.Columns = cols
	}

	if s := one("status"); fields["status"] == "" {
		switch _, given := q["status"]; {
		case given && !kind.Status:
			// Even empty: a filter the kind does not know is a mistake.
			fields["status"] = CodeUnknown
		case s == "":
		case !slices.Contains(Statuses, members.Status(s)):
			fields["status"] = CodeUnknown
		default:
			req.Status = members.Status(s)
		}
	}

	if l := one("lang"); fields["lang"] == "" {
		switch _, given := q["lang"]; {
		case given && !kind.Lang:
			fields["lang"] = CodeUnknown
		case l == "":
		case !slices.Contains(Langs, l):
			fields["lang"] = CodeUnknown
		default:
			req.Lang = l
		}
	}

	if s := one("sep"); fields["sep"] == "" && s != "" {
		if !slices.Contains(Separators, s) {
			fields["sep"] = CodeUnknown
		}
		req.Sep = rune(s[0])
	}

	if len(fields) > 0 {
		return Request{}, &ValidationError{Fields: fields}
	}
	return req, nil
}

// header is the first row of CSV and XLSX.
func (r Request) header() []string {
	out := slices.Clone(r.Columns)
	for i, c := range out {
		if h := r.Kind.Headers[r.Lang][c]; h != "" {
			out[i] = h
		}
	}
	return out
}

// parseColumns splits a comma separated list of columns and returns a
// code if it is empty, holds an empty or unknown entry or one twice.
func parseColumns(kind Kind, v string) ([]string, string) {
	if v == "" {
		return nil, CodeRequired
	}
	cols := strings.Split(v, ",")
	if code := checkColumns(kind, cols); code != "" {
		return nil, code
	}
	return cols, ""
}

// checkColumns returns a code for an empty, unknown or repeated column of
// kind. An empty list is fine here; the caller decides.
func checkColumns(kind Kind, cols []string) string {
	// More columns than the kind has means one twice: every column must be
	// a column of the kind, so by pigeonhole one repeats. Checked first, so
	// a huge list costs no quadratic search.
	if len(cols) > len(kind.Columns) {
		return CodeDuplicate
	}
	for i, c := range cols {
		switch {
		case c == "":
			return CodeEmpty
		case !slices.Contains(kind.Columns, c):
			return CodeUnknown
		case slices.Contains(cols[:i], c):
			return CodeDuplicate
		}
	}
	return ""
}

// MemberSource reads the member register (members.Service).
type MemberSource interface {
	List(ctx context.Context, opt members.ListOptions) ([]members.Member, error)
	Fields(ctx context.Context) (members.FieldConfig, error)
	Count(ctx context.Context, status members.Status) (int, error)
	Status(m members.Member) members.Status
}

// RoleSource reads roles and their assignments (roles.Service).
type RoleSource interface {
	ListRoles(ctx context.Context) ([]roles.Role, error)
	ListAssignments(ctx context.Context, limit, offset int) ([]roles.Assignment, error)
	CountAssignments(ctx context.Context) (int, error)
}

// CalendarSource reads the club events (calendar.Service).
type CalendarSource interface {
	ClubEvents(ctx context.Context, accountID string, pageSize int, fn func(calendar.Event) error) error
	CountClubEvents(ctx context.Context, accountID string) (int, error)
	// NewICS writes iCalendar like the subscription link.
	NewICS(w io.Writer) *calendar.ICS
	// Location("") is the club's time zone.
	Location(tz string) *time.Location
}

// DepartmentSource reads the club structure (departments.Service).
type DepartmentSource interface {
	Structure(ctx context.Context) ([]departments.Node, error)
	MembershipRows(ctx context.Context, scope departments.Scope, limit, offset int) ([]departments.MembershipRow, error)
	CountMemberships(ctx context.Context, scope departments.Scope) (int, error)
	CurrentPaths(ctx context.Context, memberIDs []string) (map[string][]string, error)
}

// scopeOf is the scope of memberships the status filter selects.
func scopeOf(st members.Status) departments.Scope {
	switch st {
	case members.StatusActive:
		return departments.ScopeCurrent
	case members.StatusLeft:
		return departments.ScopePast
	}
	return departments.ScopeAll
}

// AuditLog records the downloads (audit.Log).
type AuditLog interface {
	Append(ctx context.Context, e audit.Entry) (int64, error)
}

// Rights tells whether an account holds a right (roles.Service); the desk
// source asks it.
type Rights interface {
	HasRight(ctx context.Context, principalID string, right access.Right) (bool, error)
}

// Options configures New.
type Options struct {
	Store   *store.Store
	Members MemberSource
	Roles   RoleSource
	// Calendar may be nil where no download is served (desk, purge);
	// NewHandler needs it.
	Calendar CalendarSource
	// Departments may be nil: then the kinds of the structure are not
	// offered and the column departments of members stays empty.
	Departments DepartmentSource
	// Groups may be nil: then the kinds of groups are not offered and the
	// column groups of members stays empty.
	Groups GroupSource
	Audit  AuditLog
	// Logger defaults to slog.Default().
	Logger *slog.Logger
	// Now replaces time.Now; tests fix it.
	Now func() time.Time
	// PageSize is how many members, assignments or events one read takes; zero
	// means members.MaxLimit. Tests make it small.
	PageSize int
	// Modules lists the registered modules, also inactive ones, for the
	// kinds of their provides.exports; nil offers the kinds of the core
	// only. A download of a module kind also needs Caller and Subjects.
	Modules  func(ctx context.Context) ([]Module, error)
	Caller   Caller
	Subjects Subjects
}

// Service exports the member list and keeps the wizard states.
type Service struct {
	st       *store.Store
	members  MemberSource
	roles    RoleSource
	calendar CalendarSource
	depts    DepartmentSource
	groups   GroupSource
	audit    AuditLog
	log      *slog.Logger
	now      func() time.Time
	pageSize int
	modules  func(ctx context.Context) ([]Module, error)
	caller   Caller
	subjects Subjects
}

// New returns a service on the options.
func New(opts Options) (*Service, error) {
	if opts.Store == nil || opts.Members == nil || opts.Roles == nil || opts.Audit == nil {
		return nil, errors.New("clubexport: store, members, roles and audit log are required")
	}
	if opts.Modules != nil && (opts.Caller == nil || opts.Subjects == nil) {
		return nil, errors.New("clubexport: modules need a caller and subjects")
	}
	s := &Service{st: opts.Store, members: opts.Members, roles: opts.Roles, calendar: opts.Calendar, depts: opts.Departments, groups: opts.Groups, audit: opts.Audit, log: opts.Logger, now: opts.Now, pageSize: opts.PageSize,
		modules: opts.Modules, caller: opts.Caller, subjects: opts.Subjects}
	if s.log == nil {
		s.log = slog.Default()
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.pageSize <= 0 || s.pageSize > min(members.MaxLimit, roles.MaxAssignments) {
		s.pageSize = min(members.MaxLimit, roles.MaxAssignments)
	}
	return s, nil
}
