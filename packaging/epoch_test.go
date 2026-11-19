package packaging

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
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
// Dockerfile that read the build context (not --from=<stage>). It refuses
// the other ways into the context that the list could not follow: ADD
// (also fetches URLs and unpacks archives), RUN --mount of type bind, and
// what would hide either from this line-by-line reading: a RUN continued
// on the next line and an escape parser directive.
func copySources(dockerfile []byte) ([]string, error) {
	var srcs []string
	sc := bufio.NewScanner(bytes.NewReader(dockerfile))
	header := true
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if header && strings.HasPrefix(line, "#") {
			if escapeDirective.MatchString(line) {
				return nil, fmt.Errorf("parser directive escape is not supported: %q", sc.Text())
			}
			continue
		}
		header = false
		fields := strings.Fields(sc.Text())
		if len(fields) > 0 && strings.EqualFold(fields[0], "ADD") {
			return nil, fmt.Errorf("ADD reads the build context unchecked; use COPY: %q", sc.Text())
		}
		if len(fields) > 0 && strings.EqualFold(fields[0], "RUN") {
			if strings.HasSuffix(line, "\\") {
				return nil, fmt.Errorf("RUN over several lines is not supported: %q", sc.Text())
			}
			if err := checkRunMounts(fields[1:]); err != nil {
				return nil, fmt.Errorf("%w: %q", err, sc.Text())
			}
			continue
		}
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

// escapeDirective matches the parser directive that changes the escape
// character; Docker reads it in any case and with spaces around "=".
var escapeDirective = regexp.MustCompile(`(?i)^#\s*escape\s*=`)

// checkRunMounts refuses a RUN whose flags mount the build context: a
// --mount of type bind, which is Docker's default without type=.
func checkRunMounts(args []string) error {
	for _, arg := range args {
		if !strings.HasPrefix(arg, "--") {
			return nil
		}
		if arg == "--mount" {
			return errors.New("RUN --mount without = is not supported")
		}
		opts, ok := strings.CutPrefix(arg, "--mount=")
		if !ok {
			continue
		}
		kind := "bind"
		for _, opt := range strings.Split(opts, ",") {
			if k, v, ok := strings.Cut(opt, "="); ok && strings.EqualFold(k, "type") {
				kind = v
			}
		}
		if strings.EqualFold(kind, "bind") {
			return errors.New("RUN --mount of type bind reads the build context unchecked; use COPY")
		}
	}
	return nil
}

// globMatch reports whether name matches pattern as Git's :(glob) magic
// matches it: "*", "?" and "[...]" stay within one path segment, "**/" at
// the start and "/**/" inside match zero or more directories, "/**" at
// the end everything inside. A malformed pattern matches nothing.
func globMatch(pattern, name string) bool {
	return matchSegments(strings.Split(pattern, "/"), strings.Split(name, "/"))
}

func matchSegments(pat, segs []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			rest := pat[1:]
			if len(rest) == 0 {
				return len(segs) > 0
			}
			for i := range len(segs) + 1 {
				if matchSegments(rest, segs[i:]) {
					return true
				}
			}
			return false
		}
		if len(segs) == 0 {
			return false
		}
		if ok, err := path.Match(pat[0], segs[0]); err != nil || !ok {
			return false
		}
		pat, segs = pat[1:], segs[1:]
	}
	return len(segs) == 0
}

// fixedPrefix returns the segments of pattern before the first one with a
// wildcard, joined again; "" when the first segment has one.
func fixedPrefix(pattern string) string {
	var fixed []string
	for _, seg := range strings.Split(pattern, "/") {
		if strings.ContainsAny(seg, "*?[") {
			break
		}
		fixed = append(fixed, seg)
	}
	return strings.Join(fixed, "/")
}

// checkExclusion checks a "!" glob against the included paths: it must
// leave out only parts of them, never an included path itself or a
// directory above one (a pathspec takes everything below a directory it
// matches), and its fixed start must lie in an included path or above one.
func checkExclusion(ex string, include []string) error {
	for _, seg := range strings.Split(ex, "/") {
		if _, err := path.Match(seg, ""); err != nil {
			return fmt.Errorf("!%s: %w", ex, err)
		}
	}
	for _, in := range include {
		for dir := in; dir != "."; dir = path.Dir(dir) {
			if globMatch(ex, dir) {
				return fmt.Errorf("!%s leaves out the included path %s", ex, in)
			}
		}
	}
	prefix := fixedPrefix(ex)
	for _, in := range include {
		if prefix == "" || within(prefix, in) || within(in, prefix) {
			return nil
		}
	}
	return fmt.Errorf("!%s lies outside every included path", ex)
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
		if err := checkExclusion(ex, include); err != nil {
			return fmt.Errorf("Dockerfile.inputs: %w", err)
		}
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
		{"exclusion of everything below a directory", dockerfile, good + "!*/**\n", "!*/** leaves out the included path"},
		{"exclusion of everything", dockerfile, good + "!**\n", "!** leaves out the included path"},
		{"exclusion of an included path", dockerfile, good + "!modules/a\n", "!modules/a leaves out the included path modules/a"},
		{"exclusion of a directory above an included path", dockerfile, good + "!web\n", "!web leaves out the included path"},
		{"exclusion outside the included paths", dockerfile, good + "!docs/**/*.md\n", "!docs/**/*.md lies outside every included path"},
		{"malformed exclusion", dockerfile, good + "!modules/a/[\n", "syntax error in pattern"},
		{"ADD", dockerfile + "ADD x /x\n", good, "use COPY"},
		{"lower-case add", dockerfile + "add https://example.org/x.tar.gz /x\n", good, "use COPY"},
		{"RUN with a bind mount", dockerfile + "RUN --mount=type=bind,source=x,target=/x true\n", good, "type bind"},
		{"RUN with a mount of the default type", dockerfile + "RUN --mount=target=/x true\n", good, "type bind"},
		{"RUN with a bind mount after another flag", dockerfile + "RUN --network=none --mount=type=bind,target=/x true\n", good, "type bind"},
		{"RUN --mount with a space", dockerfile + "RUN --mount type=cache,target=/x true\n", good, "without ="},
		{"RUN with a cache mount", dockerfile + "RUN --mount=type=cache,target=/root/.cache go build\n", good, ""},
		{"RUN with secret and tmpfs mounts", dockerfile + "RUN --mount=type=secret,id=k --mount=type=tmpfs,target=/t true\n", good, ""},
		{"RUN with flags on the next line", dockerfile + "RUN --mount=type=cache,target=/c \\\n  --mount=type=bind,target=/x true\n", good, "several lines"},
		{"RUN with a command on the next line", dockerfile + "RUN a \\\n  b\n", good, "several lines"},
		{"RUN continued without a space", dockerfile + "RUN echo a\\\n  b\n", good, "several lines"},
		{"RUN with a mount type in upper case", dockerfile + "RUN --mount=type=BIND,target=/x true\n", good, "type bind"},
		{"RUN with the type key in upper case", dockerfile + "RUN --mount=TYPE=bind,target=/x true\n", good, "type bind"},
		{"RUN with a cache mount in upper case", dockerfile + "RUN --mount=TYPE=Cache,target=/c true\n", good, ""},
		{"escape directive", "# escape=`\n" + dockerfile, good, "escape"},
		{"escape directive with spaces in upper case", "#ESCAPE = `\n" + dockerfile, good, "escape"},
		{"syntax directive", "# syntax=docker/dockerfile:1\n" + dockerfile, good, ""},
		{"escape later in a comment", dockerfile + "# escape=`\n", good, ""},
		{"RUN with --mount in the command", dockerfile + "RUN mount --mount=type=bind x\n", good, ""},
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

func TestGlobMatch(t *testing.T) {
	tests := []struct {
		pattern, name string
		want          bool
	}{
		{"modules/a", "modules/a", true},
		{"modules/a", "modules/ab", false},
		{"modules/*", "modules/a", true},
		{"modules/*", "modules/a/b", false},
		{"*/**", "modules/a", true},
		{"*/**", "go.mod", false},
		{"**", "go.mod", true},
		{"**", "modules/a/b.go", true},
		{"web/**", "web", false},
		{"web/**", "web/ui/src", true},
		{"**/*_test.go", "x_test.go", true},
		{"**/*_test.go", "a/b/x_test.go", true},
		{"modules/a/**/*_test.go", "modules/a/x_test.go", true},
		{"modules/a/**/*_test.go", "modules/a/b/c/x_test.go", true},
		{"modules/a/**/*_test.go", "modules/a", false},
		{"modules/a/**/*_test.go", "modules/b/x_test.go", false},
		{"web/**/*.test.ts", "web/ui/src/x.test.ts", true},
		{"web/?/src", "web/a/src", true},
		{"web/[ab]/src", "web/c/src", false},
		{"modules/[", "modules/[", false},
	}
	for _, tt := range tests {
		if got := globMatch(tt.pattern, tt.name); got != tt.want {
			t.Errorf("globMatch(%q, %q) = %v, want %v", tt.pattern, tt.name, got, tt.want)
		}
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
