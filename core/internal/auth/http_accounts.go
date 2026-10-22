package auth

import (
	"context"
	"errors"
	"log/slog"
	"mime"
	"net/http"

	"codeberg.org/oerm/vereinos/core/internal/access"
)

// AccountsPrefix is where the account administration API is mounted.
const AccountsPrefix = "/api/v1/accounts"

type accountsHandler struct {
	s     *Service
	authz access.Authorizer
	mux   *http.ServeMux
}

type principalKey struct{}

// NewAccountsHandler serves the account administration under
// AccountsPrefix: list accounts and open invitations, create and revoke
// invitations. Every request is authorized first, before the path is
// parsed or the body is read: GET and HEAD need access.AccountsRead, all
// other methods access.AccountsInvite.
func NewAccountsHandler(s *Service, authz access.Authorizer) (http.Handler, error) {
	if s == nil {
		return nil, errors.New("auth: accounts handler needs a service")
	}
	if authz == nil {
		return nil, errors.New("auth: accounts handler needs an authorizer")
	}
	h := &accountsHandler{s: s, authz: authz, mux: http.NewServeMux()}
	h.mux.HandleFunc("GET "+AccountsPrefix, h.list)
	h.mux.HandleFunc("GET "+AccountsPrefix+"/invites", h.invites)
	h.mux.HandleFunc("POST "+AccountsPrefix+"/invites", h.createInvite)
	h.mux.HandleFunc("DELETE "+AccountsPrefix+"/invites/{id}", h.revokeInvite)
	h.mux.HandleFunc(AccountsPrefix+"/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", nil)
	})
	return h, nil
}

func (h *accountsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	right := access.AccountsInvite
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		right = access.AccountsRead
	}
	p, err := h.authz.Authorize(r, right)
	switch {
	case err == nil:
		h.mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, p)))
	case errors.Is(err, access.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", nil)
	case errors.Is(err, access.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
	default:
		slog.ErrorContext(r.Context(), "accounts api: authorization failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
	}
}

type adminAccountJSON struct {
	ID          string  `json:"id"`
	DisplayName string  `json:"display_name"`
	CreatedAt   string  `json:"created_at"`
	MemberID    *string `json:"member_id"`
}

func (h *accountsHandler) list(w http.ResponseWriter, r *http.Request) {
	list, err := h.s.Accounts(r.Context())
	if err != nil {
		h.internal(w, r, err)
		return
	}
	out := struct {
		Accounts []adminAccountJSON `json:"accounts"`
	}{Accounts: make([]adminAccountJSON, 0, len(list))}
	for _, a := range list {
		j := adminAccountJSON{ID: a.ID, DisplayName: a.DisplayName, CreatedAt: formatTime(a.CreatedAt)}
		if a.MemberID != "" {
			j.MemberID = &a.MemberID
		}
		out.Accounts = append(out.Accounts, j)
	}
	writeJSON(w, http.StatusOK, out)
}

type inviteJSON struct {
	ID        string `json:"id"`
	MemberID  string `json:"member_id"`
	CreatedAt string `json:"created_at"`
	ExpiresAt string `json:"expires_at"`
}

func toInviteJSON(in Invite) inviteJSON {
	return inviteJSON{ID: in.ID, MemberID: in.MemberID, CreatedAt: formatTime(in.CreatedAt), ExpiresAt: formatTime(in.ExpiresAt)}
}

func (h *accountsHandler) invites(w http.ResponseWriter, r *http.Request) {
	list, err := h.s.ListInvites(r.Context())
	if err != nil {
		h.internal(w, r, err)
		return
	}
	out := struct {
		Invites []inviteJSON `json:"invites"`
	}{Invites: make([]inviteJSON, 0, len(list))}
	for _, in := range list {
		out.Invites = append(out.Invites, toInviteJSON(in))
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *accountsHandler) createInvite(w http.ResponseWriter, r *http.Request) {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", nil)
		return
	}
	var in struct {
		MemberID string `json:"member_id"`
	}
	if !decode(w, r, &in) {
		return
	}
	// The authorizer found this session a moment ago; it is read again for
	// the time of its last confirmation.
	sess, err := h.s.session(r)
	if err != nil {
		if errors.Is(err, access.ErrUnauthenticated) {
			writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
			return
		}
		h.internal(w, r, err)
		return
	}
	issued, err := h.s.CreateInvite(r.Context(), sess, in.MemberID)
	var verr *ValidationError
	switch {
	case err == nil:
	case errors.As(err, &verr):
		writeError(w, http.StatusBadRequest, "invalid", verr.Fields)
		return
	case errors.Is(err, ErrReauthRequired):
		writeError(w, http.StatusForbidden, "reauth_required", nil)
		return
	case errors.Is(err, ErrMemberLeft):
		writeError(w, http.StatusConflict, "member_left", nil)
		return
	case errors.Is(err, ErrHasAccount):
		writeError(w, http.StatusConflict, "has_account", nil)
		return
	default:
		h.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		inviteJSON
		Link string `json:"link"`
		QR   QR     `json:"qr"`
	}{toInviteJSON(issued.Invite), issued.Link, issued.QR})
}

func (h *accountsHandler) revokeInvite(w http.ResponseWriter, r *http.Request) {
	p, _ := r.Context().Value(principalKey{}).(access.Principal)
	if err := h.s.RevokeInvite(r.Context(), p.ID, r.PathValue("id")); err != nil {
		if errors.Is(err, ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", nil)
			return
		}
		h.internal(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// internal logs err (which never holds tokens or names) and answers 500.
func (h *accountsHandler) internal(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "accounts api: request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	writeError(w, http.StatusInternalServerError, "internal", nil)
}
