// Package clubexport exports the member list of the club as CSV, JSON or
// vCard (docs/export.md) and keeps the state of the export wizard per
// account, so "Later" can offer to continue on the desk.
//
// It is apart from package dataexport, which builds the access report of
// one person (Art. 15 GDPR). A download needs core.members.read and a
// freshly confirmed session, is written to the answer page by page while
// the members are read, and is recorded in the audit log with field names
// and a count only. Nothing is stored on the server; logs never carry
// names, member IDs or file content.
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
	"codeberg.org/oerm/vereinos/core/internal/store"
)

// Paths of the API and of the page in the web UI.
const (
	Prefix   = "/api/v1/club-export"
	PagePath = "/verwaltung/export"
)

// Right is what every endpoint needs; a download also needs a fresh session.
const Right = access.MembersRead

// ActionMembers is the audit action of a download of the member list.
const ActionMembers = "export.members"

// KindMembers is the only kind of data the export offers so far.
const KindMembers = "members"

// Format is a file format of the export.
type Format string

const (
	FormatCSV   Format = "csv"
	FormatJSON  Format = "json"
	FormatVCard Format = "vcard"
)

// Formats are the formats in the order the UI offers them.
var Formats = []Format{FormatCSV, FormatJSON, FormatVCard}

// Columns are the columns of the member list, in their usual order. The
// preselection of the UI is as small as makes sense: names and status.
var Columns = []string{"given_name", "family_name", "joined_on", "left_on", "status", "id"}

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
	Format  Format
	Columns []string
	Status  members.Status
	Sep     rune
}

// ParseRequest checks the raw query of a download: format (required),
// columns (required, comma separated, each known and once), status
// (default active) and sep (default ","). Every parameter may appear once.
// A query that does not parse, such as an unencoded ";", is refused as a
// whole, so no parameter is silently dropped.
func ParseRequest(rawQuery string) (Request, error) {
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
	req := Request{Status: members.StatusActive, Sep: ','}

	switch f := one("format"); {
	case fields["format"] != "":
	case f == "":
		fields["format"] = CodeRequired
	case !slices.Contains(Formats, Format(f)):
		fields["format"] = CodeUnknown
	default:
		req.Format = Format(f)
	}

	if c := one("columns"); fields["columns"] == "" {
		cols, code := parseColumns(c)
		if code != "" {
			fields["columns"] = code
		}
		req.Columns = cols
	}

	if s := one("status"); fields["status"] == "" && s != "" {
		if !slices.Contains(Statuses, members.Status(s)) {
			fields["status"] = CodeUnknown
		}
		req.Status = members.Status(s)
	}

	if s := one("sep"); fields["sep"] == "" && s != "" {
		if !slices.Contains(Separators, s) {
			fields["sep"] = CodeUnknown
		} else {
			req.Sep = rune(s[0])
		}
	}

	if len(fields) > 0 {
		return Request{}, &ValidationError{Fields: fields}
	}
	return req, nil
}

// parseColumns splits a comma separated list of columns and returns a
// code if it is empty, holds an empty or unknown entry or one twice.
func parseColumns(v string) ([]string, string) {
	if v == "" {
		return nil, CodeRequired
	}
	cols := strings.Split(v, ",")
	if code := checkColumns(cols); code != "" {
		return nil, code
	}
	return cols, ""
}

// checkColumns returns a code for an empty, unknown or repeated column.
// An empty list is fine here; the caller decides.
func checkColumns(cols []string) string {
	if len(cols) > len(Columns) {
		return CodeDuplicate
	}
	for i, c := range cols {
		switch {
		case c == "":
			return CodeEmpty
		case !slices.Contains(Columns, c):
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
	Audit   AuditLog
	// Logger defaults to slog.Default().
	Logger *slog.Logger
	// Now replaces time.Now; tests fix it.
	Now func() time.Time
	// PageSize is how many members one read takes; zero means
	// members.MaxLimit. Tests make it small.
	PageSize int
}

// Service exports the member list and keeps the wizard states.
type Service struct {
	st       *store.Store
	members  MemberSource
	audit    AuditLog
	log      *slog.Logger
	now      func() time.Time
	pageSize int
}

// New returns a service on the options.
func New(opts Options) (*Service, error) {
	if opts.Store == nil || opts.Members == nil || opts.Audit == nil {
		return nil, errors.New("clubexport: store, members and audit log are required")
	}
	s := &Service{st: opts.Store, members: opts.Members, audit: opts.Audit, log: opts.Logger, now: opts.Now, pageSize: opts.PageSize}
	if s.log == nil {
		s.log = slog.Default()
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.pageSize <= 0 || s.pageSize > members.MaxLimit {
		s.pageSize = members.MaxLimit
	}
	return s, nil
}
