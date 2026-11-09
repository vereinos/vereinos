package packaging

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// checkAllowedSigners checks each key line of an allowed_signers file:
// principal, namespace vereinos-release, type ssh-ed25519 and a key blob
// that is an Ed25519 key in SSH wire format.
func checkAllowedSigners(data []byte) error {
	sc := bufio.NewScanner(bytes.NewReader(data))
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 4 {
			return fmt.Errorf("line %d: want <principal> namespaces=\"vereinos-release\" ssh-ed25519 <key>", n)
		}
		if f[0] != "release@vereinos" {
			return fmt.Errorf("line %d: principal %q, want release@vereinos", n, f[0])
		}
		if f[1] != `namespaces="vereinos-release"` {
			return fmt.Errorf("line %d: options %q, want namespaces=\"vereinos-release\"", n, f[1])
		}
		if f[2] != "ssh-ed25519" {
			return fmt.Errorf("line %d: key type %q, want ssh-ed25519", n, f[2])
		}
		blob, err := base64.StdEncoding.DecodeString(f[3])
		if err != nil {
			return fmt.Errorf("line %d: key is not base64: %w", n, err)
		}
		if err := ed25519Blob(blob); err != nil {
			return fmt.Errorf("line %d: %w", n, err)
		}
	}
	return sc.Err()
}

// ed25519Blob checks the SSH wire format: string "ssh-ed25519", then a
// string of 32 bytes.
func ed25519Blob(b []byte) error {
	var parts [][]byte
	for len(b) > 0 {
		if len(b) < 4 {
			return errors.New("key blob is cut off")
		}
		n := binary.BigEndian.Uint32(b)
		if uint64(len(b)-4) < uint64(n) {
			return errors.New("key blob is cut off")
		}
		parts = append(parts, b[4:4+n])
		b = b[4+n:]
	}
	if len(parts) != 2 || string(parts[0]) != "ssh-ed25519" || len(parts[1]) != 32 {
		return errors.New("key blob is not an Ed25519 public key")
	}
	return nil
}

func TestAllowedSigners(t *testing.T) {
	file, err := os.ReadFile("allowed_signers")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(file, []byte("#")) {
		t.Error("allowed_signers has no header comment")
	}
	const key = "AAAAC3NzaC1lZDI1NTE5AAAAIHoyDcxvmjFvr/ldeXiZ10wYhwgCMVBw0gG9B+c+JFsD"
	rsa := base64.StdEncoding.EncodeToString(append([]byte{0, 0, 0, 7}, "ssh-rsa"...))
	tests := []struct {
		name string
		data string
		ok   bool
	}{
		{"packaging/allowed_signers", string(file), true},
		{"comments only", "# no key yet\n\n   # indented\n", true},
		{"empty", "", true},
		{"with comment", `release@vereinos namespaces="vereinos-release" ssh-ed25519 ` + key + " maintainer\n", true},
		{"other principal", `git@vereinos namespaces="vereinos-release" ssh-ed25519 ` + key + "\n", false},
		{"no namespace", "release@vereinos ssh-ed25519 " + key + "\n", false},
		{"other namespace", `release@vereinos namespaces="git" ssh-ed25519 ` + key + "\n", false},
		{"rsa", `release@vereinos namespaces="vereinos-release" ssh-rsa ` + key + "\n", false},
		{"not base64", `release@vereinos namespaces="vereinos-release" ssh-ed25519 AAAA!!` + "\n", false},
		{"wrong blob", `release@vereinos namespaces="vereinos-release" ssh-ed25519 ` + rsa + "\n", false},
		{"short blob", `release@vereinos namespaces="vereinos-release" ssh-ed25519 ` + key[:40] + "\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := checkAllowedSigners([]byte(tt.data)); (err == nil) != tt.ok {
				t.Errorf("err = %v, want ok %v", err, tt.ok)
			}
		})
	}
}

// TestReleaseSign runs scripts/release-sign with throwaway keys in a
// temporary directory; never with a key from ~/.ssh.
func TestReleaseSign(t *testing.T) {
	for _, tool := range []string{"sh", "ssh-keygen"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("no " + tool)
		}
	}
	script, err := filepath.Abs("../scripts/release-sign")
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	newKey := func(name string) (key, pub string) {
		key = filepath.Join(tmp, name)
		out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", name, "-f", key).CombinedOutput()
		if err != nil {
			t.Fatalf("ssh-keygen: %v\n%s", err, out)
		}
		data, err := os.ReadFile(key + ".pub")
		if err != nil {
			t.Fatal(err)
		}
		return key, strings.TrimSpace(string(data))
	}
	release, releasePub := newKey("release")
	foreign, _ := newKey("foreign")
	signers := func(name, content string) string {
		p := filepath.Join(tmp, name)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	good := signers("good", "# test\nrelease@vereinos namespaces=\"vereinos-release\" "+releasePub+"\n")
	empty := signers("empty", "# no key yet\n")
	gitOnly := signers("git-only", "release@vereinos namespaces=\"git\" "+releasePub+"\n")
	if err := checkAllowedSigners([]byte("release@vereinos namespaces=\"vereinos-release\" " + releasePub)); err != nil {
		t.Fatalf("the test's allowed_signers line is wrong: %v", err)
	}
	const sums = "0123  vereinos_2026.11.0_amd64.deb\n4567  install.sh\n"

	verify := func(signersFile, dir string) error {
		f, err := os.Open(filepath.Join(dir, "SHA256SUMS"))
		if err != nil {
			return err
		}
		defer f.Close()
		cmd := exec.Command("ssh-keygen", "-Y", "verify", "-f", signersFile, "-I", "release@vereinos",
			"-n", "vereinos-release", "-s", filepath.Join(dir, "SHA256SUMS.sig"))
		cmd.Stdin = f
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("%w: %s", err, out)
		}
		return nil
	}

	tests := []struct {
		name     string
		key      string
		signers  string
		noDir    bool
		staleSig bool
		exit     int
		stderr   string
	}{
		{name: "signs", key: release, signers: good},
		{name: "replaces an old signature", key: release, signers: good, staleSig: true},
		{name: "foreign key", key: foreign, signers: good, exit: 1, stderr: "is not in"},
		{name: "empty allowed_signers", key: release, signers: empty, exit: 1, stderr: "is not in"},
		{name: "other namespace", key: release, signers: gitOnly, exit: 1, stderr: "does not verify", staleSig: true},
		{name: "no release", key: release, signers: good, noDir: true, exit: 2, stderr: "build the release first"},
		{name: "no public key", key: filepath.Join(tmp, "missing"), signers: good, exit: 1, stderr: "not found"},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := filepath.Join(tmp, fmt.Sprintf("dist-%d", i))
			if !tt.noDir {
				if err := os.Mkdir(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte(sums), 0o644); err != nil {
					t.Fatal(err)
				}
				if tt.staleSig {
					if err := os.WriteFile(filepath.Join(dir, "SHA256SUMS.sig"), []byte("old"), 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
			cmd := exec.Command("sh", script, "2026.11.0", tt.key)
			cmd.Env = append(os.Environ(), "HOME="+tmp, "VOS_RELEASE_DIR="+dir, "VOS_ALLOWED_SIGNERS="+tt.signers,
				"SSH_AUTH_SOCK=")
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			err := cmd.Run()
			exit := 0
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				exit = ee.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			if exit != tt.exit {
				t.Fatalf("exit %d, want %d; stderr:\n%s", exit, tt.exit, stderr.String())
			}
			if !strings.Contains(stderr.String(), tt.stderr) {
				t.Errorf("stderr %q does not contain %q", stderr.String(), tt.stderr)
			}
			sig := filepath.Join(dir, "SHA256SUMS.sig")
			if tt.exit != 0 {
				if _, err := os.Stat(sig); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("SHA256SUMS.sig exists after a failure (%v)", err)
				}
				return
			}
			if got, _ := os.ReadFile(filepath.Join(dir, "SHA256SUMS")); string(got) != sums {
				t.Errorf("SHA256SUMS changed:\n%s", got)
			}
			if err := verify(good, dir); err != nil {
				t.Fatalf("signature does not verify: %v", err)
			}
			if err := os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte(strings.Replace(sums, "0123", "0124", 1)), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := verify(good, dir); err == nil {
				t.Error("a changed SHA256SUMS still verifies")
			}
		})
	}
}
