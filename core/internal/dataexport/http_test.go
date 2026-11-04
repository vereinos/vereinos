package dataexport

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"codeberg.org/oerm/vereinos/core/internal/access"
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
