package structdir

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

const (
	memErika  = "00000000-0000-4000-8000-0000000000b1"
	memMax    = "00000000-0000-4000-8000-0000000000b2"
	memGone   = "00000000-0000-4000-8000-0000000000b3"
	accErika  = "00000000-0000-4000-8000-0000000000c1"
	deptBall  = "00000000-0000-4000-8000-0000000000d1"
	deptYouth = "00000000-0000-4000-8000-0000000000d2"
	deptChess = "00000000-0000-4000-8000-0000000000d3"
	feeAdult  = "00000000-0000-4000-8000-0000000000e1"
	feeYouth  = "00000000-0000-4000-8000-0000000000e2"
)

type noSessions struct{}

func (noSessions) Identify(*http.Request) (access.Principal, error) {
	return access.Principal{}, access.ErrUnauthenticated
}

type noAccounts struct{}

func (noAccounts) Account(context.Context, string) (oidc.Account, error) {
	return oidc.Account{}, oidc.ErrNoAccount
}

type noRights struct{}

func (noRights) HasRight(context.Context, string, access.Right) (bool, error) { return false, nil }

func (noRights) Guest(context.Context, string) (bool, error) { return false, nil }

func (noRights) GuestHosts(context.Context, string) ([]string, error) { return []string{}, nil }

// granting is the real provider, but it adds permissions to the stored
// manifest of some modules, without registering them again.
type granting struct {
	*oidc.Provider
	extra map[string][]string
}

func (g granting) VerifyClient(ctx context.Context, id, secret string) (oidc.Client, error) {
	c, err := g.Provider.VerifyClient(ctx, id, secret)
	if err != nil || c.Manifest == nil {
		return c, err
	}
	m := *c.Manifest
	m.Permissions = append(slices.Clone(m.Permissions), g.extra[id]...)
	c.Manifest = &m
	return c, nil
}

type env struct {
	t       *testing.T
	st      *store.Store
	p       *oidc.Provider
	h       http.Handler
	secrets map[string]string
	logs    *bytes.Buffer
}

func moduleManifest(id string, perms ...string) *manifest.Manifest {
	return &manifest.Manifest{
		ID: id, Version: "2026.11.0", Name: map[string]string{"en": id}, Image: "ghcr.io/vereinos/vereinos-" + id,
		Permissions: perms,
		Resources:   manifest.Resources{MemoryMB: 64, CPU: 0.5},
	}
}

// newEnv has three modules: imkerei and chat may read all three lists,
// kasse nothing of them.
func newEnv(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: make([]byte, audit.KeySize)})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, st: st, secrets: map[string]string{}, logs: &bytes.Buffer{}}
	logger := slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	for _, m := range []*manifest.Manifest{
		moduleManifest("imkerei", manifest.DepartmentsRead),
		moduleManifest("chat", manifest.DepartmentsRead),
		moduleManifest("kasse", manifest.TilesWrite),
	} {
		secret, err := oidc.SetClient(ctx, st, log, audit.Actor{Type: audit.ActorSystem, ID: "cli"}, m, []string{"https://" + m.ID + ".verein.example/cb"}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		e.secrets[m.ID] = secret
	}
	e.p, err = oidc.New(ctx, st, log, oidc.Options{
		Issuer: "http://localhost:8300", Key: bytes.Repeat([]byte{0x42}, 32),
		Sessions: noSessions{}, Accounts: noAccounts{}, Rights: noRights{}, Logger: logger,
	})
	if err != nil {
		t.Fatal(err)
	}
	personal := []string{manifest.MembershipsRead, manifest.RegisterRead}
	clients := granting{Provider: e.p, extra: map[string][]string{"imkerei": personal, "chat": personal}}
	if e.h, err = New(Options{Store: st, Clients: clients, Logger: logger}); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *env) exec(q string, args ...any) {
	e.t.Helper()
	if _, err := e.st.DB().Exec(q, args...); err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
}

const stamp = "2026-10-01T08:00:00Z"

func (e *env) department(id, parent, key, name string) {
	e.t.Helper()
	var p any
	if parent != "" {
		p = parent
	}
	e.exec(`INSERT INTO departments (id, parent_id, key, name, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`, id, p, key, name, stamp, stamp)
}

func (e *env) feeType(id, dept, key, name string) {
	e.t.Helper()
	e.exec(`INSERT INTO fee_types (id, department_id, key, name, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`, id, dept, key, name, stamp, stamp)
}

func (e *env) member(id, given, family, joined string, left any) {
	e.t.Helper()
	e.exec(`INSERT INTO members (id, given_name, family_name, joined_on, left_on, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, id, given, family, joined, left, stamp, stamp)
}

func (e *env) membership(id, member, dept string, fee any, started string, ended any) {
	e.t.Helper()
	e.exec(`INSERT INTO department_memberships (id, member_id, department_id, fee_type_id, started_on, ended_on, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, member, dept, fee, started, ended, stamp, stamp)
}

type reply struct {
	status int
	header http.Header
	raw    string
}

func (e *env) do(module, method, target string, mods ...func(*http.Request)) reply {
	e.t.Helper()
	req := httptest.NewRequest(method, target, nil)
	if module != "" {
		req = req.WithContext(oidc.WithModule(req.Context(), module))
	}
	req.SetBasicAuth(url.QueryEscape(module), url.QueryEscape(e.secrets[module]))
	for _, m := range mods {
		m(req)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return reply{rec.Code, rec.Header(), rec.Body.String()}
}

// get reads target as module and fails unless the answer is 200 and
// passes contract.
func (e *env) get(module, target, contract string, v any) reply {
	e.t.Helper()
	r := e.do(module, http.MethodGet, target)
	if r.status != http.StatusOK || r.header.Get("Content-Type") != "application/json" {
		e.t.Fatalf("GET %s: %d %s", target, r.status, r.raw)
	}
	if err := vosconform.Validate(contract, []byte(r.raw)); err != nil {
		e.t.Fatalf("GET %s: %v", target, err)
	}
	if err := json.Unmarshal([]byte(r.raw), v); err != nil {
		e.t.Fatal(err)
	}
	return r
}

// Acceptance 2: the order of the checks on every path, and the query.
func TestRefusals(t *testing.T) {
	e := newEnv(t)
	for _, path := range []string{DepartmentsPath, MembershipsPath, RegisterPath} {
		for _, tc := range []struct {
			name, module, method, query string
			mod                         func(*http.Request)
			status                      int
			code                        string
		}{
			{"not over the back channel", "", http.MethodGet, "", nil, 404, "not_found"},
			{"post", "imkerei", http.MethodPost, "", nil, 405, "method_not_allowed"},
			{"wrong secret", "imkerei", http.MethodGet, "", func(r *http.Request) { r.SetBasicAuth("imkerei", "falsch") }, 401, "invalid_client"},
			{"no permission", "kasse", http.MethodGet, "", nil, 403, "forbidden"},
			{"unknown parameter", "imkerei", http.MethodGet, "?since=2026-01-01", nil, 400, "invalid_request"},
			{"cursor twice", "imkerei", http.MethodGet, "?cursor=a&cursor=b", nil, 400, "invalid_request"},
		} {
			t.Run(path+" "+tc.name, func(t *testing.T) {
				var mods []func(*http.Request)
				if tc.mod != nil {
					mods = append(mods, tc.mod)
				}
				r := e.do(tc.module, tc.method, path+tc.query, mods...)
				if r.status != tc.status || r.raw != `{"error":"`+tc.code+`"}`+"\n" || r.header.Get("Cache-Control") != "no-store" {
					t.Fatalf("%d %q, Cache-Control %q", r.status, r.raw, r.header.Get("Cache-Control"))
				}
			})
		}
	}
	if r := e.do("imkerei", http.MethodGet, DepartmentsPath+"/x"); r.status != http.StatusNotFound {
		t.Errorf("sub-path: %d", r.status)
	}
	if r := e.do("imkerei", http.MethodGet, MembershipsPath+"?department="+deptBall+"&department="+deptBall); r.status != http.StatusBadRequest {
		t.Errorf("department twice: %d", r.status)
	}
	if r := e.do("imkerei", http.MethodHead, DepartmentsPath); r.status != http.StatusOK || r.raw != "" {
		t.Errorf("HEAD: %d %q", r.status, r.raw)
	}
}

type departmentsAnswer struct {
	Departments []struct {
		ID       string
		ParentID *string `json:"parent_id"`
		Key      string
		Name     string
	}
	FeeTypes []struct {
		ID           string
		DepartmentID string `json:"department_id"`
		Key, Name    string
	} `json:"fee_types"`
}

// Acceptance 3: tree and fee types sorted by ID, ETag, contract.
func TestDepartments(t *testing.T) {
	e := newEnv(t)
	var empty departmentsAnswer
	e.get("imkerei", DepartmentsPath, "vos-departments.v1", &empty)
	if empty.Departments == nil || len(empty.Departments) != 0 || empty.FeeTypes == nil {
		t.Fatalf("empty: %+v", empty)
	}
	e.department(deptBall, "", "fussball", "Fußball")
	e.department(deptYouth, deptBall, "fussball-jugend", "Jugend")
	e.department(deptChess, "", "schach", "Schach")
	e.feeType(feeYouth, deptBall, "jugend", "Jugend")
	e.feeType(feeAdult, deptBall, "erwachsene", "Erwachsene")
	var d departmentsAnswer
	r := e.get("imkerei", DepartmentsPath, "vos-departments.v1", &d)
	var got []string
	for _, x := range d.Departments {
		parent := "-"
		if x.ParentID != nil {
			parent = *x.ParentID
		}
		got = append(got, x.ID+" "+parent+" "+x.Key+" "+x.Name)
	}
	for _, f := range d.FeeTypes {
		got = append(got, f.ID+" "+f.DepartmentID+" "+f.Key+" "+f.Name)
	}
	want := []string{
		deptBall + " - fussball Fußball",
		deptYouth + " " + deptBall + " fussball-jugend Jugend",
		deptChess + " - schach Schach",
		feeAdult + " " + deptBall + " erwachsene Erwachsene",
		feeYouth + " " + deptBall + " jugend Jugend",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if r.header.Get("ETag") == "" || r.header.Get("Cache-Control") != "private, no-cache" {
		t.Fatalf("ETag %q, Cache-Control %q", r.header.Get("ETag"), r.header.Get("Cache-Control"))
	}
	nm := e.do("imkerei", http.MethodGet, DepartmentsPath, func(req *http.Request) { req.Header.Set("If-None-Match", r.header.Get("ETag")) })
	if nm.status != http.StatusNotModified || nm.raw != "" {
		t.Fatalf("If-None-Match: %d %q", nm.status, nm.raw)
	}
}

type membershipsAnswer struct {
	Memberships []struct {
		Member       string
		DepartmentID string  `json:"department_id"`
		FeeTypeID    *string `json:"fee_type_id"`
		StartedOn    string  `json:"started_on"`
		EndedOn      *string `json:"ended_on"`
	}
	Next *string
}

func str(p *string) string {
	if p == nil {
		return "null"
	}
	return *p
}

// Acceptance 4 and 7: fields, the effective end, erased members, the
// filter; the pseudonym matches the register and differs per module.
func TestMemberships(t *testing.T) {
	e := newEnv(t)
	e.department(deptBall, "", "fussball", "Fußball")
	e.department(deptChess, "", "schach", "Schach")
	e.feeType(feeAdult, deptBall, "erwachsene", "Erwachsene")
	e.member(memErika, "Erika", "Mustermann", "2019-01-01", "2026-06-30")
	e.member(memMax, "Maxi", "Imker", "2021-01-01", nil)
	e.member(memGone, "Gelöscht", "Weg", "2021-01-01", nil)
	// Erika left 2026-06-30: an open end and a later end become her
	// leaving, an earlier end stays.
	e.membership("m1", memErika, deptBall, feeAdult, "2020-01-01", nil)
	e.membership("m2", memErika, deptChess, nil, "2020-01-01", "2026-12-31")
	e.membership("m3", memErika, deptChess, nil, "2019-01-01", "2019-12-31")
	e.membership("m4", memMax, deptBall, nil, "2021-02-01", "2025-12-31")
	e.membership("m5", memMax, deptChess, nil, "2021-02-01", nil)
	e.membership("m6", memGone, deptBall, nil, "2021-02-01", nil)
	e.exec(`DELETE FROM members WHERE id = ?`, memGone)

	erika, maxi := e.p.MemberPseudonym("imkerei", memErika), e.p.MemberPseudonym("imkerei", memMax)
	lines := func(a membershipsAnswer) []string {
		var out []string
		for _, m := range a.Memberships {
			out = append(out, strings.Join([]string{m.Member, m.DepartmentID, str(m.FeeTypeID), m.StartedOn, str(m.EndedOn)}, " "))
		}
		return out
	}
	byMember := func(rows ...[]string) []string {
		var out []string
		for _, r := range rows {
			out = append(out, strings.Join(r, " "))
		}
		slices.Sort(out)
		return out
	}
	var all membershipsAnswer
	e.get("imkerei", MembershipsPath, "vos-memberships.v1", &all)
	want := byMember(
		[]string{erika, deptBall, feeAdult, "2020-01-01", "2026-06-30"},
		[]string{erika, deptChess, "null", "2019-01-01", "2019-12-31"},
		[]string{erika, deptChess, "null", "2020-01-01", "2026-06-30"},
		[]string{maxi, deptBall, "null", "2021-02-01", "2025-12-31"},
		[]string{maxi, deptChess, "null", "2021-02-01", "null"},
	)
	if got := lines(all); !slices.Equal(got, want) || all.Next != nil {
		t.Fatalf("got\n%s\nwant\n%s\nnext %v", strings.Join(got, "\n"), strings.Join(want, "\n"), all.Next)
	}

	var chess membershipsAnswer
	e.get("imkerei", MembershipsPath+"?department="+deptChess, "vos-memberships.v1", &chess)
	if got := lines(chess); len(got) != 3 || slices.ContainsFunc(got, func(l string) bool { return !strings.Contains(l, deptChess) }) {
		t.Fatalf("filter: %v", got)
	}
	if r := e.do("imkerei", http.MethodGet, MembershipsPath+"?department=00000000-0000-4000-8000-0000000000ff"); r.status != http.StatusNotFound || r.raw != `{"error":"not_found"}`+"\n" {
		t.Fatalf("unknown department: %d %s", r.status, r.raw)
	}

	var reg registerAnswer
	e.get("imkerei", RegisterPath, "vos-register.v1", &reg)
	var regMembers []string
	for _, m := range reg.Members {
		regMembers = append(regMembers, m.Member)
	}
	if !slices.Equal(regMembers, byMember([]string{erika}, []string{maxi})) {
		t.Fatalf("register %v, memberships %s %s", regMembers, erika, maxi)
	}
	var chat membershipsAnswer
	e.get("chat", MembershipsPath, "vos-memberships.v1", &chat)
	for _, m := range chat.Memberships {
		if m.Member == erika || m.Member == maxi {
			t.Fatalf("chat sees the pseudonym of imkerei")
		}
	}
	if len(chat.Memberships) != len(all.Memberships) || chat.Memberships[0].Member != min(e.p.MemberPseudonym("chat", memErika), e.p.MemberPseudonym("chat", memMax)) {
		t.Fatalf("chat: %+v", chat)
	}
}

type registerAnswer struct {
	Members []struct {
		Member       string
		GivenName    string  `json:"given_name"`
		FamilyName   string  `json:"family_name"`
		JoinedOn     string  `json:"joined_on"`
		LeftOn       *string `json:"left_on"`
		MemberNumber *string `json:"member_number"`
		Sub          *string
	}
	Next *string
}

// Acceptance 5: exactly the keys of the contract; contact details and
// the date of birth stay out; sub only with a linked account.
func TestRegister(t *testing.T) {
	e := newEnv(t)
	e.member(memErika, "Erika", "Mustermann", "2020-01-01", "2026-06-30")
	e.member(memMax, "Maxi", "Imker", "2021-01-01", nil)
	e.exec(`UPDATE members SET member_number = 'A-17', email = 'erika@verein.example', phone = '+49 371 555123',
		street = 'Bienenweg 9', postal_code = '09111', city = 'Wabenstadt', country = 'DE', birth_date = '1980-02-03' WHERE id = ?`, memErika)
	e.exec(`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES (?, 'Erika', ?, ?)`, accErika, stamp, memErika)

	r := e.do("imkerei", http.MethodGet, RegisterPath)
	for _, s := range []string{"erika@verein.example", "555123", "Bienenweg", "09111", "Wabenstadt", `"DE"`, "1980-02-03", memErika, memMax, accErika} {
		if strings.Contains(r.raw, s) {
			t.Errorf("register holds %q", s)
		}
	}
	var raw struct{ Members []map[string]any }
	if err := json.Unmarshal([]byte(r.raw), &raw); err != nil || len(raw.Members) != 2 {
		t.Fatalf("%s: %v", r.raw, err)
	}
	keys := []string{"family_name", "given_name", "joined_on", "left_on", "member", "member_number", "sub"}
	for _, m := range raw.Members {
		got := slices.Sorted(func(yield func(string) bool) {
			for k := range m {
				if !yield(k) {
					return
				}
			}
		})
		if !slices.Equal(got, keys) {
			t.Fatalf("keys %v", got)
		}
	}
	var reg registerAnswer
	e.get("imkerei", RegisterPath, "vos-register.v1", &reg)
	for _, m := range reg.Members {
		switch m.Member {
		case e.p.MemberPseudonym("imkerei", memErika):
			if m.GivenName != "Erika" || m.FamilyName != "Mustermann" || m.JoinedOn != "2020-01-01" || str(m.LeftOn) != "2026-06-30" ||
				str(m.MemberNumber) != "A-17" || str(m.Sub) != e.p.Subject("imkerei", accErika) {
				t.Errorf("Erika: %+v", m)
			}
		case e.p.MemberPseudonym("imkerei", memMax):
			if m.GivenName != "Maxi" || m.LeftOn != nil || m.MemberNumber != nil || m.Sub != nil {
				t.Errorf("Maxi: %+v", m)
			}
		default:
			t.Errorf("unknown member %+v", m)
		}
	}
}

// Acceptance 6: 2 500 members with two memberships each, read page by
// page; every entry once, in order; the cursor holds no ID; a changed
// cursor is 400.
func TestPaging(t *testing.T) {
	e := newEnv(t)
	e.department(deptBall, "", "fussball", "Fußball")
	e.department(deptChess, "", "schach", "Schach")
	const n = 2500
	ids := map[string]bool{}
	tx, err := e.st.DB().Begin()
	if err != nil {
		t.Fatal(err)
	}
	for i := range n {
		id := fmt.Sprintf("00000000-0000-4000-8000-%012d", i)
		ids[id] = true
		if _, err := tx.Exec(`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at) VALUES (?, 'Vor', 'Nach', '2020-01-01', ?, ?)`, id, stamp, stamp); err != nil {
			t.Fatal(err)
		}
		for j, d := range []string{deptBall, deptChess} {
			if _, err := tx.Exec(`INSERT INTO department_memberships (id, member_id, department_id, started_on, created_at, updated_at) VALUES (?, ?, ?, '2020-01-01', ?, ?)`,
				fmt.Sprintf("m-%d-%d", i, j), id, d, stamp, stamp); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}

	checkCursor := func(c string) {
		t.Helper()
		raw, err := base64.RawURLEncoding.DecodeString(c)
		if err != nil {
			t.Fatalf("cursor %q: %v", c, err)
		}
		for id := range ids {
			if strings.Contains(string(raw), id) {
				t.Fatalf("cursor holds a member ID")
			}
		}
	}

	var seen []string
	pages, cursor := 0, ""
	var cursors []string
	for {
		target := MembershipsPath
		if cursor != "" {
			target += "?cursor=" + cursor
		}
		var page membershipsAnswer
		e.get("imkerei", target, "vos-memberships.v1", &page)
		pages++
		if len(page.Memberships) > pageSize {
			t.Fatalf("page of %d", len(page.Memberships))
		}
		for _, m := range page.Memberships {
			seen = append(seen, m.Member+" "+m.DepartmentID+" "+m.StartedOn)
		}
		if page.Next == nil {
			break
		}
		cursor = *page.Next
		checkCursor(cursor)
		cursors = append(cursors, cursor)
	}
	if pages != 5 || len(seen) != 2*n || !slices.IsSorted(seen) || len(slices.Compact(slices.Clone(seen))) != 2*n {
		t.Fatalf("pages %d, entries %d, sorted %v", pages, len(seen), slices.IsSorted(seen))
	}

	var members []string
	pages, cursor = 0, ""
	for {
		target := RegisterPath
		if cursor != "" {
			target += "?cursor=" + cursor
		}
		var page registerAnswer
		e.get("imkerei", target, "vos-register.v1", &page)
		pages++
		for _, m := range page.Members {
			members = append(members, m.Member)
		}
		if page.Next == nil {
			break
		}
		cursor = *page.Next
		checkCursor(cursor)
	}
	if pages != 3 || len(members) != n || !slices.IsSorted(members) || len(slices.Compact(slices.Clone(members))) != n {
		t.Fatalf("register: pages %d, entries %d", pages, len(members))
	}

	enc := base64.RawURLEncoding.EncodeToString
	raw, _ := base64.RawURLEncoding.DecodeString(cursors[0])
	parts := strings.Split(string(raw), cursorSep)
	for name, bad := range map[string]string{
		"not base64":       "%21%21",
		"padding":          cursors[0] + "=",
		"one part":         enc([]byte(parts[0])),
		"short pseudonym":  enc([]byte(parts[0][1:] + cursorSep + parts[1] + cursorSep + parts[2])),
		"no date":          enc([]byte(parts[0] + cursorSep + parts[1] + cursorSep + "2020-13-01")),
		"bad department":   enc([]byte(parts[0] + cursorSep + "d 1" + cursorSep + parts[2])),
		"member ID inside": enc([]byte("00000000-0000-4000-8000-000000000001" + cursorSep + parts[1] + cursorSep + parts[2])),
		"changed byte":     cursors[0][:len(cursors[0])-2] + "@@",
	} {
		if r := e.do("imkerei", http.MethodGet, MembershipsPath+"?cursor="+bad); r.status != http.StatusBadRequest || r.raw != `{"error":"invalid_request"}`+"\n" {
			t.Errorf("%s: %d %s", name, r.status, r.raw)
		}
	}
	if r := e.do("imkerei", http.MethodGet, RegisterPath+"?cursor="+cursors[0]); r.status != http.StatusBadRequest || r.raw != `{"error":"invalid_request"}`+"\n" {
		t.Errorf("memberships cursor at the register: %d", r.status)
	}
}

// Acceptance 8: logs name module, reason, count and status, nothing that
// points to a person, and no cursor.
func TestLogs(t *testing.T) {
	e := newEnv(t)
	e.department(deptBall, "", "fussball", "Fußball")
	e.member(memErika, "Erikaquell", "Mustermannsee", "2020-01-01", nil)
	e.exec(`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES (?, 'Erika', ?, ?)`, accErika, stamp, memErika)
	e.membership("m1", memErika, deptBall, nil, "2020-01-01", nil)
	for i := range pageSize + 1 {
		e.member(fmt.Sprintf("00000000-0000-4000-8000-%012d", i), "Vor", "Nach", "2020-01-01", nil)
	}
	var reg registerAnswer
	e.get("imkerei", RegisterPath, "vos-register.v1", &reg)
	cursor := *reg.Next
	e.get("imkerei", RegisterPath+"?cursor="+cursor, "vos-register.v1", &reg)
	var ms membershipsAnswer
	e.get("imkerei", MembershipsPath+"?department="+deptBall, "vos-memberships.v1", &ms)
	e.do("imkerei", http.MethodGet, MembershipsPath+"?department=geheim-abteilung")
	e.do("imkerei", http.MethodGet, MembershipsPath+"?cursor=Zm9vYmFyCg")
	e.do("kasse", http.MethodGet, RegisterPath)
	e.do("imkerei", http.MethodGet, RegisterPath+"?vorname=Erikaquell")

	log := e.logs.String()
	for _, s := range []string{memErika, accErika, "Erikaquell", "Mustermannsee", cursor, "Zm9vYmFyCg", "geheim-abteilung", deptBall,
		e.p.MemberPseudonym("imkerei", memErika), e.p.Subject("imkerei", accErika), e.secrets["imkerei"]} {
		if strings.Contains(log, s) {
			t.Errorf("log holds %q:\n%s", s, log)
		}
	}
	for _, s := range []string{
		`msg="structdir: register served" module=imkerei count=1000 status=200`,
		`msg="structdir: memberships served" module=imkerei count=1 status=200`,
		`msg="structdir: refused" module=imkerei reason=department`,
		`msg="structdir: refused" module=imkerei reason=cursor`,
		`msg="structdir: refused" module=kasse reason=no_permission`,
		`msg="structdir: refused" module=imkerei reason=query`,
	} {
		if !strings.Contains(log, s) {
			t.Errorf("log lacks %q:\n%s", s, log)
		}
	}
}

func TestDecodeCursor(t *testing.T) {
	p := strings.Repeat("A", 43)
	enc := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	for _, tc := range []struct {
		name, cursor string
		parts        int
		ok           bool
	}{
		{"empty", "", 3, true},
		{"register", enc(p), 1, true},
		{"memberships", enc(p + "~d-1~2026-02-28"), 3, true},
		{"no such day", enc(p + "~d-1~2026-02-30"), 3, false},
		{"date with time", enc(p + "~d-1~2026-02-28T00:00:00Z"), 3, false},
		{"empty department", enc(p + "~~2026-02-28"), 3, false},
		{"long pseudonym", enc(p + "A"), 1, false},
		{"pseudonym with padding char", enc(p[1:] + "="), 1, false},
		{"too many parts", enc(p + "~x"), 1, false},
		{"standard base64", "QUFB+/==", 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, ok := decodeCursor(tc.cursor, tc.parts); ok != tc.ok {
				t.Fatalf("ok = %v", ok)
			}
		})
	}
	key := []string{p, "d-1", "2026-02-28"}
	if got, ok := decodeCursor(encodeCursor(key), 3); !ok || !slices.Equal(got, key) {
		t.Fatalf("round trip: %v %v", got, ok)
	}
}
