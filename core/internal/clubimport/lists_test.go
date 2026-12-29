package clubimport

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/departments"
	"vereinos.org/vereinos/core/internal/importgate"
	"vereinos.org/vereinos/core/internal/manifest"
	"vereinos.org/vereinos/core/internal/members"
	"vereinos.org/vereinos/core/internal/modcall"
	"vereinos.org/vereinos/sdk/vosconform"
)

const (
	care      = access.Right("hunde.pflegen")
	lists     = Prefix + "/lists"
	dogsPath  = lists + "/hunde/dogs"
	stockPath = lists + "/hunde/stock"
	upstream  = "http://127.0.0.1:1"
	// dogsMapping maps number and name of the holder.
	dogsMapping = `{"chip":"Chip","holder.number":"Nr","holder.name":"Halter","born":"Geboren"}`
	secretText  = "Nachricht des Moduls"
)

func label(s string) map[string]string { return map[string]string{"de": s, "en": s + " (en)"} }

func dogsKind() manifest.ImportKind {
	limit := 10
	return manifest.ImportKind{Kind: "dogs", Name: label("Hunde"), Description: label("Alle Hunde"), Right: string(care), Unique: []string{"chip"},
		After: []string{"stock"}, Fields: []manifest.ImportField{
			{Key: "chip", Name: label("Chip"), Type: manifest.ImportText, Required: true, MaxLength: &limit, Headers: []string{"Chipnummer"}},
			{Key: "holder", Name: label("Halter"), Type: manifest.ImportMember, Required: true, Headers: []string{"Besitzer"}, NumberHeaders: []string{"Mitgliedsnummer"}},
			{Key: "born", Name: label("Geboren"), Type: manifest.ImportDate},
			{Key: "note", Name: label("Notiz"), Type: manifest.ImportText},
		}}
}

func stockKind() manifest.ImportKind {
	return manifest.ImportKind{Kind: "stock", Name: label("Lager"), Right: string(care), Unique: []string{"name"}, Fields: []manifest.ImportField{
		{Key: "name", Name: label("Name"), Type: manifest.ImportText, Required: true},
		{Key: "place", Name: label("Ort"), Type: manifest.ImportText},
	}}
}

// fakeRights reads the rights from testAuth; scopes holds where an account
// may read members instead of everywhere.
type fakeRights struct {
	testAuth
	scopes map[string]access.Scope
}

func (r *fakeRights) HasRightTx(ctx context.Context, _ *sql.Tx, id string, right access.Right) (bool, error) {
	return r.HasRight(ctx, id, right)
}

func (r *fakeRights) ScopeTx(ctx context.Context, _ *sql.Tx, id string, right access.Right) (access.Scope, error) {
	if sc, ok := r.scopes[id]; ok && right == access.MembersRead {
		return sc, nil
	}
	ok, err := r.HasRight(ctx, id, right)
	return access.Scope{All: ok}, err
}

func (r *fakeRights) Identify(req *http.Request) (access.Principal, error) {
	p, err := r.testAuth.Identify(req)
	p.Guest = p.ID == guest
	return p, err
}

const guest = "aaaaaaaa-0000-4000-8000-0000000000aa"

// fakeModule keeps entries by their first cell, like a module that keeps
// the contract: a state is good for one save.
type fakeModule struct {
	checks, saves []modcall.ImportCall
	entries       map[string]bool
	states        map[string]bool
	// check and save replace the answer; during runs while a save does.
	check  func(vosconform.ImportRequest) (*vosconform.ImportCheckAnswer, error)
	save   func(context.Context, vosconform.ImportRequest) modcall.ImportSaveResult
	during func()
}

func (m *fakeModule) ImportCheck(_ context.Context, c modcall.ImportCall) (*vosconform.ImportCheckAnswer, error) {
	m.checks = append(m.checks, c)
	if m.check != nil {
		return m.check(c.Request)
	}
	a := &vosconform.ImportCheckAnswer{Existing: []int{}}
	for _, r := range c.Request.Rows {
		if m.entries[*r.Cells[0]] {
			a.Existing = append(a.Existing, r.Row)
		} else {
			a.New++
		}
	}
	state := fmt.Sprintf("state-0123456789-%d", len(m.checks))
	m.states[state], a.State = true, &state
	return a, nil
}

func (m *fakeModule) ImportSave(ctx context.Context, c modcall.ImportCall) modcall.ImportSaveResult {
	m.saves = append(m.saves, c)
	if m.during != nil {
		m.during()
	}
	if m.save != nil {
		return m.save(ctx, c.Request)
	}
	return m.store(c.Request)
}

func (m *fakeModule) store(r vosconform.ImportRequest) modcall.ImportSaveResult {
	if !m.states[r.State] {
		return modcall.ImportSaveResult{Outcome: modcall.ImportChanged}
	}
	delete(m.states, r.State)
	res := modcall.ImportSaveResult{Outcome: modcall.ImportSaved}
	for _, row := range r.Rows {
		if m.entries[*row.Cells[0]] {
			res.Existing++
			continue
		}
		m.entries[*row.Cells[0]] = true
		res.Created++
	}
	return res
}

func (m *fakeModule) calls() int { return len(m.checks) + len(m.saves) }

type fakeSubjects struct{}

func (fakeSubjects) Subject(module, account string) string {
	return "subject-" + module + "-" + account
}
func (fakeSubjects) MemberPseudonym(module, member string) string {
	return "pseudonym-" + module + "-" + member
}

type listEnv struct {
	*env
	rights   *fakeRights
	mod      *fakeModule
	unlocked int
	// from is where hunde comes from as the supervisor tells it; supErr
	// fails that.
	from   importgate.Source
	supErr error
	// kinds are the lists of the module hunde.
	kinds []manifest.ImportKind
}

// newListEnv is the module hunde with the lists dogs, with a consent, and
// stock. admin has its right, core.members.read and core.modules.manage,
// reader only core.members.read, other only the right of the lists.
func newListEnv(t *testing.T) *listEnv {
	t.Helper()
	e := &listEnv{env: newEnv(t), mod: &fakeModule{entries: map[string]bool{}, states: map[string]bool{}}, from: importgate.Source{Publisher: "acme", Origin: "publisher"}}
	e.auth.rights[admin] = append(e.auth.rights[admin], care, access.ModulesManage)
	e.auth.rights[other] = []access.Right{care}
	e.members.SetScopeFilter(func(ctx context.Context, q members.Querier, depts []string, day string) ([]string, error) {
		return departments.MembersInScope(ctx, q, depts, day)
	})
	e.rights = &fakeRights{testAuth: e.auth, scopes: map[string]access.Scope{}}
	e.start()
	e.exec(`INSERT INTO oidc_clients (id, manifest, redirect_uris, secret_sha256, created_at, updated_at)
		VALUES ('hunde', '{}', '["https://hunde.verein.example/callback"]', zeroblob(32), '2026-12-29T08:00:00Z', '2026-12-29T08:00:00Z')`)
	e.exec(`INSERT INTO module_ingress (module_id, upstream, created_at, updated_at) VALUES ('hunde', ?, '2026-12-29T08:00:00Z', '2026-12-29T08:00:00Z')`, upstream)
	e.setKinds(dogsKind(), stockKind())
	e.allow()
	return e
}

// start builds service and handler, like a start of the core.
func (e *listEnv) start() {
	e.t.Helper()
	locks, err := importgate.NewLocks(context.Background(), e.st, e.now)
	if err != nil {
		e.t.Fatal(err)
	}
	locks.OnEnd(func() { e.unlocked++ })
	opts := Options{Store: e.st, Members: e.members, Departments: e.depts, Now: func() time.Time { return e.now }, Logger: e.s.log,
		Lists: &ListOptions{Identifier: e.rights, Rights: e.rights, Caller: e.mod, Subjects: fakeSubjects{}, Audit: e.log, Locks: locks,
			Sources: func(context.Context) (map[string]importgate.Source, error) {
				return map[string]importgate.Source{"hunde": e.from}, e.supErr
			}}}
	if e.s, err = New(opts); err != nil {
		e.t.Fatal(err)
	}
	if e.h, err = NewHandler(e.s, e.auth); err != nil {
		e.t.Fatal(err)
	}
}

func (e *listEnv) exec(q string, args ...any) {
	e.t.Helper()
	if _, err := e.st.DB().Exec(q, args...); err != nil {
		e.t.Fatal(err)
	}
}

func (e *listEnv) count(table string) (n int) {
	e.t.Helper()
	if err := e.st.DB().QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *listEnv) setKinds(kinds ...manifest.ImportKind) {
	e.t.Helper()
	e.kinds = kinds
	raw, err := json.Marshal(map[string]any{"id": "hunde", "contract": 3, "version": "2026.11.0", "name": label("Rettungshunde"), "image": "ghcr.io/vereinos/vereinos-hunde",
		"ingress": map[string]any{"port": 3000, "path": "/"}, "permissions": []string{}, "database": "sqlite", "egress": false,
		"resources": map[string]any{"memory_mb": 64, "cpu": 0.5},
		"provides":  map[string]any{"rights": []string{string(care), "hunde.lesen"}, "imports": kinds}})
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := manifest.Parse(raw); err != nil {
		e.t.Fatal(err)
	}
	e.exec(`UPDATE oidc_clients SET manifest = ? WHERE id = 'hunde'`, string(raw))
}

// allow gives the consent for dogs as it is now.
func (e *listEnv) allow() {
	e.t.Helper()
	if err := e.st.Tx(context.Background(), func(tx *sql.Tx) error {
		return importgate.AllowTx(context.Background(), tx, e.log, by, importgate.Consent{Module: "hunde", Kind: "dogs", Publisher: "acme", Origin: "publisher",
			ShownSHA256: importgate.ShownSHA256(e.kinds[0]), GrantedAt: "2026-12-29T09:00:00Z", GrantedBy: admin})
	}); err != nil {
		e.t.Fatal(err)
	}
}

func (e *listEnv) revoke() {
	e.t.Helper()
	if err := e.st.Tx(context.Background(), func(tx *sql.Tx) error {
		return importgate.RevokeTx(context.Background(), tx, e.log, by, importgate.ReasonWithdrawn, `module_id = 'hunde'`)
	}); err != nil {
		e.t.Fatal(err)
	}
}

// upload posts a CSV as account.
func (e *listEnv) upload(account string, fresh bool, path string, f form) *httptest.ResponseRecorder {
	e.t.Helper()
	body, ct := f.body(e.t)
	return e.send(account, fresh, "POST", path, body, ct)
}

// check is the preview of csv as admin.
func (e *listEnv) check(path, mapping, csv string) ListPreview {
	e.t.Helper()
	rec := e.post(path+"/preview", form{file: csv, mapping: mapping})
	if rec.Code != http.StatusOK {
		e.t.Fatalf("preview: %d %s", rec.Code, rec.Body)
	}
	var p ListPreview
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		e.t.Fatal(err)
	}
	return p
}

func saveForm(p ListPreview, mapping, csv string) form {
	return form{file: csv, mapping: mapping, digest: p.Digest, extra: map[string]string{"state": p.State}}
}

func listErrors(list []ListError) string {
	var out []string
	for _, e := range list {
		out = append(out, strings.TrimSpace(fmt.Sprintf("%d %s %s", e.Line, e.Field, e.Code)))
	}
	return strings.Join(out, ", ")
}

func (e *listEnv) wantStatus(rec *httptest.ResponseRecorder, status int, code string) {
	e.t.Helper()
	if rec.Code != status || errorCode(e.t, rec) != code {
		e.t.Fatalf("%d %s, want %d %q", rec.Code, rec.Body, status, code)
	}
}

// erika is a member with the number A-1.
func (e *listEnv) erika() members.Member {
	e.t.Helper()
	e.enable(FieldMemberNumber)
	return e.addWith("Erika", "Muster", "2020-01-01", map[string]string{FieldMemberNumber: "A-1"})
}

const erikaCSV = "Chip;Nr;Halter;Geboren;Geheim\n111;A-1;Erika Muster;03.02.2021;Tierarztnotiz\n"

// Criterion 1: without a consent, after it was taken back, for a changed
// list and with an unreadable consent the module gets no request, neither
// for the preview nor for the save; the module of newListEnv without
// consent is as one installed before migration 0059.
func TestListWithoutConsentSendsNothing(t *testing.T) {
	for _, tc := range []struct {
		name   string
		spoil  func(e *listEnv)
		status int
		code   string
	}{
		{"never given", func(e *listEnv) { e.exec(`DELETE FROM module_import_consents`) }, http.StatusConflict, "consent_missing"},
		{"taken back", func(e *listEnv) { e.revoke() }, http.StatusConflict, "consent_missing"},
		{"changed list", func(e *listEnv) {
			k := dogsKind()
			k.Fields[0].Name = label("Nummer")
			e.setKinds(k, stockKind())
		}, http.StatusConflict, "consent_missing"},
		{"other publisher", func(e *listEnv) { e.from.Publisher = "other" }, http.StatusConflict, "consent_missing"},
		{"other origin", func(e *listEnv) { e.from.Origin = "manual" }, http.StatusConflict, "consent_missing"},
		{"unknown publisher", func(e *listEnv) { e.supErr = errors.New("down") }, http.StatusConflict, "consent_missing"},
		{"unreadable", func(e *listEnv) { e.exec(`DROP TABLE module_import_consents`) }, http.StatusInternalServerError, "internal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newListEnv(t)
			e.erika()
			p := e.check(dogsPath, dogsMapping, erikaCSV)
			if p.Digest == "" || len(e.mod.checks) != 1 {
				t.Fatalf("preview with consent: %+v", p)
			}
			tc.spoil(e)
			e.wantStatus(e.post(dogsPath+"/preview", form{file: erikaCSV}), tc.status, tc.code)
			e.wantStatus(e.post(dogsPath+"/preview", form{file: erikaCSV, mapping: dogsMapping}), tc.status, tc.code)
			e.wantStatus(e.post(dogsPath, saveForm(p, dogsMapping, erikaCSV)), tc.status, tc.code)
			if e.mod.calls() != 1 {
				t.Fatalf("the module got %d requests, want only the first preview", e.mod.calls())
			}
			// The member field alone needs it: another list works on.
			if tc.name != "unreadable" {
				if p := e.check(stockPath, `{"name":"Chip"}`, erikaCSV); p.New != 1 {
					t.Fatalf("list without members: %+v", p)
				}
			}
		})
	}
}

// The checks of callModule itself: what the handler saw may be over by the
// time the request goes out.
func TestCallModuleChecksAgain(t *testing.T) {
	for _, tc := range []struct {
		name  string
		spoil func(e *listEnv, id string)
		want  error
	}{
		{"consent taken back", func(e *listEnv, _ string) { e.revoke() }, errConsentMissing},
		{"other publisher", func(e *listEnv, _ string) { e.from.Publisher = "other" }, errConsentMissing},
		{"other origin", func(e *listEnv, _ string) { e.from.Origin = "manual" }, errConsentMissing},
		{"unknown publisher", func(e *listEnv, _ string) { e.supErr = errors.New("down") }, errConsentMissing},
		{"unreadable consent", func(e *listEnv, _ string) { e.exec(`DROP TABLE module_import_consents`) }, nil},
		{"right of the list gone", func(e *listEnv, _ string) { e.auth.rights[admin] = []access.Right{access.MembersRead} }, access.ErrForbidden},
		{"core.members.read gone", func(e *listEnv, _ string) { e.auth.rights[admin] = []access.Right{care} }, access.ErrForbidden},
		{"account locked", func(e *listEnv, _ string) {
			e.exec(`UPDATE accounts SET disabled_at = '2026-12-29T09:00:00Z', disabled_reason = 'admin' WHERE id = ?`, admin)
		}, access.ErrUnauthenticated},
		{"module without route", func(e *listEnv, _ string) { e.exec(`DELETE FROM module_ingress`) }, errListChanged},
		{"help text changed", func(e *listEnv, _ string) {
			k := dogsKind()
			k.Description = label("Neu")
			e.setKinds(k, stockKind())
		}, errListChanged},
		{"member erased", func(e *listEnv, id string) { e.exec(`DELETE FROM members WHERE id = ?`, id) }, errListChanged},
		{"member left", func(e *listEnv, id string) {
			if _, err := e.members.Leave(context.Background(), by, id, year(-1)+"-01-01"); err != nil {
				e.t.Fatal(err)
			}
		}, errListChanged},
		{"other scope", func(e *listEnv, _ string) { e.rights.scopes[admin] = access.Scope{Departments: []string{"x"}} }, errListChanged},
		{"no audit entry", func(e *listEnv, _ string) {
			e.exec(`CREATE TRIGGER no_audit BEFORE INSERT ON audit_log BEGIN SELECT RAISE(ABORT, 'full'); END`)
		}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, save := range []bool{false, true} {
				if tc.name == "no audit entry" && !save {
					continue // a preview records nothing
				}
				e := newListEnv(t)
				m := e.erika()
				var a listAccess
				if err := e.st.ReadTx(t.Context(), func(tx *sql.Tx) (err error) {
					a, err = e.s.openList(t.Context(), tx, admin, "hunde", "dogs", e.from, true)
					return err
				}); err != nil {
					t.Fatal(err)
				}
				chip := "111"
				c := &listCheck{fields: a.Kind.Fields[:2], rows: []listRow{{line: 2, cells: []listCell{{text: &chip}, {member: m.ID}}}}}
				tc.spoil(e, m.ID)
				_, err := e.s.callModule(t.Context(), listCall{account: admin, access: a, check: c, save: save, state: "state-0123456789"})
				if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
					t.Fatalf("save %v: %v, want %v", save, err, tc.want)
				}
				if e.mod.calls() != 0 || e.count("module_import_saves") != 0 {
					t.Fatalf("save %v: %d requests, %d locks", save, e.mod.calls(), e.count("module_import_saves"))
				}
			}
		})
	}
}

// Criterion 2: one function calls the import endpoints and makes the
// pseudonyms for them.
func TestOneWayToModule(t *testing.T) {
	const pkg = "internal/clubimport/"
	// Callers of oidc.Provider.MemberPseudonym that have nothing to do with
	// an import: each has a permission or a duty of its own.
	others := []string{"internal/addressdir/", "internal/dataexport/", "internal/erasure/", "internal/modmail/", "internal/structdir/"}
	want := map[string]string{"ImportCheck": "callModule", "ImportSave": "callModule", "MemberPseudonym": "pseudonyms", "pseudonyms": "callModule"}
	found := map[string]int{}
	root := filepath.Join("..", "..")
	if err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			name := ""
			if f, ok := decl.(*ast.FuncDecl); ok {
				name = f.Name.Name
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok || want[sel.Sel.Name] == "" {
					return true
				}
				what := sel.Sel.Name
				if !strings.HasPrefix(rel, pkg) && (what == "pseudonyms" ||
					what == "MemberPseudonym" && slices.ContainsFunc(others, func(p string) bool { return strings.HasPrefix(rel, p) })) {
					return true
				}
				found[what]++
				if rel != pkg+"modulecall.go" || name != want[what] {
					t.Errorf("%s uses %s in %q; only %s in %smodulecall.go may", rel, what, name, want[what], pkg)
				}
				return true
			})
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for what := range want {
		if found[what] != 1 {
			t.Errorf("%s is used %d times, want once", what, found[what])
		}
	}
}

// Criterion 4: who may do what, checked before the file is read.
func TestListRights(t *testing.T) {
	e := newListEnv(t)
	e.erika()
	e.exec(`INSERT INTO accounts (id, display_name, created_at, kind) VALUES (?, 'Gast', '2026-01-01T00:00:00Z', 'guest')`, guest)
	e.auth.rights[guest] = e.auth.rights[admin]
	const locked = "aaaaaaaa-0000-4000-8000-0000000000bb"
	e.exec(`INSERT INTO accounts (id, display_name, created_at, disabled_at, disabled_reason) VALUES (?, 'Weg', '2026-01-01T00:00:00Z', '2026-01-02T00:00:00Z', 'admin')`, locked)
	e.auth.rights[locked] = e.auth.rights[admin]
	p := e.check(dogsPath, dogsMapping, erikaCSV)
	before := e.mod.calls()
	for _, tc := range []struct {
		name, account string
		fresh         bool
		path          string
		preview, save int
		code          string
		right         access.Right
	}{
		{"nobody", "", true, dogsPath, 401, 401, "unauthenticated", ""},
		{"no right of the list", reader, true, dogsPath, 403, 403, "forbidden", care},
		{"no core.members.read", other, true, dogsPath, 403, 403, "forbidden", access.MembersRead},
		{"guest", guest, true, dogsPath, 401, 401, "unauthenticated", ""},
		{"locked", locked, true, dogsPath, 401, 401, "unauthenticated", ""},
		{"not fresh", admin, false, dogsPath, 200, 403, "reauth_required", ""},
		{"unknown list", admin, true, lists + "/hunde/cats", 404, 404, "not_found", ""},
		{"unknown module", admin, true, lists + "/chat/dogs", 404, 404, "not_found", ""},
	} {
		// The body is no form: were it read first, the answer would be 415.
		for path, status := range map[string]int{tc.path + "/preview": tc.preview, tc.path: tc.save} {
			if status == 200 {
				if rec := e.upload(tc.account, tc.fresh, path, form{file: erikaCSV}); rec.Code != 200 {
					t.Errorf("%s: %s: %d %s", tc.name, path, rec.Code, rec.Body)
				}
				continue
			}
			rec := e.send(tc.account, tc.fresh, "POST", path, strings.NewReader("x"), "text/plain")
			if rec.Code != status || errorCode(t, rec) != tc.code || !strings.Contains(rec.Body.String(), string(tc.right)) {
				t.Errorf("%s: %s: %d %s, want %d %s %s", tc.name, path, rec.Code, rec.Body, status, tc.code, tc.right)
			}
		}
	}
	// A list without members needs neither core.members.read nor a consent.
	if rec := e.upload(other, true, stockPath+"/preview", form{file: erikaCSV, mapping: `{"name":"Chip"}`}); rec.Code != 200 {
		t.Errorf("list without members: %d %s", rec.Code, rec.Body)
	}
	if e.mod.calls() != before+1 {
		t.Fatalf("%d requests, want %d", e.mod.calls(), before+1)
	}
	// Taken away between preview and save.
	e.auth.rights[admin] = []access.Right{access.MembersRead, access.ModulesManage}
	e.wantStatus(e.post(dogsPath, saveForm(p, dogsMapping, erikaCSV)), 403, "forbidden")
	if len(e.mod.saves) != 0 {
		t.Fatal("sent after the right was taken away")
	}
}

func TestLists(t *testing.T) {
	e := newListEnv(t)
	get := func(account string) []ListInfo {
		t.Helper()
		rec := e.json(account, "GET", lists, "")
		var out struct{ Lists []ListInfo }
		if err := json.Unmarshal(rec.Body.Bytes(), &out); rec.Code != 200 || err != nil || out.Lists == nil {
			t.Fatalf("lists: %d %s", rec.Code, rec.Body)
		}
		return out.Lists
	}
	all := get(admin)
	if len(all) != 2 || all[0].Module != "hunde" || all[0].ModuleName["de"] != "Rettungshunde" || all[0].Kind != "dogs" || all[0].Description["de"] != "Alle Hunde" ||
		!slices.Equal(all[0].After, []string{"stock"}) || len(all[0].Fields) != 4 || all[0].Fields[0].MaxLength != 10 ||
		!slices.Equal(all[0].Fields[1].Targets, []string{"holder.number", "holder.name", "holder.given_name", "holder.family_name"}) || !slices.Equal(all[1].Fields[0].Targets, []string{"name"}) {
		t.Fatalf("lists %+v", all)
	}
	if m := all[0].Members; m == nil || len(all[0].Blocked) != 0 || !m.CanConsent || m.Consent != importgate.StateGiven || m.Numbers || m.Visible == nil || *m.Visible {
		t.Fatalf("dogs with consent, no members and no numbers: %+v", all[0])
	}
	if all[1].Members != nil || len(all[1].Blocked) != 0 {
		t.Fatalf("stock %+v", all[1])
	}
	e.erika()
	if m := get(admin)[0].Members; !m.Numbers || !*m.Visible {
		t.Fatalf("with a member %+v", m)
	}
	e.supErr = errors.New("down")
	if l := get(admin)[0]; l.Members.Consent != importgate.StateMissing || !slices.Equal(l.Blocked, []Blocked{{BlockedConsent, access.ModulesManage}}) {
		t.Fatalf("without the supervisor %+v", l)
	}
	e.supErr = nil
	e.revoke()
	// other lacks both; the answer names the rights of who can help.
	got := get(other)[0]
	want := []Blocked{{BlockedMembersRead, access.RolesWrite}, {BlockedConsent, access.ModulesManage}}
	if !slices.Equal(got.Blocked, want) || got.Members.CanConsent || got.Members.Visible != nil {
		t.Fatalf("blocked %+v %+v", got.Blocked, got.Members)
	}
	if got := get(reader); len(got) != 0 {
		t.Fatalf("lists without right: %+v", got)
	}
	e.exec(`DELETE FROM module_ingress`)
	if got := get(admin); len(got) != 0 {
		t.Fatalf("lists of a stopped module: %+v", got)
	}
}

// Criterion 6: without a mapping the module is not asked; with one it gets
// the mapped columns only, and neither name nor number of a member.
func TestListRequest(t *testing.T) {
	e := newListEnv(t)
	m := e.erika()
	const csv = " chipNUMMER ;Mitgliedsnummer;Besitzer;Geboren;Geheim\n'111;a-1;Erika Muster;03.02.2021;Tierarztnotiz\n222;;Muster, Erika;;Weiteres\n"
	p := e.check(dogsPath, "", csv)
	if e.mod.calls() != 0 || p.Checked || p.Digest != "" || p.Rows != 2 || len(p.Sample) != 2 || p.Sample[0].Cells[4] != "Tierarztnotiz" {
		t.Fatalf("without mapping: %d requests, %+v", e.mod.calls(), p)
	}
	want := Mapping{"chip": "chipNUMMER", "holder.number": "Mitgliedsnummer", "holder.name": "Besitzer", "born": "Geboren"}
	if fmt.Sprint(p.Mapping) != fmt.Sprint(want) || len(p.Missing) != 0 {
		t.Fatalf("suggestion %v, missing %v", p.Mapping, p.Missing)
	}
	raw, _ := json.Marshal(p.Mapping)
	p = e.check(dogsPath, string(raw), csv)
	if !p.Checked || p.New != 2 || p.Failed != 0 || p.Digest == "" || p.State == "" || p.Sample[0].Members["holder"] != "Erika Muster" {
		t.Fatalf("preview %+v", p)
	}
	if rec := e.post(dogsPath, saveForm(p, string(raw), csv)); rec.Code != 200 {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	for _, c := range []modcall.ImportCall{e.mod.checks[0], e.mod.saves[0]} {
		r := c.Request
		if c.Upstream != upstream || c.Subject != "subject-hunde-"+admin || !slices.Equal(r.Columns, []string{"chip", "holder", "born"}) || !slices.Equal(r.Rights, []string{string(care)}) {
			t.Fatalf("call %+v", c)
		}
		pseudonym := "pseudonym-hunde-" + m.ID
		if *r.Rows[0].Cells[0] != "'111" || *r.Rows[0].Cells[1] != pseudonym || *r.Rows[0].Cells[2] != "2021-02-03" ||
			*r.Rows[1].Cells[1] != pseudonym || r.Rows[1].Cells[2] != nil {
			t.Fatalf("rows %+v", r.Rows)
		}
		b, _ := json.Marshal(r)
		// Without the pseudonym: its random id may hold "a-1".
		sent := strings.ReplaceAll(string(b), pseudonym, "")
		for _, s := range []string{"Erika", "Muster", "A-1", "a-1", "Tierarzt", "Weiteres", "Geheim", "Besitzer"} {
			if strings.Contains(sent, s) {
				t.Errorf("the module got %q: %s", s, b)
			}
		}
	}

	// A required member needs one of number and name.
	p = e.check(dogsPath, `{"chip":"chipNUMMER"}`, csv)
	if p.Checked || !slices.Equal(p.Missing, []string{"holder"}) || len(e.mod.checks) != 1 {
		t.Fatalf("without holder: %+v", p)
	}
	rec := e.post(dogsPath+"/preview", form{file: csv, mapping: `{"holder":"Besitzer"}`})
	if rec.Code != 400 {
		t.Fatalf("unknown target: %d %s", rec.Code, rec.Body)
	}
}

// Criterion 5: finding members.
func TestListMembers(t *testing.T) {
	e := newListEnv(t)
	ctx := t.Context()
	e.enable(FieldMemberNumber)
	erika := e.addWith("Erika", "Muster", "2020-01-01", map[string]string{FieldMemberNumber: "A-1"})
	maxi := e.addWith("Max", "von der Au", "2020-01-01", map[string]string{FieldMemberNumber: "7"})
	e.add("Anna", "Doppelt", "2020-01-01", "")
	e.add("Anna", "Doppelt", "2021-01-01", "")
	gone := e.addWith("Gerd", "Gegangen", "2019-01-01", map[string]string{FieldMemberNumber: "9"})
	if _, err := e.members.Leave(ctx, by, gone.ID, year(-1)+"-01-01"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, number, holder, member, errs, warnings string }{
		{"number", "A-1", "", erika.ID, "", ""},
		{"number in another case", "a-1", "", erika.ID, "", ""},
		{"number and fitting name", "A-1", "Muster, Erika", erika.ID, "", ""},
		{"number and another name", "A-1", "Max von der Au", erika.ID, "", "2 holder.name name_differs"},
		{"unknown number, fitting name", "B-1", "Erika Muster", "", "2 holder.number member_not_found", ""},
		{"given family", "", "  erika   MUSTER ", erika.ID, "", ""},
		{"family, given", "", "muster ,  Erika", erika.ID, "", ""},
		{"name of several words", "", "Max von der Au", maxi.ID, "", ""},
		{"name of several words, family first", "", "von der Au, Max", maxi.ID, "", ""},
		{"almost", "", "Erica Muster", "", "2 holder.name member_not_found", ""},
		{"family first without comma", "", "Muster Erika", "", "2 holder.name member_not_found", ""},
		{"two of the name", "", "Anna Doppelt", "", "2 holder.name member_ambiguous", ""},
		{"left, by name", "", "Gerd Gegangen", "", "2 holder.name member_not_found", ""},
		{"left, by number", "9", "", "", "2 holder.number member_not_found", ""},
		{"neither", "", "", "", "2 holder required", ""},
	} {
		n := len(e.mod.checks)
		p := e.check(dogsPath, dogsMapping, "Chip;Nr;Halter;Geboren\n111;"+tc.number+";\""+tc.holder+"\";\n")
		if listErrors(p.Errors) != tc.errs || listErrors(p.Warnings) != tc.warnings {
			t.Errorf("%s: errors %q, warnings %q", tc.name, listErrors(p.Errors), listErrors(p.Warnings))
			continue
		}
		if (p.Digest != "") != (tc.member != "") {
			t.Errorf("%s: digest %q", tc.name, p.Digest)
		}
		if tc.member == "" {
			if len(e.mod.checks) != n {
				t.Errorf("%s: the module was asked about no good row", tc.name)
			}
			continue
		}
		if got := *e.mod.checks[n].Request.Rows[0].Cells[1]; got != "pseudonym-hunde-"+tc.member {
			t.Errorf("%s: %s", tc.name, got)
		}
	}
}

// Whoever sees only a department gets the same answer for a member
// elsewhere as for nobody, and a name elsewhere makes none ambiguous.
func TestListMembersInScope(t *testing.T) {
	e := newListEnv(t)
	e.enable(FieldMemberNumber)
	var ids []string
	for _, name := range []string{"Turnen", "Handball"} {
		d, err := e.depts.Create(t.Context(), by, departments.NewDepartment{Name: name})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, d.ID)
	}
	member := func(given, number, dept string) members.Member {
		m := e.addWith(given, "Muster", "2020-01-01", map[string]string{FieldMemberNumber: number})
		if _, err := e.depts.Add(t.Context(), by, access.Scope{All: true}, m.ID, departments.NewMembership{DepartmentID: dept, StartedOn: "2020-01-01"}); err != nil {
			t.Fatal(err)
		}
		return m
	}
	inside := member("Erika", "1", ids[0])
	member("Erika", "2", ids[1])
	member("Max", "3", ids[1])
	e.rights.scopes[admin] = access.Scope{Departments: []string{ids[0]}}

	row := func(number, name string) string {
		rec := e.post(dogsPath+"/preview", form{mapping: dogsMapping, file: "Chip;Nr;Halter;Geboren\n111;" + number + ";" + name + ";\n"})
		return strings.NewReplacer(number+`"`, `N"`, name+`"`, `N"`).Replace(rec.Body.String())
	}
	if elsewhere, nobody := row("", "Max Muster"), row("", "Moritz Muster"); elsewhere != nobody || !strings.Contains(nobody, CodeMemberNotFound) {
		t.Errorf("by name:\n%s\n%s", elsewhere, nobody)
	}
	if elsewhere, nobody := row("3", "x"), row("4", "x"); elsewhere != nobody || !strings.Contains(nobody, CodeMemberNotFound) {
		t.Errorf("by number:\n%s\n%s", elsewhere, nobody)
	}
	p := e.check(dogsPath, dogsMapping, "Chip;Nr;Halter;Geboren\n111;;Erika Muster;\n")
	if len(p.Errors) != 0 || *e.mod.checks[0].Request.Rows[0].Cells[1] != "pseudonym-hunde-"+inside.ID {
		t.Fatalf("own department: %+v", p)
	}
}

// Without membership numbers in the club their column is not suggested.
func TestListWithoutNumbers(t *testing.T) {
	e := newListEnv(t)
	e.add("Erika", "Muster", "2020-01-01", "")
	const csv = "Chip;Mitgliedsnummer;Besitzer\n111;1;Erika Muster\n"
	p := e.check(dogsPath, "", csv)
	if p.Mapping["holder.number"] != "" || p.Mapping["holder.name"] != "Besitzer" {
		t.Fatalf("suggestion %v", p.Mapping)
	}
	p = e.check(dogsPath, `{"chip":"Chip","holder.number":"Mitgliedsnummer","holder.name":"Besitzer"}`, csv)
	if listErrors(p.Errors) != "2 holder.number member_not_found" {
		t.Fatalf("errors %q", listErrors(p.Errors))
	}
}

// The errors of core and module come together, in the order of the file.
func TestListRowErrors(t *testing.T) {
	e := newListEnv(t)
	e.erika()
	const csv = `Chip;Nr;Halter;Geboren
1;A-1;;03.02.2021
2;A-1;;31.02.2021
12345678901;A-1;;
;A-1;;
1;A-1;;
3;A-1;;2020-13-01
4;A-1;;
`
	e.mod.check = func(r vosconform.ImportRequest) (*vosconform.ImportCheckAnswer, error) {
		var rows []int
		for _, row := range r.Rows {
			rows = append(rows, row.Row)
		}
		if !slices.Equal(rows, []int{2, 8}) {
			t.Errorf("rows for the module %v", rows)
		}
		col := "chip"
		return &vosconform.ImportCheckAnswer{New: 1, Existing: []int{}, Failed: 1, Errors: []vosconform.ImportRowError{
			{Row: 2, Column: &col, Message: map[string]string{"de": secretText, "en": "x"}}, {Row: 2, Message: map[string]string{"de": secretText, "en": "x"}}}}, nil
	}
	p := e.check(dogsPath, dogsMapping, csv)
	want := "2 chip module, 2  module, 3 born invalid_date, 4 chip too_long, 5 chip required, 6 chip duplicate_row, 7 born invalid_date"
	if got := listErrors(p.Errors); got != want {
		t.Errorf("errors %q\nwant   %q", got, want)
	}
	if p.Rows != 7 || p.New != 1 || p.Failed != 6 || p.Digest != "" || p.State != "" || p.Errors[0].Value != "1" || p.Errors[0].Message["de"] != secretText || p.Errors[2].Value != "31.02.2021" {
		t.Errorf("preview %+v", p)
	}
	e.wantStatus(e.post(dogsPath, form{file: csv, mapping: dogsMapping, digest: strings.Repeat("0", 64), extra: map[string]string{"state": "state-0123456789"}}), 409, "changed")

	// At most MaxListErrors come back, all are counted.
	e.mod.check = nil
	many := "Chip;Nr;Halter;Geboren\n" + strings.Repeat("12345678901;A-1;;\n", MaxListErrors+1)
	if p := e.check(dogsPath, dogsMapping, many); len(p.Errors) != MaxListErrors || !p.ErrorsTruncated || p.Failed != MaxListErrors+1 {
		t.Errorf("%d errors, truncated %v, %d failed", len(p.Errors), p.ErrorsTruncated, p.Failed)
	}
	// So does a module that found more than it may list.
	e.mod.check = func(r vosconform.ImportRequest) (*vosconform.ImportCheckAnswer, error) {
		a := &vosconform.ImportCheckAnswer{Existing: []int{}, Failed: len(r.Rows)}
		for _, row := range r.Rows[:vosconform.MaxImportErrors] {
			a.Errors = append(a.Errors, vosconform.ImportRowError{Row: row.Row, Message: map[string]string{"de": "x", "en": "x"}})
		}
		return a, nil
	}
	var good strings.Builder
	good.WriteString("Chip;Nr;Halter;Geboren\n")
	for i := range vosconform.MaxImportErrors + 1 {
		fmt.Fprintf(&good, "%d;A-1;;\n", i)
	}
	if p := e.check(dogsPath, dogsMapping, good.String()); len(p.Errors) != MaxListErrors || !p.ErrorsTruncated || p.Failed != MaxListErrors+1 {
		t.Errorf("module: %d errors, truncated %v, %d failed", len(p.Errors), p.ErrorsTruncated, p.Failed)
	}
}

// At most maxListRuns previews wait for a module; one more is refused before
// its file is read.
func TestListRunsAtATime(t *testing.T) {
	e := newListEnv(t)
	for range maxListRuns {
		e.h.listRuns <- struct{}{}
	}
	e.wantStatus(e.send(admin, true, "POST", stockPath+"/preview", strings.NewReader("x"), "text/plain"), 409, "busy")
	<-e.h.listRuns
	for range 2 { // a finished one frees its slot
		e.check(stockPath, `{"name":"Chip"}`, erikaCSV)
	}
}

func TestListTooLargeForModule(t *testing.T) {
	e := newListEnv(t)
	k := stockKind()
	limit := manifest.MaxImportTextLen
	k.Fields[1].MaxLength = &limit
	e.setKinds(dogsKind(), k)
	var b strings.Builder
	b.WriteString("Name;Ort\n")
	// JSON writes "<" in six bytes, so a small file makes a large request.
	for i := range 800 {
		fmt.Fprintf(&b, "%d;%s\n", i, strings.Repeat("<", 1000))
	}
	e.wantStatus(e.post(stockPath+"/preview", form{file: b.String(), mapping: `{"name":"Name","place":"Ort"}`}), 422, "too_large_for_module")
	if e.mod.calls() != 0 {
		t.Fatal("the module was asked")
	}
}

// Criterion 7: every row of the table of results, with the audit entries
// and the lock.
func TestListSaveResults(t *testing.T) {
	result := func(o modcall.ImportOutcome) func(context.Context, vosconform.ImportRequest) modcall.ImportSaveResult {
		return func(context.Context, vosconform.ImportRequest) modcall.ImportSaveResult {
			return modcall.ImportSaveResult{Outcome: o, Err: errors.New(secretText)}
		}
	}
	for _, tc := range []struct {
		name   string
		save   func(context.Context, vosconform.ImportRequest) modcall.ImportSaveResult
		status int
		body   string
		audit  string
		locks  int
	}{
		{"saved", nil, 200, `{"created":1,"existing":1}`, "saved 1 1", 0},
		{"changed", result(modcall.ImportChanged), 409, `"error":"changed"`, "changed 0 0", 0},
		{"not sent", result(modcall.ImportNotSent), 502, `"error":"module_unavailable"`, "not_sent 0 0", 0},
		{"unclear", result(modcall.ImportUnclear), 504, `"error":"unclear"`, "unclear  ", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newListEnv(t)
			e.erika()
			e.mod.entries["1"], e.mod.save = true, tc.save
			const csv = "Chip;Nr;Halter;Geboren\n1;A-1;;\n2;A-1;;\n"
			stock := e.stockSave()
			before := e.snapshot()
			p := e.check(dogsPath, dogsMapping, csv)
			if p.New != 1 || p.Existing != 1 || e.snapshot() != before {
				t.Fatalf("preview %+v; it must record nothing", p)
			}
			if rec := e.json(admin, "PUT", dogsPath+"/wizard", `{"step":1,"sep":";","mapping":{"chip":"Chip"}}`); rec.Code != 200 {
				t.Fatalf("wizard: %d %s", rec.Code, rec.Body)
			}
			e.mod.during = func() {
				if len(e.entries(ActionModuleStarted)) != 1 || len(e.entries(ActionModule)) != 0 || e.count("module_import_saves") != 1 {
					t.Error("start and lock must be stored before the request")
				}
				e.wantStatus(e.post(stockPath, stock), 409, "busy")
				checks := len(e.mod.checks)
				e.wantStatus(e.post(dogsPath+"/preview", form{file: csv, mapping: dogsMapping}), 409, "busy")
				e.wantStatus(e.post(stockPath+"/preview", form{file: stock.file, mapping: stock.mapping}), 409, "busy")
				if len(e.mod.checks) != checks {
					t.Error("a preview reached the module during a save")
				}
				if rec := e.post(dogsPath+"/preview", form{file: csv}); rec.Code != 200 {
					t.Errorf("reading the file during a save: %d %s", rec.Code, rec.Body)
				}
			}
			rec := e.post(dogsPath, saveForm(p, dogsMapping, csv))
			if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.body) {
				t.Fatalf("save: %d %s", rec.Code, rec.Body)
			}
			end := e.entries(ActionModule)
			if len(end) != 1 || len(e.entries(ActionModuleStarted)) != 1 || len(e.mod.saves) != 1 {
				t.Fatalf("%d ends, %d saves", len(end), len(e.mod.saves))
			}
			d := end[0].Details
			if got := d["outcome"] + " " + d["count_created"] + " " + d["count_existing"]; got != tc.audit || d["kind"] != "dogs" || d["rows"] != "2" ||
				end[0].Target != (audit.Target{Type: "module", ID: "hunde"}) || end[0].Actor.ID != admin {
				t.Fatalf("entry %+v, want %q", end[0], tc.audit)
			}
			if e.count("module_import_saves") != tc.locks || e.unlocked != 1-tc.locks {
				t.Fatalf("%d locks, unlocked %d", e.count("module_import_saves"), e.unlocked)
			}
			if saved := tc.status == 200; saved != (e.count("import_list_wizard") == 0) {
				t.Fatalf("wizard states %d", e.count("import_list_wizard"))
			}
			e.noSecrets()
		})
	}
}

// stockSave is a save into the other list of the module, checked before.
func (e *listEnv) stockSave() form {
	e.t.Helper()
	const mapping, csv = `{"name":"Name"}`, "Name\nLeine\n"
	return saveForm(e.check(stockPath, mapping, csv), mapping, csv)
}

// noSecrets fails if log or audit log hold anything of the file, the
// members, the module or the ids at it (criterion 10).
func (e *listEnv) noSecrets() {
	e.t.Helper()
	// Without the times: their milliseconds may look like a chip.
	texts := regexp.MustCompile(`(?m)^time=\S+ `).ReplaceAllString(e.logs.String(), "")
	recs, err := e.log.List(context.Background(), audit.Filter{Limit: audit.MaxLimit})
	if err != nil {
		e.t.Fatal(err)
	}
	for _, r := range recs {
		if strings.HasPrefix(r.Action, "import.") {
			texts += fmt.Sprintln(r.Action, r.Target, r.Details)
		}
	}
	for _, s := range []string{"Erika", "Muster", "A-1", "Tierarzt", "Halter", "111", "pseudonym-", "subject-", secretText, "state-0"} {
		if strings.Contains(texts, s) {
			e.t.Errorf("logs hold %q:\n%s", s, texts)
		}
	}
}

// Criterion 10: no error of an answer or on the way leaks into the logs.
func TestListLogsHoldNoData(t *testing.T) {
	e := newListEnv(t)
	e.erika()
	p := e.check(dogsPath, dogsMapping, erikaCSV)
	e.mod.check = func(vosconform.ImportRequest) (*vosconform.ImportCheckAnswer, error) {
		return nil, fmt.Errorf("%s: %w", secretText, &modcall.StatusError{Status: 500})
	}
	e.wantStatus(e.post(dogsPath+"/preview", form{file: erikaCSV, mapping: dogsMapping}), 502, "module_unavailable")
	if !strings.Contains(e.logs.String(), "status=500") {
		t.Errorf("the log does not name the status:\n%s", e.logs)
	}
	e.wantStatus(e.post(dogsPath, saveForm(p, dogsMapping, strings.Replace(erikaCSV, "111", "112", 1))), 409, "changed")
	e.exec(`DROP TABLE module_import_saves`)
	e.wantStatus(e.post(dogsPath, saveForm(p, dogsMapping, erikaCSV)), 500, "internal")
	e.exec(`DROP TABLE module_import_consents`)
	e.wantStatus(e.post(dogsPath+"/preview", form{file: erikaCSV, mapping: dogsMapping}), 500, "internal")
	if len(e.mod.saves) != 0 {
		t.Fatal("sent")
	}
	e.noSecrets()
}

// A save sends only what the preview showed (criterion 8, first half).
func TestListSaveChanged(t *testing.T) {
	const csv = "Chip;Nr;Halter;Geboren\n111;;Erika Muster;\n"
	for _, tc := range []struct {
		name   string
		change func(e *listEnv, m members.Member, f *form)
	}{
		{"file", func(_ *listEnv, _ members.Member, f *form) { f.file = strings.Replace(csv, "111", "112", 1) }},
		{"mapping", func(_ *listEnv, _ members.Member, f *form) { f.mapping = `{"chip":"Chip","holder.name":"Halter"}` }},
		{"state", func(_ *listEnv, _ members.Member, f *form) { f.extra["state"] = "state-of-another-check" }},
		{"digest", func(_ *listEnv, _ members.Member, f *form) { f.digest = strings.Repeat("0", 64) }},
		{"list", func(e *listEnv, _ members.Member, _ *form) {
			k := dogsKind()
			k.Fields[3].Required = false
			k.Description = label("Neu")
			e.setKinds(k, stockKind())
		}},
		{"member erased", func(e *listEnv, m members.Member, _ *form) { e.exec(`DELETE FROM members WHERE id = ?`, m.ID) }},
		{"another member of the name", func(e *listEnv, m members.Member, _ *form) {
			e.exec(`DELETE FROM members WHERE id = ?`, m.ID)
			e.add("Erika", "Muster", "2022-01-01", "")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newListEnv(t)
			m := e.erika()
			f := saveForm(e.check(dogsPath, dogsMapping, csv), dogsMapping, csv)
			tc.change(e, m, &f)
			e.wantStatus(e.post(dogsPath, f), 409, "changed")
			if len(e.mod.saves) != 0 || len(e.entries(ActionModuleStarted)) != 0 {
				t.Fatal("something was sent or recorded")
			}
		})
	}
	e := newListEnv(t)
	e.erika()
	p := e.check(dogsPath, dogsMapping, csv)
	for name, f := range map[string]form{
		"no state":    {file: csv, mapping: dogsMapping, digest: p.Digest},
		"no digest":   {file: csv, mapping: dogsMapping, extra: map[string]string{"state": p.State}},
		"no mapping":  {file: csv, digest: p.Digest, extra: map[string]string{"state": p.State}},
		"wrong state": {file: csv, mapping: dogsMapping, digest: p.Digest, extra: map[string]string{"state": "x y"}},
	} {
		if rec := e.post(dogsPath, f); rec.Code != 400 {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	if len(e.mod.saves) != 0 {
		t.Fatal("sent")
	}
}

// Criterion 7, end: the browser is gone and the module answers late or
// never. Its work goes on, and after an unclear result a new preview brings
// every entry once.
func TestListSaveUnclearThenAgain(t *testing.T) {
	e := newListEnv(t)
	e.erika()
	const csv = "Chip;Nr;Halter;Geboren\n1;A-1;;\n2;A-1;;\n"
	p := e.check(dogsPath, dogsMapping, csv)
	ctx, abort := context.WithCancel(t.Context())
	e.mod.save = func(c context.Context, r vosconform.ImportRequest) modcall.ImportSaveResult {
		abort()
		if c.Err() != nil {
			t.Error("the closed browser cancelled the save")
		}
		if until, ok := c.Deadline(); !ok || time.Until(until) > importgate.LockFor {
			t.Error("the save may outlast its lock")
		}
		e.mod.store(r) // stored, but the answer got lost
		return modcall.ImportSaveResult{Outcome: modcall.ImportUnclear, Err: modcall.ErrConnectionLost}
	}
	body, ct := saveForm(p, dogsMapping, csv).body(t)
	req := httptest.NewRequestWithContext(ctx, "POST", dogsPath, body)
	req.Header.Set("Content-Type", ct)
	req.Header.Set("X-Test-Account", admin)
	req.Header.Set("X-Test-Fresh", "1")
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	e.wantStatus(rec, 504, "unclear")
	if len(e.mod.saves) != 1 || len(e.entries(ActionModule)) != 1 {
		t.Fatalf("%d saves, %d ends", len(e.mod.saves), len(e.entries(ActionModule)))
	}

	e.mod.save = nil
	e.start() // the lock holds after a restart
	checks := len(e.mod.checks)
	e.wantStatus(e.post(dogsPath+"/preview", form{file: csv, mapping: dogsMapping}), 409, "busy")
	if len(e.mod.checks) != checks {
		t.Fatal("a preview reached the module while its save may be running")
	}
	e.wantStatus(e.post(dogsPath, saveForm(p, dogsMapping, csv)), 409, "busy")
	e.now = e.now.Add(importgate.LockFor)
	e.start() // nothing is left of the lock
	p = e.check(dogsPath, dogsMapping, csv)
	if p.New != 0 || p.Existing != 2 {
		t.Fatalf("preview after unclear: %+v", p)
	}
	if rec := e.post(dogsPath, saveForm(p, dogsMapping, csv)); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"created":0,"existing":2`) || len(e.mod.entries) != 2 {
		t.Fatalf("again: %d %s, %v", rec.Code, rec.Body, e.mod.entries)
	}
}

// Criterion 9: "Later" per account and list.
func TestListWizard(t *testing.T) {
	e := newListEnv(t)
	put := func(account, path, body string) *httptest.ResponseRecorder {
		return e.json(account, "PUT", path+"/wizard", body)
	}
	get := func(account, path string) string {
		t.Helper()
		rec := e.json(account, "GET", path+"/wizard", "")
		if rec.Code != 200 {
			t.Fatalf("wizard: %d %s", rec.Code, rec.Body)
		}
		return strings.TrimSpace(rec.Body.String())
	}
	if got := get(admin, dogsPath); got != "null" {
		t.Fatalf("without state %s", got)
	}
	const state = `{"step":2,"sep":";","mapping":{"chip":"Chip","holder.number":"Nr"}}`
	for _, c := range []struct{ account, path, body string }{{admin, dogsPath, state}, {admin, stockPath, `{"step":1,"sep":",","mapping":{"name":"Name"}}`}, {other, stockPath, `{"step":0,"sep":"","mapping":{}}`}} {
		if rec := put(c.account, c.path, c.body); rec.Code != 200 {
			t.Fatalf("save: %d %s", rec.Code, rec.Body)
		}
	}
	if e.count("import_wizard") != 0 || !strings.Contains(get(admin, dogsPath), `"holder.number":"Nr"`) || !strings.Contains(get(admin, stockPath), `"name":"Name"`) || strings.Contains(get(other, stockPath), `"Name"`) {
		t.Fatal("the states must stay apart, also from the one of the member list")
	}
	for name, body := range map[string]string{
		"step": `{"step":4,"sep":";","mapping":{}}`, "target of another list": `{"step":1,"sep":";","mapping":{"name":"Name"}}`, "separator": `{"step":1,"sep":"x","mapping":{}}`,
	} {
		if rec := put(admin, dogsPath, body); rec.Code != 400 {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	e.wantStatus(put(admin, dogsPath, `{"step":1,"file":"x"}`), 400, "invalid_body")
	if rec := put(admin, dogsPath, `{"step":1,"sep":";","mapping":{"chip":"`+strings.Repeat("x", MaxListWizardState)+`"}}`); errorCode(t, rec) != "too_large" {
		t.Errorf("large state: %d %s", rec.Code, rec.Body)
	}
	e.wantStatus(e.json(reader, "GET", dogsPath+"/wizard", ""), 403, "forbidden")
	// "Later" works while the list is blocked: it touches neither file nor
	// module.
	if rec := put(other, dogsPath, state); rec.Code != 200 {
		t.Fatalf("blocked list: %d %s", rec.Code, rec.Body)
	}

	out, err := ExportListsOf(t.Context(), e.st, admin)
	if err != nil || len(out) != 2 || out[0].Module != "hunde" || out[0].Kind != "dogs" || !strings.Contains(string(out[0].State), `"Nr"`) || out[0].UpdatedAt == "" {
		t.Fatalf("export %+v, %v", out, err)
	}
	if rec := e.json(admin, "DELETE", stockPath+"/wizard", ""); rec.Code != 204 || get(admin, stockPath) != "null" || get(other, stockPath) == "null" {
		t.Fatalf("delete: %d", rec.Code)
	}
	e.exec(`DELETE FROM accounts WHERE id = ?`, other)
	if n := e.count("import_list_wizard"); n != 1 {
		t.Fatalf("%d states after the account went, want 1", n)
	}
	e.now = e.now.Add(WizardTTL - time.Hour)
	if n, err := e.s.Purge(t.Context()); err != nil || n != 0 {
		t.Fatalf("purge before 90 days: %d %v", n, err)
	}
	e.now = e.now.Add(2 * time.Hour)
	if n, err := e.s.Purge(t.Context()); err != nil || n != 1 || e.count("import_list_wizard") != 0 {
		t.Fatalf("purge after 90 days: %d %v", n, err)
	}
	put(admin, dogsPath, state)
	e.exec(`DELETE FROM oidc_clients WHERE id = 'hunde'`)
	if n := e.count("import_list_wizard"); n != 0 {
		t.Fatalf("%d states after the module went", n)
	}
}
