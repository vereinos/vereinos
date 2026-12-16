package dataexport

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/modcall"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

var anna = Person{AccountID: "acc-anna", MemberID: "mem-anna", DisplayName: "Anna"}

func TestZipHoldsEveryPart(t *testing.T) {
	s := newSigner(t)
	alpha, beta := newFakeModule(t, s, "alpha"), newFakeModule(t, s, "beta")
	beta.files = []fakeFile{{ID: "f1.pdf", Name: "Bescheid.pdf", Body: []byte("%PDF one")}, {ID: "F_2", Name: "Foto", Body: []byte("jpeg bytes")}}
	e := newEnv(t, s, beta.module(), alpha.module())
	e.dirx.add(anna, CoreData{Member: &Member{ID: anna.MemberID, GivenName: "Anna", FamilyName: "Imkerin", JoinedOn: "2020-01-01"},
		Account: &Account{ID: anna.AccountID, DisplayName: "Anna", Passkeys: []Passkey{{Name: "Laptop"}}, TOTP: true}, Roles: []Role{{ID: "kasse", Name: "Kasse"}}})

	st, entries := e.run(t, anna.AccountID, anna)

	want := []string{"bericht.html", "report.html", "manifest.json", "core/person.json", "core/records.json",
		"modules/alpha/export.json", "modules/alpha/records.json", "modules/beta/export.json", "modules/beta/records.json",
		"modules/beta/files/f1.pdf", "modules/beta/files/F_2"}
	got := make([]string, 0, len(entries))
	for k := range entries {
		got = append(got, k)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("entries = %v, want %v", got, want)
	}
	if !bytes.Equal(entries["modules/beta/export.json"], beta.exportBody()) || !bytes.Equal(entries["modules/alpha/export.json"], alpha.exportBody()) {
		t.Fatal("export.json differs from the answer of the module")
	}
	if !bytes.Equal(entries["modules/beta/records.json"], beta.recordsBody()) {
		t.Fatal("records.json differs from the answer of the module")
	}
	if string(entries["modules/beta/files/f1.pdf"]) != "%PDF one" {
		t.Fatal("file content differs")
	}
	if err := vosconform.Validate(vosconform.RecordsV2, entries["core/records.json"]); err != nil {
		t.Fatalf("core/records.json: %v", err)
	}

	var man struct {
		Parts []struct {
			Part, Status string
		}
		Entries []manifestEntry
	}
	if err := json.Unmarshal(entries["manifest.json"], &man); err != nil {
		t.Fatal(err)
	}
	if len(man.Entries) != len(entries)-1 {
		t.Fatalf("manifest lists %d entries, ZIP has %d besides it", len(man.Entries), len(entries)-1)
	}
	for _, me := range man.Entries {
		sum := sha256.Sum256(entries[me.Name])
		if hex.EncodeToString(sum[:]) != me.SHA256 || int64(len(entries[me.Name])) != me.Size {
			t.Errorf("manifest entry %s does not match", me.Name)
		}
	}
	if len(man.Parts) != 3 || man.Parts[0].Part != "core" || man.Parts[1].Part != "modules/alpha" || man.Parts[2].Part != "modules/beta" {
		t.Fatalf("manifest parts = %+v", man.Parts)
	}
	if st.Done != 3 || st.Total != 3 || len(st.Parts) != 3 || st.Parts[2] != (Part{Module: "beta", Status: PartOK}) {
		t.Fatalf("status = %+v", st)
	}

	var person personJSON
	if err := json.Unmarshal(entries["core/person.json"], &person); err != nil {
		t.Fatal(err)
	}
	if person.Member == nil || person.Member.FamilyName != "Imkerin" || person.Account == nil || !person.Account.TOTP || len(person.Roles) != 1 {
		t.Fatalf("person.json = %s", entries["core/person.json"])
	}
	for _, lang := range []string{"bericht.html", "report.html"} {
		html := string(entries[lang])
		for _, want := range []string{"Imkerverein Test", "Anna", "modules/beta/files/f1.pdf", "Bescheid.pdf", "Purpose of beta", "vorstand@verein.test"} {
			if !strings.Contains(html, want) {
				t.Errorf("%s misses %q", lang, want)
			}
		}
	}
	if !strings.Contains(string(entries["bericht.html"]), "Art. 16") || !strings.Contains(string(entries["report.html"]), "Art. 16") {
		t.Error("report misses the rights of Art. 16–21")
	}
}

func TestModuleFailuresStayInTheReport(t *testing.T) {
	tests := []struct {
		name   string
		setup  func(fm *fakeModule) Module
		status string
		code   string
		de, en string
	}{
		{"unreachable", func(fm *fakeModule) Module {
			m := fm.module()
			fm.srv.Close()
			return m
		}, PartUnreachable, "", "nicht erreichbar", "not reachable"},
		{"no upstream (stopped)", func(fm *fakeModule) Module {
			m := fm.module()
			m.Upstream = ""
			return m
		}, PartUnreachable, "", "nicht erreichbar", "not reachable"},
		{"503", func(fm *fakeModule) Module {
			fm.export = func(w http.ResponseWriter) {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"error":"unavailable"}`))
			}
			return fm.module()
		}, PartError, "unavailable", "Fehler im Modul", "error in the module"},
		{"contract violated", func(fm *fakeModule) Module {
			fm.export = func(w http.ResponseWriter) {
				_, _ = w.Write([]byte(`{"contract":"vos-export.v1","module":"gamma","data":{},"extra":1}`))
			}
			return fm.module()
		}, PartInvalid, "", "ungültige Antwort", "invalid answer"},
		{"wrong module", func(fm *fakeModule) Module {
			fm.export = func(w http.ResponseWriter) {
				_, _ = w.Write([]byte(`{"contract":"vos-export.v1","module":"alpha","data":{}}`))
			}
			return fm.module()
		}, PartInvalid, "", "ungültige Antwort", "invalid answer"},
		{"larger than 32 MiB", func(fm *fakeModule) Module {
			fm.export = func(w http.ResponseWriter) {
				_, _ = w.Write(bytes.Repeat([]byte(" "), modcall.MaxExportBody+1))
			}
			return fm.module()
		}, PartTooLarge, "", "zu groß", "too large"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newSigner(t)
			alpha, gamma := newFakeModule(t, s, "alpha"), newFakeModule(t, s, "gamma")
			e := newEnv(t, s, alpha.module(), tt.setup(gamma))
			st, entries := e.run(t, anna.AccountID, anna)
			if len(st.Parts) != 3 || st.Parts[1].Status != PartOK || st.Parts[2] != (Part{Module: "gamma", Status: tt.status, Error: tt.code}) {
				t.Fatalf("parts = %+v", st.Parts)
			}
			if _, ok := entries["modules/gamma/export.json"]; ok {
				t.Fatal("export of the failed module is in the ZIP")
			}
			for file, want := range map[string]string{"bericht.html": tt.de, "report.html": tt.en} {
				html := string(entries[file])
				if !strings.Contains(html, "Modul gamma (gamma)") && !strings.Contains(html, "Module gamma (gamma)") {
					t.Fatalf("%s does not name the module", file)
				}
				if !strings.Contains(html, want) {
					t.Fatalf("%s misses the status %q", file, want)
				}
				if tt.code != "" && !strings.Contains(html, tt.code) {
					t.Fatalf("%s misses the error code", file)
				}
				if !strings.Contains(html, "Module alpha") && !strings.Contains(html, "Modul alpha") {
					t.Fatalf("%s misses the other module", file)
				}
			}
		})
	}
}

func TestMissingRecordsKeepTheData(t *testing.T) {
	s := newSigner(t)
	alpha := newFakeModule(t, s, "alpha")
	alpha.records = func(w http.ResponseWriter) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"not_found"}`))
	}
	e := newEnv(t, s, alpha.module())
	st, entries := e.run(t, anna.AccountID, anna)
	if st.Parts[1].Status != PartOK {
		t.Fatalf("parts = %+v", st.Parts)
	}
	if _, ok := entries["modules/alpha/export.json"]; !ok {
		t.Fatal("export missing")
	}
	if _, ok := entries["modules/alpha/records.json"]; ok {
		t.Fatal("records.json without an answer")
	}
	if !strings.Contains(string(entries["bericht.html"]), "Zwecke/Fristen nicht verfügbar") || !strings.Contains(string(entries["report.html"]), "Purposes/retention not available") {
		t.Fatal("report does not say that purposes are missing")
	}
}

// TestRecordsV2: a module in vos-records.v2 keeps its purposes in the
// report, and records.json is its whole answer.
func TestRecordsV2(t *testing.T) {
	s := newSigner(t)
	alpha := newFakeModule(t, s, "alpha")
	alpha.purpose = "Kartenanzeige"
	var v map[string]any
	if err := json.Unmarshal(alpha.recordsBody(), &v); err != nil {
		t.Fatal(err)
	}
	v["contract"], v["toms"] = vosconform.RecordsV2, []any{}
	rec := v["records"].([]any)[0].(map[string]any)
	rec["recipient_categories"], rec["third_country_transfers"] = []string{"internal"}, []any{}
	body, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	alpha.records = func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}
	e := newEnv(t, s, alpha.module())
	_, entries := e.run(t, anna.AccountID, anna)
	if !bytes.Equal(entries["modules/alpha/records.json"], body) {
		t.Fatalf("records.json = %s", entries["modules/alpha/records.json"])
	}
	if !strings.Contains(string(entries["bericht.html"]), "Kartenanzeige (de)") || strings.Contains(string(entries["bericht.html"]), "Zwecke/Fristen nicht verfügbar") {
		t.Fatal("report misses the purposes of the v2 module")
	}
}

// TestReportShowsV2: the report shows the categories of recipients and
// the transfers of the core and of a module in v2, as text; a module in v1
// gets none of these rows.
func TestReportShowsV2(t *testing.T) {
	s := newSigner(t)
	alpha := newFakeModule(t, s, "alpha")
	var v map[string]any
	if err := json.Unmarshal(alpha.recordsBody(), &v); err != nil {
		t.Fatal(err)
	}
	tx := func(de, en string) map[string]string { return map[string]string{"de": de, "en": en} }
	v["contract"], v["toms"] = vosconform.RecordsV2, []any{}
	rec := v["records"].([]any)[0].(map[string]any)
	rec["recipient_categories"] = []string{"internal", "processor"}
	rec["third_country_transfers"] = []any{map[string]any{"country": "CH", "recipient": tx("Kartendienst", "Map service"),
		"safeguard": "scc", "details": tx("<b>fett</b>", "<b>bold</b>")}}
	body, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	alpha.records = func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}
	beta := newFakeModule(t, s, "beta")
	e := newEnvWith(t, s, fakeSections(""), alpha.module(), beta.module())
	e.dirx.add(anna, CoreData{})
	_, entries := e.run(t, anna.AccountID, anna)

	// part is the section of the report under the heading h.
	part := func(t *testing.T, html, h string) string {
		t.Helper()
		_, rest, ok := strings.Cut(html, "<h2>"+h+"</h2>")
		if !ok {
			t.Fatalf("no section %q", h)
		}
		rest, _, _ = strings.Cut(rest, "<h2>")
		return rest
	}
	for _, c := range []struct {
		file, push, alpha, beta string
		want                    []string
		wantAlpha               []string
	}{
		{"bericht.html", "Kern: Push-Geräte", "Modul alpha (alpha)", "Modul beta (beta)",
			[]string{"<dt>Drittlandübermittlung</dt><dd><dl class=\"transfer\">\n<dt>Land</dt><dd>US</dd>", "<dt>Garantie</dt><dd>Angemessenheitsbeschluss (Art. 45 DSGVO)</dd>", "<dt>Empfängerkategorien</dt><dd>Dritte in eigener Verantwortung</dd>", "<dt>Drittlandübermittlung</dt><dd>Keine</dd>", "<dt>Empfängerkategorien</dt><dd>Keine</dd>"},
			[]string{"<dd>Berechtigte Personen im Verein, Auftragsverarbeiter</dd>", "<dd>CH</dd>", "<dd>Kartendienst</dd>", "<dd>Standardvertragsklauseln (Art. 46 Abs. 2 lit. c DSGVO)</dd>", "<dd>&lt;b&gt;fett&lt;/b&gt;</dd>"}},
		{"report.html", "Core: push devices", "Module alpha (alpha)", "Module beta (beta)",
			[]string{"<dt>Transfers to third countries</dt><dd><dl class=\"transfer\">\n<dt>Country</dt><dd>US</dd>", "<dt>Safeguard</dt><dd>Adequacy decision (Art. 45 GDPR)</dd>", "<dt>Categories of recipients</dt><dd>Third parties acting as controllers</dd>", "<dt>Transfers to third countries</dt><dd>None</dd>", "<dt>Categories of recipients</dt><dd>None</dd>"},
			[]string{"<dd>Authorised persons in the club, Processors</dd>", "<dd>Map service</dd>", "<dd>Standard contractual clauses (Art. 46(2)(c) GDPR)</dd>", "<dd>&lt;b&gt;bold&lt;/b&gt;</dd>"}},
	} {
		t.Run(c.file, func(t *testing.T) {
			html := string(entries[c.file])
			push := part(t, html, c.push)
			for _, w := range c.want {
				if !strings.Contains(push, w) {
					t.Errorf("push section misses %q:\n%s", w, push)
				}
			}
			a := part(t, html, c.alpha)
			for _, w := range c.wantAlpha {
				if !strings.Contains(a, w) {
					t.Errorf("v2 module misses %q:\n%s", w, a)
				}
			}
			if strings.Contains(a, "<b>") {
				t.Error("markup of the module not escaped")
			}
			b := part(t, html, c.beta)
			if !strings.Contains(b, "<div class=\"record\">") || strings.Contains(b, "transfer") || strings.Count(b, "<dt>") != 5 {
				t.Errorf("v1 module shows rows of v2:\n%s", b)
			}
		})
	}
}

func TestFileNamesNeverBecomePaths(t *testing.T) {
	s := newSigner(t)
	alpha := newFakeModule(t, s, "alpha")
	alpha.files = []fakeFile{
		{ID: "one", Name: "../../etc/passwd", Body: []byte("one")},
		{ID: "two", Name: `a\b`, Body: []byte("two")},
		{ID: "bad", Name: "Prüfsumme", Body: []byte("bad"), SHA256: strings.Repeat("0", 64)},
		{ID: "big", Name: "Groß", Body: bytes.Repeat([]byte("x"), 100)},
	}
	e := newEnv(t, s, alpha.module())
	e.m.maxFile = 50
	st, entries := e.run(t, anna.AccountID, anna)
	for name := range entries {
		if strings.HasPrefix(name, "/") || strings.Contains(name, "..") || strings.Contains(name, `\`) {
			t.Errorf("entry %q", name)
		}
	}
	for _, want := range []string{"modules/alpha/files/one", "modules/alpha/files/two"} {
		if _, ok := entries[want]; !ok {
			t.Errorf("entry %s missing in %s", want, names(entries))
		}
	}
	for _, not := range []string{"modules/alpha/files/bad", "modules/alpha/files/big"} {
		if _, ok := entries[not]; ok {
			t.Errorf("entry %s is in the ZIP", not)
		}
	}
	if st.Parts[1].Status != PartFilesIncomplete {
		t.Fatalf("parts = %+v", st.Parts)
	}
	html := string(entries["bericht.html"])
	if !strings.Contains(html, "../../etc/passwd") || !strings.Contains(html, `a\b`) || !strings.Contains(html, "Größe oder Prüfsumme") || !strings.Contains(html, "zu groß, nicht enthalten") {
		t.Fatal("report does not list the files with their state")
	}
}

func TestTooLargeFilesOfAModule(t *testing.T) {
	s := newSigner(t)
	alpha := newFakeModule(t, s, "alpha")
	alpha.files = []fakeFile{{ID: "a", Name: "a", Body: bytes.Repeat([]byte("a"), 40)}, {ID: "b", Name: "b", Body: bytes.Repeat([]byte("b"), 40)}}
	e := newEnv(t, s, alpha.module())
	e.m.maxModuleFiles = 60
	st, entries := e.run(t, anna.AccountID, anna)
	if _, ok := entries["modules/alpha/files/a"]; !ok {
		t.Fatal("first file missing")
	}
	if _, ok := entries["modules/alpha/files/b"]; ok {
		t.Fatal("second file over the module limit is in the ZIP")
	}
	if st.Parts[1].Status != PartTooLarge {
		t.Fatalf("parts = %+v", st.Parts)
	}
}

func TestTargetsAreEscaped(t *testing.T) {
	s := newSigner(t)
	alpha := newFakeModule(t, s, "alpha")
	alpha.files = []fakeFile{{ID: "doc-1.v2_x", Name: "x", Body: []byte("x")}}
	e := newEnv(t, s, alpha.module())
	e.run(t, anna.AccountID, anna)
	sub := subjects{}.Subject("alpha", anna.AccountID)
	want := []string{
		"/vos/export?subject=sub+alpha%2Bacc-anna%2F%3D%26",
		modcall.RecordsPath,
		"/vos/export/files/doc-1.v2_x?subject=sub+alpha%2Bacc-anna%2F%3D%26",
	}
	if got := alpha.calls(); !slices.Equal(got, want) {
		t.Fatalf("raw targets = %q, want %q", got, want)
	}
	if want[0] != modcall.ExportTarget(sub, modcall.SubjectAccount) || want[2] != modcall.ExportFileTarget("doc-1.v2_x", sub, modcall.SubjectAccount) {
		t.Fatal("targets differ from the modcall helpers")
	}
}

func TestReportEscapesModuleTexts(t *testing.T) {
	s := newSigner(t)
	alpha := newFakeModule(t, s, "alpha")
	alpha.purpose = `<script>alert(1)</script>`
	alpha.files = []fakeFile{{ID: "f", Name: `<img src=x onerror=alert(1)>`, Body: []byte("f")}}
	e := newEnv(t, s, alpha.module())
	e.dirx.add(anna, CoreData{})
	_, entries := e.run(t, anna.AccountID, anna)
	for _, file := range []string{"bericht.html", "report.html"} {
		html := string(entries[file])
		if strings.Contains(strings.ToLower(html), "<script") || strings.Contains(html, "<img") {
			t.Fatalf("%s holds markup of the module", file)
		}
		if !strings.Contains(html, "&lt;script&gt;alert(1)&lt;/script&gt;") {
			t.Fatalf("%s does not show the purpose as text", file)
		}
		for _, ext := range []string{"http://", "https://", "src=\"", "href=", "@import", "url("} {
			if strings.Contains(html, ext) {
				t.Fatalf("%s holds %q", file, ext)
			}
		}
	}
}

func TestMemberWithoutAccount(t *testing.T) {
	s := newSigner(t)
	alpha := newFakeModule(t, s, "alpha")
	e := newEnv(t, s, alpha.module())
	bert := Person{MemberID: "mem-bert", DisplayName: "Bert Beispiel"}
	e.dirx.add(bert, CoreData{Member: &Member{ID: bert.MemberID, GivenName: "Bert", FamilyName: "Beispiel"}})
	ctx := context.Background()
	for _, ent := range []audit.Entry{
		{Actor: audit.Actor{Type: audit.ActorUser, ID: "acc-admin"}, Action: "member.update", Target: audit.Target{Type: "member", ID: bert.MemberID}, Details: map[string]string{"fields": "family_name"}},
		{Actor: audit.Actor{Type: audit.ActorUser, ID: bert.MemberID}, Action: "member.test", Target: audit.Target{Type: "member", ID: "mem-other"}},
	} {
		if _, err := e.audit.Append(ctx, ent); err != nil {
			t.Fatal(err)
		}
	}

	st, entries := e.run(t, "acc-admin", bert)
	if len(alpha.calls()) != 0 {
		t.Fatalf("a module was asked: %v", alpha.calls())
	}
	if !st.NoAccount || len(st.Parts) != 1 || st.Total != 1 {
		t.Fatalf("status = %+v", st)
	}
	if !strings.Contains(string(entries["bericht.html"]), "Kein Zugang – nur Module, die Mitglieder auch ohne Zugang kennen") || !strings.Contains(string(entries["report.html"]), "No account") {
		t.Fatal("report misses the note")
	}
	var person struct {
		Audit []map[string]any `json:"audit"`
	}
	if err := json.Unmarshal(entries["core/person.json"], &person); err != nil {
		t.Fatal(err)
	}
	if raw := string(entries["core/person.json"]); strings.Contains(raw, "acc-admin") || strings.Contains(raw, "fields") || strings.Contains(raw, "mem-other") {
		t.Fatalf("person.json leaks: %s", entries["core/person.json"])
	}
	var actors []string
	for _, a := range person.Audit {
		if _, ok := a["details"]; ok {
			t.Fatal("audit entry with details")
		}
		if _, ok := a["target_id"]; ok {
			t.Fatal("audit entry with target id")
		}
		if a["action"] == "member.update" || a["action"] == "member.test" {
			actors = append(actors, a["actor_id"].(string))
		}
	}
	if !slices.Equal(actors, []string{bert.MemberID, otherActor}) {
		t.Fatalf("actors = %v", actors)
	}
}

func TestAuditPagesThroughEveryEntry(t *testing.T) {
	s := newSigner(t)
	e := newEnv(t, s)
	ctx := context.Background()
	for range auditPage + 3 {
		if _, err := e.audit.Append(ctx, audit.Entry{Actor: audit.Actor{Type: audit.ActorUser, ID: anna.AccountID}, Action: "test.action"}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := e.m.auditOf(ctx, anna)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != auditPage+3 {
		t.Fatalf("%d entries", len(got))
	}
}

func TestOnePerPersonAndExpiry(t *testing.T) {
	s := newSigner(t)
	alpha := newFakeModule(t, s, "alpha")
	e := newEnv(t, s, alpha.module())
	ctx := context.Background()
	if _, err := e.m.Start(ctx, anna.AccountID, anna); err != nil {
		t.Fatal(err)
	}
	if _, err := e.m.Start(ctx, anna.AccountID, anna); !errors.Is(err, ErrExists) {
		t.Fatalf("second Start = %v", err)
	}
	st := e.wait(t, anna.AccountID, anna)
	if !st.ExpiresAt.Equal(e.clock.now().Add(TTL)) {
		t.Fatalf("expires = %v", st.ExpiresAt)
	}
	zips, _ := filepath.Glob(filepath.Join(e.dir, "*.zip"))
	if len(zips) != 1 {
		t.Fatalf("zips = %v", zips)
	}
	info, err := os.Stat(zips[0])
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("ZIP mode = %v, %v", info.Mode(), err)
	}
	if dinfo, err := os.Stat(e.dir); err != nil || dinfo.Mode().Perm() != 0o700 {
		t.Fatalf("directory mode = %v, %v", dinfo.Mode(), err)
	}
	// Downloads are allowed more than once in the time.
	e.zip(t, anna.AccountID, anna)
	e.clock.add(TTL - time.Second)
	e.zip(t, anna.AccountID, anna)
	if _, err := e.m.Start(ctx, anna.AccountID, anna); !errors.Is(err, ErrExists) {
		t.Fatalf("Start with a ready job = %v", err)
	}

	e.clock.add(time.Second)
	if _, _, err := e.m.Open(ctx, anna.AccountID, anna); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Open after 24 h = %v", err)
	}
	if _, err := os.Stat(zips[0]); !os.IsNotExist(err) {
		t.Fatal("ZIP still there after 24 h")
	}
	if _, err := e.m.Get(ctx, anna.AccountID, anna); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get after 24 h = %v", err)
	}
	// Now a new job may start.
	if _, err := e.m.Start(ctx, anna.AccountID, anna); err != nil {
		t.Fatal(err)
	}
	e.wait(t, anna.AccountID, anna)
	if err := e.m.Delete(ctx, anna.AccountID, anna); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(e.dir); len(left) != 0 {
		t.Fatalf("files left after DELETE: %v", left)
	}
	if _, _, err := e.m.Open(ctx, anna.AccountID, anna); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Open after DELETE = %v", err)
	}
	if err := e.m.Delete(ctx, anna.AccountID, anna); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second DELETE = %v", err)
	}

	var actions []string
	for _, r := range e.auditEntries(t) {
		actions = append(actions, r.Action)
		if r.Target != (audit.Target{Type: "principal", ID: anna.AccountID}) {
			t.Errorf("%s has target %+v", r.Action, r.Target)
		}
	}
	want := []string{"dataexport.requested", "dataexport.completed", "dataexport.downloaded", "dataexport.downloaded", "dataexport.expired",
		"dataexport.requested", "dataexport.completed", "dataexport.deleted"}
	if !slices.Equal(actions, want) {
		t.Fatalf("audit = %v, want %v", actions, want)
	}
}

func TestPrepareEmptiesTheDirectoryAndSweepRemovesStrays(t *testing.T) {
	s := newSigner(t)
	e := newEnv(t, s)
	for _, name := range []string{"old.zip", "left.tmp"} {
		if err := os.WriteFile(filepath.Join(e.dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(e.dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(e.dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := e.m.Prepare(); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(e.dir); len(left) != 0 {
		t.Fatalf("left after Prepare: %v", left)
	}
	if info, _ := os.Stat(e.dir); info.Mode().Perm() != 0o700 {
		t.Fatalf("mode %v", info.Mode())
	}
	if err := os.WriteFile(filepath.Join(e.dir, "stray.zip"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.m.Sweep(context.Background())
	if left, _ := os.ReadDir(e.dir); len(left) != 0 {
		t.Fatalf("left after Sweep: %v", left)
	}
}

func TestAtMostTwoJobsRun(t *testing.T) {
	s := newSigner(t)
	alpha := newFakeModule(t, s, "alpha")
	alpha.block = make(chan struct{})
	e := newEnv(t, s, alpha.module())
	ctx := context.Background()
	persons := []Person{{AccountID: "a1"}, {AccountID: "a2"}, {AccountID: "a3"}}
	for _, p := range persons {
		if _, err := e.m.Start(ctx, p.AccountID, p); err != nil {
			t.Fatal(err)
		}
	}
	count := func() (running, queued int) {
		for _, p := range persons {
			st, err := e.m.Get(ctx, p.AccountID, p)
			if err != nil {
				t.Fatal(err)
			}
			switch st.Status {
			case StatusRunning:
				running++
			case StatusQueued:
				queued++
			}
		}
		return
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		running, queued := count()
		if running == 2 && queued == 1 && len(alpha.calls()) == 2 {
			break
		}
		if running > 2 {
			t.Fatalf("%d jobs run at once", running)
		}
		if time.Now().After(deadline) {
			t.Fatalf("running %d, queued %d, calls %d", running, queued, len(alpha.calls()))
		}
		time.Sleep(10 * time.Millisecond)
	}
	close(alpha.block)
	for _, p := range persons {
		if st := e.wait(t, p.AccountID, p); st.Status != StatusReady {
			t.Fatalf("job of %s = %+v", p.AccountID, st)
		}
	}
}

func TestDeleteStopsARunningJob(t *testing.T) {
	s := newSigner(t)
	alpha := newFakeModule(t, s, "alpha")
	alpha.block = make(chan struct{})
	e := newEnv(t, s, alpha.module())
	ctx := context.Background()
	if _, err := e.m.Start(ctx, anna.AccountID, anna); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for len(alpha.calls()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("module not called")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := e.m.Delete(ctx, anna.AccountID, anna); err != nil {
		t.Fatal(err)
	}
	close(alpha.block)
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	e.m.Run(cctx) // waits for the job
	if left, _ := os.ReadDir(e.dir); len(left) != 0 {
		t.Fatalf("files left: %v", left)
	}
	if _, err := e.m.Get(ctx, anna.AccountID, anna); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get = %v", err)
	}
}

func TestNothingPersonalInLogsAndAudit(t *testing.T) {
	s := newSigner(t)
	alpha, beta := newFakeModule(t, s, "alpha"), newFakeModule(t, s, "beta")
	alpha.files = []fakeFile{{ID: "secretfile", Name: "Diagnose-Anna.pdf", Body: []byte("GEHEIMER INHALT")}, {ID: "badfile", Name: "Kaputt-Anna.pdf", Body: []byte("x"), SHA256: strings.Repeat("1", 64)}}
	alpha.data = `{"note":"GEHEIME NOTIZ"}`
	gone := beta.module()
	beta.srv.Close()
	e := newEnv(t, s, alpha.module(), gone)
	e.run(t, anna.AccountID, anna)

	sub := subjects{}.Subject("alpha", anna.AccountID)
	var audits bytes.Buffer
	for _, r := range e.auditEntries(t) {
		b, _ := json.Marshal(r)
		audits.Write(b)
		if r.Action == "dataexport.completed" {
			if r.Details["result"] != StatusReady || r.Details[PartFilesIncomplete] != "1" || r.Details[PartUnreachable] != "1" || r.Details[PartOK] != "1" {
				t.Fatalf("completed details = %v", r.Details)
			}
		}
	}
	logs := e.logs.String()
	if !strings.Contains(logs, "modcall: call") {
		t.Fatal("the debug log is empty; the test checks nothing")
	}
	for _, secret := range []string{sub, "subject=", "Diagnose-Anna", "Kaputt-Anna", "secretfile", "GEHEIM", "Anna", "acc-anna", "/vos/export"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q", secret)
		}
		if secret != "acc-anna" && strings.Contains(audits.String(), secret) {
			t.Errorf("audit holds %q", secret)
		}
	}
}

func TestJobsAreSeparateByRequester(t *testing.T) {
	s := newSigner(t)
	alpha := newFakeModule(t, s, "alpha")
	e := newEnv(t, s, alpha.module())
	ctx := context.Background()
	// The admin's job for Anna blocks neither her own job nor the other way.
	if _, err := e.m.Start(ctx, "acc-admin", anna); err != nil {
		t.Fatal(err)
	}
	if _, err := e.m.Start(ctx, anna.AccountID, anna); err != nil {
		t.Fatalf("own Start beside the admin's job = %v", err)
	}
	if _, err := e.m.Start(ctx, "acc-admin", anna); !errors.Is(err, ErrExists) {
		t.Fatalf("second Start of the admin = %v", err)
	}
	e.wait(t, "acc-admin", anna)
	e.wait(t, anna.AccountID, anna)
	if err := e.m.Delete(ctx, "acc-admin", anna); err != nil {
		t.Fatal(err)
	}
	if _, err := e.m.Get(ctx, "acc-admin", anna); !errors.Is(err, ErrNotFound) {
		t.Fatalf("admin's job after DELETE = %v", err)
	}
	if st, err := e.m.Get(ctx, anna.AccountID, anna); err != nil || st.Status != StatusReady {
		t.Fatalf("Anna's job after the admin's DELETE = %+v, %v", st, err)
	}
}

func TestConcurrentStartsRecordOneJob(t *testing.T) {
	s := newSigner(t)
	alpha := newFakeModule(t, s, "alpha")
	e := newEnv(t, s, alpha.module())
	ctx := context.Background()
	const n = 8
	errs := make(chan error, n)
	for range n {
		go func() {
			_, err := e.m.Start(ctx, anna.AccountID, anna)
			errs <- err
		}()
	}
	started := 0
	for range n {
		switch err := <-errs; {
		case err == nil:
			started++
		case !errors.Is(err, ErrExists):
			t.Fatalf("Start = %v", err)
		}
	}
	if started != 1 {
		t.Fatalf("%d jobs started", started)
	}
	e.wait(t, anna.AccountID, anna)
	requested := 0
	for _, r := range e.auditEntries(t) {
		if r.Action == "dataexport.requested" {
			requested++
		}
	}
	if requested != 1 {
		t.Fatalf("%d requested entries", requested)
	}
}

func TestStorageLimit(t *testing.T) {
	s := newSigner(t)
	alpha := newFakeModule(t, s, "alpha")
	alpha.block = make(chan struct{})
	e := newEnv(t, s, alpha.module())
	e.m.maxTotal = 1 << 20
	e.m.maxStorage = 2 << 20
	ctx := context.Background()
	persons := []Person{{AccountID: "a1"}, {AccountID: "a2"}, {AccountID: "a3"}}
	for _, p := range persons[:2] {
		if _, err := e.m.Start(ctx, p.AccountID, p); err != nil {
			t.Fatal(err)
		}
	}
	// Two jobs that may each write maxTotal fill the space.
	if _, err := e.m.Start(ctx, "a3", persons[2]); !errors.Is(err, ErrFull) {
		t.Fatalf("third Start = %v, want ErrFull", err)
	}
	close(alpha.block)
	for _, p := range persons[:2] {
		e.wait(t, p.AccountID, p)
	}
	// Ready jobs count with their real size only.
	if _, err := e.m.Start(ctx, "a3", persons[2]); err != nil {
		t.Fatalf("Start after the others are ready = %v", err)
	}
	e.wait(t, "a3", persons[2])
}

func TestModuleDeadline(t *testing.T) {
	s := newSigner(t)
	alpha := newFakeModule(t, s, "alpha")
	alpha.hangFiles = true
	alpha.files = []fakeFile{{ID: "a", Name: "a", Body: []byte("a")}, {ID: "b", Name: "b", Body: []byte("b")}, {ID: "c", Name: "c", Body: []byte("c")}}
	beta := newFakeModule(t, s, "beta")
	e := newEnv(t, s, alpha.module(), beta.module())
	e.m.moduleTimeout = 300 * time.Millisecond
	st, entries := e.run(t, anna.AccountID, anna)
	if st.Parts[1].Status != PartFilesIncomplete || st.Parts[2].Status != PartOK {
		t.Fatalf("parts = %+v", st.Parts)
	}
	if _, ok := entries["modules/alpha/export.json"]; !ok {
		t.Fatal("export of the module is missing")
	}
	// After the first file that did not come, the module is not asked again.
	files := 0
	for _, c := range alpha.calls() {
		if strings.HasPrefix(c, modcall.ExportPath+"/files/") {
			files++
		}
	}
	if files != 1 {
		t.Fatalf("%d file calls: %v", files, alpha.calls())
	}
	var man struct {
		Parts []manifestPart `json:"parts"`
	}
	if err := json.Unmarshal(entries["manifest.json"], &man); err != nil {
		t.Fatal(err)
	}
	for _, f := range man.Parts[1].Files {
		if f.Status != PartFilesIncomplete {
			t.Fatalf("file %s = %s", f.ID, f.Status)
		}
	}
}

func TestJobDeadline(t *testing.T) {
	s := newSigner(t)
	alpha := newFakeModule(t, s, "alpha")
	alpha.hangExport = true
	beta := newFakeModule(t, s, "beta")
	e := newEnv(t, s, alpha.module(), beta.module())
	e.m.jobTimeout = 300 * time.Millisecond
	st, entries := e.run(t, anna.AccountID, anna)
	if st.Parts[1].Status != PartUnreachable || st.Parts[2].Status != PartUnreachable {
		t.Fatalf("parts = %+v", st.Parts)
	}
	if calls := beta.calls(); len(calls) != 0 {
		t.Fatalf("module after the deadline was called: %v", calls)
	}
	if !bytes.Contains(entries["bericht.html"], []byte("beta")) {
		t.Fatal("module after the deadline is missing in the report")
	}
}

// The optional fields of a member with a value are in person.json, the
// report names their processings; fields without a value are not
// (docs/mitglieder.md, "Angaben zu Mitgliedern").
func TestMemberFieldsInTheReport(t *testing.T) {
	s := newSigner(t)
	e := newEnv(t, s)
	bert := Person{MemberID: "mem-bert", DisplayName: "Bert Beispiel"}
	e.dirx.add(bert, CoreData{Member: &Member{ID: bert.MemberID, GivenName: "Bert", FamilyName: "Beispiel", JoinedOn: "2020-01-01",
		MemberNumber: "17", Email: "bert@example.org", City: "Chemnitz", BirthDate: "1964-08-12"}})
	_, entries := e.run(t, "acc-admin", bert)
	var person struct {
		Member map[string]any `json:"member"`
	}
	if err := json.Unmarshal(entries["core/person.json"], &person); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"member_number": "17", "email": "bert@example.org", "city": "Chemnitz", "birth_date": "1964-08-12"} {
		if person.Member[k] != v {
			t.Errorf("person.json %s = %v, want %q", k, person.Member[k], v)
		}
	}
	for _, k := range []string{"phone", "street", "postal_code", "country"} {
		if _, ok := person.Member[k]; ok {
			t.Errorf("person.json has %s without a value", k)
		}
	}
	for file, want := range map[string][]string{
		"bericht.html": {"Mitgliedsnummer", "E-Mail-Adresse", "Straße und Hausnummer", "Geburtsdatum: Zuordnung"},
		"report.html":  {"Membership number", "E-mail address", "Street and house number", "Date of birth: assignment"},
	} {
		for _, w := range want {
			if !strings.Contains(string(entries[file]), w) {
				t.Errorf("%s misses %q", file, w)
			}
		}
		if strings.Contains(string(entries[file]), "Telefonnummer") || strings.Contains(string(entries[file]), "Phone number") {
			t.Errorf("%s names the phone without a value", file)
		}
	}
}

// blockingAudit holds the append of one action until release is closed.
type blockingAudit struct {
	AuditLog
	action  string
	reached chan struct{}
	release chan struct{}
}

func (b *blockingAudit) Append(ctx context.Context, e audit.Entry) (int64, error) {
	if e.Action == b.action {
		close(b.reached)
		<-b.release
	}
	return b.AuditLog.Append(ctx, e)
}

func TestCompletedIsRecordedBeforeReady(t *testing.T) {
	s := newSigner(t)
	alpha := newFakeModule(t, s, "alpha")
	e := newEnv(t, s, alpha.module())
	b := &blockingAudit{AuditLog: e.audit, action: "dataexport.completed", reached: make(chan struct{}), release: make(chan struct{})}
	opts := e.m.opts
	opts.Audit = b
	m, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Prepare(); err != nil {
		t.Fatal(err)
	}
	e.m = m
	released := false
	t.Cleanup(func() {
		if !released {
			close(b.release)
		}
	})
	ctx := context.Background()
	if _, err := m.Start(ctx, anna.AccountID, anna); err != nil {
		t.Fatal(err)
	}
	select {
	case <-b.reached:
	case <-time.After(20 * time.Second):
		t.Fatal("dataexport.completed was not recorded")
	}
	// Get must not hold m.mu while the record waits.
	for range 5 {
		st, err := m.Get(ctx, anna.AccountID, anna)
		if err != nil {
			t.Fatal(err)
		}
		if st.Status == StatusReady || st.Status == StatusFailed {
			t.Fatalf("status = %s before dataexport.completed", st.Status)
		}
		if _, _, err := m.Open(ctx, anna.AccountID, anna); !errors.Is(err, ErrNotFound) {
			t.Fatalf("Open before dataexport.completed = %v", err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	close(b.release)
	released = true
	if st := e.wait(t, anna.AccountID, anna); st.Status != StatusReady {
		t.Fatalf("status = %s", st.Status)
	}
	e.zip(t, anna.AccountID, anna)
	var actions []string
	for _, r := range e.auditEntries(t) {
		actions = append(actions, r.Action)
	}
	if want := []string{"dataexport.requested", "dataexport.completed", "dataexport.downloaded"}; !slices.Equal(actions, want) {
		t.Fatalf("audit = %v, want %v", actions, want)
	}
}
