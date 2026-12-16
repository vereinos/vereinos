package main

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/vereinos/vereinos/core/internal/clubexport"
	"github.com/vereinos/vereinos/core/internal/clubimport"
	"github.com/vereinos/vereinos/core/internal/departments"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// Import and export of vos-core reach the departments: a CSV with the
// column Abteilung adds a membership through departments.AddTx, and the
// export offers the kinds of the structure.
func TestDepartmentsTransferWiring(t *testing.T) {
	ctx := context.Background()
	c, h, code := newWiredCore(t, storetest.New(t))
	admin := newBrowser(t, h)
	admin.setup(code)
	gym := admin.want(admin.do("POST", departments.Prefix, map[string]string{"name": "Turnen"}), http.StatusCreated).str("id")

	post := func(path string, fields map[string]string) (int, map[string]any) {
		t.Helper()
		var b bytes.Buffer
		mw := multipart.NewWriter(&b)
		for k, v := range fields {
			if err := mw.WriteField(k, v); err != nil {
				t.Fatal(err)
			}
		}
		fw, err := mw.CreateFormFile("file", "mitglieder.csv")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fw.Write([]byte("Vorname;Nachname;Eintritt;Abteilung\nErika;Muster;03.02.2021;turnen\n"))
		if err := mw.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", path, &b)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Origin", admin.origin)
		req.AddCookie(&http.Cookie{Name: admin.cookie.Name, Value: admin.cookie.Value})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	status, preview := post(clubimport.Prefix+"/members/preview", nil)
	if status != http.StatusOK || preview["departments"] != float64(1) {
		t.Fatalf("preview: %d %v", status, preview)
	}
	status, done := post(clubimport.Prefix+"/members", map[string]string{"digest": preview["digest"].(string)})
	if status != http.StatusOK || done["departments"] != float64(1) {
		t.Fatalf("import: %d %v", status, done)
	}
	list, err := c.members.List(ctx, members.ListOptions{Status: members.StatusAll})
	if err != nil {
		t.Fatal(err)
	}
	var erika string
	for _, m := range list {
		if m.GivenName == "Erika" {
			erika = m.ID
		}
	}
	ms, err := c.departments.Memberships(ctx, erika)
	if err != nil || len(ms) != 1 || ms[0].DepartmentID != gym || ms[0].StartedOn != "2021-02-03" {
		t.Fatalf("memberships: %+v %v", ms, err)
	}

	kinds, _ := admin.want(admin.do("GET", clubexport.Prefix+"/kinds", nil), http.StatusOK).body["kinds"].([]any)
	var keys []string
	for _, k := range kinds {
		keys = append(keys, k.(map[string]any)["key"].(string))
	}
	for _, want := range []string{clubexport.KindDepartments, clubexport.KindMemberships} {
		found := false
		for _, k := range keys {
			found = found || k == want
		}
		if !found {
			t.Errorf("kinds %v without %s", keys, want)
		}
	}
}
