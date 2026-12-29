package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/dataexport"
	"vereinos.org/vereinos/core/internal/ingress"
	"vereinos.org/vereinos/core/internal/manifest"
	"vereinos.org/vereinos/core/internal/members"
	"vereinos.org/vereinos/core/internal/modcall"
	"vereinos.org/vereinos/core/internal/oidc"
	"vereinos.org/vereinos/core/internal/store/storetest"
)

// importManifest is the manifest of id with an import list; its second
// field has the type typ.
func importManifest(id, typ string) *manifest.Manifest {
	label := func(s string) map[string]string { return map[string]string{"de": s, "en": s} }
	m := moduleManifest(id)
	m.Contract = manifest.ImportsContract
	m.Provides.Imports = []manifest.ImportKind{{
		Kind: "dogs", Name: label("Hunde"), Right: m.Provides.Rights[0], Unique: []string{"chip"},
		Fields: []manifest.ImportField{
			{Key: "chip", Name: label("Chip"), Type: manifest.ImportText, Required: true},
			{Key: "extra", Name: label("Weiteres"), Type: typ},
		},
	}}
	return m
}

// targetModule checks the call token of every request and keeps
// the targets about a person.
type targetModule struct {
	mu      sync.Mutex
	targets []string
}

func (m *targetModule) seen() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.targets)
}

func addTargetModule(t *testing.T, c *core, man *manifest.Manifest) *targetModule {
	t.Helper()
	rec := httptest.NewRecorder()
	c.oidc.Handler().ServeHTTP(rec, httptest.NewRequest("GET", oidc.JWKSPath, nil))
	keys, err := modcall.ParseJWKS(rec.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	m := &targetModule{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := modcall.Verify(r, keys, "http://localhost:8300", man.ID, time.Now()); err != nil {
			modcall.Reject(w)
			return
		}
		if r.URL.Query().Has("subject") {
			m.mu.Lock()
			m.targets = append(m.targets, r.URL.RequestURI())
			m.mu.Unlock()
		}
		doc := map[string]any{"module": man.ID, "subject_kind": r.URL.Query().Get("subject_kind")}
		if r.URL.Path == modcall.ErasePath {
			doc["contract"], doc["status"], doc["retained"] = "vos-erase.v1", "erased", []string{}
		} else {
			doc["contract"], doc["data"], doc["files"] = "vos-export.v1", map[string]any{}, []any{}
		}
		_ = json.NewEncoder(w).Encode(doc)
	}))
	t.Cleanup(srv.Close)
	if _, err := oidc.SetClient(t.Context(), c.st, c.audit, cliActor, man, []string{redirectOf(man.ID)}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := ingress.Set(t.Context(), c.st, c.audit, cliActor, man.ID, srv.URL, time.Now()); err != nil {
		t.Fatal(err)
	}
	return m
}

// A module that only gets members by an import list with a member field is
// called for their erasure and their access report with
// subject_kind=member (migration 0058); one with other fields is not.
func TestImportModuleTakesPartForMembers(t *testing.T) {
	c, h, code := newWiredCore(t, storetest.New(t))
	admin := newBrowser(t, h)
	admin.setup(code)
	dogs := addTargetModule(t, c, importManifest("hunde", manifest.ImportMember))
	stock := addTargetModule(t, c, importManifest("lager", manifest.ImportDate))
	id := admin.want(admin.do("POST", members.Prefix, map[string]string{"given_name": "Max", "family_name": "X", "joined_on": "2020-01-01"}), http.StatusCreated).str("id")
	pseudonym := c.oidc.MemberPseudonym("hunde", id)

	report := dataexport.Prefix + "/members/" + id
	admin.want(admin.do("POST", report, nil), http.StatusAccepted)
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		status := admin.want(admin.do("GET", report, nil), http.StatusOK).str("status")
		if status == dataexport.StatusReady {
			break
		}
		if status == dataexport.StatusFailed || time.Now().After(deadline) {
			t.Fatalf("access report: %s", status)
		}
	}
	export := modcall.ExportTarget(pseudonym, modcall.SubjectMember)
	if got := dogs.seen(); !slices.Equal(got, []string{export}) {
		t.Fatalf("calls for the access report %q, want %q", got, export)
	}

	admin.want(admin.do("POST", members.Prefix+"/"+id+"/erase", nil), http.StatusOK)
	if _, err := c.erasure.RunOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
	erase := modcall.EraseTarget(pseudonym, modcall.SubjectMember)
	if got := dogs.seen(); !slices.Equal(got, []string{export, erase}) {
		t.Fatalf("calls %q, want the export and %q", got, erase)
	}
	if got := stock.seen(); len(got) != 0 {
		t.Fatalf("the module without member field was called: %q", got)
	}
}
