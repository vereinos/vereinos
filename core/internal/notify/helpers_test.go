package notify

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

const moduleURL = "https://imkerei-k7m2qx9a.verein.example/"

// rightsMap grants each account the rights listed for it.
type rightsMap map[string][]access.Right

func (r rightsMap) HasRight(_ context.Context, id string, right access.Right) (bool, error) {
	return slices.Contains(r[id], right), nil
}

// Guest: an account whose ID starts with "guest" is a guest.
func (r rightsMap) Guest(_ context.Context, id string) (bool, error) {
	return strings.HasPrefix(id, "guest"), nil
}

// GuestHosts: every guest has the host "host-hans".
func (r rightsMap) GuestHosts(_ context.Context, id string) ([]string, error) {
	if strings.HasPrefix(id, "guest") {
		return []string{"host-hans"}, nil
	}
	return []string{}, nil
}

// headerID identifies the account named in X-Test-Account.
type headerID struct{}

func (headerID) Identify(r *http.Request) (access.Principal, error) {
	if id := r.Header.Get("X-Test-Account"); id != "" {
		return access.Principal{ID: id}, nil
	}
	return access.Principal{}, access.ErrUnauthenticated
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
	s       *Service
	now     time.Time
	rights  rightsMap
	modules map[string]*manifest.Manifest
	logs    *bytes.Buffer
	n       int
}

func imkerei() *manifest.Manifest {
	return &manifest.Manifest{
		ID: "imkerei", Version: "2026.10.0", Name: map[string]string{"de": "Imkerei", "en": "Beekeeping"}, Image: "ghcr.io/vereinos/vereinos-imkerei",
		Permissions: []string{manifest.NotificationsSend},
		Provides: manifest.Provides{Rights: []string{"imkerei.staende.lesen"}, Notifications: []manifest.NotificationKind{
			{Kind: "varroa.check", Name: map[string]string{"de": "Varroa-Kontrolle", "en": "Varroa check"}},
			{Kind: "feed", Name: map[string]string{"de": "Füttern", "en": "Feeding"}},
		}},
		Resources: manifest.Resources{MemoryMB: 64, CPU: 0.5},
	}
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, st: storetest.New(t), now: time.Date(2026, 10, 25, 8, 0, 0, 0, time.UTC), rights: rightsMap{}, logs: &bytes.Buffer{}}
	brett := imkerei()
	brett.ID, brett.Name, brett.Provides.Rights = "brett", map[string]string{"en": "Notice board"}, nil
	brett.Provides.Notifications = []manifest.NotificationKind{{Kind: "posted", Name: map[string]string{"de": "Neuer Aushang", "en": "New notice"}}}
	quiet := imkerei()
	quiet.ID, quiet.Permissions, quiet.Provides.Notifications = "still", nil, nil
	e.modules = map[string]*manifest.Manifest{"imkerei": imkerei(), "brett": brett, "still": quiet}
	s, err := New(Options{
		Store: e.st, Rights: e.rights,
		Modules: func(context.Context) ([]*manifest.Manifest, error) {
			out := []*manifest.Manifest{}
			for _, id := range []string{"brett", "imkerei", "still"} {
				out = append(out, e.modules[id])
			}
			return out, nil
		},
		ModuleURLs: func() map[string]string { return map[string]string{"imkerei": moduleURL} },
		Now:        func() time.Time { return e.now },
		Logger:     slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	if err != nil {
		t.Fatal(err)
	}
	e.s = s
	return e
}

func (e *env) exec(q string, args ...any) {
	e.t.Helper()
	if _, err := e.st.DB().Exec(q, args...); err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
}

// account creates an account and returns its ID; member links it to a new
// member if true.
func (e *env) account(member bool) (accountID, memberID string) {
	e.t.Helper()
	e.n++
	accountID = fmt.Sprintf("00000000-0000-4000-8000-%012d", e.n)
	var mid any
	if member {
		e.n++
		memberID = fmt.Sprintf("00000000-0000-4000-8000-%012d", e.n)
		e.exec(`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at)
			VALUES (?, 'E', 'M', '2020-01-01', '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z')`, memberID)
		mid = memberID
	}
	e.exec(`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES (?, 'A', '2026-01-01T00:00:00Z', ?)`, accountID, mid)
	return accountID, memberID
}

// member creates a member without an account.
func (e *env) member() string {
	e.t.Helper()
	e.n++
	id := fmt.Sprintf("00000000-0000-4000-8000-%012d", e.n)
	e.exec(`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at)
		VALUES (?, 'E', 'M', '2020-01-01', '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z')`, id)
	return id
}

func (e *env) role(id string, accounts ...string) {
	e.t.Helper()
	e.exec(`INSERT INTO roles (id, name, created_at, updated_at) VALUES (?, ?, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z') ON CONFLICT (id) DO NOTHING`, id, id)
	for _, a := range accounts {
		e.exec(`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES (?, ?, '2026-01-01T00:00:00Z')`, a, id)
	}
}

// lock locks an account the way auth does: roles first.
func (e *env) lock(accountID string) {
	e.t.Helper()
	e.exec(`DELETE FROM role_assignments WHERE principal_id = ?`, accountID)
	e.exec(`UPDATE accounts SET disabled_at = '2026-10-01T00:00:00Z', disabled_reason = 'admin' WHERE id = ?`, accountID)
}

func (e *env) mute(accountID, source, kind string) {
	e.t.Helper()
	e.exec(`INSERT INTO notification_mutes (account_id, source, kind) VALUES (?, ?, ?)`, accountID, source, kind)
}

// count returns the notifications of accountID ("" for all).
func (e *env) count(accountID string) int {
	e.t.Helper()
	var n int
	if err := e.st.DB().QueryRow(`SELECT count(*) FROM notifications WHERE ? = '' OR account_id = ?`, accountID, accountID).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *env) keys() int {
	e.t.Helper()
	var n int
	if err := e.st.DB().QueryRow(`SELECT count(*) FROM notification_keys`).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// note returns a valid notification from the core to r with key.
func note(r Recipient, key string) Notification {
	return Notification{To: r, Source: "core.test", Kind: "hint", Title: map[string]string{"de": "Hallo", "en": "Hello"}, Key: key}
}

func (e *env) send(n Notification) {
	e.t.Helper()
	if err := e.s.Send(context.Background(), n); err != nil {
		e.t.Fatalf("Send: %v", err)
	}
}
