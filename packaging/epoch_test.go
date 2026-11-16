package packaging

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Each module image has its own SOURCE_DATE_EPOCH: the time of the last
// commit that changed a path in modules/<id>/Dockerfile.inputs (scripts/release,
// module_epoch). A path the build reads but the list lacks would let the
// image change without a new epoch; these tests keep the list and the
// Dockerfile together.

// buildInputs reads a Dockerfile.inputs: included paths and "!" globs.
func buildInputs(data []byte) (include, exclude []string, err error) {
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSuffix(sc.Text(), "\r")
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
		case line != strings.TrimSpace(line):
			return nil, nil, fmt.Errorf("%q has leading or trailing space", line)
		case strings.HasPrefix(line, "!"):
			exclude = append(exclude, line[1:])
		case strings.ContainsAny(line, "*?[") || strings.HasPrefix(line, "/") || strings.HasSuffix(line, "/") || strings.HasPrefix(line, ":"):
			return nil, nil, fmt.Errorf("%q is not a plain path from the repository root", line)
		default:
			include = append(include, line)
		}
	}
	return include, exclude, sc.Err()
}

// copySources returns the sources of the COPY instructions of a
// Dockerfile that read the build context (not --from=<stage>).
func copySources(dockerfile []byte) ([]string, error) {
	var srcs []string
	sc := bufio.NewScanner(bytes.NewReader(dockerfile))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) == 0 || !strings.EqualFold(fields[0], "COPY") {
			continue
		}
		if strings.HasSuffix(sc.Text(), "\\") || strings.Contains(sc.Text(), "[") {
			return nil, fmt.Errorf("COPY over several lines or in JSON form is not supported: %q", sc.Text())
		}
		args := fields[1:]
		fromStage := false
		for len(args) > 0 && strings.HasPrefix(args[0], "--") {
			fromStage = fromStage || strings.HasPrefix(args[0], "--from=")
			args = args[1:]
		}
		if fromStage {
			continue
		}
		if len(args) < 2 {
			return nil, fmt.Errorf("COPY without source and destination: %q", sc.Text())
		}
		for _, src := range args[:len(args)-1] {
			if strings.ContainsAny(src, "*?[$") {
				return nil, fmt.Errorf("COPY source %q has a pattern or variable; list it explicitly", src)
			}
			srcs = append(srcs, strings.TrimSuffix(strings.TrimPrefix(src, "./"), "/"))
		}
	}
	return srcs, sc.Err()
}

// within reports whether path is dir or lies below it.
func within(path, dir string) bool {
	return path == dir || strings.HasPrefix(path, dir+"/")
}

// checkBuildInputs checks the Dockerfile.inputs of module id against its
// Dockerfile and Dockerfile.dockerignore under root.
func checkBuildInputs(root, id string) error {
	dir := filepath.Join(root, "modules", id)
	read := func(name string) ([]byte, error) { return os.ReadFile(filepath.Join(dir, name)) }
	inputs, err := read("Dockerfile.inputs")
	if err != nil {
		return err
	}
	dockerfile, err := read("Dockerfile")
	if err != nil {
		return err
	}
	ignore, err := read("Dockerfile.dockerignore")
	if err != nil {
		return err
	}
	include, exclude, err := buildInputs(inputs)
	if err != nil {
		return fmt.Errorf("Dockerfile.inputs: %w", err)
	}
	srcs, err := copySources(dockerfile)
	if err != nil {
		return fmt.Errorf("Dockerfile: %w", err)
	}
	covered := func(path string) bool {
		for _, in := range include {
			if within(path, in) {
				return true
			}
		}
		return false
	}
	own := "modules/" + id + "/"
	for _, path := range append(srcs, own+"Dockerfile", own+"Dockerfile.dockerignore") {
		if !covered(path) {
			return fmt.Errorf("%s is read by the build but not in Dockerfile.inputs", path)
		}
	}
	for _, in := range include {
		used := false
		for _, src := range srcs {
			used = used || within(in, src)
		}
		if !used {
			return fmt.Errorf("Dockerfile.inputs: %s is no COPY source of the Dockerfile (nor below one)", in)
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(in))); err != nil {
			return fmt.Errorf("Dockerfile.inputs: %w", err)
		}
	}
	ignored := map[string]bool{}
	for _, line := range strings.Split(string(ignore), "\n") {
		ignored[strings.TrimSpace(line)] = true
	}
	for _, ex := range exclude {
		if !ignored[ex] && !ignored[strings.TrimSuffix(ex, "/**")] {
			return fmt.Errorf("Dockerfile.inputs: !%s is not left out by Dockerfile.dockerignore", ex)
		}
	}
	return nil
}

func TestDockerfileInputs(t *testing.T) {
	manifests, err := filepath.Glob(filepath.Join("..", "modules", "*", "module.json"))
	if err != nil {
		t.Fatal(err)
	}
	images := 0
	for _, manifest := range manifests {
		data, err := os.ReadFile(manifest)
		if err != nil {
			t.Fatal(err)
		}
		var m struct {
			Image string `json:"image"`
		}
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatalf("%s: %v", manifest, err)
		}
		if m.Image == "" {
			continue
		}
		images++
		id := filepath.Base(filepath.Dir(manifest))
		if err := checkBuildInputs("..", id); err != nil {
			t.Errorf("modules/%s: %v", id, err)
		}
	}
	if images == 0 {
		t.Fatal("no module with an image")
	}
}

func TestCheckBuildInputs(t *testing.T) {
	const dockerfile = `FROM x AS web
COPY web/package.json web/pnpm-lock.yaml ./
COPY web/a/src ./a/src
FROM y AS build
COPY go.mod go.sum ./
COPY ./modules/a/ ./modules/a
COPY --from=web /src/out /out
FROM scratch
COPY --from=build --chown=1:1 /out/data /data
COPY --chmod=0644 LICENSE /LICENSE
`
	const ignore = "*\n!go.mod\nmodules/a/**/*_test.go\nweb/a/src/test\n"
	const good = "# comment\ngo.mod\ngo.sum\nLICENSE\nmodules/a\nweb/package.json\nweb/pnpm-lock.yaml\nweb/a/src\n!modules/a/**/*_test.go\n!web/a/src/test/**\n"
	tests := []struct {
		name, dockerfile, inputs, want string
	}{
		{"complete", dockerfile, good, ""},
		{"with CRLF", dockerfile, strings.ReplaceAll(good, "\n", "\r\n"), ""},
		{"source missing", dockerfile, strings.Replace(good, "go.sum\n", "", 1), "go.sum is read by the build"},
		{"narrower than the source", dockerfile, strings.Replace(good, "web/a/src\n", "web/a/src/main.ts\n", 1), "web/a/src is read by the build"},
		{"chmod source missing", dockerfile, strings.Replace(good, "LICENSE\n", "", 1), "LICENSE is read by the build"},
		{"stale entry", dockerfile, good + "web/ui/src\n", "web/ui/src is no COPY source"},
		{"entry that does not exist", dockerfile + "COPY web/gone ./gone\n", good + "web/gone\n", "no such file"},
		{"exclusion not ignored", dockerfile, good + "!modules/a/**/testdata/**\n", "!modules/a/**/testdata/** is not left out"},
		{"glob include", dockerfile, good + "web/*/package.json\n", "not a plain path"},
		{"pathspec magic", dockerfile, good + ":(glob)web/a\n", "not a plain path"},
		{"trailing space", dockerfile, good + "go.mod \n", "trailing space"},
		{"pattern in COPY", dockerfile + "COPY web/*/package.json ./\n", good, "has a pattern"},
		{"COPY in JSON form", dockerfile + `COPY ["go.mod", "./"]` + "\n", good, "JSON form"},
		{"own Dockerfile", strings.Replace(dockerfile, "COPY ./modules/a/ ./modules/a\n", "COPY modules/a/cmd ./modules/a/cmd\n", 1),
			strings.Replace(good, "modules/a\n", "modules/a/cmd\n", 1), "modules/a/Dockerfile is read by the build"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			for _, p := range []string{"go.mod", "go.sum", "LICENSE", "web/package.json", "web/pnpm-lock.yaml", "web/a/src/main.ts", "web/ui/src/x.ts", "modules/a/cmd/main.go"} {
				writeFile(t, filepath.Join(root, p), "x")
			}
			dir := filepath.Join(root, "modules", "a")
			writeFile(t, filepath.Join(dir, "Dockerfile"), tt.dockerfile)
			writeFile(t, filepath.Join(dir, "Dockerfile.dockerignore"), ignore)
			writeFile(t, filepath.Join(dir, "Dockerfile.inputs"), tt.inputs)
			err := checkBuildInputs(root, "a")
			if tt.want == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error %v, want one with %q", err, tt.want)
			}
		})
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestReleaseModuleEpoch runs module_epoch from scripts/release with a
// stand-in for git (the Go image of scripts/go-run has none): it must ask
// for the last commit on exactly the listed paths and never return a time
// after HEAD's. That git itself answers right is checked by a --no-publish
// run on two commits (docs/installation.md, Modul-Images).
func TestReleaseModuleEpoch(t *testing.T) {
	release := read(t, filepath.Join("..", "scripts", "release"))
	fn := regexp.MustCompile(`(?ms)^module_epoch\(\) \{\n.*?^\}\n`).FindString(release)
	if fn == "" {
		t.Fatal("scripts/release has no function module_epoch")
	}
	for _, want := range []string{
		`mepoch=$(module_epoch "$id")`,
		`SOURCE_DATE_EPOCH=$mepoch docker buildx build`,
		`--build-arg "SOURCE_DATE_EPOCH=$mepoch"`,
		`echo "Source-Date-Epoch-Module-$id: $mepoch" >>"$images/buildinfo"`,
		`git rev-parse --is-shallow-repository`,
	} {
		if !strings.Contains(release, want) {
			t.Errorf("scripts/release lacks %q", want)
		}
	}

	const inputs = "# comment\n\ngo.mod\nmodules/a\r\nweb/.npmrc\n!modules/a/**/*_test.go\n"
	tests := []struct {
		name, inputs, ct, head, want string
		fails                        bool
	}{
		{"older change", inputs, "1700000000", "1800000000", "1700000000", false},
		{"change at HEAD", inputs, "1800000000", "1800000000", "1800000000", false},
		{"clamped to HEAD", inputs, "1900000000", "1800000000", "1800000000", false},
		{"no file", "", "1700000000", "1800000000", "", true},
		{"only comments", "# nothing\n\n", "1700000000", "1800000000", "", true},
		{"no commit", inputs, "", "1800000000", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			bin := filepath.Join(root, "bin")
			args := filepath.Join(root, "args")
			writeFile(t, filepath.Join(bin, "git"), "#!/bin/sh\nfor a; do printf '%s\\n' \"$a\"; done >\"$ARGS\"\nprintf '%s' \"$CT\"\n[ -z \"$CT\" ] || echo\n")
			if err := os.Chmod(filepath.Join(bin, "git"), 0o755); err != nil {
				t.Fatal(err)
			}
			if tt.inputs != "" {
				writeFile(t, filepath.Join(root, "modules", "a", "Dockerfile.inputs"), tt.inputs)
			}
			cmd := exec.Command("sh", "-c", fn+`module_epoch a`)
			cmd.Dir = root
			cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
				"ARGS="+args, "CT="+tt.ct, "SOURCE_DATE_EPOCH="+tt.head)
			out, err := cmd.Output()
			var ee *exec.ExitError
			if err != nil && !errors.As(err, &ee) {
				t.Fatal(err)
			}
			if tt.fails {
				if err == nil {
					t.Fatalf("module_epoch gave %q, want a failure", out)
				}
				return
			}
			if err != nil {
				t.Fatalf("module_epoch failed: %v", err)
			}
			if got := strings.TrimSpace(string(out)); got != tt.want {
				t.Errorf("module_epoch = %q, want %q", got, tt.want)
			}
			gotArgs := read(t, args)
			wantArgs := "log\n-1\n--format=%ct\nHEAD\n--\n:(literal)go.mod\n:(literal)modules/a\n:(literal)web/.npmrc\n:(exclude,glob)modules/a/**/*_test.go\n"
			if gotArgs != wantArgs {
				t.Errorf("git called with\n%s\nwant\n%s", gotArgs, wantArgs)
			}
		})
	}
}
