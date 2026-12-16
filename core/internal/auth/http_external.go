package auth

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/vereinos/vereinos/core/internal/access"
)

// routeExternal adds the routes of the external sign-in under Prefix.
func (h *handler) routeExternal() {
	h.mux.HandleFunc("GET "+Prefix+"/external/providers", h.externalProviders)
	h.mux.HandleFunc("POST "+Prefix+"/external/begin", h.externalBegin)
	h.mux.HandleFunc("GET "+ExternalCallbackPath, h.externalCallback)
	h.mux.HandleFunc("POST "+Prefix+"/external/second/begin", h.secondBegin)
	h.mux.HandleFunc("POST "+Prefix+"/external/second/finish", h.secondFinish)
	h.mux.HandleFunc("GET "+Prefix+"/external/identities", h.externalIdentities)
	h.mux.HandleFunc("DELETE "+Prefix+"/external/identities/{provider}", h.externalUnlink)
}

// externalProviders lists the enabled providers as a JSON array; it needs
// no session.
func (h *handler) externalProviders(w http.ResponseWriter, r *http.Request) {
	list, err := h.s.ExternalProviders(r.Context())
	if err != nil {
		h.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *handler) externalBegin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Provider    string `json:"provider"`
		Purpose     string `json:"purpose"`
		InviteToken string `json:"invite_token"`
		DisplayName string `json:"display_name"`
	}
	if !decode(w, r, &in) {
		return
	}
	var sess *Session
	if in.Purpose == PurposeLink {
		cur, ok := h.current(w, r)
		if !ok {
			return
		}
		sess = &cur
	}
	start, err := h.s.ExternalBegin(r.Context(), ExternalBeginInput{Provider: in.Provider, Purpose: in.Purpose, InviteToken: in.InviteToken, DisplayName: in.DisplayName}, sess)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	http.SetCookie(w, h.s.bindCookie(start.Bind))
	writeJSON(w, http.StatusOK, struct {
		URL string `json:"url"`
	}{start.URL})
}

// externalCallback is where the provider sends the browser back. It
// always answers with a redirect to a fixed path of the web UI.
func (h *handler) externalCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	bind, _ := singleCookie(r, bindCookieName)
	res := h.s.ExternalCallback(r.Context(), q.Get("state"), q.Get("code"), q.Get("error"), bind)
	http.SetCookie(w, h.s.clearBindCookie())
	if res.SignIn != nil {
		http.SetCookie(w, h.s.cookie(res.SignIn.Token, res.SignIn.Session.ExpiresAt))
	}
	w.Header().Set("Location", res.Path)
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(http.StatusSeeOther)
}

func (h *handler) secondBegin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Ceremony string `json:"ceremony"`
	}
	if !decode(w, r, &in) {
		return
	}
	step, err := h.s.SecondBegin(r.Context(), in.Ceremony)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, step)
}

func (h *handler) secondFinish(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Ceremony   string          `json:"ceremony"`
		Credential json.RawMessage `json:"credential"`
		Code       string          `json:"code"`
	}
	if !decode(w, r, &in) {
		return
	}
	res, err := h.s.SecondFinish(r.Context(), in.Ceremony, in.Credential, in.Code)
	if err != nil {
		if errors.Is(err, ErrCeremony) || errors.Is(err, ErrVerification) {
			writeError(w, http.StatusUnauthorized, "login_failed", nil)
			return
		}
		h.fail(w, r, err)
		return
	}
	h.signedIn(w, res)
}

type identityJSON struct {
	Provider   string  `json:"provider"`
	Name       string  `json:"name"`
	CreatedAt  string  `json:"created_at"`
	LastUsedAt *string `json:"last_used_at"`
}

func (h *handler) externalIdentities(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.current(w, r)
	if !ok {
		return
	}
	list, err := h.s.ExternalIdentities(r.Context(), sess.AccountID)
	if err != nil {
		h.internal(w, r, err)
		return
	}
	out := struct {
		Identities []identityJSON `json:"identities"`
	}{Identities: make([]identityJSON, 0, len(list))}
	for _, e := range list {
		ij := identityJSON{Provider: e.Provider, Name: e.Name, CreatedAt: formatTime(e.CreatedAt)}
		if !e.LastUsedAt.IsZero() {
			used := formatTime(e.LastUsedAt)
			ij.LastUsedAt = &used
		}
		out.Identities = append(out.Identities, ij)
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) externalUnlink(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.current(w, r)
	if !ok {
		return
	}
	if err := h.s.Unlink(r.Context(), sess, r.PathValue("provider")); err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct{}{})
}

// currentSetup returns the session of r like current, but also a session
// that is restricted to setting up a second factor. Only signing out and
// adding a passkey or the authenticator app use it.
func (h *handler) currentSetup(w http.ResponseWriter, r *http.Request) (Session, bool) {
	return h.session(w, r, regularOnly)
}

// currentGuestSetup is currentSetup that accepts a session of a guest as
// well; only signing out and adding a passkey use it (GuestRoutes).
func (h *handler) currentGuestSetup(w http.ResponseWriter, r *http.Request) (Session, bool) {
	return h.session(w, r, withGuests)
}

func (h *handler) session(w http.ResponseWriter, r *http.Request, scope sessionScope) (Session, bool) {
	sess, err := h.s.findSessionScope(r, scope)
	switch {
	case errors.Is(err, access.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
		return Session{}, false
	case err != nil:
		h.internal(w, r, err)
		return Session{}, false
	}
	return sess, true
}
