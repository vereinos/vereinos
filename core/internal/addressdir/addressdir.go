// Package addressdir gives modules the postal address of single members
// (sdk/kern-erreichen.md "Anschrift", contract vos-address.v1):
//
//	POST /api/v1/module/addresses {"members": ["<pseudonym>", …]}
//
// A module needs core.register.address in its stored manifest and a row
// in module_address_consents, which only a person ticking the box in the
// install or update dialog creates (package modules). It asks for at
// most MaxMembers pseudonyms it knows from the register; there is no
// list of all addresses. The answer has one entry per pseudonym in the
// order of the request, "unavailable" without a reason for a field that
// is off or empty, an erased member and a pseudonym of no member or of
// another module.
//
// Like structdir the handler belongs on the back channel only and
// answers 404 to a request that did not come in over a module's socket.
// It stores nothing. Every answer 200 writes module.addresses_read to the
// audit log with the counts only; logs and audit log never name a
// pseudonym, a name, an address or a member ID.
package addressdir

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/moduledir"
	"github.com/vereinos/vereinos/core/internal/pace"
	"github.com/vereinos/vereinos/core/internal/store"
)

// Path is where modules ask for addresses.
const Path = "/api/v1/module/addresses"

// ActionRead is the audit action of an answered request: actor and target
// the module, details "requested" and "delivered" (counts).
const ActionRead = "module.addresses_read"

// Limits of a request.
const (
	MaxMembers = 100
	maxBody    = 8 << 10
)

// Statuses of an entry.
const (
	StatusOK          = "ok"
	StatusUnavailable = "unavailable"
)

// The member fields of the address (members.Field*); without street,
// postal code and city switched on no address goes out.
const (
	fieldStreet     = "street"
	fieldPostalCode = "postal_code"
	fieldCity       = "city"
	fieldCountry    = "country"
)

var pseudonymRe = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// Clients authenticates modules with the secret of their OIDC client and
// computes their member pseudonyms (oidc.Provider).
type Clients interface {
	moduledir.Clients
	MemberPseudonym(moduleID, memberID string) string
}

// Auditor records the answered requests (audit.Log).
type Auditor interface {
	Append(ctx context.Context, e audit.Entry) (int64, error)
}

// Options configures New.
type Options struct {
	Store   *store.Store
	Clients Clients
	Audit   Auditor
	Logger  *slog.Logger
	// Floor gives every authenticated answer the same minimum duration;
	// nil means pace.Module.
	Floor *pace.Floor
}

type handler struct {
	db      *sql.DB
	clients Clients
	audit   Auditor
	log     *slog.Logger
	floor   *pace.Floor
}

// New returns the handler of Path; any other path is 404.
func New(opts Options) (http.Handler, error) {
	if opts.Store == nil || opts.Clients == nil || opts.Audit == nil {
		return nil, errors.New("addressdir: store, clients and audit are required")
	}
	h := &handler{db: opts.Store.DB(), clients: opts.Clients, audit: opts.Audit, log: opts.Logger, floor: opts.Floor}
	if h.log == nil {
		h.log = slog.Default()
	}
	if h.floor == nil {
		h.floor = pace.New(pace.Module, pace.WithLogger(h.log))
	}
	return h, nil
}

// request is the body of POST Path (vos-address.v1).
type request struct {
	Members []string `json:"members"`
}

// address and entry are the answer; adding a field is a decision about
// personal data and gets vos-address.v2.
type address struct {
	Street     string  `json:"street"`
	PostalCode string  `json:"postal_code"`
	City       string  `json:"city"`
	Country    *string `json:"country"`
}

type entry struct {
	Member  string   `json:"member"`
	Status  string   `json:"status"`
	Address *address `json:"address"`
}

type answer struct {
	AddressEnabled bool    `json:"address_enabled"`
	Addresses      []entry `json:"addresses"`
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ctx := r.Context()
	if r.URL.Path != Path {
		moduledir.WriteError(w, http.StatusNotFound, "not_found")
		return
	}
	c, ok := moduledir.Authenticate(w, r, h.clients, h.log, "addressdir", http.MethodPost)
	if !ok {
		return
	}
	// raw only limits the body: http.MaxBytesReader marks the connection
	// for closing on 413 only through the server's own writer.
	raw := w
	w = h.floor.Writer(ctx, w, c.ID)
	allowed := c.Manifest != nil && slices.Contains(c.Manifest.Permissions, manifest.RegisterAddress)
	if allowed {
		var err error
		if allowed, err = h.consented(ctx, c.ID); err != nil {
			h.log.ErrorContext(ctx, "addressdir: reading the consent failed", "module", c.ID, "err", err)
			moduledir.WriteError(w, http.StatusInternalServerError, "internal")
			return
		}
	}
	if !allowed {
		h.log.WarnContext(ctx, "addressdir: refused", "module", c.ID, "reason", "no_permission")
		access.WriteForbidden(w, access.Forbidden(access.Right(manifest.RegisterAddress)))
		return
	}
	var body request
	if status, code := decodeJSON(raw, r, &body); status != 0 {
		h.log.WarnContext(ctx, "addressdir: refused", "module", c.ID, "reason", code)
		moduledir.WriteError(w, status, code)
		return
	}
	if problem := check(body.Members); problem != "" {
		h.log.WarnContext(ctx, "addressdir: refused", "module", c.ID, "reason", "invalid", "members", problem)
		writeJSON(w, http.StatusBadRequest, struct {
			Error  string            `json:"error"`
			Fields map[string]string `json:"fields"`
		}{"invalid", map[string]string{"members": problem}})
		return
	}
	a, err := h.lookup(ctx, c.ID, body.Members)
	if err != nil {
		h.log.ErrorContext(ctx, "addressdir: reading addresses failed", "module", c.ID, "err", err)
		moduledir.WriteError(w, http.StatusInternalServerError, "internal")
		return
	}
	delivered := 0
	for _, e := range a.Addresses {
		if e.Status == StatusOK {
			delivered++
		}
	}
	// Without the entry no address leaves the core.
	if _, err := h.audit.Append(ctx, audit.Entry{
		Actor: audit.Actor{Type: audit.ActorModule, ID: c.ID}, Action: ActionRead, Target: audit.Target{Type: "module", ID: c.ID},
		Details: map[string]string{"requested": strconv.Itoa(len(body.Members)), "delivered": strconv.Itoa(delivered)},
	}); err != nil {
		h.log.ErrorContext(ctx, "addressdir: recording the request failed; no address was sent", "module", c.ID, "err", err)
		moduledir.WriteError(w, http.StatusInternalServerError, "internal")
		return
	}
	writeJSON(w, http.StatusOK, a)
	h.log.InfoContext(ctx, "addressdir: addresses served", "module", c.ID, "requested", len(body.Members), "delivered", delivered)
}

// consented reports whether module has a row in module_address_consents.
func (h *handler) consented(ctx context.Context, module string) (bool, error) {
	var one int
	err := h.db.QueryRowContext(ctx, `SELECT 1 FROM module_address_consents WHERE module_id = ?`, module).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("addressdir: consent: %w", err)
	}
	return true, nil
}

// check returns the field code of members, "" when they are fine:
// required, too_many, invalid or duplicate.
func check(members []string) string {
	switch {
	case len(members) == 0:
		return "required"
	case len(members) > MaxMembers:
		return "too_many"
	}
	for _, m := range members {
		if !pseudonymRe.MatchString(m) {
			return "invalid"
		}
	}
	seen := make(map[string]bool, len(members))
	for _, m := range members {
		if seen[m] {
			return "duplicate"
		}
		seen[m] = true
	}
	return ""
}

// lookup answers the pseudonyms of module in want. It computes the
// pseudonym of every member once and compares in a map, so the time does
// not depend on whether or where a pseudonym is found.
func (h *handler) lookup(ctx context.Context, module string, want []string) (answer, error) {
	var list string
	if err := h.db.QueryRowContext(ctx, `SELECT fields FROM member_field_config WHERE id = 1`).Scan(&list); err != nil {
		return answer{}, fmt.Errorf("addressdir: fields: %w", err)
	}
	fields := strings.Split(list, ",")
	enabled := slices.Contains(fields, fieldStreet) && slices.Contains(fields, fieldPostalCode) && slices.Contains(fields, fieldCity)
	withCountry := slices.Contains(fields, fieldCountry)
	wanted := make(map[string]*address, len(want))
	for _, p := range want {
		wanted[p] = nil
	}
	rows, err := h.db.QueryContext(ctx, `SELECT id, street, postal_code, city, country FROM members`)
	if err != nil {
		return answer{}, fmt.Errorf("addressdir: members: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var street, postal, city, country sql.NullString
		if err := rows.Scan(&id, &street, &postal, &city, &country); err != nil {
			return answer{}, fmt.Errorf("addressdir: members: %w", err)
		}
		p := h.clients.MemberPseudonym(module, id)
		if _, ok := wanted[p]; !ok || !enabled || street.String == "" || postal.String == "" || city.String == "" {
			continue
		}
		a := &address{Street: street.String, PostalCode: postal.String, City: city.String}
		if withCountry && country.String != "" {
			a.Country = &country.String
		}
		wanted[p] = a
	}
	if err := rows.Err(); err != nil {
		return answer{}, fmt.Errorf("addressdir: members: %w", err)
	}
	out := answer{AddressEnabled: enabled, Addresses: make([]entry, len(want))}
	for i, p := range want {
		out.Addresses[i] = entry{Member: p, Status: StatusUnavailable}
		if a := wanted[p]; a != nil {
			out.Addresses[i].Status, out.Addresses[i].Address = StatusOK, a
		}
	}
	return out, nil
}

// decodeJSON reads one JSON object of at most maxBody bytes without
// unknown fields into v. It returns 0 on success, else the status and
// error code: 415 for another Content-Type, 413 "too_large", 400
// "invalid_body".
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) (int, string) {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		return http.StatusUnsupportedMediaType, "unsupported_media_type"
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		if mbe := (*http.MaxBytesError)(nil); errors.As(err, &mbe) {
			return http.StatusRequestEntityTooLarge, "too_large"
		}
		return http.StatusBadRequest, "invalid_body"
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return http.StatusBadRequest, "invalid_body"
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return http.StatusBadRequest, "invalid_body"
	}
	return 0, ""
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
