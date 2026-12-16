package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/config"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// Without a session every member and role endpoint answers 401, whatever
// the id or body, so nobody learns whether an id exists.
func TestNewHandlerDeniesRequestsWithoutSession(t *testing.T) {
	c := newTestCore(t, storetest.New(t), nil)
	svc := c.members
	m, err := svc.Create(context.Background(), audit.Actor{Type: audit.ActorUser, ID: "test-admin"}, members.NewMember{GivenName: "Erika", FamilyName: "Mustermann", JoinedOn: "2020-01-01"})
	if err != nil {
		t.Fatal(err)
	}
	h, _, err := newHandler(c)
	if err != nil {
		t.Fatal(err)
	}

	p := members.Prefix
	known := p + "/" + m.ID
	unknown := p + "/00000000-0000-4000-8000-000000000000"
	for _, r := range []struct{ method, path, body, ctype string }{
		{"GET", p, "", ""},
		{"GET", p + "?status=all&limit=500", "", ""},
		{"GET", p + "?status=bogus&limit=-1", "", ""},
		{"GET", p + "/", "", ""},
		{"GET", known, "", ""},
		{"GET", unknown, "", ""},
		{"GET", p + "/not-an-id", "", ""},
		{"HEAD", known, "", ""},
		{"POST", p, `{"given_name":"E","family_name":"M","joined_on":"2020-01-01"}`, "application/json"},
		{"POST", p, `{"unknown":1}`, "application/json"},
		{"POST", p, `kaputt`, "text/plain"},
		{"POST", p, `{"given_name":"` + strings.Repeat("x", 20<<10) + `"}`, "application/json"},
		{"PATCH", known, `{"given_name":"X"}`, "application/json"},
		{"PATCH", unknown, `{"given_name":"X"}`, "application/json"},
		{"PATCH", known, `[`, "application/json"},
		{"POST", known + "/leave", `{"left_on":"2026-01-01"}`, "application/json"},
		{"POST", unknown + "/leave", `{"left_on":"2026-01-01"}`, "application/json"},
		{"POST", known + "/leave", `{"left_on":"kaputt"}`, "application/json"},
		{"DELETE", known, "", ""},
		{"PUT", p, "", ""},
		{"GET", known + "/deeper/path", "", ""},
		{"GET", roles.Prefix, "", ""},
		{"GET", roles.Prefix + "?principal=" + m.ID, "", ""},
		{"GET", roles.Prefix + "/rights", "", ""},
		{"GET", roles.Prefix + "/admin", "", ""},
		{"GET", roles.Prefix + "/admin/principals", "", ""},
		{"POST", roles.Prefix, `{"id":"kasse","name":"Kasse","rights":[]}`, "application/json"},
		{"PATCH", roles.Prefix + "/admin", `{"name":"X"}`, "application/json"},
		{"DELETE", roles.Prefix + "/admin", "", ""},
		{"PUT", roles.Prefix + "/admin/rights", `{"rights":[]}`, "application/json"},
		{"PUT", roles.Prefix + "/admin/principals/someone", "", ""},
		{"DELETE", roles.Prefix + "/admin/principals/someone", "", ""},
		{"GET", auth.AccountsPrefix, "", ""},
		{"HEAD", auth.AccountsPrefix, "", ""},
		{"GET", auth.AccountsPrefix + "/", "", ""},
		{"GET", auth.AccountsPrefix + "/invites", "", ""},
		{"POST", auth.AccountsPrefix + "/invites", `{"member_id":"` + m.ID + `"}`, "application/json"},
		{"POST", auth.AccountsPrefix + "/invites", `kaputt`, "text/plain"},
		{"POST", auth.AccountsPrefix + "/invites", `{"member_id":"` + strings.Repeat("x", 20<<10) + `"}`, "application/json"},
		{"DELETE", auth.AccountsPrefix + "/invites/00000000-0000-4000-8000-000000000000", "", ""},
		{"DELETE", auth.AccountsPrefix + "/invites/not-an-id", "", ""},
		{"PUT", auth.AccountsPrefix + "/invites", "", ""},
	} {
		req := httptest.NewRequest(r.method, r.path, strings.NewReader(r.body))
		if r.ctype != "" {
			req.Header.Set("Content-Type", r.ctype)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: status %d, want 401", r.method, r.path, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "Erika") || strings.Contains(rec.Body.String(), m.ID) {
			t.Errorf("%s %s: body leaks data: %s", r.method, r.path, rec.Body)
		}
	}
	if got, _ := svc.Get(context.Background(), m.ID); got != m {
		t.Fatalf("denied requests changed the member: %+v", got)
	}
	var invites int
	if err := c.st.DB().QueryRow(`SELECT COUNT(*) FROM invitations`).Scan(&invites); err != nil || invites != 0 {
		t.Fatalf("denied requests created %d invitations (%v)", invites, err)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/vos/health", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Fatalf("health: %d %s", rec.Code, rec.Body)
	}
	// Other /api paths stay 404 and do not fall back to the UI.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/unknown", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /api/v1/unknown: status %d, want 404", rec.Code)
	}
}

// testKey is the core key of test cores.
var testKey = bytes.Repeat([]byte{0x24}, auth.KeySize)

// testConfig is the default configuration with data_dir in t.TempDir: a
// test must never write to /var/lib/vereinos (export jobs, inbox files).
func testConfig(t *testing.T) config.Config {
	t.Helper()
	cfg := config.Defaults()
	cfg.DataDir = t.TempDir()
	return cfg
}

// newTestCore builds the services of vos-core on st with testConfig. The
// setup code goes to setupLog, or nowhere if it is nil.
//
// On cleanup it stops the export manager and waits for its jobs, as run
// does before it closes the store. Cleanups run in reverse order, so the
// jobs end before st closes and the data directory goes; otherwise a job
// started with 202 still reads and writes while they go. It reads c.exports
// only then, so a manager a test put in its place stops as well.
func newTestCore(t *testing.T, st *store.Store, setupLog io.Writer) *core {
	t.Helper()
	if setupLog == nil {
		setupLog = io.Discard
	}
	c, err := newCore(st, testConfig(t), testKey, slog.New(slog.NewTextHandler(setupLog, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		c.exports.Run(ctx)
	})
	return c
}

func TestTestCoreStaysInTempDir(t *testing.T) {
	c := newTestCore(t, storetest.New(t), nil)
	rel, err := filepath.Rel(os.TempDir(), c.cfg.DataDir)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") || c.cfg.DataDir == config.Defaults().DataDir {
		t.Fatalf("data_dir of test cores = %q, want a directory below %q (%v)", c.cfg.DataDir, os.TempDir(), err)
	}
}

func TestNewHandlerMountsAuth(t *testing.T) {
	h, _, err := newHandler(newTestCore(t, storetest.New(t), nil))
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", auth.Prefix+"/status", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"setup_required":true`) {
		t.Fatalf("GET status: %d %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("Content-Security-Policy") == "" {
		t.Fatal("auth API misses the security headers")
	}
}

type countingJob struct {
	calls atomic.Int32
	err   error
}

func (j *countingJob) job(name string) purgeJob {
	return purgeJob{name: name, run: func(context.Context) error {
		j.calls.Add(1)
		return j.err
	}}
}

func TestPurgeLoop(t *testing.T) {
	t.Run("runs every job at once and then per interval until cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		failing, ok := &countingJob{err: errors.New("busy")}, &countingJob{}
		done := make(chan struct{})
		go func() {
			purgeLoop(ctx, time.Millisecond, []purgeJob{failing.job("a"), ok.job("b")})
			close(done)
		}()
		deadline := time.Now().Add(5 * time.Second)
		for ok.calls.Load() < 3 && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		if failing.calls.Load() < 3 || ok.calls.Load() < 3 {
			t.Fatalf("jobs ran %d and %d times, want at least 3 each despite errors", failing.calls.Load(), ok.calls.Load())
		}
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("purgeLoop did not end with its context")
		}
	})
	t.Run("first run before the first tick", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		j := &countingJob{}
		purgeLoop(ctx, time.Hour, []purgeJob{j.job("a"), j.job("b")})
		if j.calls.Load() != 2 {
			t.Fatalf("jobs ran %d times, want 2", j.calls.Load())
		}
	})
}

// The daily purge locks the accounts of members who left, erases expired
// members, sessions, recovery tokens and invitations, deletes the account
// of an erased member in the same run and purges the audit log.
func TestPurgeJobs(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	svc, err := members.New(st, log, 0)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := roles.NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	rolesSvc, err := roles.New(st, log, cat)
	if err != nil {
		t.Fatal(err)
	}
	a, err := auth.New(st, log, auth.Options{PublicURL: config.Defaults().PublicURL, Key: testKey, Logger: slog.New(slog.DiscardHandler), Roles: accountRoles{rolesSvc}})
	if err != nil {
		t.Fatal(err)
	}
	db := st.DB()
	for _, q := range []string{
		`INSERT INTO members (id, given_name, family_name, joined_on, left_on, created_at, updated_at)
		 VALUES ('00000000-0000-4000-8000-000000000001', 'E', 'M', '2000-01-01', '2001-01-01', '2000-01-01T00:00:00Z', '2000-01-01T00:00:00Z')`,
		`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES ('00000000-0000-4000-8000-000000000002', 'A', '2026-01-01T00:00:00Z', '00000000-0000-4000-8000-000000000001')`,
		`INSERT INTO sessions (id, token_hash, account_id, created_at, last_seen_at, expires_at)
		 VALUES ('00000000-0000-4000-8000-000000000003', zeroblob(32), '00000000-0000-4000-8000-000000000002',
		         '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z', '2026-01-01T12:00:00Z')`,
		`INSERT INTO recovery_tokens (token_hash, account_id, created_at, expires_at)
		 VALUES (zeroblob(32), '00000000-0000-4000-8000-000000000002', '2026-01-01T00:00:00Z', '2026-01-01T00:30:00Z')`,
		// An active member keeps its row, so only the purge can remove its
		// expired invitation (not the cascade of an erased member).
		`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at)
		 VALUES ('00000000-0000-4000-8000-000000000004', 'K', 'W', '2020-01-01', '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z')`,
		`INSERT INTO invitations (id, token_hash, member_id, created_at, expires_at)
		 VALUES ('00000000-0000-4000-8000-000000000005', zeroblob(32), '00000000-0000-4000-8000-000000000004', '2026-01-01T00:00:00Z', '2026-01-08T00:00:00Z')`,
		// A notification past its 90 days and an idempotency key past its 7,
		// of an account that stays.
		`INSERT INTO accounts (id, display_name, created_at) VALUES ('00000000-0000-4000-8000-000000000006', 'B', '2026-01-01T00:00:00Z')`,
		`INSERT INTO notifications (id, account_id, source, kind, importance, title, url, created_at)
		 VALUES ('00000000-0000-4000-8000-000000000007', '00000000-0000-4000-8000-000000000006', 'core.test', 'hint', 'normal', '{"de":"x"}', '', '2000-01-01T00:00:00Z')`,
		`INSERT INTO notification_keys (source, key, created_at) VALUES ('core.test', 'k', '2000-01-01T00:00:00Z')`,
		// Tile data past its end and tile data still valid, of the account
		// that stays.
		`INSERT INTO module_tiles (account_id, module_id, type, content, updated_at, expires_at)
		 VALUES ('00000000-0000-4000-8000-000000000006', 'imkerei', 'count', '{"title":{"de":"x"},"count":1}', '2000-01-01T00:00:00Z', '2000-01-02T00:00:00Z')`,
		`INSERT INTO module_tiles (account_id, module_id, type, content, updated_at, expires_at)
		 VALUES ('00000000-0000-4000-8000-000000000006', 'brett', 'count', '{"title":{"de":"x"},"count":1}', '2000-01-01T00:00:00Z', '2999-01-01T00:00:00Z')`,
		// A counter of the bar past its end and one still valid, of the
		// account that stays, from a registered module.
		`INSERT INTO oidc_clients (id, manifest, redirect_uris, secret_sha256, created_at, updated_at)
		 VALUES ('chat', '{"id":"chat"}', '["https://chat.example/cb"]', zeroblob(32), '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
		`INSERT INTO module_counters (account_id, module_id, counter, unread, updated_at, expires_at)
		 VALUES ('00000000-0000-4000-8000-000000000006', 'chat', 'chat', 1, '2000-01-01T00:00:00Z', '2000-01-08T00:00:00Z')`,
		`INSERT INTO module_counters (account_id, module_id, counter, unread, updated_at, expires_at)
		 VALUES ('00000000-0000-4000-8000-000000000002', 'chat', 'chat', 2, '2000-01-01T00:00:00Z', '2999-01-01T00:00:00Z')`,
		// A push device not seen for 180 days, of the account that stays.
		`INSERT INTO push_subscriptions (id, account_id, endpoint, p256dh, auth, lang, label, created_at, last_seen_at)
		 VALUES ('00000000-0000-4000-8000-000000000008', '00000000-0000-4000-8000-000000000006', 'https://fcm.googleapis.com/fcm/send/x',
		 zeroblob(65), zeroblob(16), 'de', '', '2000-01-01T00:00:00Z', '2000-01-01T00:00:00Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	o, err := oidc.New(ctx, st, log, oidc.Options{Issuer: config.Defaults().PublicURL, Key: testKey, Sessions: a, Accounts: oidcAccounts{a}, Rights: rolesSvc})
	if err != nil {
		t.Fatal(err)
	}
	p, err := newPush(st, testKey, config.Defaults().PublicURL)
	if err != nil {
		t.Fatal(err)
	}
	n, err := newNotify(st, rolesSvc, nil, p)
	if err != nil {
		t.Fatal(err)
	}
	// Calendar events of a registered module: one ended 91 days ago, one
	// lies ahead; and one of a module that is gone.
	m := imkereiManifest()
	m.Permissions = []string{manifest.CalendarWrite}
	if _, err := oidc.SetClient(ctx, st, log, cliActor, m, []string{wiredRedirect}, time.Now()); err != nil {
		t.Fatal(err)
	}
	for i, ev := range []struct{ source, end string }{{"imkerei", time.Now().AddDate(0, 0, -91).UTC().Format(time.RFC3339)}, {"imkerei", "2099-01-01T00:00:00Z"}, {"weg", "2099-01-01T00:00:00Z"}} {
		if _, err := db.Exec(`INSERT INTO calendar_events (id, source, key, title, location, url, all_day, starts_at, ends_at, audience, updated_at)
			VALUES (?, ?, ?, '{"de":"x"}', '', '', 0, '2000-01-01T00:00:00Z', ?, 'all', '2026-01-01T00:00:00Z')`,
			fmt.Sprintf("00000000-0000-4000-8000-1000000000%02d", i), ev.source, fmt.Sprint(i), ev.end); err != nil {
			t.Fatal(err)
		}
	}
	c, err := newCalendar(st, log, rolesSvc, nil, config.Defaults().PublicURL)
	if err != nil {
		t.Fatal(err)
	}
	ib, err := newInbox(st, log, testKey, t.TempDir(), 0, n)
	if err != nil {
		t.Fatal(err)
	}
	jobs := append(purgeJobs(svc, a, log, o, n, c, ib, st), pushPurgeJob(p))
	var names []string
	for _, j := range jobs {
		names = append(names, j.name)
		if err := j.run(ctx); err != nil {
			t.Fatalf("%s: %v", j.name, err)
		}
	}
	if want := "accounts of members who left|members|sessions, recovery tokens, invitations and accounts of erased members|oidc codes and tokens|audit log|notifications|calendar|tile data|inbox|counters|push devices and queue"; strings.Join(names, "|") != want {
		t.Fatalf("jobs = %v, want %s", names, want)
	}
	for table, want := range map[string]int{"members": 1, "sessions": 0, "recovery_tokens": 0, "invitations": 0, "accounts": 1, "notifications": 0, "notification_keys": 0, "calendar_events": 1, "module_tiles": 1, "module_counters": 0, "push_subscriptions": 0} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil || n != want {
			t.Errorf("%s: %d rows left (%v), want %d", table, n, err, want)
		}
	}
	if recs, err := log.List(ctx, audit.Filter{Action: "audit.purge"}); err != nil || len(recs) != 1 {
		t.Fatalf("audit.purge entries = %d (%v), want 1", len(recs), err)
	}
	recs, err := log.List(ctx, audit.Filter{Action: members.ActionErase})
	if err != nil || len(recs) != 1 {
		t.Fatalf("member.erase entries = %d (%v), want 1", len(recs), err)
	}
	want := audit.Entry{
		Actor:   audit.Actor{Type: audit.ActorSystem, ID: "members"},
		Action:  members.ActionErase,
		Target:  audit.Target{Type: members.TargetType, ID: "00000000-0000-4000-8000-000000000001"},
		Details: map[string]string{"reason": "retention"},
	}
	if got := recs[0].Entry; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("member.erase entry = %+v, want %+v", got, want)
	}
	for action, reason := range map[string]string{"account.lock": "member_left", "account.delete": "member_erased"} {
		recs, err := log.List(ctx, audit.Filter{Action: action})
		if err != nil || len(recs) != 1 || recs[0].Details["reason"] != reason || recs[0].Actor.ID != "accounts" ||
			recs[0].Target.ID != "00000000-0000-4000-8000-000000000002" {
			t.Fatalf("%s entries = %+v (%v), want one with reason %s", action, recs, err, reason)
		}
	}
}

// freeAddr returns a loopback address with a port that was free a moment ago.
func freeAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func TestRun(t *testing.T) {
	t.Run("opens the store and stops with the context", func(t *testing.T) {
		cfg := config.Defaults()
		cfg.Addr = freeAddr(t)
		cfg.DataDir = filepath.Join(t.TempDir(), "data")
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		errc := make(chan error, 1)
		go func() { errc <- run(ctx, cfg, testKey) }()
		deadline := time.Now().Add(10 * time.Second)
		for {
			resp, err := http.Get("http://" + cfg.Addr + members.Prefix)
			if err == nil {
				resp.Body.Close()
				if resp.StatusCode != http.StatusUnauthorized {
					t.Fatalf("member API: status %d, want 401", resp.StatusCode)
				}
				resp, err = http.Get("http://" + cfg.Addr + auth.Prefix + "/status")
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					t.Fatalf("auth status: %d, want 200", resp.StatusCode)
				}
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("server not reachable: %v", err)
			}
			time.Sleep(10 * time.Millisecond)
		}
		if _, err := os.Stat(filepath.Join(cfg.DataDir, "core.db")); err != nil {
			t.Fatalf("database not created: %v", err)
		}
		// Failed sign-ins are counted in memory; the open counts must be
		// in the log before the store closes.
		for range 3 {
			resp, err := http.Post("http://"+cfg.Addr+auth.Prefix+"/cli/login", "application/json", strings.NewReader(`{"code":"nope"}`))
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusUnauthorized {
				t.Fatalf("cli login: status %d, want 401", resp.StatusCode)
			}
		}
		cancel()
		select {
		case err := <-errc:
			if err != nil {
				t.Fatalf("run: %v", err)
			}
		case <-time.After(15 * time.Second):
			t.Fatal("run did not return after cancel")
		}
		st, err := store.Open(context.Background(), filepath.Join(cfg.DataDir, "core.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		log, err := audit.New(st, audit.Options{Key: testKey})
		if err != nil {
			t.Fatal(err)
		}
		recs, err := log.List(context.Background(), audit.Filter{Action: "auth.login_failed", Limit: audit.MaxLimit})
		if err != nil {
			t.Fatal(err)
		}
		var sum int
		for _, r := range recs {
			n, err := strconv.Atoi(r.Details["count"])
			if err != nil || r.Details["reason"] != "cli_code" {
				t.Fatalf("login_failed entry %v", r.Details)
			}
			sum += n
		}
		if sum != 3 || len(recs) > 3 {
			t.Fatalf("login_failed count sum = %d in %d entries, want 3", sum, len(recs))
		}
	})
	t.Run("rejects an invalid retention before serving", func(t *testing.T) {
		cfg := config.Defaults()
		cfg.Addr = "127.0.0.1:0"
		cfg.DataDir = t.TempDir()
		cfg.MemberRetentionYears = 11
		if err := run(context.Background(), cfg, testKey); err == nil {
			t.Fatal("run accepted retention 11")
		}
	})
	t.Run("fails when the database cannot be opened", func(t *testing.T) {
		cfg := config.Defaults()
		cfg.Addr = "127.0.0.1:0"
		blocker := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(blocker, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		cfg.DataDir = blocker // a file, not a directory
		if err := run(context.Background(), cfg, testKey); err == nil || !strings.Contains(err.Error(), "open database") {
			t.Fatalf("run = %v, want open database error", err)
		}
	})
}
