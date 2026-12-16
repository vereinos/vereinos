package modsetup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/desk"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/modcall"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

const (
	treasurer = "00000000-0000-4000-8000-00000000000a"
	member    = "00000000-0000-4000-8000-00000000000b"
)

// rights gives treasurer beitraege.verwalten and nobody anything else.
type rights struct{}

func (rights) HasRight(_ context.Context, id string, r access.Right) (bool, error) {
	return id == treasurer && r == "beitraege.verwalten", nil
}

type headerIdentifier struct{}

func (headerIdentifier) Identify(r *http.Request) (access.Principal, error) {
	id := r.Header.Get("X-Account")
	if id == "" {
		return access.Principal{}, access.ErrUnauthenticated
	}
	return access.Principal{ID: id}, nil
}

var moduleURLs = func() map[string]string { return map[string]string{"beitraege": "https://beitraege.verein.test/"} }

func items(t *testing.T, e *env, account string) []desk.Item {
	t.Helper()
	got, err := e.cache.DeskSource(rights{}, moduleURLs).Items(context.Background(), desk.Request{AccountID: account})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestDeskSource(t *testing.T) {
	src := (&Cache{}).DeskSource(rights{}, moduleURLs)
	if src.Key() != "core.modsetup" || src.Section() != desk.SectionWizards {
		t.Fatalf("key %q, section %q", src.Key(), src.Section())
	}
	for _, tc := range []struct {
		name, body string
		card       bool
	}{
		{"open", openBody, true},
		{"later", `{"contract":"vos-setup.v1","module":"beitraege","state":"later"}`, true},
		{"dismissed", `{"contract":"vos-setup.v1","module":"beitraege","state":"dismissed"}`, false},
		{"done", `{"contract":"vos-setup.v1","module":"beitraege","state":"done"}`, false},
		{"with url", `{"contract":"vos-setup.v1","module":"beitraege","state":"open","url":"https://evil.example"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.mod.set(http.StatusOK, tc.body)
			e.settled()
			got := items(t, e, treasurer)
			if !tc.card {
				if len(got) != 0 {
					t.Fatalf("items = %+v", got)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("items = %+v", got)
			}
			it := got[0]
			if it.ID != "beitraege" || it.URL != "https://beitraege.verein.test/einrichten" ||
				it.Title.ByLang["de"] != "Beiträge einrichten" || it.Title.ByLang["en"] != "Set up Fees" || it.Text != nil {
				t.Fatalf("item = %+v", it)
			}
			if tc.name == "open" && (it.Step == nil || *it.Step != (desk.Progress{Done: 1, Total: 3})) {
				t.Fatalf("step = %+v", it.Step)
			}
			if tc.name == "later" && it.Step != nil {
				t.Fatalf("step = %+v", it.Step)
			}
			// Without the right of provides.setup no card.
			if got := items(t, e, member); len(got) != 0 {
				t.Fatalf("member sees %+v", got)
			}
		})
	}
}

// Unknown before the first answer, with the module disturbed, and without
// an address of the module: no card.
func TestDeskSourceWithoutCard(t *testing.T) {
	e := newEnv(t)
	if got := items(t, e, treasurer); len(got) != 0 {
		t.Fatalf("before the first answer: %+v", got)
	}
	e.cache.Wait()
	noURL, err := e.cache.DeskSource(rights{}, func() map[string]string { return nil }).Items(context.Background(), desk.Request{AccountID: treasurer})
	if err != nil || len(noURL) != 0 {
		t.Fatalf("without address: %+v %v", noURL, err)
	}

	d := newEnv(t)
	d.disturbed.Store(true)
	d.settled()
	if got := items(t, d, treasurer); len(got) != 0 {
		t.Fatalf("disturbed: %+v", got)
	}

	// A module without a valid setup is not listed: no card.
	n := newEnv(t)
	n.listed.Store(false)
	if got := items(t, n, treasurer); len(got) != 0 {
		t.Fatalf("without setup: %+v", got)
	}
}

func TestTitle(t *testing.T) {
	for _, tc := range []struct {
		name   map[string]string
		de, en string
	}{
		{map[string]string{"de": "Beiträge", "en": "Fees"}, "Beiträge einrichten", "Set up Fees"},
		{map[string]string{"en": "Fees"}, "Fees einrichten", "Set up Fees"},
		{nil, "beitraege einrichten", "Set up beitraege"},
	} {
		got := Title(Module{ID: "beitraege", Name: tc.name})
		if got["de"] != tc.de || got["en"] != tc.en {
			t.Errorf("Title(%v) = %v", tc.name, got)
		}
	}
	if got := URL("https://b.verein.test", manifest.Setup{Path: "/"}); got != "https://b.verein.test/" {
		t.Errorf("URL = %s", got)
	}
}

// A module that sleeps 5 s does not hold up the desk: the source reads
// the cache only.
func TestDeskDoesNotWait(t *testing.T) {
	e := newEnv(t)
	e.settled()
	e.advance(MaxAge)
	e.mod.delay = 5 * time.Second
	st := storetest.New(t)
	if _, err := st.DB().Exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, 'X', '2026-10-25T00:00:00Z')`, treasurer); err != nil {
		t.Fatal(err)
	}
	h, err := desk.NewHandler(desk.Options{Identifier: headerIdentifier{}, Store: st})
	if err != nil {
		t.Fatal(err)
	}
	h.Register(e.cache.DeskSource(rights{}, moduleURLs))
	start := time.Now()
	r := httptest.NewRequest(http.MethodGet, desk.Prefix, nil)
	r.Header.Set("X-Account", treasurer)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if d := time.Since(start); d > desk.SourceTimeout {
		t.Fatalf("the desk took %v", d)
	}
	var resp desk.Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil || w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if len(resp.Unavailable) != 0 || len(resp.Sections[desk.SectionWizards]) != 1 || resp.Sections[desk.SectionWizards][0].Source != DeskKey {
		t.Fatalf("answer %+v", resp)
	}
}

// openCaller answers GET /vos/setup of every module with an open wizard.
type openCaller struct{}

func (openCaller) Do(_ context.Context, req modcall.Request) (*modcall.Response, error) {
	return &modcall.Response{Status: http.StatusOK, Body: []byte(`{"contract":"vos-setup.v1","module":"` + req.Module + `","state":"open"}`)}, nil
}

// failingRights fails the check of the right of module alpha.
type failingRights struct{}

func (failingRights) HasRight(_ context.Context, _ string, r access.Right) (bool, error) {
	if r == "alpha.verwalten" {
		return false, errors.New("store closed for " + treasurer)
	}
	return true, nil
}

// A failed check of the right hides only the card of that module.
func TestDeskSourceRightFails(t *testing.T) {
	logs := &bytes.Buffer{}
	c := New(Options{
		Caller: openCaller{},
		Modules: func(context.Context) ([]Module, error) {
			return []Module{
				{ID: "alpha", Setup: manifest.Setup{Path: "/", Right: "alpha.verwalten"}, Upstream: "http://alpha:8080"},
				{ID: "beta", Setup: manifest.Setup{Path: "/", Right: "beta.verwalten"}, Upstream: "http://beta:8080"},
			}, nil
		},
		Logger: slog.New(slog.NewTextHandler(logs, nil)),
	})
	t.Cleanup(c.Close)
	if err := c.RefreshAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	c.Wait()
	urls := func() map[string]string {
		return map[string]string{"alpha": "https://alpha.verein.test/", "beta": "https://beta.verein.test/"}
	}
	got, err := c.DeskSource(failingRights{}, urls).Items(context.Background(), desk.Request{AccountID: treasurer})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "beta" {
		t.Fatalf("items = %+v", got)
	}
	log := logs.String()
	if !strings.Contains(log, "module=alpha") || strings.Contains(log, treasurer) || strings.Contains(log, "store closed") {
		t.Fatalf("log = %s", log)
	}
}
