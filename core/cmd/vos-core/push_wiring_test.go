package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/notify"
	"github.com/vereinos/vereinos/core/internal/push"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// The device API is mounted below the notifications with the session of
// the core, without taking their paths; notify hands on to push.
func TestPushWiring(t *testing.T) {
	st := storetest.New(t)
	c, h, code := newWiredCore(t, st)
	t.Cleanup(c.ingress.Close)
	admin := newBrowser(t, h)
	admin.setup(code)

	r := admin.want(admin.do("GET", push.KeyPath, nil), http.StatusOK)
	if r.str("key") != c.push.PublicKey() || r.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("key: %v %v", r.body, r.header)
	}
	r = admin.want(admin.do("GET", push.DevicesPath, nil), http.StatusOK)
	if devs, ok := r.body["devices"].([]any); !ok || len(devs) != 0 {
		t.Fatalf("devices: %v", r.body)
	}
	admin.want(admin.do("POST", push.DevicesPath, map[string]any{"endpoint": "http://fcm.googleapis.com/x"}), http.StatusBadRequest)
	admin.want(admin.do("GET", notify.Prefix, nil), http.StatusOK)
	admin.want(admin.do("GET", notify.SettingsPath, nil), http.StatusOK)

	anon := newBrowser(t, h)
	anon.want(anon.do("GET", push.KeyPath, nil), http.StatusUnauthorized)
	anon.want(anon.do("GET", push.DevicesPath, nil), http.StatusUnauthorized)
}

// addDevices stores n push devices of account directly, as a browser
// would have registered them.
func addDevices(t *testing.T, st *store.Store, account string, n int) {
	t.Helper()
	for i := range n {
		id := fmt.Sprintf("10000000-0000-4000-8000-%s%02d", account[len(account)-10:], i)
		if _, err := st.DB().Exec(`INSERT INTO push_subscriptions (id, account_id, endpoint, p256dh, auth, lang, label, created_at, last_seen_at)
			VALUES (?, ?, ?, zeroblob(65), zeroblob(16), 'de', '', '2026-10-01T00:00:00Z', '2026-10-01T00:00:00Z')`,
			id, account, "https://fcm.googleapis.com/fcm/send/"+id); err != nil {
			t.Fatal(err)
		}
	}
}

func devicesOf(t *testing.T, st *store.Store, account string) int {
	t.Helper()
	var n int
	if err := st.DB().QueryRow(`SELECT count(*) FROM push_subscriptions WHERE account_id = ?`, account).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// breakPush makes every push database call fail.
func breakPush(t *testing.T, st *store.Store) {
	t.Helper()
	if _, err := st.DB().Exec(`DROP TABLE push_queue; DROP TABLE push_subscriptions`); err != nil {
		t.Fatal(err)
	}
}

// captureLog sends the default logger to the returned builder for the test.
func captureLog(t *testing.T) *strings.Builder {
	var logs strings.Builder
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &logs
}

// "Sign off everywhere" through the plain API, without the web app
// deleting the devices first, deletes every push device of the account
// and only those; a lost phone shows nothing more.
func TestLogoutAllDeletesPushDevices(t *testing.T) {
	st := storetest.New(t)
	c, h, code := newWiredCore(t, st)
	t.Cleanup(c.ingress.Close)
	b := newBrowser(t, h)
	id := b.setup(code)
	if _, err := st.DB().Exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, 'Kasse', '2026-10-01T08:00:00Z')`, accountB); err != nil {
		t.Fatal(err)
	}
	addDevices(t, st, id, 2)
	addDevices(t, st, accountB, 1)

	b.want(b.do("POST", auth.Prefix+"/logout-all", nil), http.StatusOK)
	if n := devicesOf(t, st, id); n != 0 {
		t.Fatalf("%d devices left after logout-all", n)
	}
	if n := devicesOf(t, st, accountB); n != 1 {
		t.Fatalf("other account has %d devices, want 1", n)
	}
}

// If deleting the devices fails, logout-all still ends the sessions; the
// log line leaves out the account.
func TestLogoutAllWithBrokenPush(t *testing.T) {
	logs := captureLog(t)
	st := storetest.New(t)
	c, h, code := newWiredCore(t, st)
	t.Cleanup(c.ingress.Close)
	b := newBrowser(t, h)
	id := b.setup(code)
	breakPush(t, st)

	b.want(b.do("POST", auth.Prefix+"/logout-all", nil), http.StatusOK)
	if b.cookie != nil {
		t.Fatal("logout-all kept the session cookie")
	}
	b.want(b.do("GET", roles.Prefix, nil), http.StatusUnauthorized)
	if !strings.Contains(logs.String(), "logged-out-all hook failed") || strings.Contains(logs.String(), id) {
		t.Fatalf("log = %q", logs.String())
	}
}

// recoverWithLink issues a recovery link for account on the command line
// and uses it in a fresh browser; it returns the status of the finish.
func recoverWithLink(t *testing.T, f *recoverFixture, h http.Handler, account string) int {
	t.Helper()
	code, stdout, stderr := f.run("--account", account)
	if code != 0 {
		t.Fatalf("exit %d, stderr:\n%s", code, stderr)
	}
	b := newBrowser(t, h)
	r := b.want(b.do("POST", auth.Prefix+"/recover/begin", map[string]string{"token": f.token(stdout)}), http.StatusOK)
	cred, err := b.key.Create(must(json.Marshal(r.body["options"])))
	if err != nil {
		t.Fatal(err)
	}
	return b.do("POST", auth.Prefix+"/recover/finish", map[string]any{"ceremony": r.str("ceremony"), "credential": json.RawMessage(cred)}).status
}

// A recovery link (the usual way after losing the phone with the passkey)
// deletes the push devices of the recovered account, not those of others.
func TestRecoverDeletesPushDevices(t *testing.T) {
	f := newRecoverFixture(t, accountA, accountB)
	f.now = time.Now() // the server checks the token with the real clock
	c := newTestCore(t, f.st, nil)
	h, _, err := newHandler(c)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.roles.Assign(context.Background(), accountA, roles.AdminRole); err != nil {
		t.Fatal(err)
	}
	addDevices(t, f.st, accountA, 1)
	addDevices(t, f.st, accountB, 2)

	if status := recoverWithLink(t, f, h, accountB); status != http.StatusOK {
		t.Fatalf("recover finish: %d", status)
	}
	if n := devicesOf(t, f.st, accountB); n != 0 {
		t.Fatalf("%d devices left after recovery", n)
	}
	if n := devicesOf(t, f.st, accountA); n != 1 {
		t.Fatalf("other account has %d devices, want 1", n)
	}
}

// If deleting the devices fails, the recovery still succeeds; the log
// line leaves out the account.
func TestRecoverWithBrokenPush(t *testing.T) {
	logs := captureLog(t)
	f := newRecoverFixture(t, accountA, accountB)
	f.now = time.Now()
	c := newTestCore(t, f.st, nil)
	h, _, err := newHandler(c)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.roles.Assign(context.Background(), accountA, roles.AdminRole); err != nil {
		t.Fatal(err)
	}
	breakPush(t, f.st)

	if status := recoverWithLink(t, f, h, accountB); status != http.StatusOK {
		t.Fatalf("recover finish: %d", status)
	}
	if !strings.Contains(logs.String(), "deleting its push devices failed") || strings.Contains(logs.String(), accountB) {
		t.Fatalf("log = %q", logs.String())
	}
}
