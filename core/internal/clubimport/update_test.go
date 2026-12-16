package clubimport

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/members"
)

// replaceInZip replaces old with new in every part of an XLSX file.
func replaceInZip(t *testing.T, file, old, new string) string {
	t.Helper()
	zr, err := zip.NewReader(strings.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(rc)
		_ = rc.Close()
		w, err := zw.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(bytes.ReplaceAll(data, []byte(old), []byte(new)))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// updatedAt returns updated_at of every member.
func (e *env) updatedAt() map[string]string {
	e.t.Helper()
	all, err := e.members.List(context.Background(), members.ListOptions{Status: members.StatusAll})
	if err != nil {
		e.t.Fatal(err)
	}
	out := map[string]string{}
	for _, m := range all {
		out[m.ID] = m.UpdatedAt.String()
	}
	return out
}

// A file of the own export imports back without a change; with one given
// name changed, that member changes and nobody else (acceptance 1, 2).
func TestExportImportUpdate(t *testing.T) {
	for _, format := range []string{"csv&sep=%3B", "xlsx"} {
		t.Run(format, func(t *testing.T) {
			e := newEnv(t)
			erika := e.add("Erika", "Muster", "2020-01-01", "")
			e.add("Jürgen", "Müller-Lüdenscheidt", "2019-05-17", year(-1)+"-06-30")
			e.add("-Anna", "=Formel", "2021-02-03", year(1)+"-03-31")
			file := e.export(format)

			before, stamps := e.register(), e.updatedAt()
			p := e.preview(form{file: file})
			if p.New != 0 || p.Updated != 0 || p.Unchanged != 3 || p.Existing != 0 || p.Invalid != 0 || len(p.Changes) != 0 || p.Mapping[FieldID] != "id" {
				t.Fatalf("preview unchanged: %+v", p)
			}
			if rec := e.importFile(form{file: file}); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"created":0,"updated":0,"skipped":3}` {
				t.Fatalf("import unchanged: %d %s", rec.Code, rec.Body)
			}
			if len(e.entries(members.ActionUpdate)) != 0 || fmt.Sprint(e.updatedAt()) != fmt.Sprint(stamps) || fmt.Sprint(e.register()) != fmt.Sprint(before) {
				t.Fatal("unchanged import changed members")
			}

			if format == "xlsx" {
				file = replaceInZip(t, file, "Erika", "Erica")
			} else {
				file = strings.Replace(file, "Erika", "Erica", 1)
			}
			p = e.preview(form{file: file})
			if p.New != 0 || p.Updated != 1 || p.Unchanged != 2 || p.Invalid != 0 || len(p.Changes) != 1 {
				t.Fatalf("preview changed: %+v", p)
			}
			if c := p.Changes[0]; c.Field != FieldGivenName || c.Old != "Erika" || c.New != "Erica" || c.Line < 2 {
				t.Fatalf("change: %+v", c)
			}
			if rec := e.importFile(form{file: file}); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"created":0,"updated":1,"skipped":2}` {
				t.Fatalf("import changed: %d %s", rec.Code, rec.Body)
			}
			if m, _ := e.members.Get(context.Background(), erika.ID); m.GivenName != "Erica" {
				t.Fatalf("member: %+v", m)
			}
			updates := e.entries(members.ActionUpdate)
			if len(updates) != 1 || updates[0].Target.ID != erika.ID || fmt.Sprint(updates[0].Details) != "map[fields:given_name source:import]" {
				t.Fatalf("member.update: %+v", updates)
			}
			imports := e.entries(ActionMembers)
			if d := imports[len(imports)-1].Details; d["count_updated"] != "1" || d["count_created"] != "0" || d["count_skipped"] != "2" || d["columns"] != "given_name,family_name,joined_on,left_on,status,id" {
				t.Fatalf("import.members: %v", d)
			}
		})
	}
}

// What the preview says about rows with and without ids (acceptance 3–6).
func TestAnalyzeUpdates(t *testing.T) {
	future, other, past, expired := year(1)+"-03-31", year(1)+"-06-30", year(-1)+"-06-30", year(-4)+"-12-31"
	unknown := "bbbbbbbb-0000-4000-8000-000000000009"
	const header = "ID;Vorname;Nachname;Eintritt;Austritt;Status"
	for _, tt := range []struct {
		name   string
		header string
		rows   []string
		want   string
	}{
		{"unchanged", header, []string{"{erika};Erika;Muster;2020-01-01;;aktiv"},
			"new 0/0 updated 0 unchanged 1 existing 0 invalid 0 errors [] changes []"},
		{"given name and joining date", header, []string{"{erika};Erica;Muster;02.01.2020;;"},
			"new 0/0 updated 1 unchanged 0 existing 0 invalid 0 errors [] changes [2 given_name Erika>Erica 2 joined_on 2020-01-01>2020-01-02]"},
		{"without id: existing, never changed", header, []string{";ERIKA;muster;2020-01-01;" + future + ";"},
			"new 0/0 updated 0 unchanged 0 existing 1 invalid 0 errors [] changes []"},
		{"unknown id: new", header, []string{unknown + ";Neu;Muster;2024-01-01;;"},
			"new 1/1 updated 0 unchanged 0 existing 0 invalid 0 errors [] changes []"},
		{"unknown id of a member there: existing", header, []string{unknown + ";Erika;Muster;2020-01-01;;"},
			"new 0/0 updated 0 unchanged 0 existing 1 invalid 0 errors [] changes []"},
		{"invalid id", header, []string{"E-17;Neu;Muster;2024-01-01;;", strings.ToUpper(unknown) + ";Neu;Beispiel;2024-01-01;;"},
			"new 0/0 updated 0 unchanged 0 existing 0 invalid 2 errors [2 id invalid_id 3 id invalid_id] changes []"},
		{"same id twice", header, []string{"{erika};Erika;Muster;2020-01-01;;", "{erika};Erica;Muster;2020-01-01;;"},
			"new 0/0 updated 0 unchanged 1 existing 0 invalid 1 errors [3  duplicate_in_file] changes []"},
		{"another member", header, []string{"{erika};Max;Muster;2021-01-01;;"},
			"new 0/0 updated 0 unchanged 0 existing 0 invalid 1 errors [2  duplicate_member] changes []"},
		{"a new row", header, []string{"{erika};Neu;Muster;2024-01-01;;", ";Neu;Muster;2024-01-01;;"},
			"new 1/0 updated 0 unchanged 0 existing 0 invalid 1 errors [2  duplicate_member] changes []"},
		{"swap is no duplicate of the old names", header, []string{"{erika};Max;Muster;2021-01-01;;", "{max};Erika;Muster;2020-01-01;;"},
			"new 0/0 updated 2 unchanged 0 existing 0 invalid 0 errors [] changes [2 given_name Erika>Max 2 joined_on 2020-01-01>2021-01-01 3 given_name Max>Erika 3 joined_on 2021-01-01>2020-01-01]"},
		{"leaving entered", header, []string{"{erika};Erika;Muster;2020-01-01;" + future + ";aktiv"},
			"new 0/0 updated 1 unchanged 0 existing 0 invalid 0 errors [] changes [2 left_on >" + future + "]"},
		{"future leaving replaced", header, []string{"{future};Fritz;Muster;2020-01-01;" + other + ";"},
			"new 0/0 updated 1 unchanged 0 existing 0 invalid 0 errors [] changes [2 left_on " + future + ">" + other + "]"},
		{"future leaving emptied", header, []string{"{future};Fritz;Muster;2020-01-01;;"},
			"new 0/0 updated 0 unchanged 0 existing 0 invalid 1 errors [2 left_on cancel_leave] changes []"},
		{"effective leaving changed", header, []string{"{gone};Gerd;Muster;2020-01-01;" + future + ";"},
			"new 0/0 updated 0 unchanged 0 existing 0 invalid 1 errors [2 left_on already_left] changes []"},
		{"effective leaving emptied", header, []string{"{gone};Gerd;Muster;2020-01-01;;"},
			"new 0/0 updated 0 unchanged 0 existing 0 invalid 1 errors [2 left_on already_left] changes []"},
		{"effective leaving kept", header, []string{"{gone};Gerd;Muster;2020-01-01;" + past + ";ausgetreten"},
			"new 0/0 updated 0 unchanged 1 existing 0 invalid 0 errors [] changes []"},
		{"retention run out", header, []string{"{erika};Erika;Muster;2020-01-01;" + expired + ";"},
			"new 0/0 updated 0 unchanged 0 existing 0 invalid 1 errors [2 left_on retention_expired] changes []"},
		{"status against the register without a leaving column", "ID;Vorname;Nachname;Eintritt;Status", []string{"{gone};Gerd;Muster;2020-01-01;ausgetreten", "{erika};Erika;Muster;2020-01-01;ausgetreten"},
			"new 0/0 updated 0 unchanged 1 existing 0 invalid 1 errors [3 status status_conflict] changes []"},
		{"status against the new leaving date", header, []string{"{erika};Erika;Muster;2020-01-01;" + future + ";ausgetreten"},
			"new 0/0 updated 0 unchanged 0 existing 0 invalid 1 errors [2 status status_conflict] changes []"},
		{"joining after the kept leaving date", "ID;Vorname;Nachname;Eintritt", []string{"{gone};Gerd;Muster;" + year(0) + "-12-31"},
			"new 0/0 updated 0 unchanged 0 existing 0 invalid 1 errors [2 joined_on after_left] changes []"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			ids := map[string]string{
				"{erika}":  e.add("Erika", "Muster", "2020-01-01", "").ID,
				"{max}":    e.add("Max", "Muster", "2021-01-01", "").ID,
				"{future}": e.add("Fritz", "Muster", "2020-01-01", future).ID,
				"{gone}":   e.add("Gerd", "Muster", "2020-01-01", past).ID,
			}
			file := tt.header + "\n" + strings.Join(tt.rows, "\n") + "\n"
			for k, v := range ids {
				file = strings.ReplaceAll(file, k, v)
			}
			p := e.preview(form{file: file})
			var errs, changes []string
			for _, re := range p.Errors {
				errs = append(errs, fmt.Sprintf("%d %s %s", re.Line, re.Field, re.Code))
			}
			for _, c := range p.Changes {
				changes = append(changes, fmt.Sprintf("%d %s %s>%s", c.Line, c.Field, c.Old, c.New))
			}
			got := fmt.Sprintf("new %d/%d updated %d unchanged %d existing %d invalid %d errors %v changes %v",
				p.New, p.UnknownID, p.Updated, p.Unchanged, p.Existing, p.Invalid, errs, changes)
			if got != tt.want {
				t.Fatalf("\n got %s\nwant %s", got, tt.want)
			}
			if p.Rows != p.New+p.Updated+p.Unchanged+p.Existing+p.Invalid {
				t.Fatalf("counts do not add up: %+v", p)
			}
		})
	}
}

// The import of a file with ids: a new member and an update, the new one
// with a new id, never that of the file (acceptance 4).
func TestImportUnknownID(t *testing.T) {
	e := newEnv(t)
	erika := e.add("Erika", "Muster", "2020-01-01", "")
	unknown := "bbbbbbbb-0000-4000-8000-000000000009"
	file := "id;Vorname;Nachname;Eintritt\n" + unknown + ";Neu;Muster;2024-01-01\n" + erika.ID + ";Erica;Muster;2020-01-01\n"
	if rec := e.importFile(form{file: file}); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"created":1,"updated":1,"skipped":0}` {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	if _, err := e.members.Get(context.Background(), unknown); err == nil {
		t.Fatal("the id of the file was taken over")
	}
	if got := e.register(); fmt.Sprint(got) != "[Erica Muster 2020-01-01  active Neu Muster 2024-01-01  active]" {
		t.Fatalf("register: %q", got)
	}
}

// The register changed between preview and import: 409 digest_mismatch,
// nothing changed (acceptance 8).
func TestRegisterChangedSincePreview(t *testing.T) {
	ctx := context.Background()
	for name, change := range map[string]func(e *env, id string){
		"name": func(e *env, id string) {
			if _, err := e.members.Update(ctx, by, id, members.Changes{GivenName: ptr("Erike")}); err != nil {
				e.t.Fatal(err)
			}
		},
		"leaving date": func(e *env, id string) {
			if _, err := e.members.Leave(ctx, by, id, year(1)+"-01-31"); err != nil {
				e.t.Fatal(err)
			}
		},
		"erased": func(e *env, id string) {
			if _, err := e.members.EraseNow(ctx, by, id, members.EraseReasonRequest); err != nil {
				e.t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			erika := e.add("Erika", "Muster", "2020-01-01", "")
			file := "id;Vorname;Nachname;Eintritt;Austritt\n" + erika.ID + ";Erica;Muster;2020-01-01;\n"
			p := e.preview(form{file: file})
			if p.Updated != 1 {
				t.Fatalf("preview: %+v", p)
			}
			change(e, erika.ID)
			before := e.snapshot()
			if rec := e.post(importPath, form{file: file, digest: p.Digest}); rec.Code != http.StatusConflict || errorCode(t, rec) != "digest_mismatch" {
				t.Fatalf("import: %d %s", rec.Code, rec.Body)
			}
			if e.snapshot() != before {
				t.Fatal("refused import changed the store")
			}
		})
	}
	// A change of an unmapped field of a member that is not in the file
	// keeps the digest.
	e := newEnv(t)
	erika := e.add("Erika", "Muster", "2020-01-01", "")
	other := e.add("Max", "Muster", "2021-01-01", "")
	file := "id;Vorname;Nachname;Eintritt\n" + erika.ID + ";Erica;Muster;2020-01-01\n"
	p := e.preview(form{file: file})
	if _, err := e.members.Update(ctx, by, other.ID, members.Changes{GivenName: ptr("Maximilian")}); err != nil {
		t.Fatal(err)
	}
	if rec := e.post(importPath, form{file: file, digest: p.Digest}); rec.Code != 200 {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
}

// A change of a recognized member after the digest was checked, here
// while the leave guard runs, is not overwritten: 409 digest_mismatch and
// nothing of the import is written (acceptance 8).
func TestRegisterChangedAfterDigest(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	erika := e.add("Erika", "Muster", "2020-01-01", "")
	future := year(1) + "-01-31"
	file := "id;Vorname;Nachname;Eintritt;Austritt\n" + erika.ID + ";Erica;Muster;2020-01-01;" + future + "\n;Neu;Muster;2024-01-01;\n"
	p := e.preview(form{file: file})
	if p.Updated != 1 || p.New != 1 {
		t.Fatalf("preview: %+v", p)
	}
	var before string
	e.members.SetLeaveGuard(func(context.Context, audit.Actor, string, string) error {
		if _, err := e.members.Update(ctx, by, erika.ID, members.Changes{GivenName: ptr("Erike")}); err != nil {
			t.Fatal(err)
		}
		before = e.snapshot()
		return nil
	})
	if rec := e.post(importPath, form{file: file, digest: p.Digest}); rec.Code != http.StatusConflict || errorCode(t, rec) != "digest_mismatch" {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	if before == "" || e.snapshot() != before || len(e.entries(ActionMembers)) != 0 {
		t.Fatal("refused import changed the store")
	}
	if got := e.register(); fmt.Sprint(got) != "[Erike Muster 2020-01-01  active]" {
		t.Fatalf("register: %q", got)
	}
}

// Leaving dates of an import pass the leave guard before anything
// changes: 403 forbidden and 409 last_admin leave the register as it was;
// after a done import the after-leave hook runs (acceptance 6, 7).
func TestImportLeaveGuard(t *testing.T) {
	for _, tt := range []struct {
		guard  error
		status int
		code   string
	}{
		{access.ErrForbidden, http.StatusForbidden, "forbidden"},
		{fmt.Errorf("leave guard: %w", members.ErrLastAdmin), http.StatusConflict, "last_admin"},
		{nil, http.StatusOK, ""},
	} {
		t.Run(fmt.Sprint(tt.status), func(t *testing.T) {
			e := newEnv(t)
			erika := e.add("Erika", "Muster", "2020-01-01", "")
			stay := e.add("Max", "Muster", "2021-01-01", "")
			var guarded, after []string
			e.members.SetLeaveGuard(func(_ context.Context, by audit.Actor, id string, leftOn string) error {
				guarded = append(guarded, fmt.Sprintf("%s %s %v", by.ID, id, leftOn != ""))
				return tt.guard
			})
			e.members.SetAfterLeave(func(_ context.Context, id string) error { after = append(after, id); return nil })
			today := e.now.Format("2006-01-02")
			file := "id;Vorname;Nachname;Eintritt;Austritt\n" + erika.ID + ";Erika;Muster;2020-01-01;" + today + "\n" +
				stay.ID + ";Maximilian;Muster;2021-01-01;\n;Neu;Muster;2024-01-01;\n"
			before := e.snapshot()
			rec := e.importFile(form{file: file})
			if fmt.Sprint(guarded) != fmt.Sprintf("[%s %s true]", admin, erika.ID) {
				t.Fatalf("guard calls: %v", guarded)
			}
			if tt.guard != nil {
				if rec.Code != tt.status || strings.TrimSpace(rec.Body.String()) != `{"error":"`+tt.code+`"}` {
					t.Fatalf("import: %d %s", rec.Code, rec.Body)
				}
				if e.snapshot() != before || len(after) != 0 {
					t.Fatal("refused import changed the store")
				}
				return
			}
			if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"created":1,"updated":2,"skipped":0}` {
				t.Fatalf("import: %d %s", rec.Code, rec.Body)
			}
			if fmt.Sprint(after) != fmt.Sprintf("[%s]", erika.ID) {
				t.Fatalf("after-leave calls: %v", after)
			}
			leaves := e.entries(members.ActionLeave)
			if l := leaves[len(leaves)-1]; l.Target.ID != erika.ID || fmt.Sprint(l.Details) != "map[source:import]" {
				t.Fatalf("member.leave: %+v", l)
			}
			if got := e.register(); fmt.Sprint(got) != "[Erika Muster 2020-01-01 "+today+" left Maximilian Muster 2021-01-01  active Neu Muster 2024-01-01  active]" {
				t.Fatalf("register: %q", got)
			}
		})
	}
}

// An update that fails in the transaction after the first one rolls back
// everything (acceptance 9).
func TestUpdateFailureRollsBack(t *testing.T) {
	e := newEnv(t)
	erika := e.add("Erika", "Muster", "2020-01-01", "")
	maxM := e.add("Max", "Muster", "2021-01-01", "")
	if _, err := e.st.DB().Exec(`CREATE TRIGGER test_fail_update BEFORE UPDATE ON members WHEN NEW.given_name = 'Boom' BEGIN SELECT RAISE(ABORT, 'test: update fails'); END`); err != nil {
		t.Fatal(err)
	}
	before := e.snapshot()
	file := "id;Vorname;Nachname;Eintritt\n;Neu;Muster;2024-01-01\n" + erika.ID + ";Erica;Muster;2020-01-01\n" + maxM.ID + ";Boom;Muster;2021-01-01\n"
	if rec := e.importFile(form{file: file}); rec.Code != http.StatusInternalServerError {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	if e.snapshot() != before || len(e.entries(ActionMembers)) != 0 {
		t.Fatal("failed import left members, changes or entries")
	}
}

// Changes are listed up to MaxChanges, each value cut to MaxCell
// characters.
func TestAddChange(t *testing.T) {
	p := &Preview{Changes: []Change{}}
	long := strings.Repeat("ä", MaxCell+1)
	for i := range MaxChanges + 1 {
		p.addChange(i+2, FieldGivenName, long, "Erika")
	}
	if len(p.Changes) != MaxChanges || !p.ChangesTruncated {
		t.Fatalf("%d changes, truncated %v", len(p.Changes), p.ChangesTruncated)
	}
	if c := p.Changes[0]; len([]rune(c.Old)) != MaxCell+1 || !strings.HasSuffix(c.Old, "…") || c.New != "Erika" {
		t.Fatalf("change: %+v", c)
	}
}

// Logs never hold a value, a name or an id of the file or the register;
// the audit log holds field names and numbers only (acceptance 10).
// Not parallel: it replaces the default logger, which members uses.
func TestUpdatesLeaveNoValuesInLogs(t *testing.T) {
	logs := &syncBuffer{}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })

	e := newEnv(t)
	ottokar := e.add("Ottokar", "Quirinius", "2001-02-03", "")
	gone := e.add("Ygritte", "Wolkenstein", "1998-07-06", year(-1)+"-05-04")
	e.members.SetAfterLeave(func(context.Context, string) error { return fmt.Errorf("hook fails") })
	unknown := "bbbbbbbb-0000-4000-8000-000000000009"
	file := "id;Vorname;Nachname;Eintritt;Austritt\n" + ottokar.ID + ";Zebulon;Xanthippe;2001-02-03;" + year(1) + "-01-31\n" +
		unknown + ";Kunigunde;Pfefferkorn;1999-08-07;\n" + gone.ID + ";Ygritte;Wolkenstein;1998-07-06;" + year(-1) + "-05-04\n"
	p := e.preview(form{file: file})
	if p.Updated != 1 || len(p.Changes) != 3 {
		t.Fatalf("preview: %+v", p)
	}
	if rec := e.post(importPath, form{file: file, digest: p.Digest}); rec.Code != 200 {
		t.Fatalf("import: %d %s", rec.Code, rec.Body)
	}
	// Errors of all kinds.
	bad := file + gone.ID + ";Ygritte;Wolkenstein;1998-07-06;\nE-" + unknown + ";Kunigunde;Pfefferkorn;1999-08-07;\n"
	e.post(previewPath, form{file: bad})
	e.post(importPath, form{file: bad, digest: p.Digest})
	e.members.SetLeaveGuard(func(context.Context, audit.Actor, string, string) error { return members.ErrLastAdmin })
	file2 := "id;Vorname;Nachname;Eintritt;Austritt\n" + ottokar.ID + ";Zebulon;Xanthippe;2001-02-03;" + year(1) + "-02-28\n"
	e.importFile(form{file: file2})

	all, err := e.log.List(context.Background(), audit.Filter{Limit: audit.MaxLimit})
	if err != nil {
		t.Fatal(err)
	}
	var details []map[string]string
	for _, r := range all {
		details = append(details, r.Details)
	}
	entries, _ := json.Marshal(details)
	secrets := []string{"Zebulon", "Xanthippe", "Ottokar", "Quirinius", "Kunigunde", "Pfefferkorn", "Ygritte", "Wolkenstein", "1999-08-07", "2001-02-03", "1998-07-06"}
	for _, secret := range secrets {
		if strings.Contains(string(entries), secret) {
			t.Errorf("audit details hold %q", secret)
		}
	}
	for _, secret := range append(secrets, ottokar.ID, gone.ID, unknown) {
		for name, text := range map[string]string{"default log": logs.String(), "service log": e.logs.String()} {
			if strings.Contains(text, secret) {
				t.Errorf("%s holds %q", name, secret)
			}
		}
	}
	if !strings.Contains(e.logs.String(), "updated=1") {
		t.Fatalf("no import in the log: %s", e.logs)
	}
}
