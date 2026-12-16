package auth

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/clientaddr"
	"github.com/vereinos/vereinos/core/internal/routes"
)

// Prefix is where the sign-in API is mounted.
const Prefix = "/api/v1/auth"

// maxBody limits every request body of the sign-in API.
const maxBody = 16 << 10

type handler struct {
	s       *Service
	limiter *rateLimiter
	mux     *routes.Mux
	desktop desktopViewLimiter
}

// NewHandler serves the sign-in API under Prefix. Before routing it
// rate-limits POST requests except signing out (see unlimited), rejects
// unsafe methods from a foreign origin (403) and POST and PATCH requests
// without a JSON content type (415).
func NewHandler(s *Service) http.Handler {
	h := &handler{s: s, limiter: newRateLimiter(s.now), mux: routes.NewMux()}
	h.mux.HandleFunc("GET "+Prefix+"/status", h.status)
	h.mux.HandleFunc("POST "+Prefix+"/setup/begin", h.setupBegin)
	h.mux.HandleFunc("POST "+Prefix+"/setup/finish", h.setupFinish)
	h.mux.HandleFunc("POST "+Prefix+"/login/begin", h.loginBegin)
	h.mux.HandleFunc("POST "+Prefix+"/login/finish", h.loginFinish)
	h.mux.HandleFunc("POST "+Prefix+"/logout", h.logout)
	h.mux.HandleFunc("POST "+Prefix+"/logout-all", h.logoutAll)
	h.mux.HandleFunc("GET "+Prefix+"/sessions", h.sessions)
	h.mux.HandleFunc("DELETE "+Prefix+"/sessions/{id}", h.revoke)
	h.mux.HandleFunc("GET "+Prefix+"/passkeys", h.passkeys)
	h.mux.HandleFunc("POST "+Prefix+"/passkeys/begin", h.passkeyBegin)
	h.mux.HandleFunc("POST "+Prefix+"/passkeys/finish", h.passkeyFinish)
	h.mux.HandleFunc("PATCH "+Prefix+"/passkeys/{id}", h.passkeyRename)
	h.mux.HandleFunc("DELETE "+Prefix+"/passkeys/{id}", h.passkeyRemove)
	h.mux.HandleFunc("POST "+Prefix+"/totp/begin", h.totpBegin)
	h.mux.HandleFunc("POST "+Prefix+"/totp/finish", h.totpFinish)
	h.mux.HandleFunc("DELETE "+Prefix+"/totp", h.totpRemove)
	h.mux.HandleFunc("POST "+Prefix+"/reauth/begin", h.reauthBegin)
	h.mux.HandleFunc("POST "+Prefix+"/reauth/finish", h.reauthFinish)
	h.mux.HandleFunc("POST "+Prefix+"/reauth/totp", h.reauthTOTP)
	h.mux.HandleFunc("POST "+Prefix+"/recover/begin", h.recoverBegin)
	h.mux.HandleFunc("POST "+Prefix+"/recover/finish", h.recoverFinish)
	h.mux.HandleFunc("POST "+Prefix+"/invite/begin", h.inviteBegin)
	h.mux.HandleFunc("POST "+Prefix+"/invite/finish", h.inviteFinish)
	h.mux.HandleFunc("POST "+Prefix+"/cli/code", h.cliCode)
	h.mux.HandleFunc("POST "+Prefix+"/cli/login", h.cliLogin)
	h.mux.HandleFunc("POST "+Prefix+"/guest-link/peek", h.guestPeek)
	h.mux.HandleFunc("POST "+Prefix+"/guest-link/accept", h.guestAccept)
	h.mux.HandleFunc("POST "+Prefix+"/desktop-view", h.desktopView)
	h.routeExternal()
	// Everything else answers in JSON as well.
	h.mux.HandleFunc(Prefix+"/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", nil)
	})
	return h
}

// unlimited lists the exact POST paths that skip the rate limit and take
// no token. Signing out only ends sessions, does nothing without a valid
// one and costs no more than the unlimited GET /status, so it must stay
// possible after the client has used up its sign-in attempts. Exact paths
// only: an uncleaned path such as "//logout" stays limited.
var unlimited = map[string]bool{
	Prefix + "/logout":     true,
	Prefix + "/logout-all": true,
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	// The callback of an external sign-in is a GET, but it redeems a code
	// like a sign-in, so it is limited as well.
	if r.Method == http.MethodPost && !unlimited[r.URL.Path] || r.Method == http.MethodGet && r.URL.Path == ExternalCallbackPath {
		if ok, wait := h.limiter.allow(clientaddr.From(r)); !ok {
			w.Header().Set("Retry-After", strconv.Itoa(max(1, int(math.Ceil(wait.Seconds())))))
			writeError(w, http.StatusTooManyRequests, "too_many_requests", nil)
			return
		}
	}
	if unsafeMethod(r.Method) && !h.s.sameOrigin(r) {
		writeError(w, http.StatusForbidden, "forbidden_origin", nil)
		return
	}
	if r.Method == http.MethodPost || r.Method == http.MethodPatch {
		// Also keeps HTML forms from other sites out (CSRF): they cannot
		// send JSON, and a cross-site fetch with JSON needs a preflight,
		// which gets no CORS headers here.
		if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
			writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", nil)
			return
		}
	}
	h.mux.ServeHTTP(w, r)
}

type accountJSON struct {
	ID          string       `json:"id"`
	DisplayName string       `json:"display_name"`
	Factors     *factorsJSON `json:"factors,omitempty"`
	// Member: the account belongs to a member (the club wizard asks the
	// first person otherwise).
	Member bool `json:"member"`
	// Kind is "regular" or "guest".
	Kind string `json:"kind"`
}

type factorsJSON struct {
	Passkeys int  `json:"passkeys"`
	TOTP     bool `json:"totp"`
}

type statusJSON struct {
	SetupRequired bool              `json:"setup_required"`
	Authenticated bool              `json:"authenticated"`
	Account       *accountJSON      `json:"account,omitempty"`
	ExpiresAt     string            `json:"expires_at,omitempty"`
	SecondFactor  *secondFactorJSON `json:"second_factor,omitempty"`
	// PublicOrigin lets the sign-in page notice that it was opened under
	// another address, where passkeys do not work.
	PublicOrigin string `json:"public_origin"`
}

func (h *handler) status(w http.ResponseWriter, r *http.Request) {
	setup, err := h.s.SetupRequired(r.Context())
	if err != nil {
		h.internal(w, r, err)
		return
	}
	out := statusJSON{SetupRequired: setup, PublicOrigin: h.s.origin}
	sess, err := h.s.findSession(r)
	switch {
	case errors.Is(err, access.ErrUnauthenticated):
	case err != nil:
		h.internal(w, r, err)
		return
	default:
		acc, err := h.s.Account(r.Context(), sess.AccountID)
		if err != nil {
			h.internal(w, r, err)
			return
		}
		f, err := h.s.Factors(r.Context(), sess.AccountID)
		if err != nil {
			h.internal(w, r, err)
			return
		}
		out.Authenticated = true
		out.Account = &accountJSON{ID: acc.ID, DisplayName: acc.DisplayName, Factors: &factorsJSON{Passkeys: f.Passkeys, TOTP: f.TOTP}, Member: acc.MemberID != "", Kind: acc.Kind}
		out.ExpiresAt = formatTime(sess.ExpiresAt)
		sf := secondFactorStatus(sess.factors)
		out.SecondFactor = &sf
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) setupBegin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code        string `json:"code"`
		DisplayName string `json:"display_name"`
	}
	if !decode(w, r, &in) {
		return
	}
	b, err := h.s.SetupBegin(r.Context(), in.Code, in.DisplayName)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

type finishJSON struct {
	Ceremony   string          `json:"ceremony"`
	Credential json.RawMessage `json:"credential"`
}

func (h *handler) setupFinish(w http.ResponseWriter, r *http.Request) {
	var in finishJSON
	if !decode(w, r, &in) {
		return
	}
	res, err := h.s.SetupFinish(r.Context(), in.Ceremony, in.Credential)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.signedIn(w, res)
}

func (h *handler) loginBegin(w http.ResponseWriter, r *http.Request) {
	if !decode(w, r, &struct{}{}) {
		return
	}
	b, err := h.s.LoginBegin(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (h *handler) loginFinish(w http.ResponseWriter, r *http.Request) {
	var in struct {
		finishJSON
		// Remember asks for a device session ("stay signed in on this
		// device").
		Remember bool `json:"remember"`
	}
	if !decode(w, r, &in) {
		return
	}
	prev, _ := singleCookie(r, sessionCookie)
	res, err := h.s.LoginFinish(r.Context(), in.Ceremony, in.Credential,
		LoginOptions{Remember: in.Remember, UserAgent: r.UserAgent(), PreviousToken: prev})
	if err != nil {
		if errors.Is(err, ErrCeremony) || errors.Is(err, ErrVerification) {
			// One answer for every failure: the client learns nothing
			// about which credentials exist.
			writeError(w, http.StatusUnauthorized, "login_failed", nil)
			return
		}
		h.fail(w, r, err)
		return
	}
	h.signedIn(w, res)
}

type signedInJSON struct {
	Account   accountJSON `json:"account"`
	ExpiresAt string      `json:"expires_at"`
}

func (h *handler) signedIn(w http.ResponseWriter, res SignIn) {
	http.SetCookie(w, h.s.cookie(res.Token, res.Session.cookieExpires()))
	writeJSON(w, http.StatusOK, signedInJSON{
		Account:   accountJSON{ID: res.Account.ID, DisplayName: res.Account.DisplayName, Member: res.Account.MemberID != "", Kind: res.Account.Kind},
		ExpiresAt: formatTime(res.Session.ExpiresAt),
	})
}

// current returns the session of r or writes 401/500, and 403
// second_factor_required for a session that may only set up a factor
// (see currentSetup). A session of a guest is 401.
func (h *handler) current(w http.ResponseWriter, r *http.Request) (Session, bool) {
	return h.unrestricted(w, r, h.currentSetup)
}

// currentGuest is current that accepts a session of a guest as well. Only
// the handlers of GuestRoutes call it.
func (h *handler) currentGuest(w http.ResponseWriter, r *http.Request) (Session, bool) {
	return h.unrestricted(w, r, h.currentGuestSetup)
}

func (h *handler) unrestricted(w http.ResponseWriter, r *http.Request, find func(http.ResponseWriter, *http.Request) (Session, bool)) (Session, bool) {
	sess, ok := find(w, r)
	if ok && sess.factors.restricted() {
		writeError(w, http.StatusForbidden, "second_factor_required", nil)
		return Session{}, false
	}
	return sess, ok
}

func (h *handler) logout(w http.ResponseWriter, r *http.Request) {
	if !decode(w, r, &struct{}{}) {
		return
	}
	sess, ok := h.currentGuestSetup(w, r)
	if !ok {
		return
	}
	if err := h.s.Logout(r.Context(), sess); err != nil {
		h.internal(w, r, err)
		return
	}
	http.SetCookie(w, h.s.clearCookie())
	writeJSON(w, http.StatusOK, struct{}{})
}

func (h *handler) logoutAll(w http.ResponseWriter, r *http.Request) {
	if !decode(w, r, &struct{}{}) {
		return
	}
	sess, ok := h.currentGuestSetup(w, r)
	if !ok {
		return
	}
	if _, err := h.s.LogoutAll(r.Context(), sess.AccountID); err != nil {
		h.internal(w, r, err)
		return
	}
	http.SetCookie(w, h.s.clearCookie())
	writeJSON(w, http.StatusOK, struct{}{})
}

type sessionJSON struct {
	ID         string `json:"id"`
	CreatedAt  string `json:"created_at"`
	LastSeenAt string `json:"last_seen_at"`
	Current    bool   `json:"current"`
	// DeviceName is "" for an unknown device and for a normal session.
	DeviceName string `json:"device_name"`
	Remember   bool   `json:"remember"`
	// ExpiresAt is when the session ends without further activity.
	ExpiresAt string `json:"expires_at"`
}

func (h *handler) sessions(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.currentGuest(w, r)
	if !ok {
		return
	}
	list, err := h.s.ListSessions(r.Context(), sess.AccountID)
	if err != nil {
		h.internal(w, r, err)
		return
	}
	out := struct {
		Sessions []sessionJSON `json:"sessions"`
	}{Sessions: make([]sessionJSON, 0, len(list))}
	for _, s := range list {
		out.Sessions = append(out.Sessions, sessionJSON{
			ID:         s.ID,
			CreatedAt:  formatTime(s.CreatedAt),
			LastSeenAt: formatTime(s.LastSeenAt),
			Current:    s.ID == sess.ID,
			DeviceName: s.DeviceName,
			Remember:   s.Remember,
			ExpiresAt:  formatTime(s.End()),
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) revoke(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.currentGuest(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if err := h.s.RevokeSession(r.Context(), sess.AccountID, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", nil)
			return
		}
		h.internal(w, r, err)
		return
	}
	if id == sess.ID {
		http.SetCookie(w, h.s.clearCookie())
	}
	writeJSON(w, http.StatusOK, struct{}{})
}

// fail answers a service error.
func (h *handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var verr *ValidationError
	switch {
	case errors.As(err, &verr):
		writeError(w, http.StatusBadRequest, "invalid", verr.Fields)
	case errors.Is(err, ErrSetupDone):
		writeError(w, http.StatusConflict, "setup_done", nil)
	case errors.Is(err, ErrInvalidCode):
		writeError(w, http.StatusUnauthorized, "invalid_code", nil)
	case errors.Is(err, ErrCeremony):
		writeError(w, http.StatusUnauthorized, "ceremony_expired", nil)
	case errors.Is(err, ErrVerification):
		writeError(w, http.StatusUnauthorized, "verification_failed", nil)
	case errors.Is(err, ErrBusy):
		w.Header().Set("Retry-After", strconv.Itoa(int(ceremonyTTL/time.Second)))
		writeError(w, http.StatusServiceUnavailable, "busy", nil)
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", nil)
	case errors.Is(err, ErrReauthRequired):
		writeError(w, http.StatusForbidden, "reauth_required", nil)
	case errors.Is(err, ErrLastPasskey):
		writeError(w, http.StatusConflict, "last_passkey", nil)
	case errors.Is(err, ErrTooManyPasskeys):
		writeError(w, http.StatusConflict, "too_many_passkeys", nil)
	case errors.Is(err, ErrPasskeyExists):
		writeError(w, http.StatusConflict, "passkey_exists", nil)
	case errors.Is(err, ErrTOTPExists):
		writeError(w, http.StatusConflict, "totp_exists", nil)
	case errors.Is(err, ErrNoTOTP):
		writeError(w, http.StatusConflict, "no_totp", nil)
	case errors.Is(err, ErrNoPasskey):
		writeError(w, http.StatusConflict, "no_passkey", nil)
	case errors.Is(err, ErrTOTPInvalid):
		writeError(w, http.StatusUnauthorized, "totp_invalid", nil)
	case errors.Is(err, ErrTOTPReplay):
		writeError(w, http.StatusUnauthorized, "totp_replay", nil)
	case errors.Is(err, ErrTOTPLocked):
		w.Header().Set("Retry-After", strconv.Itoa(int(totpLockDuration/time.Second)))
		writeError(w, http.StatusTooManyRequests, "totp_locked", nil)
	case errors.Is(err, ErrInvalidToken):
		writeError(w, http.StatusUnauthorized, "invalid_token", nil)
	case errors.Is(err, ErrInviteRightsChanged):
		writeError(w, http.StatusConflict, "invite_rights_changed", nil)
	case errors.Is(err, ErrSessionEnded):
		writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
	case errors.Is(err, ErrLastFactor):
		writeError(w, http.StatusConflict, "last_factor", nil)
	case errors.Is(err, ErrLastSignIn):
		writeError(w, http.StatusConflict, "last_sign_in", nil)
	case errors.Is(err, ErrExternalInUse):
		writeError(w, http.StatusConflict, "external_in_use", nil)
	case errors.Is(err, ErrExternalExists):
		writeError(w, http.StatusConflict, "external_exists", nil)
	case errors.Is(err, ErrProviderUnavailable):
		writeError(w, http.StatusBadGateway, "provider_unavailable", nil)
	case errors.Is(err, ErrGuestsDisabled):
		writeError(w, http.StatusConflict, "guests_disabled", nil)
	case errors.Is(err, ErrGuestLimit):
		writeError(w, http.StatusConflict, "limit", nil)
	default:
		h.internal(w, r, err)
	}
}

// internal logs err (which never holds tokens, codes or challenges) and
// answers 500.
func (h *handler) internal(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "auth api: request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	writeError(w, http.StatusInternalServerError, "internal", nil)
}

// decode reads at most maxBody bytes holding exactly one JSON object into
// v and rejects unknown fields. An empty body counts as {}. On failure it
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
