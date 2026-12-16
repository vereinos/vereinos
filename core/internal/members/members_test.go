package members

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// testActor is the actor of changes that tests make directly on the service.
var testActor = audit.Actor{Type: audit.ActorUser, ID: "test-admin"}

// clock is a settable time source for the service.
type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

// set moves the clock to "YYYY-MM-DD" (noon UTC) or an RFC 3339 time.
func (c *clock) set(t *testing.T, s string) {
	t.Helper()
	c.t = parseTime(t, s)
}

func parseTime(t *testing.T, s string) time.Time {
	t.Helper()
	if v, err := time.Parse(time.DateOnly, s); err == nil {
		return v.Add(12 * time.Hour)
	}
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatalf("bad test time %q", s)
	}
	return v
}

func newService(t *testing.T, retention int, today string) (*Service, *clock, *store.Store) {
	t.Helper()
	st := storetest.New(t)
	svc := newServiceOn(t, st, retention)
	c := &clock{}
	c.set(t, today)
	svc.now = c.now
	return svc, c, st
}

// newServiceOn returns a service with its own audit log on st.
func newServiceOn(t *testing.T, st *store.Store, retention int) *Service {
	t.Helper()
	log, err := audit.New(st, audit.Options{Key: make([]byte, audit.KeySize)})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := New(st, log, retention)
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

// records returns all audit entries, oldest first, each as
// "actor action target details".
func records(t *testing.T, svc *Service) []string {
	t.Helper()
	recs, err := svc.log.List(context.Background(), audit.Filter{Limit: audit.MaxLimit})
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for i := len(recs) - 1; i >= 0; i-- {
		out = append(out, recordString(recs[i]))
	}
	return out
}

func recordString(r audit.Record) string {
	return fmt.Sprintf("%s/%s %s %s/%s %v", r.Actor.Type, r.Actor.ID, r.Action, r.Target.Type, r.Target.ID, r.Details)
}

func wantRecords(t *testing.T, svc *Service, want ...string) {
	t.Helper()
	if want == nil {
		want = []string{}
	}
	if got := records(t, svc); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("audit entries:\n got %q\nwant %q", got, want)
	}
}

func mustCreate(t *testing.T, svc *Service, given, family, joined string) Member {
	t.Helper()
	m, err := svc.Create(context.Background(), testActor, NewMember{GivenName: given, FamilyName: family, JoinedOn: joined})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return m
}

func mustLeave(t *testing.T, svc *Service, id, left string) Member {
	t.Helper()
	m, err := svc.Leave(context.Background(), testActor, id, left)
	if err != nil {
		t.Fatalf("Leave: %v", err)
	}
	return m
}

func wantFields(t *testing.T, err error, want map[string]string) {
	t.Helper()
	var verr *ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("err = %v, want ValidationError %v", err, want)
	}
	if fmt.Sprint(verr.Fields) != fmt.Sprint(want) {
		t.Fatalf("fields = %v, want %v", verr.Fields, want)
	}
}

func ptr(s string) *string { return &s }

func TestMembersTable(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	// Later migrations (e.g. 0003) may follow, so only a lower bound here.
	if v, err := st.SchemaVersion(ctx); err != nil || v < 2 {
		t.Fatalf("SchemaVersion = %d, %v; want >= 2", v, err)
	}
	var name string
	if err := st.DB().QueryRowContext(ctx, `SELECT name FROM schema_migrations WHERE version = 2`).Scan(&name); err != nil || name != "members" {
		t.Fatalf("migration 2 = %q, %v; want members", name, err)
	}
	var strict int
	if err := st.DB().QueryRowContext(ctx, `SELECT strict FROM pragma_table_list WHERE name = 'members'`).Scan(&strict); err != nil || strict != 1 {
		t.Fatalf("members strict = %d, %v; want 1", strict, err)
	}
	for _, idx := range []string{"members_left_on", "members_name"} {
		var n int
		if err := st.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_schema WHERE type = 'index' AND name = ?`, idx).Scan(&n); err != nil || n != 1 {
			t.Errorf("index %s missing (%v)", idx, err)
		}
	}
}

func TestSchemaChecksBackUpTheService(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	for _, q := range []string{
		`INSERT INTO members (id, given_name, family_name, joined_on, left_on, created_at, updated_at) VALUES ('a', '', 'B', '2020-01-01', NULL, 'x', 'x')`,
		`INSERT INTO members (id, given_name, family_name, joined_on, left_on, created_at, updated_at) VALUES ('a', 'A', 'B', '2020-1-1', NULL, 'x', 'x')`,
		`INSERT INTO members (id, given_name, family_name, joined_on, left_on, created_at, updated_at) VALUES ('a', 'A', 'B', '2020-01-01', '2019-12-31', 'x', 'x')`,
		`INSERT INTO members (id, given_name, family_name, joined_on, left_on, created_at, updated_at) VALUES (NULL, 'A', 'B', '2020-01-01', NULL, 'x', 'x')`,
	} {
		if _, err := st.DB().ExecContext(ctx, q); err == nil {
			t.Errorf("accepted: %s", q)
		}
	}
}

func TestNew(t *testing.T) {
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: make([]byte, audit.KeySize)})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{-1, 11} {
		if _, err := New(st, log, n); err == nil {
			t.Errorf("New(st, log, %d) succeeded", n)
		}
	}
	if _, err := New(nil, log, 3); err == nil {
		t.Error("New(nil, log, 3) succeeded")
	}
	if _, err := New(st, nil, 3); err == nil {
		t.Error("New(st, nil, 3) succeeded")
	}
	for _, n := range []int{0, 3, 10} {
		if _, err := New(st, log, n); err != nil {
			t.Errorf("New(st, log, %d): %v", n, err)
		}
	}
}

var uuidV4 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestCreate(t *testing.T) {
	long := strings.Repeat("ä", 100)
	cases := []struct {
		name       string
		in         NewMember
		wantFields map[string]string
		wantGiven  string
	}{
		{"valid", NewMember{GivenName: "Erika", FamilyName: "Mustermann", JoinedOn: "2020-02-29"}, nil, "Erika"},
		{"trimmed", NewMember{GivenName: "  Erika \t", FamilyName: " Mustermann ", JoinedOn: "2020-01-01"}, nil, "Erika"},
		{"100 runes", NewMember{GivenName: long, FamilyName: "M", JoinedOn: "2020-01-01"}, nil, long},
		{"joiner allowed", NewMember{GivenName: "Mehr‌noush", FamilyName: "M", JoinedOn: "2020-01-01"}, nil, "Mehr‌noush"},
		{"all missing", NewMember{}, map[string]string{"given_name": "required", "family_name": "required", "joined_on": "required"}, ""},
		{"blank names", NewMember{GivenName: "   ", FamilyName: "\t", JoinedOn: "2020-01-01"}, map[string]string{"given_name": "required", "family_name": "required"}, ""},
		{"101 runes", NewMember{GivenName: long + "x", FamilyName: "M", JoinedOn: "2020-01-01"}, map[string]string{"given_name": "too_long"}, ""},
		{"newline", NewMember{GivenName: "Eri\nka", FamilyName: "M", JoinedOn: "2020-01-01"}, map[string]string{"given_name": "invalid_chars"}, ""},
		{"nul", NewMember{GivenName: "E", FamilyName: "Muster\x00mann", JoinedOn: "2020-01-01"}, map[string]string{"family_name": "invalid_chars"}, ""},
		{"bidi override", NewMember{GivenName: "E", FamilyName: "‮M", JoinedOn: "2020-01-01"}, map[string]string{"family_name": "invalid_chars"}, ""},
		{"line separator", NewMember{GivenName: "E x", FamilyName: "M", JoinedOn: "2020-01-01"}, map[string]string{"given_name": "invalid_chars"}, ""},
		{"invalid utf-8", NewMember{GivenName: "E\xff", FamilyName: "M", JoinedOn: "2020-01-01"}, map[string]string{"given_name": "invalid_chars"}, ""},
		{"zero width space only", NewMember{GivenName: "\u200b", FamilyName: "\u200b", JoinedOn: "2020-01-01"}, map[string]string{"given_name": "invalid_chars", "family_name": "invalid_chars"}, ""},
		{"zero width space inside", NewMember{GivenName: "Er\u200bika", FamilyName: "M", JoinedOn: "2020-01-01"}, map[string]string{"given_name": "invalid_chars"}, ""},
		{"no letter", NewMember{GivenName: "E", FamilyName: "123", JoinedOn: "2020-01-01"}, map[string]string{"family_name": "invalid_chars"}, ""},
		{"no leap day", NewMember{GivenName: "E", FamilyName: "M", JoinedOn: "2021-02-29"}, map[string]string{"joined_on": "invalid_date"}, ""},
		{"short date", NewMember{GivenName: "E", FamilyName: "M", JoinedOn: "2021-2-1"}, map[string]string{"joined_on": "invalid_date"}, ""},
		{"date with time", NewMember{GivenName: "E", FamilyName: "M", JoinedOn: "2021-02-01T00:00:00Z"}, map[string]string{"joined_on": "invalid_date"}, ""},
		{"german date", NewMember{GivenName: "E", FamilyName: "M", JoinedOn: "01.02.2021"}, map[string]string{"joined_on": "invalid_date"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, _ := newService(t, 3, "2026-05-01T08:00:00Z")
			m, err := svc.Create(context.Background(), testActor, tc.in)
			if tc.wantFields != nil {
				wantFields(t, err, tc.wantFields)
				if strings.Contains(err.Error(), "Mustermann") || strings.Contains(err.Error(), "Eri") {
					t.Fatalf("error message contains input: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Create: %v", err)
			}
			if !uuidV4.MatchString(m.ID) {
				t.Errorf("id %q is not a UUIDv4", m.ID)
			}
			if m.GivenName != tc.wantGiven || m.LeftOn != "" || m.JoinedOn != tc.in.JoinedOn {
				t.Errorf("member = %+v", m)
			}
			got, err := svc.Get(context.Background(), m.ID)
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			if got != m {
				t.Errorf("stored %+v, returned %+v", got, m)
			}
			if want := parseTime(t, "2026-05-01T08:00:00Z"); !got.CreatedAt.Equal(want) || !got.UpdatedAt.Equal(want) {
				t.Errorf("times = %v / %v, want %v", got.CreatedAt, got.UpdatedAt, want)
			}
			if svc.Status(got) != StatusActive || svc.EraseAfter(got) != "" {
				t.Errorf("status %q, erase_after %q", svc.Status(got), svc.EraseAfter(got))
			}
		})
	}
}

func TestCheckName(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string // field code, "" if valid
	}{
		{"plain", "Erika", ""},
		{"hyphen and apostrophe", "O'Neill-Meier", ""},
		{"umlauts", "Özdemir", ""},
		{"combining accent", "Jose\u0301", ""},
		{"with digit", "Ludwig 2", ""},
		{"zero width non-joiner", "Mehr\u200cnoush", ""},
		{"zero width joiner", "\u0915\u094d\u200d\u0937", ""},
		{"zero width space", "Er\u200bika", CodeInvalidChars},
		{"word joiner", "Er\u2060ika", CodeInvalidChars},
		{"byte order mark", "\ufeffErika", CodeInvalidChars},
		{"soft hyphen", "Mus\u00adtermann", CodeInvalidChars},
		{"left-to-right mark", "Erika\u200e", CodeInvalidChars},
		{"arabic letter mark", "Erika\u061c", CodeInvalidChars},
		{"right-to-left override", "\u202eErika", CodeInvalidChars},
		{"isolate", "\u2066Erika\u2069", CodeInvalidChars},
		{"invisible times", "Er\u2062ika", CodeInvalidChars},
		{"tag character", "Erika\U000E0041", CodeInvalidChars},
		{"only zero width space", "\u200b", CodeInvalidChars},
		{"only joiners", "\u200c\u200d", CodeInvalidChars},
		{"only digits", "1234", CodeInvalidChars},
		{"only punctuation", "-.'", CodeInvalidChars},
		{"only combining mark", "\u0301", CodeInvalidChars},
		{"only symbol", "\u2605", CodeInvalidChars},
		{"tab inside", "Eri\tka", CodeInvalidChars},
		{"blank", " \t ", CodeRequired},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fields := map[string]string{}
			checkName(fields, "given_name", tc.in)
			if got := fields["given_name"]; got != tc.want {
				t.Errorf("checkName(%+q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestIDsAreUnique(t *testing.T) {
	seen := map[string]bool{}
	for range 1000 {
		id := newID()
		if !uuidV4.MatchString(id) || !validID(id) || seen[id] {
			t.Fatalf("bad or repeated id %q", id)
		}
		seen[id] = true
	}
}

func TestGetUnknown(t *testing.T) {
	svc, _, _ := newService(t, 3, "2026-05-01")
	for _, id := range []string{newID(), "", "1", "' OR 1=1 --", strings.ToUpper(newID())} {
		if _, err := svc.Get(context.Background(), id); !errors.Is(err, ErrNotFound) {
			t.Errorf("Get(%q) = %v, want ErrNotFound", id, err)
		}
	}
}

func TestUpdate(t *testing.T) {
	cases := []struct {
		name       string
		left       string
		changes    Changes
		wantFields map[string]string
		want       func(m Member) Member
	}{
		{"given name only", "", Changes{GivenName: ptr(" Erika-Maria ")}, nil,
			func(m Member) Member { m.GivenName = "Erika-Maria"; return m }},
		{"family name only", "", Changes{FamilyName: ptr("Musterfrau")}, nil,
			func(m Member) Member { m.FamilyName = "Musterfrau"; return m }},
		{"joined only", "", Changes{JoinedOn: ptr("2019-03-01")}, nil,
			func(m Member) Member { m.JoinedOn = "2019-03-01"; return m }},
		{"all three", "", Changes{GivenName: ptr("A"), FamilyName: ptr("B"), JoinedOn: ptr("2018-01-01")}, nil,
			func(m Member) Member { m.GivenName, m.FamilyName, m.JoinedOn = "A", "B", "2018-01-01"; return m }},
		{"joined up to left", "2024-06-30", Changes{JoinedOn: ptr("2024-06-30")}, nil,
			func(m Member) Member { m.JoinedOn = "2024-06-30"; return m }},
		{"empty name", "", Changes{GivenName: ptr(" ")}, map[string]string{"given_name": "required"}, nil},
		{"invisible name", "", Changes{FamilyName: ptr("\ufeff")}, map[string]string{"family_name": "invalid_chars"}, nil},
		{"bad date", "", Changes{JoinedOn: ptr("2020-13-01")}, map[string]string{"joined_on": "invalid_date"}, nil},
		{"empty date", "", Changes{JoinedOn: ptr("")}, map[string]string{"joined_on": "required"}, nil},
		{"joined after left", "2024-06-30", Changes{JoinedOn: ptr("2024-07-01")}, map[string]string{"joined_on": "after_left"}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			svc, c, _ := newService(t, 3, "2026-05-01T08:00:00Z")
			orig := mustCreate(t, svc, "Erika", "Mustermann", "2020-01-01")
			if tc.left != "" {
				orig = mustLeave(t, svc, orig.ID, tc.left)
			}
			c.set(t, "2026-05-02T09:30:00Z")
			m, err := svc.Update(ctx, testActor, orig.ID, tc.changes)
			stored, gerr := svc.Get(ctx, orig.ID)
			if gerr != nil {
				t.Fatal(gerr)
			}
			if tc.wantFields != nil {
				wantFields(t, err, tc.wantFields)
				if stored != orig {
					t.Fatalf("failed update changed the row: %+v", stored)
				}
				return
			}
			if err != nil {
				t.Fatalf("Update: %v", err)
			}
			want := tc.want(orig)
			want.UpdatedAt = parseTime(t, "2026-05-02T09:30:00Z")
			if m != want || stored != want {
				t.Fatalf("returned %+v\nstored   %+v\nwant     %+v", m, stored, want)
			}
		})
	}
}

func TestUpdateWithoutChangesAndUnknown(t *testing.T) {
	ctx := context.Background()
	svc, c, _ := newService(t, 3, "2026-05-01")
	orig := mustCreate(t, svc, "Erika", "Mustermann", "2020-01-01")
	c.set(t, "2026-06-01")
	m, err := svc.Update(ctx, testActor, orig.ID, Changes{})
	if err != nil || m != orig {
		t.Fatalf("empty update = %+v, %v; want unchanged %+v", m, err, orig)
	}
	for _, ch := range []Changes{{}, {GivenName: ptr("X")}} {
		if _, err := svc.Update(ctx, testActor, newID(), ch); !errors.Is(err, ErrNotFound) {
			t.Errorf("Update(unknown, %+v) = %v, want ErrNotFound", ch, err)
		}
	}
}

func TestLeave(t *testing.T) {
	cases := []struct {
		name       string
		left       string
		wantFields map[string]string
		wantStatus Status
		wantErase  string
	}{
		{"past", "2025-12-31", nil, StatusLeft, "2028-12-31"},
		{"today counts as left", "2026-05-01", nil, StatusLeft, "2029-12-31"},
		{"future stays active", "2026-12-31", nil, StatusActive, "2029-12-31"},
		{"on joining day", "2020-01-01", nil, StatusLeft, "2023-12-31"},
		{"before joined", "2019-12-31", map[string]string{"left_on": "before_joined"}, "", ""},
		{"invalid", "2026-02-30", map[string]string{"left_on": "invalid_date"}, "", ""},
		{"missing", "", map[string]string{"left_on": "required"}, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			svc, c, _ := newService(t, 3, "2026-05-01T08:00:00Z")
			orig := mustCreate(t, svc, "Erika", "Mustermann", "2020-01-01")
			c.set(t, "2026-05-01T10:00:00Z")
			m, err := svc.Leave(ctx, testActor, orig.ID, tc.left)
			if tc.wantFields != nil {
				wantFields(t, err, tc.wantFields)
				if stored, _ := svc.Get(ctx, orig.ID); stored != orig {
					t.Fatalf("failed leave changed the row: %+v", stored)
				}
				return
			}
			if err != nil {
				t.Fatalf("Leave: %v", err)
			}
			stored, _ := svc.Get(ctx, orig.ID)
			if stored != m || m.LeftOn != tc.left || !m.UpdatedAt.Equal(c.t) {
				t.Fatalf("returned %+v, stored %+v", m, stored)
			}
			if got := svc.Status(m); got != tc.wantStatus {
				t.Errorf("status = %q, want %q", got, tc.wantStatus)
			}
			if got := svc.EraseAfter(m); got != tc.wantErase {
				t.Errorf("erase_after = %q, want %q", got, tc.wantErase)
			}
		})
	}
}

func TestLeaveAgainChangesDate(t *testing.T) {
	ctx := context.Background()
	svc, c, _ := newService(t, 3, "2026-05-01")
	m := mustCreate(t, svc, "Erika", "Mustermann", "2020-01-01")
	mustLeave(t, svc, m.ID, "2026-12-31")
	m = mustLeave(t, svc, m.ID, "2026-03-31")
	if m.LeftOn != "2026-03-31" || svc.Status(m) != StatusLeft {
		t.Fatalf("after second leave: %+v, %q", m, svc.Status(m))
	}
	c.set(t, "2026-01-01")
	if svc.Status(m) != StatusActive {
		t.Fatalf("status before leaving day = %q", svc.Status(m))
	}
	if _, err := svc.Leave(ctx, testActor, newID(), "2026-01-01"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Leave(unknown) = %v, want ErrNotFound", err)
	}
}

func TestList(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newService(t, 3, "2026-05-01")
	type person struct{ given, family, left string }
	people := []person{
		{"Zoe", "Abel", ""},
		{"Anna", "Becker", "2025-01-31"}, // left
		{"Anna", "Abel", "2026-12-31"},   // notice to a date, still active
		{"Bert", "Abel", "2026-05-01"},   // leaves today: left
		{"Carl", "Cramer", ""},
		{"Anna", "Abel", ""}, // same name as above, ordered by id
	}
	ids := map[string][]string{}
	for _, p := range people {
		m := mustCreate(t, svc, p.given, p.family, "2020-01-01")
		if p.left != "" {
			mustLeave(t, svc, m.ID, p.left)
		}
		ids[p.given+" "+p.family] = append(ids[p.given+" "+p.family], m.ID)
	}
	twoAnnas := ids["Anna Abel"]
	if twoAnnas[0] > twoAnnas[1] {
		twoAnnas[0], twoAnnas[1] = twoAnnas[1], twoAnnas[0]
	}

	names := func(ms []Member) []string {
		var out []string
		for _, m := range ms {
			out = append(out, m.GivenName+" "+m.FamilyName)
		}
		return out
	}
	cases := []struct {
		opt  ListOptions
		want []string
	}{
		{ListOptions{}, []string{"Anna Abel", "Anna Abel", "Zoe Abel", "Carl Cramer"}},
		{ListOptions{Status: StatusActive}, []string{"Anna Abel", "Anna Abel", "Zoe Abel", "Carl Cramer"}},
		{ListOptions{Status: StatusLeft}, []string{"Bert Abel", "Anna Becker"}},
		{ListOptions{Status: StatusAll}, []string{"Anna Abel", "Anna Abel", "Bert Abel", "Zoe Abel", "Anna Becker", "Carl Cramer"}},
		{ListOptions{Status: StatusAll, Limit: 2}, []string{"Anna Abel", "Anna Abel"}},
		{ListOptions{Status: StatusAll, Limit: 2, Offset: 2}, []string{"Bert Abel", "Zoe Abel"}},
		{ListOptions{Status: StatusAll, Offset: 10}, nil},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%+v", tc.opt), func(t *testing.T) {
			ms, err := svc.List(ctx, tc.opt)
			if err != nil {
				t.Fatal(err)
			}
			if fmt.Sprint(names(ms)) != fmt.Sprint(tc.want) {
				t.Fatalf("got %q, want %q", names(ms), tc.want)
			}
		})
	}

	// Same names are ordered by id, the same way on every call.
	for range 3 {
		ms, _ := svc.List(ctx, ListOptions{Status: StatusActive, Limit: 2})
		if ms[0].ID != twoAnnas[0] || ms[1].ID != twoAnnas[1] {
			t.Fatalf("order of equal names is not by id")
		}
	}

	if _, err := svc.List(ctx, ListOptions{Status: "gone"}); err == nil {
		t.Fatal("unknown status accepted")
	}

	for status, want := range map[Status]int{"": 4, StatusActive: 4, StatusLeft: 2, StatusAll: 6} {
		if n, err := svc.Count(ctx, status); err != nil || n != want {
			t.Errorf("Count(%q) = %d, %v, want %d", status, n, err, want)
		}
	}
	if _, err := svc.Count(ctx, "gone"); err == nil {
		t.Fatal("Count accepted an unknown status")
	}
}

func TestListLimit(t *testing.T) {
	ctx := context.Background()
	svc, _, st := newService(t, 3, "2026-05-01")
	// Bulk insert; going through Create 600 times would only slow the test.
	tx, err := st.DB().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 600 {
		if _, err := tx.ExecContext(ctx, `INSERT INTO members (id, given_name, family_name, joined_on, left_on, created_at, updated_at) VALUES (?, 'A', ?, '2020-01-01', NULL, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
			newID(), fmt.Sprintf("N%03d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ limit, want int }{{0, 100}, {-5, 100}, {1, 1}, {500, 500}, {501, 500}, {100000, 500}} {
		ms, err := svc.List(ctx, ListOptions{Limit: tc.limit})
		if err != nil {
			t.Fatal(err)
		}
		if len(ms) != tc.want {
			t.Errorf("limit %d: %d rows, want %d", tc.limit, len(ms), tc.want)
		}
	}
}

func TestPurgeExpired(t *testing.T) {
	cases := []struct {
		name      string
		retention int
		left      string // "" = no leaving date
		today     string
		wantKept  bool
	}{
		{"N=3 last day kept", 3, "2023-06-30", "2026-12-31T23:59:59Z", true},
		{"N=3 erased on new year", 3, "2023-06-30", "2027-01-01T00:00:00Z", false},
		{"N=3 left on 31 Dec", 3, "2023-12-31", "2026-12-31", true},
		{"N=3 left on 1 Jan", 3, "2023-01-01", "2027-01-01", false},
		{"N=0 kept in year of leaving", 0, "2026-01-01", "2026-12-31", true},
		{"N=0 erased next year", 0, "2026-12-31", "2027-01-01", false},
		{"N=10", 10, "2016-06-30", "2026-12-31", true},
		{"N=10 erased", 10, "2016-06-30", "2027-01-01", false},
		{"no leaving date, joined long ago", 0, "", "2090-01-01", true},
		{"leaving in the future", 0, "2030-12-31", "2026-05-01", true},
		{"leaving in the future, next year", 0, "2027-06-30", "2026-12-31", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			svc, c, _ := newService(t, tc.retention, "2026-01-01")
			m := mustCreate(t, svc, "Erika", "Mustermann", "2000-01-01")
			if tc.left != "" {
				mustLeave(t, svc, m.ID, tc.left)
			}
			other := mustCreate(t, svc, "Max", "Mustermann", "2000-01-01")
			c.set(t, tc.today)
			n, err := svc.PurgeExpired(ctx)
			if err != nil {
				t.Fatal(err)
			}
			_, err = svc.Get(ctx, m.ID)
			if kept := err == nil; kept != tc.wantKept {
				t.Fatalf("kept = %v (n=%d, err=%v), want %v", kept, n, err, tc.wantKept)
			}
			if wantN := map[bool]int{true: 0, false: 1}[tc.wantKept]; n != wantN {
				t.Errorf("purged %d, want %d", n, wantN)
			}
			if _, err := svc.Get(ctx, other.ID); err != nil {
				t.Errorf("member without leaving date was erased: %v", err)
			}
		})
	}
}

// A shorter retention applies to members who left before the change.
func TestPurgeUsesCurrentRetention(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	long := newServiceOn(t, st, 10)
	c := &clock{}
	c.set(t, "2026-05-01")
	long.now = c.now
	m := mustCreate(t, long, "Erika", "Mustermann", "2000-01-01")
	mustLeave(t, long, m.ID, "2022-06-30")
	if n, _ := long.PurgeExpired(ctx); n != 0 {
		t.Fatalf("N=10 purged %d", n)
	}
	short := newServiceOn(t, st, 3)
	short.now = c.now
	if n, _ := short.PurgeExpired(ctx); n != 1 {
		t.Fatalf("N=3 purged %d, want 1", n)
	}
}

func TestPurgeLeavesNoTraceOnDisk(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "core.db")
	st, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := newServiceOn(t, st, 0)
	c := &clock{}
	c.set(t, "2026-05-01")
	svc.now = c.now
	marker := "Zebulon-Quirinius-Purgetest"
	// The optional fields go with the row.
	enable(t, svc, FieldEmail, FieldCity)
	m, err := svc.Create(ctx, testActor, NewMember{GivenName: marker, FamilyName: marker, JoinedOn: "2000-01-01",
		Optional: map[string]string{FieldEmail: marker + "@example.org", FieldCity: marker + "stadt"}})
	if err != nil {
		t.Fatal(err)
	}
	mustLeave(t, svc, m.ID, "2025-06-30")

	if n, err := svc.PurgeExpired(ctx); err != nil || n != 1 {
		t.Fatalf("PurgeExpired = %d, %v", n, err)
	}
	// The part core of the queued erasure (package erasure) checkpoints.
	if err := st.Checkpoint(ctx); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{path, path + "-wal"} {
		b, err := os.ReadFile(f)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		if bytes.Contains(b, []byte(marker)) {
			t.Errorf("%s still holds the erased name", filepath.Base(f))
		}
	}
}

func TestAuditCreateAndLeave(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newService(t, 3, "2026-05-01")
	m := mustCreate(t, svc, "Erika", "Mustermann", "2020-01-01")
	target := "member/" + m.ID
	mustLeave(t, svc, m.ID, "2026-12-31")
	mustLeave(t, svc, m.ID, "2026-06-30")
	wantRecords(t, svc,
		"user/test-admin member.create "+target+" map[]",
		"user/test-admin member.leave "+target+" map[]",
		"user/test-admin member.leave "+target+" map[replaced:true]",
	)

	// Failures before the change leave no entry.
	for _, err := range []error{
		func() error { _, err := svc.Create(ctx, testActor, NewMember{}); return err }(),
		func() error { _, err := svc.Leave(ctx, testActor, m.ID, "2019-12-31"); return err }(),
		func() error { _, err := svc.Leave(ctx, testActor, m.ID, "kein Datum"); return err }(),
		func() error { _, err := svc.Leave(ctx, testActor, newID(), "2026-01-01"); return err }(),
	} {
		if err == nil {
			t.Fatal("invalid call succeeded")
		}
	}
	if n := len(records(t, svc)); n != 3 {
		t.Fatalf("%d entries after failed calls, want 3", n)
	}
}

func TestAuditUpdateRecordsChangedFields(t *testing.T) {
	cases := []struct {
		name       string
		changes    Changes
		wantFields string // "" = no entry and no write
	}{
		{"family and joined, given unchanged", Changes{GivenName: ptr("Erika"), FamilyName: ptr("Musterfrau"), JoinedOn: ptr("2019-03-01")}, "family_name,joined_on"},
		{"given only", Changes{GivenName: ptr("Erika-Maria")}, "given_name"},
		{"joined only", Changes{JoinedOn: ptr("2019-03-01")}, "joined_on"},
		{"all three", Changes{GivenName: ptr("A"), FamilyName: ptr("B"), JoinedOn: ptr("2018-01-01")}, "family_name,given_name,joined_on"},
		{"same values", Changes{GivenName: ptr("Erika"), FamilyName: ptr("Mustermann"), JoinedOn: ptr("2020-01-01")}, ""},
		{"same after trimming", Changes{GivenName: ptr("  Erika ")}, ""},
		{"no fields", Changes{}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			svc, c, _ := newService(t, 3, "2026-05-01T08:00:00Z")
			orig := mustCreate(t, svc, "Erika", "Mustermann", "2020-01-01")
			c.set(t, "2026-05-02T09:30:00Z")
			m, err := svc.Update(ctx, testActor, orig.ID, tc.changes)
			if err != nil {
				t.Fatal(err)
			}
			stored, err := svc.Get(ctx, orig.ID)
			if err != nil {
				t.Fatal(err)
			}
			create := "user/test-admin member.create member/" + orig.ID + " map[]"
			if tc.wantFields == "" {
				if m != orig || stored != orig {
					t.Fatalf("update without a changed value wrote: returned %+v, stored %+v", m, stored)
				}
				wantRecords(t, svc, create)
				return
			}
			if !stored.UpdatedAt.Equal(c.t) {
				t.Errorf("updated_at = %v, want %v", stored.UpdatedAt, c.t)
			}
			wantRecords(t, svc, create, "user/test-admin member.update member/"+orig.ID+" map[fields:"+tc.wantFields+"]")
		})
	}
}

func TestAuditUpdateFailuresLeaveNoEntry(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newService(t, 3, "2026-05-01")
	m := mustCreate(t, svc, "Erika", "Mustermann", "2020-01-01")
	mustLeave(t, svc, m.ID, "2024-06-30")
	for _, tc := range []struct {
		id string
		c  Changes
	}{
		{m.ID, Changes{GivenName: ptr("")}},
		{m.ID, Changes{JoinedOn: ptr("2020-02-30")}},
		{m.ID, Changes{JoinedOn: ptr("2025-01-01")}}, // after leaving
		{newID(), Changes{GivenName: ptr("X")}},
		{"kaputt", Changes{GivenName: ptr("X")}},
	} {
		if _, err := svc.Update(ctx, testActor, tc.id, tc.c); err == nil {
			t.Fatalf("Update(%s, %+v) succeeded", tc.id, tc.c)
		}
	}
	// The actor is checked even if there is nothing to change.
	if _, err := svc.Update(ctx, audit.Actor{Type: audit.ActorUser}, m.ID, Changes{}); err == nil {
		t.Fatal("Update without actor id succeeded")
	}
	if n := len(records(t, svc)); n != 2 {
		t.Fatalf("%d entries after failed updates, want 2 (create, leave)", n)
	}
}

// snapshot returns every member row, to show that a failed call changed
// nothing.
func snapshot(t *testing.T, st *store.Store) string {
	t.Helper()
	rows, err := st.DB().Query(`SELECT id, given_name, family_name, joined_on, IFNULL(left_on, ''), created_at, updated_at FROM members ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var b strings.Builder
	for rows.Next() {
		var v [7]string
		if err := rows.Scan(&v[0], &v[1], &v[2], &v[3], &v[4], &v[5], &v[6]); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintln(&b, v)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// A change is only possible together with its audit entry. An invalid
// actor is no input error of the client.
func TestAuditFailureRollsBack(t *testing.T) {
	actors := []struct {
		name    string
		by      audit.Actor
		isAudit bool // rejected only by the audit log
	}{
		{"id too long for the audit log", audit.Actor{Type: audit.ActorUser, ID: strings.Repeat("p", 65)}, true},
		{"empty id", audit.Actor{Type: audit.ActorUser}, false},
		{"unknown type", audit.Actor{Type: "robot", ID: "r1"}, false},
		{"zero actor", audit.Actor{}, false},
	}
	calls := []struct {
		name string
		call func(svc *Service, by audit.Actor, id string) error
	}{
		{"create", func(svc *Service, by audit.Actor, _ string) error {
			_, err := svc.Create(context.Background(), by, NewMember{GivenName: "Erika", FamilyName: "Mustermann", JoinedOn: "2020-01-01"})
			return err
		}},
		{"update", func(svc *Service, by audit.Actor, id string) error {
			_, err := svc.Update(context.Background(), by, id, Changes{FamilyName: ptr("Musterfrau")})
			return err
		}},
		{"leave", func(svc *Service, by audit.Actor, id string) error {
			_, err := svc.Leave(context.Background(), by, id, "2026-12-31")
			return err
		}},
		{"leave again", func(svc *Service, by audit.Actor, id string) error {
			_, err := svc.Leave(context.Background(), by, id, "2026-06-30")
			return err
		}},
		{"cancel leave", func(svc *Service, by audit.Actor, id string) error {
			_, err := svc.CancelLeave(context.Background(), by, id)
			return err
		}},
	}
	for _, a := range actors {
		for _, c := range calls {
			t.Run(a.name+"/"+c.name, func(t *testing.T) {
				svc, _, st := newService(t, 3, "2026-05-01")
				m := mustCreate(t, svc, "Max", "Muster", "2010-01-01")
				if c.name == "leave again" || c.name == "cancel leave" {
					mustLeave(t, svc, m.ID, "2027-12-31")
				}
				before, entries := snapshot(t, st), records(t, svc)
				err := c.call(svc, a.by, m.ID)
				if err == nil {
					t.Fatal("call succeeded")
				}
				var verr *ValidationError
				if errors.As(err, &verr) || errors.Is(err, ErrNotFound) {
					t.Fatalf("err = %v; an invalid actor must not look like a client error", err)
				}
				if got := errors.Is(err, audit.ErrInvalidEntry); got != a.isAudit {
					t.Errorf("errors.Is(err, audit.ErrInvalidEntry) = %v, want %v (err: %v)", got, a.isAudit, err)
				}
				if after := snapshot(t, st); after != before {
					t.Fatalf("members changed:\n%s\nwant\n%s", after, before)
				}
				if got := records(t, svc); fmt.Sprint(got) != fmt.Sprint(entries) {
					t.Fatalf("audit entries changed: %q", got)
				}
			})
		}
	}
}

func TestAuditFailsClosedOnBrokenStore(t *testing.T) {
	svc, _, st := newService(t, 3, "2026-05-01")
	m := mustCreate(t, svc, "Erika", "Mustermann", "2020-01-01")
	// Without the audit table every write must fail and roll back.
	if _, err := st.DB().Exec(`ALTER TABLE audit_log RENAME TO audit_log_gone`); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, st)
	ctx := context.Background()
	for name, err := range map[string]error{
		"create": func() error {
			_, err := svc.Create(ctx, testActor, NewMember{GivenName: "Max", FamilyName: "Muster", JoinedOn: "2010-01-01"})
			return err
		}(),
		"update": func() error {
			_, err := svc.Update(ctx, testActor, m.ID, Changes{GivenName: ptr("Erika-Maria")})
			return err
		}(),
		"leave": func() error { _, err := svc.Leave(ctx, testActor, m.ID, "2026-12-31"); return err }(),
	} {
		if err == nil {
			t.Errorf("%s succeeded without audit log", name)
		}
	}
	if after := snapshot(t, st); after != before {
		t.Fatalf("members changed:\n%s\nwant\n%s", after, before)
	}
	mustLeaveRaw(t, st, m.ID, "2020-06-30")
	before = snapshot(t, st)
	if n, err := svc.PurgeExpired(ctx); err == nil || n != 0 {
		t.Errorf("PurgeExpired = %d, %v; want an error", n, err)
	}
	if after := snapshot(t, st); after != before {
		t.Fatalf("members changed:\n%s\nwant\n%s", after, before)
	}
	// Reading still works.
	if _, err := svc.Get(ctx, m.ID); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if _, err := svc.List(ctx, ListOptions{Status: StatusAll}); err != nil {
		t.Fatalf("List: %v", err)
	}
}

// mustLeaveRaw sets left_on directly, bypassing service and audit log.
func mustLeaveRaw(t *testing.T, st *store.Store, id, left string) {
	t.Helper()
	if _, err := st.DB().Exec(`UPDATE members SET left_on = ? WHERE id = ?`, left, id); err != nil {
		t.Fatal(err)
	}
}

func TestAuditPurge(t *testing.T) {
	ctx := context.Background()
	svc, c, _ := newService(t, 3, "2026-05-01")
	var expired []string
	for _, left := range []string{"2022-06-30", "2021-01-01"} {
		m := mustCreate(t, svc, "Erika", "Mustermann", "2000-01-01")
		mustLeave(t, svc, m.ID, left)
		expired = append(expired, m.ID)
	}
	kept := mustCreate(t, svc, "Max", "Mustermann", "2000-01-01")
	mustLeave(t, svc, kept.ID, "2023-01-01")
	before := len(records(t, svc))

	if n, err := svc.PurgeExpired(ctx); err != nil || n != 2 {
		t.Fatalf("PurgeExpired = %d, %v; want 2", n, err)
	}
	recs, err := svc.log.List(ctx, audit.Filter{Action: ActionErase})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range recs {
		got = append(got, recordString(r))
	}
	slices.Sort(got)
	var want []string
	for _, id := range expired {
		want = append(want, "system/members member.erase member/"+id+" map[reason:retention]")
	}
	slices.Sort(want)
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("erase entries:\n got %q\nwant %q", got, want)
	}
	if n := len(records(t, svc)); n != before+2 {
		t.Fatalf("%d entries, want %d", n, before+2)
	}

	// Nothing left to erase: no entry.
	c.set(t, "2026-05-02")
	if n, err := svc.PurgeExpired(ctx); err != nil || n != 0 {
		t.Fatalf("second PurgeExpired = %d, %v; want 0", n, err)
	}
	if n := len(records(t, svc)); n != before+2 {
		t.Fatalf("%d entries after an empty purge, want %d", n, before+2)
	}
}

// Every change of one member is found under its id (access request, GDPR
// Art. 15).
func TestAuditListBySubject(t *testing.T) {
	ctx := context.Background()
	svc, c, _ := newService(t, 0, "2026-05-01")
	m := mustCreate(t, svc, "Erika", "Mustermann", "2020-01-01")
	other := mustCreate(t, svc, "Max", "Muster", "2020-01-01")
	if _, err := svc.Update(ctx, testActor, m.ID, Changes{FamilyName: ptr("Musterfrau")}); err != nil {
		t.Fatal(err)
	}
	mustLeave(t, svc, m.ID, "2026-04-30")
	c.set(t, "2027-01-01")
	if n, err := svc.PurgeExpired(ctx); err != nil || n != 1 {
		t.Fatalf("PurgeExpired = %d, %v", n, err)
	}
	recs, err := svc.log.ListBySubject(ctx, m.ID, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	var actions []string
	for _, r := range recs {
		if r.Target != (audit.Target{Type: TargetType, ID: m.ID}) {
			t.Errorf("entry %d has target %+v", r.Seq, r.Target)
		}
		actions = append(actions, r.Action)
	}
	if want := []string{ActionErase, ActionLeave, ActionUpdate, ActionCreate}; !slices.Equal(actions, want) {
		t.Fatalf("actions = %v, want %v", actions, want)
	}
	if recs, _ := svc.log.ListBySubject(ctx, other.ID, 0, 0); len(recs) != 1 || recs[0].Action != ActionCreate {
		t.Fatalf("other member: %v", recs)
	}
}

// The hook after Leave gets the member id after the change is committed; an
// error of the hook does not fail Leave. A failed Leave runs no hook.
func TestAfterLeaveHook(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newService(t, 3, "2026-05-01")
	m := mustCreate(t, svc, "Erika", "Mustermann", "2020-01-01")
	var calls []string
	var hookErr error
	svc.SetAfterLeave(func(ctx context.Context, id string) error {
		stored, err := svc.Get(ctx, id)
		if err != nil || stored.LeftOn == "" {
			t.Errorf("hook ran before the leaving date was stored: %+v, %v", stored, err)
		}
		calls = append(calls, id)
		return hookErr
	})
	mustLeave(t, svc, m.ID, "2026-05-01")
	hookErr = errors.New("boom")
	if _, err := svc.Leave(ctx, testActor, m.ID, "2026-04-30"); err != nil {
		t.Fatalf("Leave with failing hook = %v", err)
	}
	if _, err := svc.Leave(ctx, testActor, m.ID, "2019-01-01"); err == nil {
		t.Fatal("Leave before joining succeeded")
	}
	if _, err := svc.Leave(ctx, testActor, newID(), "2026-01-01"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Leave(unknown) = %v", err)
	}
	if fmt.Sprint(calls) != fmt.Sprint([]string{m.ID, m.ID}) {
		t.Fatalf("hook calls = %v, want twice %s", calls, m.ID)
	}
}

// The leave guard gets actor and member id before anything changes; its
// error stops Leave: no new date, no member.leave entry, no after-leave
// hook. Without an error Leave goes on as without a guard.
func TestLeaveGuard(t *testing.T) {
	errBoom := errors.New("boom")
	cases := []struct {
		name     string
		previous string // leaving date before the call, "" for none
		guardErr error
	}{
		{"refused, new date", "", access.ErrForbidden},
		{"refused, replacing", "2026-12-31", access.ErrForbidden},
		{"fails, new date", "", errBoom},
		{"fails, replacing", "2026-12-31", errBoom},
		{"allowed, new date", "", nil},
		{"allowed, replacing", "2026-12-31", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			svc, _, _ := newService(t, 3, "2026-05-01")
			m := mustCreate(t, svc, "Erika", "Mustermann", "2020-01-01")
			if tc.previous != "" {
				m = mustLeave(t, svc, m.ID, tc.previous)
			}
			before := records(t, svc)
			var guarded []string
			svc.SetLeaveGuard(func(_ context.Context, by audit.Actor, id string, leftOn string) error {
				guarded = append(guarded, fmt.Sprintf("%s/%s %s %v", by.Type, by.ID, id, leftOn != ""))
				return tc.guardErr
			})
			var after int
			svc.SetAfterLeave(func(context.Context, string) error { after++; return nil })

			got, err := svc.Leave(ctx, testActor, m.ID, "2026-06-30")
			if want := []string{"user/test-admin " + m.ID + " true"}; !slices.Equal(guarded, want) {
				t.Fatalf("guard calls = %q, want %q", guarded, want)
			}
			stored, _ := svc.Get(ctx, m.ID)
			if tc.guardErr != nil {
				if !errors.Is(err, tc.guardErr) {
					t.Fatalf("Leave = %v, want %v", err, tc.guardErr)
				}
				if stored != m || stored.LeftOn != tc.previous {
					t.Fatalf("refused leave changed the row: %+v, want %+v", stored, m)
				}
				if got := records(t, svc); !slices.Equal(got, before) {
					t.Fatalf("refused leave recorded %q", got[len(before):])
				}
				if after != 0 {
					t.Fatalf("after-leave hook ran %d times", after)
				}
				return
			}
			if err != nil || got.LeftOn != "2026-06-30" || stored != got {
				t.Fatalf("Leave = %+v, %v; stored %+v", got, err, stored)
			}
			if n := len(records(t, svc)) - len(before); n != 1 || after != 1 {
				t.Fatalf("new entries = %d, after-leave calls = %d, want 1 and 1", n, after)
			}
		})
	}
}

// The guard runs only after date and id are checked.
func TestLeaveGuardAfterChecks(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newService(t, 3, "2026-05-01")
	m := mustCreate(t, svc, "Erika", "Mustermann", "2020-01-01")
	var calls int
	svc.SetLeaveGuard(func(context.Context, audit.Actor, string, string) error { calls++; return nil })
	if _, err := svc.Leave(ctx, testActor, m.ID, "2026-02-30"); err == nil {
		t.Fatal("Leave with an invalid date succeeded")
	}
	if _, err := svc.Leave(ctx, testActor, "not-an-id", "2026-01-01"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Leave(bad id) = %v", err)
	}
	if calls != 0 {
		t.Fatalf("guard ran %d times before the checks passed", calls)
	}
}

// CancelLeave removes only a leaving date after today. The guard gets actor
// and id after the id check and before anything changes; its error stops
// the call. The after-leave hook never runs.
func TestCancelLeave(t *testing.T) {
	errBoom := errors.New("boom")
	cases := []struct {
		name      string
		left      string // leaving date before the call, "" for none
		id        string // "" for the member's id
		guardErr  error
		wantErr   error
		wantGuard bool
		wantEntry bool
	}{
		{"future date", "2026-12-31", "", nil, nil, true, true},
		{"tomorrow", "2026-05-02", "", nil, nil, true, true},
		{"no date", "", "", nil, nil, true, false},
		{"today", "2026-05-01", "", nil, ErrAlreadyLeft, true, false},
		{"past date", "2025-12-31", "", nil, ErrAlreadyLeft, true, false},
		{"malformed id", "2026-12-31", "not-an-id", nil, ErrNotFound, false, false},
		{"unknown id", "2026-12-31", newID(), nil, ErrNotFound, true, false},
		{"guard refuses", "2026-12-31", "", access.ErrForbidden, access.ErrForbidden, true, false},
		{"guard fails", "2026-12-31", "", errBoom, errBoom, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			svc, c, _ := newService(t, 3, "2026-04-01")
			m := mustCreate(t, svc, "Erika", "Mustermann", "2020-01-01")
			if tc.left != "" {
				m = mustLeave(t, svc, m.ID, tc.left)
			}
			c.set(t, "2026-05-01T21:00:00Z")
			id := tc.id
			if id == "" {
				id = m.ID
			}
			before := records(t, svc)
			var guarded []string
			svc.SetLeaveGuard(func(_ context.Context, by audit.Actor, gid string, leftOn string) error {
				guarded = append(guarded, fmt.Sprintf("%s/%s %s %v", by.Type, by.ID, gid, leftOn != ""))
				return tc.guardErr
			})
			var after int
			svc.SetAfterLeave(func(context.Context, string) error { after++; return nil })

			got, err := svc.CancelLeave(ctx, testActor, id)
			stored, _ := svc.Get(ctx, m.ID)
			if after != 0 {
				t.Fatalf("after-leave hook ran %d times", after)
			}
			var wantGuarded []string
			if tc.wantGuard {
				wantGuarded = []string{"user/test-admin " + id + " false"}
			}
			if !slices.Equal(guarded, wantGuarded) {
				t.Fatalf("guard calls = %q, want %q", guarded, wantGuarded)
			}
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("CancelLeave = %v, want %v", err, tc.wantErr)
				}
				if stored != m {
					t.Fatalf("failed cancel changed the row: %+v, want %+v", stored, m)
				}
				wantRecords(t, svc, before...)
				return
			}
			if err != nil {
				t.Fatalf("CancelLeave: %v", err)
			}
			if got != stored || got.LeftOn != "" || svc.Status(got) != StatusActive {
				t.Fatalf("returned %+v, stored %+v", got, stored)
			}
			if !tc.wantEntry {
				if stored != m {
					t.Fatalf("cancel without a date changed the row: %+v, want %+v", stored, m)
				}
				wantRecords(t, svc, before...)
				return
			}
			if !got.UpdatedAt.Equal(c.t) {
				t.Fatalf("updated_at = %v, want %v", got.UpdatedAt, c.t)
			}
			wantRecords(t, svc, append(slices.Clip(before), "user/test-admin member.leave_cancel member/"+m.ID+" map[]")...)
		})
	}
}

// The hook of SetLeaveTx runs in the transaction of Leave with actor and
// member; its error undoes the leaving date.
func TestLeaveTxHook(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newService(t, 3, "2026-05-01")
	m := mustCreate(t, svc, "Erika", "Mustermann", "2020-01-01")
	var calls []string
	var hookErr error
	svc.SetLeaveTx(func(_ context.Context, tx *sql.Tx, by audit.Actor, id string) error {
		var leftOn sql.NullString
		if err := tx.QueryRow(`SELECT left_on FROM members WHERE id = ?`, id).Scan(&leftOn); err != nil || !leftOn.Valid {
			t.Errorf("hook ran before the leaving date was stored: %v, %v", leftOn, err)
		}
		calls = append(calls, by.ID+" "+id)
		return hookErr
	})
	mustLeave(t, svc, m.ID, "2026-06-01")
	hookErr = errors.New("boom")
	if _, err := svc.Leave(ctx, testActor, m.ID, "2026-07-01"); !errors.Is(err, hookErr) {
		t.Fatalf("Leave with failing hook = %v", err)
	}
	if got, err := svc.Get(ctx, m.ID); err != nil || got.LeftOn != "2026-06-01" {
		t.Fatalf("after the failed hook: %+v, %v", got, err)
	}
	if fmt.Sprint(calls) != fmt.Sprint([]string{testActor.ID + " " + m.ID, testActor.ID + " " + m.ID}) {
		t.Fatalf("hook calls = %v", calls)
	}
}

// The hook of SetLeaveCheckTx runs in the transaction of Leave,
// CancelLeave and an import that changes a leaving date, after the new
// date is stored, with the date before; its error undoes the change.
func TestLeaveCheckTxHook(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newService(t, 3, "2026-05-01")
	m := mustCreate(t, svc, "Erika", "Mustermann", "2020-01-01")
	var calls []string
	var hookErr error
	svc.SetLeaveCheckTx(func(_ context.Context, tx *sql.Tx, by audit.Actor, id, oldLeftOn string) error {
		var leftOn sql.NullString
		if err := tx.QueryRow(`SELECT left_on FROM members WHERE id = ?`, id).Scan(&leftOn); err != nil {
			t.Error(err)
		}
		calls = append(calls, fmt.Sprintf("%s %q->%q", by.ID, oldLeftOn, leftOn.String))
		return hookErr
	})
	mustLeave(t, svc, m.ID, "2026-06-01")
	mustLeave(t, svc, m.ID, "2026-07-01")
	if _, err := svc.CancelLeave(ctx, testActor, m.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Import(ctx, testActor, nil, []ImportUpdate{{ID: m.ID, LeftOn: "2026-08-01"}}, nil); err != nil {
		t.Fatal(err)
	}
	a := testActor.ID
	want := []string{a + ` ""->"2026-06-01"`, a + ` "2026-06-01"->"2026-07-01"`, a + ` "2026-07-01"->""`, a + ` ""->"2026-08-01"`}
	if !slices.Equal(calls, want) {
		t.Fatalf("hook calls = %q, want %q", calls, want)
	}

	hookErr = errors.New("boom")
	before := len(records(t, svc))
	for name, fn := range map[string]func() error{
		"leave":        func() error { _, err := svc.Leave(ctx, testActor, m.ID, "2026-09-01"); return err },
		"cancel leave": func() error { _, err := svc.CancelLeave(ctx, testActor, m.ID); return err },
		"import": func() error {
			_, err := svc.Import(ctx, testActor, nil, []ImportUpdate{{ID: m.ID, LeftOn: "2026-09-01"}}, nil)
			return err
		},
	} {
		if err := fn(); !errors.Is(err, hookErr) {
			t.Fatalf("%s with failing hook = %v", name, err)
		}
		if got, err := svc.Get(ctx, m.ID); err != nil || got.LeftOn != "2026-08-01" {
			t.Fatalf("%s: after the failed hook: %+v, %v", name, got, err)
		}
	}
	if got := len(records(t, svc)); got != before {
		t.Fatalf("failed hooks recorded %d entries", got-before)
	}
}
