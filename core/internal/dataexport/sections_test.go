package dataexport

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/sdk/vosconform"
)

const (
	pdfOK   = "11111111-1111-4111-8111-111111111111"
	pdfBad  = "22222222-2222-4222-8222-222222222222"
	pdfEvil = "33333333-3333-4333-8333-333333333333"
)

// counted is section data with counts, as the core packages return it.
type counted struct {
	Items []string `json:"items"`
}

func (c counted) Counts() map[string]int { return map[string]int{"items": len(c.Items)} }

func pdfFile(id, name, body string, open error) SectionFile {
	return SectionFile{ID: id, Ext: ".pdf", Name: name, Size: int64(len(body)), Open: func(context.Context) (io.ReadCloser, error) {
		if open != nil {
			return nil, open
		}
		return io.NopCloser(strings.NewReader(body)), nil
	}}
}

// fakeSections are the six sections of cmd/vos-core: the inbox for a
// member, the others for an account. fail names a section that fails.
func fakeSections(fail string, files ...SectionFile) []Section {
	data := func(name string, items ...string) func(context.Context, Person) (any, []SectionFile, error) {
		return func(_ context.Context, p Person) (any, []SectionFile, error) {
			if name == fail {
				return nil, nil, errors.New("database is locked")
			}
			if name == "inbox" {
				if p.MemberID == "" {
					return nil, nil, nil
				}
				return counted{Items: items}, files, nil
			}
			return counted{Items: items}, nil, nil
		}
	}
	return []Section{
		{Name: "inbox", Collect: data("inbox", `Brief <script>alert(1)</script>`)},
		{Name: "notifications", AccountOnly: true, Collect: data("notifications", `Titel <script>alert(2)</script>`)},
		{Name: "push", AccountOnly: true, Collect: data("push", "fcm.googleapis.com")},
		{Name: "calendar", AccountOnly: true, Collect: data("calendar", "Gespräch")},
		{Name: "desk", AccountOnly: true, Collect: data("desk", `{"title":"<script>alert(3)</script>"}`)},
		{Name: "counters", AccountOnly: true, Collect: data("counters", "chat")},
	}
}

// textKey finds a key of the report texts that has no text.
var textKey = regexp.MustCompile(`\b(count|section|sstatus|file)\.[a-z_]+`)

var coreEntries = []string{"core/inbox.json", "core/notifications.json", "core/push.json", "core/calendar.json", "core/desk.json", "core/counters.json"}

type manifestDoc struct {
	Parts []struct {
		Part, Status string
		Files        []manifestFilePart
	}
	Entries []manifestEntry
}

func readManifest(t *testing.T, entries map[string][]byte) manifestDoc {
	t.Helper()
	var man manifestDoc
	if err := json.Unmarshal(entries["manifest.json"], &man); err != nil {
		t.Fatal(err)
	}
	for _, me := range man.Entries {
		sum := sha256.Sum256(entries[me.Name])
		if hex.EncodeToString(sum[:]) != me.SHA256 || int64(len(entries[me.Name])) != me.Size {
			t.Errorf("manifest entry %s does not match", me.Name)
		}
	}
	if len(man.Entries) != len(entries)-1 {
		t.Fatalf("manifest lists %d entries, ZIP has %d besides it", len(man.Entries), len(entries)-1)
	}
	return man
}

// Acceptance 3 and 2 (files_incomplete).
func TestSectionsInTheZip(t *testing.T) {
	s := newSigner(t)
	files := []SectionFile{
		pdfFile(pdfOK, `Einladung <b>MV</b>`, "%PDF-1.7 ok", nil),
		pdfFile(pdfBad, "Beitragsbescheid", "%PDF-1.7 bad", errors.New("inbox: file does not match its hash")),
		pdfFile(pdfEvil, "../x.pdf", "%PDF-1.7 evil", nil),
		// An ID that is no UUID never becomes a path.
		pdfFile("../../etc/passwd", "../x.pdf", "%PDF", nil),
	}
	e := newEnvWith(t, s, fakeSections("", files...))
	e.dirx.add(anna, CoreData{})
	st, entries := e.run(t, anna.AccountID, anna)

	for _, name := range append(slices.Clone(coreEntries), "core/inbox/files/"+pdfOK+".pdf", "core/inbox/files/"+pdfEvil+".pdf") {
		if _, ok := entries[name]; !ok {
			t.Errorf("ZIP misses %s; has %s", name, names(entries))
		}
	}
	if _, ok := entries["core/inbox/files/"+pdfBad+".pdf"]; ok {
		t.Error("the PDF with a wrong checksum is in the ZIP")
	}
	if string(entries["core/inbox/files/"+pdfOK+".pdf"]) != "%PDF-1.7 ok" {
		t.Error("PDF content differs")
	}
	for name := range entries {
		if strings.HasPrefix(name, "/") || strings.Contains(name, "..") || strings.Contains(name, `\`) {
			t.Errorf("entry %q", name)
		}
	}
	man := readManifest(t, entries)
	status := map[string]string{}
	for _, p := range man.Parts {
		status[p.Part] = p.Status
		if p.Part == "core/inbox" && len(p.Files) != 4 {
			t.Errorf("inbox files = %+v", p.Files)
		}
	}
	want := map[string]string{"core": PartFilesIncomplete, "core/inbox": PartFilesIncomplete, "core/notifications": PartOK, "core/push": PartOK,
		"core/calendar": PartOK, "core/desk": PartOK, "core/counters": PartOK}
	for k, v := range want {
		if status[k] != v {
			t.Errorf("manifest %s = %q, want %q", k, status[k], v)
		}
	}
	if st.Parts[0] != (Part{Status: PartFilesIncomplete}) {
		t.Errorf("core part = %+v", st.Parts[0])
	}
	if err := vosconform.Validate(vosconform.RecordsV2, entries["core/records.json"]); err != nil {
		t.Fatalf("core/records.json: %v", err)
	}

	// Acceptance 6: titles appear as text only; e-mail says there is no log.
	for file, texts := range map[string][]string{
		"bericht.html": {"Kern: Grunddaten (Zugang, Mitgliedschaft, Prüfprotokoll)</td><td>vollständig", "Kern: Postfach", "Dateien unvollständig", "kein Versandprotokoll", "Zustellung", "90 Tage ab Eingang"},
		"report.html":  {"Core: basic data (account, membership, audit log)</td><td>complete", "Core: inbox", "files incomplete", "no sending log", "90 days from arrival"},
	} {
		html := string(entries[file])
		if strings.Contains(strings.ToLower(html), "<script") || strings.Contains(html, "<b>") {
			t.Errorf("%s holds markup of a title", file)
		}
		for _, want := range append(texts, "Einladung &lt;b&gt;MV&lt;/b&gt;", "core/inbox/files/"+pdfOK+".pdf", "Beitragsbescheid", "../x.pdf") {
			if !strings.Contains(html, want) {
				t.Errorf("%s misses %q", file, want)
			}
		}
		if textKey.MatchString(html) {
			t.Errorf("%s shows a text key", file)
		}
	}
	for _, name := range coreEntries {
		if bytes.Contains(entries[name], []byte("<script")) {
			t.Errorf("%s holds raw markup", name)
		}
	}
}

// Acceptance 4.
func TestFailingSectionKeepsTheJob(t *testing.T) {
	s := newSigner(t)
	e := newEnvWith(t, s, fakeSections("calendar"))
	e.dirx.add(anna, CoreData{})
	auth := testAuth{}
	h, err := NewHandler(e.m, auth, auth)
	if err != nil {
		t.Fatal(err)
	}
	st, entries := e.run(t, anna.AccountID, anna)
	if st.Parts[0].Status != PartError {
		t.Fatalf("core = %+v", st.Parts[0])
	}
	if _, ok := entries["core/calendar.json"]; ok {
		t.Fatal("the failed section has an entry")
	}
	if _, ok := entries["core/push.json"]; !ok {
		t.Fatal("the other sections are missing")
	}
	if !strings.Contains(string(entries["bericht.html"]), "Kern: Kalender</td><td>Fehler beim Lesen") ||
		!strings.Contains(string(entries["report.html"]), "Core: calendar</td><td>error while reading") {
		t.Fatal("report does not name the error")
	}
	r := httptest.NewRequest("GET", Prefix, nil)
	r.Header.Set("X-Test-Account", anna.AccountID)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	var body statusJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != StatusReady || body.Parts[0] != (partJSON{Part: "core", Status: PartError}) {
		t.Fatalf("status = %+v", body)
	}
	if !strings.Contains(e.logs.String(), "section=calendar") {
		t.Fatal("the failure is not logged")
	}
}

// Acceptance 5.
func TestSectionsByKindOfPerson(t *testing.T) {
	tests := []struct {
		name   string
		person Person
		want   []string
	}{
		{"member without account", Person{MemberID: "mem-bert", DisplayName: "Bert"}, []string{"core/inbox.json"}},
		{"account without member", Person{AccountID: "acc-carl", DisplayName: "Carl"}, coreEntries[1:]},
		{"both", anna, coreEntries},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnvWith(t, newSigner(t), fakeSections(""))
			e.dirx.add(tc.person, CoreData{})
			_, entries := e.run(t, "acc-admin", tc.person)
			var got []string
			for name := range entries {
				if strings.HasPrefix(name, "core/") && name != "core/person.json" && name != "core/records.json" {
					got = append(got, name)
				}
			}
			slices.Sort(got)
			want := slices.Clone(tc.want)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Fatalf("entries = %v, want %v", got, want)
			}
		})
	}
}

func TestInvalidSectionsAreRefused(t *testing.T) {
	collect := func(context.Context, Person) (any, []SectionFile, error) { return nil, nil, nil }
	for _, sections := range [][]Section{
		{{Name: "../x", Collect: collect}},
		{{Name: "Inbox", Collect: collect}},
		{{Name: "person", Collect: collect}},
		{{Name: "inbox", Collect: collect}, {Name: "inbox", Collect: collect}},
		{{Name: "inbox"}},
	} {
		if err := checkSections(sections); err == nil {
			t.Errorf("sections %+v accepted", sections)
		}
	}
}

func TestSectionFilesCountTowardsTheLimit(t *testing.T) {
	e := newEnvWith(t, newSigner(t), fakeSections("", pdfFile(pdfOK, "Groß", strings.Repeat("x", 4000), nil)))
	e.dirx.add(anna, CoreData{})
	e.m.maxTotal = 6000
	st, entries := e.run(t, anna.AccountID, anna)
	if _, ok := entries["core/inbox/files/"+pdfOK+".pdf"]; ok {
		t.Fatal("the file beyond the limit is in the ZIP")
	}
	if st.Parts[0].Status != PartTooLarge {
		t.Fatalf("core = %+v", st.Parts[0])
	}
}

// Acceptance 8 for the sections.
func TestNothingPersonalInLogsFromSections(t *testing.T) {
	e := newEnvWith(t, newSigner(t), fakeSections("push",
		pdfFile(pdfOK, "Diagnose-Anna.pdf", "%PDF GEHEIM", nil),
		pdfFile(pdfBad, "Kaputt-Anna.pdf", "%PDF", errors.New("inbox: file does not match its hash"))))
	e.dirx.add(anna, CoreData{})
	e.run(t, anna.AccountID, anna)
	logs := e.logs.String()
	if !strings.Contains(logs, "section=push") {
		t.Fatal("the log is empty; the test checks nothing")
	}
	var audits bytes.Buffer
	for _, r := range e.auditEntries(t) {
		b, _ := json.Marshal(r)
		audits.Write(b)
	}
	for _, secret := range []string{"Diagnose", "Kaputt", "GEHEIM", "acc-anna", "mem-anna", "script", pdfOK, pdfBad} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q", secret)
		}
		if secret != "acc-anna" && strings.Contains(audits.String(), secret) {
			t.Errorf("audit holds %q", secret)
		}
	}
}

// Acceptance 7.
func TestStartsPerPersonAndDay(t *testing.T) {
	e := newEnvWith(t, newSigner(t), nil)
	e.dirx.add(anna, CoreData{})
	auth := testAuth{rights: map[string][]access.Right{"acc-admin": {access.PrivacyManage}}}
	h, err := NewHandler(e.m, auth, auth)
	if err != nil {
		t.Fatal(err)
	}
	do := func(account, method, path string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("X-Test-Account", account)
		r.Header.Set("X-Test-Fresh", "1")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	// startOnce starts, waits for the end and deletes the job, so the
	// next start meets no existing one.
	startOnce := func(account, path string, p Person) int {
		t.Helper()
		rec := do(account, "POST", path)
		if rec.Code == http.StatusAccepted {
			e.wait(t, account, p)
			if del := do(account, "DELETE", path); del.Code != http.StatusNoContent {
				t.Fatalf("DELETE = %d", del.Code)
			}
		}
		return rec.Code
	}
	for range MaxStarts {
		if code := startOnce(anna.AccountID, Prefix, anna); code != http.StatusAccepted {
			t.Fatalf("start = %d", code)
		}
		e.clock.add(time.Hour)
	}
	rec := do(anna.AccountID, "POST", Prefix)
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), `"error":"rate_limited"`) {
		t.Fatalf("4th start = %d %s", rec.Code, rec.Body)
	}
	// The oldest start leaves the window 21 hours from now.
	if got := rec.Header().Get("Retry-After"); got != strconv.Itoa(21*3600) {
		t.Fatalf("Retry-After = %q", got)
	}
	// The administrator has a counter of its own for Anna.
	if code := startOnce("acc-admin", Prefix+"/members/"+anna.MemberID, anna); code != http.StatusAccepted {
		t.Fatalf("admin's start = %d", code)
	}

	e.clock.add(21*time.Hour - time.Second)
	if code := startOnce(anna.AccountID, Prefix, anna); code != http.StatusTooManyRequests {
		t.Fatalf("start a second early = %d", code)
	}
	e.clock.add(time.Second)
	if code := startOnce(anna.AccountID, Prefix, anna); code != http.StatusAccepted {
		t.Fatalf("start after the window = %d", code)
	}

	// Failed starts do not count: with one start in the window, two more
	// succeed after any number of failures.
	e.clock.add(3 * time.Hour)
	e.dirx.err = errors.New("database is locked")
	for range MaxStarts + 1 {
		if rec := do(anna.AccountID, "POST", Prefix); rec.Code != http.StatusAccepted {
			t.Fatalf("start of a failing job = %d", rec.Code)
		}
		if st := e.wait(t, anna.AccountID, anna); st.Status != StatusFailed {
			t.Fatalf("job = %+v", st)
		}
	}
	e.dirx.err = nil
	for range MaxStarts - 1 {
		if code := startOnce(anna.AccountID, Prefix, anna); code != http.StatusAccepted {
			t.Fatalf("start after failures = %d", code)
		}
	}
	if code := startOnce(anna.AccountID, Prefix, anna); code != http.StatusTooManyRequests {
		t.Fatalf("start beyond the limit = %d", code)
	}
}

// The report covers the records of its parts only, in the order they
// always had; backups, member directory, access reports and erasures
// belong to the record of processing activities alone.
func TestReportRecordsLeaveOutRegisterOnly(t *testing.T) {
	var got []string
	for _, r := range reportRecords().Records {
		got = append(got, r.ID)
	}
	want := []string{"members", "accounts", "external_identities", "audit_log", "inbox_deliveries", "inbox_consents", "inbox_prompts",
		"notifications", "notification_mutes", "push_subscriptions", "push_queue", "calendar_events", "calendar_feeds",
		"desk_tiles", "module_tiles", "module_counters", "mail", "export_wizard", "import_wizard", "mcp_connections", "department_memberships", "group_members", "import_list_wizard"}
	if !slices.Equal(got, want) {
		t.Fatalf("records of the report = %v\nwant %v", got, want)
	}
	for _, id := range []string{"backups", "member_directory", "member_register", "role_directory", "data_exports", "erasures"} {
		if strings.Contains(string(coreRecordsJSON), `"id": "`+id+`"`) {
			t.Errorf("core/records.json holds %q", id)
		}
	}
}
