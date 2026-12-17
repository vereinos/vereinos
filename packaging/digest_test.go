package packaging

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Every image a build or test pulls is pinned by digest, so a moved tag
// cannot bring other code in unnoticed (CONTRIBUTING.md says how to update
// one). These tests find the image references in the scripts, Dockerfiles,
// CI workflows and the supervisor's image constants and fail on one without
// @sha256:.

const pinned = "@sha256:"

var (
	fromLine  = regexp.MustCompile(`(?i)^FROM\s+(?:--platform=\S+\s+)?(\S+)(?:\s+AS\s+(\S+))?`)
	imageVar  = regexp.MustCompile(`(?:^|[\s;])(?:export\s+)?([A-Z][A-Z0-9_]*_IMAGE|IMAGE)=("[^"]*"|'[^']*'|\S*)`)
	dockerRun = regexp.MustCompile(`(?:^|[\s;&|(])docker\s+(?:(?:container|image)\s+)?(?:run|create|pull)\s(.*)`)
	copyFrom  = regexp.MustCompile(`(?i)^(?:COPY|ADD)\s.*?--from=(\S+)`)
	mountFrom = regexp.MustCompile(`(?i)--mount=(?:\S*,)?from=([^,\s]+)`)
	yamlImage = regexp.MustCompile(`^(?:-\s+)?image:\s*(\S+)`)
	// imageRef is a reference as docker run takes it (registry, path, tag,
	// digest), to tell an image from a command after a variable.
	imageRef = regexp.MustCompile(`^[a-z0-9]+(?:[._-][a-z0-9]+)*(?::[0-9]+)?(?:/[a-z0-9]+(?:[._-][a-z0-9]+)*)*(?::[\w][\w.-]*)?(?:@sha256:[0-9a-f]{64})?$`)
	// registryTag is a string literal naming an image in a registry with tag.
	registryTag = regexp.MustCompile(`^[a-z0-9-]+(?:\.[a-z0-9-]+)+(?::[0-9]+)?/\S+:[\w][\w.-]*$`)
)

// dockerRunBool are the docker run, create and pull options without value;
// any other option without "=" takes the next word.
var dockerRunBool = []string{"--rm", "-d", "--detach", "--read-only", "--init", "-i", "-t", "-it", "-ti",
	"--interactive", "--tty", "--privileged", "-P", "--publish-all", "--no-healthcheck", "-q", "--quiet",
	"-a", "--all-tags", "--disable-content-trust"}

// words splits a shell command line into words, keeping quotes.
func words(s string) []string {
	var out []string
	var cur strings.Builder
	var quote rune
	for _, r := range s {
		switch {
		case quote != 0:
			cur.WriteRune(r)
			if r == quote {
				quote = 0
			}
		case r == '"' || r == '\'':
			quote = r
			cur.WriteRune(r)
		case r == ' ' || r == '\t':
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// runImage returns the image of the docker run, create or pull arguments,
// or "" when it is a variable (whose assignment is checked where it is made).
func runImage(args string) string {
	ws := words(args)
	afterVar := false
	for i := 0; i < len(ws); i++ {
		w := ws[i]
		switch {
		case strings.Contains(w, "$"):
			// "$user" may stand for options, "$image" for the image.
			afterVar = true
		case strings.HasPrefix(w, "-"):
			if !strings.Contains(w, "=") && !slices.Contains(dockerRunBool, w) {
				i++
			}
		default:
			w = strings.Trim(w, `"'`)
			if afterVar && (!imageRef.MatchString(w) || !strings.ContainsAny(w, ":/@")) {
				return ""
			}
			return w
		}
	}
	return ""
}

// unpinnedShell returns the image references without digest in a shell
// script, Dockerfile or CI workflow.
func unpinnedShell(content string) []string {
	content = strings.ReplaceAll(content, "\\\r\n", " ")
	content = strings.ReplaceAll(content, "\\\n", " ")
	stages := map[string]bool{"scratch": true}
	var bad []string
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			continue
		}
		if m := fromLine.FindStringSubmatch(line); m != nil {
			if !stages[strings.ToLower(m[1])] && !strings.Contains(m[1], pinned) {
				bad = append(bad, line)
			}
			if m[2] != "" {
				stages[strings.ToLower(m[2])] = true
			}
		}
		// --from names a stage, a stage index or an image.
		var froms []string
		if m := copyFrom.FindStringSubmatch(line); m != nil {
			froms = append(froms, m[1])
		}
		if len(line) >= 4 && strings.EqualFold(line[:4], "RUN ") {
			for _, m := range mountFrom.FindAllStringSubmatch(line, -1) {
				froms = append(froms, m[1])
			}
		}
		for _, f := range froms {
			f = strings.Trim(f, `"'`)
			if _, err := strconv.Atoi(f); err == nil || stages[strings.ToLower(f)] || strings.Contains(f, "$") {
				continue
			}
			if !strings.Contains(f, pinned) {
				bad = append(bad, line)
			}
		}
		if m := yamlImage.FindStringSubmatch(line); m != nil {
			if v := strings.Trim(m[1], `"'`); !strings.Contains(v, "$") && !strings.Contains(v, pinned) {
				bad = append(bad, line)
			}
		}
		for _, m := range imageVar.FindAllStringSubmatch(line, -1) {
			v := strings.Trim(m[2], `"'`)
			if !strings.Contains(v, "$") && !strings.Contains(v, pinned) {
				bad = append(bad, line)
			}
		}
		if m := dockerRun.FindStringSubmatch(line); m != nil {
			if img := runImage(m[1]); img != "" && !strings.Contains(img, pinned) {
				bad = append(bad, line)
			}
		}
	}
	return bad
}

// unpinnedGo returns the image constants without digest in Go source: the
// package-level string constants whose name contains "image" and whose
// value (evaluated) has a "/" or ":", and every string literal that names
// a registry image with a tag.
func unpinnedGo(t *testing.T, name string, src []byte) []string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), name, src, 0)
	if err != nil {
		t.Fatal(err)
	}
	consts := map[string]ast.Expr{}
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST {
			continue
		}
		for _, s := range g.Specs {
			vs := s.(*ast.ValueSpec)
			for i, n := range vs.Names {
				if i < len(vs.Values) {
					consts[n.Name] = vs.Values[i]
				}
			}
		}
	}
	var eval func(e ast.Expr, depth int) (string, bool)
	eval = func(e ast.Expr, depth int) (string, bool) {
		if depth > 20 {
			return "", false
		}
		switch e := e.(type) {
		case *ast.BasicLit:
			if e.Kind == token.STRING {
				s, err := strconv.Unquote(e.Value)
				return s, err == nil
			}
		case *ast.ParenExpr:
			return eval(e.X, depth+1)
		case *ast.BinaryExpr:
			if e.Op == token.ADD {
				x, ok1 := eval(e.X, depth+1)
				y, ok2 := eval(e.Y, depth+1)
				return x + y, ok1 && ok2
			}
		case *ast.Ident:
			if c, ok := consts[e.Name]; ok {
				return eval(c, depth+1)
			}
		}
		return "", false
	}
	var bad []string
	for n, e := range consts {
		if !strings.Contains(strings.ToLower(n), "image") {
			continue
		}
		// "image_not_found" is a code, not a reference.
		if v, ok := eval(e, 0); ok && strings.ContainsAny(v, "/:") && !strings.Contains(v, pinned) {
			bad = append(bad, n+" = "+v)
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if l, ok := n.(*ast.BasicLit); ok && l.Kind == token.STRING {
			if s, err := strconv.Unquote(l.Value); err == nil && registryTag.MatchString(s) && !strings.Contains(s, pinned) {
				bad = append(bad, s)
			}
		}
		return true
	})
	slices.Sort(bad)
	return bad
}

func TestUnpinnedFixtures(t *testing.T) {
	const digest = "@sha256:0a7108bf6c7bf5de370ffb1a3ed6be93d405b43ff159f681a8d18c0e2bc2e402"
	tests := []struct {
		name, in string
		bad      int
	}{
		{"FROM with tag", "FROM node:22\n", 1},
		{"FROM with digest", "FROM node:22" + digest + "\n", 0},
		{"FROM lower case with stage", "from golang:1-alpine AS build\n", 1},
		{"FROM platform", "FROM --platform=$BUILDPLATFORM node:22 AS web\n", 1},
		{"scratch and stages", "FROM node:22" + digest + " AS web\nFROM web AS test\nFROM scratch\n", 0},
		{"comment", "# FROM node:22\n#   docker run --rm golang:1-alpine go\n", 0},
		{"image variable", "GO_IMAGE=docker.io/library/golang:1.27\n", 1},
		{"image variable quoted", "NODE_IMAGE=\"node:22" + digest + "\"\n", 0},
		{"image variable from variable", "IMAGE=${VOS_IMAGE}\n", 0},
		{"docker run", "docker run --rm -v \"$root\":/src -w /src golang:1-alpine go test\n", 1},
		{"docker run pinned", "exec docker run --rm $user \\\n  -v \"$root\":/src -e A=b \\\n  golang:1-alpine" + digest + " \"$tool\" \"$@\"\n", 0},
		{"docker run after variable options", "docker run --rm $user -e X=1 golang:1-alpine go\n", 1},
		{"docker run variable image", "docker run -d --rm --name \"$core\" --network \"$net\" --read-only \\\n\t\"$image_core\" -manifest /m >/dev/null\n", 0},
		{"docker run variable then command", "docker run --rm \"$@\" \"$IMAGE\" sh -c 'x'\n", 0},
		{"docker run user", "docker run --user 65532:65532 node:22 x\n", 1},
		{"COPY from image", "COPY --from=alpine:3 /etc/ssl/certs /etc/ssl/certs\n", 1},
		{"COPY from pinned image", "COPY --chown=1:1 --from=alpine:3" + digest + " /a /a\n", 0},
		{"COPY from stage and index", "FROM node:22" + digest + " AS Web\nCOPY --from=web /a /a\nCOPY --from=0 /b /b\n", 0},
		{"RUN mount from image", "RUN --mount=type=bind,from=golang:1-alpine,source=/usr/local/go,target=/go go version\n", 1},
		{"RUN mount from stage", "FROM node:22" + digest + " AS deps\nRUN --mount=type=cache,target=/c --mount=from=deps,target=/d ls\n", 0},
		{"docker create", "id=$(docker create --name x node:22)\n", 1},
		{"docker pull", "docker pull -q docker.io/library/golang:1-alpine\n", 1},
		{"docker image pull pinned", "docker image pull --platform linux/arm64 golang:1-alpine" + digest + "\n", 0},
		{"workflow image", "    container:\n      image: docker.io/library/node:22-bookworm\n", 1},
		{"workflow image pinned", "      image: 'docker.io/library/node:22-bookworm" + digest + "'\n", 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := unpinnedShell(tc.in); len(got) != tc.bad {
				t.Errorf("unpinned = %q, want %d", got, tc.bad)
			}
		})
	}

	goTests := []struct {
		name, in string
		bad      int
	}{
		{"pinned by parts", `package x
const (
	repo = "docker.io/library/postgres"
	PostgresImage = repo + ":18-alpine@sha256:898c60cb390d1085bc97bdd6a1ae968757421df394b071848b52b1c09c89d6a5"
)`, 0},
		{"tag only", `package x
const relayImage = "docker.io/library/busybox" + ":1"`, 1},
		{"literal with tag", `package x
func f() string { return "ghcr.io/x/y:1.2" }`, 1},
		{"code named image", `package x
const CodeImageNotFound = "image_not_found"`, 0},
		{"repo without tag", `package x
func f() string { return "docker.io/library/busybox" }`, 0},
	}
	for _, tc := range goTests {
		t.Run(tc.name, func(t *testing.T) {
			if got := unpinnedGo(t, "x.go", []byte(tc.in)); len(got) != tc.bad {
				t.Errorf("unpinned = %q, want %d", got, tc.bad)
			}
		})
	}
}

// TestImagesPinned checks the real tree.
func TestImagesPinned(t *testing.T) {
	root := ".."
	var files []string
	for _, pattern := range []string{"scripts/*", "modules/*/Dockerfile*", "templates/*/Dockerfile*", "web/e2e/Dockerfile*", "core/cmd/*/Dockerfile*", ".github/workflows/*.yml", ".github/workflows/*.yaml"} {
		m, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, m...)
	}
	n := 0
	for _, f := range files {
		if strings.HasSuffix(f, ".dockerignore") {
			continue
		}
		if fi, err := os.Stat(f); err != nil || !fi.Mode().IsRegular() {
			continue
		}
		n++
		for _, b := range unpinnedShell(read(t, f)) {
			t.Errorf("%s: image without digest: %s", f, b)
		}
	}
	if n < 8 {
		t.Fatalf("checked only %d scripts and Dockerfiles: %v", n, files)
	}
	goFiles, err := filepath.Glob(filepath.Join(root, "core", "internal", "supervisor", "*.go"))
	if err != nil || len(goFiles) == 0 {
		t.Fatalf("no supervisor sources: %v", err)
	}
	for _, f := range goFiles {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		for _, b := range unpinnedGo(t, f, []byte(read(t, f))) {
			t.Errorf("%s: image without digest: %s", f, b)
		}
	}
}
