package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/desk"
	"github.com/vereinos/vereinos/core/internal/ingress"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
	"github.com/vereinos/vereinos/core/internal/tiles"
)

// tilePost sends tile data as module id with secret, as a module does
// from its container: no Origin, no cookie. It returns status and raw body.
func tilePost(t *testing.T, h http.Handler, id, secret string, body any) (int, string) {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", tiles.ModulePath, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(id, secret)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func tileEntries(r reply) []map[string]any {
	secs, _ := r.body["sections"].(map[string]any)
	list, _ := secs["tiles"].([]any)
	out := []map[string]any{}
	for _, e := range list {
		m, _ := e.(map[string]any)
		out = append(out, m)
	}
	return out
}

// Acceptance 4, 5, 7 and 10 through the real handler with real auth, roles
// and OIDC: a registered module sends tile data for the subject of an
// account; the desk of that account shows it, without calling the module.
func TestTilesWiring(t *testing.T) {
	ctx := context.Background()
	// Any request to the module is a failure: the desk reads only locally.
	var calls atomic.Int32
	trap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusTeapot)
	}))
	t.Cleanup(trap.Close)

	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	m := surfaceManifest()
	m.Name = map[string]string{"de": "Imkerei", "en": "Beekeeping"}
	m.Permissions = []string{manifest.TilesWrite}
	m.Provides.Tiles = &manifest.TilesProvides{Types: []string{"count", "list"}}
	secret, err := oidc.SetClient(ctx, st, log, cliActor, m, []string{wiredRedirect}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	noPerm := imkereiManifest()
	noPerm.ID, noPerm.Provides = "brett", manifest.Provides{}
	noPermSecret, err := oidc.SetClient(ctx, st, log, cliActor, noPerm, []string{wiredRedirect}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	label, err := ingress.Set(ctx, st, log, cliActor, "imkerei", trap.URL, time.Now())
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
	if err := c.roles.AssignAs(ctx, by, klausID, "imker"); err != nil {
		t.Fatal(err)
	}
	rows := func(account string) int {
		t.Helper()
		var n int
		if err := c.st.DB().QueryRowContext(ctx, `SELECT count(*) FROM module_tiles WHERE account_id = ?`, account).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	body := map[string]any{
		"to": map[string]any{"subject": c.oidc.Subject("imkerei", klausID)},
		"tile": map[string]any{
			"type": "count", "title": map[string]any{"de": "Offene Kontrollen", "en": "Open checks"}, "count": 3, "url": moduleURL + "kontrollen",
		},
	}
	status, raw := tilePost(t, h, "imkerei", secret, body)
	if status != http.StatusAccepted || raw != "{}\n" {
		t.Fatalf("send: %d %s", status, raw)
	}
	r := klaus.want(klaus.do("GET", desk.Prefix, nil), http.StatusOK)
	e := tileEntries(r)
	if len(e) != 1 || e[0]["source"] != "core.tiles" || e[0]["id"] != "imkerei" || e[0]["kind"] != "count" || e[0]["count"] != 3.0 ||
		e[0]["url"] != moduleURL+"kontrollen" {
		t.Fatalf("desk tiles: %v", r.body)
	}
	if calls.Load() != 0 {
		t.Fatalf("the desk called the module %d times", calls.Load())
	}

	// Erika may not see the module, the subject of another module reaches
	// nobody, a wrong secret is 401, the module without the permission
	// 403: the first two answer the same as the valid call.
	for _, sub := range []string{c.oidc.Subject("imkerei", erikaID), c.oidc.Subject("brett", klausID)} {
		body["to"] = map[string]any{"subject": sub}
		if s, out := tilePost(t, h, "imkerei", secret, body); s != status || out != raw {
			t.Fatalf("other recipient: %d %s", s, out)
		}
	}
	if rows(erikaID) != 0 || len(tileEntries(erika.want(erika.do("GET", desk.Prefix, nil), http.StatusOK))) != 0 {
		t.Fatal("erika got tile data")
	}
	if s, _ := tilePost(t, h, "imkerei", "falsch", body); s != http.StatusUnauthorized {
		t.Fatalf("wrong secret: %d", s)
	}
	if s, _ := tilePost(t, h, "brett", noPermSecret, body); s != http.StatusForbidden {
		t.Fatalf("without permission: %d", s)
	}
	// A browser session is no module credential.
	klaus.want(klaus.do("POST", tiles.ModulePath, body), http.StatusUnauthorized)

	// A second call replaces the data; null removes it.
	body["to"] = map[string]any{"subject": c.oidc.Subject("imkerei", klausID)}
	body["tile"] = map[string]any{"type": "list", "title": map[string]any{"de": "Stände"}, "rows": []any{
		map[string]any{"title": map[string]any{"de": "Stand 1"}, "url": moduleURL + "staende/1"},
	}}
	if s, _ := tilePost(t, h, "imkerei", secret, body); s != http.StatusAccepted {
		t.Fatalf("replace: %d", s)
	}
	e = tileEntries(klaus.want(klaus.do("GET", desk.Prefix, nil), http.StatusOK))
	if len(e) != 1 || e[0]["kind"] != "list" || e[0]["count"] != nil || e[0]["url"] != moduleURL || rows(klausID) != 1 {
		t.Fatalf("replaced: %v", e)
	}
	body["tile"] = nil
	if s, _ := tilePost(t, h, "imkerei", secret, body); s != http.StatusAccepted || rows(klausID) != 0 {
		t.Fatalf("remove: %d, rows %d", s, rows(klausID))
	}
	if e := tileEntries(klaus.want(klaus.do("GET", desk.Prefix, nil), http.StatusOK)); len(e) != 0 {
		t.Fatalf("after remove: %v", e)
	}

	// Losing the role hides the data; deleting the account deletes it.
	body["tile"] = map[string]any{"type": "count", "title": map[string]any{"de": "x"}, "count": 1}
	tilePost(t, h, "imkerei", secret, body)
	if err := c.roles.UnassignAs(ctx, by, klausID, "imker"); err != nil {
		t.Fatal(err)
	}
	if e := tileEntries(klaus.want(klaus.do("GET", desk.Prefix, nil), http.StatusOK)); len(e) != 0 || rows(klausID) != 1 {
		t.Fatalf("without the right: %v", e)
	}
	admin.want(admin.do("DELETE", auth.AccountsPrefix+"/"+klausID, nil), http.StatusNoContent)
	if rows(klausID) != 0 {
		t.Fatal("tile data of the deleted account left")
	}
	if calls.Load() != 0 {
		t.Fatalf("the core called the module %d times", calls.Load())
	}
}

func TestNewTilesPanicsOnNil(t *testing.T) {
	d, err := desk.NewHandler(desk.Options{Identifier: headerless{}, Store: storetest.New(t)})
	if err != nil {
		t.Fatal(err)
	}
	for name, f := range map[string]func(){
		"no core": func() { newTiles(nil, d) },
		"no desk": func() { newTiles(&core{}, nil) },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("no panic")
				}
			}()
			f()
		})
	}
}

// headerless identifies nobody.
type headerless struct{}

func (headerless) Identify(*http.Request) (access.Principal, error) {
	return access.Principal{}, access.ErrUnauthenticated
}
