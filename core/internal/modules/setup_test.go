package modules

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/manifest"
)

// setupRights gives "admin" (account a) termine.verwalten; checking the
// rights of "viewer" (account v) fails.
type setupRights struct{}

func (setupRights) HasRight(_ context.Context, id string, r access.Right) (bool, error) {
	if id == "v" {
		return false, errors.New("database locked")
	}
	return id == "a" && r == "termine.verwalten", nil
}

func TestListSetup(t *testing.T) {
	reg := func(context.Context) ([]Registered, error) {
		return []Registered{
			{ID: "imkerei", Name: map[string]string{"en": "Beekeeping"}},
			{ID: "termine", Name: map[string]string{"en": "Dates"}, Setup: &manifest.Setup{Path: "/einrichten", Right: "termine.verwalten"}},
			{ID: "alt", Setup: &manifest.Setup{Path: "/", Right: "alt.verwalten"}},
		}, nil
	}
	for _, state := range []string{"open", "later", "dismissed", "done", "unknown"} {
		t.Run(state, func(t *testing.T) {
			h := newTestHandler(t, Options{
				Registered: reg,
				URLs: func() map[string]string {
					return map[string]string{"imkerei": "https://imkerei.verein.test", "termine": "https://termine.verein.test/"}
				},
				SetupState: func(id string) string { return map[string]string{"termine": state, "alt": "open"}[id] },
				Rights:     setupRights{},
			})
			_, a := get(t, h, "admin")
			if _, ok := byID(t, a, "imkerei")["setup"]; ok {
				t.Fatalf("a module without setup has one: %v", byID(t, a, "imkerei"))
			}
			if got := fmt.Sprint(byID(t, a, "termine")["setup"]); got != fmt.Sprintf("map[allowed:true state:%s url:https://termine.verein.test/einrichten]", state) {
				t.Fatalf("termine: %s", got)
			}
			// Without the right: the state, no address.
			if got := fmt.Sprint(byID(t, a, "alt")["setup"]); got != "map[allowed:false state:open]" {
				t.Fatalf("alt: %s", got)
			}
			// A failed check counts as without the right.
			_, v := get(t, h, "viewer")
			if got := fmt.Sprint(byID(t, v, "termine")["setup"]); got != fmt.Sprintf("map[allowed:false state:%s]", state) {
				t.Fatalf("viewer: %s", got)
			}
		})
	}
	// Without the cache of the core no module has setup.
	h := newTestHandler(t, Options{Registered: reg})
	_, a := get(t, h, "admin")
	if _, ok := byID(t, a, "termine")["setup"]; ok {
		t.Fatal("setup without SetupState")
	}
}

// After an install or update the core started has succeeded, Succeeded is
// told; not after a failed one or a removal.
func TestSucceededAfterJob(t *testing.T) {
	for _, tc := range []struct {
		name, path, body, state string
		want                    []string
	}{
		{"install succeeded", Prefix + "/imkerei/install", installBody, JobSucceeded, []string{"install/imkerei"}},
		{"install failed", Prefix + "/imkerei/install", installBody, JobFailed, nil},
		{"remove succeeded", Prefix + "/imkerei/remove", `{"purge":false}`, JobSucceeded, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sup := &fakeSup{}
			var told []string
			h := newTestHandler(t, Options{Supervisor: sup, Succeeded: func(action, module string) { told = append(told, action+"/"+module) }})
			rec := do(t, h, "admin", http.MethodPost, tc.path, tc.body)
			var res struct{ Job struct{ ID string } }
			if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || rec.Code != http.StatusAccepted {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			do(t, h, "admin", http.MethodGet, JobsPath, "")
			if told != nil {
				t.Fatalf("told while running: %v", told)
			}
			sup.finish(res.Job.ID, tc.state, "")
			do(t, h, "admin", http.MethodGet, JobsPath, "")
			do(t, h, "admin", http.MethodGet, JobsPath, "")
			if !slices.Equal(told, tc.want) {
				t.Fatalf("told %v, want %v", told, tc.want)
			}
		})
	}
}

func TestSucceededAfterUpdate(t *testing.T) {
	e := newUpdateEnv(t)
	var told []string
	e.h.opts.Succeeded = func(action, module string) { told = append(told, action+"/"+module) }
	id := e.start(t)
	e.sup.finish(id, JobSucceeded, "")
	do(t, e.h, "admin", http.MethodGet, JobsPath, "")
	if !slices.Equal(told, []string{"update/imkerei"}) {
		t.Fatalf("told %v", told)
	}
}
