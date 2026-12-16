package auth

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/routes"
)

// AccountsPrefix is where the account administration API is mounted.
const AccountsPrefix = "/api/v1/accounts"

type accountsHandler struct {
	s     *Service
	authz access.Authorizer
	mux   *routes.Mux
}

type principalKey struct{}

// NewAccountsHandler serves the account administration under
// AccountsPrefix: list accounts, open invitations and notices, create and
// revoke invitations, lock, unlock and delete accounts. Every request is
// authorized first, before the path is parsed or the body is read (see
// rightFor).
func NewAccountsHandler(s *Service, authz access.Authorizer) (http.Handler, error) {
	if s == nil {
		return nil, errors.New("auth: accounts handler needs a service")
	}
	if authz == nil {
		return nil, errors.New("auth: accounts handler needs an authorizer")
	}
	h := &accountsHandler{s: s, authz: authz, mux: routes.NewMux()}
	h.mux.HandleFunc("GET "+AccountsPrefix, h.list)
	h.mux.HandleFunc("GET "+AccountsPrefix+"/notices", h.notices)
	h.mux.HandleFunc("GET "+AccountsPrefix+"/invites", h.invites)
	h.mux.HandleFunc("GET "+AccountsPrefix+"/invites/mail", h.inviteMail)
	h.mux.HandleFunc("GET "+AccountsPrefix+"/invites/{id}/mail", h.inviteMailResult)
	h.mux.HandleFunc("POST "+AccountsPrefix+"/invites", h.createInvite)
	h.mux.HandleFunc("DELETE "+AccountsPrefix+"/invites/{id}", h.revokeInvite)
	h.mux.HandleFunc("POST "+AccountsPrefix+"/{id}/lock", h.lock)
	h.mux.HandleFunc("POST "+AccountsPrefix+"/{id}/unlock", h.unlock)
	h.mux.HandleFunc("DELETE "+AccountsPrefix+"/{id}", h.deleteAccount)
	h.mux.HandleFunc(AccountsPrefix+"/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", nil)
	})
	return h, nil
}

func (h *accountsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	p, err := h.authz.Authorize(r, rightFor(r))
	switch {
	case err == nil:
		h.mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, p)))
	case errors.Is(err, access.ErrForbidden):
		access.WriteForbidden(w, err)
	case errors.Is(err, access.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
	default:
		slog.ErrorContext(r.Context(), "accounts api: authorization failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
	}
}

// rightFor is the right a request needs, from method and path alone: GET
// and HEAD access.AccountsRead, invitations (POST …/invites, DELETE
// …/invites/{id}, and GET …/invites/mail and …/invites/{id}/mail, which
// only an inviting account needs) access.AccountsInvite, everything else
// (lock, unlock, delete an account) access.AccountsManage.
func rightFor(r *http.Request) access.Right {
	switch {
	case r.URL.Path == AccountsPrefix+"/invites/mail",
		strings.HasPrefix(r.URL.Path, AccountsPrefix+"/invites/") && strings.HasSuffix(r.URL.Path, "/mail"):
		return access.AccountsInvite
	case r.Method == http.MethodGet || r.Method == http.MethodHead:
		return access.AccountsRead
	case r.URL.Path == AccountsPrefix+"/invites" || strings.HasPrefix(r.URL.Path, AccountsPrefix+"/invites/"):
		return access.AccountsInvite
	}
	return access.AccountsManage
}

// Account status in the API.
const (
	statusActive   = "active"
	statusDisabled = "disabled"
)

type adminAccountJSON struct {
	ID             string   `json:"id"`
	DisplayName    string   `json:"display_name"`
	CreatedAt      string   `json:"created_at"`
	MemberID       *string  `json:"member_id"`
	Status         string   `json:"status"`
	DisabledAt     *string  `json:"disabled_at"`
	DisabledReason *string  `json:"disabled_reason"`
	LockedRoles    []string `json:"locked_roles"`
	// MemberLeftOn is personal data of the member; it is only shown here
	// (no-store) and never stored with the account or logged.
	MemberLeftOn *string `json:"member_left_on"`
	// Kind is "regular" or "guest". DisabledReason member_left of a guest
	// means "guest without host", not "member left".
	Kind string `json:"kind"`
	// HostCount is the number of hosts of a guest, null for other accounts.
	HostCount *int `json:"host_count"`
}

func toAdminAccountJSON(a Account) adminAccountJSON {
	j := adminAccountJSON{ID: a.ID, DisplayName: a.DisplayName, CreatedAt: formatTime(a.CreatedAt), Status: statusActive, LockedRoles: []string{}, Kind: a.Kind}
	if a.Guest() {
		n := a.HostCount
		j.HostCount = &n
	}
	if a.Disabled() && a.LockedRoles != nil {
		j.LockedRoles = a.LockedRoles
	}
	if a.MemberID != "" {
		j.MemberID = &a.MemberID
		if a.MemberLeftOn != "" {
			j.MemberLeftOn = &a.MemberLeftOn
		}
	}
	if a.Disabled() {
		at, reason := formatTime(a.DisabledAt), a.DisabledReason
		j.Status, j.DisabledAt, j.DisabledReason = statusDisabled, &at, &reason
	}
	return j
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
		out.Accounts = append(out.Accounts, toAdminAccountJSON(a))
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *accountsHandler) lock(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.session(w, r)
	if !ok {
		return
	}
	acc, err := h.s.Lock(r.Context(), sess, r.PathValue("id"))
	if err != nil {
		h.failAccount(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, h.changedAccountJSON(r, acc))
}

func (h *accountsHandler) unlock(w http.ResponseWriter, r *http.Request) {
	// The body is optional; if there is one, it is JSON.
	if ct := r.Header.Get("Content-Type"); ct != "" {
		if mt, _, err := mime.ParseMediaType(ct); err != nil || mt != "application/json" {
			writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", nil)
			return
		}
	}
	var in struct {
		RestoreRoles []string `json:"restore_roles"`
	}
	if !decode(w, r, &in) {
		return
	}
	sess, ok := h.session(w, r)
	if !ok {
		return
	}
	acc, err := h.s.Unlock(r.Context(), sess, r.PathValue("id"), in.RestoreRoles)
	if err != nil {
		h.failAccount(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, h.changedAccountJSON(r, acc))
}

// changedAccountJSON is the answer of lock and unlock. These need
// access.AccountsManage, but the member's leaving date is shown only with
// access.AccountsRead (docs/datenschutz/anmeldung.md), so without it the
// field stays null. A failed check counts as no right.
func (h *accountsHandler) changedAccountJSON(r *http.Request, acc Account) adminAccountJSON {
	j := toAdminAccountJSON(acc)
	if j.MemberLeftOn == nil {
		return j
	}
	if _, err := h.authz.Authorize(r, access.AccountsRead); err != nil {
		if !errors.Is(err, access.ErrForbidden) && !errors.Is(err, access.ErrUnauthenticated) {
			slog.WarnContext(r.Context(), "accounts api: read check failed", "err", err)
		}
		j.MemberLeftOn = nil
	}
	return j
}

func (h *accountsHandler) deleteAccount(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.session(w, r)
	if !ok {
		return
	}
	if err := h.s.DeleteAccount(r.Context(), sess, r.PathValue("id")); err != nil {
		h.failAccount(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// session reads the session of r again for the time of its last
// confirmation; the authorizer found it a moment ago. On failure it has
// written the response.
func (h *accountsHandler) session(w http.ResponseWriter, r *http.Request) (Session, bool) {
	sess, err := h.s.findSession(r)
	if err != nil {
		if errors.Is(err, access.ErrUnauthenticated) {
			writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
			return Session{}, false
		}
		h.internal(w, r, err)
		return Session{}, false
	}
	return sess, true
}

// failAccount answers an error of Lock, Unlock or DeleteAccount.
func (h *accountsHandler) failAccount(w http.ResponseWriter, r *http.Request, err error) {
	var verr *ValidationError
	switch {
	case errors.As(err, &verr):
		writeError(w, http.StatusBadRequest, "invalid", verr.Fields)
	case errors.Is(err, ErrReauthRequired):
		writeError(w, http.StatusForbidden, "reauth_required", nil)
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", nil)
	case errors.Is(err, ErrSelf):
		writeError(w, http.StatusConflict, "self", nil)
	case errors.Is(err, access.ErrForbidden):
		access.WriteForbidden(w, err)
	case errors.Is(err, ErrLastAdmin):
		writeError(w, http.StatusConflict, "last_admin", nil)
	case errors.Is(err, ErrGuestWithoutHost):
		writeError(w, http.StatusConflict, "guest_without_host", nil)
	case errors.Is(err, ErrMemberLeft):
		writeError(w, http.StatusConflict, "member_left", nil)
	default:
		h.internal(w, r, err)
	}
}

type inviteJSON struct {
	ID        string `json:"id"`
	MemberID  string `json:"member_id"`
	CreatedAt string `json:"created_at"`
	ExpiresAt string `json:"expires_at"`
	// Roles the new account gets on redemption; ids only.
	Roles []inviteRoleJSON `json:"roles"`
}

// inviteRoleJSON is a role of an invitation; department only for a role
// with a scope.
type inviteRoleJSON struct {
	Role       string `json:"role"`
	Department string `json:"department,omitempty"`
}

func toInviteJSON(in Invite) inviteJSON {
	j := inviteJSON{ID: in.ID, MemberID: in.MemberID, CreatedAt: formatTime(in.CreatedAt), ExpiresAt: formatTime(in.ExpiresAt),
		Roles: make([]inviteRoleJSON, 0, len(in.Roles))}
	for _, r := range in.Roles {
		j.Roles = append(j.Roles, inviteRoleJSON{Role: r.RoleID, Department: r.DepartmentID})
	}
	return j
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
		// SendMail sends the link to the address stored with the member
		// once the invitation is stored; lang is the language of the mail.
		SendMail bool   `json:"send_mail"`
		Lang     string `json:"lang"`
		// Roles the new account gets on redemption (MaxInviteRoles at
		// most); giving them is assigning roles and needs
		// access.RolesWrite besides access.AccountsInvite.
		Roles []inviteRoleJSON `json:"roles"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(in.Roles) > 0 {
		if _, err := h.authz.Authorize(r, access.RolesWrite); err != nil {
			if errors.Is(err, access.ErrForbidden) {
				access.WriteForbidden(w, err)
				return
			}
			h.internal(w, r, err)
			return
		}
	}
	roles := make([]InviteRole, 0, len(in.Roles))
	for _, ro := range in.Roles {
		roles = append(roles, InviteRole{RoleID: ro.Role, DepartmentID: ro.Department})
	}
	sess, ok := h.session(w, r)
	if !ok {
		return
	}
	issued, err := h.s.CreateInviteWithRoles(r.Context(), sess, in.MemberID, roles)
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
	case errors.Is(err, access.ErrForbidden):
		// The member reaches a role through groups, or the invitation
		// gives one, the session may not assign: the bare refusal, no
		// right named.
		access.WriteForbidden(w, err)
		return
	default:
		h.internal(w, r, err)
		return
	}
	out := struct {
		inviteJSON
		Link string `json:"link"`
		QR   QR     `json:"qr"`
		// Mail is the result of send_mail, absent without it: queued, or
		// why the mail does not go.
		Mail string `json:"mail,omitempty"`
		// Fields holds retry_after (seconds) when Mail is rate_limited.
		Fields map[string]int `json:"fields,omitempty"`
	}{inviteJSON: toInviteJSON(issued.Invite), Link: issued.Link, QR: issued.QR}
	if in.SendMail {
		out.Mail = h.s.MailInvite(r.Context(), sess.AccountID, issued, in.Lang)
		if out.Mail == InviteMailRateLimited {
			secs := max(1, int(math.Ceil(h.s.InviteMailRetryAfter(sess.AccountID).Seconds())))
			w.Header().Set("Retry-After", strconv.Itoa(secs))
			out.Fields = map[string]int{"retry_after": secs}
		}
	}
	writeJSON(w, http.StatusCreated, out)
}

// inviteMail answers GET …/invites/mail?member_id=<id>: whether an
// invitation of the member can go by mail, and whether someone who writes
// only in departments set its address last. It never shows the address.
// Without member_id it tells only whether the club's mailbox is ready: the
// assistant "Person einrichten" asks before the member exists.
func (h *accountsHandler) inviteMail(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("member_id")
	if id != "" && !validUUID(id) {
		writeError(w, http.StatusBadRequest, "invalid", map[string]string{"member_id": "invalid"})
		return
	}
	reason, err := h.s.InviteMailStatus(r.Context(), id)
	if err != nil {
		h.internal(w, r, err)
		return
	}
	fromScope := false
	if id != "" {
		if fromScope, err = h.s.AddressFromScope(r.Context(), id); err != nil {
			h.internal(w, r, err)
			return
		}
	}
	out := struct {
		Available bool    `json:"available"`
		Reason    *string `json:"reason"`
		// AddressFromScope: someone who writes members only in
		// departments set the address last; neither address nor actor.
		AddressFromScope bool `json:"address_from_scope"`
	}{Available: reason == "", AddressFromScope: fromScope}
	if reason != "" {
		out.Reason = &reason
	}
	writeJSON(w, http.StatusOK, out)
}

// inviteMailResult answers GET …/invites/{id}/mail with the state of the
// mail of an invitation: {"status": …, "retry_at": …}. An invitation the
// core knows nothing of is 404; neither address nor link is in the answer.
func (h *accountsHandler) inviteMailResult(w http.ResponseWriter, r *http.Request) {
	status, retryAt, err := h.s.InviteMailResult(r.Context(), r.PathValue("id"))
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", nil)
		return
	}
	if err != nil {
		h.internal(w, r, err)
		return
	}
	out := struct {
		Status  string  `json:"status"`
		RetryAt *string `json:"retry_at"`
	}{Status: status}
	if !retryAt.IsZero() {
		t := formatTime(retryAt)
		out.RetryAt = &t
	}
	writeJSON(w, http.StatusOK, out)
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

type noticeJSON struct {
	ID        string `json:"id"`
	AccountID string `json:"account_id"`
	Reason    string `json:"reason"`
}

// notices answers GET …/notices with the notices for the administration
// (see Service.Notices).
func (h *accountsHandler) notices(w http.ResponseWriter, r *http.Request) {
	list, err := h.s.Notices(r.Context())
	if err != nil {
		h.internal(w, r, err)
		return
	}
	out := struct {
		Notices []noticeJSON `json:"notices"`
	}{Notices: make([]noticeJSON, 0, len(list))}
	for _, n := range list {
		out.Notices = append(out.Notices, noticeJSON{ID: n.ID, AccountID: n.AccountID, Reason: n.Reason})
	}
	writeJSON(w, http.StatusOK, out)
}
