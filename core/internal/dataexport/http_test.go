package dataexport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/modcall"
)

// testAuth reads the account from X-Test-Account; rights holds the rights
// per account.
type testAuth struct{ rights map[string][]access.Right }

func (a testAuth) Identify(r *http.Request) (access.Principal, error) {
	id := r.Header.Get("X-Test-Account")
	if id == "" {
		return access.Principal{}, access.ErrUnauthenticated
	}
	return access.Principal{ID: id, Fresh: r.Header.Get("X-Test-Fresh") == "1"}, nil
}

func (a testAuth) Authorize(r *http.Request, right access.Right) (access.Principal, error) {
	p, err := a.Identify(r)
	if err != nil {
		return p, err
	}
	for _, have := range a.rights[p.ID] {
		if have == right {
			return p, nil
		}
	}
	return access.Principal{}, access.ErrForbidden
}

func TestHandler(t *testing.T) {
	s := newSigner(t)
	alpha := newFakeModule(t, s, "alpha")
	e := newEnv(t, s, alpha.module())
	e.dirx.add(anna, CoreData{})
	e.dirx.add(Person{AccountID: "acc-admin", DisplayName: "Admin"}, CoreData{})
	auth := testAuth{rights: map[string][]access.Right{"acc-admin": {access.PrivacyManage}, "acc-reader": {access.MembersRead}}}
	h, err := NewHandler(e.m, auth, auth)
	if err != nil {
		t.Fatal(err)
	}
	do := func(account, method, path string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, nil)
		if account != "" {
			r.Header.Set("X-Test-Account", account)
			r.Header.Set("X-Test-Fresh", "1")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s without no-store", method, path)
		}
		return rec
	}
	want := func(rec *httptest.ResponseRecorder, status int, code string) {
		t.Helper()
		if rec.Code != status || (code != "" && !strings.Contains(rec.Body.String(), `"error":"`+code+`"`)) {
			t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body, status, code)
		}
	}
	// No job is 200 with the body null, still not cached.
	wantNull := func(rec *httptest.ResponseRecorder) {
		t.Helper()
		if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "null" || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("got %d %q %v, want 200 null no-store", rec.Code, rec.Body, rec.Header())
		}
	}
	memberPath := Prefix + "/members/" + anna.MemberID

	// Without a session.
	for _, c := range []struct{ method, path string }{
		{"POST", Prefix}, {"GET", Prefix}, {"DELETE", Prefix}, {"GET", Prefix + "/download"},
		{"POST", memberPath}, {"GET", memberPath}, {"DELETE", memberPath}, {"GET", memberPath + "/download"},
	} {
		want(do("", c.method, c.path), http.StatusUnauthorized, "unauthenticated")
	}
	// Admin endpoints without core.privacy.manage.
	for _, method := range []string{"POST", "GET", "DELETE"} {
		want(do("acc-reader", method, memberPath), http.StatusForbidden, "forbidden")
	}
	want(do("acc-reader", "GET", memberPath+"/download"), http.StatusForbidden, "forbidden")
	want(do("acc-admin", "POST", Prefix+"/members/unknown"), http.StatusNotFound, "not_found")
	// Starting and downloading the report of a member need a fresh session;
	// status and DELETE do not.
	stale := func(method, path string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("X-Test-Account", "acc-admin")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	want(stale("POST", memberPath), http.StatusForbidden, "reauth_required")
	want(stale("GET", memberPath+"/download"), http.StatusForbidden, "reauth_required")
	want(stale("GET", memberPath+"/download/check"), http.StatusForbidden, "reauth_required")
	wantNull(stale("GET", memberPath))
	want(stale("DELETE", memberPath), http.StatusNotFound, "not_found")
	// An unknown member stays 404, for status as well.
	want(do("acc-admin", "GET", Prefix+"/members/unknown"), http.StatusNotFound, "not_found")

	// Anna starts her own report.
	wantNull(do(anna.AccountID, "GET", Prefix))
	rec := do(anna.AccountID, "POST", Prefix)
	want(rec, http.StatusAccepted, "")
	var st statusJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil || (st.Status != StatusQueued && st.Status != StatusRunning) || st.Total < 1 {
		t.Fatalf("POST = %s", rec.Body)
	}
	want(do(anna.AccountID, "POST", Prefix), http.StatusConflict, "exists")
	// The admin does not see hers.
	wantNull(do("acc-admin", "GET", memberPath))
	// Her own report needs no fresh session.
	r := httptest.NewRequest("GET", Prefix, nil)
	r.Header.Set("X-Test-Account", anna.AccountID)
	staleOwn := httptest.NewRecorder()
	h.ServeHTTP(staleOwn, r)
	want(staleOwn, http.StatusOK, "")

	e.wait(t, anna.AccountID, anna)
	rec = do(anna.AccountID, "GET", Prefix)
	want(rec, http.StatusOK, "")
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil || st.Status != StatusReady || st.ExpiresAt == nil || len(st.Parts) != 2 || st.Parts[1].Module != "alpha" || st.Parts[0].Part != "core" {
		t.Fatalf("GET = %s", rec.Body)
	}

	// Account B sees nothing of A.
	want(do("acc-other", "GET", Prefix+"/download"), http.StatusNotFound, "not_found")
	want(do("acc-admin", "GET", memberPath+"/download"), http.StatusNotFound, "not_found")
	want(do("acc-admin", "DELETE", memberPath), http.StatusNotFound, "not_found")

	rec = do(anna.AccountID, "GET", Prefix+"/download")
	want(rec, http.StatusOK, "")
	wantDisp := `attachment; filename="auskunft-` + e.clock.now().Format("2006-01-02") + `.zip"`
	if rec.Header().Get("Content-Disposition") != wantDisp || rec.Header().Get("Content-Type") != "application/zip" || !strings.HasPrefix(rec.Body.String(), "PK") {
		t.Fatalf("download headers %v", rec.Header())
	}

	want(do(anna.AccountID, "DELETE", Prefix), http.StatusNoContent, "")
	want(do(anna.AccountID, "GET", Prefix+"/download"), http.StatusNotFound, "not_found")

	// The admin's report of a member without account.
	bert := Person{MemberID: "mem-bert", DisplayName: "Bert"}
	e.dirx.add(bert, CoreData{})
	want(do("acc-admin", "POST", Prefix+"/members/mem-bert"), http.StatusAccepted, "")
	e.wait(t, "acc-admin", bert)
	rec = do("acc-admin", "GET", Prefix+"/members/mem-bert")
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil || !st.NoAccount || st.Status != StatusReady {
		t.Fatalf("GET member = %s", rec.Body)
	}
	want(do("acc-admin", "GET", Prefix+"/members/mem-bert/download/check"), http.StatusNoContent, "")
	want(do("acc-admin", "GET", Prefix+"/members/mem-bert/download"), http.StatusOK, "")

	// After 24 hours the download is gone.
	e.clock.add(TTL)
	want(do("acc-admin", "GET", Prefix+"/members/mem-bert/download"), http.StatusNotFound, "not_found")
}

func TestFullStorageIs503(t *testing.T) {
	s := newSigner(t)
	e := newEnv(t, s)
	e.dirx.add(anna, CoreData{})
	e.m.maxStorage = 0
	auth := testAuth{}
	h, err := NewHandler(e.m, auth, auth)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", Prefix, nil)
	r.Header.Set("X-Test-Account", anna.AccountID)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"error":"storage_full"`) {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
}

// accountsEnv is a handler with a module alpha, an administrator with
// core.privacy.manage and a reader without it.
func accountsEnv(t *testing.T, sections []Section) (*env, *fakeModule, func(account string, fresh bool, method, path string) *httptest.ResponseRecorder) {
	t.Helper()
	s := newSigner(t)
	alpha := newFakeModule(t, s, "alpha")
	e := newEnvWith(t, s, sections, alpha.module())
	auth := testAuth{rights: map[string][]access.Right{"acc-admin": {access.PrivacyManage}, "acc-admin2": {access.PrivacyManage}, "acc-reader": {access.AccountsRead}}}
	h, err := NewHandler(e.m, auth, auth)
	if err != nil {
		t.Fatal(err)
	}
	return e, alpha, func(account string, fresh bool, method, path string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, nil)
		if account != "" {
			r.Header.Set("X-Test-Account", account)
		}
		if fresh {
			r.Header.Set("X-Test-Fresh", "1")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s without no-store", method, path)
		}
		return rec
	}
}

// Acceptance 1 and 2: the report of an account.
func TestHandlerAccounts(t *testing.T) {
	e, _, do := accountsEnv(t, nil)
	tom := Person{AccountID: "acc-tom", DisplayName: "Tom"}
	e.dirx.add(tom, CoreData{Account: &Account{ID: tom.AccountID, DisplayName: "Tom", Kind: "guest"}})
	path := Prefix + "/accounts/" + tom.AccountID

	for _, c := range []struct {
		name, account string
		fresh         bool
		method, path  string
		status        int
		code          string
	}{
		{"no session", "", true, "POST", path, http.StatusUnauthorized, "unauthenticated"},
		{"no right start", "acc-reader", true, "POST", path, http.StatusForbidden, "forbidden"},
		{"no right status", "acc-reader", true, "GET", path, http.StatusForbidden, "forbidden"},
		{"no right delete", "acc-reader", true, "DELETE", path, http.StatusForbidden, "forbidden"},
		{"no right download", "acc-reader", true, "GET", path + "/download", http.StatusForbidden, "forbidden"},
		{"no right check", "acc-reader", true, "GET", path + "/download/check", http.StatusForbidden, "forbidden"},
		{"stale start", "acc-admin", false, "POST", path, http.StatusForbidden, "reauth_required"},
		{"stale download", "acc-admin", false, "GET", path + "/download", http.StatusForbidden, "reauth_required"},
		{"stale check", "acc-admin", false, "GET", path + "/download/check", http.StatusForbidden, "reauth_required"},
		{"stale status", "acc-admin", false, "GET", path, http.StatusOK, ""},
		{"stale delete", "acc-admin", false, "DELETE", path, http.StatusNotFound, "not_found"},
		{"unknown start", "acc-admin", true, "POST", Prefix + "/accounts/unknown-1", http.StatusNotFound, "not_found"},
		{"unknown status", "acc-admin", true, "GET", Prefix + "/accounts/unknown-1", http.StatusNotFound, "not_found"},
		{"invalid id", "acc-admin", true, "POST", Prefix + "/accounts/unknown%2F..", http.StatusNotFound, "not_found"},
	} {
		t.Run(c.name, func(t *testing.T) {
			rec := do(c.account, c.fresh, c.method, c.path)
			if rec.Code != c.status || (c.code != "" && !strings.Contains(rec.Body.String(), `"error":"`+c.code+`"`)) {
				t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body, c.status, c.code)
			}
		})
	}

	// Fresh: 202, then 409; the parts of the modules follow below.
	rec := do("acc-admin", true, "POST", path)
	var st statusJSON
	if rec.Code != http.StatusAccepted || json.Unmarshal(rec.Body.Bytes(), &st) != nil || (st.Status != StatusQueued && st.Status != StatusRunning) {
		t.Fatalf("POST = %d %s", rec.Code, rec.Body)
	}
	if rec := do("acc-admin", true, "POST", path); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"error":"exists"`) {
		t.Fatalf("second POST = %d %s", rec.Code, rec.Body)
	}
	e.wait(t, "acc-admin", tom)
	// Another administrator does not see it.
	if rec := do("acc-admin2", true, "GET", path); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "null" {
		t.Fatalf("GET of another = %d %s", rec.Code, rec.Body)
	}
	if rec := do("acc-admin2", true, "GET", path+"/download"); rec.Code != http.StatusNotFound {
		t.Fatalf("download of another = %d", rec.Code)
	}
	rec = do("acc-admin", false, "GET", path)
	if json.Unmarshal(rec.Body.Bytes(), &st) != nil || st.Status != StatusReady || len(st.Parts) != 2 || st.Parts[1].Module != "alpha" || st.NoAccount {
		t.Fatalf("GET = %s", rec.Body)
	}
	if rec := do("acc-admin", true, "GET", path+"/download/check"); rec.Code != http.StatusNoContent {
		t.Fatalf("check = %d", rec.Code)
	}
	if rec := do("acc-admin", true, "GET", path+"/download"); rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), "PK") {
		t.Fatalf("download = %d", rec.Code)
	}
	if rec := do("acc-admin", false, "DELETE", path); rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE = %d", rec.Code)
	}
	// Second and third start, the fourth within 24 hours is refused.
	for i := 2; i <= 3; i++ {
		if rec := do("acc-admin", true, "POST", path); rec.Code != http.StatusAccepted {
			t.Fatalf("start %d = %d %s", i, rec.Code, rec.Body)
		}
		e.wait(t, "acc-admin", tom)
		if rec := do("acc-admin", false, "DELETE", path); rec.Code != http.StatusNoContent {
			t.Fatalf("DELETE %d = %d", i, rec.Code)
		}
	}
	rec = do("acc-admin", true, "POST", path)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" || !strings.Contains(rec.Body.String(), `"error":"rate_limited"`) {
		t.Fatalf("fourth start = %d %s %v", rec.Code, rec.Body, rec.Header())
	}
	// The audit log names the account only.
	for _, r := range e.auditEntries(t) {
		if strings.HasPrefix(r.Action, "dataexport.") && (r.Target.Type != "principal" || r.Target.ID != tom.AccountID) {
			t.Fatalf("audit target %+v", r.Target)
		}
	}
}

// Acceptance 3: a locked guest without relation, passkey or session gets
// its report with core/person.json, core/helpers.json and the export of
// every module under its pairwise subject.
func TestHandlerAccountLockedGuest(t *testing.T) {
	helpers := Section{Name: "helpers", Collect: func(_ context.Context, p Person) (any, []SectionFile, error) {
		return map[string]any{"hosts": []any{}}, nil, nil
	}}
	e, alpha, do := accountsEnv(t, []Section{helpers})
	locked := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	tom := Person{AccountID: "acc-tom", DisplayName: "Tom"}
	e.dirx.add(tom, CoreData{Account: &Account{ID: tom.AccountID, DisplayName: "Tom", Kind: "guest", DisabledAt: &locked, DisabledReason: "member_left"}})

	if rec := do("acc-admin", true, "POST", Prefix+"/accounts/"+tom.AccountID); rec.Code != http.StatusAccepted {
		t.Fatalf("POST = %d %s", rec.Code, rec.Body)
	}
	if st := e.wait(t, "acc-admin", tom); st.Status != StatusReady {
		t.Fatalf("job = %+v", st)
	}
	entries := e.zip(t, "acc-admin", tom)
	var person personJSON
	if err := json.Unmarshal(entries["core/person.json"], &person); err != nil || person.Account == nil || person.Account.Kind != "guest" || person.Member != nil {
		t.Fatalf("person.json = %s", entries["core/person.json"])
	}
	if got := strings.TrimSpace(string(entries["core/helpers.json"])); !strings.Contains(got, `"hosts"`) {
		t.Fatalf("helpers.json = %s (entries %s)", got, names(entries))
	}
	if _, ok := entries["modules/alpha/export.json"]; !ok {
		t.Fatalf("no export of alpha: %s", names(entries))
	}
	sub := url.QueryEscape(subjects{}.Subject("alpha", tom.AccountID))
	if calls := alpha.calls(); !slices.Contains(calls, modcall.ExportPath+"?subject="+sub) {
		t.Fatalf("calls of alpha = %v", calls)
	}
}

// Acceptance 4: the account of a member and the member are one person
// and share the job.
func TestHandlerAccountOfMemberSharesJob(t *testing.T) {
	e, _, do := accountsEnv(t, nil)
	e.dirx.add(anna, CoreData{})
	if rec := do("acc-admin", true, "POST", Prefix+"/members/"+anna.MemberID); rec.Code != http.StatusAccepted {
		t.Fatalf("POST member = %d %s", rec.Code, rec.Body)
	}
	if rec := do("acc-admin", true, "POST", Prefix+"/accounts/"+anna.AccountID); rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"error":"exists"`) {
		t.Fatalf("POST account = %d %s", rec.Code, rec.Body)
	}
	e.wait(t, "acc-admin", anna)
	if rec := do("acc-admin", false, "GET", Prefix+"/accounts/"+anna.AccountID); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) == "null" {
		t.Fatalf("GET account = %d %s", rec.Code, rec.Body)
	}
}
