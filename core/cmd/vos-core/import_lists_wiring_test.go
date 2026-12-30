package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/clubimport"
	"vereinos.org/vereinos/core/internal/importgate"
	"vereinos.org/vereinos/core/internal/ingress"
	"vereinos.org/vereinos/core/internal/manifest"
	"vereinos.org/vereinos/core/internal/members"
	"vereinos.org/vereinos/core/internal/modcall"
	"vereinos.org/vereinos/core/internal/modules"
	"vereinos.org/vereinos/core/internal/oidc"
	"vereinos.org/vereinos/core/internal/roles"
	"vereinos.org/vereinos/core/internal/store/storetest"
	"vereinos.org/vereinos/sdk/vosconform"
)

// listModule is the module hunde with the list dogs. It keeps entries by
// chip and stores a state only once, and records the order of its calls.
type listModule struct {
	mu      sync.Mutex
	calls   []string
	bodies  []string
	entries map[string]bool
	states  map[string]bool
	// delay holds the answer of a save back; saving is told once its rows
	// are stored.
	delay  time.Duration
	saving chan struct{}
}

func (m *listModule) called() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.calls)
}

func (m *listModule) stored() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.entries)
}

func (m *listModule) set(delay time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.delay = delay
}

func (m *listModule) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	step := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	var req vosconform.ImportRequest
	_ = json.Unmarshal(body, &req)
	m.mu.Lock()
	m.calls, m.bodies = append(m.calls, step), append(m.bodies, string(body))
	delay := time.Duration(0)
	var out any
	switch step {
	case "erase":
		out = map[string]any{"contract": "vos-erase.v1", "module": "hunde", "subject_kind": r.URL.Query().Get("subject_kind"), "status": "erased", "retained": []string{}}
	case "check":
		state := "state-0123456789-" + strings.Repeat("a", len(m.calls))
		m.states[state] = true
		a := vosconform.ImportCheckAnswer{Contract: "vos-import-check.v1", Module: "hunde", Kind: "dogs", Existing: []int{}, Errors: []vosconform.ImportRowError{}, State: &state}
		for _, row := range req.Rows {
			if m.entries[*row.Cells[0]] {
				a.Existing = append(a.Existing, row.Row)
			} else {
				a.New++
			}
		}
		out = a
	case "save":
		a := vosconform.ImportSaveAnswer{Contract: "vos-import-save.v1", Module: "hunde", Kind: "dogs", Status: vosconform.ImportChanged}
		if m.states[req.State] {
			delete(m.states, req.State)
			a.Status = vosconform.ImportSaved
			for _, row := range req.Rows {
				if m.entries[*row.Cells[0]] {
					a.Existing++
				} else {
					m.entries[*row.Cells[0]] = true
					a.Created++
				}
			}
		}
		out, delay = a, m.delay
	}
	m.mu.Unlock()
	if step == "save" {
		select {
		case m.saving <- struct{}{}:
		default:
		}
		time.Sleep(delay)
	}
	_ = json.NewEncoder(w).Encode(out)
}

type listFixture struct {
	t     *testing.T
	c     *core
	h     http.Handler
	admin *browser
	mod   *listModule
	kind  manifest.ImportKind
	// maxID is the member Max Muster.
	maxID string
}

func newListFixture(t *testing.T) *listFixture {
	t.Helper()
	return newListFixtureOf(t, supervisorSocket(t, supervisedBy("acme", "catalog")))
}

// supervisedBy is the answer of the supervisor for hunde from publisher with
// the stored origin.
func supervisedBy(publisher, origin string) string {
	return `{"modules":[{"id":"hunde","name":{"de":"Hunde","en":"Dogs"},"version":"2026.10.0","installed_at":"2026-12-28T10:00:00Z","publisher":"` + publisher + `","origin":"` + origin + `",
		"database":"","state":"running","health":"","db_state":"","db_health":"",
		"resources":{"memory_limit_mb":64,"cpu_limit":0.5,"memory_used_bytes":1048576,"cpu_percent":0.5}}]}`
}

// newListFixtureOf is newListFixture with the supervisor behind socket.
func newListFixtureOf(t *testing.T, socket string) *listFixture {
	t.Helper()
	c, _, code := newWiredCore(t, storetest.New(t))
	c.supervisorSocket = socket
	h, _, err := newHandler(c)
	if err != nil {
		t.Fatal(err)
	}
	f := &listFixture{t: t, c: c, h: h, admin: newBrowser(t, h), mod: &listModule{entries: map[string]bool{}, states: map[string]bool{}, saving: make(chan struct{}, 1)}}
	adminID := f.admin.setup(code)
	rec := httptest.NewRecorder()
	c.oidc.Handler().ServeHTTP(rec, httptest.NewRequest("GET", oidc.JWKSPath, nil))
	keys, err := modcall.ParseJWKS(rec.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := modcall.Verify(r, keys, "http://localhost:8300", "hunde", time.Now()); err != nil {
			modcall.Reject(w)
			return
		}
		f.mod.serve(w, r)
	}))
	t.Cleanup(srv.Close)
	man := importManifest("hunde", manifest.ImportMember)
	f.kind = man.Provides.Imports[0]
	if _, err := oidc.SetClient(t.Context(), c.st, c.audit, cliActor, man, []string{redirectOf("hunde")}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := ingress.Set(t.Context(), c.st, c.audit, cliActor, "hunde", srv.URL, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := c.reloadModules(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.admin.want(f.admin.do("POST", roles.Prefix, map[string]any{"id": "hunde", "name": "Hunde", "rights": man.Provides.Rights}), http.StatusCreated)
	f.admin.want(f.admin.do("PUT", roles.Prefix+"/hunde/principals/"+adminID, nil), http.StatusNoContent)
	f.maxID = f.admin.want(f.admin.do("POST", members.Prefix, map[string]string{"given_name": "Max", "family_name": "Muster", "joined_on": "2020-01-01"}), http.StatusCreated).str("id")
	return f
}

func (f *listFixture) allow() {
	f.t.Helper()
	f.allowFrom("acme", modules.ShownPublisher)
}

// allowFrom gives the consent for a module that came from there.
func (f *listFixture) allowFrom(publisher, origin string) {
	f.t.Helper()
	if err := f.c.st.Tx(f.t.Context(), func(tx *sql.Tx) error {
		return importgate.AllowTx(f.t.Context(), tx, f.c.audit, audit.Actor{Type: audit.ActorUser, ID: "admin"}, importgate.Consent{Module: "hunde", Kind: "dogs",
			Publisher: publisher, Origin: origin, ShownSHA256: importgate.ShownSHA256(f.kind), GrantedAt: "2026-12-29T09:00:00Z", GrantedBy: "admin"})
	}); err != nil {
		f.t.Fatal(err)
	}
}

const (
	dogsList    = clubimport.Prefix + "/lists/hunde/dogs"
	dogsCSV     = "Chip;Halter\n111;Max Muster\n222;Muster, Max\n"
	dogsColumns = `{"chip":"Chip","extra.name":"Halter"}`
)

// request is a multipart request as the admin.
func (f *listFixture) request(ctx context.Context, url string, fields map[string]string) *http.Request {
	f.t.Helper()
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	fw, err := mw.CreateFormFile("file", "hunde.csv")
	if err != nil {
		f.t.Fatal(err)
	}
	_, _ = io.WriteString(fw, dogsCSV)
	if err := mw.Close(); err != nil {
		f.t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(ctx, "POST", url, &b)
	if err != nil {
		f.t.Fatal(err)
	}
	req.RemoteAddr = "192.0.2.9:50000"
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Origin", f.admin.origin)
	req.AddCookie(&http.Cookie{Name: f.admin.cookie.Name, Value: f.admin.cookie.Value})
	return req
}

func (f *listFixture) post(path string, fields map[string]string) reply {
	f.t.Helper()
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, f.request(f.t.Context(), path, fields))
	r := reply{status: rec.Code, header: rec.Header()}
	_ = json.Unmarshal(rec.Body.Bytes(), &r.body)
	return r
}

// checked is a preview without errors and the fields of the save after it.
func (f *listFixture) checked() (reply, map[string]string) {
	f.t.Helper()
	p := f.admin.want(f.post(dogsList+"/preview", map[string]string{"mapping": dogsColumns}), http.StatusOK)
	if p.str("digest") == "" {
		f.t.Fatalf("preview %v", p.body)
	}
	return p, map[string]string{"mapping": dogsColumns, "digest": p.str("digest"), "state": p.str("state")}
}

func (f *listFixture) ends() (out []string) {
	f.t.Helper()
	recs, err := f.c.audit.List(f.t.Context(), audit.Filter{Action: clubimport.ActionModule, Limit: audit.MaxLimit})
	if err != nil {
		f.t.Fatal(err)
	}
	for _, r := range slices.Backward(recs) {
		out = append(out, r.Details["outcome"])
	}
	return out
}

// The whole way with signed calls: a module that was there before anyone
// agreed gets nothing; after the consent it gets the pseudonym only, and
// after it was taken back nothing again.
func TestImportIntoModule(t *testing.T) {
	f := newListFixture(t)
	r := f.post(dogsList+"/preview", map[string]string{"mapping": dogsColumns})
	if r.status != http.StatusConflict || r.str("error") != "consent_missing" || len(f.mod.called()) != 0 {
		t.Fatalf("without consent: %d %v, calls %v", r.status, r.body, f.mod.called())
	}
	got := f.admin.want(f.admin.do("GET", clubimport.Prefix+"/lists", nil), http.StatusOK)
	lists, _ := got.body["lists"].([]any)
	if len(lists) != 1 || !strings.Contains(toJSON(t, lists[0]), `"blocked":[{"reason":"consent_missing","right":"core.modules.manage"}]`) {
		t.Fatalf("lists %v", got.body)
	}
	f.allow()
	p, save := f.checked()
	if p.body["new"] != float64(2) {
		t.Fatalf("preview %v", p.body)
	}
	done := f.admin.want(f.post(dogsList, save), http.StatusOK)
	if done.body["created"] != float64(2) || !slices.Equal(f.mod.called(), []string{"check", "save"}) || !slices.Equal(f.ends(), []string{"saved"}) {
		t.Fatalf("save %v, calls %v, ends %v", done.body, f.mod.called(), f.ends())
	}
	pseudonym := f.c.oidc.MemberPseudonym("hunde", f.maxID)
	for _, b := range f.mod.bodies {
		if strings.Contains(b, "Muster") || strings.Contains(b, f.maxID) || strings.Count(b, pseudonym) != 2 {
			t.Fatalf("body %s", b)
		}
	}
	_, save = f.checked()
	if _, err := f.c.st.DB().Exec(`DELETE FROM module_import_consents`); err != nil {
		t.Fatal(err)
	}
	if r := f.post(dogsList, save); r.status != http.StatusConflict || r.str("error") != "consent_missing" || len(f.mod.called()) != 3 {
		t.Fatalf("after revoking: %d %v, calls %v", r.status, r.body, f.mod.called())
	}

	f.admin.want(f.admin.do("PUT", dogsList+"/wizard", map[string]any{"step": 1, "sep": ";", "mapping": map[string]string{"chip": "Chip"}}), http.StatusOK)
	if err := clubImportPurgeJob(f.c).run(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.admin.want(f.admin.do("GET", dogsList+"/wizard", nil), http.StatusOK)
}

// The row of a consent alone is not enough: while the supervisor names
// another publisher or origin, before any comparison took the row back, or does not
// answer, also after the start of the core, nothing goes out, and both
// overviews say so.
func TestImportNeedsConfirmedPublisher(t *testing.T) {
	for _, tc := range []struct {
		name   string
		socket func(t *testing.T) string
		start  bool
		want   string
		// The consent was given for a module of the project catalog.
		project bool
	}{
		{"same publisher", func(t *testing.T) string { return supervisorSocket(t, supervisedBy("acme", "catalog")) }, true, importgate.StateGiven, false},
		{"another publisher", func(t *testing.T) string { return supervisorSocket(t, supervisedBy("other", "catalog")) }, false, importgate.StateMissing, false},
		{name: "installed by hand", socket: func(t *testing.T) string { return supervisorSocket(t, supervisedBy("vereinos", "manual")) }, want: importgate.StateMissing, project: true},
		{name: "project catalog", socket: func(t *testing.T) string { return supervisorSocket(t, supervisedBy("vereinos", "catalog")) }, start: true, want: importgate.StateGiven, project: true},
		{"not reachable", func(t *testing.T) string { return filepath.Join(t.TempDir(), "gone.sock") }, true, importgate.StateMissing, false},
		{"no supervisor", func(*testing.T) string { return "" }, true, importgate.StateMissing, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newListFixtureOf(t, tc.socket(t))
			if tc.project {
				f.allowFrom("vereinos", modules.ShownProject)
			} else {
				f.allow()
			}
			if tc.start {
				f.c.modulesAPI.ReconcileOrigins(t.Context())
			}
			lists := toJSON(t, f.admin.want(f.admin.do("GET", clubimport.Prefix+"/lists", nil), http.StatusOK).body)
			mods := toJSON(t, f.admin.want(f.admin.do("GET", modules.Prefix, nil), http.StatusOK).body)
			if !strings.Contains(lists, `"consent":"`+tc.want+`"`) || !strings.Contains(mods, `"state":"`+tc.want+`"`) {
				t.Errorf("want %s:\n%s\n%s", tc.want, lists, mods)
			}
			r := f.post(dogsList+"/preview", map[string]string{"mapping": dogsColumns})
			save := f.post(dogsList, map[string]string{"mapping": dogsColumns, "digest": strings.Repeat("0", 64), "state": "state-0123456789"})
			if tc.want == importgate.StateGiven {
				if r.status != http.StatusOK || len(f.mod.called()) != 1 {
					t.Fatalf("preview: %d %v", r.status, r.body)
				}
				return
			}
			if r.str("error") != "consent_missing" || save.str("error") != "consent_missing" || len(f.mod.called()) != 0 {
				t.Fatalf("preview %v, save %v, calls %v", r.body, save.body, f.mod.called())
			}
			var rows int
			if err := f.c.st.DB().QueryRow(`SELECT count(*) FROM module_import_consents`).Scan(&rows); err != nil || rows != 1 {
				t.Fatalf("%d rows, %v; the row must still be there for this test", rows, err)
			}
		})
	}
}

func toJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// serve runs the handler in a server whose time limits are shorter than
// the module takes, as the 30 seconds of vos-core are.
func (f *listFixture) serve() string {
	srv := httptest.NewUnstartedServer(f.h)
	srv.Config.ReadTimeout, srv.Config.WriteTimeout = 400*time.Millisecond, 400*time.Millisecond
	srv.Start()
	f.t.Cleanup(srv.Close)
	return srv.URL
}

// The answer of a slow module still reaches the browser; if the browser is
// gone, the save ends all the same, once.
func TestImportSlowModule(t *testing.T) {
	f := newListFixture(t)
	f.allow()
	url := f.serve()
	f.mod.set(time.Second)
	_, save := f.checked()
	res, err := http.DefaultClient.Do(f.request(t.Context(), url+dogsList, save))
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if err != nil || res.StatusCode != http.StatusOK || !strings.Contains(string(body), `"created":2`) {
		t.Fatalf("slow module: %d %s %v", res.StatusCode, body, err)
	}
	<-f.mod.saving

	_, save = f.checked()
	ctx, abort := context.WithCancel(t.Context())
	go func() {
		<-f.mod.saving
		abort()
	}()
	if res, err := http.DefaultClient.Do(f.request(ctx, url+dogsList, save)); err == nil {
		_ = res.Body.Close()
		t.Fatalf("the browser got an answer: %d", res.StatusCode)
	}
	for deadline := time.Now().Add(10 * time.Second); len(f.ends()) < 2; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the save did not end after the browser went")
		}
	}
	if got := f.ends(); !slices.Equal(got, []string{"saved", "saved"}) || !slices.Equal(f.mod.called(), []string{"check", "save", "check", "save"}) || f.mod.stored() != 2 {
		t.Fatalf("ends %v, calls %v, %d entries", got, f.mod.called(), f.mod.stored())
	}
}

// A module that is too slow leaves the result unclear: the core sends
// nothing again, a preview waits for the lock too, and then a new preview and
// save bring every entry once.
func TestImportUnclear(t *testing.T) {
	f := newListFixture(t)
	f.allow()
	// The caller of the core with a short limit, in a handler of its own.
	signer, err := oidc.NewCallSigner(t.Context(), f.c.st, oidc.CallSignerOptions{PublicURL: "http://localhost:8300", Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	f.c.moduleCalls = modcall.New(signer, modcall.Options{ImportTimeout: 300 * time.Millisecond})
	if f.h, _, err = newHandler(f.c); err != nil {
		t.Fatal(err)
	}
	f.mod.set(900 * time.Millisecond)
	_, save := f.checked()
	if r := f.post(dogsList, save); r.status != http.StatusGatewayTimeout || r.str("error") != "unclear" {
		t.Fatalf("unclear: %d %v", r.status, r.body)
	}
	f.mod.set(0)
	for path, fields := range map[string]map[string]string{dogsList + "/preview": {"mapping": dogsColumns}, dogsList: save} {
		if r := f.post(path, fields); r.status != http.StatusConflict || r.str("error") != "busy" {
			t.Fatalf("%s while locked: %d %v", path, r.status, r.body)
		}
	}
	f.expireLock()
	p, save := f.checked()
	if p.body["new"] != float64(0) || p.body["existing"] != float64(2) {
		t.Fatalf("preview after unclear %v", p.body)
	}
	if r := f.post(dogsList, save); r.status != http.StatusOK || r.body["existing"] != float64(2) {
		t.Fatalf("again: %d %v", r.status, r.body)
	}
	if got := f.mod.called(); !slices.Equal(got, []string{"check", "save", "check", "save"}) || f.mod.stored() != 2 || !slices.Equal(f.ends(), []string{"unclear", "saved"}) {
		t.Fatalf("calls %v, %d entries, ends %v", got, f.mod.stored(), f.ends())
	}
}

// expireLock lets a core start after the lock ran out.
func (f *listFixture) expireLock() {
	f.t.Helper()
	if _, err := f.c.st.DB().Exec(`UPDATE module_import_saves SET locked_until = 1`); err != nil {
		f.t.Fatal(err)
	}
	var err error
	if f.c.importLocks, err = importgate.NewLocks(f.t.Context(), f.c.st, time.Now()); err != nil {
		f.t.Fatal(err)
	}
	if f.h, _, err = newHandler(f.c); err != nil {
		f.t.Fatal(err)
	}
}

// A member erased before the save stops it; one erased while it runs is
// erased at the module only afterwards, also by a core that was restarted.
func TestImportAndErasure(t *testing.T) {
	f := newListFixture(t)
	f.allow()
	erase := func() {
		f.admin.want(f.admin.do("POST", members.Prefix+"/"+f.maxID+"/erase", nil), http.StatusOK)
	}
	run := func(c *core) {
		t.Helper()
		if _, err := c.erasure.RunOnce(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	_, save := f.checked()
	f.mod.set(1500 * time.Millisecond)
	answer := make(chan reply, 1)
	go func() { answer <- f.post(dogsList, save) }()
	<-f.mod.saving
	erase()
	run(f.c)
	run(newTestCore(t, f.c.st, nil))
	if got := f.mod.called(); !slices.Equal(got, []string{"check", "save"}) {
		t.Fatalf("calls during the save %v", got)
	}
	if r := <-answer; r.status != http.StatusOK {
		t.Fatalf("save: %d %v", r.status, r.body)
	}
	run(f.c)
	if got := f.mod.called(); !slices.Equal(got, []string{"check", "save", "erase"}) {
		t.Fatalf("calls after the save %v", got)
	}

	g := newListFixture(t)
	g.allow()
	_, save = g.checked()
	g.admin.want(g.admin.do("POST", members.Prefix+"/"+g.maxID+"/erase", nil), http.StatusOK)
	if r := g.post(dogsList, save); r.status != http.StatusConflict || r.str("error") != "changed" || slices.Contains(g.mod.called(), "save") {
		t.Fatalf("erased before: %d %v, calls %v", r.status, r.body, g.mod.called())
	}
}
