package push

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/notify"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

var testKey = bytes.Repeat([]byte{7}, 32)

const publicURL = "https://verein.example"

// received is a request the fake push service got.
type received struct {
	path   string
	header http.Header
	body   []byte
}

// pushService is a push service on httptest: every endpoint host lands
// there. answer decides the reply.
type pushService struct {
	srv    *httptest.Server
	mu     sync.Mutex
	got    []received
	answer func(w http.ResponseWriter, r *http.Request)
}

func (p *pushService) requests() []received {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]received(nil), p.got...)
}

type env struct {
	t      *testing.T
	st     *store.Store
	now    time.Time
	ps     *pushService
	s      *Service
	notify *notify.Service
	logs   *bytes.Buffer
	// addrs is what the fake resolver answers for every host.
	addrs []netip.Addr
	n     int
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, st: storetest.New(t), now: time.Date(2026, 10, 25, 8, 0, 0, 0, time.UTC), logs: &bytes.Buffer{},
		addrs: []netip.Addr{netip.MustParseAddr("142.250.0.10")}}
	e.ps = &pushService{answer: func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusCreated) }}
	e.ps.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		e.ps.mu.Lock()
		e.ps.got = append(e.ps.got, received{path: r.URL.Path, header: r.Header.Clone(), body: body})
		answer := e.ps.answer
		e.ps.mu.Unlock()
		answer(w, r)
	}))
	t.Cleanup(e.ps.srv.Close)
	e.restart(testKey)
	return e
}

// restart builds new services on the same store, as a new start does.
func (e *env) restart(key []byte) {
	e.t.Helper()
	addr := e.ps.srv.Listener.Addr().String()
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, addr)
		},
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}}
	s, err := New(context.Background(), Options{
		Store: e.st, Key: key, PublicURL: publicURL, Client: client,
		LookupIP: func(context.Context, string) ([]netip.Addr, error) { return e.addrs, nil },
		Now:      func() time.Time { return e.now },
		Logger:   slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	if err != nil {
		e.t.Fatal(err)
	}
	e.s = s
	n, err := notify.New(notify.Options{Store: e.st, Rights: noRights{}, Push: s, Now: func() time.Time { return e.now }})
	if err != nil {
		e.t.Fatal(err)
	}
	e.notify = n
}

type noRights struct{}

func (noRights) HasRight(context.Context, string, access.Right) (bool, error) { return false, nil }

func (noRights) Guest(context.Context, string) (bool, error) { return false, nil }

func (noRights) GuestHosts(context.Context, string) ([]string, error) { return []string{}, nil }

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
		e.t.Fatalf("%s: %v", q, err)
	}
	return n
}

func (e *env) nextID() string {
	e.n++
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", e.n)
}

// account creates an account and returns its ID.
func (e *env) account() string {
	e.t.Helper()
	id := e.nextID()
	e.exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, 'A', '2026-01-01T00:00:00Z')`, id)
	return id
}

// device is the browser side of a subscription.
type device struct {
	priv     *ecdh.PrivateKey
	auth     []byte
	endpoint string
	id       string
}

func (d *device) sub(lang, label string) Subscription {
	return Subscription{Endpoint: d.endpoint, P256dh: d.priv.PublicKey().Bytes(), Auth: d.auth, Lang: lang, Label: label, ConsentVersion: ConsentVersion}
}

func (e *env) newDevice(host string) *device {
	e.t.Helper()
	priv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		e.t.Fatal(err)
	}
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	e.n++
	return &device{priv: priv, auth: auth, endpoint: fmt.Sprintf("https://%s/fcm/send/dev-%d", host, e.n)}
}

// subscribe subscribes a new device on fcm.googleapis.com for accountID.
func (e *env) subscribe(accountID, lang string) *device {
	e.t.Helper()
	d := e.newDevice("fcm.googleapis.com")
	id, err := e.s.Subscribe(context.Background(), accountID, d.sub(lang, "Firefox auf Android"))
	if err != nil {
		e.t.Fatal(err)
	}
	d.id = id
	return d
}

// send sends a notification from the core to accountID.
func (e *env) send(accountID string, importance notify.Importance, key string) {
	e.t.Helper()
	err := e.notify.Send(context.Background(), notify.Notification{To: notify.Recipient{AccountID: accountID}, Source: "core.test", Kind: "hint",
		Importance: importance, Title: map[string]string{"de": "Varroa-Kontrolle", "en": "Varroa check"},
		Text: map[string]string{"de": "Geheimer Text"}, Key: key})
	if err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) queued() int { return e.count(`SELECT count(*) FROM push_queue`) }

func (e *env) round() int {
	e.t.Helper()
	n, err := e.s.SendDue(context.Background())
	if err != nil {
		e.t.Fatal(err)
	}
	return n
}

// open decrypts a pushed body for d and returns its JSON fields.
func (e *env) open(d *device, body []byte) map[string]any {
	e.t.Helper()
	plain, err := decrypt(body, d.priv, d.auth)
	if err != nil {
		e.t.Fatalf("decrypt: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(plain, &m); err != nil {
		e.t.Fatalf("payload %q: %v", plain, err)
	}
	return m
}

// headerID identifies the account named in X-Test-Account.
type headerID struct{}

func (headerID) Identify(r *http.Request) (access.Principal, error) {
	if id := r.Header.Get("X-Test-Account"); id != "" {
		return access.Principal{ID: id}, nil
	}
	return access.Principal{}, access.ErrUnauthenticated
}

// do sends a request to the session API as accountID ("" for none).
func (e *env) do(method, path, accountID string, body any) (*httptest.ResponseRecorder, map[string]any) {
	e.t.Helper()
	h, err := NewHandler(e.s, headerID{})
	if err != nil {
		e.t.Fatal(err)
	}
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, r)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if accountID != "" {
		req.Header.Set("X-Test-Account", accountID)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	if s := strings.TrimSpace(rec.Body.String()); s != "" {
		if err := json.Unmarshal([]byte(s), &out); err != nil {
			e.t.Fatalf("%s %s: answer %q: %v", method, path, s, err)
		}
	}
	return rec, out
}
