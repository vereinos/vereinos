package main

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestImage builds the image and checks size, user, that it starts
// read-only and that / serves the web UI. It needs Docker and runs only
// with VOS_CHAT_IMAGE_TEST=1 and without -short: every ./scripts/check
// would build an image otherwise.
func TestImage(t *testing.T) {
	if testing.Short() || os.Getenv("VOS_CHAT_IMAGE_TEST") != "1" {
		t.Skip("set VOS_CHAT_IMAGE_TEST=1 to build the image")
	}
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("no docker")
	}
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	name := "vos-chat-imagetest-" + hex.EncodeToString(b)
	docker := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("docker", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("docker %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	docker("build", "-q", "-f", filepath.Join(root, "modules", "chat", "Dockerfile"), "-t", name+":test", root)
	t.Cleanup(func() { _ = exec.Command("docker", "image", "rm", "-f", name+":test").Run() })

	size, err := strconv.ParseInt(docker("image", "inspect", "-f", "{{.Size}}", name+":test"), 10, 64)
	if err != nil || size >= 25<<20 {
		t.Fatalf("image size %d bytes (%v), want < 25 MiB", size, err)
	}
	if user := docker("image", "inspect", "-f", "{{.Config.User}}", name+":test"); user != "65532:65532" {
		t.Fatalf("user %q", user)
	}

	// Sign-in configured (the core is not needed to serve the UI).
	secretFile := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secretFile, []byte("image-test-secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	docker("run", "-d", "--name", name, "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true",
		"--tmpfs", "/data:uid=65532,gid=65532,mode=0700", "-p", "127.0.0.1::8080",
		"-v", secretFile+":/run/secret:ro",
		"-e", "VOS_MODULE_URL=http://chat.localhost", "-e", "VOS_OIDC_ISSUER=http://localhost",
		"-e", "VOS_OIDC_CLIENT_ID=chat", "-e", "VOS_OIDC_CLIENT_SECRET_FILE=/run/secret",
		"-e", "VOS_CORE_URL=http://core.invalid:8080", name+":test")
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
	deadline := time.Now().Add(15 * time.Second)
	for !strings.Contains(docker("logs", name), "vos-chat listening") {
		if time.Now().After(deadline) {
			t.Fatalf("not started:\n%s", docker("logs", name))
		}
		time.Sleep(200 * time.Millisecond)
	}
	if running := docker("inspect", "-f", "{{.State.Running}}", name); running != "true" {
		t.Fatalf("not running:\n%s", docker("logs", name))
	}

	addr := docker("port", name, "8080/tcp")
	addr = strings.TrimSpace(strings.Split(addr, "\n")[0])
	get := func(path string) (*http.Response, string) {
		t.Helper()
		resp, err := http.Get("http://" + addr + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp, string(raw)
	}
	resp, shell := get("/")
	if resp.StatusCode != 200 || resp.Header.Get("Cache-Control") != "no-store" || !strings.Contains(shell, `<div id="root">`) {
		t.Fatalf("/: %d %q %s", resp.StatusCode, resp.Header.Get("Cache-Control"), shell)
	}
	script := regexp.MustCompile(`/assets/[^"]+\.js`).FindString(shell)
	if resp, _ := get(script); script == "" || resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("%s: %d %q", script, resp.StatusCode, resp.Header.Get("Cache-Control"))
	}
	if resp, body := get("/api/v1/me"); resp.StatusCode != 401 || strings.Contains(body, "root") {
		t.Fatalf("/api/v1/me: %d %s", resp.StatusCode, body)
	}
}
