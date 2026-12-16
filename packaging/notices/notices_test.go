package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// tree creates dir with the given files (name → content) and returns it.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func goListJSON(t *testing.T, pkgs ...goPackage) []byte {
	t.Helper()
	var b bytes.Buffer
	for _, p := range pkgs {
		if err := json.NewEncoder(&b).Encode(p); err != nil {
			t.Fatal(err)
		}
	}
	return b.Bytes()
}

// fakeGo answers `go list` with out[platform] and `go env` with goroot.
func fakeGo(out map[string][]byte, goroot string) lister {
	return func(platform string, args ...string) ([]byte, error) {
		if args[0] == "env" {
			return []byte("go1.99.0\n" + goroot + "\n"), nil
		}
		o, ok := out[platform]
		if !ok {
			return nil, fmt.Errorf("no go list output for platform %q", platform)
		}
		return o, nil
	}
}

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRun(t *testing.T) {
	goroot := tree(t, map[string]string{"LICENSE": "go licence\n", "README.md": "not a licence\n"})
	libc := tree(t, map[string]string{
		"LICENSE":              "libc licence\n",
		"LICENSE-3RD-PARTY.md": "musl licence\n",
		"AUTHORS":              "not a licence\n",
		"license/README":       "a directory, not a file\n",
	})
	sqlite := tree(t, map[string]string{"LICENSE": "sqlite licence"})
	gpl := tree(t, map[string]string{"COPYING": "gpl text\n", "Patents.txt": "patent grant\n"})
	nolic := tree(t, map[string]string{"README.md": "no licence here\n"})
	own := tree(t, map[string]string{"LICENSE": "EUPL\n"})
	react := tree(t, map[string]string{"LICENSE": "react licence\n"})
	reactPeer := tree(t, map[string]string{"LICENSE": "react licence\n"})
	scheduler := tree(t, map[string]string{"notice.md": "scheduler notice\r\n"})
	ui := tree(t, map[string]string{"LICENSE": "workspace\n"})
	nopkg := tree(t, map[string]string{"package.json": "{}"})

	goOut := goListJSON(t,
		goPackage{Standard: true},
		goPackage{Module: &goModule{Path: "vereinos.org/vereinos", Main: true, Dir: own}},
		// The SDK module from ./sdk (replace in the root go.mod): own code.
		goPackage{Module: &goModule{Path: "vereinos.org/vereinos/sdk", Version: "v0.0.0-00010101000000-000000000000",
			Replace: &goModule{Path: "./sdk", Dir: own}}},
		goPackage{Module: &goModule{Path: "modernc.org/sqlite", Version: "v1.40.0", Dir: sqlite}},
		goPackage{Module: &goModule{Path: "modernc.org/libc", Version: "v1.79.0", Dir: libc}},
		goPackage{Module: &goModule{Path: "modernc.org/libc", Version: "v1.79.0", Dir: libc}},
	)
	goArm := goListJSON(t,
		goPackage{Module: &goModule{Path: "example.org/gpl", Version: "v1.0.0", Dir: gpl}},
	)
	goNoLic := goListJSON(t, goPackage{Module: &goModule{Path: "example.org/nolic", Version: "v0.0.1", Dir: nolic}})

	dir := t.TempDir()
	npm := writeFile(t, dir, "npm.json", fmt.Sprintf(`[{"name":"@vereinos/app","version":"0.0.0","path":%q,"dependencies":{
		"@vereinos/ui":{"version":"link:../ui","path":%q,"dependencies":{"scheduler":{"version":"0.27.0","path":%q}}},
		"react":{"version":"19.3.1","path":%q},
		"react-dom":{"version":"19.3.1","path":%q,"dependencies":{"react":{"version":"19.3.1","path":%q}}}}}]`,
		ui, ui, scheduler, react, react, reactPeer))
	npmNoLic := writeFile(t, dir, "nolic.json", fmt.Sprintf(`[{"name":"@vereinos/chat","path":%q,"dependencies":{"tiny":{"version":"1.0.0","path":%q}}}]`, ui, nopkg))
	noExc := writeFile(t, dir, "none.txt", "# nothing\n")
	exc := writeFile(t, dir, "exc.txt", "# comment\n\ntiny | MIT | text only in README | https://example.org/tiny#license\n")
	badExc := writeFile(t, dir, "bad.txt", "tiny | MIT\n")

	golist := fakeGo(map[string][]byte{"": goOut, "linux/amd64": goOut, "linux/arm64": goArm, "nolic": goNoLic}, goroot)
	header := strings.Split(header, "\n")[0]

	tests := []struct {
		name    string
		args    []string
		want    []string // in this order
		absent  []string
		missing []string // components on stderr
		usage   bool
	}{
		{
			name: "go modules and std, own module left out",
			args: []string{"-exceptions", noExc, "go", "./core/cmd/vos-core"},
			want: []string{header,
				"== modernc.org/libc v1.79.0 (go)\n-- LICENSE\nlibc licence\n-- LICENSE-3RD-PARTY.md\nmusl licence\n",
				"== modernc.org/sqlite v1.40.0 (go)\n-- LICENSE\nsqlite licence\n",
				"== std go1.99.0 (go)\n-- LICENSE\ngo licence\n"},
			absent: []string{"vereinos.org/vereinos", "EUPL", "AUTHORS", "not a licence", "a directory", goroot, libc},
		},
		{
			name: "platforms are merged",
			args: []string{"-exceptions", noExc, "-platforms", "linux/amd64,linux/arm64", "go", "./x"},
			want: []string{"== example.org/gpl v1.0.0 (go)\n-- COPYING\ngpl text\n-- Patents.txt\npatent grant\n",
				"== modernc.org/libc v1.79.0 (go)", "== std go1.99.0 (go)"},
		},
		{
			name: "npm without workspace packages, their dependencies included",
			args: []string{"-exceptions", noExc, "npm", npm},
			want: []string{
				"== react 19.3.1 (npm)\n-- LICENSE\nreact licence\n\n",
				"== react-dom 19.3.1 (npm)\n-- LICENSE\nreact licence\n\n",
				"== scheduler 0.27.0 (npm)\n-- notice.md\nscheduler notice\n",
			},
			absent: []string{"@vereinos", "workspace", "\r", "(go)"},
		},
		{
			name: "go and npm in one file, sorted by name",
			args: []string{"-exceptions", noExc, "go", "./x", "npm", npm},
			want: []string{"== modernc.org/libc", "== modernc.org/sqlite", "== react 19.3.1 (npm)", "== scheduler", "== std"},
		},
		{
			name:    "go module without licence",
			args:    []string{"-exceptions", noExc, "-platforms", "nolic", "go", "./x"},
			missing: []string{"example.org/nolic v0.0.1 (go)"},
		},
		{
			name:    "npm package without licence",
			args:    []string{"-exceptions", noExc, "npm", npmNoLic},
			missing: []string{"tiny 1.0.0 (npm)"},
		},
		{
			name: "exception stands in for the licence file",
			args: []string{"-exceptions", exc, "npm", npmNoLic},
			want: []string{"== tiny 1.0.0 (npm)\nNo licence file in the package (packaging/notices/exceptions.txt).\nLicence: MIT\nReason: text only in README\nText: https://example.org/tiny#license\n"},
		},
		{name: "bad exceptions", args: []string{"-exceptions", badExc, "npm", npm}},
		{name: "nothing to do", args: []string{"-exceptions", noExc}, usage: true},
		{name: "no section", args: []string{"-exceptions", noExc, "./x"}, usage: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := run(tc.args, &out, golist)
			if tc.want == nil {
				if err == nil {
					t.Fatalf("no error, output:\n%s", out.String())
				}
				if out.Len() > 0 {
					t.Errorf("output despite error:\n%s", out.String())
				}
				var u usageError
				if errors.As(err, &u) != tc.usage {
					t.Errorf("usage error = %v, want %v: %v", !tc.usage, tc.usage, err)
				}
				var m missingError
				if len(tc.missing) > 0 && !errors.As(err, &m) {
					t.Fatalf("err = %v, want a missingError", err)
				}
				for _, s := range tc.missing {
					if !strings.Contains(err.Error(), s) {
						t.Errorf("error %q does not name %s", err, s)
					}
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got := out.String()
			at := 0
			for _, w := range tc.want {
				i := strings.Index(got[at:], w)
				if i < 0 {
					t.Fatalf("output lacks %q after offset %d:\n%s", w, at, got)
				}
				at += i + len(w)
			}
			for _, a := range tc.absent {
				if strings.Contains(got, a) {
					t.Errorf("output contains %q:\n%s", a, got)
				}
			}
			if n := strings.Count(got, "== react 19.3.1"); n > 1 {
				t.Errorf("react appears %d times", n)
			}
			var again bytes.Buffer
			if err := run(tc.args, &again, golist); err != nil || again.String() != got {
				t.Errorf("second run differs (err %v)", err)
			}
		})
	}
}

func TestDedupeStable(t *testing.T) {
	a := []component{
		{Name: "b", Version: "1", Kind: "npm", Dir: "/2"},
		{Name: "a", Version: "2", Kind: "npm", Dir: "/x"},
		{Name: "b", Version: "1", Kind: "npm", Dir: "/1"},
		{Name: "a", Version: "10", Kind: "npm", Dir: "/y"},
	}
	b := []component{a[3], a[2], a[1], a[0]}
	for _, in := range [][]component{a, b} {
		got := dedupe(append([]component(nil), in...))
		want := []component{
			{Name: "a", Version: "10", Kind: "npm", Dir: "/y"},
			{Name: "a", Version: "2", Kind: "npm", Dir: "/x"},
			{Name: "b", Version: "1", Kind: "npm", Dir: "/1"},
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("dedupe(%v) = %v, want %v", in, got, want)
		}
	}
}

func TestReadExceptions(t *testing.T) {
	tests := []struct {
		name, in string
		want     map[string]exception
		wantErr  bool
	}{
		{name: "empty", in: "# only comments\n\n", want: map[string]exception{}},
		{name: "one", in: " a | MIT | why | where \n", want: map[string]exception{"a": {"MIT", "why", "where"}}},
		{name: "too few fields", in: "a | MIT | why\n", wantErr: true},
		{name: "empty field", in: "a | | why | where\n", wantErr: true},
		{name: "twice", in: "a|MIT|why|where\na|MIT|why|where\n", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := readExceptions(strings.NewReader(tc.in))
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if !tc.wantErr && fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// TestRealTree runs the generator on vos-core with the real go command and
// module cache: modernc.org/sqlite and libc ship LICENSE-3RD-PARTY files
// that must come along. The shipped exceptions.txt must parse.
func TestRealTree(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go command")
	}
	if testing.Short() {
		t.Skip("short")
	}
	root := filepath.Join("..", "..")
	var out bytes.Buffer
	err := run([]string{"-exceptions", "exceptions.txt", "go", filepath.Join(root, "core", "cmd", "vos-core")}, &out, goList)
	if err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{"\n== modernc.org/sqlite ", "\n== modernc.org/libc ", "\n== github.com/coder/websocket ", "\n== github.com/modelcontextprotocol/go-sdk ", "\n== golang.org/x/oauth2 ", "\n-- LICENSE-3RD-PARTY", "\n== std go1.", "The Go Authors"} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q", want)
		}
	}
	if strings.Contains(got, "vereinos.org/vereinos") {
		t.Error("output names the own module")
	}
}
