package clubimport

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/departments"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// testAuth reads the account from X-Test-Account and the fresh session
// from X-Test-Fresh; rights holds the rights per account.
type testAuth struct{ rights map[string][]access.Right }

func (a testAuth) Authorize(r *http.Request, right access.Right) (access.Principal, error) {
	id := r.Header.Get("X-Test-Account")
	if id == "" {
		return access.Principal{}, access.ErrUnauthenticated
	}
	for _, have := range a.rights[id] {
		if have == right {
			return access.Principal{ID: id, Fresh: r.Header.Get("X-Test-Fresh") == "1"}, nil
		}
	}
	return access.Principal{}, access.ErrForbidden
}

// Identify is Authorize without a right.
func (a testAuth) Identify(r *http.Request) (access.Principal, error) {
	id := r.Header.Get("X-Test-Account")
	if id == "" {
		return access.Principal{}, access.ErrUnauthenticated
	}
	return access.Principal{ID: id, Fresh: r.Header.Get("X-Test-Fresh") == "1"}, nil
}

func (a testAuth) HasRight(_ context.Context, id string, right access.Right) (bool, error) {
	for _, have := range a.rights[id] {
		if have == right {
			return true, nil
		}
	}
	return false, nil
}

// syncBuffer is a bytes.Buffer safe for the concurrent writes of a logger.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

const (
	admin  = "aaaaaaaa-0000-4000-8000-000000000001"
	reader = "aaaaaaaa-0000-4000-8000-000000000002"
	other  = "aaaaaaaa-0000-4000-8000-000000000003"
)

var by = audit.Actor{Type: audit.ActorUser, ID: admin}

type env struct {
	t       *testing.T
	st      *store.Store
	members *members.Service
	depts   *departments.Service
	log     *audit.Log
	logs    *syncBuffer
	now     time.Time
	s       *Service
	auth    testAuth
	h       *Handler
}

// newEnv builds a service on a migrated store with the accounts admin
// (core.members.write), reader (core.members.read only) and other (no
// right). members.Service reads the real clock, so tests take their dates
// from year(); members are kept 3 years after leaving.
func newEnv(t *testing.T) *env {
	t.Helper()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: make([]byte, audit.KeySize)})
	if err != nil {
		t.Fatal(err)
	}
	ms, err := members.New(st, log, 3)
	if err != nil {
		t.Fatal(err)
	}
	ds, err := departments.New(st, log, 3)
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, st: st, members: ms, depts: ds, log: log, logs: &syncBuffer{}, now: time.Now()}
	for _, id := range []string{admin, reader, other} {
		if _, err := st.DB().Exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, ?, '2026-01-01T00:00:00Z')`, id, id); err != nil {
			t.Fatal(err)
		}
	}
	e.s, err = New(Options{Store: st, Members: ms, Departments: ds, Now: func() time.Time { return e.now },
		Logger: slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))})
	if err != nil {
		t.Fatal(err)
	}
	e.auth = testAuth{rights: map[string][]access.Right{admin: {access.MembersRead, access.MembersWrite}, reader: {access.MembersRead}}}
	if e.h, err = NewHandler(e.s, e.auth); err != nil {
		t.Fatal(err)
	}
	return e
}

// add creates a member, with leftOn "" an active one.
func (e *env) add(given, family, joined, leftOn string) members.Member {
	e.t.Helper()
	m, err := e.members.Create(context.Background(), by, members.NewMember{GivenName: given, FamilyName: family, JoinedOn: joined})
	if err != nil {
		e.t.Fatal(err)
	}
	if leftOn != "" {
		if m, err = e.members.Leave(context.Background(), by, m.ID, leftOn); err != nil {
			e.t.Fatal(err)
		}
	}
	return m
}

// form is a multipart request body; fields go first, the file last.
type form struct {
	file    string
	noFile  bool
	mapping string
	sep     *string
	digest  string
	extra   map[string]string
}

func (f form) body(t *testing.T) (io.Reader, string) {
	t.Helper()
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	write := func(name, v string) {
		if err := mw.WriteField(name, v); err != nil {
			t.Fatal(err)
		}
	}
	if f.mapping != "" {
		write("mapping", f.mapping)
	}
	if f.sep != nil {
		write("sep", *f.sep)
	}
	if f.digest != "" {
		write("digest", f.digest)
	}
	for k, v := range f.extra {
		write(k, v)
	}
	if !f.noFile {
		fw, err := mw.CreateFormFile("file", "Mitglieder.csv")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fw.Write([]byte(f.file))
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	return &b, mw.FormDataContentType()
}

// send sends a request as account (none if ""), fresh or not.
func (e *env) send(account string, fresh bool, method, path string, body io.Reader, contentType string) *httptest.ResponseRecorder {
	e.t.Helper()
	r := httptest.NewRequest(method, path, body)
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	if account != "" {
		r.Header.Set("X-Test-Account", account)
	}
	if fresh {
		r.Header.Set("X-Test-Fresh", "1")
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, r)
	if rec.Header().Get("Cache-Control") != "no-store" {
		e.t.Fatalf("%s %s without no-store", method, path)
	}
	return rec
}

// post sends f to path as admin in a fresh session.
func (e *env) post(path string, f form) *httptest.ResponseRecorder {
	e.t.Helper()
	body, ct := f.body(e.t)
	return e.send(admin, true, "POST", path, body, ct)
}

// json sends a JSON body (none if "") as account.
func (e *env) json(account, method, path, body string) *httptest.ResponseRecorder {
	e.t.Helper()
	var rd io.Reader
	ct := ""
	if body != "" {
		rd, ct = strings.NewReader(body), "application/json"
	}
	return e.send(account, false, method, path, rd, ct)
}

// preview posts f to the preview and decodes the answer.
func (e *env) preview(f form) previewJSON {
	e.t.Helper()
	rec := e.post(Prefix+"/members/preview", f)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("preview: %d %s", rec.Code, rec.Body)
	}
	var p previewJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		e.t.Fatal(err)
	}
	return p
}

type previewJSON struct {
	Sep              string            `json:"sep"`
	Header           []string          `json:"header"`
	Mapping          map[string]string `json:"mapping"`
	Missing          []string          `json:"missing"`
	Rows             int               `json:"rows"`
	New              int               `json:"new"`
	UnknownID        int               `json:"unknown_id"`
	Updated          int               `json:"updated"`
	Unchanged        int               `json:"unchanged"`
	Existing         int               `json:"existing"`
	Invalid          int               `json:"invalid"`
	Departments      int               `json:"departments"`
	Errors           []RowError        `json:"errors"`
	ErrorsTruncated  bool              `json:"errors_truncated"`
	Changes          []Change          `json:"changes"`
	ChangesTruncated bool              `json:"changes_truncated"`
	Sample           [][]string        `json:"sample"`
	Digest           string            `json:"digest"`
}

// snapshot is the member register and the audit log as text.
func (e *env) snapshot() string {
	e.t.Helper()
	var b strings.Builder
	for _, q := range []string{
		`SELECT id || given_name || family_name || joined_on || IFNULL(left_on, '') FROM members ORDER BY id`,
		`SELECT seq || action FROM audit_log ORDER BY seq`,
	} {
		rows, err := e.st.DB().Query(q)
		if err != nil {
			e.t.Fatal(err)
		}
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				e.t.Fatal(err)
			}
			b.WriteString(s + "\n")
		}
		if err := rows.Close(); err != nil {
			e.t.Fatal(err)
		}
	}
	return b.String()
}

// entries returns the audit entries with action, oldest first.
func (e *env) entries(action string) []audit.Record {
	e.t.Helper()
	recs, err := e.log.List(context.Background(), audit.Filter{Action: action, Limit: audit.MaxLimit})
	if err != nil {
		e.t.Fatal(err)
	}
	for i, j := 0, len(recs)-1; i < j; i, j = i+1, j-1 {
		recs[i], recs[j] = recs[j], recs[i]
	}
	return recs
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var v struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &v)
	return v.Error
}

func ptr(s string) *string { return &s }

// year returns the current year plus delta as YYYY.
func year(delta int) string { return fmt.Sprint(time.Now().Year() + delta) }
