package roles

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/manifest"
)

// module loads the real manifest of the module id.
func module(t testing.TB, id string) *manifest.Manifest {
	t.Helper()
	m, err := manifest.Load(filepath.Join("..", "..", "..", "modules", id, "module.json"))
	if err != nil {
		t.Fatalf("load %s manifest: %v", id, err)
	}
	return m
}

// financeCatalog is the catalog with finanzen, beitraege and spenden.
func financeCatalog(t testing.TB) Catalog {
	t.Helper()
	cat, err := NewCatalog(module(t, "finanzen"), module(t, "beitraege"), module(t, "spenden"))
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

// notInTemplates are rights no template may give: technical rights and
// rights to especially protected data stay with admin or roles of their
// own.
var notInTemplates = []access.Right{
	access.ClubWrite, access.SystemRead, access.ModulesManage, access.PrivacyManage, access.AIManage,
	access.TerminalUse, access.MCPUse, access.TransportApply, access.GuestsInvite, access.MembersBirthdate,
}

func TestTemplates(t *testing.T) {
	cat, err := NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, tpl := range Templates() {
		t.Run(tpl.ID, func(t *testing.T) {
			fields := map[string]string{}
			checkRoleID(fields, tpl.ID)
			if len(fields) > 0 || tpl.ID == AdminRole || seen[tpl.ID] {
				t.Fatalf("ID %q: invalid, admin or twice (%v)", tpl.ID, fields)
			}
			seen[tpl.ID] = true
			if !slices.Equal(cat.WithRequirements(tpl.Core), normRights(tpl.Core)) {
				t.Errorf("core rights %v lack a prerequisite", tpl.Core)
			}
			for _, r := range tpl.Core {
				if !cat.Has(r) {
					t.Errorf("%s is no core right", r)
				}
				if access.Explicit(r) || slices.Contains(notInTemplates, r) {
					t.Errorf("%s must not be in a template", r)
				}
				if tpl.Scoped && !access.Scopable(r) {
					t.Errorf("%s is not scopable, but the template is", r)
				}
			}
		})
	}
	ts := Templates()
	ts[0].Core[0] = "changed"
	ts[0].ID = "changed"
	if Templates()[0].ID == "changed" || Templates()[0].Core[0] == "changed" {
		t.Error("Templates returns shared data")
	}
}

// The suggested roles of every manifest meet the template of the same ID:
// the module IDs of the hints the templates rely on exist.
func TestTemplatesMatchModuleHints(t *testing.T) {
	hinted := map[string]bool{}
	for _, id := range []string{"finanzen", "beitraege", "spenden"} {
		for _, h := range module(t, id).Provides.RoleHints {
			hinted[h.Role] = true
		}
	}
	for _, tpl := range Templates() {
		if len(tpl.Core) == 0 && !hinted[tpl.ID] {
			t.Errorf("template %s has no core right and no module suggests it", tpl.ID)
		}
	}
}

func TestHintRights(t *testing.T) {
	cat := financeCatalog(t)
	for _, tc := range []struct {
		role string
		want []access.Right
	}{
		{"kassenwart", []access.Right{
			"beitraege.einrichten", "beitraege.einziehen", "beitraege.lesen", "beitraege.verwalten",
			"finanzen.abschliessen", "finanzen.buchen", "finanzen.einrichten", "finanzen.lesen",
			"spenden.bestaetigen", "spenden.einrichten", "spenden.lesen", "spenden.verwalten",
		}},
		{"vorstand", []access.Right{"beitraege.lesen", "finanzen.bestaetigen", "finanzen.lesen", "spenden.einrichten", "spenden.lesen"}},
		{"abteilungskassierer", []access.Right{"finanzen.teilkasse"}},
		// A hint of one module only.
		{"beitraege-lesen", []access.Right{"beitraege.lesen"}},
		{"schriftfuehrung", []access.Right{}},
		{"unknown", []access.Right{}},
	} {
		t.Run(tc.role, func(t *testing.T) {
			got := cat.HintRights(tc.role)
			if !slices.Equal(got, tc.want) && !(len(got) == 0 && len(tc.want) == 0) {
				t.Fatalf("HintRights(%s) = %v, want %v", tc.role, got, tc.want)
			}
			if got == nil {
				t.Fatal("HintRights returns nil")
			}
		})
	}
	if got := financeCatalog(t).HintRights("kassenwart"); len(got) != 12 {
		t.Fatalf("kassenwart has %d hint rights, want 12", len(got))
	}
	core, _ := NewCatalog()
	if got := core.HintRights("kassenwart"); len(got) != 0 {
		t.Fatalf("core catalog: HintRights = %v, want none", got)
	}
}

// Every right a module provides has a name in de and en: the UI shows
// rights in plain words, never by their ID.
func TestModuleRightsHaveNames(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "..", "..", "modules", "*", "module.json"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no manifests: %v", err)
	}
	for _, p := range paths {
		m, err := manifest.Load(p)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		for _, r := range m.Provides.Rights {
			for _, lang := range []string{"de", "en"} {
				if strings.TrimSpace(m.Provides.RightNames[r][lang]) == "" {
					t.Errorf("%s: right %s has no name in %s (provides.right_names)", m.ID, r, lang)
				}
			}
		}
	}
}

// newTemplateAPI serves the template API with the real authorizer over
// cat: "root" is admin, "rw" holds a role with only core.roles.read and
// core.roles.write, "reader" only core.roles.read.
func newTemplateAPI(t *testing.T, cat Catalog) *apiTest {
	t.Helper()
	f := newFixture(t)
	f.must(f.svc.SetCatalog(cat))
	f.must(f.svc.Assign(f.ctx, acct("root"), AdminRole))
	f.account(acct("rw"))
	f.create("rollenwart", access.RolesRead, access.RolesWrite)
	f.must(f.svc.AssignAs(f.ctx, root, acct("rw"), "rollenwart"))
	f.create("rollenleser", access.RolesRead)
	f.must(f.svc.AssignAs(f.ctx, root, acct("reader"), "rollenleser"))
	h, err := NewTemplatesHandler(f.svc, NewAuthorizer(fakeIdentifier{}, f.svc))
	if err != nil {
		t.Fatal(err)
	}
	return &apiTest{fixture: f, h: h}
}

func (a *apiTest) templates(principal string) map[string]templateJSON {
	a.t.Helper()
	rec := a.do(principal, "GET", TemplatesPrefix, "")
	if rec.Code != http.StatusOK {
		a.t.Fatalf("GET templates = %d %s", rec.Code, rec.Body)
	}
	body := decodeBody[struct {
		Templates []templateJSON `json:"templates"`
	}](a.t, rec)
	out := map[string]templateJSON{}
	ids := []string{}
	for _, tpl := range body.Templates {
		out[tpl.ID] = tpl
		ids = append(ids, tpl.ID)
	}
	want := []string{}
	for _, tpl := range Templates() {
		want = append(want, tpl.ID)
	}
	if !slices.Equal(ids, want) {
		a.t.Fatalf("templates %v, want %v", ids, want)
	}
	return out
}

func jsonBody(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAPITemplateCreatesKassenwart(t *testing.T) {
	a := newTemplateAPI(t, financeCatalog(t))
	kw := a.templates(acct("root"))["kassenwart"]
	if kw.State != TemplateCreate || !kw.Allowed || kw.Reason != "" || len(kw.Rights) != 12 || !slices.Equal(kw.Missing, kw.Rights) || kw.Scoped {
		t.Fatalf("kassenwart = %+v", kw)
	}
	n := len(a.entries())
	rec := a.do(acct("root"), "POST", TemplatesPrefix+"/kassenwart", jsonBody(t, map[string]any{"name": " Kassenwart ", "rights": kw.Rights}))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("POST = %d %s", rec.Code, rec.Body)
	}
	role, err := a.svc.GetRole(a.ctx, "kassenwart")
	if err != nil {
		t.Fatal(err)
	}
	if role.Name != "Kassenwart" || !slices.Equal(rightStrings(role.Rights), kw.Rights) {
		t.Fatalf("role = %+v", role)
	}
	entries := a.entries()[n:]
	if len(entries) != 13 {
		t.Fatalf("%d audit entries, want create and 12 grants:\n%s", len(entries), fmtEntries(entries))
	}
	for _, e := range entries {
		if e.Details["source"] != SourceCoreTemplate || e.Target.ID != "kassenwart" {
			t.Fatalf("entry without source %s:\n%s", SourceCoreTemplate, fmtEntries(entries))
		}
	}
	if got := a.templates(acct("root"))["kassenwart"]; got.State != TemplatePresent || len(got.Missing) != 0 || got.RoleName != "Kassenwart" {
		t.Fatalf("after create: %+v", got)
	}
	// Creating once more: the role exists now.
	rec = a.do(acct("root"), "POST", TemplatesPrefix+"/kassenwart", jsonBody(t, map[string]any{"name": "Kasse", "rights": kw.Rights}))
	a.wantError(rec, http.StatusConflict, "changed", nil)
}

func TestAPITemplateEscalation(t *testing.T) {
	a := newTemplateAPI(t, financeCatalog(t))
	tpls := a.templates(acct("rw"))
	kw := tpls["kassenwart"]
	if kw.Allowed || kw.Reason != TemplateReasonEscalation {
		t.Fatalf("kassenwart for rw = %+v, want escalation", kw)
	}
	before, _ := a.snapshot()
	n := len(a.entries())
	rec := a.do(acct("rw"), "POST", TemplatesPrefix+"/kassenwart", jsonBody(t, map[string]any{"name": "Kassenwart", "rights": kw.Rights}))
	a.wantError(rec, http.StatusForbidden, "forbidden", nil)
	after, _ := a.snapshot()
	if len(after) != len(before) || len(a.entries()) != n {
		t.Fatal("a refused template changed something")
	}
}

func TestAPITemplateNeverAdmin(t *testing.T) {
	a := newTemplateAPI(t, financeCatalog(t))
	for _, id := range []string{AdminRole, "unknown", "rights"} {
		rec := a.do(acct("root"), "POST", TemplatesPrefix+"/"+id, `{"name":"X","rights":[]}`)
		a.wantError(rec, http.StatusNotFound, "not_found", nil)
	}
	for _, tpl := range Templates() {
		if tpl.ID == AdminRole {
			t.Fatal("a template is admin")
		}
	}
	// Even a change built from a template cannot touch admin: the
	// ApplyDefinitions way refuses built-in roles.
	cat := financeCatalog(t)
	err := a.svc.ApplyDefinitionsFrom(a.ctx, root, Origin{Source: SourceCoreTemplate}, []Change{{
		ID: AdminRole, Name: "Administration", Rights: cat.HintRights("kassenwart"), FromName: "Administration", FromRights: []access.Right{},
	}})
	if err == nil {
		t.Fatal("ApplyDefinitions changed admin")
	}
	admin, _ := a.svc.GetRole(a.ctx, AdminRole)
	if len(admin.Rights) != 0 {
		t.Fatalf("admin = %+v", admin)
	}
}

func TestAPITemplateExtendsVorstand(t *testing.T) {
	a := newTemplateAPI(t, financeCatalog(t))
	// As taken over from the suggested role of finanzen.
	a.must(a.svc.ApplyDefinitionsFrom(a.ctx, root, Origin{Source: SourceModuleHint, Module: "finanzen"}, []Change{{
		ID: "vorstand", Create: true, Name: "Vorstand", Rights: []access.Right{"finanzen.bestaetigen", "finanzen.lesen"},
	}}))
	a.must(a.svc.AssignAs(a.ctx, root, acct("p1"), "vorstand"))
	v := a.templates(acct("root"))["vorstand"]
	if v.State != TemplateExtend || !v.Allowed || v.Holders != 1 || v.RoleName != "Vorstand" ||
		!slices.Equal(v.RoleRights, []string{"finanzen.bestaetigen", "finanzen.lesen"}) {
		t.Fatalf("vorstand = %+v", v)
	}
	if !slices.Contains(v.Missing, string(access.MembersWrite)) || slices.Contains(v.Missing, "finanzen.lesen") || len(v.Missing) != len(v.Rights)-2 {
		t.Fatalf("missing = %v", v.Missing)
	}
	// Stale from_rights: the role changed meanwhile.
	rec := a.do(acct("root"), "POST", TemplatesPrefix+"/vorstand", jsonBody(t, map[string]any{
		"rights": v.Rights, "from_name": v.RoleName, "from_rights": []string{"finanzen.lesen"},
	}))
	a.wantError(rec, http.StatusConflict, "changed", nil)
	// Rights other than those of the template now.
	rec = a.do(acct("root"), "POST", TemplatesPrefix+"/vorstand", jsonBody(t, map[string]any{
		"rights": v.Rights[1:], "from_name": v.RoleName, "from_rights": v.RoleRights,
	}))
	a.wantError(rec, http.StatusConflict, "changed", nil)
	n := len(a.entries())
	rec = a.do(acct("root"), "POST", TemplatesPrefix+"/vorstand", jsonBody(t, map[string]any{
		"rights": v.Rights, "from_name": v.RoleName, "from_rights": v.RoleRights,
	}))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("POST = %d %s", rec.Code, rec.Body)
	}
	role, _ := a.svc.GetRole(a.ctx, "vorstand")
	if role.Name != "Vorstand" || !slices.Equal(rightStrings(role.Rights), v.Rights) {
		t.Fatalf("role = %+v, want rights %v", role, v.Rights)
	}
	if got := len(a.entries()) - n; got != len(v.Missing) {
		t.Fatalf("%d audit entries, want one grant per missing right (%d)", got, len(v.Missing))
	}
	if got := a.templates(acct("root"))["vorstand"]; got.State != TemplatePresent {
		t.Fatalf("after extend: %+v", got)
	}
}

// Completing a role bound to a rule group with a sensitive right asks for
// the reach (409 confirmation_required with reach and rights) and changes
// nothing until confirm_reach names it, as PUT /roles/{id}/rights.
func TestAPITemplateExtendConfirmsReach(t *testing.T) {
	a := newTemplateAPI(t, financeCatalog(t))
	a.svc.SetGroupRoles(testResolver{})
	a.exec(`INSERT INTO departments (id, key, parent_id, name, created_at, updated_at) VALUES (?, 'fb', NULL, 'Fußball', ?, ?)`, depFB, stamp, stamp)
	a.exec(`INSERT INTO groups (id, key, name, kind, created_at, updated_at) VALUES (?, 'fb', 'Fußball', 'rule', ?, ?)`, ruleGroup, stamp, stamp)
	a.exec(`INSERT INTO group_rules (group_id, position, department_id, subtree) VALUES (?, 0, ?, 0)`, ruleGroup, depFB)
	const member = "00000000-0000-4000-8000-0000000000a1"
	a.exec(`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at) VALUES (?, 'Erika', 'Muster', '2020-01-01', ?, ?)`, member, stamp, stamp)
	a.exec(`UPDATE accounts SET member_id = ? WHERE id = ?`, member, acct("p1"))
	a.exec(`INSERT INTO department_memberships (id, member_id, department_id, started_on, created_at, updated_at) VALUES ('00000000-0000-4000-8000-0000000000c1', ?, ?, '2026-01-01', ?, ?)`, member, depFB, stamp, stamp)
	a.create("vorstand", access.MembersRead)
	a.bindConfirmed("vorstand", ruleGroup)

	v := a.templates(acct("root"))["vorstand"]
	if v.State != TemplateExtend || !v.Allowed {
		t.Fatalf("vorstand = %+v", v)
	}
	before, _ := a.svc.GetRole(a.ctx, "vorstand")
	n := len(a.entries())
	extend := func(reach *int) *httptest.ResponseRecorder {
		body := map[string]any{"rights": v.Rights, "from_name": v.RoleName, "from_rights": v.RoleRights}
		if reach != nil {
			body["confirm_reach"] = *reach
		}
		return a.do(acct("root"), "POST", TemplatesPrefix+"/vorstand", jsonBody(t, body))
	}
	wantReach := func(rec *httptest.ResponseRecorder) {
		t.Helper()
		if rec.Code != http.StatusConflict {
			t.Fatalf("status = %d %s, want 409", rec.Code, rec.Body)
		}
		got := decodeBody[struct {
			Error  string   `json:"error"`
			Reach  *int     `json:"reach"`
			Rights []string `json:"rights"`
		}](t, rec)
		want := []string{string(access.AccountsInvite), string(access.AccountsManage), string(access.AccountsRead), string(access.RolesWrite)}
		if got.Error != CodeConfirmationRequired || got.Reach == nil || *got.Reach != 1 || !slices.Equal(got.Rights, want) {
			t.Fatalf("body = %s, want confirmation_required for 1 with %v", rec.Body, want)
		}
		role, _ := a.svc.GetRole(a.ctx, "vorstand")
		if !slices.Equal(role.Rights, before.Rights) || len(a.entries()) != n {
			t.Fatalf("changed without confirmation: %v", role.Rights)
		}
	}
	wantReach(extend(nil))
	wrong := 5
	wantReach(extend(&wrong))
	one := 1
	if rec := extend(&one); rec.Code != http.StatusNoContent {
		t.Fatalf("confirmed POST = %d %s", rec.Code, rec.Body)
	}
	if got := a.templates(acct("root"))["vorstand"]; got.State != TemplatePresent {
		t.Fatalf("after confirmed extend: %+v", got)
	}
}

// The "Can:" lists of the templates speak the new words (W1a): no right in
// them reads "Rolle", and no core right "Konto" (a module may mean a bank
// account), in de or en.
func TestTemplateSentencesUseNewWords(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "..", "..", "modules", "*", "module.json"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no manifests: %v", err)
	}
	var ms []*manifest.Manifest
	names := map[access.Right]map[string]string{}
	for _, p := range paths {
		m, err := manifest.Load(p)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		ms = append(ms, m)
		for r, n := range m.Provides.RightNames {
			names[access.Right(r)] = n
		}
	}
	cat, err := NewCatalog(ms...)
	if err != nil {
		t.Fatal(err)
	}
	forbidden := regexp.MustCompile(`(?i)rolle`)
	forbiddenCore := regexp.MustCompile(`(?i)rolle|\bKont(o|os|en)\b`)
	for _, lang := range []string{"de", "en"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "app", "src", "locales", lang+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var loc struct {
			Rights struct {
				Sentence map[string]string `json:"sentence"`
			} `json:"rights"`
			Roles struct {
				RightShort map[string]string `json:"rightShort"`
			} `json:"roles"`
		}
		if err := json.Unmarshal(raw, &loc); err != nil {
			t.Fatalf("%s.json: %v", lang, err)
		}
		for _, tpl := range Templates() {
			for _, r := range cat.TemplateRights(tpl) {
				// As web/app/src/lib/right-sentences.ts: a sentence of its own, then the short title.
				text, words := names[r][lang], forbidden
				if strings.HasPrefix(string(r), "core.") {
					words = forbiddenCore
					key := strings.ReplaceAll(string(r), ".", "_")
					if text = loc.Rights.Sentence[key]; text == "" {
						text = loc.Roles.RightShort[key]
					}
				}
				if text == "" {
					t.Errorf("%s: %s in %s has no sentence", lang, r, tpl.ID)
				} else if words.MatchString(text) {
					t.Errorf("%s: %s in %s reads %q", lang, r, tpl.ID, text)
				}
			}
		}
	}
}

func TestAPITemplatesWithoutFinanceModules(t *testing.T) {
	core, err := NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	a := newTemplateAPI(t, core)
	tpls := a.templates(acct("root"))
	for _, id := range []string{"kassenwart", "abteilungskassierer", "kassenpruefer"} {
		tpl := tpls[id]
		if tpl.Allowed || tpl.Reason != TemplateReasonEmpty || len(tpl.Rights) != 0 || tpl.State != TemplateCreate {
			t.Errorf("%s = %+v, want empty", id, tpl)
		}
		rec := a.do(acct("root"), "POST", TemplatesPrefix+"/"+id, `{"name":"X","rights":[]}`)
		a.wantError(rec, http.StatusConflict, TemplateReasonEmpty, nil)
	}
	if l := tpls["abteilungsleitung"]; !l.Scoped || !l.Allowed ||
		!slices.Equal(l.Rights, []string{string(access.MailBroadcast), string(access.MembersRead), string(access.MembersWrite)}) {
		t.Fatalf("abteilungsleitung = %+v", l)
	}
}

func TestAPITemplatesAuthorization(t *testing.T) {
	a := newTemplateAPI(t, financeCatalog(t))
	a.wantError(a.do("", "GET", TemplatesPrefix, ""), http.StatusUnauthorized, "unauthenticated", nil)
	a.wantMissing(a.do(acct("p1"), "GET", TemplatesPrefix, ""), access.RolesRead)
	a.wantMissing(a.do(acct("reader"), "POST", TemplatesPrefix+"/schriftfuehrung", `{}`), access.RolesWrite)
	rec := a.doStale(acct("root"), "POST", TemplatesPrefix+"/schriftfuehrung", `{"name":"S","rights":[]}`)
	a.wantError(rec, http.StatusForbidden, "reauth_required", nil)
	if rec := a.do(acct("root"), "GET", TemplatesPrefix, ""); rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("answer may be cached")
	}
}

func TestAPITemplateBadBodies(t *testing.T) {
	a := newTemplateAPI(t, financeCatalog(t))
	rights := jsonBody(t, a.templates(acct("root"))["schriftfuehrung"].Rights)
	for name, body := range map[string]string{
		"no rights":              `{"name":"S"}`,
		"no name":                `{"rights":` + rights + `}`,
		"name when extending":    `{"name":"S","rights":` + rights + `,"from_name":"S","from_rights":[]}`,
		"only from_name":         `{"rights":` + rights + `,"from_name":"S"}`,
		"unknown field":          `{"name":"S","rights":` + rights + `,"id":"x"}`,
		"two objects":            `{"name":"S","rights":` + rights + `}{}`,
		"from_rights is string":  `{"rights":` + rights + `,"from_name":"S","from_rights":"x"}`,
		"confirm_reach creating": `{"name":"S","rights":` + rights + `,"confirm_reach":1}`,
	} {
		t.Run(name, func(t *testing.T) {
			a.wantError(a.do(acct("root"), "POST", TemplatesPrefix+"/schriftfuehrung", body), http.StatusBadRequest, "invalid_body", nil)
		})
	}
	rec := a.do(acct("root"), "POST", TemplatesPrefix+"/schriftfuehrung", `{"name":"","rights":`+rights+`}`)
	a.wantError(rec, http.StatusBadRequest, "invalid", map[string]string{"name": CodeRequired})
	req := httptest.NewRequest("POST", TemplatesPrefix+"/schriftfuehrung", strings.NewReader(`{"name":"S","rights":`+rights+`}`))
	req.Header.Set("X-Test-Principal", acct("root"))
	req.Header.Set("Content-Type", "text/plain")
	rec = httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	a.wantError(rec, http.StatusUnsupportedMediaType, "unsupported_media_type", nil)
}

func TestNewTemplatesHandlerChecksArguments(t *testing.T) {
	f := newFixture(t)
	if h, err := NewTemplatesHandler(f.svc, nil); err == nil || h != nil {
		t.Fatalf("NewTemplatesHandler(svc, nil) = %v, %v; want error", h, err)
	}
	if h, err := NewTemplatesHandler(nil, access.DenyAll{}); err == nil || h != nil {
		t.Fatalf("NewTemplatesHandler(nil, DenyAll) = %v, %v; want error", h, err)
	}
}
