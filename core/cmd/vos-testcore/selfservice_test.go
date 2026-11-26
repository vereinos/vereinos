package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

var selfServiceDir = filepath.Join("..", "..", "..", "sdk", "testdata", "selfservice")

const meinbereichHost = "http://meinbereich-test2345.localhost:8399"

// selfServiceCore is a test core of imkerei with the self-test page, the
// menu group and, if withFixture, the manifests of "For me", as
// scripts/browsercheck starts it.
func selfServiceCore(t *testing.T, withFixture bool) http.Handler {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the self-test page is served on a unix socket, as in the container")
	}
	dir, err := os.MkdirTemp("", "vtc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	up, stop, err := serveSelftest(filepath.Join(dir, "s.sock"), quiet)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	cfg := Config{
		ManifestPath: filepath.Join("..", "..", "..", "modules", "imkerei", "module.json"),
		Secret:       testSecret, TopbarJS: "/dev/null", NavJS: "/dev/null",
		Rights: []string{"imkerei.staende.lesen"}, Upstream: newFakeModule(t).srv.URL, SelftestUpstream: up, GroupDir: groupDir, Logger: quiet,
	}
	if withFixture {
		cfg.SelfServiceDir = selfServiceDir
	}
	tc, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tc.Close)
	return tc.Handler()
}

type selfServiceAnswer struct {
	Modules     []map[string]any `json:"modules"`
	Groups      []map[string]any `json:"groups"`
	SelfService []struct {
		Module string            `json:"module"`
		Name   map[string]string `json:"name"`
		URL    string            `json:"url"`
	} `json:"selfService"`
}

// topbarAs asks the top bar as the person of PersonCookie value person
// (empty: Anna), from the host of the self-test page.
func topbarAs(t *testing.T, h http.Handler, person string) selfServiceAnswer {
	t.Helper()
	resp := do(t, h, http.MethodGet, "http://localhost:8399/api/v1/topbar", nil, func(r *http.Request) {
		r.Header.Set("Origin", "http://selftest-test2345.localhost:8399")
		if person != "" {
			r.AddCookie(&http.Cookie{Name: PersonCookie, Value: person})
		}
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("topbar as %q: %d", person, resp.StatusCode)
	}
	var a selfServiceAnswer
	if err := json.NewDecoder(resp.Body).Decode(&a); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestSelfServiceFixture(t *testing.T) {
	with, without := selfServiceCore(t, true), selfServiceCore(t, false)
	for _, tc := range []struct {
		person string
		sees   bool
	}{
		{"", true}, {"ida", true}, {"kai", true}, {"tom", false}, {"gina", false},
	} {
		t.Run("person "+tc.person, func(t *testing.T) {
			a := topbarAs(t, with, tc.person)
			if !tc.sees {
				if len(a.SelfService) != 0 {
					t.Fatalf("selfService = %+v, want none", a.SelfService)
				}
			} else if len(a.SelfService) != 1 || a.SelfService[0].Module != "meinbereich" || a.SelfService[0].URL != meinbereichHost+"/selfservice/" ||
				a.SelfService[0].Name["de"] != "Mein Bereich" || a.SelfService[0].Name["en"] != "My area" {
				t.Fatalf("selfService = %+v", a.SelfService)
			}
			// The right nobody holds keeps the fixture out of the app
			// grid; without it everything is as before.
			b := topbarAs(t, without, tc.person)
			if len(b.SelfService) != 0 {
				t.Fatalf("without the fixture: selfService = %+v", b.SelfService)
			}
			if !reflect.DeepEqual(a.Modules, b.Modules) || !reflect.DeepEqual(a.Groups, b.Groups) {
				t.Fatalf("modules or groups differ:\nwith    %v %v\nwithout %v %v", a.Modules, a.Groups, b.Modules, b.Groups)
			}
		})
	}

	// The test page: through the ingress with its CSP, with the top bar
	// and only scripts from files.
	resp := do(t, with, http.MethodGet, meinbereichHost+"/selfservice/", nil, nil)
	raw, _ := io.ReadAll(resp.Body)
	body := string(raw)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Security-Policy") != wantCSP {
		t.Fatalf("test page: %d, CSP %q", resp.StatusCode, resp.Header.Get("Content-Security-Policy"))
	}
	for _, w := range []string{`<vos-topbar core="http://localhost:8399" current="meinbereich"`, `<h1 id="title">Mein Bereich</h1>`, `src="http://localhost:8399/sdk/topbar.v1.js"`} {
		if !strings.Contains(body, w) {
			t.Errorf("test page lacks %s", w)
		}
	}
	if strings.Count(body, "<script") != strings.Count(body, "<script src=") || strings.Contains(body, "style=") || strings.Contains(body, "<style") {
		t.Error("test page has inline script or style")
	}
	// Its host gets the CORS answer of the top bar.
	cors := do(t, with, http.MethodGet, "http://localhost:8399/api/v1/topbar", nil, func(r *http.Request) { r.Header.Set("Origin", meinbereichHost) })
	if cors.Header.Get("Access-Control-Allow-Origin") != meinbereichHost {
		t.Errorf("no CORS answer for the host of the fixture")
	}
	if resp := do(t, with, http.MethodGet, meinbereichHost+"/selfservice/fehlt", nil, nil); resp.StatusCode != http.StatusNotFound {
		t.Errorf("unknown page: %d", resp.StatusCode)
	}
}

// No real module bears the ID of the fixture.
func TestSelfServiceFixtureIDIsNoModule(t *testing.T) {
	ms, err := loadSelfServiceFixtures(selfServiceDir)
	if err != nil || len(ms) != 1 || ms[0].ID != "meinbereich" {
		t.Fatalf("fixtures = %v, %v", ms, err)
	}
	if _, err := os.Stat(filepath.Join("..", "..", "..", "modules", ms[0].ID)); !os.IsNotExist(err) {
		t.Fatalf("modules/%s exists: %v", ms[0].ID, err)
	}
}

func TestLoadSelfServiceFixtures(t *testing.T) {
	if _, err := loadSelfServiceFixtures(t.TempDir()); err == nil {
		t.Error("empty directory accepted")
	}
	// A module without a page for members is no fixture.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "imkerei.json"), mustRead(t, filepath.Join("..", "..", "..", "modules", "imkerei", "module.json")), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadSelfServiceFixtures(dir); err == nil {
		t.Error("module without a page for members accepted")
	}
	// Nor one without a right of its own: it would show in every app grid.
	dir = t.TempDir()
	noRight := strings.Replace(string(mustRead(t, filepath.Join(selfServiceDir, "meinbereich.json"))), `["meinbereich.lesen"]`, `[]`, 1)
	if err := os.WriteFile(filepath.Join(dir, "meinbereich.json"), []byte(noRight), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadSelfServiceFixtures(dir); err == nil {
		t.Error("fixture without a right accepted")
	}
}
