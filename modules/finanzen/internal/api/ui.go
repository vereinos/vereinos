package api

import (
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/printout"
	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/webui"
)

// uiCSP is the policy of the shell with the style of the printouts,
// which the UI opens as blob: URL (they keep the policy of the shell).
func uiCSP(corePublicURL string) string {
	return webui.CSP(origin(corePublicURL), printout.StyleSource)
}

// origin is scheme://host of a URL, or "" when there is none.
func origin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// meRights open GET /api/me besides finanzen.teilkasse (partialAllow):
// every right but finanzen.pruefen, which never comes without lesen.
var meRights = []string{RightRead, RightBook, RightConfirm, RightClose, RightSetup}

// me is GET /api/me: the rights of the session, where the UI loads the
// top bar from, today in Europe/Berlin and clubName, the name of the club
// for the printouts ("" when the core gives none), and four_eyes, the
// switch of settings: a sub cash box alone may not read the settings but
// must know it in the reversal dialog, and approval_notice, whether a
// waiting approval reaches notify_role. No name of a person, no subject,
// nothing of the books: it also answers a session with a right of
// meRights but without finanzen.lesen, so the UI can tell it which right
// it lacks (MissingReadPage). With finanzen.teilkasse also sub_cash, the
// accounts of its sub cash boxes; when the core does not tell the roles,
// sub_cash is missing and the answer stays 200.
func (s *server) me(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	rights := sess.Rights
	if rights == nil {
		rights = []string{}
	}
	type subCash struct {
		AccountIDs []string `json:"account_ids"`
	}
	view := struct {
		Rights   []string `json:"rights"`
		CoreURL  string   `json:"coreUrl"`
		Today    string   `json:"today"`
		ClubName string   `json:"clubName"`
		FourEyes bool     `json:"four_eyes"`
		// ApprovalNotice is whether notify_role can be told of an
		// approval (approvalnotice.Notice.Reaches); the UI says "tell
		// them" otherwise.
		ApprovalNotice bool     `json:"approval_notice"`
		SubCash        *subCash `json:"sub_cash,omitempty"`
	}{Rights: rights, CoreURL: s.CorePublicURL, Today: s.Store.Today().Format(time.DateOnly), ClubName: s.clubName(r.Context()),
		ApprovalNotice: s.approvals.Reaches()}
	st, err := s.Store.Settings(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	view.FourEyes = st.FourEyes
	if sess.Has(RightSubCash) {
		sc, err := s.subCashScope(r.Context(), sess)
		switch {
		case errors.Is(err, errCoreUnavailable):
			s.log.WarnContext(r.Context(), "core unavailable", "route", r.Pattern)
		case err != nil:
			s.fail(w, r, err)
			return
		default:
			view.SubCash = &subCash{AccountIDs: sc.ids()}
		}
	}
	writeJSON(w, http.StatusOK, view)
}
