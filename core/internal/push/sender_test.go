package push

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/inbox"
	"github.com/vereinos/vereinos/core/internal/notify"
)

func (e *env) answer(f func(w http.ResponseWriter, r *http.Request)) {
	e.ps.mu.Lock()
	e.ps.answer = f
	e.ps.mu.Unlock()
}

func status(code int, header ...string) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		for i := 0; i+1 < len(header); i += 2 {
			w.Header().Set(header[i], header[i+1])
		}
		w.WriteHeader(code)
	}
}

func (e *env) nextAt() (attempts int, next time.Time) {
	e.t.Helper()
	var s string
	if err := e.st.DB().QueryRow(`SELECT attempts, next_at FROM push_queue`).Scan(&attempts, &s); err != nil {
		e.t.Fatal(err)
	}
	next, err := parseTime(s)
	if err != nil {
		e.t.Fatal(err)
	}
	return attempts, next
}

func TestSendHeadersAndPayload(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	de := e.subscribe(acc, "de")
	en := e.subscribe(acc, "en-GB")
	e.send(acc, notify.High, "k1")
	if e.queued() != 2 {
		t.Fatalf("queued %d", e.queued())
	}
	if n := e.round(); n != 2 {
		t.Fatalf("sent %d", n)
	}
	reqs := e.ps.requests()
	if len(reqs) != 2 {
		t.Fatalf("%d requests", len(reqs))
	}
	var id string
	if err := e.st.DB().QueryRow(`SELECT id FROM notifications`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	titles := map[string]string{}
	for _, r := range reqs {
		h := r.header
		if h.Get("Content-Encoding") != "aes128gcm" || h.Get("TTL") != "86400" || h.Get("Urgency") != "high" ||
			h.Get("Content-Type") != "application/octet-stream" {
			t.Fatalf("headers %v", h)
		}
		claims := verifyVAPID(t, h.Get("Authorization"))
		if claims["aud"] != "https://fcm.googleapis.com" || claims["sub"] != publicURL {
			t.Fatalf("claims %v", claims)
		}
		d := de
		if strings.HasSuffix(en.endpoint, r.path) {
			d = en
		}
		m := e.open(d, r.body)
		if len(m) != 3 || m["url"] != NotificationsPath || m["tag"] != id {
			t.Fatalf("payload %v", m)
		}
		titles[d.id] = m["title"].(string)
		if bytes.Contains(r.body, []byte("Geheimer")) {
			t.Fatal("text in the body")
		}
	}
	if titles[de.id] != "Varroa-Kontrolle" || titles[en.id] != "Varroa check" {
		t.Fatalf("titles %v", titles)
	}
	if e.queued() != 0 {
		t.Fatal("queue not empty")
	}
	if n := e.count(`SELECT count(*) FROM push_subscriptions WHERE last_success_at = ?`, formatTime(e.now)); n != 2 {
		t.Fatalf("last_success_at set on %d", n)
	}

	// Normal importance: Urgency normal; a link goes along.
	e.ps.mu.Lock()
	e.ps.got = nil
	e.ps.mu.Unlock()
	if err := e.notify.Send(context.Background(), notify.Notification{To: notify.Recipient{AccountID: acc}, Source: "core.test", Kind: "hint",
		Title: map[string]string{"fr": "Bonjour"}, URL: "/postfach/x", Key: "k2"}); err != nil {
		t.Fatal(err)
	}
	e.round()
	for _, r := range e.ps.requests() {
		if r.header.Get("Urgency") != "normal" {
			t.Fatalf("urgency %q", r.header.Get("Urgency"))
		}
		d := de
		if strings.HasSuffix(en.endpoint, r.path) {
			d = en
		}
		if m := e.open(d, r.body); m["url"] != "/postfach/x" || m["title"] != "Bonjour" {
			t.Fatalf("payload %v", m)
		}
	}
}

func TestPickTitle(t *testing.T) {
	for _, tc := range []struct {
		title map[string]string
		lang  string
		want  string
	}{
		{map[string]string{"de": "Hallo", "en": "Hello"}, "en", "Hello"},
		{map[string]string{"de": "Hallo", "en": "Hello"}, "en-US", "Hello"},
		{map[string]string{"de": "Hallo", "en": "Hello"}, "fr", "Hallo"},
		{map[string]string{"en": "Hello", "nl": "Hallo"}, "fr", "Hello"},
		{map[string]string{"pl": "Cześć", "nl": "Hallo"}, "fr", "Hallo"},
	} {
		if got := pickTitle(tc.title, tc.lang); got != tc.want {
			t.Errorf("pickTitle(%v, %s) = %q, want %q", tc.title, tc.lang, got, tc.want)
		}
	}
}

func TestLowIsNotPushed(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	e.subscribe(acc, "de")
	e.send(acc, notify.Low, "k1")
	if e.queued() != 0 {
		t.Fatalf("low queued %d", e.queued())
	}
	if e.count(`SELECT count(*) FROM notifications`) != 1 {
		t.Fatal("not stored")
	}
}

func TestMutedAndLockedGetNoPush(t *testing.T) {
	e := newEnv(t)
	muted, locked := e.account(), e.account()
	e.subscribe(muted, "de")
	e.subscribe(locked, "de")
	e.exec(`INSERT INTO notification_mutes (account_id, source, kind) VALUES (?, 'core.test', '*')`, muted)
	e.send(muted, notify.Normal, "k1")
	if e.queued() != 0 {
		t.Fatal("muted notification queued")
	}
	// Locked after the notification was queued: dropped without a request.
	e.send(locked, notify.Normal, "k2")
	e.exec(`UPDATE accounts SET disabled_at = '2026-10-25T08:00:00Z', disabled_reason = 'admin' WHERE id = ?`, locked)
	if n := e.round(); n != 0 || len(e.ps.requests()) != 0 || e.queued() != 0 {
		t.Fatalf("sent %d, requests %d, queued %d", n, len(e.ps.requests()), e.queued())
	}
	// Locked already: nothing stored, nothing queued.
	e.send(locked, notify.Normal, "k3")
	if e.queued() != 0 {
		t.Fatal("queued for a locked account")
	}
}

// Only devices with the current consent get a push: an outdated one is
// not enqueued, and what still waits for it goes without a request.
func TestOutdatedConsentGetsNoPush(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	old := e.subscribe(acc, "de")
	cur := e.subscribe(acc, "de")
	e.exec(`UPDATE push_subscriptions SET consent_version = 0 WHERE id = ?`, old.id)
	e.send(acc, notify.Normal, "k1")
	if n := e.count(`SELECT count(*) FROM push_queue WHERE subscription_id = ?`, cur.id); e.queued() != 1 || n != 1 {
		t.Fatalf("queued %d, for the current device %d", e.queued(), n)
	}
	// Queued while current, outdated before it was sent.
	e.exec(`UPDATE push_subscriptions SET consent_version = 0 WHERE id = ?`, cur.id)
	if n := e.round(); n != 0 || len(e.ps.requests()) != 0 || e.queued() != 0 {
		t.Fatalf("sent %d, requests %d, queued %d", n, len(e.ps.requests()), e.queued())
	}
	if e.count(`SELECT count(*) FROM push_subscriptions`) != 2 {
		t.Fatal("an outdated device was deleted")
	}
}

func TestReadNotificationIsNotSent(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	e.subscribe(acc, "de")
	e.send(acc, notify.Normal, "k1")
	if err := e.notify.MarkAllRead(context.Background(), acc); err != nil {
		t.Fatal(err)
	}
	if n := e.round(); n != 0 || len(e.ps.requests()) != 0 || e.queued() != 0 {
		t.Fatalf("sent %d, requests %d, queued %d", n, len(e.ps.requests()), e.queued())
	}
}

func TestGoneDeletesDevice(t *testing.T) {
	for _, code := range []int{http.StatusGone, http.StatusNotFound} {
		e := newEnv(t)
		acc := e.account()
		d := e.subscribe(acc, "de")
		keep := e.subscribe(acc, "de")
		e.send(acc, notify.Normal, "k1")
		e.answer(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(d.endpoint, r.URL.Path) {
				w.WriteHeader(code)
				return
			}
			w.WriteHeader(http.StatusCreated)
		})
		e.round()
		if e.count(`SELECT count(*) FROM push_subscriptions WHERE id = ?`, d.id) != 0 {
			t.Fatalf("%d: device left", code)
		}
		if e.count(`SELECT count(*) FROM push_subscriptions WHERE id = ?`, keep.id) != 1 || e.queued() != 0 {
			t.Fatalf("%d: other device or queue wrong", code)
		}
	}
}

func TestRetryBackoffAndRetryAfter(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	e.subscribe(acc, "de")
	e.send(acc, notify.Normal, "k1")
	start := e.now

	e.answer(status(http.StatusServiceUnavailable))
	e.round()
	if a, next := e.nextAt(); a != 1 || !next.Equal(e.now.Add(time.Minute)) {
		t.Fatalf("after 503: attempts %d, next %v", a, next)
	}
	// Not due yet: no request.
	e.round()
	if len(e.ps.requests()) != 1 {
		t.Fatalf("%d requests before the backoff ended", len(e.ps.requests()))
	}
	e.now = e.now.Add(time.Minute)
	e.round()
	if a, next := e.nextAt(); a != 2 || !next.Equal(e.now.Add(2*time.Minute)) {
		t.Fatalf("doubling: attempts %d, next %v", a, next)
	}
	// Retry-After beyond the backoff counts, in seconds or as a date.
	e.now = e.now.Add(2 * time.Minute)
	e.answer(status(http.StatusTooManyRequests, "Retry-After", "1800"))
	e.round()
	if a, next := e.nextAt(); a != 3 || !next.Equal(e.now.Add(30*time.Minute)) {
		t.Fatalf("Retry-After seconds: attempts %d, next %v", a, next)
	}
	e.now = e.now.Add(30 * time.Minute)
	e.answer(status(http.StatusServiceUnavailable, "Retry-After", e.now.Add(2*time.Hour).Format(http.TimeFormat)))
	e.round()
	if _, next := e.nextAt(); !next.Equal(e.now.Add(2 * time.Hour)) {
		t.Fatalf("Retry-After date: next %v", next)
	}
	// The backoff stops at an hour.
	e.exec(`UPDATE push_queue SET attempts = 9`)
	e.now = e.now.Add(2 * time.Hour)
	e.answer(status(http.StatusBadGateway))
	e.round()
	if _, next := e.nextAt(); !next.Equal(e.now.Add(time.Hour)) {
		t.Fatalf("max backoff: next %v", next)
	}
	// After 24 hours the push is dropped without a request.
	before := len(e.ps.requests())
	e.now = start.Add(QueueTTL)
	e.round()
	if e.queued() != 0 || len(e.ps.requests()) != before {
		t.Fatalf("after 24 h: queued %d, requests %d", e.queued(), len(e.ps.requests())-before)
	}
}

// A retry that would come after 24 hours is not scheduled at all.
func TestRetryAfterBeyondTTLDrops(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	e.subscribe(acc, "de")
	e.send(acc, notify.Normal, "k1")
	e.answer(status(http.StatusTooManyRequests, "Retry-After", "90000"))
	e.round()
	if e.queued() != 0 {
		t.Fatal("still queued")
	}
}

func TestOtherAnswersDrop(t *testing.T) {
	for _, code := range []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusRequestEntityTooLarge, http.StatusFound} {
		e := newEnv(t)
		acc := e.account()
		d := e.subscribe(acc, "de")
		e.send(acc, notify.Normal, "k1")
		e.answer(status(code, "Location", "https://fcm.googleapis.com/elsewhere"))
		e.round()
		if e.queued() != 0 || len(e.ps.requests()) != 1 {
			t.Fatalf("%d: queued %d, requests %d (redirects are not followed)", code, e.queued(), len(e.ps.requests()))
		}
		if e.count(`SELECT count(*) FROM push_subscriptions WHERE id = ?`, d.id) != 1 {
			t.Fatalf("%d: device deleted", code)
		}
	}
}

func TestNetworkErrorRetries(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	e.subscribe(acc, "de")
	e.send(acc, notify.Normal, "k1")
	e.ps.srv.Close()
	e.round()
	if a, _ := e.nextAt(); a != 1 {
		t.Fatalf("attempts %d", a)
	}
}

func TestLogsNameNoPersonalData(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	d := e.subscribe(acc, "de")
	e.send(acc, notify.Normal, "k1")
	e.answer(status(http.StatusServiceUnavailable))
	e.round()
	e.now = e.now.Add(time.Minute)
	e.ps.srv.Close()
	e.round()
	logs := e.logs.String()
	for _, secret := range []string{d.endpoint, strings.TrimPrefix(d.endpoint, "https://fcm.googleapis.com"), acc, "Varroa", d.id} {
		if strings.Contains(logs, secret) {
			t.Fatalf("logs name %q:\n%s", secret, logs)
		}
	}
	for _, want := range []string{"status=503", "host=fcm.googleapis.com", "result=retry", "reason=network"} {
		if !strings.Contains(logs, want) {
			t.Fatalf("logs miss %q:\n%s", want, logs)
		}
	}
}

// Run sends at once, after Wake and stops with its context.
func TestRunWakes(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	e.subscribe(acc, "de")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { e.s.Run(ctx); close(done) }()
	e.send(acc, notify.Normal, "k1") // Send wakes Run
	deadline := time.Now().Add(5 * time.Second)
	for len(e.ps.requests()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
	if len(e.ps.requests()) != 1 {
		t.Fatalf("%d requests", len(e.ps.requests()))
	}
}

// A hint of the inbox reaches the device with its neutral title; the
// title of the document is its text and stays off the device.
func TestInboxHintIsPushedWithoutDocumentTitle(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	member := e.nextID()
	e.exec(`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at)
		VALUES (?, 'E', 'M', '2020-01-01', '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z')`, member)
	acc := e.nextID()
	e.exec(`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES (?, 'A', '2026-01-01T00:00:00Z', ?)`, acc, member)
	d := e.subscribe(acc, "de")
	log, err := audit.New(e.st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "inbox")
	t.Cleanup(func() {
		entries, _ := os.ReadDir(dir)
		for _, en := range entries {
			_ = os.Chmod(filepath.Join(dir, en.Name()), 0o600)
		}
	})
	ib, err := inbox.New(inbox.Options{Store: e.st, Audit: log, Key: testKey, Dir: dir, Sender: e.notify, Now: func() time.Time { return e.now },
		Logger: discard()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ib.SetConsent(ctx, acc, true); err != nil {
		t.Fatal(err)
	}
	pdf := []byte("%PDF-1.7\nx\n%%EOF\n")
	if _, err := ib.Deliver(ctx, inbox.Input{Source: "core.test", Kind: "invitation", Title: map[string]string{"de": "Mahnung Beitrag 2026"},
		Filename: "m.pdf", Key: "k", AllActive: true}, bytes.NewReader(pdf)); err != nil {
		t.Fatal(err)
	}
	if n, err := ib.SendHints(ctx); err != nil || n != 1 {
		t.Fatalf("hints %d: %v", n, err)
	}
	if n := e.round(); n != 1 {
		t.Fatalf("pushed %d", n)
	}
	r := e.ps.requests()[0]
	m := e.open(d, r.body)
	if m["title"] != "Neues Dokument im Postfach" || !strings.HasPrefix(m["url"].(string), inbox.PagePath+"/") {
		t.Fatalf("payload %v", m)
	}
	plain, _ := decrypt(r.body, d.priv, d.auth)
	if bytes.Contains(plain, []byte("Mahnung")) {
		t.Fatalf("document title in the payload: %s", plain)
	}
	if r.header.Get("Urgency") != "high" {
		t.Fatalf("urgency %q", r.header.Get("Urgency"))
	}
}

func discard() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// One round sends at most sendBatch pushes and never more than parallel
// at once.
func TestRoundLimits(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	e.subscribe(acc, "de")
	for i := range sendBatch + 10 {
		e.send(acc, notify.Normal, fmt.Sprintf("k%d", i))
	}
	var mu sync.Mutex
	active, most := 0, 0
	e.answer(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		active++
		most = max(most, active)
		mu.Unlock()
		time.Sleep(5 * time.Millisecond)
		mu.Lock()
		active--
		mu.Unlock()
		w.WriteHeader(http.StatusCreated)
	})
	if n := e.round(); n != sendBatch {
		t.Fatalf("first round sent %d", n)
	}
	if most > parallel || most < 2 {
		t.Fatalf("%d requests at once", most)
	}
	if e.queued() != 10 {
		t.Fatalf("left %d", e.queued())
	}
}

// After a full round Run goes on at once instead of waiting SendInterval.
func TestRunDrainsBacklog(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	e.subscribe(acc, "de")
	for i := range 2*sendBatch + 5 {
		e.send(acc, notify.Normal, fmt.Sprintf("k%d", i))
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { e.s.Run(ctx); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for len(e.ps.requests()) < 2*sendBatch+5 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
	if n := len(e.ps.requests()); n != 2*sendBatch+5 {
		t.Fatalf("%d requests within 5 s", n)
	}
}

// A token that cannot be signed backs off like any failure.
func TestAuthorizationFailureBacksOff(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	e.subscribe(acc, "de")
	e.send(acc, notify.Normal, "k1")
	bad, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	e.s.key = bad
	if _, err := e.s.SendDue(context.Background()); err == nil {
		t.Fatal("no error")
	}
	if attempts, next := e.nextAt(); attempts != 1 || !next.Equal(e.now.Add(firstBackoff)) {
		t.Fatalf("attempts %d, next %v", attempts, next)
	}
	if len(e.ps.requests()) != 0 {
		t.Fatal("sent without a token")
	}
}
