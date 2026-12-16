package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/calendar"
	"github.com/vereinos/vereinos/core/internal/config"
	"github.com/vereinos/vereinos/core/internal/desk"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// modulePut puts an event as module id with secret, as a module does from
// its container: no Origin, no cookie.
func modulePut(t *testing.T, h http.Handler, id, secret, key string, body map[string]any) int {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("PUT", calendar.EventsPath+"/"+key, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(id, secret)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

// Through the real handler with real auth, roles and OIDC: a registered
// module puts an event for a role; the account that may see the module
// finds it in the calendar, on today's desk and in its feed, which works
// without a session and stops with the account.
func TestCalendarWiring(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	m := imkereiManifest()
	m.Name = map[string]string{"de": "Imkerei", "en": "Beekeeping"}
	m.Permissions = []string{manifest.CalendarWrite}
	m.Provides.Calendar = &manifest.CalendarSource{Name: map[string]string{"de": "Imkertermine", "en": "Beekeeping dates"}}
	secret, err := oidc.SetClient(ctx, st, log, cliActor, m, []string{wiredRedirect}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	c, h, code := newWiredCore(t, st)
	t.Cleanup(c.ingress.Close)
	admin := newBrowser(t, h)
	adminID := admin.setup(code)
	klaus, klausID, _ := invited(t, h, admin, "Klaus")
	erika, _, _ := invited(t, h, admin, "Erika")
	by := audit.Actor{Type: audit.ActorUser, ID: adminID}
	if _, err := c.roles.CreateRole(ctx, by, "imker", "Imker", []access.Right{"imkerei.staende.lesen"}); err != nil {
		t.Fatal(err)
	}
	if err := c.roles.AssignAs(ctx, by, klausID, "imker"); err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	start := now.Truncate(time.Hour).Add(time.Hour)
	body := map[string]any{
		"to": map[string]any{"all": true}, "title": map[string]any{"de": "Völker durchsehen", "en": "Hive check"},
		"start": start.Format(time.RFC3339), "end": start.Add(time.Hour).Format(time.RFC3339),
	}
	if status := modulePut(t, h, "imkerei", secret, "stand-3", body); status != http.StatusOK {
		t.Fatalf("put: %d", status)
	}
	if status := modulePut(t, h, "imkerei", "falsch", "stand-3", body); status != http.StatusUnauthorized {
		t.Fatalf("wrong secret: %d", status)
	}
	// A browser session is no module credential.
	klaus.want(klaus.do("PUT", calendar.EventsPath+"/x", body), http.StatusUnauthorized)

	q := "?from=" + now.AddDate(0, 0, -1).Format("2006-01-02") + "&to=" + now.AddDate(0, 0, 2).Format("2006-01-02") + "&tz=UTC"
	r := klaus.want(klaus.do("GET", calendar.Prefix+q, nil), http.StatusOK)
	if ev, _ := r.body["events"].([]any); len(ev) != 1 || r.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("klaus calendar: %v", r.body)
	}
	if ev, _ := erika.want(erika.do("GET", calendar.Prefix+q, nil), http.StatusOK).body["events"].([]any); len(ev) != 0 {
		t.Fatalf("erika sees %v", ev)
	}
	// An all-day event today is on the desk, leading to the day.
	day := map[string]any{"to": map[string]any{"role": "imker"}, "title": map[string]any{"de": "Schleudertag"}, "allDay": true,
		"startDate": now.Format("2006-01-02"), "endDate": now.AddDate(0, 0, 1).Format("2006-01-02")}
	if status := modulePut(t, h, "imkerei", secret, "schleudern", day); status != http.StatusOK {
		t.Fatalf("put all-day: %d", status)
	}
	d := klaus.want(klaus.do("GET", desk.Prefix+"?tz=UTC", nil), http.StatusOK)
	secs, _ := d.body["sections"].(map[string]any)
	found := false
	for _, e := range secs["today"].([]any) {
		entry, _ := e.(map[string]any)
		title, _ := entry["title"].(map[string]any)
		byLang, _ := title["byLang"].(map[string]any)
		if byLang["de"] == "Schleudertag" {
			found = entry["source"] == "core.calendar" && entry["url"] == calendar.PagePath+"?datum="+now.Format("2006-01-02") && entry["at"] == nil
		}
	}
	if !found {
		t.Fatalf("desk today: %v", secs["today"])
	}

	// The feed: the link once, writes only from the own origin.
	evil := func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }

	// Club events: admin holds core.calendar.manage, Klaus does not; writes
	// only from the own origin, every change in the audit log.
	club := map[string]any{"to": map[string]any{"all": true}, "title": map[string]any{"de": "Mitgliederversammlung"},
		"start": start.Format(time.RFC3339), "end": start.Add(time.Hour).Format(time.RFC3339)}
	admin.want(admin.do("POST", calendar.EventsPrefix, club, evil), http.StatusUnauthorized)
	klaus.want(klaus.do("POST", calendar.EventsPrefix, club), http.StatusForbidden)
	clubID := admin.want(admin.do("POST", calendar.EventsPrefix, club), http.StatusCreated).str("id")
	if ev, _ := erika.want(erika.do("GET", calendar.Prefix+q, nil), http.StatusOK).body["events"].([]any); len(ev) != 1 ||
		ev[0].(map[string]any)["id"] != clubID || ev[0].(map[string]any)["editable"] != nil {
		t.Fatalf("erika sees %v", ev)
	}
	if recs, err := c.audit.List(ctx, audit.Filter{Action: calendar.ActionEventCreate, TargetID: clubID}); err != nil || len(recs) != 1 {
		t.Fatalf("audit = %v, %v", recs, err)
	}
	klaus.want(klaus.do("POST", calendar.FeedPath, nil, evil), http.StatusUnauthorized)
	link := klaus.want(klaus.do("POST", calendar.FeedPath, nil), http.StatusOK).str("url")
	if !strings.HasPrefix(link, config.Defaults().PublicURL+calendar.ICSPrefix+"/") {
		t.Fatalf("link %q", link)
	}
	fetch := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", strings.TrimPrefix(link, config.Defaults().PublicURL), nil))
		return rec
	}
	if rec := fetch(); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "SUMMARY:Völker durchsehen\r\n") ||
		!strings.HasPrefix(rec.Header().Get("Content-Type"), "text/calendar") {
		t.Fatalf("feed: %d %s", rec.Code, rec.Body)
	}
	// Locking the account ends the feed.
	admin.want(admin.do("POST", auth.AccountsPrefix+"/"+klausID+"/lock", nil), http.StatusOK)
	if rec := fetch(); rec.Code != http.StatusNotFound {
		t.Fatalf("feed of a locked account: %d", rec.Code)
	}
	// Deleting the account deletes its feed.
	admin.want(admin.do("DELETE", auth.AccountsPrefix+"/"+klausID, nil), http.StatusNoContent)
	var n int
	if err := c.st.DB().QueryRowContext(ctx, `SELECT count(*) FROM calendar_feeds WHERE account_id = ?`, klausID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("feeds of the deleted account: %d (%v)", n, err)
	}
}
