// Package structdir serves the club structure for modules
// (sdk/kern-erreichen.md, contracts vos-departments.v1, vos-memberships.v1
// and vos-register.v1):
//
//   - GET /api/v1/module/departments: departments and fee types, no
//     personal data (core.departments.read);
//   - GET /api/v1/module/memberships: who belongs to which department
//     when, by member pseudonym (core.memberships.read);
//   - GET /api/v1/module/register: every row of the member register with
//     names, dates and member number (core.register.read).
//
// Members appear only under their pseudonym (oidc.Provider.MemberPseudonym),
// different per module; a module never sees a member or account ID, and
// contact details are not in it. A module with one of the two personal
// permissions gets the erasure and the access report of members under the
// same pseudonym (package erasure, erasure_member_modules).
//
// Like package memberdir the handler belongs on the back channel only and
// answers 404 to a request that did not come in over a module's socket.
// It stores nothing and writes no audit entry; the grant is the stored
// manifest of the OIDC client. Logs name the module, a reason, the count
// and the status, never a pseudonym, a name, a subject, an ID or a cursor.
package structdir

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/moduledir"
	"github.com/vereinos/vereinos/core/internal/store"
)

// The paths modules read.
const (
	DepartmentsPath = "/api/v1/module/departments"
	MembershipsPath = "/api/v1/module/memberships"
	RegisterPath    = "/api/v1/module/register"
)

// pageSize is the most entries of memberships and register per answer.
const pageSize = 1000

// Clients authenticates modules with the secret of their OIDC client and
// computes their pairwise subjects and member pseudonyms (oidc.Provider).
type Clients interface {
	moduledir.Clients
	MemberPseudonym(moduleID, memberID string) string
}

// Options configures New.
type Options struct {
	Store   *store.Store
	Clients Clients
	Logger  *slog.Logger
}

type handler struct {
	db      *sql.DB
	clients Clients
	log     *slog.Logger
}

// New returns the handler of the three paths; any other path is 404.
func New(opts Options) (http.Handler, error) {
	if opts.Store == nil || opts.Clients == nil {
		return nil, errors.New("structdir: store and clients are required")
	}
	h := &handler{db: opts.Store.DB(), clients: opts.Clients, log: opts.Logger}
	if h.log == nil {
		h.log = slog.Default()
	}
	return h, nil
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	switch r.URL.Path {
	case DepartmentsPath:
		h.departments(w, r)
	case MembershipsPath:
		h.memberships(w, r)
	case RegisterPath:
		h.register(w, r)
	default:
		moduledir.WriteError(w, http.StatusNotFound, "not_found")
	}
}

// department and feeType are organisation data without personal reference.
type department struct {
	ID       string  `json:"id"`
	ParentID *string `json:"parent_id"`
	Key      string  `json:"key"`
	Name     string  `json:"name"`
}

type feeType struct {
	ID           string `json:"id"`
	DepartmentID string `json:"department_id"`
	Key          string `json:"key"`
	Name         string `json:"name"`
}

type structure struct {
	Departments []department `json:"departments"`
	FeeTypes    []feeType    `json:"fee_types"`
}

func (h *handler) departments(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, ok := moduledir.Authorize(w, r, h.clients, h.log, "structdir", manifest.DepartmentsRead)
	if !ok {
		return
	}
	s, err := h.structure(ctx)
	var body []byte
	if err == nil {
		body, err = encode(s)
	}
	if err != nil {
		h.log.ErrorContext(ctx, "structdir: departments failed", "module", c.ID, "err", err)
		moduledir.WriteError(w, http.StatusInternalServerError, "internal")
		return
	}
	status := moduledir.WriteJSON(w, r, body)
	h.log.DebugContext(ctx, "structdir: departments served", "module", c.ID, "departments", len(s.Departments), "fee_types", len(s.FeeTypes), "status", status)
}

// structure reads departments and fee types, each sorted by ID.
func (h *handler) structure(ctx context.Context) (structure, error) {
	s := structure{Departments: []department{}, FeeTypes: []feeType{}}
	rows, err := h.db.QueryContext(ctx, `SELECT id, parent_id, key, name FROM departments ORDER BY id`)
	if err != nil {
		return s, fmt.Errorf("structdir: departments: %w", err)
	}
	for rows.Next() {
		var d department
		var parent sql.NullString
		if err := rows.Scan(&d.ID, &parent, &d.Key, &d.Name); err != nil {
			rows.Close()
			return s, fmt.Errorf("structdir: departments: %w", err)
		}
		d.ParentID = nullable(parent)
		s.Departments = append(s.Departments, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return s, fmt.Errorf("structdir: departments: %w", err)
	}
	rows, err = h.db.QueryContext(ctx, `SELECT id, department_id, key, name FROM fee_types ORDER BY id`)
	if err != nil {
		return s, fmt.Errorf("structdir: fee types: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var f feeType
		if err := rows.Scan(&f.ID, &f.DepartmentID, &f.Key, &f.Name); err != nil {
			return s, fmt.Errorf("structdir: fee types: %w", err)
		}
		s.FeeTypes = append(s.FeeTypes, f)
	}
	if err := rows.Err(); err != nil {
		return s, fmt.Errorf("structdir: fee types: %w", err)
	}
	return s, nil
}

// membership is one department membership; adding a field is a decision
// about personal data (vos-memberships.v1).
type membership struct {
	Member       string  `json:"member"`
	DepartmentID string  `json:"department_id"`
	FeeTypeID    *string `json:"fee_type_id"`
	StartedOn    string  `json:"started_on"`
	EndedOn      *string `json:"ended_on"`
}

func (m membership) key() []string { return []string{m.Member, m.DepartmentID, m.StartedOn} }

type membershipPage struct {
	Memberships []membership `json:"memberships"`
	Next        *string      `json:"next"`
}

func (h *handler) memberships(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, ok := moduledir.Authorize(w, r, h.clients, h.log, "structdir", manifest.MembershipsRead, "department", "cursor")
	if !ok {
		return
	}
	q := r.URL.Query()
	after, ok := decodeCursor(q.Get("cursor"), 3)
	if !ok {
		h.log.WarnContext(ctx, "structdir: refused", "module", c.ID, "reason", "cursor")
		moduledir.WriteError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	dept := q.Get("department")
	if dept != "" {
		var one int
		err := h.db.QueryRowContext(ctx, `SELECT 1 FROM departments WHERE id = ?`, dept).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			h.log.WarnContext(ctx, "structdir: refused", "module", c.ID, "reason", "department")
			moduledir.WriteError(w, http.StatusNotFound, "not_found")
			return
		}
		if err != nil {
			h.log.ErrorContext(ctx, "structdir: memberships failed", "module", c.ID, "err", err)
			moduledir.WriteError(w, http.StatusInternalServerError, "internal")
			return
		}
	}
	all, err := h.allMemberships(ctx, c.ID, dept)
	var body []byte
	var n int
	if err == nil {
		page, next := pageOf(all, after, membership.key)
		n = len(page)
		body, err = encode(membershipPage{Memberships: page, Next: next})
	}
	if err != nil {
		h.log.ErrorContext(ctx, "structdir: memberships failed", "module", c.ID, "err", err)
		moduledir.WriteError(w, http.StatusInternalServerError, "internal")
		return
	}
	status := moduledir.WriteJSON(w, r, body)
	h.log.DebugContext(ctx, "structdir: memberships served", "module", c.ID, "count", n, "status", status)
}

// allMemberships returns every membership, of department dept unless it
// is "", sorted by member pseudonym, department and start. The end is the
// effective one: the earlier of its end and the member's leaving.
func (h *handler) allMemberships(ctx context.Context, module, dept string) ([]membership, error) {
	rows, err := h.db.QueryContext(ctx, `SELECT dm.member_id, dm.department_id, dm.fee_type_id, dm.started_on,
			coalesce(min(dm.ended_on, m.left_on), dm.ended_on, m.left_on)
		FROM department_memberships dm JOIN members m ON m.id = dm.member_id
		WHERE ? = '' OR dm.department_id = ?`, dept, dept)
	if err != nil {
		return nil, fmt.Errorf("structdir: memberships: %w", err)
	}
	defer rows.Close()
	out := []membership{}
	pseudonyms := map[string]string{}
	for rows.Next() {
		var member string
		var m membership
		var fee, ended sql.NullString
		if err := rows.Scan(&member, &m.DepartmentID, &fee, &m.StartedOn, &ended); err != nil {
			return nil, fmt.Errorf("structdir: memberships: %w", err)
		}
		p, ok := pseudonyms[member]
		if !ok {
			p = h.clients.MemberPseudonym(module, member)
			pseudonyms[member] = p
		}
		m.Member, m.FeeTypeID, m.EndedOn = p, nullable(fee), nullable(ended)
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("structdir: memberships: %w", err)
	}
	slices.SortFunc(out, func(a, b membership) int { return slices.Compare(a.key(), b.key()) })
	return out, nil
}

// registered is one member of the register; adding a field is a decision
// about personal data (vos-register.v1).
type registered struct {
	Member       string  `json:"member"`
	GivenName    string  `json:"given_name"`
	FamilyName   string  `json:"family_name"`
	JoinedOn     string  `json:"joined_on"`
	LeftOn       *string `json:"left_on"`
	MemberNumber *string `json:"member_number"`
	Sub          *string `json:"sub"`
}

func (m registered) key() []string { return []string{m.Member} }

type registerPage struct {
	Members []registered `json:"members"`
	Next    *string      `json:"next"`
}

func (h *handler) register(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, ok := moduledir.Authorize(w, r, h.clients, h.log, "structdir", manifest.RegisterRead, "cursor")
	if !ok {
		return
	}
	after, ok := decodeCursor(r.URL.Query().Get("cursor"), 1)
	if !ok {
		h.log.WarnContext(ctx, "structdir: refused", "module", c.ID, "reason", "cursor")
		moduledir.WriteError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	all, err := h.allMembers(ctx, c.ID)
	var body []byte
	var n int
	if err == nil {
		page, next := pageOf(all, after, registered.key)
		n = len(page)
		body, err = encode(registerPage{Members: page, Next: next})
	}
	if err != nil {
		h.log.ErrorContext(ctx, "structdir: register failed", "module", c.ID, "err", err)
		moduledir.WriteError(w, http.StatusInternalServerError, "internal")
		return
	}
	status := moduledir.WriteJSON(w, r, body)
	h.log.DebugContext(ctx, "structdir: register served", "module", c.ID, "count", n, "status", status)
}

// allMembers returns every row of members, sorted by pseudonym, with the
// subject of the linked account. Contact details and the date of birth
// are never read.
func (h *handler) allMembers(ctx context.Context, module string) ([]registered, error) {
	rows, err := h.db.QueryContext(ctx, `SELECT m.id, m.given_name, m.family_name, m.joined_on, m.left_on, m.member_number, a.id
		FROM members m LEFT JOIN accounts a ON a.member_id = m.id`)
	if err != nil {
		return nil, fmt.Errorf("structdir: register: %w", err)
	}
	defer rows.Close()
	out := []registered{}
	for rows.Next() {
		var id string
		var m registered
		var left, number, account sql.NullString
		if err := rows.Scan(&id, &m.GivenName, &m.FamilyName, &m.JoinedOn, &left, &number, &account); err != nil {
			return nil, fmt.Errorf("structdir: register: %w", err)
		}
		m.Member, m.LeftOn, m.MemberNumber = h.clients.MemberPseudonym(module, id), nullable(left), nullable(number)
		if account.Valid {
			sub := h.clients.Subject(module, account.String)
			m.Sub = &sub
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("structdir: register: %w", err)
	}
	slices.SortFunc(out, func(a, b registered) int { return cmp.Compare(a.Member, b.Member) })
	return out, nil
}

// pageOf returns the entries of all, sorted by key, after the key after
// (from the start for nil), at most pageSize, and the cursor of the next
// page or nil when this one is the last.
func pageOf[T any](all []T, after []string, key func(T) []string) ([]T, *string) {
	start := 0
	if after != nil {
		start, _ = slices.BinarySearchFunc(all, after, func(e T, k []string) int {
			if slices.Compare(key(e), k) <= 0 {
				return -1
			}
			return 1
		})
	}
	end := min(start+pageSize, len(all))
	page := all[start:end]
	if end == len(all) {
		return page, nil
	}
	next := encodeCursor(key(page[len(page)-1]))
	return page, &next
}

// The parts of a cursor: the pseudonym, then for memberships a department
// ID and a date. None of them is a member or account ID.
var (
	pseudonymRe    = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	departmentIDRe = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)
)

// cursorSep separates the parts of a cursor; no part can hold it.
const cursorSep = "~"

func encodeCursor(key []string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strings.Join(key, cursorSep)))
}

// decodeCursor returns the key in s, which has parts parts, nil for "",
// or false when s is no cursor of this list.
func decodeCursor(s string, parts int) ([]string, bool) {
	if s == "" {
		return nil, true
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(s)
	if err != nil {
		return nil, false
	}
	key := strings.Split(string(raw), cursorSep)
	if len(key) != parts || !pseudonymRe.MatchString(key[0]) {
		return nil, false
	}
	if parts == 3 {
		if !departmentIDRe.MatchString(key[1]) {
			return nil, false
		}
		if d, err := time.Parse(time.DateOnly, key[2]); err != nil || d.Format(time.DateOnly) != key[2] {
			return nil, false
		}
	}
	return key, true
}

func nullable(s sql.NullString) *string {
	if !s.Valid {
		return nil
	}
	return &s.String
}

func encode(v any) ([]byte, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("structdir: encode: %w", err)
	}
	return append(data, '\n'), nil
}
