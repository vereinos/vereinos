package clubexport

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/calendar"
	"vereinos.org/vereinos/core/internal/members"
	"vereinos.org/vereinos/core/internal/xlsx"
)

const calendarPath = Prefix + "/calendar"

// withEvents stores the events of the club tests: two for all in brett,
// one for all in imkerei (only with imkerei.lesen), and events for a role
// of other, for other itself and for admin, which never go out.
func (e *env) withEvents() {
	e.t.Helper()
	all := calendar.Recipient{All: true}
	e.event(calendar.Input{Source: "brett", Key: "summer", To: all,
		Title: map[string]string{"de": "Sommerfest, Grill; Musik", "en": "Summer party"},
		Text:  map[string]string{"de": "Mit Kuchen, und Kaffee"}, Location: "Vereinsheim, Raum 2", URL: "/kalender?datum=2026-07-01",
		Start: time.Date(2026, 7, 1, 16, 30, 0, 0, time.UTC), End: time.Date(2026, 7, 1, 20, 0, 0, 0, time.UTC)})
	e.event(calendar.Input{Source: "brett", Key: "xmas", To: all, Title: map[string]string{"de": "Weihnachtspause"},
		AllDay: true, StartDate: "2026-12-24", EndDate: "2026-12-27"})
	e.event(calendar.Input{Source: "brett", Key: "general", To: all, Title: map[string]string{"de": "=HYPERLINK(\"x\")"},
		Start: time.Date(2026, 11, 9, 17, 30, 0, 0, time.UTC), End: time.Date(2026, 11, 9, 19, 0, 0, 0, time.UTC)})
	e.event(calendar.Input{Source: "imkerei", Key: "hive", To: all, Title: map[string]string{"de": "Imkerstammtisch"},
		Start: time.Date(2026, 11, 10, 18, 0, 0, 0, time.UTC), End: time.Date(2026, 11, 10, 19, 0, 0, 0, time.UTC)})
	if _, err := e.st.DB().Exec(`INSERT INTO roles (id, name, created_at, updated_at) VALUES ('vorstand', 'Vorstand', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.st.DB().Exec(`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES (?, 'vorstand', '2026-01-01T00:00:00Z')`, other); err != nil {
		e.t.Fatal(err)
	}
	at := time.Date(2026, 11, 12, 18, 0, 0, 0, time.UTC)
	for key, to := range map[string]calendar.Recipient{"board": {Role: "vorstand"}, "own": {AccountID: other}, "foreign": {AccountID: admin}} {
		e.event(calendar.Input{Source: "brett", Key: key, To: to, Title: map[string]string{"de": "Geheim " + key}, Location: "Hinterzimmer",
			Start: at, End: at.Add(time.Hour)})
	}
}

// download fetches the club events as account, fresh, and wants 200.
func (e *env) download(account, query string) string {
	e.t.Helper()
	rec := e.do(account, true, "GET", calendarPath+"?"+query, "")
	if rec.Code != 200 {
		e.t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
	}
	return rec.Body.String()
}

// Acceptance 1 and 2: only events for all, from the modules the account
// may see, in every format.
func TestCalendarAudience(t *testing.T) {
	e := newEnv(t, 1)
	e.withEvents()
	cols := "columns=start,end,title,location"
	for _, format := range []string{"csv", "json", "xlsx", "ics"} {
		t.Run(format, func(t *testing.T) {
			e.auth.rights[other] = nil
			body := e.download(other, "format="+format+"&"+cols)
			if format == "xlsx" {
				body = string(unzip(t, []byte(body))[xlsx.SheetPart])
			}
			for _, want := range []string{"Weihnachtspause", "HYPERLINK"} {
				if !strings.Contains(body, want) {
					t.Errorf("%q missing:\n%s", want, body)
				}
			}
			for _, never := range []string{"Geheim", "Hinterzimmer", "Imkerstammtisch"} {
				if strings.Contains(body, never) {
					t.Errorf("%q in the export:\n%s", never, body)
				}
			}
			e.auth.rights[other] = []access.Right{"imkerei.lesen"}
			body = e.download(other, "format="+format+"&"+cols)
			if format == "xlsx" {
				body = string(unzip(t, []byte(body))[xlsx.SheetPart])
			}
			if !strings.Contains(body, "Imkerstammtisch") || strings.Contains(body, "Geheim") {
				t.Errorf("with the module right:\n%s", body)
			}
		})
	}
	e.auth.rights[other] = nil
	// A disabled account gets nothing, though its session would pass.
	if _, err := e.st.DB().Exec(`DELETE FROM role_assignments WHERE principal_id = ?`, other); err != nil {
		t.Fatal(err)
	}
	if _, err := e.st.DB().Exec(`UPDATE accounts SET disabled_at = '2026-11-01T00:00:00Z', disabled_reason = 'admin' WHERE id = ?`, other); err != nil {
		t.Fatal(err)
	}
	if body := e.download(other, "format=csv&columns=title"); body != "\ufefftitle\r\n" {
		t.Fatalf("disabled account: %q", body)
	}
}

// Acceptance 3: a session, fresh, and no right.
func TestCalendarAccess(t *testing.T) {
	e := newEnv(t, 0)
	e.withEvents()
	q := "?format=csv&columns=title"
	cases := []struct {
		account string
		fresh   bool
		status  int
		code    string
	}{
		{"", true, 401, "unauthenticated"},
		{other, false, 403, "reauth_required"},
		{other, true, 200, ""},
		{admin, true, 200, ""},
	}
	for _, c := range cases {
		for _, path := range []string{calendarPath + q, calendarPath + "/check" + q} {
			status := c.status
			if status == 200 && strings.Contains(path, "/check") {
				status = 204
			}
			rec := e.do(c.account, c.fresh, "GET", path, "")
			if rec.Code != status || (c.code != "" && !strings.Contains(rec.Body.String(), `"error":"`+c.code+`"`)) {
				t.Errorf("%s as %q: %d %s, want %d %s", path, c.account, rec.Code, rec.Body, status, c.code)
			}
			if status != 200 && strings.Contains(rec.Body.String(), "Weihnacht") {
				t.Errorf("data in %s", rec.Body)
			}
		}
	}
}

// Acceptance 4: iCalendar as in the subscription link, with the chosen
// optional properties only.
func TestCalendarICS(t *testing.T) {
	e := newEnv(t, 0)
	e.withEvents()
	rec := e.do(other, true, "GET", calendarPath+"?format=ics&columns=title,start,end,description", "")
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	h := rec.Header()
	if h.Get("Content-Type") != "text/calendar; charset=utf-8" || h.Get("Content-Disposition") != `attachment; filename="calendar-2026-11-09.ics"` ||
		h.Get("X-Content-Type-Options") != "nosniff" || !strings.HasPrefix(h.Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("headers %v", h)
	}
	body := rec.Body.String()
	if !strings.HasPrefix(body, "BEGIN:VCALENDAR\r\n") || !strings.HasSuffix(body, "END:VCALENDAR\r\n") {
		t.Fatalf("frame: %q", body)
	}
	lines := strings.Split(strings.TrimSuffix(body, "\r\n"), "\r\n")
	for _, l := range lines {
		if len(l) > 75 || strings.ContainsAny(l, "\r\n") || !utf8.ValidString(l) {
			t.Errorf("line %q", l)
		}
	}
	for _, want := range []string{
		`SUMMARY:Sommerfest\, Grill\; Musik`,
		`DESCRIPTION:Mit Kuchen\, und Kaffee`,
		"DTSTART:20260701T163000Z",
		"DTSTART;VALUE=DATE:20261224",
		"DTEND;VALUE=DATE:20261227",
	} {
		if !slices.Contains(lines, want) {
			t.Errorf("%q missing:\n%s", want, body)
		}
	}
	for _, never := range []string{"LOCATION", "URL:", "Geheim", other, admin} {
		if strings.Contains(body, never) {
			t.Errorf("%q in:\n%s", never, body)
		}
	}
	// With location and url, in English where there is a text.
	body = e.download(other, "format=ics&columns=title,start,end,location,url&lang=en")
	for _, want := range []string{`LOCATION:Vereinsheim\, Raum 2`, "URL:https://verein.example/kalender?datum=2026-07-01", "SUMMARY:Summer party", "SUMMARY:Weihnachtspause"} {
		if !strings.Contains(body, want+"\r\n") {
			t.Errorf("%q missing:\n%s", want, body)
		}
	}
	// title, start and end are required.
	for _, cols := range []string{"start,end", "title,start", "title,end,location"} {
		rec := e.do(other, true, "GET", calendarPath+"/check?format=ics&columns="+cols, "")
		if rec.Code != 400 || !strings.Contains(rec.Body.String(), `"columns":"required"`) {
			t.Errorf("%s: %d %s", cols, rec.Code, rec.Body)
		}
	}
}

// Acceptance 5: times in the club's zone, last day of all-day events,
// formulas defused in CSV and plain text in XLSX.
func TestCalendarTables(t *testing.T) {
	e := newEnv(t, 2)
	e.withEvents()
	csv := e.download(other, "format=csv&sep=%3B&columns=start,end,all_day,title,location,description,url,source")
	want := "\ufeffstart;end;all_day;title;location;description;url;source\r\n" +
		"2026-07-01 18:30;2026-07-01 22:00;false;Sommerfest, Grill; Musik;Vereinsheim, Raum 2;Mit Kuchen, und Kaffee;https://verein.example/kalender?datum=2026-07-01;brett\r\n"
	want = strings.Replace(want, "Sommerfest, Grill; Musik", `"Sommerfest, Grill; Musik"`, 1)
	want += "2026-11-09 18:30;2026-11-09 20:00;false;'=HYPERLINK(\"\"x\"\");;;;brett\r\n" +
		"2026-12-24;2026-12-26;true;Weihnachtspause;;;;brett\r\n"
	want = strings.Replace(want, `'=HYPERLINK(""x"")`, `"'=HYPERLINK(""x"")"`, 1)
	if csv != want {
		t.Fatalf("csv:\n%q\nwant\n%q", csv, want)
	}

	rows := cells(t, string(unzip(t, []byte(e.download(other, "format=xlsx&columns=start,end,title")))[xlsx.SheetPart]))
	wantRows := [][]string{{"start", "end", "title"}, {"2026-07-01 18:30", "2026-07-01 22:00", "Sommerfest, Grill; Musik"},
		{"2026-11-09 18:30", "2026-11-09 20:00", `=HYPERLINK("x")`}, {"2026-12-24", "2026-12-26", "Weihnachtspause"}}
	if fmt.Sprint(rows) != fmt.Sprint(wantRows) {
		t.Fatalf("xlsx rows = %q", rows)
	}

	var doc struct {
		Format string           `json:"format"`
		Events []map[string]any `json:"events"`
	}
	if err := json.Unmarshal([]byte(e.download(other, "format=json&columns=start,end,all_day,title,description&lang=en")), &doc); err != nil {
		t.Fatal(err)
	}
	wantJSON := `[map[all_day:false description:Mit Kuchen, und Kaffee end:2026-07-01T22:00:00+02:00 start:2026-07-01T18:30:00+02:00 title:Summer party] ` +
		`map[all_day:false description:<nil> end:2026-11-09T20:00:00+01:00 start:2026-11-09T18:30:00+01:00 title:=HYPERLINK("x")] ` +
		`map[all_day:true description:<nil> end:2026-12-26 start:2026-12-24 title:Weihnachtspause]]`
	if doc.Format != "vereinos.calendar-export.v1" || fmt.Sprint(doc.Events) != wantJSON {
		t.Fatalf("json: %s %v", doc.Format, doc.Events)
	}
	if _, err := time.Parse(time.RFC3339, doc.Events[0]["start"].(string)); err != nil {
		t.Fatal(err)
	}
}

// Acceptance 6: wrong parameters are 400, never 500.
func TestCalendarParameters(t *testing.T) {
	e := newEnv(t, 0)
	cases := []struct{ path, query, field, code string }{
		{membersPath, "format=ics&columns=given_name", "format", CodeUnknown},
		{rolesPath, "format=csv&columns=name&lang=de", "lang", CodeUnknown},
		{rolesPath, "format=csv&columns=name&lang=", "lang", CodeUnknown},
		{rolesPath, "format=csv&columns=title", "columns", CodeUnknown},
		{calendarPath, "format=csv&columns=title&lang=fr", "lang", CodeUnknown},
		{calendarPath, "format=csv&columns=title&lang=de&lang=en", "lang", CodeRepeated},
		{calendarPath, "format=csv&columns=title&status=", "status", CodeUnknown},
		{calendarPath, "format=csv&columns=title&status=all", "status", CodeUnknown},
		{calendarPath, "format=vcard&columns=title", "format", CodeUnknown},
		{calendarPath, "format=csv&columns=given_name", "columns", CodeUnknown},
		{calendarPath, "format=ics&columns=title", "columns", CodeRequired},
	}
	for _, c := range cases {
		for _, path := range []string{c.path, c.path + "/check"} {
			rec := e.do(admin, true, "GET", path+"?"+c.query, "")
			want := fmt.Sprintf(`"%s":"%s"`, c.field, c.code)
			if rec.Code != 400 || !strings.Contains(rec.Body.String(), want) {
				t.Errorf("%s?%s: %d %s, want 400 with %s", path, c.query, rec.Code, rec.Body, want)
			}
		}
	}
	for _, q := range []string{"format=ics&columns=end,start,title&lang=en", "format=json&columns=source&lang=", "format=xlsx&columns=url,all_day", "format=csv&columns=title&sep=%09"} {
		if rec := e.do(other, true, "GET", calendarPath+"/check?"+q, ""); rec.Code != 204 {
			t.Errorf("%s: %d %s", q, rec.Code, rec.Body)
		}
	}
}

// Acceptance 7: one audit entry per download with format, columns and
// count only; the logs hold no title.
func TestCalendarAudit(t *testing.T) {
	logs := &syncBuffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	e := newEnv(t, 0)
	e.withEvents()
	e.do(other, true, "GET", calendarPath+"/check?format=ics&columns=title,start,end", "")
	e.download(other, "format=ics&columns=title,start,end,location&lang=en")
	recs := e.entries(ActionCalendar)
	if len(recs) != 1 {
		t.Fatalf("%d entries", len(recs))
	}
	want := map[string]string{"format": "ics", "columns": "title,start,end,location", "count": "3"}
	if r := recs[0]; r.Actor.ID != other || fmt.Sprint(r.Details) != fmt.Sprint(want) {
		t.Fatalf("entry %+v", r)
	}
	all := logs.String() + e.logs.String()
	for _, secret := range []string{"Sommerfest", "Summer", "Vereinsheim", "Weihnacht", "Geheim"} {
		if strings.Contains(all, secret) || strings.Contains(fmt.Sprint(recs[0].Details), secret) {
			t.Fatalf("%q logged:\n%s", secret, all)
		}
	}
}

// Acceptance 8: the kinds an account may download.
func TestKinds(t *testing.T) {
	e := newEnv(t, 0)
	cases := map[string][]string{
		other:  {KindCalendar},
		reader: {KindMembers, KindDepartments, KindMemberships, KindCalendar},
		roler:  {KindRoles, KindCalendar},
		admin:  {KindMembers, KindRoles, KindRoleAssignments, KindDepartments, KindMemberships, KindGroups, KindGroupMembers, KindCalendar},
	}
	for account, want := range cases {
		// A session is enough; the list holds no data.
		rec := e.do(account, false, "GET", Prefix+"/kinds", "")
		var out struct {
			Kinds []struct {
				Key         string   `json:"key"`
				Path        string   `json:"path"`
				Columns     []string `json:"columns"`
				Preselected []string `json:"preselected"`
				Formats     []Format `json:"formats"`
				Status      bool     `json:"status"`
				Lang        bool     `json:"lang"`
			} `json:"kinds"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); rec.Code != 200 || err != nil {
			t.Fatalf("%s: %d %s", account, rec.Code, rec.Body)
		}
		var keys []string
		for _, k := range out.Kinds {
			keys = append(keys, k.Key)
			kind, _ := KindOf(k.Key)
			// No optional field is turned on.
			columns := slices.DeleteFunc(slices.Clone(kind.Columns), func(c string) bool { return slices.Contains(members.ImportOptional, c) })
			if account != admin {
				// The column groups needs core.groups.read, which admin alone holds.
				columns = slices.DeleteFunc(columns, func(c string) bool { return c == "groups" })
			}
			if k.Path != kind.Path || !slices.Equal(k.Columns, columns) || !slices.Equal(k.Preselected, kind.Preselected) ||
				!slices.Equal(k.Formats, kind.Formats) || k.Status != kind.Status || k.Lang != kind.Lang {
				t.Errorf("%s: %+v", account, k)
			}
		}
		if !slices.Equal(keys, want) {
			t.Errorf("%s: kinds %v, want %v", account, keys, want)
		}
	}
	if rec := e.do("", false, "GET", Prefix+"/kinds", ""); rec.Code != 401 {
		t.Fatalf("without session: %d", rec.Code)
	}
}

// Acceptance 10: a download of the roles reads the role list once.
func TestRolesReadOnce(t *testing.T) {
	e := newEnv(t, 0)
	e.withRoles()
	e.roleSrc.lists = 0
	for _, format := range []string{"csv", "json", "xlsx"} {
		before := e.roleSrc.lists
		rec := e.do(admin, true, "GET", rolesPath+"?format="+format+"&columns=name", "")
		if rec.Code != 200 {
			t.Fatalf("%s: %d", format, rec.Code)
		}
		if n := e.roleSrc.lists - before; n != 1 {
			t.Fatalf("%s: role list read %d times", format, n)
		}
	}
}

func TestCalendarWizardAndDesk(t *testing.T) {
	e := newEnv(t, 0)
	body := `{"kind":"calendar","step":2,"columns":["start","end","title"],"status":"active","format":"ics","sep":","}`
	if rec := e.do(reader, false, "PUT", Prefix+"/wizard", body); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != body {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	for _, bad := range []string{
		`{"kind":"members","step":1,"columns":["given_name"],"status":"active","format":"ics","sep":","}`,
		`{"kind":"calendar","step":1,"columns":["given_name"],"status":"active","format":"csv","sep":","}`,
	} {
		if rec := e.do(reader, false, "PUT", Prefix+"/wizard", bad); rec.Code != 400 {
			t.Errorf("%s: %d", bad, rec.Code)
		}
	}
	// The card shows for the kind without rights.
	items, err := e.s.DeskSource(e.auth).Items(context.Background(), deskRequest(reader))
	if err != nil || len(items) != 1 {
		t.Fatalf("desk: %v %v", items, err)
	}
}
