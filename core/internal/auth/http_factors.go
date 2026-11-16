package auth

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
)

type passkeyJSON struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	CreatedAt  string  `json:"created_at"`
	LastUsedAt *string `json:"last_used_at"`
	Synced     bool    `json:"synced"`
}

func (h *handler) passkeys(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.currentGuest(w, r)
	if !ok {
		return
	}
	list, err := h.s.ListPasskeys(r.Context(), sess.AccountID)
	if err != nil {
		h.internal(w, r, err)
		return
	}
	out := struct {
		Passkeys []passkeyJSON `json:"passkeys"`
	}{Passkeys: make([]passkeyJSON, 0, len(list))}
	for _, p := range list {
		pj := passkeyJSON{
			ID:        base64.RawURLEncoding.EncodeToString(p.ID),
			Name:      p.Name,
			CreatedAt: formatTime(p.CreatedAt),
			Synced:    p.Synced,
		}
		if !p.LastUsedAt.IsZero() {
			used := formatTime(p.LastUsedAt)
			pj.LastUsedAt = &used
		}
		out.Passkeys = append(out.Passkeys, pj)
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handler) passkeyBegin(w http.ResponseWriter, r *http.Request) {
	if !decode(w, r, &struct{}{}) {
		return
	}
	sess, ok := h.currentGuestSetup(w, r)
	if !ok {
		return
	}
	b, err := h.s.AddPasskeyBegin(r.Context(), sess)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

type namedFinishJSON struct {
	Ceremony   string          `json:"ceremony"`
	Credential json.RawMessage `json:"credential"`
	Name       string          `json:"name"`
}

func (h *handler) passkeyFinish(w http.ResponseWriter, r *http.Request) {
	var in namedFinishJSON
	if !decode(w, r, &in) {
		return
	}
	sess, ok := h.currentGuestSetup(w, r)
	if !ok {
		return
	}
	if err := h.s.AddPasskeyFinish(r.Context(), sess, in.Ceremony, in.Credential, in.Name); err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct{}{})
}

// passkeyID decodes the {id} path value; an invalid one is not found.
func passkeyID(r *http.Request) ([]byte, bool) {
	id, err := base64.RawURLEncoding.DecodeString(r.PathValue("id"))
	return id, err == nil && len(id) > 0
}

func (h *handler) passkeyRename(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name *string `json:"name"`
	}
	if !decode(w, r, &in) {
		return
	}
	sess, ok := h.currentGuest(w, r)
	if !ok {
		return
	}
	if in.Name == nil {
		writeError(w, http.StatusBadRequest, "invalid", map[string]string{"name": "required"})
		return
	}
	id, ok := passkeyID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", nil)
		return
	}
	if err := h.s.RenamePasskey(r.Context(), sess.AccountID, id, *in.Name); err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct{}{})
}

func (h *handler) passkeyRemove(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.currentGuest(w, r)
	if !ok {
		return
	}
	id, ok := passkeyID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", nil)
		return
	}
	if err := h.s.RemovePasskey(r.Context(), sess, id); err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct{}{})
}

type totpBeginJSON struct {
	Ceremony string `json:"ceremony"`
	Secret   string `json:"secret"`
	URI      string `json:"uri"`
	QR       QR     `json:"qr"`
}

func (h *handler) totpBegin(w http.ResponseWriter, r *http.Request) {
	if !decode(w, r, &struct{}{}) {
		return
	}
	sess, ok := h.currentSetup(w, r)
	if !ok {
		return
	}
	setup, err := h.s.TOTPBegin(r.Context(), sess)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, totpBeginJSON{Ceremony: setup.Ceremony, Secret: setup.Secret, URI: setup.URI, QR: setup.QR})
}

type codeJSON struct {
	Ceremony string `json:"ceremony"`
	Code     string `json:"code"`
}

func (h *handler) totpFinish(w http.ResponseWriter, r *http.Request) {
	var in codeJSON
	if !decode(w, r, &in) {
		return
	}
	sess, ok := h.currentSetup(w, r)
	if !ok {
		return
	}
	if err := h.s.TOTPFinish(r.Context(), sess, in.Ceremony, in.Code); err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct{}{})
}

func (h *handler) totpRemove(w http.ResponseWriter, r *http.Request) {
	sess, ok := h.current(w, r)
	if !ok {
		return
	}
	if err := h.s.RemoveTOTP(r.Context(), sess); err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct{}{})
}

func (h *handler) reauthBegin(w http.ResponseWriter, r *http.Request) {
	if !decode(w, r, &struct{}{}) {
		return
	}
	sess, ok := h.currentGuest(w, r)
	if !ok {
		return
	}
	b, err := h.s.ReauthBegin(r.Context(), sess)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (h *handler) reauthFinish(w http.ResponseWriter, r *http.Request) {
	var in finishJSON
	if !decode(w, r, &in) {
		return
	}
	sess, ok := h.currentGuest(w, r)
	if !ok {
		return
	}
	if err := h.s.ReauthFinish(r.Context(), sess, in.Ceremony, in.Credential); err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct{}{})
}

func (h *handler) reauthTOTP(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}
	if !decode(w, r, &in) {
		return
	}
	sess, ok := h.current(w, r)
	if !ok {
		return
	}
	if err := h.s.ReauthTOTP(r.Context(), sess, in.Code); err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct{}{})
}

func (h *handler) recoverBegin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	if !decode(w, r, &in) {
		return
	}
	b, err := h.s.RecoverBegin(r.Context(), in.Token)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (h *handler) recoverFinish(w http.ResponseWriter, r *http.Request) {
	var in namedFinishJSON
	if !decode(w, r, &in) {
		return
	}
	res, err := h.s.RecoverFinish(r.Context(), in.Ceremony, in.Credential, in.Name)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.signedIn(w, res)
}

func (h *handler) inviteBegin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token       string `json:"token"`
		DisplayName string `json:"display_name"`
	}
	if !decode(w, r, &in) {
		return
	}
	b, err := h.s.InviteBegin(r.Context(), in.Token, in.DisplayName)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (h *handler) inviteFinish(w http.ResponseWriter, r *http.Request) {
	var in finishJSON
	if !decode(w, r, &in) {
		return
	}
	res, err := h.s.InviteFinish(r.Context(), in.Ceremony, in.Credential)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.signedIn(w, res)
}
