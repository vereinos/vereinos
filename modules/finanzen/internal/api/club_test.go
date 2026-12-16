package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/fakecore"
)

// TestClubNameOnPrintouts (K-S2): every page to print and GET /api/me
// carry the name of the club from the core; a core without the route
// (404) or one that fails gives pages without the line and clubName "",
// all answers 200. The name never reaches the log.
func TestClubNameOnPrintouts(t *testing.T) {
	const line = `<p class="club">` + fakecore.ClubName + `</p>`
	for _, tc := range []struct {
		name string
		set  func(*fakecore.Core)
		want string
	}{
		{"core with the route", func(*fakecore.Core) {}, fakecore.ClubName},
		{"older core", func(c *fakecore.Core) { c.SetClubRoute(false) }, ""},
		{"core fails", func(c *fakecore.Core) { c.SetClubAnswer(http.StatusInternalServerError, "") }, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newAuditBooks(t)
			tc.set(b.core)
			pruefer := b.signIn("sub-pruefer", RightRead, RightAudit)
			pruefer2 := b.signIn("sub-pruefer-2", RightRead, RightAudit)
			w := b.do(pruefer, "POST", "/api/years/2025/audit/drafts", draftBody(b.auditPage(pruefer).FactsSHA256))
			mustStatus(t, w, http.StatusCreated)
			draft := decodeBody[struct {
				ID string `json:"id"`
			}](t, w).ID
			counts := decodeBody[countsView](t, b.do(b.kasse, "GET", "/api/accounts/"+b.cash.ID+"/counts?year=2025", nil)).Counts
			if len(counts) != 1 {
				t.Fatalf("%d counts", len(counts))
			}

			pages := []struct {
				cookie *http.Cookie
				path   string
			}{
				{pruefer, "/api/audit-drafts/" + draft + "/report"},
				{b.kasse, "/api/years/2025/report"},
				{b.kasse, "/api/years/2025/overview.html"},
				{b.kasse, "/api/accounts/" + b.cash.ID + "/counts/" + counts[0].ID + "/report"},
			}
			check := func(cookie *http.Cookie, path string) {
				t.Helper()
				w := b.do(cookie, "GET", path, nil)
				mustStatus(t, w, http.StatusOK)
				s := w.Body.String()
				if tc.want == "" {
					if strings.Contains(s, `class="club"`) {
						t.Errorf("%s has a club line", path)
					}
					return
				}
				if i := strings.Index(s, "<header>\n"+line+"\n"); i < 0 || strings.Count(s, line) != 1 || strings.Index(s, "<h1>") < i {
					t.Errorf("%s lacks the club line above the heading", path)
				}
			}
			for _, p := range pages {
				check(p.cookie, p.path)
			}
			for _, c := range []*http.Cookie{pruefer, pruefer2} {
				name := map[*http.Cookie]string{pruefer: "Erika Muster", pruefer2: "Max Beispiel"}[c]
				mustStatus(t, b.do(c, "POST", "/api/audit-drafts/"+draft+"/sign", map[string]any{"confirm": true, "display_name": name}), http.StatusOK)
			}
			check(b.kasse, "/api/years/2025/audit/report")

			w = b.do(b.kasse, "GET", "/api/me", nil)
			mustStatus(t, w, http.StatusOK)
			if got := decodeBody[map[string]any](t, w)["clubName"]; got != tc.want {
				t.Fatalf("clubName %q, want %q", got, tc.want)
			}
			if strings.Contains(b.logs.String(), "Musterstadt") {
				t.Fatalf("log holds the name:\n%s", b.logs.String())
			}
		})
	}
}

// TestClubNameSubCash: GET /api/me of a sub cash box has clubName too.
func TestClubNameSubCash(t *testing.T) {
	b := newSubCash(t)
	me := decodeBody[map[string]any](t, b.do(b.teil, "GET", "/api/me", nil))
	if me["clubName"] != fakecore.ClubName || me["sub_cash"] == nil {
		t.Fatalf("me %v", me)
	}
}
