package modmail

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/departments"
	"github.com/vereinos/vereinos/core/internal/mail"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// clock is a fake clock; sleep advances it.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func (c *clock) sleep(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.advance(d)
	return nil
}

type sent struct {
	msg mail.Message
	at  time.Time
}

// mailbox is a fake mailbox; fail returns the error of the next mail.
type mailbox struct {
	mu    sync.Mutex
	clock *clock
	fail  func(m mail.Message) error
	sent  []sent
}

func (m *mailbox) Send(_ context.Context, msg mail.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		if err := m.fail(msg); err != nil {
			return err
		}
	}
	m.sent = append(m.sent, sent{msg: msg, at: m.clock.now()})
	return nil
}

func (m *mailbox) mails() []sent {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]sent(nil), m.sent...)
}

// pseudonyms is a stand-in for oidc.Provider: base64url(SHA-256(module ‖
// 0 ‖ member)), 43 characters like the real ones.
type pseudonyms struct{}

func (pseudonyms) MemberPseudonym(module, member string) string {
	sum := sha256.Sum256([]byte(module + "\x00" + member))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// clients knows the modules beitraege (with core.mail.send and the kinds
// of mailKinds), imkerei (with core.mail.send, no kinds) and chat
// (without), all with the secret "s3cret".
type clients struct{}

// mailKinds are the kinds of mail beitraege declares.
var mailKinds = []manifest.MailKind{
	{Kind: "sepa.prenotification", Name: map[string]string{"de": "Vorabankündigung", "en": "Pre-notification"}},
	{Kind: "payment-reminder", Name: map[string]string{"de": "Zahlungserinnerung", "en": "Payment reminder"}},
}

func (clients) VerifyClient(_ context.Context, id, secret string) (oidc.Client, error) {
	if secret != "s3cret" {
		return oidc.Client{}, fmt.Errorf("verify: %w", oidc.ErrInvalidClient)
	}
	switch id {
	case "beitraege":
		return oidc.Client{ID: id, Manifest: &manifest.Manifest{ID: id, Permissions: []string{manifest.MailSend}, Provides: manifest.Provides{Mail: mailKinds}}}, nil
	case "imkerei":
		return oidc.Client{ID: id, Manifest: &manifest.Manifest{ID: id, Permissions: []string{manifest.MailSend}}}, nil
	case "chat":
		return oidc.Client{ID: id, Manifest: &manifest.Manifest{ID: id, Permissions: []string{manifest.NotificationsSend}}}, nil
	}
	return oidc.Client{}, fmt.Errorf("verify: %w", oidc.ErrInvalidClient)
}

type fixture struct {
	t       *testing.T
	ctx     context.Context
	st      *store.Store
	log     *audit.Log
	members *members.Service
	clock   *clock
	box     *mailbox
	logs    *bytes.Buffer
	// removed lists modules no longer installed with core.mail.send.
	removed map[string]bool
	// noManifests makes Options.Manifests return none, as after removing
	// the module.
	noManifests bool
	svc         *Service
	h           http.Handler
}

type syncWriter struct {
	mu sync.Mutex
	b  *bytes.Buffer
}

func (w *syncWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(p)
}

func newFixture(t *testing.T) *fixture {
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
	if _, err := st.DB().Exec(`UPDATE member_field_config SET fields = 'email'`); err != nil {
		t.Fatal(err)
	}
	c := &clock{t: time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)}
	f := &fixture{t: t, ctx: context.Background(), st: st, log: log, members: ms, clock: c, box: &mailbox{clock: c}, logs: &bytes.Buffer{}, removed: map[string]bool{}}
	f.svc = f.newService(nil)
	return f
}

func (f *fixture) newService(p *mail.Pacer) *Service {
	f.t.Helper()
	s, err := New(Options{Store: f.st, Log: f.log, Pseudonyms: pseudonyms{}, Addresses: f.members, Mailbox: f.box, Pacer: p,
		ClubName: func(context.Context) (string, error) { return "TSV Musterstadt", nil },
		ModuleName: func(_ context.Context, id, lang string) string {
			if id == "beitraege" {
				return map[string]string{"de": "Beiträge", "en": "Fees"}[lang]
			}
			return ""
		},
		MaySend: func(_ context.Context, id string) (bool, error) { return !f.removed[id], nil },
		Manifests: func(context.Context) ([]*manifest.Manifest, error) {
			if f.noManifests {
				return nil, nil
			}
			return []*manifest.Manifest{{ID: "beitraege", Permissions: []string{manifest.MailSend}, Provides: manifest.Provides{Mail: mailKinds}}}, nil
		},
		Now: f.clock.now, Sleep: f.clock.sleep, Logger: slog.New(slog.NewTextHandler(&syncWriter{b: f.logs}, &slog.HandlerOptions{Level: slog.LevelDebug}))})
	if err != nil {
		f.t.Fatal(err)
	}
	h, err := NewHandler(s, clients{})
	if err != nil {
		f.t.Fatal(err)
	}
	f.h = h
	return s
}

// member inserts a member with address email ("" for none) and returns its
// id.
func (f *fixture) member(given, email string) string {
	f.t.Helper()
	id := departments.NewID()
	var e any
	if email != "" {
		e = email
	}
	if _, err := f.st.DB().Exec(`INSERT INTO members (id, given_name, family_name, joined_on, email, created_at, updated_at)
		VALUES (?, ?, 'Muster', '2020-01-01', ?, '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z')`, id, given, e); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func pseudonym(module, member string) string { return pseudonyms{}.MemberPseudonym(module, member) }

// body is a valid message to member at module beitraege.
func body(member, key string) map[string]any {
	return map[string]any{
		"to":      map[string]string{"member": pseudonym("beitraege", member)},
		"subject": map[string]string{"de": "Vorabankündigung", "en": "Pre-notification"},
		"text":    map[string]string{"de": "Wir buchen am 1. Dezember 48,00 € ab.", "en": "We collect EUR 48.00 on 1 December."},
		"key":     key,
	}
}

type caller struct {
	module      string
	backchannel bool
	contentType string
}

var asModule = caller{module: "beitraege", backchannel: true, contentType: "application/json"}

func (f *fixture) do(req caller, method, path string, payload any) (int, map[string]any) {
	f.t.Helper()
	var raw []byte
	switch p := payload.(type) {
	case nil:
	case string:
		raw = []byte(p)
	default:
		var err error
		if raw, err = json.Marshal(p); err != nil {
			f.t.Fatal(err)
		}
	}
	r := httptest.NewRequest(method, path, bytes.NewReader(raw))
	if req.contentType != "" && payload != nil {
		r.Header.Set("Content-Type", req.contentType)
	}
	if req.module != "" {
		r.SetBasicAuth(req.module, "s3cret")
	}
	if req.backchannel {
		r = r.WithContext(oidc.WithModule(r.Context(), req.module))
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func (f *fixture) count(where string, args ...any) int {
	f.t.Helper()
	var n int
	if err := f.st.DB().QueryRow(`SELECT COUNT(*) FROM mail_module_messages `+where, args...).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

// drain runs steps until nothing is due.
func (f *fixture) drain(s *Service) {
	f.t.Helper()
	for range 10_000 {
		busy, err := s.Step(f.ctx)
		if err != nil {
			f.t.Fatal(err)
		}
		if !busy {
			return
		}
	}
	f.t.Fatal("the worker does not finish")
}

func (f *fixture) entries(action string) []audit.Record {
	f.t.Helper()
	rs, err := f.log.List(f.ctx, audit.Filter{Action: action})
	if err != nil {
		f.t.Fatal(err)
	}
	return rs
}

func contains(s string, subs ...string) string {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return sub
		}
	}
	return ""
}
