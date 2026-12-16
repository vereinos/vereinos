package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/counters"
	"github.com/vereinos/vereinos/core/internal/ingress"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
	"github.com/vereinos/vereinos/core/internal/topbar"
)

// chatManifest is the chat module with the counter of the bar, visible to
// accounts with chat.nutzen.
func chatManifest() *manifest.Manifest {
	m := surfaceManifest()
	m.ID, m.Name = "chat", map[string]string{"de": "Chat", "en": "Chat"}
	m.Permissions = []string{manifest.CountersWrite}
	m.Provides = manifest.Provides{Rights: []string{"chat.nutzen"}, Counters: []string{"chat"}}
	return m
}

// counterPost reports counters as module id with secret, as a module does
// from its container: no Origin, no cookie.
func counterPost(t *testing.T, h http.Handler, id, secret string, body any) (int, string) {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", counters.ModulePath, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(id, secret)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

// chatCounter returns counters.chat of a top bar answer, nil if absent.
func chatCounter(r reply) map[string]any {
	cs, _ := r.body["counters"].(map[string]any)
	c, _ := cs[topbar.KeyChat].(map[string]any)
	return c
}

// captureDefaultLogs routes slog.Default into a buffer for the test.
func captureDefaultLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &logs
}

// Acceptance 6 through the real handler: without a chat module the bar
// has no chat counter and nothing is logged; the same with a chat module
// the ingress does not serve.
func TestCountersWiringHidden(t *testing.T) {
	ctx := context.Background()
	for name, register := range map[string]func(st *store.Store, log *audit.Log){
		"no chat module": func(*store.Store, *audit.Log) {},
		"chat without address": func(st *store.Store, log *audit.Log) {
			if _, err := oidc.SetClient(ctx, st, log, cliActor, chatManifest(), []string{wiredRedirect}, time.Now()); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			logs := captureDefaultLogs(t)
			st := storetest.New(t)
			log, err := audit.New(st, audit.Options{Key: testKey})
			if err != nil {
				t.Fatal(err)
			}
			register(st, log)
			c, h, code := newWiredCore(t, st)
			t.Cleanup(c.ingress.Close)
			admin := newBrowser(t, h)
			admin.setup(code)
			r := admin.want(admin.do("GET", topbar.Prefix, nil), http.StatusOK)
			if cs, _ := r.body["counters"].(map[string]any); len(cs) != 2 || chatCounter(r) != nil {
				t.Fatalf("counters = %v", r.body["counters"])
			}
			if out := logs.String(); strings.Contains(out, "topbar: counter") {
				t.Fatalf("log:\n%s", out)
			}
		})
	}
}

// Acceptance 4, 6 and 7 through the real handler with real auth, roles
// and OIDC: a registered chat module reports the numbers of its accounts;
// the bar of an account with sight shows them, leading to the module.
func TestCountersWiring(t *testing.T) {
	ctx := context.Background()
	logs := captureDefaultLogs(t)
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	secret, err := oidc.SetClient(ctx, st, log, cliActor, chatManifest(), []string{wiredRedirect}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// Another module with the permission but without the key.
	brett := surfaceManifest()
	brett.ID, brett.Provides, brett.Permissions = "brett", manifest.Provides{}, []string{manifest.CountersWrite}
	brettSecret, err := oidc.SetClient(ctx, st, log, cliActor, brett, []string{wiredRedirect}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	label, err := ingress.Set(ctx, st, log, cliActor, "chat", "http://chat:8080", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	c, h, code := newWiredCore(t, st)
	t.Cleanup(c.ingress.Close)
	moduleURL := "http://" + label + ".localhost:8300/"

	admin := newBrowser(t, h)
	adminID := admin.setup(code)
	klaus, klausID, _ := invited(t, h, admin, "Klaus")
	erika, erikaID, _ := invited(t, h, admin, "Erika")
	by := audit.Actor{Type: audit.ActorUser, ID: adminID}
	if _, err := c.roles.CreateRole(ctx, by, "chatter", "Chatter", []access.Right{"chat.nutzen"}); err != nil {
		t.Fatal(err)
	}
	if err := c.roles.AssignAs(ctx, by, klausID, "chatter"); err != nil {
		t.Fatal(err)
	}
	// admin sees every module: the button with 0; Erika has no sight.
	if got := chatCounter(admin.want(admin.do("GET", topbar.Prefix, nil), http.StatusOK)); got == nil || got["unread"] != 0.0 || got["url"] != moduleURL {
		t.Fatalf("admin counter = %v", got)
	}
	if got := chatCounter(erika.want(erika.do("GET", topbar.Prefix, nil), http.StatusOK)); got != nil {
		t.Fatalf("counter without sight = %v", got)
	}
	// The module reports for Klaus, Erika (no sight), a subject of brett
	// and an unknown one: the same answer, only Klaus is stored.
	body := map[string]any{"counter": "chat", "counts": []any{
		map[string]any{"subject": c.oidc.Subject("chat", klausID), "unread": 3},
		map[string]any{"subject": c.oidc.Subject("chat", erikaID), "unread": 4},
		map[string]any{"subject": c.oidc.Subject("brett", klausID), "unread": 5},
		map[string]any{"subject": strings.Repeat("B", 43), "unread": 6},
	}}
	status, raw := counterPost(t, h, "chat", secret, body)
	if status != http.StatusAccepted || raw != "{}\n" {
		t.Fatalf("report: %d %s", status, raw)
	}
	var rows int
	if err := c.st.DB().QueryRowContext(ctx, `SELECT count(*) FROM module_counters`).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("rows = %d (%v)", rows, err)
	}
	if got := chatCounter(klaus.want(klaus.do("GET", topbar.Prefix, nil), http.StatusOK)); got == nil || got["unread"] != 3.0 || got["url"] != moduleURL {
		t.Fatalf("klaus counter = %v", got)
	}
	// brett may not report chat; a browser session is no module.
	if s, out := counterPost(t, h, "brett", brettSecret, body); s != http.StatusBadRequest || !strings.Contains(out, `"counter":"unknown"`) {
		t.Fatalf("brett: %d %s", s, out)
	}
	klaus.want(klaus.do("POST", counters.ModulePath, body), http.StatusUnauthorized)
	// 0 takes the number away; Erika gets sight and sees 0.
	body["counts"] = []any{map[string]any{"subject": c.oidc.Subject("chat", klausID), "unread": 0}}
	if s, out := counterPost(t, h, "chat", secret, body); s != status || out != raw {
		t.Fatalf("report 0: %d %s", s, out)
	}
	if got := chatCounter(klaus.want(klaus.do("GET", topbar.Prefix, nil), http.StatusOK)); got == nil || got["unread"] != 0.0 {
		t.Fatalf("klaus counter after 0 = %v", got)
	}
	if err := c.roles.AssignAs(ctx, by, erikaID, "chatter"); err != nil {
		t.Fatal(err)
	}
	if got := chatCounter(erika.want(erika.do("GET", topbar.Prefix, nil), http.StatusOK)); got == nil || got["unread"] != 0.0 {
		t.Fatalf("erika counter with sight = %v", got)
	}
	// Acceptance 7: no subject, account ID or number in the log.
	out := logs.String()
	for _, leak := range []string{klausID, erikaID, c.oidc.Subject("chat", klausID), "unread=3", "counter failed"} {
		if strings.Contains(out, leak) {
			t.Fatalf("log holds %q:\n%s", leak, out)
		}
	}
}
