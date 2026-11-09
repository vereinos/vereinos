package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/clubexport"
	"codeberg.org/oerm/vereinos/core/internal/desk"
	"codeberg.org/oerm/vereinos/core/internal/members"
	"codeberg.org/oerm/vereinos/core/internal/store/storetest"
)

// The export through the real handler: the download with the fresh
// session of the set-up, the wizard state on the desk of whoever saved it
// and the purge of old states.
func TestClubExportWiring(t *testing.T) {
	ctx := context.Background()
	c, h, code := newWiredCore(t, storetest.New(t))
	admin := newBrowser(t, h)
	admin.setup(code)
	klaus, _, _ := invited(t, h, admin, "Klaus")
	admin.want(admin.do("POST", members.Prefix, map[string]string{"given_name": "Erika", "family_name": "Muster", "joined_on": "2021-02-03"}), http.StatusCreated)

	req := httptest.NewRequest("GET", clubexport.Prefix+"/members?format=csv&columns=family_name,given_name&sep=%3B", nil)
	req.AddCookie(&http.Cookie{Name: admin.cookie.Name, Value: admin.cookie.Value})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Muster;Erika\r\n") || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("download: %d %q %v", rec.Code, rec.Body, rec.Header())
	}
	klaus.want(klaus.do("GET", clubexport.Prefix+"/wizard", nil), http.StatusForbidden)
	// An account without rights may list and download the club events.
	kinds, _ := klaus.want(klaus.do("GET", clubexport.Prefix+"/kinds", nil), http.StatusOK).body["kinds"].([]any)
	if len(kinds) != 1 || kinds[0].(map[string]any)["key"] != clubexport.KindCalendar {
		t.Fatalf("kinds of klaus: %v", kinds)
	}
	ics := httptest.NewRequest("GET", clubexport.Prefix+"/calendar?format=ics&columns=title,start,end", nil)
	ics.AddCookie(&http.Cookie{Name: admin.cookie.Name, Value: admin.cookie.Value})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, ics)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), "BEGIN:VCALENDAR\r\n") {
		t.Fatalf("calendar: %d %q", rec.Code, rec.Body)
	}

	exportCard := func() []map[string]any {
		t.Helper()
		var out []map[string]any
		for _, w := range wizards(t, admin.want(admin.do("GET", desk.Prefix, nil), http.StatusOK)) {
			if w["source"] == clubexport.DeskSourceKey {
				out = append(out, w)
			}
		}
		return out
	}
	if got := exportCard(); len(got) != 0 {
		t.Fatalf("card without state: %v", got)
	}
	state := map[string]any{"kind": "members", "step": 1, "columns": []string{"given_name"}, "status": "active", "format": "csv", "sep": ";"}
	admin.want(admin.do("PUT", clubexport.Prefix+"/wizard", state), http.StatusOK)
	got := exportCard()
	if len(got) != 1 || got[0]["url"] != clubexport.PagePath {
		t.Fatalf("card: %v", got)
	}
	if step, _ := got[0]["step"].(map[string]any); step["done"] != float64(1) || step["total"] != float64(3) {
		t.Fatalf("card step: %v", got[0])
	}
	admin.want(admin.do("DELETE", clubexport.Prefix+"/wizard", nil), http.StatusNoContent)
	if got := exportCard(); len(got) != 0 {
		t.Fatalf("card after delete: %v", got)
	}

	// The purge deletes states older than 90 days.
	admin.want(admin.do("PUT", clubexport.Prefix+"/wizard", state), http.StatusOK)
	old := time.Now().Add(-clubexport.WizardTTL - time.Hour).UTC().Format(time.RFC3339)
	if _, err := c.st.DB().ExecContext(ctx, `UPDATE export_wizard SET updated_at = ?`, old); err != nil {
		t.Fatal(err)
	}
	if err := clubExportPurgeJob(c).run(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := c.st.DB().QueryRowContext(ctx, `SELECT count(*) FROM export_wizard`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d states after the purge (%v)", n, err)
	}
}
