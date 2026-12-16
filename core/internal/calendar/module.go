package calendar

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/pace"
	"github.com/vereinos/vereinos/core/internal/routes"
)

// ModulePrefix is where modules put and cancel events (sdk/calendar.md).
const (
	ModulePrefix = "/api/v1/module/calendar"
	EventsPath   = ModulePrefix + "/events"
)

// Clients authenticates modules with the secret of their OIDC client and
// computes their pairwise subjects (oidc.Provider).
type Clients interface {
	// VerifyClient returns oidc.ErrInvalidClient (possibly wrapped) for an
	// unknown client or a wrong secret.
	VerifyClient(ctx context.Context, id, secret string) (oidc.Client, error)
	Subject(clientID, accountID string) string
}

// ModuleHandler answers PUT and DELETE EventsPath/{key}. A module
// authenticates with HTTP Basic and the client_id and client_secret of its
// OIDC client, exactly as for notifications; cookies do not count and
// there is no CORS. It writes only events under its own ID, and the answer
// never says whether a subject or role names anybody.
type ModuleHandler struct {
	s       *Service
	clients Clients
	log     *slog.Logger
	mux     *routes.Mux
	// floor gives every authenticated answer the same minimum duration,
	// so the time says nothing about the recipient.
	floor *pace.Floor
}

// NewModuleHandler builds the module endpoint on s.
func NewModuleHandler(s *Service, clients Clients) (*ModuleHandler, error) {
	if s == nil || clients == nil {
		return nil, errors.New("calendar: service and clients are required")
	}
	h := &ModuleHandler{s: s, clients: clients, log: s.log, mux: routes.NewMux(), floor: pace.New(pace.Module, pace.WithLogger(s.log))}
	h.mux.HandleFunc(EventsPath+"/{key}", h.event)
	return h, nil
}

func (h *ModuleHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	h.mux.ServeHTTP(w, r)
}

// eventRequest is the body of PUT (calendar-event.v1).
type eventRequest struct {
	To *struct {
		Subject *string `json:"subject"`
		Role    *string `json:"role"`
		All     *bool   `json:"all"`
	} `json:"to"`
	eventFields
}

// eventFields are the fields of calendar-event.v1 besides the audience.
type eventFields struct {
	Title     map[string]string `json:"title"`
	Text      map[string]string `json:"text"`
	Location  string            `json:"location"`
	URL       string            `json:"url"`
	Start     *string           `json:"start"`
	End       *string           `json:"end"`
	AllDay    bool              `json:"allDay"`
	StartDate *string           `json:"startDate"`
	EndDate   *string           `json:"endDate"`
}

func (h *ModuleHandler) event(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut && r.Method != http.MethodDelete {
		w.Header().Set("Allow", "PUT, DELETE")
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
		return
	}
	ctx := r.Context()
	id, secret, ok := oidc.BasicCredentials(r)
	var c oidc.Client
	err := oidc.ErrInvalidClient
	if ok {
		c, err = h.clients.VerifyClient(ctx, id, secret)
	}
	if err != nil {
		if !errors.Is(err, oidc.ErrInvalidClient) {
			h.log.ErrorContext(ctx, "calendar: module: client check failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal", nil)
			return
		}
		h.log.WarnContext(ctx, "calendar: module: invalid client", "client", clientForLog(id))
		w.Header().Set("WWW-Authenticate", `Basic realm="vereinos"`)
		writeError(w, http.StatusUnauthorized, "invalid_client", nil)
		return
	}
	// raw only limits the body: http.MaxBytesReader marks the connection
	// for closing on 413 only through the server's own writer.
	raw := w
	w = h.floor.Writer(ctx, w, c.ID)
	m := c.Manifest
	if m == nil || !slices.Contains(m.Permissions, manifest.CalendarWrite) {
		h.log.WarnContext(ctx, "calendar: module: event refused", "source", c.ID, "reason", "no_permission")
		access.WriteForbidden(w, access.Forbidden(access.Right(manifest.CalendarWrite)))
		return
	}
	key := r.PathValue("key")
	if !keyPattern.MatchString(key) {
		h.log.WarnContext(ctx, "calendar: module: event refused", "source", m.ID, "reason", "invalid", "fields", 1)
		writeError(w, http.StatusBadRequest, "invalid", map[string]string{"key": "invalid"})
		return
	}
	if r.Method == http.MethodDelete {
		if err := h.s.Delete(ctx, m.ID, key); err != nil {
			h.log.ErrorContext(ctx, "calendar: module: delete failed", "source", m.ID, "err", err)
			writeError(w, http.StatusInternalServerError, "internal", nil)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	h.put(w, raw, r, m, key)
}

// put stores the event; raw is the server's own writer, for the body limit.
func (h *ModuleHandler) put(w, raw http.ResponseWriter, r *http.Request, m *manifest.Manifest, key string) {
	ctx := r.Context()
	var body eventRequest
	if status, code := decodeJSON(raw, r, &body); status != 0 {
		h.log.WarnContext(ctx, "calendar: module: event refused", "source", m.ID, "reason", code)
		writeError(w, status, code, nil)
		return
	}
	in := Input{Source: m.ID, Key: key, Title: body.Title, Text: body.Text, Location: body.Location, URL: body.URL, AllDay: body.AllDay}
	fields := map[string]string{}
	var subject string
	switch to := body.To; {
	case to == nil:
		fields["to"] = "required"
	case count(to.Subject != nil, to.Role != nil, to.All != nil) != 1:
		fields["to"] = "invalid"
	case to.Subject != nil:
		if subjectPattern.MatchString(*to.Subject) {
			subject = *to.Subject
		} else {
			fields["to.subject"] = "invalid"
		}
	case to.Role != nil:
		in.To.Role = *to.Role
	case !*to.All:
		fields["to.all"] = "invalid"
	default:
		in.To.All = true
	}
	parseTimes(&body.eventFields, &in, fields)
	if body.To != nil && body.To.Subject != nil {
		// A placeholder, so check sees one recipient; the account comes
		// below, after all checks.
		in.To.AccountID = "subject"
	}
	toChecked := fields["to"] != "" || fields["to.subject"] != "" || fields["to.all"] != ""
	for k, v := range h.s.check(&in) {
		if _, ok := fields[k]; !ok && (k != "to" || !toChecked) {
			fields[k] = v
		}
	}
	if len(fields) > 0 {
		h.log.WarnContext(ctx, "calendar: module: event refused", "source", m.ID, "reason", "invalid", "fields", len(fields))
		writeError(w, http.StatusBadRequest, "invalid", fields)
		return
	}
	var err error
	if subject != "" {
		in.To.AccountID, err = h.subject(ctx, m.ID, subject)
	}
	switch {
	case err != nil:
	case in.To.AccountID == "" && subject != "":
		// Nobody has this subject: the event reaches nobody, so an older
		// version must not stay with its former recipient. Withdraw keeps
		// to the limit like Put, so the answer is the same as for a hit.
		err = h.s.Withdraw(ctx, m.ID, key)
	default:
		err = h.s.Put(ctx, in)
	}
	if errors.Is(err, ErrTooMany) {
		writeError(w, http.StatusConflict, "too_many", nil)
		return
	}
	if verr := (*ValidationError)(nil); errors.As(err, &verr) {
		writeError(w, http.StatusBadRequest, "invalid", verr.Fields)
		return
	}
	if err != nil {
		h.log.ErrorContext(ctx, "calendar: module: put failed", "source", m.ID, "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
		return
	}
	writeJSON(w, http.StatusOK, struct{}{})
}

// parseTimes fills the times of in from body: start and end with offset,
// or allDay with startDate and endDate, never both.
func parseTimes(body *eventFields, in *Input, fields map[string]string) {
	if body.AllDay {
		if body.Start != nil {
			fields["start"] = "not_allowed"
		}
		if body.End != nil {
			fields["end"] = "not_allowed"
		}
		switch {
		case body.StartDate == nil:
			fields["startDate"] = "required"
		default:
			in.StartDate = *body.StartDate
		}
		switch {
		case body.EndDate == nil:
			fields["endDate"] = "required"
		default:
			in.EndDate = *body.EndDate
		}
		return
	}
	if body.StartDate != nil {
		fields["startDate"] = "not_allowed"
	}
	if body.EndDate != nil {
		fields["endDate"] = "not_allowed"
	}
	parse := func(name string, v *string) time.Time {
		if v == nil {
			fields[name] = "required"
			return time.Time{}
		}
		t, err := time.Parse(time.RFC3339, *v)
		if err != nil {
			fields[name] = "invalid"
		}
		return t
	}
	in.Start, in.End = parse("start", body.Start), parse("end", body.End)
	if fields["start"] != "" || fields["end"] != "" {
		// check would only add follow-up errors; mark both as handled.
		in.Start, in.End = time.Unix(0, 0), time.Unix(1, 0)
	}
}

func count(bs ...bool) int {
	n := 0
	for _, b := range bs {
		if b {
			n++
		}
	}
	return n
}

// subject returns the active account whose pairwise subject for the module
// is sub, or "". The subject is computed anew for every account: it is
// never stored (docs/module-anmeldung.md).
func (h *ModuleHandler) subject(ctx context.Context, moduleID, sub string) (string, error) {
	rows, err := h.s.db.QueryContext(ctx, `SELECT id FROM accounts WHERE disabled_at IS NULL ORDER BY id`)
	if err != nil {
		return "", fmt.Errorf("calendar: accounts: %w", err)
	}
	defer rows.Close()
	found := ""
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return "", fmt.Errorf("calendar: accounts: %w", err)
		}
		// Every account is compared, so the time says nothing about where
		// the subject is.
		if h.clients.Subject(moduleID, id) == sub && found == "" {
			found = id
		}
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("calendar: accounts: %w", err)
	}
	return found, nil
}

// clientForLog returns the claimed client ID if it could be a module ID,
// so the log never carries what someone typed.
func clientForLog(id string) string {
	if manifest.ValidID(id) {
		return id
	}
	return "invalid"
}
