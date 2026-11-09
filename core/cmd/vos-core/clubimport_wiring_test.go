package main

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/clubimport"
	"codeberg.org/oerm/vereinos/core/internal/desk"
	"codeberg.org/oerm/vereinos/core/internal/members"
	"codeberg.org/oerm/vereinos/core/internal/store/storetest"
)

// The import through the real handler: preview and import with the fresh
// session of the set-up, the wizard state on the desk of whoever saved it,
// "Not now", and the purge of old states.
func TestClubImportWiring(t *testing.T) {
	ctx := context.Background()
	c, h, code := newWiredCore(t, storetest.New(t))
	admin := newBrowser(t, h)
	admin.setup(code)
	klaus, _, _ := invited(t, h, admin, "Klaus")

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
		_, _ = fw.Write([]byte("Vorname;Nachname;Eintritt\nErika;Muster;03.02.2021\n"))
		if err := mw.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", path, &b)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Origin", admin.origin)
		req.AddCookie(&http.Cookie{Name: admin.cookie.Name, Value: admin.cookie.Value})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s without no-store", path)
		}
		var out map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	status, preview := post(clubimport.Prefix+"/members/preview", nil)
	if status != http.StatusOK || preview["new"] != float64(1) {
		t.Fatalf("preview: %d %v", status, preview)
	}
	status, done := post(clubimport.Prefix+"/members", map[string]string{"digest": preview["digest"].(string)})
	if status != http.StatusOK || done["created"] != float64(1) {
		t.Fatalf("import: %d %v", status, done)
	}
	// Klaus is a member as well.
	list, err := c.members.List(ctx, members.ListOptions{Status: members.StatusAll})
	if err != nil || len(list) != 2 || list[0].GivenName != "Erika" || list[0].JoinedOn != "2021-02-03" {
		t.Fatalf("register: %+v %v", list, err)
	}
	klaus.want(klaus.do("GET", clubimport.Prefix+"/wizard", nil), http.StatusForbidden)

	importCard := func() []map[string]any {
		t.Helper()
		var out []map[string]any
		for _, w := range wizards(t, admin.want(admin.do("GET", desk.Prefix, nil), http.StatusOK)) {
			if w["source"] == clubimport.DeskSourceKey {
				out = append(out, w)
			}
		}
		return out
	}
	if got := importCard(); len(got) != 0 {
		t.Fatalf("card without state: %v", got)
	}
	// "Later" stores the state, the desk shows "Continue import".
	state := map[string]any{"step": 1, "sep": ";", "mapping": map[string]string{"given_name": "Vorname"}}
	admin.want(admin.do("PUT", clubimport.Prefix+"/wizard", state), http.StatusOK)
	got := importCard()
	if len(got) != 1 || got[0]["url"] != clubimport.PagePath {
		t.Fatalf("card: %v", got)
	}
	if step, _ := got[0]["step"].(map[string]any); step["done"] != float64(1) || step["total"] != float64(3) {
		t.Fatalf("card step: %v", got[0])
	}
	// "Not now" deletes it.
	admin.want(admin.do("DELETE", clubimport.Prefix+"/wizard", nil), http.StatusNoContent)
	if got := importCard(); len(got) != 0 {
		t.Fatalf("card after delete: %v", got)
	}

	// The purge deletes states older than 90 days.
	admin.want(admin.do("PUT", clubimport.Prefix+"/wizard", state), http.StatusOK)
	old := time.Now().Add(-clubimport.WizardTTL - time.Hour).UTC().Format(time.RFC3339)
	if _, err := c.st.DB().ExecContext(ctx, `UPDATE import_wizard SET updated_at = ?`, old); err != nil {
		t.Fatal(err)
	}
	if err := clubImportPurgeJob(c).run(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := c.st.DB().QueryRowContext(ctx, `SELECT count(*) FROM import_wizard`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d states after the purge (%v)", n, err)
	}
}
