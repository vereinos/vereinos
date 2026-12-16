package departments

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
)

// grants is an Authorizer that holds a fixed set of rights; nil means not
// signed in.
type grants struct {
	rights map[access.Right]bool
}

func (g *grants) Authorize(_ *http.Request, right access.Right) (access.Principal, error) {
	if g.rights == nil {
		return access.Principal{}, access.ErrUnauthenticated
	}
	if !g.rights[right] {
		return access.Principal{}, access.Forbidden(right)
	}
	return access.Principal{ID: "acc-1"}, nil
}

func (g *grants) set(rights ...access.Right) {
	g.rights = map[access.Right]bool{}
	for _, r := range rights {
		g.rights[r] = true
	}
}

type api struct {
	*fixture
	auth *grants
	h    http.Handler
}

func newAPI(t *testing.T) *api {
	t.Helper()
	f := newFixture(t, "2026-11-16")
	g := &grants{}
	g.set(access.MembersRead, access.MembersWrite, access.DepartmentsWrite)
	h, err := NewHandler(f.svc, g)
	if err != nil {
		t.Fatal(err)
	}
	return &api{fixture: f, auth: g, h: h}
}

type answer struct {
	code int
	body map[string]any
	raw  string
	hdr  http.Header
}

func (a *api) do(method, path, body string) answer {
	a.t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, r)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	out := answer{code: rec.Code, raw: rec.Body.String(), hdr: rec.Header()}
	_ = json.Unmarshal(rec.Body.Bytes(), &out.body)
	return out
}

func (a *api) want(method, path, body string, code int) answer {
	a.t.Helper()
	got := a.do(method, path, body)
	if got.code != code {
		a.t.Fatalf("%s %s: %d %s, want %d", method, path, got.code, got.raw, code)
	}
	return got
}

func (r answer) str(key string) string { s, _ := r.body[key].(string); return s }

func (r answer) field(key string) string {
	f, _ := r.body["fields"].(map[string]any)
	s, _ := f[key].(string)
	return s
}

func TestNewHandlerNeedsServiceAndAuthorizer(t *testing.T) {
	f := newFixture(t, "2026-11-16")
	if _, err := NewHandler(nil, &grants{}); err == nil {
		t.Error("no service accepted")
	}
	if _, err := NewHandler(f.svc, nil); err == nil {
		t.Error("no authorizer accepted")
	}
}

// Criterion 2 through the API.
func TestDepartmentsAPI(t *testing.T) {
	a := newAPI(t)
	foot := a.want("POST", Prefix, `{"name":"Fußball"}`, http.StatusCreated)
	footID := foot.str("id")
	if foot.str("key") != "fussball" || foot.body["parent_id"] != nil || a.do("GET", Prefix, "").hdr.Get("Cache-Control") != "no-store" {
		t.Fatalf("created %s", foot.raw)
	}
	youth := a.want("POST", Prefix, `{"name":"Jugend","key":"fb-jugend","parent_id":"`+footID+`"}`, http.StatusCreated)
	youthID := youth.str("id")
	u17 := a.want("POST", Prefix, `{"name":"U17","parent_id":"`+youthID+`"}`, http.StatusCreated).str("id")
	tennis := a.want("POST", Prefix, `{"name":"Tennis"}`, http.StatusCreated).str("id")

	// Rename, move, back.
	if r := a.want("PATCH", Prefix+"/"+tennis, `{"name":"Tennis & Padel","key":"tennis-padel"}`, http.StatusOK); r.str("name") != "Tennis & Padel" || r.str("key") != "tennis-padel" {
		t.Fatalf("renamed %s", r.raw)
	}
	if r := a.want("PATCH", Prefix+"/"+tennis, `{"parent_id":"`+footID+`"}`, http.StatusOK); r.str("parent_id") != footID {
		t.Fatalf("moved %s", r.raw)
	}
	if r := a.want("PATCH", Prefix+"/"+tennis, `{"parent_id":null}`, http.StatusOK); r.body["parent_id"] != nil {
		t.Fatalf("moved to the top %s", r.raw)
	}

	if r := a.want("PATCH", Prefix+"/"+footID, `{"parent_id":"`+u17+`"}`, http.StatusBadRequest); r.field("parent_id") != CodeCycle {
		t.Fatalf("cycle %s", r.raw)
	}
	parent := u17
	for i := 4; i <= MaxDepth; i++ {
		parent = a.want("POST", Prefix, `{"name":"Ebene","parent_id":"`+parent+`"}`, http.StatusCreated).str("id")
	}
	if r := a.want("POST", Prefix, `{"name":"Ebene 6","parent_id":"`+parent+`"}`, http.StatusBadRequest); r.field("parent_id") != CodeTooDeep {
		t.Fatalf("too deep %s", r.raw)
	}
	if r := a.want("POST", Prefix, `{"name":"jugend","parent_id":"`+footID+`"}`, http.StatusConflict); r.str("error") != "exists" || r.field("name") != CodeExists {
		t.Fatalf("exists %s", r.raw)
	}
	if r := a.want("PATCH", Prefix+"/"+tennis, `{"parent_id":7}`, http.StatusBadRequest); r.field("parent_id") != CodeInvalid {
		t.Fatalf("parent of the wrong type %s", r.raw)
	}
	a.want("PATCH", Prefix+"/"+NewID(), `{"name":"X"}`, http.StatusNotFound)
	a.want("DELETE", Prefix+"/nope", "", http.StatusNotFound)

	// In use: sub-department, fee type, membership.
	if r := a.want("DELETE", Prefix+"/"+footID, "", http.StatusConflict); r.str("error") != "in_use" || r.str("reason") != InUseSubDepartments {
		t.Fatalf("in use %s", r.raw)
	}
	fee := a.want("POST", Prefix+"/"+tennis+"/fee-types", `{"name":"Erwachsene"}`, http.StatusCreated)
	if fee.str("key") != "erwachsene" || !uuidV4.MatchString(fee.str("id")) {
		t.Fatalf("fee type %s", fee.raw)
	}
	a.want("POST", Prefix+"/"+tennis+"/fee-types", `{"name":"erwachsene"}`, http.StatusConflict)
	a.want("POST", Prefix+"/"+NewID()+"/fee-types", `{"name":"X"}`, http.StatusNotFound)
	if r := a.want("DELETE", Prefix+"/"+tennis, "", http.StatusConflict); r.str("reason") != InUseFeeTypes {
		t.Fatalf("in use %s", r.raw)
	}
	m := a.member("2020-01-01", "")
	ms := a.want("POST", "/api/v1/members/"+m+"/departments", `{"department_id":"`+tennis+`","fee_type_id":"`+fee.str("id")+`","started_on":"2021-01-01"}`, http.StatusCreated)
	if r := a.want("DELETE", FeeTypesPrefix+"/"+fee.str("id"), "", http.StatusConflict); r.str("reason") != InUseMemberships {
		t.Fatalf("fee type in use %s", r.raw)
	}
	if r := a.want("PATCH", FeeTypesPrefix+"/"+fee.str("id"), `{"name":"Voll"}`, http.StatusOK); r.str("name") != "Voll" {
		t.Fatalf("renamed fee type %s", r.raw)
	}
	a.want("PATCH", "/api/v1/members/"+m+"/departments/"+ms.str("id"), `{"fee_type_id":null}`, http.StatusOK)
	a.want("DELETE", FeeTypesPrefix+"/"+fee.str("id"), "", http.StatusNoContent)
	if r := a.want("DELETE", Prefix+"/"+tennis, "", http.StatusConflict); r.str("reason") != InUseMemberships {
		t.Fatalf("in use %s", r.raw)
	}
	a.want("DELETE", "/api/v1/members/"+m+"/departments/"+ms.str("id"), "", http.StatusNoContent)
	a.want("DELETE", Prefix+"/"+tennis, "", http.StatusNoContent)

	// The list: sorted by name, with members for core.members.read.
	a.want("POST", "/api/v1/members/"+m+"/departments", `{"department_id":"`+youthID+`","started_on":"2021-01-01"}`, http.StatusCreated)
	list := a.want("GET", Prefix, "", http.StatusOK)
	ds, _ := list.body["departments"].([]any)
	var names []string
	for _, d := range ds {
		dm := d.(map[string]any)
		names = append(names, dm["name"].(string))
		if dm["id"] == youthID && dm["current_members"] != float64(1) {
			t.Errorf("youth = %v", dm)
		}
		if _, ok := dm["fee_types"].([]any); !ok {
			t.Errorf("no fee_types array in %v", dm)
		}
	}
	if !slices.IsSortedFunc(names, func(x, y string) int { return strings.Compare(strings.ToLower(x), strings.ToLower(y)) }) || len(names) != 5 {
		t.Fatalf("names %v", names)
	}
	a.auth.set(access.DepartmentsWrite)
	if r := a.want("GET", Prefix, "", http.StatusOK); strings.Contains(r.raw, "current_members") {
		t.Fatalf("members counted without core.members.read: %s", r.raw)
	}
}

func TestDepartmentsAPIBodies(t *testing.T) {
	a := newAPI(t)
	for _, c := range []struct {
		name, ctype, body string
		code              int
		err               string
	}{
		{"form", "application/x-www-form-urlencoded", "name=x", http.StatusUnsupportedMediaType, "unsupported_media_type"},
		{"unknown field", "application/json", `{"name":"x","color":"red"}`, http.StatusBadRequest, "invalid_body"},
		{"two objects", "application/json", `{"name":"x"}{}`, http.StatusBadRequest, "invalid_body"},
		{"too large", "application/json", `{"name":"` + strings.Repeat("x", maxBody) + `"}`, http.StatusRequestEntityTooLarge, "too_large"},
		{"empty name", "application/json", `{"name":""}`, http.StatusBadRequest, "invalid"},
	} {
		req := httptest.NewRequest("POST", Prefix, strings.NewReader(c.body))
		req.Header.Set("Content-Type", c.ctype)
		rec := httptest.NewRecorder()
		a.h.ServeHTTP(rec, req)
		if rec.Code != c.code || !strings.Contains(rec.Body.String(), `"error":"`+c.err+`"`) {
			t.Errorf("%s: %d %s", c.name, rec.Code, rec.Body.String())
		}
	}
	if a.countRecords() != 0 {
		t.Fatal("refused bodies wrote audit entries")
	}
}

// Criterion 5: 401 without sign-in, 403 with the missing rights; members
// write without departments write changes memberships, not the
// structure; refused calls write nothing to the audit log.
func TestDepartmentsAPIRights(t *testing.T) {
	a := newAPI(t)
	dept := a.want("POST", Prefix, `{"name":"Fußball"}`, http.StatusCreated).str("id")
	fee := a.want("POST", Prefix+"/"+dept+"/fee-types", `{"name":"Erwachsene"}`, http.StatusCreated).str("id")
	m := a.member("2020-01-01", "")
	ms := a.want("POST", "/api/v1/members/"+m+"/departments", `{"department_id":"`+dept+`","started_on":"2021-01-01"}`, http.StatusCreated).str("id")
	before := a.countRecords()

	mp := "/api/v1/members/" + m + "/departments"
	requests := []struct {
		method, path, body string
		right              access.Right
	}{
		{"POST", Prefix, `{"name":"Tennis"}`, access.DepartmentsWrite},
		{"PATCH", Prefix + "/" + dept, `{"name":"Tennis"}`, access.DepartmentsWrite},
		{"DELETE", Prefix + "/" + dept, "", access.DepartmentsWrite},
		{"POST", Prefix + "/" + dept + "/fee-types", `{"name":"Kinder"}`, access.DepartmentsWrite},
		{"PATCH", FeeTypesPrefix + "/" + fee, `{"name":"Kinder"}`, access.DepartmentsWrite},
		{"DELETE", FeeTypesPrefix + "/" + fee, "", access.DepartmentsWrite},
		{"GET", Prefix + "/wizard", "", access.DepartmentsWrite},
		{"PUT", Prefix + "/wizard", `{"state":"done"}`, access.DepartmentsWrite},
		{"GET", mp, "", access.MembersRead},
		{"POST", mp, `{"department_id":"` + dept + `","started_on":"2030-01-01"}`, access.MembersWrite},
		{"PATCH", mp + "/" + ms, `{"ended_on":"2025-12-31"}`, access.MembersWrite},
		{"DELETE", mp + "/" + ms, "", access.MembersWrite},
		{"POST", mp + "/" + ms + "/fee-change", `{"fee_type_id":"` + fee + `","on":"2027-01-01"}`, access.MembersWrite},
	}
	a.auth.rights = nil
	for _, r := range requests {
		if got := a.do(r.method, r.path, r.body); got.code != http.StatusUnauthorized || got.str("error") != "unauthenticated" {
			t.Errorf("%s %s signed out: %d %s", r.method, r.path, got.code, got.raw)
		}
	}
	if got := a.do("GET", Prefix, ""); got.code != http.StatusUnauthorized {
		t.Errorf("list signed out: %d", got.code)
	}
	a.auth.set()
	for _, r := range requests {
		got := a.do(r.method, r.path, r.body)
		if got.code != http.StatusForbidden || got.str("error") != "forbidden" || !strings.Contains(got.raw, `"rights":["`+string(r.right)+`"]`) {
			t.Errorf("%s %s without rights: %d %s", r.method, r.path, got.code, got.raw)
		}
	}
	// Listing takes either right.
	if got := a.do("GET", Prefix, ""); got.code != http.StatusForbidden || !strings.Contains(got.raw, `"rights":["core.departments.write","core.members.read"],"any":true`) {
		t.Errorf("list without rights: %d %s", got.code, got.raw)
	}
	// Unknown ids are 404 only after the rights: 403 here.
	if got := a.do("PATCH", Prefix+"/"+NewID(), `{"name":"X"}`); got.code != http.StatusForbidden {
		t.Errorf("unknown id without rights: %d", got.code)
	}
	if a.countRecords() != before {
		t.Fatal("refused calls wrote audit entries")
	}

	// core.members.write alone: memberships yes, structure no.
	a.auth.set(access.MembersWrite)
	for _, r := range requests[:6] {
		if got := a.do(r.method, r.path, r.body); got.code != http.StatusForbidden {
			t.Errorf("%s %s with members.write: %d %s", r.method, r.path, got.code, got.raw)
		}
	}
	a.want("PATCH", mp+"/"+ms, `{"ended_on":"2025-12-31"}`, http.StatusOK)
	a.want("POST", mp, `{"department_id":"`+dept+`","fee_type_id":"`+fee+`","started_on":"2026-01-01"}`, http.StatusCreated)
	if a.countRecords() != before+2 {
		t.Fatalf("%d entries, want 2 more", a.countRecords()-before)
	}
	a.auth.set(access.MembersRead)
	if got := a.want("GET", Prefix, "", http.StatusOK); !strings.Contains(got.raw, `"current_members":1`) {
		t.Fatalf("list with members.read: %s", got.raw)
	}
}

func TestMembershipsAPI(t *testing.T) {
	a := newAPI(t)
	dept := a.want("POST", Prefix, `{"name":"Fußball"}`, http.StatusCreated).str("id")
	adults := a.want("POST", Prefix+"/"+dept+"/fee-types", `{"name":"Erwachsene"}`, http.StatusCreated).str("id")
	seniors := a.want("POST", Prefix+"/"+dept+"/fee-types", `{"name":"Senioren"}`, http.StatusCreated).str("id")
	m := a.member("2020-01-01", "")
	mp := "/api/v1/members/" + m + "/departments"

	ms := a.want("POST", mp, `{"department_id":"`+dept+`","fee_type_id":"`+adults+`","started_on":"2021-01-01"}`, http.StatusCreated)
	if ms.str("status") != "current" || ms.str("fee_type_id") != adults || ms.body["ended_on"] != nil || ms.str("department_id") != dept {
		t.Fatalf("added %s", ms.raw)
	}
	if r := a.want("POST", mp, `{"department_id":"`+dept+`","started_on":"2019-01-01"}`, http.StatusBadRequest); r.field("started_on") != CodeBeforeJoined {
		t.Fatalf("before joining %s", r.raw)
	}
	next := a.want("POST", mp+"/"+ms.str("id")+"/fee-change", `{"fee_type_id":"`+seniors+`","on":"2027-01-01"}`, http.StatusCreated)
	if next.str("started_on") != "2027-01-01" || next.str("status") != "future" {
		t.Fatalf("fee change %s", next.raw)
	}
	list := a.want("GET", mp, "", http.StatusOK)
	got, _ := list.body["memberships"].([]any)
	if len(got) != 2 || got[0].(map[string]any)["ended_on"] != "2026-12-31" {
		t.Fatalf("memberships %s", list.raw)
	}
	if r := a.want("PATCH", mp+"/"+next.str("id"), `{"ended_on":"2026-01-01"}`, http.StatusBadRequest); r.field("ended_on") != CodeBeforeStart {
		t.Fatalf("end before start %s", r.raw)
	}
	if r := a.want("PATCH", mp+"/"+next.str("id"), `{"ended_on":5}`, http.StatusBadRequest); r.field("ended_on") != CodeInvalid {
		t.Fatalf("end of the wrong type %s", r.raw)
	}
	a.want("GET", "/api/v1/members/"+NewID()+"/departments", "", http.StatusNotFound)
	a.want("GET", "/api/v1/members/x/departments", "", http.StatusNotFound)
	a.want("POST", "/api/v1/members/"+NewID()+"/departments", `{"department_id":"`+dept+`","started_on":"2021-01-01"}`, http.StatusNotFound)

	// Criterion 9: a membership of B through member A is 404, B stays.
	b := a.member("2020-01-01", "")
	msB := a.want("POST", "/api/v1/members/"+b+"/departments", `{"department_id":"`+dept+`","started_on":"2021-01-01"}`, http.StatusCreated).str("id")
	before := a.countRecords()
	a.want("PATCH", mp+"/"+msB, `{"ended_on":"2025-12-31"}`, http.StatusNotFound)
	a.want("DELETE", mp+"/"+msB, "", http.StatusNotFound)
	a.want("POST", mp+"/"+msB+"/fee-change", `{"fee_type_id":"`+seniors+`","on":"2027-01-01"}`, http.StatusNotFound)
	if a.countRecords() != before {
		t.Fatal("404 calls wrote audit entries")
	}
	if r := a.want("GET", "/api/v1/members/"+b+"/departments", "", http.StatusOK); !strings.Contains(r.raw, `"ended_on":null`) || !strings.Contains(r.raw, msB) {
		t.Fatalf("B changed: %s", r.raw)
	}
}

func TestWizardAPI(t *testing.T) {
	a := newAPI(t)
	if r := a.want("GET", Prefix+"/wizard", "", http.StatusOK); r.str("state") != "open" {
		t.Fatalf("wizard %s", r.raw)
	}
	if r := a.want("PUT", Prefix+"/wizard", `{"state":"later"}`, http.StatusOK); r.str("state") != "later" {
		t.Fatalf("set %s", r.raw)
	}
	if r := a.want("PUT", Prefix+"/wizard", `{"state":"weg"}`, http.StatusBadRequest); r.field("state") != CodeInvalid {
		t.Fatalf("invalid %s", r.raw)
	}
	if r := a.want("GET", Prefix+"/wizard", "", http.StatusOK); r.str("state") != "later" {
		t.Fatalf("wizard after %s", r.raw)
	}
}
