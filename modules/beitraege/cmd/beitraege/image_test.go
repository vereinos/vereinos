package main

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/beitraege/internal/fakecore"
)

// TestImage builds the image, checks size and user, runs it read-only as
// 65532 with a fresh volume on the host network (so it reaches a fake core
// on 127.0.0.1), calls /vos/health with a call token and / for the shell
// of the UI; licence texts and SBOM name the npm packages too. It needs Docker
// (host networking, Linux) and runs only with VOS_BEITRAEGE_IMAGE_TEST=1
// and without -short: every ./scripts/check would build an image
// otherwise.
func TestImage(t *testing.T) {
	if testing.Short() || os.Getenv("VOS_BEITRAEGE_IMAGE_TEST") != "1" {
		t.Skip("set VOS_BEITRAEGE_IMAGE_TEST=1 to build the image")
	}
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("no docker")
	}
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	name := "vos-beitraege-imagetest-" + hex.EncodeToString(b)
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
	docker("build", "-q", "-f", filepath.Join(root, "modules", "beitraege", "Dockerfile"), "-t", name+":test", root)
	t.Cleanup(func() { _ = exec.Command("docker", "image", "rm", "-f", name+":test").Run() })

	size, err := strconv.ParseInt(docker("image", "inspect", "-f", "{{.Size}}", name+":test"), 10, 64)
	if err != nil || size >= 25<<20 {
		t.Fatalf("image size %d bytes (%v), want < 25 MiB", size, err)
	}
	if user := docker("image", "inspect", "-f", "{{.Config.User}}", name+":test"); user != "65532:65532" {
		t.Fatalf("user %q", user)
	}

	core := fakecore.New(t, "http://issuer.invalid", "beitraege", "image-test-secret")
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	secretFile := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secretFile, []byte("image-test-secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	volume := name + "-data"
	docker("volume", "create", volume)
	t.Cleanup(func() { _ = exec.Command("docker", "volume", "rm", "-f", volume).Run() })
	docker("run", "-d", "--name", name, "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true",
		"--network", "host", "-v", volume+":/data", "-v", secretFile+":/run/secret:ro",
		"-e", "BEITRAEGE_ADDR="+addr, "-e", "VOS_MODULE_URL=http://"+addr, "-e", "VOS_OIDC_ISSUER="+core.Issuer,
		"-e", "VOS_OIDC_CLIENT_ID=beitraege", "-e", "VOS_OIDC_CLIENT_SECRET_FILE=/run/secret",
		"-e", "VOS_CORE_URL="+core.URL(), name+":test")
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
	deadline := time.Now().Add(15 * time.Second)
	for !strings.Contains(docker("logs", name), "beitraege: listening") {
		if time.Now().After(deadline) {
			t.Fatalf("not started:\n%s", docker("logs", name))
		}
		time.Sleep(200 * time.Millisecond)
	}
	req, _ := http.NewRequest("GET", "http://"+addr+"/vos/health", nil)
	req.Header.Set("Authorization", "Bearer "+core.CallToken("GET", "/vos/health", time.Now()))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"status":"ok"`) {
		t.Fatalf("/vos/health: %d %s\n%s", resp.StatusCode, body, docker("logs", name))
	}
	// The image carries the UI: / is the shell with its CSP, never cached.
	resp, err = http.Get("http://" + addr + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `<div id="root">`) || resp.Header.Get("Cache-Control") != "no-store" ||
		!strings.HasPrefix(resp.Header.Get("Content-Security-Policy"), "default-src 'self'; script-src 'self' "+core.Issuer+";") {
		t.Fatalf("/: %d %v %s", resp.StatusCode, resp.Header, body)
	}
	// Licence texts and SBOM name the npm packages of the UI too.
	files := docker("create", name+":test")
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", files).Run() })
	dir := t.TempDir()
	for file, want := range map[string]string{"LICENSE-3RD-PARTY": "react-dom", "sbom.cdx.json": "pkg:npm/react-dom@"} {
		docker("cp", files+":/"+file, filepath.Join(dir, file))
		data, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil || !strings.Contains(string(data), want) || !strings.Contains(string(data), "modernc.org/sqlite") {
			t.Errorf("%s lacks %q or modernc.org/sqlite: %v", file, want, err)
		}
	}
}
