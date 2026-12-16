package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/vereinos/vereinos/core/internal/auth"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/desk"
	"github.com/vereinos/vereinos/core/internal/ingress"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/notify"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
	"github.com/vereinos/vereinos/core/internal/topbar"
)

// moduleSend posts a notification as module id with secret, as a module
// does from its container: no Origin, no cookie.
func moduleSend(t *testing.T, h http.Handler, id, secret string, body map[string]any) (int, map[string]any) {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", notify.ModulePath, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(id, secret)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func unreadOf(t *testing.T, b *browser) any {
	t.Helper()
	counters, _ := b.want(b.do("GET", topbar.Prefix, nil), http.StatusOK).body["counters"].(map[string]any)
	c, _ := counters["notifications"].(map[string]any)
	return c["unread"]
}

func newEntries(r reply) []map[string]any {
	secs, _ := r.body["sections"].(map[string]any)
	list, _ := secs["new"].([]any)
	out := []map[string]any{}
	for _, e := range list {
		m, _ := e.(map[string]any)
		out = append(out, m)
	}
	return out
}

// Through the real handler with real auth, roles and OIDC: a registered
// module sends with its client secret to a role and to a subject; only
// accounts that may see it get the notification, which shows in the bell
// (acceptance 7), on the desk and in the list.
func TestNotifyWiring(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	m := surfaceManifest()
	m.Name = map[string]string{"de": "Imkerei", "en": "Beekeeping"}
	m.Permissions = []string{manifest.NotificationsSend}
	m.Provides.Notifications = []manifest.NotificationKind{{Kind: "varroa.check", Name: map[string]string{"de": "Varroa-Kontrolle", "en": "Varroa check"}}}
	secret, err := oidc.SetClient(ctx, st, log, cliActor, m, []string{wiredRedirect}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// Registered without the permission: 403.
	noPerm := imkereiManifest()
	noPerm.ID, noPerm.Provides = "brett", manifest.Provides{}
	noPermSecret, err := oidc.SetClient(ctx, st, log, cliActor, noPerm, []string{wiredRedirect}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	label, err := ingress.Set(ctx, st, log, cliActor, "imkerei", "http://imkerei:3000", time.Now())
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
	if _, err := c.roles.CreateRole(ctx, by, "imker", "Imker", []access.Right{"imkerei.staende.lesen"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.roles.CreateRole(ctx, by, "vorstand", "Vorstand", nil); err != nil {
		t.Fatal(err)
	}
	for _, a := range []struct{ account, role string }{{klausID, "imker"}, {klausID, "vorstand"}, {erikaID, "vorstand"}} {
		if err := c.roles.AssignAs(ctx, by, a.account, a.role); err != nil {
			t.Fatal(err)
		}
	}
	if unreadOf(t, klaus) != 0.0 {
		t.Fatalf("unread before = %v", unreadOf(t, klaus))
	}

	body := map[string]any{
		"to": map[string]any{"role": "vorstand"}, "kind": "varroa.check", "importance": "high",
		"title": map[string]any{"de": "Varroa kontrollieren", "en": "Check for varroa"}, "url": moduleURL + "staende/3", "key": "v-1",
	}
	if status, out := moduleSend(t, h, "imkerei", secret, body); status != http.StatusAccepted || len(out) != 0 {
		t.Fatalf("send to role: %d %v", status, out)
	}
	// Erika holds "vorstand" but may not see the module.
	if unreadOf(t, klaus) != 1.0 || unreadOf(t, erika) != 0.0 || unreadOf(t, admin) != 0.0 {
		t.Fatalf("unread: klaus %v, erika %v, admin %v", unreadOf(t, klaus), unreadOf(t, erika), unreadOf(t, admin))
	}
	counters, _ := klaus.want(klaus.do("GET", topbar.Prefix, nil), http.StatusOK).body["counters"].(map[string]any)
	if bell, _ := counters["notifications"].(map[string]any); bell["url"] != "http://localhost:8300/benachrichtigungen" {
		t.Fatalf("bell = %v", bell)
	}
	r := klaus.want(klaus.do("GET", desk.Prefix, nil), http.StatusOK)
	entries := newEntries(r)
	active, _ := r.body["active"].([]any)
	if len(entries) != 1 || entries[0]["source"] != "core.notifications" || entries[0]["url"] != moduleURL+"staende/3" || entries[0]["at"] == nil ||
		!slices.Contains(active, any("new")) {
		t.Fatalf("desk: %v", r.body)
	}

	// The subject the module knows from sign-in.
	sub := c.oidc.Subject("imkerei", klausID)
	body["to"], body["key"], body["url"] = map[string]any{"subject": sub}, "v-2", nil
	if status, out := moduleSend(t, h, "imkerei", secret, body); status != http.StatusAccepted {
		t.Fatalf("send to subject: %d %v", status, out)
	}
	// The subject of another module reaches nobody.
	body["to"], body["key"] = map[string]any{"subject": c.oidc.Subject("brett", klausID)}, "v-3"
	if status, _ := moduleSend(t, h, "imkerei", secret, body); status != http.StatusAccepted {
		t.Fatalf("foreign subject: %d", status)
	}
	if unreadOf(t, klaus) != 2.0 {
		t.Fatalf("unread after subject = %v", unreadOf(t, klaus))
	}
	if status, out := moduleSend(t, h, "imkerei", "falsch", body); status != http.StatusUnauthorized || out["error"] != "invalid_client" {
		t.Fatalf("wrong secret: %d %v", status, out)
	}
	if status, _ := moduleSend(t, h, "brett", noPermSecret, body); status != http.StatusForbidden {
		t.Fatalf("without permission: %d", status)
	}
	// A browser session is no module credential.
	klaus.want(klaus.do("POST", notify.ModulePath, body), http.StatusUnauthorized)

	// The list: newest first, only own entries; the desk entry without a
	// link leads to the list.
	r = klaus.want(klaus.do("GET", notify.Prefix, nil), http.StatusOK)
	list, _ := r.body["items"].([]any)
	if len(list) != 2 {
		t.Fatalf("list: %v", r.body)
	}
	newest, _ := list[0].(map[string]any)
	if newest["source"] != "imkerei" || newest["importance"] != "high" || newest["url"] != nil {
		t.Fatalf("newest = %v", newest)
	}
	if e := newEntries(klaus.want(klaus.do("GET", desk.Prefix, nil), http.StatusOK)); len(e) != 2 || e[0]["url"] != NotificationsPath {
		t.Fatalf("desk entries = %v", e)
	}
	id, _ := newest["id"].(string)
	admin.want(admin.do("POST", notify.Prefix+"/"+id+"/read", nil), http.StatusNotFound)
	// Writes need the own origin, as everywhere in the core.
	evil := func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }
	klaus.want(klaus.do("POST", notify.ReadAllPath, nil, evil), http.StatusUnauthorized)
	klaus.want(klaus.do("POST", notify.Prefix+"/"+id+"/read", nil), http.StatusNoContent)
	if unreadOf(t, klaus) != 1.0 {
		t.Fatalf("unread after read = %v", unreadOf(t, klaus))
	}
	klaus.want(klaus.do("POST", notify.ReadAllPath, nil), http.StatusNoContent)
	if unreadOf(t, klaus) != 0.0 || len(newEntries(klaus.want(klaus.do("GET", desk.Prefix, nil), http.StatusOK))) != 0 {
		t.Fatal("still unread after read-all")
	}

	// Settings: Klaus sees imkerei, Erika not; muting stops new rows.
	s := klaus.want(klaus.do("GET", notify.SettingsPath, nil), http.StatusOK)
	if fmt.Sprint(s.body["sources"]) == "[]" {
		t.Fatalf("klaus settings: %v", s.body)
	}
	if e := erika.want(erika.do("GET", notify.SettingsPath, nil), http.StatusOK); fmt.Sprint(e.body["sources"]) != "[]" {
		t.Fatalf("erika settings: %v", e.body)
	}
	klaus.want(klaus.do("PUT", notify.SettingsPath, map[string]any{"sources": []any{map[string]any{"source": "imkerei", "muted": true}}}, evil), http.StatusUnauthorized)
	klaus.want(klaus.do("PUT", notify.SettingsPath, map[string]any{"sources": []any{map[string]any{"source": "imkerei", "muted": true}}}), http.StatusOK)
	body["to"], body["key"] = map[string]any{"subject": sub}, "v-4"
	if status, _ := moduleSend(t, h, "imkerei", secret, body); status != http.StatusAccepted || unreadOf(t, klaus) != 0.0 {
		t.Fatalf("muted: %d, unread %v", status, unreadOf(t, klaus))
	}

	// Deleting the account deletes its notifications and settings.
	admin.want(admin.do("DELETE", auth.AccountsPrefix+"/"+klausID, nil), http.StatusNoContent)
	for _, table := range []string{"notifications", "notification_mutes"} {
		var n int
		if err := c.st.DB().QueryRowContext(ctx, `SELECT count(*) FROM `+table+` WHERE account_id = ?`, klausID).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%s of the deleted account: %d (%v)", table, n, err)
		}
	}
}
