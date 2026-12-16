package main

import (
	"archive/tar"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/chat/internal/fakecore"
)

// TestImage builds the image and checks size, user, that it starts
// read-only and that / serves the web UI; then it signs in against a fake
// core and uploads a file into a fresh volume, as the image's user. It
// needs Docker (host networking for the second part, Linux) and runs only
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

	imageUpload(t, docker, name)
}

// imageUpload runs the image with a named volume on the host network
// (so it reaches the fake core on 127.0.0.1), signs in, uploads a file
// and checks owner and mode of what landed in the volume.
func imageUpload(t *testing.T, docker func(...string) string, name string) {
	core := fakecore.New(t, "http://issuer.invalid", "chat", "image-test-secret")
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	module := "http://" + addr
	secretFile := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secretFile, []byte("image-test-secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	volume := name + "-data"
	docker("volume", "create", volume)
	t.Cleanup(func() { _ = exec.Command("docker", "volume", "rm", "-f", volume).Run() })
	upload := name + "-upload"
	docker("run", "-d", "--name", upload, "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true",
		"--network", "host", "-v", volume+":/data", "-v", secretFile+":/run/secret:ro",
		"-e", "VOS_CHAT_ADDR="+addr, "-e", "VOS_MODULE_URL="+module, "-e", "VOS_OIDC_ISSUER="+core.Issuer,
		"-e", "VOS_OIDC_CLIENT_ID=chat", "-e", "VOS_OIDC_CLIENT_SECRET_FILE=/run/secret",
		"-e", "VOS_CORE_URL="+core.URL(), name+":test")
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", upload).Run() })
	deadline := time.Now().Add(15 * time.Second)
	for !strings.Contains(docker("logs", upload), "vos-chat listening") {
		if time.Now().After(deadline) {
			t.Fatalf("not started:\n%s", docker("logs", upload))
		}
		time.Sleep(200 * time.Millisecond)
	}

	c := newClient(t, module)
	resp := c.do("GET", "/login", nil, nil)
	resp.Body.Close()
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || resp.StatusCode != http.StatusFound {
		t.Fatalf("/login: %d %v", resp.StatusCode, err)
	}
	q := loc.Query()
	var binding, session *http.Cookie
	for _, ck := range resp.Cookies() {
		if ck.Name == "chat_login" {
			binding = ck
		}
	}
	code := core.IssueCode(q.Get("code_challenge"), q.Get("redirect_uri"), core.IDToken(core.IDClaims("image-test-sub", q.Get("nonce"), time.Now())))
	resp = c.do("GET", "/callback?"+url.Values{"code": {code}, "state": {q.Get("state")}, "iss": {core.Issuer}}.Encode(), nil, []*http.Cookie{binding})
	resp.Body.Close()
	for _, ck := range resp.Cookies() {
		if ck.Name == "chat_session" {
			session = ck
		}
	}
	if session == nil {
		t.Fatalf("no session: %d\n%s", resp.StatusCode, docker("logs", upload))
	}
	resp = c.do("POST", "/api/v1/conversations/groups", map[string]any{"name": "Test"}, []*http.Cookie{session}, "Origin", module)
	var g struct {
		ID int64 `json:"id"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&g)
	resp.Body.Close()
	content := "\x89PNG\x0D\x0A\x1A\x0A image test " + name
	resp = c.do("POST", fmt.Sprintf("/api/v1/conversations/%d/uploads", g.ID), map[string]any{"name": "bild.png", "size": len(content)},
		[]*http.Cookie{session}, "Origin", module)
	var up struct {
		ID int64 `json:"id"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&up)
	resp.Body.Close()
	if resp.StatusCode != 201 {
		t.Fatalf("create upload: %d", resp.StatusCode)
	}
	req, _ := http.NewRequest("PUT", fmt.Sprintf("%s/api/v1/uploads/%d?offset=0", module, up.ID), strings.NewReader(content))
	req.Header.Set("Origin", module)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.AddCookie(session)
	resp, err = c.hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(raw), `"image":true`) {
		t.Fatalf("upload: %d %s\n%s", resp.StatusCode, raw, docker("logs", upload))
	}
	resp = c.do("GET", fmt.Sprintf("/api/v1/files/%d", up.ID), nil, []*http.Cookie{session})
	raw, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || string(raw) != content || resp.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("download: %d %q", resp.StatusCode, raw)
	}

	// What lies in the volume belongs to the image's user, private.
	out, err := exec.Command("docker", "cp", upload+":/data/files", "-").Output()
	if err != nil {
		t.Fatalf("docker cp: %v", err)
	}
	tr := tar.NewReader(bytes.NewReader(out))
	found := false
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.Uid != 65532 || h.Gid != 65532 {
			t.Errorf("%s owned by %d:%d", h.Name, h.Uid, h.Gid)
		}
		want := int64(0o600)
		if h.Typeflag == tar.TypeDir {
			want = 0o700
		}
		if h.Mode&0o777 != want {
			t.Errorf("%s has mode %o", h.Name, h.Mode&0o777)
		}
		if h.Typeflag == tar.TypeReg && !strings.Contains(h.Name, "/tmp/") {
			b, _ := io.ReadAll(tr)
			found = found || string(b) == content
		}
	}
	if !found {
		t.Fatal("content not in the volume")
	}
}
