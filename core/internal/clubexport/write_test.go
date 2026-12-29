package clubexport

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/members"
	"vereinos.org/vereinos/core/internal/roles"
	"vereinos.org/vereinos/core/internal/store/storetest"
	"vereinos.org/vereinos/core/internal/xlsx"
)

// fakeMembers serves a fixed list in its order; a member with LeftOn has
// left. failAt > 0 makes the read at that offset fail with an error that
// names a member.
type fakeMembers struct {
	list   []members.Member
	failAt int
}

func (f *fakeMembers) List(_ context.Context, opt members.ListOptions) ([]members.Member, error) {
	if f.failAt > 0 && opt.Offset >= f.failAt {
		return nil, errors.New("members: list: member " + f.list[0].ID + " " + f.list[0].FamilyName)
	}
	if opt.Offset >= len(f.list) {
		return nil, nil
	}
	return f.list[opt.Offset:min(len(f.list), opt.Offset+opt.Limit)], nil
}

func (f *fakeMembers) Count(context.Context, members.Status) (int, error) { return len(f.list), nil }

func (f *fakeMembers) Fields(context.Context) (members.FieldConfig, error) {
	return members.FieldConfig{Enabled: members.ImportOptional}, nil
}

func (f *fakeMembers) Status(m members.Member) members.Status {
	if m.LeftOn != "" {
		return members.StatusLeft
	}
	return members.StatusActive
}

// fakeRoles serves fixed roles and assignments.
type fakeRoles struct {
	roles       []roles.Role
	assignments []roles.Assignment
	pages       int
}

func (f *fakeRoles) ListRoles(context.Context) ([]roles.Role, error) { return f.roles, nil }

func (f *fakeRoles) ListAssignments(_ context.Context, limit, offset int) ([]roles.Assignment, error) {
	f.pages++
	if offset >= len(f.assignments) {
		return nil, nil
	}
	return f.assignments[offset:min(len(f.assignments), offset+limit)], nil
}

func (f *fakeRoles) CountAssignments(context.Context) (int, error) { return len(f.assignments), nil }

type nopAudit struct{}

func (nopAudit) Append(context.Context, audit.Entry) (int64, error) { return 1, nil }

func newFakeService(t *testing.T, list []members.Member, pageSize int) *Service {
	t.Helper()
	return newFakeRoleService(t, list, &fakeRoles{}, pageSize)
}

func newFakeRoleService(t *testing.T, list []members.Member, rs *fakeRoles, pageSize int) *Service {
	t.Helper()
	s, err := New(Options{Store: storetest.New(t), Members: &fakeMembers{list: list}, Roles: rs, Audit: nopAudit{}, PageSize: pageSize})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func kind(key string) Kind {
	k, ok := KindOf(key)
	if !ok {
		panic("no kind " + key)
	}
	return k
}

var membersKind = kind(KindMembers)

// exportRaw returns the bytes of the export of req.
func exportRaw(t *testing.T, s *Service, req Request) []byte {
	t.Helper()
	if req.Kind.Key == "" {
		req.Kind = membersKind
	}
	var b bytes.Buffer
	if _, stage, err := s.write(context.Background(), &b, req, time.Date(2026, 11, 9, 10, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("%s: %v", stage, err)
	}
	return b.Bytes()
}

// export returns the export of req as text; of XLSX the sheet.
func export(t *testing.T, s *Service, req Request) string {
	t.Helper()
	raw := exportRaw(t, s, req)
	if req.Format == FormatXLSX {
		return string(unzip(t, raw)[xlsx.SheetPart])
	}
	return string(raw)
}

const (
	idA = "11111111-1111-4111-8111-111111111111"
	idB = "22222222-2222-4222-8222-222222222222"
	idC = "33333333-3333-4333-8333-333333333333"
)

func TestCSVDefusesFormulasAndQuotes(t *testing.T) {
	list := []members.Member{
		{ID: idA, GivenName: "=HYPERLINK(\"http://x\")", FamilyName: "-1+1", JoinedOn: "2020-01-01"},
		{ID: idB, GivenName: "+49", FamilyName: "@Name", JoinedOn: "2020-01-01"},
		{ID: idC, GivenName: "Semi;Colon \"Quote\"\nBreak", FamilyName: "\tTab", JoinedOn: "2020-01-01", LeftOn: "2021-01-01"},
	}
	s := newFakeService(t, list, 2)
	cases := []struct {
		sep  rune
		want string
	}{
		{';', "\ufeffgiven_name;family_name;left_on\r\n" +
			"\"'=HYPERLINK(\"\"http://x\"\")\";'-1+1;\r\n" +
			"'+49;'@Name;\r\n" +
			"\"Semi;Colon \"\"Quote\"\"\r\nBreak\";'\tTab;2021-01-01\r\n"},
		{',', "\ufeffgiven_name,family_name,left_on\r\n" +
			"\"'=HYPERLINK(\"\"http://x\"\")\",'-1+1,\r\n" +
			"'+49,'@Name,\r\n" +
			"\"Semi;Colon \"\"Quote\"\"\r\nBreak\",'\tTab,2021-01-01\r\n"},
	}
	for _, c := range cases {
		t.Run(string(c.sep), func(t *testing.T) {
			got := export(t, s, Request{Format: FormatCSV, Columns: []string{"given_name", "family_name", "left_on"}, Status: members.StatusAll, Sep: c.sep})
			if got != c.want {
				t.Fatalf("got\n%q\nwant\n%q", got, c.want)
			}
			// A CSV reader gets the names back, each with its apostrophe.
			r := csv.NewReader(strings.NewReader(strings.TrimPrefix(got, "\ufeff")))
			r.Comma = c.sep
			recs, err := r.ReadAll()
			if err != nil {
				t.Fatal(err)
			}
			if recs[1][0] != `'=HYPERLINK("http://x")` || recs[1][1] != "'-1+1" || recs[3][0] != "Semi;Colon \"Quote\"\nBreak" {
				t.Fatalf("records = %q", recs)
			}
		})
	}
}

func TestDefuse(t *testing.T) {
	for in, want := range map[string]string{
		"": "", "Anna": "Anna", "=1": "'=1", "+1": "'+1", "-1": "'-1", "@a": "'@a", "\ta": "'\ta", "\ra": "'\ra", "a=1": "a=1", "2020-01-01": "2020-01-01",
	} {
		if got := defuse(in); got != want {
			t.Errorf("defuse(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestJSONHasOnlyTheChosenKeys(t *testing.T) {
	list := []members.Member{
		{ID: idA, GivenName: "Anna", FamilyName: "Abel", JoinedOn: "2020-01-01"},
		{ID: idB, GivenName: "<b>Bert</b>", FamilyName: "Becker", JoinedOn: "2019-02-03", LeftOn: "2025-12-31"},
	}
	s := newFakeService(t, list, 1)
	got := export(t, s, Request{Format: FormatJSON, Columns: []string{"family_name", "left_on", "status"}, Status: members.StatusAll})
	var doc struct {
		Format     string           `json:"format"`
		ExportedAt string           `json:"exported_at"`
		Columns    []string         `json:"columns"`
		Members    []map[string]any `json:"members"`
	}
	if err := json.Unmarshal([]byte(got), &doc); err != nil {
		t.Fatalf("%v in %s", err, got)
	}
	if doc.Format != "vereinos.members-export.v1" || doc.ExportedAt != "2026-11-09T10:00:00Z" || strings.Join(doc.Columns, ",") != "family_name,left_on,status" {
		t.Fatalf("head = %+v", doc)
	}
	want := []map[string]any{
		{"family_name": "Abel", "left_on": nil, "status": "active"},
		{"family_name": "Becker", "left_on": "2025-12-31", "status": "left"},
	}
	if len(doc.Members) != 2 {
		t.Fatalf("members = %v", doc.Members)
	}
	for i, m := range doc.Members {
		if len(m) != len(want[i]) {
			t.Fatalf("member %d has keys %v", i, m)
		}
		for k, v := range want[i] {
			if m[k] != v {
				t.Fatalf("member %d: %s = %v, want %v", i, k, m[k], v)
			}
		}
	}
	// The keys keep the order of the columns.
	if !strings.Contains(got, `{"family_name":"Abel","left_on":null,"status":"active"}`) {
		t.Fatalf("order of the keys: %s", got)
	}

	empty := export(t, newFakeService(t, nil, 10), Request{Format: FormatJSON, Columns: []string{"id"}, Status: members.StatusAll})
	var none struct{ Members []any }
	if err := json.Unmarshal([]byte(empty), &none); err != nil || none.Members == nil || len(none.Members) != 0 {
		t.Fatalf("empty list = %s (%v)", empty, err)
	}
}

func TestIDOnlyWhenChosen(t *testing.T) {
	list := []members.Member{{ID: idA, GivenName: "Anna", FamilyName: "Abel", JoinedOn: "2020-01-01"}}
	s := newFakeService(t, list, 10)
	for _, f := range membersKind.Formats {
		without := export(t, s, Request{Format: f, Columns: []string{"given_name", "family_name", "joined_on", "left_on", "status"}, Status: members.StatusAll, Sep: ','})
		if strings.Contains(without, idA) || strings.Contains(without, `"id"`) || strings.Contains(without, "UID") {
			t.Errorf("%s without the column id: %q", f, without)
		}
		with := export(t, s, Request{Format: f, Columns: []string{"id"}, Status: members.StatusAll, Sep: ','})
		if !strings.Contains(with, idA) {
			t.Errorf("%s with the column id: %q", f, with)
		}
	}
}

func TestVCard(t *testing.T) {
	list := []members.Member{
		{ID: idA, GivenName: "Anna, Maria", FamilyName: `Abel; von\Bach`, JoinedOn: "2020-01-01"},
		{ID: idB, GivenName: strings.Repeat("Ä", 40), FamilyName: "Langername-Mit-Vielen-Teilen-Und-Noch-Mehr", JoinedOn: "2020-01-01"},
	}
	s := newFakeService(t, list, 10)
	want := "BEGIN:VCARD\r\n" +
		"VERSION:4.0\r\n" +
		"KIND:individual\r\n" +
		"FN:Anna\\, Maria Abel\\; von\\\\Bach\r\n" +
		"N:Abel\\; von\\\\Bach;Anna\\, Maria;;;\r\n" +
		"UID:urn:uuid:" + idA + "\r\n" +
		"END:VCARD\r\n" +
		"BEGIN:VCARD\r\n" +
		"VERSION:4.0\r\n" +
		"KIND:individual\r\n" +
		// 3 + 36 × 2 octets, then "Ä" (2 octets) does not fit any more.
		"FN:" + strings.Repeat("Ä", 36) + "\r\n" +
		" " + strings.Repeat("Ä", 4) + " Langername-Mit-Vielen-Teilen-Und-Noch-Mehr\r\n" +
		"N:Langername-Mit-Vielen-Teilen-Und-Noch-Mehr;" + strings.Repeat("Ä", 15) + "\r\n" +
		" " + strings.Repeat("Ä", 25) + ";;;\r\n" +
		"UID:urn:uuid:" + idB + "\r\n" +
		"END:VCARD\r\n"
	got := export(t, s, Request{Format: FormatVCard, Columns: []string{"given_name", "id"}, Status: members.StatusAll})
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	for _, line := range strings.SplitAfter(got, "\r\n") {
		if len(strings.TrimSuffix(line, "\r\n")) > maxLine {
			t.Errorf("line of %d octets: %q", len(line)-2, line)
		}
		if strings.Contains(strings.TrimSuffix(line, "\r\n"), "\n") {
			t.Errorf("bare line feed in %q", line)
		}
	}
}

func TestFold(t *testing.T) {
	a75 := strings.Repeat("a", 75)
	cases := []struct{ in, want string }{
		{"", "\r\n"},
		{a75, a75 + "\r\n"},
		{a75 + "b", a75 + "\r\n b\r\n"},
		{a75 + strings.Repeat("b", 74) + "c", a75 + "\r\n " + strings.Repeat("b", 74) + "\r\n c\r\n"},
		// A two-octet character at octet 75 moves to the next line whole.
		{strings.Repeat("a", 74) + "ü", strings.Repeat("a", 74) + "\r\n ü\r\n"},
		// A four-octet character is never split.
		{strings.Repeat("a", 73) + "😀z", strings.Repeat("a", 73) + "\r\n 😀z\r\n"},
	}
	for _, c := range cases {
		if got := fold(c.in); got != c.want {
			t.Errorf("fold(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestVCardEscaping(t *testing.T) {
	for in, want := range map[string]string{`a,b`: `a\,b`, `a;b`: `a\;b`, `a\b`: `a\\b`, "a\nb": `a\nb`, "a\r\nb": `a\nb`, `\,`: `\\\,`} {
		if got := vcardText(in); got != want {
			t.Errorf("vcardText(%q) = %q, want %q", in, got, want)
		}
	}
}
