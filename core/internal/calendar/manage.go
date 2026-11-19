package calendar

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"regexp"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/audit"
)

// Paths of the club events (docs/kalender.md, "Vereinstermine").
const EventsPrefix = Prefix + "/events"

// Audit log target type and actions of the club events. The details name
// the kind of audience only, never title, text, location or account.
const (
	AuditTarget       = "calendar_event"
	ActionEventCreate = "calendar.event.create"
	ActionEventUpdate = "calendar.event.update"
	ActionEventDelete = "calendar.event.delete"
)

// idPattern is the form of an event ID (newID).
var idPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// CoreEvent is an event of CoreSource with its audience.
type CoreEvent struct {
	Event
	To Recipient
}

// newKey returns a random key for an event of CoreSource: it holds no
// personal data.
func newKey() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // never fails; crashes the program if the OS has no randomness
	return hex.EncodeToString(b[:])
}

// CreateCoreEvent stores in as a new event of CoreSource for by and
// returns its ID. Source and Key of in are set here; URL must be empty. It returns a
// *ValidationError for an invalid in or an audience that does not exist
// (fields "to" = "unknown") and ErrTooMany at MaxPerSource events.
func (s *Service) CreateCoreEvent(ctx context.Context, by audit.Actor, in Input) (string, error) {
	in.Source, in.Key = CoreSource, newKey()
	var id string
	err := s.changeCore(ctx, func(tx *sql.Tx) (string, error) {
		if err := s.storeCore(ctx, tx, &in); err != nil {
			return "", err
		}
		if err := tx.QueryRowContext(ctx, `SELECT id FROM calendar_events WHERE source = ? AND key = ?`, CoreSource, in.Key).Scan(&id); err != nil {
			return "", err
		}
		return id, s.record(ctx, tx, by, ActionEventCreate, id, audienceOf(in.To))
	})
	return id, err
}

// ReplaceCoreEvent replaces the event of CoreSource with id by in; the ID
// stays. It returns ErrNotFound if there is none (also for the ID of a
// module's event, and for an event for one account unless personal) and
// the errors of CreateCoreEvent.
func (s *Service) ReplaceCoreEvent(ctx context.Context, by audit.Actor, id string, in Input, personal bool) error {
	return s.changeCore(ctx, func(tx *sql.Tx) (string, error) {
		key, err := coreKey(ctx, tx, id, personal)
		if err != nil {
			return "", err
		}
		in.Source, in.Key = CoreSource, key
		if err := s.storeCore(ctx, tx, &in); err != nil {
			return "", err
		}
		return id, s.record(ctx, tx, by, ActionEventUpdate, id, audienceOf(in.To))
	})
}

// DeleteCoreEvent deletes the event of CoreSource with id, ErrNotFound if
// there is none or it is for one account and not personal.
func (s *Service) DeleteCoreEvent(ctx context.Context, by audit.Actor, id string, personal bool) error {
	return s.changeCore(ctx, func(tx *sql.Tx) (string, error) {
		var audience string
		err := tx.QueryRowContext(ctx, `DELETE FROM calendar_events WHERE id = ? AND source = ? AND (? OR audience <> 'account') RETURNING audience`,
			id, CoreSource, personal).Scan(&audience)
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrNotFound
		}
		if err != nil {
			return "", err
		}
		return id, s.record(ctx, tx, by, ActionEventDelete, id, audience)
	})
}

// changeCore runs fn in a transaction and logs the outcome; fn returns
// the ID of the event.
func (s *Service) changeCore(ctx context.Context, fn func(tx *sql.Tx) (string, error)) error {
	if s.audit == nil {
		return errors.New("calendar: club events need the audit log")
	}
	var id string
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		id, err = fn(tx)
		return err
	})
	verr := (*ValidationError)(nil)
	switch {
	case errors.Is(err, ErrTooMany):
		s.log.WarnContext(ctx, "calendar: event refused", "source", CoreSource, "reason", "too_many")
		return ErrTooMany
	case errors.Is(err, ErrNotFound):
		return ErrNotFound
	case errors.As(err, &verr):
		return verr
	case err != nil:
		return fmt.Errorf("calendar: club event: %w", err)
	}
	s.log.DebugContext(ctx, "calendar: club event changed", "event", id)
	return nil
}

// storeCore checks in and its audience and writes it within tx.
func (s *Service) storeCore(ctx context.Context, tx *sql.Tx, in *Input) error {
	if fields := s.check(in); len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	var exists bool
	var err error
	switch {
	case in.To.AccountID != "":
		// Guests and locked accounts would never see it.
		err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id = ? AND kind <> 'guest' AND disabled_at IS NULL)`,
			in.To.AccountID).Scan(&exists)
	case in.To.Role != "":
		err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM roles WHERE id = ?)`, in.To.Role).Scan(&exists)
	default:
		exists = true
	}
	if err != nil {
		return err
	}
	if !exists {
		return &ValidationError{Fields: map[string]string{"to": "unknown"}}
	}
	return s.write(ctx, tx, *in)
}

// record writes the audit entry of a change: the event and the kind of its
// audience, nothing else.
func (s *Service) record(ctx context.Context, tx *sql.Tx, by audit.Actor, action, id, audience string) error {
	_, err := s.audit.AppendTx(ctx, tx, audit.Entry{Actor: by, Action: action, Target: audit.Target{Type: AuditTarget, ID: id},
		Details: map[string]string{"audience": audience}})
	return err
}

// coreKey returns the key of the event of CoreSource with id; an event for
// one account counts only if personal.
func coreKey(ctx context.Context, tx *sql.Tx, id string, personal bool) (string, error) {
	var key string
	err := tx.QueryRowContext(ctx, `SELECT key FROM calendar_events WHERE id = ? AND source = ? AND (? OR audience <> 'account')`,
		id, CoreSource, personal).Scan(&key)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return key, err
}

// CoreEventByID returns the event of CoreSource with id, ErrNotFound if
// there is none.
func (s *Service) CoreEventByID(ctx context.Context, id string) (CoreEvent, error) {
	events, err := s.query(ctx, selectEvent+` WHERE e.id = ? AND e.source = ?`, id, CoreSource)
	if err != nil {
		return CoreEvent{}, err
	}
	if len(events) == 0 {
		return CoreEvent{}, ErrNotFound
	}
	out := CoreEvent{Event: events[0]}
	var audience string
	var accountID, roleID sql.NullString
	if err := s.db.QueryRowContext(ctx, `SELECT audience, account_id, role_id FROM calendar_events WHERE id = ?`, id).
		Scan(&audience, &accountID, &roleID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return CoreEvent{}, ErrNotFound
		}
		return CoreEvent{}, fmt.Errorf("calendar: club event: %w", err)
	}
	out.To = Recipient{AccountID: accountID.String, Role: roleID.String, All: audience == "all"}
	return out, nil
}

// manageRequest is the body of POST EventsPrefix and PUT EventsPrefix/{id}:
// calendar-event.v1 with an account instead of a subject.
type manageRequest struct {
	To *struct {
		Account *string `json:"account"`
		Role    *string `json:"role"`
		All     *bool   `json:"all"`
	} `json:"to"`
	eventFields
}

type toJSON struct {
	Account string `json:"account,omitempty"`
	Role    string `json:"role,omitempty"`
	All     bool   `json:"all,omitempty"`
}

// manager returns the account of the request if it may manage club
// events; else it has answered.
func (h *Handler) manager(w http.ResponseWriter, r *http.Request) (access.Principal, bool) {
	p, err := h.id.Identify(r)
	if err != nil {
		h.fail(w, r, err)
		return p, false
	}
	ok, err := h.s.rights.HasRight(r.Context(), p.ID, access.CalendarManage)
	if err != nil {
		h.fail(w, r, err)
		return p, false
	}
	if !ok {
		access.WriteForbidden(w, access.Forbidden(access.CalendarManage))
		return p, false
	}
	return p, true
}

func (h *Handler) createEvent(w http.ResponseWriter, r *http.Request) {
	p, ok := h.manager(w, r)
	if !ok {
		return
	}
	in, ok := h.readEvent(w, r, p)
	if !ok {
		return
	}
	id, err := h.s.CreateCoreEvent(r.Context(), audit.Actor{Type: audit.ActorUser, ID: p.ID}, in)
	if h.changeFailed(w, r, err) {
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		ID string `json:"id"`
	}{id})
}

// personal reports whether p may see and change events for one account:
// that needs access.AccountsRead as well, else they do not exist for p.
func (h *Handler) personal(r *http.Request, p access.Principal) (bool, error) {
	return h.s.rights.HasRight(r.Context(), p.ID, access.AccountsRead)
}

func (h *Handler) getEvent(w http.ResponseWriter, r *http.Request) {
	p, ok := h.manager(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !idPattern.MatchString(id) {
		writeError(w, http.StatusNotFound, "not_found", nil)
		return
	}
	e, err := h.s.CoreEventByID(r.Context(), id)
	if err == nil && e.To.AccountID != "" {
		var personal bool
		if personal, err = h.personal(r, p); err == nil && !personal {
			err = ErrNotFound
		}
	}
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", nil)
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := toEventJSON(e.Event)
	out.To = &toJSON{Account: e.To.AccountID, Role: e.To.Role, All: e.To.All}
	out.Editable = true
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) putEvent(w http.ResponseWriter, r *http.Request) {
	p, ok := h.manager(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !idPattern.MatchString(id) {
		writeError(w, http.StatusNotFound, "not_found", nil)
		return
	}
	in, ok := h.readEvent(w, r, p)
	if !ok {
		return
	}
	personal, err := h.personal(r, p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if h.changeFailed(w, r, h.s.ReplaceCoreEvent(r.Context(), audit.Actor{Type: audit.ActorUser, ID: p.ID}, id, in, personal)) {
		return
	}
	writeJSON(w, http.StatusOK, struct {
		ID string `json:"id"`
	}{id})
}

func (h *Handler) deleteEvent(w http.ResponseWriter, r *http.Request) {
	p, ok := h.manager(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !idPattern.MatchString(id) {
		writeError(w, http.StatusNotFound, "not_found", nil)
		return
	}
	personal, err := h.personal(r, p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if h.changeFailed(w, r, h.s.DeleteCoreEvent(r.Context(), audit.Actor{Type: audit.ActorUser, ID: p.ID}, id, personal)) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// readEvent decodes and checks the body; an account as audience needs
// access.AccountsRead as well. On false it has answered.
func (h *Handler) readEvent(w http.ResponseWriter, r *http.Request, p access.Principal) (Input, bool) {
	var body manageRequest
	if status, code := decodeJSON(w, r, &body); status != 0 {
		writeError(w, status, code, nil)
		return Input{}, false
	}
	in := Input{Source: CoreSource, Key: "new", Title: body.Title, Text: body.Text, Location: body.Location, URL: body.URL, AllDay: body.AllDay}
	fields := map[string]string{}
	switch to := body.To; {
	case to == nil:
		fields["to"] = "required"
	case count(to.Account != nil, to.Role != nil, to.All != nil) != 1:
		fields["to"] = "invalid"
	case to.Account != nil:
		ok, err := h.personal(r, p)
		if err != nil {
			h.fail(w, r, err)
			return Input{}, false
		}
		if !ok {
			access.WriteForbidden(w, access.Forbidden(access.AccountsRead))
			return Input{}, false
		}
		if *to.Account == "" || len(*to.Account) > 64 {
			fields["to.account"] = "invalid"
		} else {
			in.To.AccountID = *to.Account
		}
	case to.Role != nil:
		in.To.Role = *to.Role
	case !*to.All:
		fields["to.all"] = "invalid"
	default:
		in.To.All = true
	}
	parseTimes(&body.eventFields, &in, fields)
	toChecked := fields["to"] != "" || fields["to.account"] != "" || fields["to.all"] != ""
	for k, v := range h.s.check(&in) {
		if _, ok := fields[k]; !ok && (k != "to" || !toChecked) {
			fields[k] = v
		}
	}
	if len(fields) > 0 {
		writeError(w, http.StatusBadRequest, "invalid", fields)
		return Input{}, false
	}
	return in, true
}

// changeFailed answers an error of a change and reports whether there was
// one.
func (h *Handler) changeFailed(w http.ResponseWriter, r *http.Request, err error) bool {
	verr := (*ValidationError)(nil)
	switch {
	case err == nil:
		return false
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", nil)
	case errors.Is(err, ErrTooMany):
		writeError(w, http.StatusConflict, "too_many", nil)
	case errors.As(err, &verr):
		writeError(w, http.StatusBadRequest, "invalid", verr.Fields)
	default:
		h.fail(w, r, err)
	}
	return true
}

// toEventJSON is e as the session API shows it.
func toEventJSON(e Event) eventJSON {
	ej := eventJSON{ID: e.ID, Source: e.Source, Title: e.Title, Text: e.Text, Location: e.Location, URL: e.URL, AllDay: e.AllDay}
	if e.AllDay {
		ej.StartDate, ej.EndDate = e.StartDate, e.EndDate
	} else {
		start, end := e.Start, e.End
		ej.Start, ej.End = &start, &end
	}
	return ej
}
