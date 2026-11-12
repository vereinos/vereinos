package supervisor

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/sshsig/sshsigtest"
)

// needSSHKeygen skips without ssh-keygen; scripts/check runs the test on
// the host with VOS_TEST_RELEASE_SIGN set, where it must not skip.
func needSSHKeygen(t *testing.T) {
	t.Helper()
	for _, tool := range []string{"ssh-keygen", "sh"} {
		if _, err := exec.LookPath(tool); err != nil {
			if os.Getenv("VOS_TEST_RELEASE_SIGN") != "" {
				t.Fatal("no " + tool)
			}
			t.Skip("no " + tool)
		}
	}
}

func writeTestFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFixture(t *testing.T, dir, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// signSSHSig signs msg like ssh-keygen -Y sign -n namespace with the
// Ed25519 key priv.
func signSSHSig(t *testing.T, priv ed25519.PrivateKey, namespace, hashAlg string, msg []byte) []byte {
	t.Helper()
	return sshsigtest.Sign(t, priv, namespace, hashAlg, msg)
}

// newSigningKey returns an Ed25519 key and its line for allowed_signers
// as the package has it.
func newSigningKey(t *testing.T) (ed25519.PrivateKey, string) {
	t.Helper()
	return sshsigtest.NewKey(t)
}

// TestCatalogSign runs scripts/catalog-sign with throwaway keys and checks
// that catalog import takes what it signs; never with a key from ~/.ssh.
func TestCatalogSign(t *testing.T) {
	needSSHKeygen(t)
	script, err := filepath.Abs("../../../scripts/catalog-sign")
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	newKey := func(name string) (key, pub string) {
		key = filepath.Join(tmp, name)
		if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", name, "-f", key).CombinedOutput(); err != nil {
			t.Fatalf("ssh-keygen: %v\n%s", err, out)
		}
		return key, strings.TrimSpace(string(readFixture(t, tmp, name+".pub")))
	}
	release, releasePub := newKey("release")
	signers := func(name, content string) string {
		p := filepath.Join(tmp, name)
		writeTestFile(t, p, []byte(content))
		return p
	}
	good := signers("good", "# test\nrelease@vereinos namespaces=\"vereinos-release,vereinos-catalog\" "+releasePub+"\n")
	releaseOnly := signers("release-only", "release@vereinos namespaces=\"vereinos-release\" "+releasePub+"\n")

	manifest := readFixture(t, "../../../modules/imkerei", "module.json")
	version := parseManifest(t, manifest).Version
	repo := func(pins string) string {
		root := t.TempDir()
		for _, d := range []string{"modules/imkerei", "packaging"} {
			if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		writeTestFile(t, filepath.Join(root, "modules/imkerei/module.json"), manifest)
		writeTestFile(t, filepath.Join(root, "packaging/module-images.json"), []byte(pins))
		return root
	}
	pinned := "{\n" + `  "imkerei": {"version": "` + version + `", "digest": "` + otherDigest + `"}` + "\n}\n"
	cases := []struct {
		name    string
		pins    string
		signers string
		code    int
		want    string
	}{
		{name: "signed", pins: pinned, signers: good, code: 0, want: "signed and verified"},
		{name: "key without catalog namespace", pins: pinned, signers: releaseOnly, code: 1, want: "not in " + releaseOnly + " for the namespace vereinos-catalog"},
		{name: "no pins", pins: "{}\n", signers: good, code: 2, want: "nothing to sign"},
		{name: "pin for another version", pins: strings.Replace(pinned, version, "2026.1.1", 1), signers: good, code: 1, want: "is pinned for version 2026.1.1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), signedCatalogName)
			cmd := exec.Command("sh", script, out, release)
			cmd.Env = append(os.Environ(), "VOS_CATALOG_ROOT="+repo(tc.pins), "VOS_ALLOWED_SIGNERS="+tc.signers)
			stdout, err := cmd.CombinedOutput()
			code := 0
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				code = exit.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			if code != tc.code || !strings.Contains(string(stdout), tc.want) {
				t.Fatalf("exit %d (want %d): %s", code, tc.code, stdout)
			}
			if tc.code != 0 {
				if _, err := os.Stat(out + ".sig"); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("signature written: %v", err)
				}
				return
			}
			dir := privateDir(t)
			// The script sets issued to the time of now, after the clock of runMain.
			var outBuf, errBuf bytes.Buffer
			code = Main(context.Background(), []string{"catalog", "import", out, "--signers", tc.signers, "--dir", dir},
				Env{Docker: newFake(), Stdout: &outBuf, Stderr: &errBuf, Getenv: func(string) string { return "" }, Now: time.Now})
			r := result{code, outBuf.String(), errBuf.String()}
			if r.code != 0 || !strings.Contains(r.stdout, "  imkerei "+version+"\n") {
				t.Fatalf("import: %d %s %s", r.code, r.stdout, r.stderr)
			}
			entries := readCatalog(newCatalogSource(filepath.Join(t.TempDir(), "none"), dir, tc.signers, noPublisherSigners), slog.New(slog.NewTextHandler(io.Discard, nil)))
			if len(entries) != 1 || entries[0].pin.Digest != otherDigest || !sameManifest(entries[0].raw, manifest) {
				t.Fatalf("entries %+v", entries)
			}
		})
	}
}
