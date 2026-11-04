package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/dataexport"
	"codeberg.org/oerm/vereinos/core/internal/members"
	"codeberg.org/oerm/vereinos/core/internal/oidc"
	"codeberg.org/oerm/vereinos/core/internal/store/storetest"
)

// The access report through the real core: the first account requests
// its own report and one of a member without account; the ZIP holds the
// core data from auth, members and roles, and a module without upstream
// is in the report as not reachable.
func TestDataExportWiring(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	var logs bytes.Buffer
	c := newTestCore(t, st, &logs)
	m := setupCodePattern.FindStringSubmatch(logs.String())
	if m == nil {
		t.Fatal("no setup code logged")
	}
	dataDir := t.TempDir()
	var err error
	c.exports, err = newDataExport(st, configView{publicURL: c.publicURL, dataDir: dataDir}, testKey, c.auth, c.members, c.roles, c.club, c.mail, c.oidc, c.audit)
	if err != nil {
		t.Fatal(err)
	}
	stray := filepath.Join(exportsDir(dataDir), "old.zip")
	if err := os.MkdirAll(filepath.Dir(stray), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stray, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := c.exports.Prepare(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stray); !os.IsNotExist(err) {
		t.Fatal("Prepare left an old ZIP")
	}
	t.Cleanup(func() {
		cctx, cancel := context.WithCancel(ctx)
		cancel()
		c.exports.Run(cctx)
	})
	if _, err := oidc.SetClient(ctx, st, c.audit, cliActor, moduleManifest("imkerei"), []string{redirectOf("imkerei")}, time.Now()); err != nil {
		t.Fatal(err)
	}
	h, _, err := newHandler(c)
	if err != nil {
		t.Fatal(err)
	}
	b := newBrowser(t, h)
	b.want(b.do("POST", dataexport.Prefix, nil), http.StatusUnauthorized)
	admin := b.setup(m[1])

	member, err := c.members.Create(ctx, audit.Actor{Type: audit.ActorUser, ID: admin}, members.NewMember{GivenName: "Bert", FamilyName: "Beispiel", JoinedOn: "2020-02-01"})
	if err != nil {
		t.Fatal(err)
	}

	wait := func(path string) map[string]any {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for {
			r := b.want(b.do("GET", path, nil), http.StatusOK)
			if s := r.str("status"); s == dataexport.StatusReady || s == dataexport.StatusFailed {
				if s != dataexport.StatusReady {
					t.Fatalf("%s: %v", path, r.body)
				}
				return r.body
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s did not finish: %v", path, r.body)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	download := func(path string) map[string][]byte {
		t.Helper()
		req := httptest.NewRequest("GET", path, nil)
		req.AddCookie(&http.Cookie{Name: b.cookie.Name, Value: b.cookie.Value})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" || !strings.HasPrefix(rec.Header().Get("Content-Disposition"), `attachment; filename="auskunft-`) {
			t.Fatalf("download %s: %d %v", path, rec.Code, rec.Header())
		}
		raw := rec.Body.Bytes()
		zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			t.Fatal(err)
		}
		out := map[string][]byte{}
		for _, f := range zr.File {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			out[f.Name], _ = io.ReadAll(rc)
			rc.Close()
		}
		return out
	}

	b.want(b.do("POST", dataexport.Prefix, nil), http.StatusAccepted)
	b.want(b.do("POST", dataexport.Prefix, nil), http.StatusConflict)
	own := wait(dataexport.Prefix)
	parts, _ := own["parts"].([]any)
	if len(parts) != 2 {
		t.Fatalf("parts = %v", own["parts"])
	}
	if p, _ := parts[1].(map[string]any); p["module"] != "imkerei" || p["status"] != dataexport.PartUnreachable {
		t.Fatalf("module part = %v", p)
	}
	files := download(dataexport.Prefix + "/download")
	var person struct {
		Account struct {
			DisplayName string `json:"display_name"`
			Passkeys    []any  `json:"passkeys"`
		} `json:"account"`
		Roles []struct{ ID string } `json:"roles"`
		Audit []struct {
			Action  string `json:"action"`
			ActorID string `json:"actor_id"`
		} `json:"audit"`
	}
	if err := json.Unmarshal(files["core/person.json"], &person); err != nil {
		t.Fatal(err)
	}
	if person.Account.DisplayName != "Vorstand" || len(person.Account.Passkeys) != 1 || len(person.Roles) != 1 || person.Roles[0].ID != "admin" || len(person.Audit) == 0 {
		t.Fatalf("person.json = %s", files["core/person.json"])
	}
	if !strings.Contains(string(files["bericht.html"]), "nicht erreichbar") {
		t.Fatal("report does not name the unreachable module")
	}

	path := dataexport.Prefix + "/members/" + member.ID
	b.want(b.do("POST", path, nil), http.StatusAccepted)
	if body := wait(path); body["no_account"] != true {
		t.Fatalf("member report = %v", body)
	}
	files = download(path + "/download")
	if !strings.Contains(string(files["core/person.json"]), `"family_name": "Beispiel"`) || !strings.Contains(string(files["bericht.html"]), "Kein Konto") {
		t.Fatalf("member person.json = %s", files["core/person.json"])
	}
	b.want(b.do("DELETE", path, nil), http.StatusNoContent)
	b.want(b.do("POST", dataexport.Prefix+"/members/unknown", nil), http.StatusNotFound)

	for _, s := range []string{c.oidc.Subject("imkerei", admin), "Beispiel"} {
		if strings.Contains(logs.String(), s) {
			t.Errorf("log holds %q", s)
		}
	}
}
