// Package clubexport exports the member list, the roles and the role
// assignments of the club as XLSX, CSV, JSON or (members only) vCard
// (docs/export.md) and keeps the state of the export wizard per account,
// so "Later" can offer to continue on the desk.
//
// It is apart from package dataexport, which builds the access report of
// one person (Art. 15 GDPR). A download needs the rights of its kind and a
// freshly confirmed session, is written to the answer page by page while
// the data is read, and is recorded in the audit log with field names and
// a count only. Nothing is stored on the server; logs never carry names,
// member or account IDs or file content.
package clubexport

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/members"
	"codeberg.org/oerm/vereinos/core/internal/roles"
	"codeberg.org/oerm/vereinos/core/internal/store"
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
)

// Kinds of data the export offers.
const (
	KindMembers         = "members"
	KindRoles           = "roles"
	KindRoleAssignments = "role_assignments"
)

// Format is a file format of the export.
type Format string

const (
	FormatXLSX  Format = "xlsx"
	FormatCSV   Format = "csv"
	FormatJSON  Format = "json"
	FormatVCard Format = "vcard"
)

// Formats are all formats in the order the UI offers them; a kind offers
// a part of them (Kind.Formats).
var Formats = []Format{FormatXLSX, FormatCSV, FormatJSON, FormatVCard}

// Kind describes a kind of data: its columns in their usual order, the
// formats it offers, the rights a download needs and its audit action.
type Kind struct {
	Key     string
	Path    string // path segment of the API and start of the file name
	Columns []string
	// Preselected is as small as makes sense, without IDs.
	Preselected []string
	Formats     []Format
	Rights      []access.Right
	Action      string
	// Status tells whether the filter status applies.
	Status bool
	// JSONFormat and JSONKey name the JSON document and its list.
	JSONFormat string
	JSONKey    string
}

// Kinds are the kinds of data in the order the UI offers them. Role
// assignments name persons, so they need both rights: core.roles.read for
// the roles and core.members.read for the names.
var Kinds = []Kind{
	{
		Key: KindMembers, Path: "members",
		Columns:     []string{"given_name", "family_name", "joined_on", "left_on", "status", "id"},
		Preselected: []string{"given_name", "family_name", "status"},
		Formats:     []Format{FormatXLSX, FormatCSV, FormatJSON, FormatVCard},
		Rights:      []access.Right{access.MembersRead},
		Action:      ActionMembers, Status: true,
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

// WizardRights are the rights of which one opens the wizard: the rights
// of the kinds.
var WizardRights = []access.Right{access.MembersRead, access.RolesRead}

// Separators are the field separators of CSV.
var Separators = []string{",", ";"}

// Statuses are the values of the filter status.
var Statuses = []members.Status{members.StatusActive, members.StatusLeft, members.StatusAll}

// Error codes per field of a request or a wizard state.
const (
	CodeRequired  = "required"
	CodeUnknown   = "unknown"
	CodeDuplicate = "duplicate"
	CodeEmpty     = "empty"
	CodeRepeated  = "repeated"
	CodeInvalid   = "invalid"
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
}

// ParseRequest checks the raw query of a download of kind: format
// (required, one of the kind), columns (required, comma separated, each a
// column of the kind and once), status (members only, default active) and
// sep (default ","). Every parameter may appear once. A query that does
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
	req := Request{Kind: kind, Status: members.StatusActive, Sep: ','}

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
	Count(ctx context.Context, status members.Status) (int, error)
	Status(m members.Member) members.Status
}

// RoleSource reads roles and their assignments (roles.Service).
type RoleSource interface {
	ListRoles(ctx context.Context) ([]roles.Role, error)
	ListAssignments(ctx context.Context, limit, offset int) ([]roles.Assignment, error)
	CountAssignments(ctx context.Context) (int, error)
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
	Audit   AuditLog
	// Logger defaults to slog.Default().
	Logger *slog.Logger
	// Now replaces time.Now; tests fix it.
	Now func() time.Time
	// PageSize is how many members or assignments one read takes; zero
	// means members.MaxLimit. Tests make it small.
	PageSize int
}

// Service exports the member list and keeps the wizard states.
type Service struct {
	st       *store.Store
	members  MemberSource
	roles    RoleSource
	audit    AuditLog
	log      *slog.Logger
	now      func() time.Time
	pageSize int
}

// New returns a service on the options.
func New(opts Options) (*Service, error) {
	if opts.Store == nil || opts.Members == nil || opts.Roles == nil || opts.Audit == nil {
		return nil, errors.New("clubexport: store, members, roles and audit log are required")
	}
	s := &Service{st: opts.Store, members: opts.Members, roles: opts.Roles, audit: opts.Audit, log: opts.Logger, now: opts.Now, pageSize: opts.PageSize}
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
