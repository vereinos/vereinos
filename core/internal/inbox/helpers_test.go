package inbox

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/notify"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/pace/pacetest"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

var testKey = bytes.Repeat([]byte{7}, KeySize)

// noRights: nobody holds a right (notify only asks for module visibility).
type noRights struct{}

func (noRights) HasRight(context.Context, string, access.Right) (bool, error) { return false, nil }

func (noRights) Guest(context.Context, string) (bool, error) { return false, nil }

func (noRights) GuestHosts(context.Context, string) ([]string, error) { return []string{}, nil }

// sender records the hints and can fail on demand.
type sender struct {
	n    *notify.Service
	mu   sync.Mutex
	fail error
	sent int
	// during runs at the start of every send.
	during func()
}

func (s *sender) Send(ctx context.Context, n notify.Notification) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.during != nil {
		s.during()
	}
	if s.fail != nil {
		return s.fail
	}
	s.sent++
	return s.n.Send(ctx, n)
}

// headerID identifies the account named in X-Test-Account; its session is
// fresh unless X-Test-Stale is set.
type headerID struct{}

func (headerID) Identify(r *http.Request) (access.Principal, error) {
	if id := r.Header.Get("X-Test-Account"); id != "" {
		return access.Principal{ID: id, Fresh: r.Header.Get("X-Test-Stale") == ""}, nil
	}
	return access.Principal{}, access.ErrUnauthenticated
}

// headerAuthz grants the rights listed in X-Test-Rights.
type headerAuthz struct{}

func (headerAuthz) Authorize(r *http.Request, right access.Right) (access.Principal, error) {
	p, err := headerID{}.Identify(r)
	if err != nil {
		return p, err
	}
	if !slices.Contains(strings.Split(r.Header.Get("X-Test-Rights"), ","), string(right)) {
		return access.Principal{}, access.ErrForbidden
	}
	return p, nil
}

// fakeClients knows the modules of env by ID, each with secret "secret-<id>".
type fakeClients struct{ e *env }

func (f fakeClients) VerifyClient(_ context.Context, id, secret string) (oidc.Client, error) {
	m, ok := f.e.modules[id]
	if !ok || secret != "secret-"+id {
		return oidc.Client{}, oidc.ErrInvalidClient
	}
	return oidc.Client{ID: id, Manifest: m}, nil
}

func (fakeClients) Subject(clientID, accountID string) string { return subject(clientID, accountID) }

func subject(clientID, accountID string) string {
	sum := sha256.Sum256([]byte(clientID + "\x00" + accountID))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

type env struct {
	t       *testing.T
	st      *store.Store
	log     *audit.Log
	notify  *notify.Service
	send    *sender
	s       *Service
	dir     string
	now     time.Time
	quotaMB int
	modules map[string]*manifest.Manifest
	logs    *bytes.Buffer
	n       int
}

func verein() *manifest.Manifest {
	return &manifest.Manifest{
		ID: "verwaltung", Version: "2026.10.0", Name: map[string]string{"de": "Vereinsverwaltung", "en": "Club office"},
		Image: "ghcr.io/vereinos/vereinos-verwaltung", Permissions: []string{manifest.InboxDeliver},
		Resources: manifest.Resources{MemoryMB: 64, CPU: 0.5},
	}
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, st: storetest.New(t), dir: filepath.Join(t.TempDir(), "inbox"), now: time.Date(2026, 10, 25, 8, 0, 0, 0, time.UTC),
		logs: &bytes.Buffer{}}
	// Files are read-only; Windows does not remove those with the directory.
	// Only files: a directory without its execute bit cannot be emptied.
	t.Cleanup(func() {
		_ = filepath.WalkDir(e.dir, func(path string, d fs.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() {
				_ = os.Chmod(path, 0o600)
			}
			return nil
		})
	})
	quiet := verein()
	quiet.ID, quiet.Permissions = "still", []string{manifest.NotificationsSend}
	e.modules = map[string]*manifest.Manifest{"verwaltung": verein(), "still": quiet}
	var err error
	if e.log, err = audit.New(e.st, audit.Options{Key: testKey}); err != nil {
		t.Fatal(err)
	}
	if e.notify, err = notify.New(notify.Options{Store: e.st, Rights: noRights{}, Now: func() time.Time { return e.now }}); err != nil {
		t.Fatal(err)
	}
	e.send = &sender{n: e.notify}
	e.restart()
	return e
}

// restart builds a new service on the same store and directory, as a new
// start of the core does.
func (e *env) restart() {
	e.t.Helper()
	s, err := New(Options{Store: e.st, Audit: e.log, Key: testKey, Dir: e.dir, QuotaMB: e.quotaMB, Sender: e.send,
		Now: func() time.Time { return e.now }, Logger: slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))})
	if err != nil {
		e.t.Fatal(err)
	}
	e.s = s
}

func (e *env) exec(q string, args ...any) {
	e.t.Helper()
	if _, err := e.st.DB().Exec(q, args...); err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
}

func (e *env) count(q string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.st.DB().QueryRow(q, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *env) id() string {
	e.n++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", e.n)
}

// member creates a member; left is "" or the leaving date.
func (e *env) member(left string) string {
	e.t.Helper()
	id := e.id()
	var leftOn any
	if left != "" {
		leftOn = left
	}
	e.exec(`INSERT INTO members (id, given_name, family_name, joined_on, left_on, created_at, updated_at)
		VALUES (?, 'Erika', ?, '2020-01-01', ?, '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z')`, id, "Muster"+id[len(id)-2:], leftOn)
	return id
}

// account creates an account of member (or of nobody with "").
func (e *env) account(member string) string {
	e.t.Helper()
	id := e.id()
	var m any
	if member != "" {
		m = member
	}
	e.exec(`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES (?, 'Erika', '2026-01-01T00:00:00Z', ?)`, id, m)
	return id
}

func (e *env) lock(accountID string) {
	e.t.Helper()
	e.exec(`UPDATE accounts SET disabled_at = '2026-10-01T00:00:00Z', disabled_reason = 'admin' WHERE id = ?`, accountID)
}

func (e *env) consent(member string) {
	e.t.Helper()
	if err := e.st.Tx(context.Background(), func(tx *sql.Tx) error {
		_, err := e.s.setConsentTx(context.Background(), tx, member, true, RecordedAdmin)
		return err
	}); err != nil {
		e.t.Fatal(err)
	}
}

// person is a member with an account and, if consent, a consent.
func (e *env) person(consent bool) (member, account string) {
	e.t.Helper()
	member = e.member("")
	account = e.account(member)
	if consent {
		e.consent(member)
	}
	return member, account
}

func pdf(content string) []byte { return []byte("%PDF-1.7\n" + content + "\n%%EOF\n") }

func (e *env) moduleHandler() http.Handler {
	e.t.Helper()
	h, err := NewModuleHandler(e.s, fakeClients{e})
	if err != nil {
		e.t.Fatal(err)
	}
	h.floor = pacetest.None()
	return h
}

func (e *env) handler() http.Handler {
	e.t.Helper()
	h, err := NewHandler(e.s, headerID{}, headerAuthz{})
	if err != nil {
		e.t.Fatal(err)
	}
	return h
}

type resp struct {
	status int
	header http.Header
	raw    []byte
	body   map[string]any
}

func (r resp) str(k string) string { s, _ := r.body[k].(string); return s }

func do(t *testing.T, h http.Handler, req *http.Request) resp {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	r := resp{status: rec.Code, header: rec.Header(), raw: rec.Body.Bytes()}
	_ = json.Unmarshal(rec.Body.Bytes(), &r.body)
	return r
}

// meta returns valid meta to all active members; over replaces or, with
// nil, removes fields.
func meta(over map[string]any) map[string]any {
	m := map[string]any{
		"to":       map[string]any{"members": "active"},
		"kind":     "invitation",
		"title":    map[string]any{"de": "Einladung zur Mitgliederversammlung", "en": "Invitation to the general meeting"},
		"filename": "Einladung MV 2027.pdf",
		"key":      "mv-2027",
	}
	for k, v := range over {
		if v == nil {
			delete(m, k)
		} else {
			m[k] = v
		}
	}
	return m
}

// uploadReq builds the multipart request; meta may be a map or raw string.
func uploadReq(t *testing.T, metaPart any, file []byte, auth func(*http.Request)) *http.Request {
	t.Helper()
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	if metaPart != nil {
		raw, ok := metaPart.(string)
		if !ok {
			data, err := json.Marshal(metaPart)
			if err != nil {
				t.Fatal(err)
			}
			raw = string(data)
		}
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", `form-data; name="meta"`)
		h.Set("Content-Type", "application/json")
		w, _ := mw.CreatePart(h)
		_, _ = w.Write([]byte(raw))
	}
	if file != nil {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", `form-data; name="file"; filename="x.pdf"`)
		h.Set("Content-Type", "application/pdf")
		w, _ := mw.CreatePart(h)
		_, _ = w.Write(file)
	}
	_ = mw.Close()
	req := httptest.NewRequest("POST", DocumentsPath, &b)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if auth != nil {
		auth(req)
	}
	return req
}

func basic(id, secret string) func(*http.Request) {
	return func(r *http.Request) { r.SetBasicAuth(url.QueryEscape(id), url.QueryEscape(secret)) }
}

var moduleAuth = basic("verwaltung", "secret-verwaltung")

// deliver posts meta(over) with file as the module and wants 202; it
// returns the document ID.
func (e *env) deliver(over map[string]any, file []byte) string {
	e.t.Helper()
	r := do(e.t, e.moduleHandler(), uploadReq(e.t, meta(over), file, moduleAuth))
	if r.status != http.StatusAccepted {
		e.t.Fatalf("deliver: %d %s", r.status, r.raw)
	}
	return r.str("id")
}

// deliveryOf returns the delivery of document to member.
func (e *env) deliveryOf(document, member string) string {
	e.t.Helper()
	var id string
	if err := e.st.DB().QueryRow(`SELECT id FROM inbox_deliveries WHERE document_id = ? AND member_id = ?`, document, member).Scan(&id); err != nil {
		e.t.Fatalf("delivery of %s: %v", member, err)
	}
	return id
}

func (e *env) events(delivery, event string) int {
	e.t.Helper()
	return e.count(`SELECT count(*) FROM inbox_events WHERE delivery_id = ? AND event = ?`, delivery, event)
}

// get sends a GET of the member or board API as account with rights.
func (e *env) get(path, account string, rights ...string) resp {
	e.t.Helper()
	return e.call("GET", path, account, nil, rights...)
}

func (e *env) call(method, path, account string, body any, rights ...string) resp {
	e.t.Helper()
	var data []byte
	if body != nil {
		var err error
		if data, err = json.Marshal(body); err != nil {
			e.t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if account != "" {
		req.Header.Set("X-Test-Account", account)
	}
	req.Header.Set("X-Test-Rights", strings.Join(rights, ","))
	return do(e.t, e.handler(), req)
}

func (e *env) files() []string {
	e.t.Helper()
	entries, err := os.ReadDir(e.dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		e.t.Fatal(err)
	}
	var out []string
	for _, en := range entries {
		out = append(out, en.Name())
	}
	return out
}

func (e *env) verify() Report {
	e.t.Helper()
	rep, err := Verify(context.Background(), e.st.DB(), testKey, e.dir)
	if err != nil {
		e.t.Fatal(err)
	}
	return rep
}
