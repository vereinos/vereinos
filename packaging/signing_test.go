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
	"regexp"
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
		if err := checkSignerOptions(f[1]); err != nil {
			return fmt.Errorf("line %d: %w", n, err)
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

// checkSignerOptions wants namespaces="vereinos-release", optionally
// with vereinos-catalog (the signed module catalog), and allows an expiry
// (valid-before, valid-after; SECURITY.md), nothing else.
func checkSignerOptions(opts string) error {
	namespace := false
	for _, o := range splitOptions(opts) {
		name, value, _ := strings.Cut(o, "=")
		switch name {
		case "namespaces":
			if value != `"vereinos-release"` && value != `"vereinos-release,vereinos-catalog"` {
				return fmt.Errorf("namespaces=%s, want \"vereinos-release\" or \"vereinos-release,vereinos-catalog\"", value)
			}
			namespace = true
		case "valid-before", "valid-after":
			if !signerTime.MatchString(value) {
				return fmt.Errorf("%s=%s, want \"YYYYMMDD\" or \"YYYYMMDDHHMM[SS]\" with optional Z", name, value)
			}
		default:
			return fmt.Errorf("option %q not allowed", o)
		}
	}
	if !namespace {
		return fmt.Errorf("options %q, want namespaces=\"vereinos-release\"", opts)
	}
	return nil
}

// splitOptions splits the options of a line at the commas outside quotes.
func splitOptions(opts string) []string {
	var out []string
	quoted, start := false, 0
	for i, r := range opts {
		switch {
		case r == '"':
			quoted = !quoted
		case r == ',' && !quoted:
			out = append(out, opts[start:i])
			start = i + 1
		}
	}
	return append(out, opts[start:])
}

var signerTime = regexp.MustCompile(`^"[0-9]{8}([0-9]{4}([0-9]{2})?)?Z?"$`)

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
		{"expiry", `release@vereinos namespaces="vereinos-release",valid-before="20281231" ssh-ed25519 ` + key + "\n", true},
		{"expiry with time", `release@vereinos valid-after="202611090000Z",namespaces="vereinos-release" ssh-ed25519 ` + key + "\n", true},
		{"bad expiry", `release@vereinos namespaces="vereinos-release",valid-before="31.12.2028" ssh-ed25519 ` + key + "\n", false},
		{"other option", `release@vereinos namespaces="vereinos-release",cert-authority ssh-ed25519 ` + key + "\n", false},
		{"two namespaces", `release@vereinos namespaces="vereinos-release,git" ssh-ed25519 ` + key + "\n", false},
		{"release and catalog", `release@vereinos namespaces="vereinos-release,vereinos-catalog" ssh-ed25519 ` + key + "\n", true},
		{"catalog and expiry", `release@vereinos namespaces="vereinos-release,vereinos-catalog",valid-before="20281231" ssh-ed25519 ` + key + "\n", true},
		{"catalog only", `release@vereinos namespaces="vereinos-catalog" ssh-ed25519 ` + key + "\n", false},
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
	needTools(t, "sh", "ssh-keygen")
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
	expiring := signers("expiring", "release@vereinos namespaces=\"vereinos-release\",valid-before=\"20991231\" "+releasePub+"\n")
	expired := signers("expired", "release@vereinos namespaces=\"vereinos-release\",valid-before=\"20200101\" "+releasePub+"\n")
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
		name      string
		key       string
		signers   string
		noDir     bool
		staleSig  bool
		buildinfo string // "" writes "Module-Images: published", "-" writes no BUILDINFO
		exit      int
		stderr    string
	}{
		{name: "signs", key: release, signers: good},
		{name: "replaces an old signature", key: release, signers: good, staleSig: true},
		{name: "foreign key", key: foreign, signers: good, exit: 1, stderr: "is not in"},
		{name: "empty allowed_signers", key: release, signers: empty, exit: 1, stderr: "is not in"},
		{name: "key with expiry", key: release, signers: expiring},
		{name: "expired key", key: release, signers: expired, exit: 1, stderr: "does not verify"},
		{name: "other namespace", key: release, signers: gitOnly, exit: 1, stderr: "does not verify", staleSig: true},
		{name: "no release", key: release, signers: good, noDir: true, exit: 2, stderr: "build the release first"},
		{name: "no public key", key: filepath.Join(tmp, "missing"), signers: good, exit: 1, stderr: "not found"},
		{name: "published", key: release, signers: good, buildinfo: "Version: 2026.11.0\nModule-Images: published\n"},
		{name: "unpublished", key: release, signers: good, buildinfo: "Version: 2026.11.0\nModule-Images: unpublished\nImage-Module-a: x\n",
			exit: 1, stderr: "--no-publish"},
		{name: "without BUILDINFO", key: release, signers: good, buildinfo: "-", exit: 1, stderr: "BUILDINFO does not exist"},
		{name: "without Module-Images line", key: release, signers: good, buildinfo: "Version: 2026.11.0\n",
			exit: 1, stderr: "has no line"},
		{name: "Module-Images line not exact", key: release, signers: good, buildinfo: "Module-Images: published-ish\n",
			exit: 1, stderr: "has no line"},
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
				buildinfo := tt.buildinfo
				if buildinfo == "" {
					buildinfo = "Module-Images: published\n"
				}
				if buildinfo != "-" {
					if err := os.WriteFile(filepath.Join(dir, "BUILDINFO"), []byte(buildinfo), 0o644); err != nil {
						t.Fatal(err)
					}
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
