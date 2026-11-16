package auth

import "net/http"

type cliCodeJSON struct {
	Code      string `json:"code"`
	ExpiresAt string `json:"expires_at"`
}

// cliCode issues a sign-in code for the CLI to a fresh browser session.
func (h *handler) cliCode(w http.ResponseWriter, r *http.Request) {
	if !decode(w, r, &struct{}{}) {
		return
	}
	sess, ok := h.current(w, r)
	if !ok {
		return
	}
	c, err := h.s.IssueCLICode(r.Context(), sess)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, cliCodeJSON{Code: c.Code, ExpiresAt: formatTime(c.ExpiresAt)})
}

type cliLoginJSON struct {
	Token     string      `json:"token"`
	ExpiresAt string      `json:"expires_at"`
	Account   accountJSON `json:"account"`
}

// cliLogin redeems a code and answers with the session token instead of a
// cookie: the CLI keeps it itself and sends it as Bearer.
func (h *handler) cliLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}
	if !decode(w, r, &in) {
		return
	}
	res, err := h.s.CLILogin(r.Context(), in.Code)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, cliLoginJSON{
		Token:     res.Token,
		ExpiresAt: formatTime(res.Session.ExpiresAt),
		Account:   accountJSON{ID: res.Account.ID, DisplayName: res.Account.DisplayName, Member: res.Account.MemberID != ""},
	})
}
