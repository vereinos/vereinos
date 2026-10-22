package members

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/store"
	"codeberg.org/oerm/vereinos/core/internal/store/storetest"
)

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
	svc, err := New(st, retention)
	if err != nil {
		t.Fatal(err)
	}
	c := &clock{}
	c.set(t, today)
	svc.now = c.now
	return svc, c, st
}

func mustCreate(t *testing.T, svc *Service, given, family, joined string) Member {
	t.Helper()
	m, err := svc.Create(context.Background(), NewMember{GivenName: given, FamilyName: family, JoinedOn: joined})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return m
}

func mustLeave(t *testing.T, svc *Service, id, left string) Member {
	t.Helper()
	m, err := svc.Leave(context.Background(), id, left)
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
		`INSERT INTO members VALUES ('a', '', 'B', '2020-01-01', NULL, 'x', 'x')`,
		`INSERT INTO members VALUES ('a', 'A', 'B', '2020-1-1', NULL, 'x', 'x')`,
		`INSERT INTO members VALUES ('a', 'A', 'B', '2020-01-01', '2019-12-31', 'x', 'x')`,
		`INSERT INTO members VALUES (NULL, 'A', 'B', '2020-01-01', NULL, 'x', 'x')`,
	} {
		if _, err := st.DB().ExecContext(ctx, q); err == nil {
			t.Errorf("accepted: %s", q)
		}
	}
}

func TestNew(t *testing.T) {
	st := storetest.New(t)
	for _, n := range []int{-1, 11} {
		if _, err := New(st, n); err == nil {
			t.Errorf("New(st, %d) succeeded", n)
		}
	}
	if _, err := New(nil, 3); err == nil {
		t.Error("New(nil, 3) succeeded")
	}
	for _, n := range []int{0, 3, 10} {
		if _, err := New(st, n); err != nil {
			t.Errorf("New(st, %d): %v", n, err)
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
		{"valid", NewMember{"Erika", "Mustermann", "2020-02-29"}, nil, "Erika"},
		{"trimmed", NewMember{"  Erika \t", " Mustermann ", "2020-01-01"}, nil, "Erika"},
		{"100 runes", NewMember{long, "M", "2020-01-01"}, nil, long},
		{"joiner allowed", NewMember{"Mehr‌noush", "M", "2020-01-01"}, nil, "Mehr‌noush"},
		{"all missing", NewMember{}, map[string]string{"given_name": "required", "family_name": "required", "joined_on": "required"}, ""},
		{"blank names", NewMember{"   ", "\t", "2020-01-01"}, map[string]string{"given_name": "required", "family_name": "required"}, ""},
		{"101 runes", NewMember{long + "x", "M", "2020-01-01"}, map[string]string{"given_name": "too_long"}, ""},
		{"newline", NewMember{"Eri\nka", "M", "2020-01-01"}, map[string]string{"given_name": "invalid_chars"}, ""},
		{"nul", NewMember{"E", "Muster\x00mann", "2020-01-01"}, map[string]string{"family_name": "invalid_chars"}, ""},
		{"bidi override", NewMember{"E", "‮M", "2020-01-01"}, map[string]string{"family_name": "invalid_chars"}, ""},
		{"line separator", NewMember{"E x", "M", "2020-01-01"}, map[string]string{"given_name": "invalid_chars"}, ""},
		{"invalid utf-8", NewMember{"E\xff", "M", "2020-01-01"}, map[string]string{"given_name": "invalid_chars"}, ""},
		{"zero width space only", NewMember{"\u200b", "\u200b", "2020-01-01"}, map[string]string{"given_name": "invalid_chars", "family_name": "invalid_chars"}, ""},
		{"zero width space inside", NewMember{"Er\u200bika", "M", "2020-01-01"}, map[string]string{"given_name": "invalid_chars"}, ""},
		{"no letter", NewMember{"E", "123", "2020-01-01"}, map[string]string{"family_name": "invalid_chars"}, ""},
		{"no leap day", NewMember{"E", "M", "2021-02-29"}, map[string]string{"joined_on": "invalid_date"}, ""},
		{"short date", NewMember{"E", "M", "2021-2-1"}, map[string]string{"joined_on": "invalid_date"}, ""},
		{"date with time", NewMember{"E", "M", "2021-02-01T00:00:00Z"}, map[string]string{"joined_on": "invalid_date"}, ""},
		{"german date", NewMember{"E", "M", "01.02.2021"}, map[string]string{"joined_on": "invalid_date"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, _ := newService(t, 3, "2026-05-01T08:00:00Z")
			m, err := svc.Create(context.Background(), tc.in)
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
		{"all three", "", Changes{ptr("A"), ptr("B"), ptr("2018-01-01")}, nil,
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
			m, err := svc.Update(ctx, orig.ID, tc.changes)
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
	m, err := svc.Update(ctx, orig.ID, Changes{})
	if err != nil || m != orig {
		t.Fatalf("empty update = %+v, %v; want unchanged %+v", m, err, orig)
	}
	for _, ch := range []Changes{{}, {GivenName: ptr("X")}} {
		if _, err := svc.Update(ctx, newID(), ch); !errors.Is(err, ErrNotFound) {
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
			m, err := svc.Leave(ctx, orig.ID, tc.left)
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
	if _, err := svc.Leave(ctx, newID(), "2026-01-01"); !errors.Is(err, ErrNotFound) {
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
		if _, err := tx.ExecContext(ctx, `INSERT INTO members VALUES (?, 'A', ?, '2020-01-01', NULL, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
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
	long, _ := New(st, 10)
	c := &clock{}
	c.set(t, "2026-05-01")
	long.now = c.now
	m := mustCreate(t, long, "Erika", "Mustermann", "2000-01-01")
	mustLeave(t, long, m.ID, "2022-06-30")
	if n, _ := long.PurgeExpired(ctx); n != 0 {
		t.Fatalf("N=10 purged %d", n)
	}
	short, _ := New(st, 3)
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
	svc, _ := New(st, 0)
	c := &clock{}
	c.set(t, "2026-05-01")
	svc.now = c.now
	marker := "Zebulon-Quirinius-Purgetest"
	m := mustCreate(t, svc, marker, marker, "2000-01-01")
	mustLeave(t, svc, m.ID, "2025-06-30")

	if n, err := svc.PurgeExpired(ctx); err != nil || n != 1 {
		t.Fatalf("PurgeExpired = %d, %v", n, err)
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
