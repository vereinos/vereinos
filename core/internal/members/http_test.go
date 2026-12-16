package members

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
)

// fakeAuth records the rights it was asked for and answers with err or
// principal.
type fakeAuth struct {
	err       error
	principal access.Principal
	rights    []access.Right
	// lacking is a right the principal does not hold.
	lacking access.Right
}

func (f *fakeAuth) Authorize(_ *http.Request, right access.Right) (access.Principal, error) {
	f.rights = append(f.rights, right)
	if f.err != nil {
		return access.Principal{}, f.err
	}
	if f.lacking != "" && right == f.lacking {
		return access.Principal{}, access.Forbidden(right)
	}
	return f.principal, nil
}

type apiTest struct {
	t    *testing.T
	svc  *Service
	clk  *clock
	auth *fakeAuth
	h    http.Handler
}

func newAPI(t *testing.T) *apiTest {
	t.Helper()
	svc, clk, _ := newService(t, 3, "2026-05-01")
	auth := &fakeAuth{principal: access.Principal{ID: "p1"}}
	h, err := NewHandler(svc, auth)
	if err != nil {
		t.Fatal(err)
	}
	return &apiTest{t: t, svc: svc, clk: clk, auth: auth, h: h}
}

func (a *apiTest) do(method, path, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	return a.doWith(method, path, body, "")
}

// doWith is do with an Authorization header, if not empty.
func (a *apiTest) doWith(method, path, body, authorization string) *httptest.ResponseRecorder {
	a.t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	return rec
}

func decodeBody[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}

func TestNewHandlerNeedsAuthorizerAndService(t *testing.T) {
	svc, _, _ := newService(t, 3, "2026-05-01")
	if h, err := NewHandler(svc, nil); err == nil || h != nil {
		t.Fatalf("NewHandler(svc, nil) = %v, %v; want error", h, err)
	}
	if h, err := NewHandler(nil, access.DenyAll{}); err == nil || h != nil {
		t.Fatalf("NewHandler(nil, DenyAll) = %v, %v; want error", h, err)
	}
}

func TestAPIEndpoints(t *testing.T) {
	a := newAPI(t)
	unknown := Prefix + "/" + newID()

	// POST /api/v1/members
	rec := a.do("POST", Prefix, `{"given_name":" Erika ","family_name":"Mustermann","joined_on":"2020-01-01"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	created := decodeBody[map[string]any](t, rec)
	id, _ := created["id"].(string)
	if !uuidV4.MatchString(id) || rec.Header().Get("Location") != Prefix+"/"+id {
		t.Fatalf("create: id %q, Location %q", id, rec.Header().Get("Location"))
	}
	want := map[string]any{"id": id, "given_name": "Erika", "family_name": "Mustermann", "joined_on": "2020-01-01", "left_on": nil, "status": "active"}
	if fmt.Sprint(created) != fmt.Sprint(want) {
		t.Fatalf("create body = %v, want %v", created, want)
	}
	if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("headers = %v", rec.Header())
	}
	self := Prefix + "/" + id

	cases := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantBody   string // substring
	}{
		{"create invalid", "POST", Prefix, `{"given_name":"","family_name":"` + strings.Repeat("x", 101) + `","joined_on":"2020-02-30"}`,
			400, `{"error":"invalid","fields":{"family_name":"too_long","given_name":"required","joined_on":"invalid_date"}}`},
		{"create null fields", "POST", Prefix, `{"given_name":null,"family_name":"M","joined_on":"2020-01-01"}`,
			400, `"given_name":"required"`},
		{"get", "GET", self, "", 200, `"given_name":"Erika"`},
		{"get unknown", "GET", unknown, "", 404, `{"error":"not_found"}`},
		{"get malformed id", "GET", Prefix + "/1", "", 404, `{"error":"not_found"}`},
		{"list", "GET", Prefix, "", 200, `{"members":[{"id":"` + id + `"`},
		{"list bad params", "GET", Prefix + "?status=gone&limit=0&offset=-1", "", 400,
			`{"error":"invalid","fields":{"limit":"invalid","offset":"invalid","status":"invalid"}}`},
		{"list non-numeric limit", "GET", Prefix + "?limit=viele", "", 400, `"limit":"invalid"`},
		{"list capped limit", "GET", Prefix + "?status=all&limit=9999&offset=0", "", 200, `"limit":500,"offset":0`},
		{"patch", "PATCH", self, `{"family_name":"Musterfrau"}`, 200, `"given_name":"Erika","family_name":"Musterfrau","joined_on":"2020-01-01"`},
		{"patch invalid", "PATCH", self, `{"given_name":"a\u0007b"}`, 400, `{"error":"invalid","fields":{"given_name":"invalid_chars"}}`},
		{"patch unknown", "PATCH", unknown, `{"given_name":"X"}`, 404, `{"error":"not_found"}`},
		{"patch cannot set left_on", "PATCH", self, `{"left_on":"2026-01-01"}`, 400, `{"error":"invalid_body"}`},
		{"leave in future", "POST", self + "/leave", `{"left_on":"2026-12-31"}`, 200,
			`"left_on":"2026-12-31","status":"active","erase_after":"2029-12-31"`},
		{"cancel leave", "DELETE", self + "/leave", "", 200, `"left_on":null,"status":"active"}`},
		{"cancel leave without date", "DELETE", self + "/leave", "", 200, `"left_on":null,"status":"active"}`},
		{"leave again", "POST", self + "/leave", `{"left_on":"2026-04-30"}`, 200,
			`"left_on":"2026-04-30","status":"left","erase_after":"2029-12-31"`},
		{"cancel effective leave", "DELETE", self + "/leave", "", 409, `{"error":"member_left"}`},
		{"cancel leave unknown", "DELETE", unknown + "/leave", "", 404, `{"error":"not_found"}`},
		{"cancel leave malformed id", "DELETE", Prefix + "/1/leave", "", 404, `{"error":"not_found"}`},
		{"leave before joined", "POST", self + "/leave", `{"left_on":"2019-12-31"}`, 400,
			`{"error":"invalid","fields":{"left_on":"before_joined"}}`},
		{"leave unknown", "POST", unknown + "/leave", `{"left_on":"2026-01-01"}`, 404, `{"error":"not_found"}`},
		{"patch joined after left", "PATCH", self, `{"joined_on":"2026-05-01"}`, 400, `{"joined_on":"after_left"}`},
		{"list left", "GET", Prefix + "?status=left", "", 200, `"id":"` + id + `"`},
		{"list active without the left member", "GET", Prefix + "?status=active", "", 200, `{"members":[],"limit":100,"offset":0}`},
		{"unknown sub path", "GET", self + "/other", "", 404, ""},
		{"unknown method", "DELETE", self, "", 405, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := a.do(tc.method, tc.path, tc.body)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status %d, want %d: %s", rec.Code, tc.wantStatus, rec.Body)
			}
			if !strings.Contains(rec.Body.String(), tc.wantBody) {
				t.Fatalf("body %s lacks %s", rec.Body, tc.wantBody)
			}
		})
	}
}

func TestAPIRejectsBodies(t *testing.T) {
	a := newAPI(t)
	m := mustCreate(t, a.svc, "Erika", "Mustermann", "2020-01-01")
	self := Prefix + "/" + m.ID
	big := `{"given_name":"` + strings.Repeat("Ä", 9000) + `","family_name":"M","joined_on":"2020-01-01"}`
	padded := `{"left_on":"2026-01-01"}` + strings.Repeat(" ", 17<<10)

	cases := []struct {
		name        string
		method      string
		path        string
		contentType string
		body        string
		want        int
		wantBody    string
	}{
		{"unknown field create", "POST", Prefix, "application/json", `{"given_name":"E","family_name":"M","joined_on":"2020-01-01","nickname":"Eri"}`, 400, `{"error":"invalid_body"}`},
		{"unknown field patch", "PATCH", self, "application/json", `{"birthday":"1964-08-12"}`, 400, `{"error":"invalid_body"}`},
		{"unknown field leave", "POST", self + "/leave", "application/json", `{"left_on":"2026-01-01","reason":"Umzug"}`, 400, `{"error":"invalid_body"}`},
		{"too large create", "POST", Prefix, "application/json", big, 413, `{"error":"too_large"}`},
		{"too large patch", "PATCH", self, "application/json", big, 413, `{"error":"too_large"}`},
		{"too large after object", "POST", self + "/leave", "application/json", padded, 413, `{"error":"too_large"}`},
		{"syntax", "POST", Prefix, "application/json", `{"given_name":"Erika"`, 400, `{"error":"invalid_body"}`},
		{"wrong type", "POST", Prefix, "application/json", `{"given_name":42}`, 400, `{"error":"invalid_body"}`},
		{"two objects", "POST", self + "/leave", "application/json", `{"left_on":"2026-01-01"}{"left_on":"2026-01-02"}`, 400, `{"error":"invalid_body"}`},
		{"empty", "POST", self + "/leave", "application/json", ``, 400, `{"error":"invalid_body"}`},
		{"array", "PATCH", self, "application/json", `[]`, 400, `{"error":"invalid_body"}`},
		{"json with charset", "POST", self + "/leave", "application/json; charset=utf-8", `{"left_on":"2026-01-01"}`, 200, `"left_on":"2026-01-01"`},
		{"form content type", "POST", Prefix, "application/x-www-form-urlencoded", `{"given_name":"E","family_name":"M","joined_on":"2020-01-01"}`, 415, `{"error":"unsupported_media_type"}`},
		{"text content type", "PATCH", self, "text/plain", `{"given_name":"E"}`, 415, `{"error":"unsupported_media_type"}`},
		{"no content type", "POST", self + "/leave", "", `{"left_on":"2026-01-01"}`, 415, `{"error":"unsupported_media_type"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			if tc.contentType != "" {
				req.Header.Set("Content-Type", tc.contentType)
			}
			rec := httptest.NewRecorder()
			a.h.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status %d, want %d: %s", rec.Code, tc.want, rec.Body)
			}
			if !strings.Contains(rec.Body.String(), tc.wantBody) {
				t.Fatalf("body %s lacks %s", rec.Body, tc.wantBody)
			}
		})
	}
}

// Error responses never echo what the client sent.
func TestAPIErrorsHoldNoInput(t *testing.T) {
	a := newAPI(t)
	m := mustCreate(t, a.svc, "Erika", "Mustermann", "2020-01-01")
	self := Prefix + "/" + m.ID
	const secret = "Zebulon"
	requests := []struct{ method, path, body string }{
		{"POST", Prefix, `{"given_name":"` + secret + strings.Repeat("x", 100) + `","family_name":"` + secret + "\n" + `","joined_on":"` + secret + `"}`},
		{"POST", Prefix, `{"given_name":"` + secret + `","` + secret + `":1}`},
		{"POST", Prefix, `{"given_name":"` + secret},
		{"POST", Prefix, `{"given_name":` + secret + `}`},
		{"PATCH", self, `{"joined_on":"` + secret + `"}`},
		{"POST", self + "/leave", `{"left_on":"` + secret + `"}`},
		{"GET", Prefix + "?status=" + secret + "&limit=" + secret, ""},
		{"GET", Prefix + "/" + secret, ""},
	}
	for _, r := range requests {
		rec := a.do(r.method, r.path, r.body)
		if rec.Code < 400 {
			t.Errorf("%s %s: status %d, want an error", r.method, r.path, rec.Code)
		}
		if strings.Contains(rec.Body.String(), secret) {
			t.Errorf("%s %s: response echoes input: %s", r.method, r.path, rec.Body)
		}
	}
}

// allRequests reaches every member endpoint, valid and invalid, known and unknown ids.
func allRequests(id string) []struct{ method, path, body string } {
	self := Prefix + "/" + id
	unknown := Prefix + "/" + newID()
	return []struct{ method, path, body string }{
		{"GET", Prefix, ""},
		{"GET", Prefix + "?status=all&limit=1", ""},
		{"GET", Prefix + "?status=bogus", ""},
		{"GET", self, ""},
		{"GET", unknown, ""},
		{"GET", Prefix + "/not-an-id", ""},
		{"HEAD", self, ""},
		{"POST", Prefix, `{"given_name":"E","family_name":"M","joined_on":"2020-01-01"}`},
		{"POST", Prefix, `{"unknown":1}`},
		{"POST", Prefix, `not json`},
		{"PATCH", self, `{"given_name":"X"}`},
		{"PATCH", unknown, `{"given_name":"X"}`},
		{"PATCH", self, `{"bogus":true}`},
		{"POST", self + "/leave", `{"left_on":"2026-01-01"}`},
		{"POST", unknown + "/leave", `{"left_on":"2026-01-01"}`},
		{"POST", self + "/leave", `[`},
		{"DELETE", self + "/leave", ""},
		{"DELETE", unknown + "/leave", ""},
		{"DELETE", self, ""},
		{"GET", self + "/deeper", ""},
		{"GET", self + "/erase-preview", ""},
		{"GET", unknown + "/erase-preview", ""},
		{"POST", self + "/erase", ""},
		{"POST", unknown + "/erase", ""},
	}
}

func TestAPIDenied(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantBody   string
	}{
		{"unauthenticated", access.ErrUnauthenticated, 401, `{"error":"unauthenticated"}`},
		{"forbidden", access.ErrForbidden, 403, `{"error":"forbidden"}`},
		{"wrapped forbidden", fmt.Errorf("role check: %w", access.ErrForbidden), 403, `{"error":"forbidden"}`},
		{"authorizer failure", errors.New("session store down"), 500, `{"error":"internal"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := newAPI(t)
			m := mustCreate(t, a.svc, "Erika", "Mustermann", "2020-01-01")
			a.auth.err = tc.err
			for _, r := range allRequests(m.ID) {
				rec := a.do(r.method, r.path, r.body)
				if rec.Code != tc.wantStatus {
					t.Errorf("%s %s: status %d, want %d", r.method, r.path, rec.Code, tc.wantStatus)
				}
				if r.method != "HEAD" && strings.TrimSpace(rec.Body.String()) != tc.wantBody {
					t.Errorf("%s %s: body %s, want %s", r.method, r.path, rec.Body, tc.wantBody)
				}
			}
			// Nothing was written or recorded.
			ms, _ := a.svc.List(t.Context(), ListOptions{Status: StatusAll})
			if len(ms) != 1 || ms[0] != m {
				t.Fatalf("denied requests changed data: %+v", ms)
			}
			wantRecords(t, a.svc, "user/test-admin member.create member/"+m.ID+" map[]")
		})
	}
}

func TestAPIAsksForTheRightRight(t *testing.T) {
	a := newAPI(t)
	m := mustCreate(t, a.svc, "Erika", "Mustermann", "2020-01-01")
	for _, r := range allRequests(m.ID) {
		for _, deny := range []bool{false, true} {
			a.auth.rights = nil
			a.auth.err = nil
			if deny {
				a.auth.err = access.ErrForbidden
			}
			a.do(r.method, r.path, r.body)
			want := []access.Right{access.MembersWrite}
			switch {
			case strings.HasSuffix(r.path, "/erase") || strings.HasSuffix(r.path, "/erase-preview"):
				// Once in ServeHTTP and once more in the route.
				want = []access.Right{access.PrivacyManage, access.PrivacyManage}
				if deny {
					want = want[:1]
				}
			case (r.method == "GET" || r.method == "HEAD") && r.path == Prefix+"/"+m.ID && !deny:
				// The member itself asks for the write scope too (editable).
				want = []access.Right{access.MembersRead, access.MembersWrite}
			case r.method == "GET" || r.method == "HEAD":
				want = []access.Right{access.MembersRead}
			}
			if !slices.Equal(a.auth.rights, want) {
				t.Errorf("%s %s (deny=%v): asked for %q, want %q", r.method, r.path, deny, a.auth.rights, want)
			}
		}
	}
}

func TestAPIAudit(t *testing.T) {
	a := newAPI(t)
	rec := a.do("POST", Prefix, `{"given_name":"Erika","family_name":"Mustermann","joined_on":"2020-01-01"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	id := decodeBody[map[string]any](t, rec)["id"].(string)
	self := Prefix + "/" + id
	target := " member/" + id + " "
	wantRecords(t, a.svc, "user/p1 member.create"+target+"map[]")

	steps := []struct {
		name       string
		principal  string
		method     string
		path       string
		body       string
		wantStatus int
		wantEntry  string // "" = no new entry
	}{
		{"patch two changed, one unchanged", "p1", "PATCH", self, `{"given_name":"Erika","family_name":"Musterfrau","joined_on":"2019-03-01"}`, 200,
			"user/p1 member.update" + target + "map[fields:family_name,joined_on]"},
		{"patch without a changed value", "p1", "PATCH", self, `{"given_name":" Erika ","family_name":"Musterfrau"}`, 200, ""},
		{"patch empty", "p1", "PATCH", self, `{}`, 200, ""},
		{"patch by another principal", "p2", "PATCH", self, `{"given_name":"Erika-Maria"}`, 200,
			"user/p2 member.update" + target + "map[fields:given_name]"},
		{"first leave", "p1", "POST", self + "/leave", `{"left_on":"2026-12-31"}`, 200,
			"user/p1 member.leave" + target + "map[]"},
		{"second leave", "p1", "POST", self + "/leave", `{"left_on":"2026-06-30"}`, 200,
			"user/p1 member.leave" + target + "map[replaced:true]"},
		{"create invalid", "p1", "POST", Prefix, `{"given_name":"","family_name":"M","joined_on":"2020-01-01"}`, 400, ""},
		{"create bad body", "p1", "POST", Prefix, `{"email":"e@example.org"}`, 400, ""},
		{"patch invalid", "p1", "PATCH", self, `{"joined_on":"2020-02-30"}`, 400, ""},
		{"patch joined after left", "p1", "PATCH", self, `{"joined_on":"2027-01-01"}`, 400, ""},
		{"patch unknown", "p1", "PATCH", Prefix + "/" + newID(), `{"given_name":"X"}`, 404, ""},
		{"leave invalid", "p1", "POST", self + "/leave", `{"left_on":"2010-01-01"}`, 400, ""},
		{"leave unknown", "p1", "POST", Prefix + "/" + newID() + "/leave", `{"left_on":"2026-01-01"}`, 404, ""},
		{"cancel leave", "p2", "DELETE", self + "/leave", "", 200,
			"user/p2 member.leave_cancel" + target + "map[]"},
		{"cancel leave without date", "p1", "DELETE", self + "/leave", "", 200, ""},
		{"cancel leave unknown", "p1", "DELETE", Prefix + "/" + newID() + "/leave", "", 404, ""},
		{"leave in the past", "p1", "POST", self + "/leave", `{"left_on":"2026-04-30"}`, 200,
			"user/p1 member.leave" + target + "map[]"},
		{"cancel effective leave", "p1", "DELETE", self + "/leave", "", 409, ""},
		{"get", "p1", "GET", self, "", 200, ""},
		{"list", "p1", "GET", Prefix + "?status=all", "", 200, ""},
	}
	for _, s := range steps {
		before := records(t, a.svc)
		stored, err := a.svc.Get(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		a.clk.t = a.clk.t.Add(time.Minute)
		a.auth.principal = access.Principal{ID: s.principal}
		rec := a.do(s.method, s.path, s.body)
		if rec.Code != s.wantStatus {
			t.Fatalf("%s: status %d, want %d: %s", s.name, rec.Code, s.wantStatus, rec.Body)
		}
		after := records(t, a.svc)
		want := before
		if s.wantEntry != "" {
			want = append(slices.Clip(before), s.wantEntry)
		}
		if fmt.Sprint(after) != fmt.Sprint(want) {
			t.Fatalf("%s: audit entries\n got %q\nwant %q", s.name, after, want)
		}
		if s.wantEntry == "" {
			if now, _ := a.svc.Get(t.Context(), id); now != stored {
				t.Fatalf("%s: member changed without an entry: %+v, was %+v", s.name, now, stored)
			}
		}
	}
}

// Without a working audit log nothing changes and the API answers 500.
func TestAPIAuditFailure(t *testing.T) {
	principals := []struct {
		name string
		id   string
	}{
		{"id too long for the audit log", strings.Repeat("p", 65)},
		{"empty id", ""},
	}
	for _, p := range principals {
		t.Run(p.name, func(t *testing.T) {
			a := newAPI(t)
			m := mustCreate(t, a.svc, "Erika", "Mustermann", "2020-01-01")
			self := Prefix + "/" + m.ID
			before := records(t, a.svc)
			a.auth.principal = access.Principal{ID: p.id}
			for _, r := range []struct{ method, path, body string }{
				{"POST", Prefix, `{"given_name":"Max","family_name":"Muster","joined_on":"2020-01-01"}`},
				{"PATCH", self, `{"family_name":"Musterfrau"}`},
				{"POST", self + "/leave", `{"left_on":"2026-12-31"}`},
			} {
				rec := a.do(r.method, r.path, r.body)
				if rec.Code != http.StatusInternalServerError || strings.TrimSpace(rec.Body.String()) != `{"error":"internal"}` {
					t.Errorf("%s %s: %d %s, want 500 internal", r.method, r.path, rec.Code, rec.Body)
				}
			}
			ms, _ := a.svc.List(t.Context(), ListOptions{Status: StatusAll})
			if len(ms) != 1 || ms[0] != m {
				t.Fatalf("members changed: %+v", ms)
			}
			if after := records(t, a.svc); fmt.Sprint(after) != fmt.Sprint(before) {
				t.Fatalf("audit entries changed: %q", after)
			}
			// Reading needs no audit log entry and still works.
			if rec := a.do("GET", self, ""); rec.Code != http.StatusOK {
				t.Fatalf("get: %d", rec.Code)
			}
		})
	}
}

// A refusal of the leave guard is 403 forbidden, any other error of it 500
// internal without details; the date stays as it was.
func TestAPILeaveGuard(t *testing.T) {
	for _, tc := range []struct {
		name     string
		guardErr error
		status   int
		body     string
	}{
		{"refused", fmt.Errorf("vos-core: %w", access.ErrForbidden), http.StatusForbidden, `{"error":"forbidden"}`},
		{"fails", errors.New("auth: account of member: database is locked"), http.StatusInternalServerError, `{"error":"internal"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newAPI(t)
			m := mustCreate(t, a.svc, "Erika", "Mustermann", "2020-01-01")
			var by string
			a.svc.SetLeaveGuard(func(_ context.Context, actor audit.Actor, _ string, _ string) error {
				by = actor.Type + "/" + actor.ID
				return tc.guardErr
			})
			rec := a.do("POST", Prefix+"/"+m.ID+"/leave", `{"left_on":"2026-06-30"}`)
			if rec.Code != tc.status || strings.TrimSpace(rec.Body.String()) != tc.body {
				t.Fatalf("leave = %d %s, want %d %s", rec.Code, rec.Body, tc.status, tc.body)
			}
			if by != "user/p1" {
				t.Fatalf("guard got actor %q, want user/p1", by)
			}
			if stored, _ := a.svc.Get(context.Background(), m.ID); stored.LeftOn != "" {
				t.Fatalf("left_on = %q after the refused leave", stored.LeftOn)
			}
		})
	}
}

// The erase routes check core.privacy.manage themselves, so a request that
// reaches them past rightFor with only the members rights is refused.
func TestAPIEraseRoutesCheckTheRight(t *testing.T) {
	svc, _, _ := newService(t, 3, "2026-05-01")
	m := mustCreate(t, svc, "Erika", "Mustermann", "2020-01-01")
	h, err := NewHandler(svc, rightsAuth{[]access.Right{access.MembersRead, access.MembersWrite}})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []struct{ method, path string }{
		{"GET", Prefix + "/" + m.ID + "/erase-preview"},
		{"POST", Prefix + "/" + m.ID + "/erase"},
	} {
		req := httptest.NewRequest(r.method, r.path, nil)
		req = req.WithContext(context.WithValue(req.Context(), principalKey{}, access.Principal{ID: "p1", Fresh: true}))
		rec := httptest.NewRecorder()
		h.(*handler).mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden || strings.TrimSpace(rec.Body.String()) != `{"error":"forbidden"}` {
			t.Errorf("%s %s: %d %s, want 403 forbidden", r.method, r.path, rec.Code, rec.Body)
		}
	}
	if _, err := svc.Get(t.Context(), m.ID); err != nil {
		t.Fatalf("member after the refused erase: %v", err)
	}
}

// rightsAuth grants exactly the given rights.
type rightsAuth struct{ rights []access.Right }

func (a rightsAuth) Authorize(_ *http.Request, right access.Right) (access.Principal, error) {
	if !slices.Contains(a.rights, right) {
		return access.Principal{}, access.ErrForbidden
	}
	return access.Principal{ID: "p1"}, nil
}

// DELETE …/leave answers like the other writing calls: the leave guard and
// a missing right look the same (403 forbidden), other guard errors are
// 500 internal without details.
func TestAPICancelLeave(t *testing.T) {
	cases := []struct {
		name     string
		rights   []access.Right
		left     string
		id       string // "" for the member's id
		guardErr error
		status   int
		body     string
		wantLeft string // leaving date afterwards
	}{
		{"cancelled", []access.Right{access.MembersWrite}, "2026-12-31", "", nil, 200, "", ""},
		{"read only", []access.Right{access.MembersRead}, "2026-12-31", "", nil, 403, `{"error":"forbidden"}`, "2026-12-31"},
		{"guard refuses", []access.Right{access.MembersWrite}, "2026-12-31", "", fmt.Errorf("vos-core: %w", access.ErrForbidden), 403, `{"error":"forbidden"}`, "2026-12-31"},
		{"guard fails", []access.Right{access.MembersWrite}, "2026-12-31", "", errors.New("auth: account of member: database is locked"), 500, `{"error":"internal"}`, "2026-12-31"},
		{"already left", []access.Right{access.MembersWrite}, "2026-05-01", "", nil, 409, `{"error":"member_left"}`, "2026-05-01"},
		{"unknown", []access.Right{access.MembersWrite}, "2026-12-31", newID(), nil, 404, `{"error":"not_found"}`, "2026-12-31"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, _ := newService(t, 3, "2026-05-01")
			h, err := NewHandler(svc, rightsAuth{tc.rights})
			if err != nil {
				t.Fatal(err)
			}
			m := mustCreate(t, svc, "Erika", "Mustermann", "2020-01-01")
			mustLeave(t, svc, m.ID, tc.left)
			svc.SetLeaveGuard(func(context.Context, audit.Actor, string, string) error { return tc.guardErr })
			id := tc.id
			if id == "" {
				id = m.ID
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest("DELETE", Prefix+"/"+id+"/leave", nil))
			if rec.Code != tc.status {
				t.Fatalf("status %d, want %d: %s", rec.Code, tc.status, rec.Body)
			}
			if tc.body != "" && strings.TrimSpace(rec.Body.String()) != tc.body {
				t.Fatalf("body %s, want %s", rec.Body, tc.body)
			}
			if tc.status == 200 {
				got := decodeBody[map[string]any](t, rec)
				if v, ok := got["left_on"]; !ok || v != nil || got["id"] != m.ID || got["status"] != "active" {
					t.Fatalf("body = %v, want left_on null", got)
				}
			}
			if stored, _ := svc.Get(context.Background(), m.ID); stored.LeftOn != tc.wantLeft {
				t.Fatalf("left_on = %q, want %q", stored.LeftOn, tc.wantLeft)
			}
		})
	}
}
