package main

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestImage builds the image and checks size, user and that it starts
// read-only. It needs Docker and runs only with VOS_CHAT_IMAGE_TEST=1 and
// without -short: every ./scripts/check would build an image otherwise.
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

	docker("run", "-d", "--name", name, "--read-only", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true",
		"--tmpfs", "/data:uid=65532,gid=65532,mode=0700", name+":test")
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
}
