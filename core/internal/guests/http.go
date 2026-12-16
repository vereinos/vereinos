package guests

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/routes"
)

// Paths of the API.
const (
	// HelpersPrefix is "Meine Helfer" of a member.
	HelpersPrefix = "/api/v1/me/helpers"
	// HostsPrefix is "Meine Gastgeber" of a helper, guests included
	// (auth.GuestRoutes).
	HostsPrefix = "/api/v1/me/hosts"
)

const maxBody = 4 << 10

type handler struct {
	s     *Service
	id    access.Identifier
	guest access.Identifier
	authz access.Authorizer
	mux   *routes.Mux
}

// NewHandler serves HelpersPrefix and HostsPrefix. Reading, resetting and
// removing helpers need a session of a member's account (id, never a
// guest), creating links core.guests.invite as well (authz); every {id}
// is bound to the member or the account of the session. HostsPrefix
// accepts guests (guest, auth.Service.GuestIdentifier). Unsafe methods
// come only from the core's own origin (the identifiers check it) and
// with a body only as JSON. No answer is cached.
func NewHandler(s *Service, id, guest access.Identifier, authz access.Authorizer) (http.Handler, error) {
	if s == nil || id == nil || guest == nil || authz == nil {
		return nil, errors.New("guests: handler needs service, identifiers and authorizer")
	}
	h := &handler{s: s, id: id, guest: guest, authz: authz, mux: routes.NewMux()}
	h.mux.HandleFunc("GET "+HelpersPrefix, h.helpers)
	h.mux.HandleFunc("POST "+HelpersPrefix+"/invites", h.createInvite)
	h.mux.HandleFunc("DELETE "+HelpersPrefix+"/invites/{id}", h.revokeInvite)
	h.mux.HandleFunc("POST "+HelpersPrefix+"/{id}/link", h.createLink)
	h.mux.HandleFunc("POST "+HelpersPrefix+"/{id}/reset", h.reset)
	h.mux.HandleFunc("DELETE "+HelpersPrefix+"/{id}", h.removeHelper)
	h.mux.HandleFunc("GET "+HostsPrefix, h.hosts)
	h.mux.HandleFunc("POST "+HostsPrefix, h.acceptHost)
	h.mux.HandleFunc("DELETE "+HostsPrefix+"/{id}", h.leaveHost)
	return h, nil
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodPost {
		// Keeps HTML forms of other sites out (CSRF): they cannot send JSON.
		if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
			writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", nil)
			return
		}
	}
	h.mux.ServeHTTP(w, r)
}

// principal identifies r with ident or writes the error.
func (h *handler) principal(w http.ResponseWriter, r *http.Request, ident access.Identifier) (access.Principal, bool) {
	p, err := ident.Identify(r)
	if err != nil {
		h.fail(w, r, err)
		return access.Principal{}, false
	}
	return p, true
}

type deviceJSON struct {
	Name  string    `json:"name"`
	Since time.Time `json:"since"`
}

type helperJSON struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Note  string    `json:"note"`
	Kind  string    `json:"kind"`
	Since time.Time `json:"since"`
	// For guests only.
	Devices     []deviceJSON `json:"devices,omitempty"`
	Passkey     *bool        `json:"passkey,omitempty"`
	Primary     *bool        `json:"primary,omitempty"`
	PrimaryHost string       `json:"primary_host,omitempty"`
	Link        *linkJSON    `json:"link,omitempty"`
}

type linkJSON struct {
	ExpiresAt time.Time `json:"expires_at"`
}

type inviteJSON struct {
	ID        string    `json:"id"`
	Label     string    `json:"label"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (h *handler) helpers(w http.ResponseWriter, r *http.Request) {
	p, ok := h.principal(w, r, h.id)
	if !ok {
		return
	}
	helpers, invites, err := h.s.Helpers(r.Context(), p.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := struct {
		Helpers []helperJSON `json:"helpers"`
		Invites []inviteJSON `json:"invites"`
	}{Helpers: make([]helperJSON, 0, len(helpers)), Invites: make([]inviteJSON, 0, len(invites))}
	for _, x := range helpers {
		j := helperJSON{ID: x.ID, Name: x.Name, Note: x.Note, Kind: x.Kind, Since: x.Since.UTC()}
		if x.Kind == KindGuest {
			passkey, primary := x.Passkey, x.Primary
			j.Passkey, j.Primary, j.PrimaryHost = &passkey, &primary, x.PrimaryHost
			j.Devices = make([]deviceJSON, 0, len(x.Devices))
			for _, d := range x.Devices {
				j.Devices = append(j.Devices, deviceJSON{Name: d.Name, Since: d.Since.UTC()})
			}
			if !x.LinkExpiresAt.IsZero() {
				j.Link = &linkJSON{ExpiresAt: x.LinkExpiresAt.UTC()}
			}
		}
		out.Helpers = append(out.Helpers, j)
	}
	for _, in := range invites {
		out.Invites = append(out.Invites, inviteJSON{ID: in.ID, Label: in.Label, ExpiresAt: in.ExpiresAt.UTC()})
	}
	writeJSON(w, http.StatusOK, out)
}

type issuedJSON struct {
	ID        string    `json:"id"`
	Label     string    `json:"label,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
	Link      string    `json:"link"`
	QR        auth.QR   `json:"qr"`
}

func issued(l Link) issuedJSON {
	return issuedJSON{ID: l.ID, Label: l.Label, ExpiresAt: l.ExpiresAt.UTC(), Link: l.URL, QR: l.QR}
}

func (h *handler) createInvite(w http.ResponseWriter, r *http.Request) {
	p, err := h.authz.Authorize(r, access.GuestsInvite)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var in struct {
		Label string `json:"label"`
	}
	if !decode(w, r, &in) {
		return
	}
	l, err := h.s.CreateInvite(r.Context(), p, in.Label)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, issued(l))
}

func (h *handler) createLink(w http.ResponseWriter, r *http.Request) {
	p, err := h.authz.Authorize(r, access.GuestsInvite)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if !decode(w, r, &struct{}{}) {
		return
	}
	l, err := h.s.CreateSignInLink(r.Context(), p, r.PathValue("id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, issued(l))
}

func (h *handler) revokeInvite(w http.ResponseWriter, r *http.Request) {
	p, ok := h.principal(w, r, h.id)
	if !ok {
		return
	}
	if err := h.s.RevokeInvite(r.Context(), p.ID, r.PathValue("id")); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) reset(w http.ResponseWriter, r *http.Request) {
	p, ok := h.principal(w, r, h.id)
	if !ok {
		return
	}
	if !decode(w, r, &struct{}{}) {
		return
	}
	res, err := h.s.ResetAccess(r.Context(), p.ID, r.PathValue("id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"sessions": res.Sessions, "passkeys": res.Passkeys})
}

func (h *handler) removeHelper(w http.ResponseWriter, r *http.Request) {
	p, ok := h.principal(w, r, h.id)
	if !ok {
		return
	}
	if err := h.s.RemoveHelper(r.Context(), p.ID, r.PathValue("id")); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type hostJSON struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Since time.Time `json:"since"`
}

func (h *handler) hosts(w http.ResponseWriter, r *http.Request) {
	p, ok := h.principal(w, r, h.guest)
	if !ok {
		return
	}
	list, err := h.s.Hosts(r.Context(), p.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := struct {
		Hosts []hostJSON `json:"hosts"`
	}{Hosts: make([]hostJSON, 0, len(list))}
	for _, x := range list {
		out.Hosts = append(out.Hosts, hostJSON{ID: x.ID, Name: x.Name, Since: x.Since.UTC()})
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) acceptHost(w http.ResponseWriter, r *http.Request) {
	p, ok := h.principal(w, r, h.guest)
	if !ok {
		return
	}
	var in struct {
		Token string `json:"token"`
	}
	if !decode(w, r, &in) {
		return
	}
	host, err := h.s.AcceptSignedIn(r.Context(), p, in.Token, auth.DeviceName(r.UserAgent()))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, hostJSON{ID: host.ID, Name: host.Name, Since: host.Since.UTC()})
}

func (h *handler) leaveHost(w http.ResponseWriter, r *http.Request) {
	p, ok := h.principal(w, r, h.guest)
	if !ok {
		return
	}
	if err := h.s.LeaveHost(r.Context(), p.ID, r.PathValue("id")); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// fail answers an error of identification or of the service. Errors never
// hold names, labels or tokens.
func (h *handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var verr *ValidationError
	var averr *auth.ValidationError
	switch {
	case errors.As(err, &verr):
		writeError(w, http.StatusBadRequest, "invalid", verr.Fields)
	case errors.As(err, &averr):
		writeError(w, http.StatusBadRequest, "invalid", averr.Fields)
	case errors.Is(err, access.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
	case errors.Is(err, access.ErrForbidden):
		access.WriteForbidden(w, err)
	case errors.Is(err, ErrReauthRequired):
		writeError(w, http.StatusForbidden, "reauth_required", nil)
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", nil)
	case errors.Is(err, auth.ErrInvalidToken):
		writeError(w, http.StatusUnauthorized, "invalid_token", nil)
	case errors.Is(err, auth.ErrGuestsDisabled):
		writeError(w, http.StatusConflict, "guests_disabled", nil)
	case errors.Is(err, auth.ErrGuestLimit):
		writeError(w, http.StatusConflict, "limit", nil)
	case errors.Is(err, ErrNoMember):
		writeError(w, http.StatusConflict, "no_member", nil)
	case errors.Is(err, ErrMemberLeaving):
		writeError(w, http.StatusConflict, "member_leaving", nil)
	case errors.Is(err, ErrSelf):
		writeError(w, http.StatusConflict, "self", nil)
	case errors.Is(err, ErrExists):
		writeError(w, http.StatusConflict, "exists", nil)
	case errors.Is(err, ErrNotPrimary):
		writeError(w, http.StatusConflict, "not_primary", nil)
	default:
		slog.ErrorContext(r.Context(), "guests api: request failed", "method", r.Method, "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
	}
}

// decode reads at most maxBody bytes holding exactly one JSON object into
// v and rejects unknown fields; an empty body counts as {}. On failure it
// has written the response.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		if mbe := (*http.MaxBytesError)(nil); errors.As(err, &mbe) {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", nil)
		} else {
			writeError(w, http.StatusBadRequest, "invalid_body", nil)
		}
		return false
	}
	if len(bytes.TrimSpace(body)) == 0 {
		body = []byte("{}")
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	err = dec.Decode(v)
	if err == nil {
		if _, tokErr := dec.Token(); tokErr != io.EOF {
			err = errors.New("data after the JSON object")
		}
	}
	if err != nil || bytes.TrimSpace(body)[0] != '{' {
		// The decoder's message may quote the input, so it is not passed on.
		writeError(w, http.StatusBadRequest, "invalid_body", nil)
		return false
	}
	return true
}

type errorJSON struct {
	Error  string            `json:"error"`
	Fields map[string]string `json:"fields,omitempty"`
}

func writeError(w http.ResponseWriter, status int, code string, fields map[string]string) {
	writeJSON(w, status, errorJSON{Error: code, Fields: fields})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
