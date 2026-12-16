package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/club"
	"github.com/vereinos/vereinos/core/internal/desk"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// wizards returns the wizard entries of a desk answer.
func wizards(t *testing.T, r reply) []map[string]any {
	t.Helper()
	secs, _ := r.body["sections"].(map[string]any)
	list, _ := secs["wizards"].([]any)
	out := []map[string]any{}
	for _, e := range list {
		m, _ := e.(map[string]any)
		out = append(out, m)
	}
	return out
}

func tileIDs(r reply) string {
	return fmt.Sprint(r.body["tiles"])
}

// The desk through the real handler: core.setup shows the setup wizard to
// accounts with core.club.write while it is open or postponed; tiles are
// per account and go with it.
func TestDeskWiring(t *testing.T) {
	ctx := context.Background()
	c, h, code := newWiredCore(t, storetest.New(t))

	anon := newBrowser(t, h)
	anon.want(anon.do("GET", desk.Prefix, nil), http.StatusUnauthorized)
	anon.want(anon.do("PUT", desk.TilesPath, map[string]any{"tiles": []any{}}), http.StatusUnauthorized)

	admin := newBrowser(t, h)
	admin.setup(code)
	klaus, klausID, _ := invited(t, h, admin, "Klaus")

	r := admin.want(admin.do("GET", desk.Prefix+"?tz=Europe/Berlin", nil), http.StatusOK)
	if r.header.Get("Cache-Control") != "no-store" || fmt.Sprint(r.body["active"]) != "[today new tiles wizards]" || fmt.Sprint(r.body["unavailable"]) != "[]" {
		t.Fatalf("admin desk: %v %v", r.body, r.header)
	}
	if w := wizards(t, r); len(w) != 1 || w[0]["source"] != "core.setup" {
		t.Fatalf("open wizard: %v", w)
	}

	for _, tt := range []struct {
		state club.WizardState
		step  int
		text  string // "" = no entry
	}{
		{club.WizardLater, 3, "setup.textDomain"},
		{club.WizardOpen, 0, "setup.text"},
		{club.WizardOpen, 1, "setup.text"},
		{club.WizardLater, 4, "setup.textSecurity"},
		{club.WizardDone, 4, ""},
		{club.WizardDismissed, 1, ""},
	} {
		admin.want(admin.do("PUT", club.Prefix+"/wizard", map[string]any{"state": tt.state, "step": tt.step}), http.StatusOK)
		w := wizards(t, admin.want(admin.do("GET", desk.Prefix, nil), http.StatusOK))
		if tt.text == "" {
			if len(w) != 0 {
				t.Errorf("%s/%d: entries %v", tt.state, tt.step, w)
			}
			continue
		}
		if len(w) != 1 {
			t.Errorf("%s/%d: entries %v", tt.state, tt.step, w)
			continue
		}
		e := w[0]
		text, _ := e["text"].(map[string]any)
		title, _ := e["title"].(map[string]any)
		step, _ := e["step"].(map[string]any)
		if e["id"] != "setup" || e["url"] != "/verwaltung/verein/einrichten" || text["key"] != tt.text || title["key"] != "setup.title" ||
			step["done"] != float64(tt.step) || step["total"] != 5.0 {
			t.Errorf("%s/%d: entry %v", tt.state, tt.step, e)
		}
	}

	// Without core.club.write: no entry, whatever the wizard says.
	admin.want(admin.do("PUT", club.Prefix+"/wizard", map[string]any{"state": "later", "step": 2}), http.StatusOK)
	if w := wizards(t, klaus.want(klaus.do("GET", desk.Prefix, nil), http.StatusOK)); len(w) != 0 {
		t.Fatalf("entry without the right: %v", w)
	}

	// Tiles: each account sees and changes only its own.
	admin.want(admin.do("PUT", desk.TilesPath, map[string]any{"tiles": []map[string]any{{"id": "imkerei", "hidden": true}, {"id": "brett"}}}), http.StatusOK)
	klaus.want(klaus.do("PUT", desk.TilesPath, map[string]any{"tiles": []map[string]any{{"id": "brett"}}}), http.StatusOK)
	if got := tileIDs(admin.want(admin.do("GET", desk.Prefix, nil), http.StatusOK)); got != "[map[hidden:true id:imkerei] map[hidden:false id:brett]]" {
		t.Fatalf("admin tiles = %s", got)
	}
	if got := tileIDs(klaus.want(klaus.do("GET", desk.Prefix, nil), http.StatusOK)); got != "[map[hidden:false id:brett]]" {
		t.Fatalf("klaus tiles = %s", got)
	}
	// Writing needs the own origin, as every write of the core.
	foreign := admin.do("PUT", desk.TilesPath, map[string]any{"tiles": []any{}}, func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") })
	admin.want(foreign, http.StatusUnauthorized)

	// Deleting the account deletes its tiles.
	admin.want(admin.do("DELETE", auth.AccountsPrefix+"/"+klausID, nil), http.StatusNoContent)
	var n int
	if err := c.st.DB().QueryRowContext(ctx, `SELECT count(*) FROM desk_tiles WHERE account_id = ?`, klausID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("tiles of the deleted account: %d, %v", n, err)
	}
}

type fakeRights struct {
	ok  bool
	err error
}

func (f fakeRights) HasRight(context.Context, string, access.Right) (bool, error) { return f.ok, f.err }

type fakeWizard struct {
	w   club.Wizard
	err error
}

func (f fakeWizard) Wizard(context.Context) (club.Wizard, error) { return f.w, f.err }

// Errors of rights or club make the source fail, so the desk names it
// unavailable instead of hiding the wizard silently.
func TestSetupSourceErrors(t *testing.T) {
	boom := errors.New("boom")
	req := desk.Request{AccountID: "a"}
	if _, err := (setupSource{rights: fakeRights{err: boom}, club: fakeWizard{}}).Items(context.Background(), req); !errors.Is(err, boom) {
		t.Fatalf("rights error = %v", err)
	}
	if _, err := (setupSource{rights: fakeRights{ok: true}, club: fakeWizard{err: boom}}).Items(context.Background(), req); !errors.Is(err, boom) {
		t.Fatalf("club error = %v", err)
	}
	items, err := (setupSource{rights: fakeRights{ok: false}, club: fakeWizard{err: boom}}).Items(context.Background(), req)
	if err != nil || len(items) != 0 {
		t.Fatalf("without the right: %v, %v", items, err)
	}
}
