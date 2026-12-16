package modules

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

const hintManifest = `{
  "id": "imkerei",
  "version": "2026.11.7",
  "name": {"de": "Imkerei", "en": "Beekeeping"},
  "image": "ghcr.io/vereinos/vereinos-imkerei",
  "permissions": [],
  "provides": {
    "rights": ["imkerei.staende.lesen", "imkerei.staende.schreiben", "imkerei.nachweise.drucken"],
    "role_hints": [
      {"role": "imker", "name": {"de": "Imker", "en": "Beekeeper"}, "rights": ["imkerei.staende.lesen", "imkerei.staende.schreiben", "imkerei.nachweise.drucken"]},
      {"role": "imkerei-lesen", "name": {"de": "Imkerei ansehen", "en": "View beekeeping"}, "rights": ["imkerei.staende.lesen"]},
      {"role": "imkerei-drucken", "name": {"de": "Nachweise drucken", "en": "Print proofs"}, "rights": ["imkerei.nachweise.drucken"]}
    ]
  },
  "resources": {"memory_mb": 64, "cpu": 0.5}
}`

const (
	rLesen     = access.Right("imkerei.staende.lesen")
	rSchreiben = access.Right("imkerei.staende.schreiben")
	rDrucken   = access.Right("imkerei.nachweise.drucken")
)

// hintAuth is fakeAuth with account IDs of 36 characters, as the
// accounts table wants them.
type hintAuth struct{ fakeAuth }

func (a hintAuth) Authorize(r *http.Request, right access.Right) (access.Principal, error) {
	p, err := a.fakeAuth.Authorize(r, right)
	if p.ID != "" {
		p.ID = acct(p.ID)
	}
	return p, err
}

// acct pads name to an account ID of 36 characters.
func acct(name string) string { return name + strings.Repeat("-", 36-len(name)) }

// hintFixture is a handler with real roles: "a" (fakeAuth admin) holds
// admin, "m" (fakeAuth manager) the role verwalter with modules manage,
// roles read/write, staende.lesen and nachweise.drucken. The role imker
// has staende.lesen and two holders, imkerei-lesen has staende.lesen.
type hintFixture struct {
	t   *testing.T
	ctx context.Context
	svc *roles.Service
	log *audit.Log
	h   *Handler
	m   *manifest.Manifest
}

func newHintFixture(t *testing.T) *hintFixture {
	t.Helper()
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: make([]byte, audit.KeySize)})
	if err != nil {
		t.Fatal(err)
	}
	m, err := manifest.Parse([]byte(hintManifest))
	if err != nil {
		t.Fatal(err)
	}
	cat, err := roles.NewCatalog(m)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := roles.New(st, log, cat)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"a", "m", "h1", "h2"} {
		if _, err := st.DB().ExecContext(ctx, `INSERT INTO accounts (id, display_name, created_at) VALUES (?, 'Test', '2026-11-01T09:00:00Z')`, acct(id)); err != nil {
			t.Fatal(err)
		}
	}
	f := &hintFixture{t: t, ctx: ctx, svc: svc, log: log, m: m}
	root := audit.Actor{Type: audit.ActorUser, ID: acct("a")}
	f.must(svc.Assign(ctx, acct("a"), roles.AdminRole))
	for _, r := range []struct {
		id     string
		rights []access.Right
	}{
		{"verwalter", []access.Right{access.ModulesManage, access.RolesRead, access.RolesWrite, rLesen, rDrucken}},
		{"imker", []access.Right{rLesen}},
		{"imkerei-lesen", []access.Right{rLesen}},
	} {
		if _, err := svc.CreateRole(ctx, root, r.id, "Rolle "+r.id, r.rights); err != nil {
			t.Fatal(err)
		}
	}
	f.must(svc.AssignAs(ctx, root, acct("m"), "verwalter"))
	f.must(svc.AssignAs(ctx, root, acct("h1"), "imker"))
	f.must(svc.AssignAs(ctx, root, acct("h2"), "imker"))
	sup := &fakeSup{catalog: []CatalogModule{{ID: "imkerei", Name: map[string]string{"en": "Beekeeping"}, Version: "2026.11.7",
		MemoryMB: 64, CPU: 0.5, Image: "ghcr.io/vereinos/vereinos-imkerei", Ingress: true, IngressPath: "/", RoleHints: catalogHints(m)},
		// Without a surface the core registers no rights of the module.
		{ID: "kasse", Name: map[string]string{"en": "Till"}, Version: "2026.11.7",
			MemoryMB: 64, CPU: 0.5, Image: "ghcr.io/vereinos/vereinos-kasse", RoleHints: catalogHints(m)}}}
	logger, _ := newLogger()
	f.h, err = NewHandler(Options{Supervisor: sup, Registered: registered, Audit: &fakeAudit{}, Store: st, Logger: logger,
		Roles: svc, InstalledManifest: func(_ context.Context, id string) (*manifest.Manifest, error) {
			if id != "imkerei" {
				return nil, ErrNotInstalled
			}
			return f.m, nil
		}}, hintAuth{})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func catalogHints(m *manifest.Manifest) []CatalogRoleHint {
	var out []CatalogRoleHint
	for _, h := range m.Provides.RoleHints {
		out = append(out, CatalogRoleHint{Role: h.Role, Name: h.Name, Rights: h.Rights, RightNames: map[string]map[string]string{}})
	}
	return out
}

func (f *hintFixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

// state is every role with its rights and the holder counts.
func (f *hintFixture) state() ([]roles.Role, map[string]int) {
	f.t.Helper()
	rs, err := f.svc.ListRoles(f.ctx)
	f.must(err)
	counts, err := f.svc.HolderCounts(f.ctx)
	f.must(err)
	return rs, counts
}

func (f *hintFixture) entries() []audit.Entry {
	f.t.Helper()
	recs, err := f.log.List(f.ctx, audit.Filter{Limit: audit.MaxLimit})
	f.must(err)
	out := make([]audit.Entry, 0, len(recs))
	for i := len(recs) - 1; i >= 0; i-- {
		out = append(out, recs[i].Entry)
	}
	return out
}

func (f *hintFixture) hints(who string) map[string]roleHintJSON {
	f.t.Helper()
	rec := do(f.t, f.h, who, http.MethodGet, CatalogPath, "")
	if rec.Code != http.StatusOK {
		f.t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var out struct {
		Modules []struct {
			RoleHints []roleHintJSON `json:"role_hints"`
		}
	}
	f.must(json.Unmarshal(rec.Body.Bytes(), &out))
	byRole := map[string]roleHintJSON{}
	for _, h := range out.Modules[0].RoleHints {
		byRole[h.Role] = h
	}
	return byRole
}

func TestCatalogRoleHintStates(t *testing.T) {
	f := newHintFixture(t)
	got := f.hints("admin")
	want := map[string]roleHintJSON{
		"imker": {Role: "imker", Name: map[string]string{"de": "Imker", "en": "Beekeeper"}, Rights: []string{string(rLesen), string(rSchreiben), string(rDrucken)},
			RightNames: map[string]map[string]string{}, State: HintExtend, Missing: []string{string(rSchreiben), string(rDrucken)},
			RoleName: "Rolle imker", RoleRights: []string{string(rLesen)}, Holders: 2, Allowed: true},
		"imkerei-lesen": {Role: "imkerei-lesen", Name: map[string]string{"de": "Imkerei ansehen", "en": "View beekeeping"}, Rights: []string{string(rLesen)},
			RightNames: map[string]map[string]string{}, State: HintPresent, Missing: []string{},
			RoleName: "Rolle imkerei-lesen", RoleRights: []string{string(rLesen)}, Allowed: true},
		"imkerei-drucken": {Role: "imkerei-drucken", Name: map[string]string{"de": "Nachweise drucken", "en": "Print proofs"}, Rights: []string{string(rDrucken)},
			RightNames: map[string]map[string]string{}, State: HintCreate, Missing: []string{string(rDrucken)}, RoleRights: []string{}, Allowed: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("admin:\n%+v\nwant\n%+v", got, want)
	}
	// The manager lacks staende.schreiben, which imker would get.
	rec := do(t, f.h, "admin", http.MethodGet, CatalogPath, "")
	if !strings.Contains(rec.Body.String(), `"id":"kasse"`) || strings.Count(rec.Body.String(), `"role":"imker"`) != 1 {
		t.Fatalf("a module without surface shows suggested roles: %s", rec.Body)
	}
	got = f.hints("manager")
	if h := got["imker"]; h.Allowed || h.Reason != ReasonEscalation {
		t.Fatalf("imker for the manager: %+v", h)
	}
	if h := got["imkerei-drucken"]; !h.Allowed || h.Reason != "" {
		t.Fatalf("imkerei-drucken for the manager: %+v", h)
	}
}

// A catalog without role service shows no suggested roles.
func TestCatalogRoleHintsWithoutRoles(t *testing.T) {
	sup := &fakeSup{catalog: []CatalogModule{{ID: "imkerei", Name: map[string]string{"en": "Beekeeping"}, Version: "2026.11.7",
		MemoryMB: 64, CPU: 0.5, Image: "ghcr.io/vereinos/vereinos-imkerei", RoleHints: []CatalogRoleHint{{Role: "imker"}}}}}
	h := newTestHandler(t, Options{Supervisor: sup})
	rec := do(t, h, "admin", http.MethodGet, CatalogPath, "")
	var out struct{ Modules []map[string]any }
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if hints, ok := out.Modules[0]["role_hints"].([]any); !ok || len(hints) != 0 {
		t.Fatalf("role_hints = %#v", out.Modules[0]["role_hints"])
	}
}

const hintsPath = Prefix + "/imkerei/role-hints"

func TestRoleHintsRefused(t *testing.T) {
	for _, tc := range []struct {
		name, who, path, body string
		status                int
		code                  string
	}{
		{"not signed in", "", hintsPath, `{"lang":"de","apply":[{"role":"imkerei-drucken","rights":["imkerei.nachweise.drucken"]}]}`, http.StatusUnauthorized, "unauthenticated"},
		{"without the right", "member", hintsPath, `{"lang":"de","apply":[{"role":"imkerei-drucken","rights":["imkerei.nachweise.drucken"]}]}`, http.StatusForbidden, "forbidden"},
		{"without fresh confirmation", "stale", hintsPath, `{"lang":"de","apply":[{"role":"imkerei-drucken","rights":["imkerei.nachweise.drucken"]}]}`, http.StatusForbidden, "reauth_required"},
		{"invalid module", "admin", Prefix + "/Imkerei/role-hints", `{"lang":"de","apply":[{"role":"imkerei-drucken","rights":["imkerei.nachweise.drucken"]}]}`, http.StatusBadRequest, "invalid_module"},
		{"not installed", "admin", Prefix + "/kasse/role-hints", `{"lang":"de","apply":[{"role":"imkerei-drucken","rights":["imkerei.nachweise.drucken"]}]}`, http.StatusNotFound, "not_installed"},
		{"role not in the manifest", "admin", hintsPath, `{"lang":"de","apply":[{"role":"kasse","rights":[]}]}`, http.StatusBadRequest, "unknown_role_hint"},
		{"other language", "admin", hintsPath, `{"lang":"fr","apply":[{"role":"imkerei-drucken","rights":["imkerei.nachweise.drucken"]}]}`, http.StatusBadRequest, "invalid_request"},
		{"nothing to apply", "admin", hintsPath, `{"lang":"de","apply":[]}`, http.StatusBadRequest, "invalid_request"},
		{"unknown field", "admin", hintsPath, `{"lang":"de","apply":[{"role":"imkerei-drucken","rights":["imkerei.nachweise.drucken"],"grant":["core.members.write"]}]}`, http.StatusBadRequest, "invalid_request"},
		{"without the seen rights", "admin", hintsPath, `{"lang":"de","apply":[{"role":"imkerei-drucken"}]}`, http.StatusBadRequest, "invalid_request"},
		// The page showed other rights than the installed manifest suggests.
		{"other rights than seen", "admin", hintsPath, `{"lang":"de","apply":[{"role":"imkerei-drucken","rights":["imkerei.nachweise.drucken"]},{"role":"imker","rights":["imkerei.staende.lesen"],"from_name":"Rolle imker","from_rights":["imkerei.staende.lesen"]}]}`, http.StatusConflict, "changed"},
		{"name from the request", "admin", hintsPath, `{"lang":"de","name":"X","apply":[{"role":"imkerei-drucken","rights":["imkerei.nachweise.drucken"]}]}`, http.StatusBadRequest, "invalid_request"},
		{"role twice", "admin", hintsPath, `{"lang":"de","apply":[{"role":"imkerei-drucken","rights":["imkerei.nachweise.drucken"]},{"role":"imkerei-drucken","rights":["imkerei.nachweise.drucken"]}]}`, http.StatusBadRequest, "invalid_request"},
		{"from_name without from_rights", "admin", hintsPath, `{"lang":"de","apply":[{"role":"imker","rights":["imkerei.staende.lesen","imkerei.staende.schreiben","imkerei.nachweise.drucken"],"from_name":"Rolle imker"}]}`, http.StatusBadRequest, "invalid_request"},
		{"trailing data", "admin", hintsPath, `{"lang":"de","apply":[{"role":"imkerei-drucken","rights":["imkerei.nachweise.drucken"]}]} {}`, http.StatusBadRequest, "invalid_request"},
		{"too large", "admin", hintsPath, `{"lang":"de","apply":[{"role":"` + string(make([]byte, maxRoleHintsBody)) + `"}]}`, http.StatusRequestEntityTooLarge, "too_large"},
		// The role changed after the page read it: nothing is written.
		{"stale from_rights", "admin", hintsPath, `{"lang":"de","apply":[{"role":"imkerei-drucken","rights":["imkerei.nachweise.drucken"]},{"role":"imker","rights":["imkerei.staende.lesen","imkerei.staende.schreiben","imkerei.nachweise.drucken"],"from_name":"Rolle imker","from_rights":[]}]}`, http.StatusConflict, "changed"},
		{"exists by now", "admin", hintsPath, `{"lang":"de","apply":[{"role":"imkerei-drucken","rights":["imkerei.nachweise.drucken"]},{"role":"imker","rights":["imkerei.staende.lesen","imkerei.staende.schreiben","imkerei.nachweise.drucken"]}]}`, http.StatusConflict, "changed"},
		// imkerei-drucken alone is allowed, imker breaks rule 3: neither.
		{"one breaks the escalation rules", "manager", hintsPath,
			`{"lang":"de","apply":[{"role":"imkerei-drucken","rights":["imkerei.nachweise.drucken"]},{"role":"imker","rights":["imkerei.staende.lesen","imkerei.staende.schreiben","imkerei.nachweise.drucken"],"from_name":"Rolle imker","from_rights":["imkerei.staende.lesen"]}]}`, http.StatusForbidden, "forbidden"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newHintFixture(t)
			beforeRoles, beforeCounts := f.state()
			n := len(f.entries())
			rec := do(t, f.h, tc.who, http.MethodPost, tc.path, tc.body)
			if rec.Code != tc.status || errorCode(t, rec) != tc.code {
				t.Fatalf("%d %s, want %d %s", rec.Code, rec.Body, tc.status, tc.code)
			}
			afterRoles, afterCounts := f.state()
			if !reflect.DeepEqual(afterRoles, beforeRoles) || !reflect.DeepEqual(afterCounts, beforeCounts) || len(f.entries()) != n {
				t.Fatalf("changed: %+v -> %+v", beforeRoles, afterRoles)
			}
		})
	}
}

func TestRoleHintsApply(t *testing.T) {
	f := newHintFixture(t)
	_, beforeCounts := f.state()
	before := f.entries()
	admin, err := f.svc.GetRole(f.ctx, roles.AdminRole)
	f.must(err)
	rec := do(t, f.h, "admin", http.MethodPost, hintsPath,
		`{"lang":"en","apply":[{"role":"imkerei-drucken","rights":["imkerei.nachweise.drucken"]},{"role":"imker","rights":["imkerei.staende.lesen","imkerei.staende.schreiben","imkerei.nachweise.drucken"],"from_name":"Rolle imker","from_rights":["imkerei.staende.lesen"]}]}`)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	created, err := f.svc.GetRole(f.ctx, "imkerei-drucken")
	f.must(err)
	if created.Name != "Print proofs" || !slices.Equal(created.Rights, []access.Right{rDrucken}) {
		t.Fatalf("created %+v", created)
	}
	extended, err := f.svc.GetRole(f.ctx, "imker")
	f.must(err)
	if extended.Name != "Rolle imker" || !slices.Equal(extended.Rights, []access.Right{rDrucken, rLesen, rSchreiben}) {
		t.Fatalf("extended %+v", extended)
	}
	// No assignment, no built-in role changed.
	_, afterCounts := f.state()
	adminAfter, err := f.svc.GetRole(f.ctx, roles.AdminRole)
	f.must(err)
	if !reflect.DeepEqual(afterCounts, beforeCounts) || !reflect.DeepEqual(adminAfter, admin) {
		t.Fatalf("counts %v -> %v, admin %+v -> %+v", beforeCounts, afterCounts, admin, adminAfter)
	}
	by := audit.Actor{Type: audit.ActorUser, ID: acct("a")}
	entry := func(action, role string, d map[string]string) audit.Entry {
		details := map[string]string{"source": roles.SourceModuleHint, "module": "imkerei"}
		for k, v := range d {
			details[k] = v
		}
		return audit.Entry{Actor: by, Action: action, Target: audit.Target{Type: "role", ID: role}, Details: details}
	}
	want := []audit.Entry{
		entry(roles.ActionCreate, "imkerei-drucken", nil),
		entry(roles.ActionRightGrant, "imkerei-drucken", map[string]string{"right": string(rDrucken)}),
		entry(roles.ActionRightGrant, "imker", map[string]string{"right": string(rDrucken)}),
		entry(roles.ActionRightGrant, "imker", map[string]string{"right": string(rSchreiben)}),
	}
	if got := f.entries()[len(before):]; !reflect.DeepEqual(got, want) {
		t.Fatalf("entries\n%+v\nwant\n%+v", got, want)
	}
	// Taken over: the catalog shows both as present.
	hints := f.hints("admin")
	if hints["imker"].State != HintPresent || hints["imkerei-drucken"].State != HintPresent {
		t.Fatalf("after: %+v", hints)
	}
}

// A non-admin with the rights of a suggestion takes it over.
func TestRoleHintsApplyAsManager(t *testing.T) {
	f := newHintFixture(t)
	rec := do(t, f.h, "manager", http.MethodPost, hintsPath, `{"lang":"de","apply":[{"role":"imkerei-drucken","rights":["imkerei.nachweise.drucken"]}]}`)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if r, err := f.svc.GetRole(f.ctx, "imkerei-drucken"); err != nil || r.Name != "Nachweise drucken" {
		t.Fatalf("%+v %v", r, err)
	}
}

// An update between showing the suggestions and taking them over: the
// rights the page showed no longer match the installed manifest, so
// nothing is written until the page sends what it shows now.
func TestRoleHintsUpdatedBetweenPreviewAndApply(t *testing.T) {
	f := newHintFixture(t)
	seen := f.hints("admin")["imkerei-drucken"].Rights
	updated, err := manifest.Parse([]byte(strings.Replace(hintManifest,
		`"rights": ["imkerei.nachweise.drucken"]}`, `"rights": ["imkerei.nachweise.drucken", "imkerei.staende.schreiben"]}`, 1)))
	f.must(err)
	f.m = updated
	beforeRoles, beforeCounts := f.state()
	n := len(f.entries())
	body := func(rights []string) string {
		b, err := json.Marshal(map[string]any{"lang": "de", "apply": []map[string]any{{"role": "imkerei-drucken", "rights": rights}}})
		f.must(err)
		return string(b)
	}
	rec := do(t, f.h, "admin", http.MethodPost, hintsPath, body(seen))
	if rec.Code != http.StatusConflict || errorCode(t, rec) != "changed" {
		t.Fatalf("%d %s, want 409 changed", rec.Code, rec.Body)
	}
	afterRoles, afterCounts := f.state()
	if !reflect.DeepEqual(afterRoles, beforeRoles) || !reflect.DeepEqual(afterCounts, beforeCounts) || len(f.entries()) != n {
		t.Fatalf("changed: %+v -> %+v", beforeRoles, afterRoles)
	}
	// Shown anew, in another order: taken over.
	rec = do(t, f.h, "admin", http.MethodPost, hintsPath, body([]string{string(rSchreiben), string(rDrucken)}))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	r, err := f.svc.GetRole(f.ctx, "imkerei-drucken")
	f.must(err)
	if !slices.Equal(r.Rights, []access.Right{rDrucken, rSchreiben}) {
		t.Fatalf("rights %v", r.Rights)
	}
}

// A suggested role that lacks a prerequisite the catalog knows (here: the
// installed manifest suggests imkerei-drucken without staende.lesen) shows
// the prerequisite in missing, and taking it over adds it, so the role
// gets no new gap and the roles service takes it.
func TestRoleHintsAddRequirements(t *testing.T) {
	f := newHintFixture(t)
	withReqs := *f.m
	withReqs.Provides.RoleHints = nil
	withReqs.Provides.RightRequires = map[string][]string{string(rSchreiben): {string(rLesen)}, string(rDrucken): {string(rLesen)}}
	cat, err := roles.NewCatalog(&withReqs)
	f.must(err)
	f.must(f.svc.SetCatalog(cat))
	root := audit.Actor{Type: audit.ActorUser, ID: acct("a")}
	if _, err := f.svc.CreateRole(f.ctx, root, "imkerei-drucken", "Drucken", nil); err != nil {
		t.Fatal(err)
	}

	h := f.hints("admin")["imkerei-drucken"]
	if h.State != HintExtend || !slices.Equal(h.Missing, []string{string(rDrucken), string(rLesen)}) || !h.Allowed {
		t.Fatalf("imkerei-drucken: %+v", h)
	}
	rec := do(t, f.h, "admin", http.MethodPost, hintsPath,
		`{"lang":"de","apply":[{"role":"imkerei-drucken","rights":["imkerei.nachweise.drucken"],"from_name":"Drucken","from_rights":[]}]}`)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	role, err := f.svc.GetRole(f.ctx, "imkerei-drucken")
	f.must(err)
	if !slices.Equal(role.Rights, []access.Right{rDrucken, rLesen}) {
		t.Fatalf("extended %+v", role)
	}
	if h := f.hints("admin")["imkerei-drucken"]; h.State != HintPresent || len(h.Missing) != 0 {
		t.Fatalf("after taking over: %+v", h)
	}
}
