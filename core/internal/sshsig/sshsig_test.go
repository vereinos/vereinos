package sshsig

import (
	"bytes"
	"encoding/base64"
	"errors"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/vereinos/vereinos/core/internal/sshsig/sshsigtest"
)

var updateSSHSig = flag.Bool("update-sshsig", false, "write new fixtures to testdata with ssh-keygen")

// fixtures is the directory with the signatures ssh-keygen made:
// message.txt signed by release (sha512.sig, sha256.sig, git.sig with
// namespace git), by foreign (foreign.sig) and by an RSA key (rsa.sig),
// and the public keys release.pub, foreign.pub and rsa.pub.
const fixtures = "testdata"

const (
	principal = "release@vereinos"
	namespace = "vereinos-catalog"
)

// needSSHKeygen skips without ssh-keygen; scripts/check runs the test on
// the host with VOS_TEST_RELEASE_SIGN set, where it must not skip.
func needSSHKeygen(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		if os.Getenv("VOS_TEST_RELEASE_SIGN") != "" {
			t.Fatal("no ssh-keygen")
		}
		t.Skip("no ssh-keygen")
	}
}

// writeSSHSigFixtures makes the fixtures in dir with ssh-keygen and new
// throwaway keys; the private keys stay in a temporary directory.
func writeSSHSigFixtures(t *testing.T, dir string) {
	t.Helper()
	keys := t.TempDir()
	run := func(stdin []byte, args ...string) []byte {
		t.Helper()
		cmd := exec.Command("ssh-keygen", args...)
		cmd.Stdin = bytes.NewReader(stdin)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("ssh-keygen %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
		}
		return out
	}
	for name, typ := range map[string][]string{"release": {"-t", "ed25519"}, "foreign": {"-t", "ed25519"}, "rsa": {"-t", "rsa", "-b", "3072"}} {
		run(nil, append(typ, "-q", "-N", "", "-C", name, "-f", filepath.Join(keys, name))...)
		copyFile(t, filepath.Join(keys, name+".pub"), filepath.Join(dir, name+".pub"))
	}
	msg := []byte(`{"format":1,"publisher":"vereinos","issued":"2026-11-11T10:00:00Z","modules":[]}` + "\n")
	writeTestFile(t, filepath.Join(dir, "message.txt"), msg)
	for name, args := range map[string][]string{
		"sha512":  {"release", "-n", namespace},
		"sha256":  {"release", "-n", namespace, "-O", "hashalg=sha256"},
		"git":     {"release", "-n", "git"},
		"foreign": {"foreign", "-n", namespace},
		"rsa":     {"rsa", "-n", namespace},
	} {
		sig := run(msg, append([]string{"-Y", "sign", "-f", filepath.Join(keys, args[0])}, args[1:]...)...)
		writeTestFile(t, filepath.Join(dir, name+".sig"), sig)
	}
}

func writeTestFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, to, data)
}

func readFixture(t *testing.T, dir, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// checkSSHSigCases runs the cases of acceptance criterion 1 on the
// fixtures in dir.
func checkSSHSigCases(t *testing.T, dir string) {
	msg := readFixture(t, dir, "message.txt")
	pub := strings.TrimSpace(string(readFixture(t, dir, "release.pub")))
	rsaPub := strings.TrimSpace(string(readFixture(t, dir, "rsa.pub")))
	good := `release@vereinos namespaces="vereinos-release,vereinos-catalog" ` + pub + "\n"
	sha512Sig := readFixture(t, dir, "sha512.sig")
	changed := slices.Clone(msg)
	changed[10] ^= 1
	cases := []struct {
		name    string
		signers string
		sig     []byte
		msg     []byte
		problem string // "" for a valid signature
	}{
		{name: "sha512", signers: good, sig: sha512Sig},
		{name: "sha256", signers: good, sig: readFixture(t, dir, "sha256.sig")},
		{name: "comments, blank lines, several principals", signers: "# keys\n\n  # indented\nother@vereinos,release@vereinos namespaces=\"vereinos-catalog\" " + pub + "\n", sig: sha512Sig},
		{name: "wrong namespace", signers: good, sig: readFixture(t, dir, "git.sig"), problem: "wrong namespace"},
		{name: "key not in allowed_signers", signers: good, sig: readFixture(t, dir, "foreign.sig"), problem: "key not allowed"},
		{name: "line without namespaces", signers: "release@vereinos " + pub + "\n", sig: sha512Sig, problem: "key not allowed"},
		{name: "release namespace only", signers: `release@vereinos namespaces="vereinos-release" ` + pub + "\n", sig: sha512Sig, problem: "key not allowed"},
		{name: "wrong principal", signers: `git@vereinos namespaces="vereinos-catalog" ` + pub + "\n", sig: sha512Sig, problem: "key not allowed"},
		{name: "principal as pattern", signers: `*@vereinos namespaces="vereinos-catalog" ` + pub + "\n", sig: sha512Sig, problem: "key not allowed"},
		{name: "cert-authority", signers: `release@vereinos cert-authority,namespaces="vereinos-catalog" ` + pub + "\n", sig: sha512Sig, problem: "key not allowed"},
		{name: "valid-before", signers: `release@vereinos namespaces="vereinos-catalog",valid-before="20991231" ` + pub + "\n", sig: sha512Sig, problem: "key not allowed"},
		{name: "changed content", signers: good, sig: sha512Sig, msg: changed, problem: "signature does not match"},
		{name: "hash md5", signers: good, sig: sshsigtest.Rewrite(t, sha512Sig, func(b *sshsigtest.Blob) { b.HashAlgorithm = "md5" }), problem: "unsupported hash algorithm"},
		{name: "hash changed to sha256", signers: good, sig: sshsigtest.Rewrite(t, sha512Sig, func(b *sshsigtest.Blob) { b.HashAlgorithm = "sha256" }), problem: "signature does not match"},
		{name: "version 2", signers: good, sig: sshsigtest.Rewrite(t, sha512Sig, func(b *sshsigtest.Blob) { b.Version = 2 }), problem: "unsupported signature version"},
		{name: "truncated armor", signers: good, sig: sha512Sig[:len(sha512Sig)-40], problem: "malformed armor"},
		{name: "truncated blob", signers: good, sig: sshsigtest.Armor(sshsigtest.Dearmor(t, sha512Sig)[:100]), problem: "malformed signature"},
		{name: "no armor", signers: good, sig: sshsigtest.Dearmor(t, sha512Sig), problem: "malformed armor"},
		{name: "rsa key", signers: good + `release@vereinos namespaces="vereinos-catalog" ` + rsaPub + "\n", sig: readFixture(t, dir, "rsa.sig"), problem: "key type not ssh-ed25519"},
	}
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(pub))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			signers, _ := ParseAllowedSigners([]byte(tc.signers))
			m := msg
			if tc.msg != nil {
				m = tc.msg
			}
			fp, err := Verify(signers, principal, namespace, m, tc.sig)
			if tc.problem == "" {
				if err != nil || fp != ssh.FingerprintSHA256(key) {
					t.Fatalf("fingerprint %q, err %v", fp, err)
				}
				return
			}
			if !errors.Is(err, ErrSignature) || !strings.HasSuffix(err.Error(), ": "+tc.problem) {
				t.Fatalf("err %v, want %q", err, tc.problem)
			}
		})
	}
}

func TestVerifySSHSig(t *testing.T) {
	checkSSHSigCases(t, fixtures)
}

// TestVerifySSHSigStrict checks the fields OpenSSH requires empty: a
// signature over a non-empty reserved field and one with bytes after the
// signature are refused although the key made them.
func TestVerifySSHSigStrict(t *testing.T) {
	priv, line := sshsigtest.NewKey(t)
	signers, _ := ParseAllowedSigners([]byte(line))
	msg := []byte("catalog\n")
	cases := []struct {
		name     string
		reserved string
		rest     []byte
		problem  string
	}{
		{name: "plain"},
		{name: "reserved not empty", reserved: "x", problem: "malformed signature"},
		{name: "bytes after the signature", rest: []byte{0, 0, 0, 1, 'x'}, problem: "malformed signature"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sig := sshsigtest.SignRaw(t, priv, namespace, "sha512", tc.reserved, tc.rest, msg)
			_, err := Verify(signers, principal, namespace, msg, sig)
			if tc.problem == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if !errors.Is(err, ErrSignature) || !strings.HasSuffix(err.Error(), ": "+tc.problem) {
				t.Fatalf("err %v, want %q", err, tc.problem)
			}
		})
	}
}

// TestVerifySSHSigOpenSSH makes the fixtures anew with the ssh-keygen of
// this system and runs the same cases; with -update-sshsig it writes them
// to testdata. It also checks that ssh-keygen accepts a signature of
// signSSHSig, the signer of the other tests.
func TestVerifySSHSigOpenSSH(t *testing.T) {
	needSSHKeygen(t)
	dir := t.TempDir()
	if *updateSSHSig {
		dir = fixtures
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeSSHSigFixtures(t, dir)
	checkSSHSigCases(t, dir)

	priv, line := sshsigtest.NewKey(t)
	tmp := t.TempDir()
	signers := filepath.Join(tmp, "allowed_signers")
	writeTestFile(t, signers, []byte(line))
	msg := []byte("catalog\n")
	sigFile := filepath.Join(tmp, "msg.sig")
	writeTestFile(t, sigFile, sshsigtest.Sign(t, priv, namespace, "sha512", msg))
	cmd := exec.Command("ssh-keygen", "-Y", "verify", "-f", signers, "-I", principal, "-n", namespace, "-s", sigFile)
	cmd.Stdin = bytes.NewReader(msg)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen -Y verify of sshsigtest.Sign: %v\n%s", err, out)
	}
}

func TestParseAllowedSigners(t *testing.T) {
	_, line := sshsigtest.NewKey(t)
	key := strings.Fields(line)[2] + " " + strings.Fields(line)[3]
	rsa := "ssh-rsa " + base64.StdEncoding.EncodeToString(ssh.Marshal(struct{ Name string }{"ssh-rsa"}))
	cases := []struct {
		name     string
		data     string
		signers  int
		problems []Problem
	}{
		{name: "empty", data: ""},
		{name: "comments and blank lines", data: "# a\n\n   # b\n\t\n"},
		{name: "package line", data: line, signers: 1},
		{name: "comment after the key", data: `release@vereinos namespaces="vereinos-catalog" ` + key + " maintainer key\n", signers: 1},
		{name: "no options", data: "# a\nrelease@vereinos " + key + "\n", problems: []Problem{{2, "no namespaces option"}}},
		{name: "cert-authority", data: "release@vereinos cert-authority " + key + "\n", problems: []Problem{{1, "option cert-authority not supported"}}},
		{name: "valid-after", data: `release@vereinos valid-after="20260101",namespaces="vereinos-catalog" ` + key + "\n",
			problems: []Problem{{1, "option valid-after not supported"}}},
		{name: "unknown option", data: `release@vereinos namespaces="vereinos-catalog",Foo_Bar=1 ` + key + "\n",
			problems: []Problem{{1, "option unknown not supported"}}},
		{name: "unquoted namespaces", data: "release@vereinos namespaces=vereinos-catalog " + key + "\n", problems: []Problem{{1, "namespaces not quoted"}}},
		{name: "empty namespaces", data: `release@vereinos namespaces="" ` + key + "\n", problems: []Problem{{1, "no namespaces option"}}},
		{name: "rsa", data: `release@vereinos namespaces="vereinos-catalog" ` + rsa + "\n", problems: []Problem{{1, "key type not ssh-ed25519"}}},
		{name: "not base64", data: `release@vereinos namespaces="vereinos-catalog" ssh-ed25519 AAAA!!` + "\n", problems: []Problem{{1, "key not base64"}}},
		{name: "rsa blob as ed25519", data: `release@vereinos namespaces="vereinos-catalog" ssh-ed25519 ` + strings.Fields(rsa)[1] + "\n",
			problems: []Problem{{1, "key not an Ed25519 public key"}}},
		{name: "no key", data: `release@vereinos namespaces="vereinos-catalog" ssh-ed25519` + "\n", problems: []Problem{{1, "too few fields"}}},
		{name: "good and bad", data: line + "release@vereinos " + key + "\n" + line, signers: 2, problems: []Problem{{2, "no namespaces option"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			signers, problems := ParseAllowedSigners([]byte(tc.data))
			if len(signers) != tc.signers || !slices.Equal(problems, tc.problems) {
				t.Fatalf("signers %d (want %d), problems %v (want %v)", len(signers), tc.signers, problems, tc.problems)
			}
		})
	}
}
