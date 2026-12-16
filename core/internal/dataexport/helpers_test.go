package dataexport

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/jws"
	"github.com/vereinos/vereinos/core/internal/modcall"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

const testIssuer = "https://verein.test"

// testSigner issues call tokens like oidc.CallSigner.
type testSigner struct{ priv *ecdsa.PrivateKey }

func newSigner(t *testing.T) *testSigner {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &testSigner{priv: priv}
}

func (s *testSigner) CallToken(moduleID, method, target string) (string, error) {
	jti := make([]byte, 16)
	_, _ = rand.Read(jti)
	now := time.Now().Unix()
	return jws.SignES256Typed(s.priv, modcall.TokenType, "k1", map[string]any{
		"iss": testIssuer, "aud": moduleID, "iat": now, "exp": now + 60,
		"jti": base64.RawURLEncoding.EncodeToString(jti), "htm": method, "vos_path": target,
	})
}

// fakeFile is a file a fake module offers in its export.
type fakeFile struct {
	ID, Name string
	Body     []byte
	// SHA256 is announced instead of the real hash when set.
	SHA256 string
}

// fakeModule is a module that checks every call token with modcall.Verify
// and answers export, files and records.
type fakeModule struct {
	t       *testing.T
	id      string
	keys    modcall.KeySet
	srv     *httptest.Server
	mu      sync.Mutex
	targets []string
	// export overrides the answer of /vos/export when set.
	export func(w http.ResponseWriter)
	// records overrides the answer of /vos/records when set.
	records func(w http.ResponseWriter)
	files   []fakeFile
	data    string
	purpose string
	// block, when set, holds every export call until it is closed.
	block chan struct{}
	// hangExport and hangFiles hold those calls until the caller gives up.
	hangExport, hangFiles bool
	// ignoreKind answers a call for a member without reporting
	// subject_kind, like a module that does not know members.
	ignoreKind bool
}

func newFakeModule(t *testing.T, s *testSigner, id string) *fakeModule {
	t.Helper()
	fm := &fakeModule{t: t, id: id, keys: modcall.KeySet{"k1": &s.priv.PublicKey}, data: `{"notes":["hello ` + id + `"]}`, purpose: "Purpose of " + id}
	fm.srv = httptest.NewServer(http.HandlerFunc(fm.serve))
	t.Cleanup(fm.srv.Close)
	return fm
}

func (fm *fakeModule) upstream() string { return fm.srv.URL }

func (fm *fakeModule) module() Module {
	return Module{ID: fm.id, Name: map[string]string{"de": "Modul " + fm.id, "en": "Module " + fm.id}, Upstream: fm.upstream()}
}

func (fm *fakeModule) calls() []string {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	return append([]string(nil), fm.targets...)
}

// exportBody is the answer of /vos/export for an account as the fake
// module sends it.
func (fm *fakeModule) exportBody() []byte { return fm.exportBodyFor("") }

// exportBodyFor is the answer of /vos/export for the subject_kind of the
// call: a member is reported back unless ignoreKind.
func (fm *fakeModule) exportBodyFor(kind string) []byte {
	type file struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Type   string `json:"type"`
		Size   int    `json:"size"`
		SHA256 string `json:"sha256"`
	}
	var files []file
	for _, f := range fm.files {
		sum := sha256.Sum256(f.Body)
		h := hex.EncodeToString(sum[:])
		if f.SHA256 != "" {
			h = f.SHA256
		}
		files = append(files, file{ID: f.ID, Name: f.Name, Type: "application/octet-stream", Size: len(f.Body), SHA256: h})
	}
	doc := map[string]any{"contract": "vos-export.v1", "module": fm.id, "data": json.RawMessage(fm.data)}
	if kind == modcall.SubjectMember && !fm.ignoreKind {
		doc["subject_kind"] = kind
	}
	if files != nil {
		doc["files"] = files
	}
	b, err := json.Marshal(doc)
	if err != nil {
		fm.t.Fatal(err)
	}
	return b
}

func (fm *fakeModule) recordsBody() []byte {
	t := func(s string) map[string]string { return map[string]string{"de": s + " (de)", "en": s + " (en)"} }
	doc := map[string]any{"contract": "vos-records.v1", "module": fm.id, "records": []any{map[string]any{
		"id": "notes", "storage": "notes", "purpose": t(fm.purpose), "data_categories": t("Notes"), "data_subjects": t("Members"),
		"legal_basis": t("Art. 6(1)(b)"), "retention": t("Until erased"), "retention_days": nil, "recipients": t("None"),
	}}}
	b, err := json.Marshal(doc)
	if err != nil {
		fm.t.Fatal(err)
	}
	return b
}

func (fm *fakeModule) serve(w http.ResponseWriter, r *http.Request) {
	if _, err := modcall.Verify(r, fm.keys, testIssuer, fm.id, time.Now()); err != nil {
		modcall.Reject(w)
		return
	}
	fm.mu.Lock()
	fm.targets = append(fm.targets, r.RequestURI)
	fm.mu.Unlock()
	jsonAnswer := func(status int, body []byte) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}
	switch {
	case r.URL.Path == modcall.ExportPath:
		if fm.block != nil {
			<-fm.block
		}
		if fm.hangExport {
			<-r.Context().Done()
			return
		}
		if fm.export != nil {
			fm.export(w)
			return
		}
		jsonAnswer(http.StatusOK, fm.exportBodyFor(r.URL.Query().Get("subject_kind")))
	case r.URL.Path == modcall.RecordsPath:
		if fm.records != nil {
			fm.records(w)
			return
		}
		jsonAnswer(http.StatusOK, fm.recordsBody())
	case strings.HasPrefix(r.URL.Path, modcall.ExportPath+"/files/"):
		if fm.hangFiles {
			<-r.Context().Done()
			return
		}
		id := strings.TrimPrefix(r.URL.Path, modcall.ExportPath+"/files/")
		for _, f := range fm.files {
			if f.ID == id {
				_, _ = w.Write(f.Body)
				return
			}
		}
		jsonAnswer(http.StatusNotFound, []byte(`{"error":"not_found"}`))
	default:
		jsonAnswer(http.StatusNotFound, []byte(`{"error":"not_found"}`))
	}
}

// fakeDir is the directory of persons.
type fakeDir struct {
	persons map[string]Person // by account and by member ID
	core    map[string]CoreData
	// err, when set, makes CoreData fail.
	err error
}

// OfAccount knows every account but those whose ID starts with "unknown".
func (d *fakeDir) OfAccount(_ context.Context, id string) (Person, error) {
	if p, ok := d.persons["a:"+id]; ok {
		return p, nil
	}
	if strings.HasPrefix(id, "unknown") {
		return Person{}, ErrNotFound
	}
	return Person{AccountID: id, DisplayName: id}, nil
}

func (d *fakeDir) OfMember(_ context.Context, id string) (Person, error) {
	if p, ok := d.persons["m:"+id]; ok {
		return p, nil
	}
	return Person{}, ErrNotFound
}

func (d *fakeDir) CoreData(_ context.Context, p Person) (CoreData, error) {
	if d.err != nil {
		return CoreData{}, d.err
	}
	return d.core[p.target().ID], nil
}

func (d *fakeDir) add(p Person, c CoreData) {
	if p.AccountID != "" {
		d.persons["a:"+p.AccountID] = p
	}
	if p.MemberID != "" {
		d.persons["m:"+p.MemberID] = p
	}
	d.core[p.target().ID] = c
}

// subjects returns a subject that needs escaping in a query.
type subjects struct{}

func (subjects) Subject(clientID, accountID string) string {
	return "sub " + clientID + "+" + accountID + "/=&"
}

// MemberPseudonym holds neither module nor member ID, as the real one.
func (subjects) MemberPseudonym(moduleID, memberID string) string {
	sum := sha256.Sum256([]byte(moduleID + "/" + memberID))
	return "pseudo " + hex.EncodeToString(sum[:8]) + "+/=&"
}

// clock is a settable time.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

type env struct {
	m     *Manager
	dir   string
	audit *audit.Log
	dirx  *fakeDir
	clock *clock
	logs  *syncWriter
	mods  []Module
	// memberMods are the modules that may know members without an account.
	memberMods []string
}

var testKey = bytes.Repeat([]byte{0x5a}, audit.KeySize)

// newEnv returns a manager over mods with a real audit log, a real
// modcall client and a log at debug level in env.logs.
func newEnv(t *testing.T, s *testSigner, mods ...Module) *env {
	t.Helper()
	return newEnvWith(t, s, nil, mods...)
}

// newEnvWith is newEnv with sections of the core data.
func newEnvWith(t *testing.T, s *testSigner, sections []Section, mods ...Module) *env {
	t.Helper()
	log, err := audit.New(storetest.New(t), audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	logs := &syncWriter{w: &bytes.Buffer{}}
	logger := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	e := &env{dir: filepath.Join(t.TempDir(), "exports"), audit: log, dirx: &fakeDir{persons: map[string]Person{}, core: map[string]CoreData{}},
		clock: &clock{t: time.Date(2026, 11, 4, 10, 0, 0, 0, time.UTC)}, logs: logs, mods: mods}
	e.m, err = New(Options{
		Dir: e.dir, Directory: e.dirx, Audit: log,
		Modules:       func(context.Context) ([]Module, error) { return e.mods, nil },
		MemberModules: func(context.Context) ([]string, error) { return e.memberMods, nil },
		Caller:        modcall.New(s, modcall.Options{Logger: logger, TotalTimeout: 5 * time.Second}),
		Subjects:      subjects{},
		Club: func(context.Context) (Club, error) {
			return Club{Name: "Imkerverein Test", Contact: "vorstand@verein.test"}, nil
		},
		Sections: sections,
		Now:      e.clock.now,
		Logger:   logger,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.m.Prepare(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		e.m.Run(ctx)
	})
	return e
}

type syncWriter struct {
	mu sync.Mutex
	w  *bytes.Buffer
}

func (s *syncWriter) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.String()
}

func (s *syncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}

// wait polls the job of p until it is ready or failed.
func (e *env) wait(t *testing.T, requester string, p Person) Status {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		st, err := e.m.Get(context.Background(), requester, p)
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if st.Status == StatusReady || st.Status == StatusFailed {
			return st
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("job did not finish")
	return Status{}
}

// run starts a job for p and returns its status and the ZIP entries.
func (e *env) run(t *testing.T, requester string, p Person) (Status, map[string][]byte) {
	t.Helper()
	if _, err := e.m.Start(context.Background(), requester, p); err != nil {
		t.Fatalf("Start: %v", err)
	}
	st := e.wait(t, requester, p)
	if st.Status != StatusReady {
		t.Fatalf("job = %+v, want ready", st)
	}
	return st, e.zip(t, requester, p)
}

func (e *env) zip(t *testing.T, requester string, p Person) map[string][]byte {
	t.Helper()
	f, _, err := e.m.Open(context.Background(), requester, p)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer f.Close()
	raw, err := io.ReadAll(f)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, zf := range zr.File {
		if _, dup := out[zf.Name]; dup {
			t.Fatalf("entry %s twice", zf.Name)
		}
		rc, err := zf.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		out[zf.Name] = b
	}
	return out
}

// auditEntries returns every audit record, oldest first.
func (e *env) auditEntries(t *testing.T) []audit.Record {
	t.Helper()
	recs, err := e.audit.List(context.Background(), audit.Filter{Limit: audit.MaxLimit})
	if err != nil {
		t.Fatal(err)
	}
	for i, j := 0, len(recs)-1; i < j; i, j = i+1, j-1 {
		recs[i], recs[j] = recs[j], recs[i]
	}
	return recs
}

func names(m map[string][]byte) string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return fmt.Sprint(out)
}
