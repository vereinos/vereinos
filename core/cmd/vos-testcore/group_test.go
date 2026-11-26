package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

var groupDir = filepath.Join("..", "..", "..", "sdk", "testdata", "group")

// groupCore is a test core of module with the self-test page and the
// manifests of the menu group.
func groupCore(t *testing.T, module string, rights []string) http.Handler {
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
	tc, err := New(Config{
		ManifestPath: filepath.Join("..", "..", "..", "modules", module, "module.json"),
		Secret:       testSecret, TopbarJS: "/dev/null", NavJS: "/dev/null",
		Rights: rights, Upstream: newFakeModule(t).srv.URL, SelftestUpstream: up, GroupDir: groupDir, Logger: quiet,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tc.Close)
	return tc.Handler()
}

type groupAnswer struct {
	Modules []struct{ ID string }
	Groups  []struct {
		ID    string
		Name  map[string]string
		URL   string
		Pages []struct {
			Module string
			Label  map[string]string
			Icon   string
			URL    string
		}
	}
}

func topbarFrom(t *testing.T, h http.Handler, origin string) groupAnswer {
	t.Helper()
	resp := do(t, h, http.MethodGet, "http://localhost:8399/api/v1/topbar", nil, func(r *http.Request) { r.Header.Set("Origin", origin) })
	if resp.StatusCode != 200 || resp.Header.Get("Access-Control-Allow-Origin") != origin {
		t.Fatalf("topbar from %s: %d, CORS %q", origin, resp.StatusCode, resp.Header.Get("Access-Control-Allow-Origin"))
	}
	var a groupAnswer
	if err := json.NewDecoder(resp.Body).Decode(&a); err != nil {
		t.Fatal(err)
	}
	return a
}

func pageURLs(a groupAnswer) []string {
	var out []string
	for _, g := range a.Groups {
		for _, p := range g.Pages {
			out = append(out, p.Module+" "+p.Label["de"]+" "+p.Icon+" "+p.URL)
		}
	}
	return out
}

func TestGroupFixtures(t *testing.T) {
	h := groupCore(t, "imkerei", []string{"imkerei.staende.lesen"})
	const host = "http://gruppentest-test2345.localhost:8399"
	a := topbarFrom(t, h, host)
	var ids []string
	for _, m := range a.Modules {
		ids = append(ids, m.ID)
	}
	if want := []string{"finanzen", "gruppentest", "imkerei"}; !slices.Equal(ids, want) {
		t.Fatalf("modules = %v, want %v", ids, want)
	}
	want := []string{
		"finanzen Kassenbuch list http://finanzen-test2345.localhost:8399/group/",
		"finanzen Kassenbericht description http://finanzen-test2345.localhost:8399/group/bericht",
		"gruppentest Gruppentest people http://gruppentest-test2345.localhost:8399/group/",
	}
	if got := pageURLs(a); !slices.Equal(got, want) || a.Groups[0].ID != "finanzen" || a.Groups[0].URL != "http://finanzen-test2345.localhost:8399/group/" || a.Groups[0].Name["de"] != "Finanzen" {
		t.Fatalf("groups = %+v\npages %v", a.Groups, got)
	}

	for _, tc := range []struct{ path, title, current string }{
		{"/group/", "Gruppentest", "/group/"},
		{"/group/notizen", "Notizen", "/group/notizen"},
		{"/group/bericht", "Kassenbericht", ""},
	} {
		resp := do(t, h, http.MethodGet, host+tc.path, nil, nil)
		raw, _ := io.ReadAll(resp.Body)
		body := string(raw)
		if resp.StatusCode != 200 || resp.Header.Get("Content-Security-Policy") != wantCSP {
			t.Fatalf("%s: %d, CSP %q", tc.path, resp.StatusCode, resp.Header.Get("Content-Security-Policy"))
		}
		for _, w := range []string{`<vos-topbar core="http://localhost:8399" current="finanzen"`, `<vos-nav group="finanzen">`, `<h1 id="title">` + tc.title + "</h1>", `src="http://localhost:8399/sdk/nav.v1.js"`} {
			if !strings.Contains(body, w) {
				t.Errorf("%s lacks %s", tc.path, w)
			}
		}
		if n := strings.Count(body, `<a href="/group/`); n != 2 {
			t.Errorf("%s: %d own entries, want 2", tc.path, n)
		}
		current := strings.Count(body, `aria-current="page"`)
		if tc.current == "" && current != 0 || tc.current != "" && (current != 1 || !strings.Contains(body, `<a href="`+tc.current+`" icon="`)) {
			t.Errorf("%s: %d current entries", tc.path, current)
		}
		if strings.Count(body, "<script") != strings.Count(body, "<script src=") || strings.Contains(body, "style=") || strings.Contains(body, "<style") {
			t.Errorf("%s has inline script or style", tc.path)
		}
	}
	// The anchor serves the same test page, the other paths do not exist.
	if resp := do(t, h, http.MethodGet, "http://finanzen-test2345.localhost:8399/group/", nil, nil); resp.StatusCode != 200 {
		t.Errorf("anchor host: %d", resp.StatusCode)
	}
	if resp := do(t, h, http.MethodGet, host+"/group/fehlt", nil, nil); resp.StatusCode != 404 {
		t.Errorf("unknown page: %d", resp.StatusCode)
	}
}

// With the treasury under test, the module keeps its host and takes over
// the pages of its fixture; there is no second "finanzen". Below the
// fixture's ingress path its host serves the test page, everything else
// stays with the module.
func TestGroupFixturesWithTheAnchorUnderTest(t *testing.T) {
	h := groupCore(t, "finanzen", []string{"finanzen.lesen"})
	a := topbarFrom(t, h, "http://finanzen-test2345.localhost:8399")
	var ids []string
	for _, m := range a.Modules {
		ids = append(ids, m.ID)
	}
	if want := []string{"finanzen", "gruppentest"}; !slices.Equal(slices.Sorted(slices.Values(ids)), want) {
		t.Fatalf("modules = %v, want %v", ids, want)
	}
	if got := pageURLs(a); len(got) != 3 || !strings.HasPrefix(got[0], "finanzen Kassenbuch list http://finanzen-test2345.localhost:8399/group/") {
		t.Fatalf("pages = %v", got)
	}

	for _, tc := range []struct {
		url, title string // title "": the module answers
		status     int
	}{
		{"http://finanzen-test2345.localhost:8399/group/", "Gruppentest", 200},
		{"http://finanzen-test2345.localhost:8399/group/bericht", "Kassenbericht", 200},
		{"http://finanzen-test2345.localhost:8399/group/fehlt", "", 404},
		{"http://FINANZEN-test2345.localhost:8399/group/bericht", "Kassenbericht", 200},
		{"http://gruppentest-test2345.localhost:8399/group/notizen", "Notizen", 200},
		{"http://finanzen-test2345.localhost:8399/", "", 200},
		{"http://finanzen-test2345.localhost:8399/groupe", "", 200},
	} {
		resp := do(t, h, http.MethodGet, tc.url, nil, nil)
		raw, _ := io.ReadAll(resp.Body)
		body := string(raw)
		if resp.StatusCode != tc.status {
			t.Errorf("%s: %d, want %d", tc.url, resp.StatusCode, tc.status)
		}
		page := strings.Contains(body, "Prüfseite der Menügruppe")
		if tc.title != "" && (!page || !strings.Contains(body, `<h1 id="title">`+tc.title+"</h1>")) {
			t.Errorf("%s: no test page %q: %.80s", tc.url, tc.title, body)
		}
		if tc.status == 200 && tc.title == "" && (page || !strings.Contains(body, "<title>Imkerei</title>")) {
			t.Errorf("%s: not the module: %.80s", tc.url, body)
		}
		if page && !strings.Contains(body, `<link rel="stylesheet" href="/group/nav.css">`) {
			t.Errorf("%s: style sheet outside /group/", tc.url)
		}
	}
	// The style sheet of the test page comes from below /group/ too.
	if resp := do(t, h, http.MethodGet, "http://finanzen-test2345.localhost:8399/group/nav.css", nil, nil); resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/css") {
		t.Errorf("nav.css on the anchor host: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
}

func TestLoadGroupFixtures(t *testing.T) {
	ms, err := loadGroupFixtures(groupDir)
	if err != nil || len(ms) != 2 || ms[0].ID != "finanzen" || ms[1].ID != "gruppentest" {
		t.Fatalf("fixtures = %v, %v", ms, err)
	}
	if _, err := loadGroupFixtures(t.TempDir()); err == nil {
		t.Error("empty directory accepted")
	}
	// A module with rights or without a group is no fixture.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "imkerei.json"), mustRead(t, filepath.Join("..", "..", "..", "modules", "imkerei", "module.json")), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadGroupFixtures(dir); err == nil {
		t.Error("module without a group accepted")
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
