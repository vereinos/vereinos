package api

import (
	"net/http"
	"net/url"
	"time"

	"codeberg.org/oerm/vereinos/modules/finanzen/internal/session"
)

// origin is scheme://host of a URL, or "" when there is none.
func origin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// me is GET /api/me: the rights of the session, where the UI loads the
// top bar from and today in Europe/Berlin. No name, no subject, no
// account.
func (s *server) me(w http.ResponseWriter, _ *http.Request, sess *session.Session) {
	rights := sess.Rights
	if rights == nil {
		rights = []string{}
	}
	writeJSON(w, http.StatusOK, struct {
		Rights  []string `json:"rights"`
		CoreURL string   `json:"coreUrl"`
		Today   string   `json:"today"`
	}{rights, s.CorePublicURL, s.Store.Today().Format(time.DateOnly)})
}
