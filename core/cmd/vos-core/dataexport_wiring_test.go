package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/dataexport"
	"vereinos.org/vereinos/core/internal/departments"
	"vereinos.org/vereinos/core/internal/groups"
	"vereinos.org/vereinos/core/internal/inbox"
	"vereinos.org/vereinos/core/internal/members"
	"vereinos.org/vereinos/core/internal/oidc"
	"vereinos.org/vereinos/core/internal/store/storetest"
	"vereinos.org/vereinos/core/internal/topbar"
)

// The access report through the real core: the first account requests
// its own report and one of a member without account; the ZIP holds the
// core data from auth, members and roles, and a module without upstream
// is in the report as not reachable.
func TestDataExportWiring(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	var logs bytes.Buffer
	c := newTestCore(t, st, &logs)
	m := setupCodePattern.FindStringSubmatch(logs.String())
	if m == nil {
		t.Fatal("no setup code logged")
	}
	dataDir := t.TempDir()
	var err error
	if c.inbox, err = newInbox(st, c.audit, testKey, dataDir, 0, c.notify); err != nil {
		t.Fatal(err)
	}
	c.exports, err = newDataExport(st, configView{publicURL: c.publicURL, dataDir: dataDir}, testKey, c.auth, c.members, c.roles, c.club, c.mail, c.inbox, c.departments, c.groups, c.broadcast, c.modmail, c.oidc, c.audit)
	if err != nil {
		t.Fatal(err)
	}
	stray := filepath.Join(exportsDir(dataDir), "old.zip")
	if err := os.MkdirAll(filepath.Dir(stray), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stray, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := c.exports.Prepare(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stray); !os.IsNotExist(err) {
		t.Fatal("Prepare left an old ZIP")
	}
	t.Cleanup(func() {
		cctx, cancel := context.WithCancel(ctx)
		cancel()
		c.exports.Run(cctx)
	})
	if _, err := oidc.SetClient(ctx, st, c.audit, cliActor, moduleManifest("imkerei"), []string{redirectOf("imkerei")}, time.Now()); err != nil {
		t.Fatal(err)
	}
	h, _, err := newHandler(c)
	if err != nil {
		t.Fatal(err)
	}
	b := newBrowser(t, h)
	b.want(b.do("POST", dataexport.Prefix, nil), http.StatusUnauthorized)
	admin := b.setup(m[1])

	member, err := c.members.Create(ctx, audit.Actor{Type: audit.ActorUser, ID: admin}, members.NewMember{GivenName: "Bert", FamilyName: "Beispiel", JoinedOn: "2020-02-01"})
	if err != nil {
		t.Fatal(err)
	}
	pdf := []byte("%PDF-1.7\nEinladung\n%%EOF\n")
	if _, err := c.inbox.Deliver(ctx, inbox.Input{Source: inbox.BoardSource, Kind: "invitation", Title: map[string]string{"de": "Einladung <MV>"},
		Filename: "einladung.pdf", Key: "mv", Members: []string{member.ID}}, bytes.NewReader(pdf)); err != nil {
		t.Fatal(err)
	}
	// A membership in a sub-department: the report names its path.
	by := audit.Actor{Type: audit.ActorUser, ID: admin}
	sport, err := c.departments.Create(ctx, by, departments.NewDepartment{Name: "Rehasport"})
	if err != nil {
		t.Fatal(err)
	}
	heart, err := c.departments.Create(ctx, by, departments.NewDepartment{Name: "Herzgruppe", ParentID: sport.ID})
	if err != nil {
		t.Fatal(err)
	}
	fee, err := c.departments.CreateFeeType(ctx, by, heart.ID, departments.NewFeeType{Name: "Ermäßigt"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.departments.Add(ctx, by, access.Scope{All: true}, member.ID, departments.NewMembership{DepartmentID: heart.ID, FeeTypeID: fee.ID, StartedOn: "2021-01-01"}); err != nil {
		t.Fatal(err)
	}
	// A manual group and a rule group over the sub-department.
	trainers, err := c.groups.Create(ctx, by, groups.NewGroup{Name: "Übungsleiter", Kind: groups.KindManual})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.groups.AddMember(ctx, by, trainers.ID, member.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := c.groups.Create(ctx, by, groups.NewGroup{Name: "Alle Reha", Kind: groups.KindRule, Rule: []groups.RuleLine{{DepartmentID: sport.ID, Subtree: true}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.inbox.SetMemberConsent(ctx, audit.Actor{Type: audit.ActorUser, ID: admin}, member.ID, true); err != nil {
		t.Fatal(err)
	}

	wait := func(path string) map[string]any {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for {
			r := b.want(b.do("GET", path, nil), http.StatusOK)
			if s := r.str("status"); s == dataexport.StatusReady || s == dataexport.StatusFailed {
				if s != dataexport.StatusReady {
					t.Fatalf("%s: %v", path, r.body)
				}
				return r.body
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s did not finish: %v", path, r.body)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	download := func(path string) map[string][]byte {
		t.Helper()
		req := httptest.NewRequest("GET", path, nil)
		req.AddCookie(&http.Cookie{Name: b.cookie.Name, Value: b.cookie.Value})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" || !strings.HasPrefix(rec.Header().Get("Content-Disposition"), `attachment; filename="auskunft-`) {
			t.Fatalf("download %s: %d %v", path, rec.Code, rec.Header())
		}
		raw := rec.Body.Bytes()
		zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			t.Fatal(err)
		}
		out := map[string][]byte{}
		for _, f := range zr.File {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			out[f.Name], _ = io.ReadAll(rc)
			rc.Close()
		}
		return out
	}

	if _, err := st.DB().Exec(`INSERT INTO import_list_wizard (account_id, module_id, kind, state, updated_at)
		VALUES (?, 'imkerei', 'hives', '{"step":1,"mapping":{"name":"Volk"}}', '2026-12-29T08:00:00Z')`, admin); err != nil {
		t.Fatal(err)
	}
	b.want(b.do("POST", dataexport.Prefix, nil), http.StatusAccepted)
	b.want(b.do("POST", dataexport.Prefix, nil), http.StatusConflict)
	own := wait(dataexport.Prefix)
	parts, _ := own["parts"].([]any)
	if len(parts) != 2 {
		t.Fatalf("parts = %v", own["parts"])
	}
	if p, _ := parts[1].(map[string]any); p["module"] != "imkerei" || p["status"] != dataexport.PartUnreachable {
		t.Fatalf("module part = %v", p)
	}
	files := download(dataexport.Prefix + "/download")
	var person struct {
		Account struct {
			DisplayName string `json:"display_name"`
			Passkeys    []any  `json:"passkeys"`
			Sessions    []struct {
				Remember bool `json:"remember"`
			} `json:"sessions"`
		} `json:"account"`
		Roles []struct{ ID string } `json:"roles"`
		Audit []struct {
			Action  string `json:"action"`
			ActorID string `json:"actor_id"`
		} `json:"audit"`
	}
	if err := json.Unmarshal(files["core/person.json"], &person); err != nil {
		t.Fatal(err)
	}
	if person.Account.DisplayName != "Vorstand" || len(person.Account.Passkeys) != 1 || len(person.Account.Sessions) == 0 || len(person.Roles) != 1 || person.Roles[0].ID != "admin" || len(person.Audit) == 0 {
		t.Fatalf("person.json = %s", files["core/person.json"])
	}
	if !strings.Contains(string(files["bericht.html"]), "nicht erreichbar") {
		t.Fatal("report does not name the unreachable module")
	}
	// The account has no member: every section but the inbox.
	for _, name := range []string{"core/notifications.json", "core/push.json", "core/calendar.json", "core/desk.json", "core/counters.json"} {
		if _, ok := files[name]; !ok {
			t.Errorf("own report misses %s", name)
		}
	}
	if d := string(files["core/desk.json"]); !strings.Contains(d, `"import_list_wizards"`) || !strings.Contains(d, `"hives"`) || !strings.Contains(d, `"Volk"`) {
		t.Errorf("desk.json without the import into a list: %s", d)
	}
	if _, ok := files["core/inbox.json"]; ok {
		t.Error("own report has an inbox without a member")
	}

	// A mail a module sent the member: module, kind, time and status only.
	if _, err := st.DB().Exec(`INSERT INTO mail_module_messages (id, module_id, member_id, key, lang, subject, text, status, created_at, finished_at)
		VALUES ('00000000-0000-4000-8000-0000000000e1', 'beitraege', ?, 'sepa-key', 'de', '', '', 'sent', '2026-11-20T08:00:00Z', '2026-11-20T08:01:00Z')`, member.ID); err != nil {
		t.Fatal(err)
	}
	path := dataexport.Prefix + "/members/" + member.ID
	b.want(b.do("POST", path, nil), http.StatusAccepted)
	if body := wait(path); body["no_account"] != true {
		t.Fatalf("member report = %v", body)
	}
	files = download(path + "/download")
	if !strings.Contains(string(files["core/person.json"]), `"family_name": "Beispiel"`) || !strings.Contains(string(files["bericht.html"]), "Kein Zugang") {
		t.Fatalf("member person.json = %s", files["core/person.json"])
	}
	// The member without account: the inbox with consent and the PDF, no
	// section of an account.
	var box inbox.Export
	if err := json.Unmarshal(files["core/inbox.json"], &box); err != nil {
		t.Fatal(err)
	}
	if len(box.Deliveries) != 1 || box.Consent == nil || len(box.ConsentEvents) != 1 || box.Prompt != nil {
		t.Fatalf("inbox.json = %s", files["core/inbox.json"])
	}
	if got := files["core/inbox/files/"+box.Deliveries[0].ID+".pdf"]; !bytes.Equal(got, pdf) {
		t.Fatalf("PDF = %q", got)
	}
	var ms departments.Export
	if err := json.Unmarshal(files["core/department_memberships.json"], &ms); err != nil {
		t.Fatal(err)
	}
	if len(ms.Memberships) != 1 || ms.Memberships[0].Department != "Rehasport / Herzgruppe" || ms.Memberships[0].FeeType != "Ermäßigt" ||
		ms.Memberships[0].StartedOn != "2021-01-01" || ms.Memberships[0].Status != departments.StatusCurrent {
		t.Fatalf("department_memberships.json = %s", files["core/department_memberships.json"])
	}
	if !strings.Contains(string(files["bericht.html"]), "Kern: Abteilungen") || !strings.Contains(string(files["report.html"]), "memberships in departments") {
		t.Error("report does not show the department memberships")
	}
	var gs groups.Export
	if err := json.Unmarshal(files["core/groups.json"], &gs); err != nil {
		t.Fatal(err)
	}
	if len(gs.Groups) != 2 || gs.Groups[0].Name != "Übungsleiter" || gs.Groups[0].Source != groups.KindManual || gs.Groups[0].AddedAt == "" ||
		gs.Groups[1].Name != "Alle Reha" || gs.Groups[1].Source != groups.KindRule {
		t.Fatalf("groups.json = %s", files["core/groups.json"])
	}
	if !strings.Contains(string(files["bericht.html"]), "Kern: Gruppen") || !strings.Contains(string(files["report.html"]), "groups (manual and today from a rule)") {
		t.Error("report does not show the groups")
	}
	if mm := string(files["core/module_mails.json"]); !strings.Contains(mm, `"module": "beitraege"`) || !strings.Contains(mm, `"status": "sent"`) || !strings.Contains(mm, `"kind": null`) || !strings.Contains(mm, `"kind_name"`) || strings.Contains(mm, "sepa-key") ||
		!strings.Contains(string(files["bericht.html"]), "Kern: E-Mails von Modulen") {
		t.Fatalf("module_mails.json = %s", mm)
	}
	for name := range files {
		if strings.HasPrefix(name, "core/") && !strings.HasPrefix(name, "core/inbox") && name != "core/person.json" && name != "core/records.json" && name != "core/department_memberships.json" && name != "core/groups.json" && name != "core/module_mails.json" {
			t.Errorf("member report has %s", name)
		}
	}
	if !strings.Contains(string(files["bericht.html"]), "Einladung &lt;MV&gt;") {
		t.Error("report does not list the PDF")
	}
	// Reading for the report is no opening.
	var opened int
	if err := st.DB().QueryRow(`SELECT count(*) FROM inbox_deliveries WHERE opened_at IS NOT NULL`).Scan(&opened); err != nil || opened != 0 {
		t.Fatalf("opened deliveries = %d, %v", opened, err)
	}
	b.want(b.do("DELETE", path, nil), http.StatusNoContent)
	b.want(b.do("POST", dataexport.Prefix+"/members/unknown", nil), http.StatusNotFound)

	for _, s := range []string{c.oidc.Subject("imkerei", admin), "Beispiel", "Einladung", "einladung.pdf", member.ID, "Rehasport", "Herzgruppe", "Ermäßigt"} {
		if strings.Contains(logs.String(), s) {
			t.Errorf("log holds %q", s)
		}
	}
}

// The language of an account is part of its access report while it is
// set, and goes with the account row.
func TestDataExportAccountLanguage(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	var logs bytes.Buffer
	c := newTestCore(t, st, &logs)
	m := setupCodePattern.FindStringSubmatch(logs.String())
	if m == nil {
		t.Fatal("no setup code logged")
	}
	h, _, err := newHandler(c)
	if err != nil {
		t.Fatal(err)
	}
	b := newBrowser(t, h)
	id := b.setup(m[1])
	dir := exportDirectory{a: c.auth, m: c.members, r: c.roles}
	account := func() map[string]any {
		t.Helper()
		data, err := dir.CoreData(ctx, dataexport.Person{AccountID: id})
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(data.Account)
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if a := account(); a["language"] != nil {
		t.Fatalf("without a choice: language %v", a["language"])
	}
	b.want(b.do("PUT", "/api/v1/me/language", map[string]string{"language": "en"}), http.StatusNoContent)
	if a := account(); a["language"] != "en" {
		t.Fatalf("language %v, want en", a["language"])
	}
	// The top bar hands it on.
	bar := b.want(b.do("GET", topbar.Prefix, nil), http.StatusOK)
	if acc, _ := bar.body["account"].(map[string]any); acc["language"] != "en" {
		t.Fatalf("top bar account %v", bar.body["account"])
	}
	// The first account holds admin and cannot go; a second one without
	// roles shows that the language goes with the row.
	other := "00000000-0000-4000-8000-0000000000b2"
	if _, err := st.DB().Exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, 'B', '2026-11-01T08:00:00Z')`, other); err != nil {
		t.Fatal(err)
	}
	if err := c.auth.SetLanguage(ctx, other, "fr"); err != nil {
		t.Fatal(err)
	}
	id = other
	if a := account(); a["language"] != "fr" {
		t.Fatalf("language %v, want fr", a["language"])
	}
	if _, err := st.DB().Exec(`DELETE FROM accounts WHERE id = ?`, other); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := st.DB().QueryRow(`SELECT COUNT(*) FROM accounts WHERE language = 'fr'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("languages left: %d, %v", n, err)
	}
	if _, err := dir.CoreData(ctx, dataexport.Person{AccountID: other}); err == nil {
		t.Fatal("report of a deleted account")
	}
}
