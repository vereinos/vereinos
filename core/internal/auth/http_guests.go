package auth

import "net/http"

type guestPeekJSON struct {
	Kind  string `json:"kind"`
	Club  string `json:"club"`
	Host  string `json:"host"`
	Guest string `json:"guest,omitempty"`
	// InApp: the browser is built into a messenger, so the page offers
	// "open in the browser" first.
	InApp bool `json:"in_app"`
}

// guestPeek answers POST guest-link/peek {token}: what the link is, without
// using it up. Every invalid link is 401 invalid_token.
func (h *handler) guestPeek(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	if !decode(w, r, &in) {
		return
	}
	info, err := h.s.PeekGuestLink(r.Context(), in.Token)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, guestPeekJSON{Kind: info.Kind, Club: info.Club, Host: info.Host, Guest: info.Guest, InApp: inAppBrowser(r.UserAgent())})
}

// guestAccept answers POST guest-link/accept {token, display_name}: it
// redeems the link, ends a session that came along and signs the guest in
// on this device (AcceptGuestLink).
func (h *handler) guestAccept(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token       string `json:"token"`
		DisplayName string `json:"display_name"`
	}
	if !decode(w, r, &in) {
		return
	}
	prev, _ := singleCookie(r, sessionCookie)
	res, err := h.s.AcceptGuestLink(r.Context(), in.Token, in.DisplayName, r.UserAgent(), prev)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.signedIn(w, res)
}
