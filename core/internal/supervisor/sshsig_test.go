package supervisor

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"errors"
	"flag"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

var updateSSHSig = flag.Bool("update-sshsig", false, "write new fixtures to testdata/sshsig with ssh-keygen")

// sshsigFixtures is the directory with the signatures ssh-keygen made:
// message.txt signed by release (sha512.sig, sha256.sig, git.sig with
// namespace git), by foreign (foreign.sig) and by an RSA key (rsa.sig),
// and the public keys release.pub, foreign.pub and rsa.pub.
const sshsigFixtures = "testdata/sshsig"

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
		"sha512":  {"release", "-n", catalogNamespace},
		"sha256":  {"release", "-n", catalogNamespace, "-O", "hashalg=sha256"},
		"git":     {"release", "-n", "git"},
		"foreign": {"foreign", "-n", catalogNamespace},
		"rsa":     {"rsa", "-n", catalogNamespace},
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

// rewriteSSHSig changes the blob of an armored signature.
func rewriteSSHSig(t *testing.T, armored []byte, change func(*sshsigBlob)) []byte {
	t.Helper()
	raw, err := dearmorSSHSig(armored)
	if err != nil {
		t.Fatal(err)
	}
	var b sshsigBlob
	if err := ssh.Unmarshal(raw[len(sshsigMagic):], &b); err != nil {
		t.Fatal(err)
	}
	change(&b)
	return armorSSHSig(append([]byte(sshsigMagic), ssh.Marshal(b)...))
}

func armorSSHSig(blob []byte) []byte {
	enc := base64.StdEncoding.EncodeToString(blob)
	var out strings.Builder
	out.WriteString(sshsigArmorBegin + "\n")
	for len(enc) > 70 {
		out.WriteString(enc[:70] + "\n")
		enc = enc[70:]
	}
	out.WriteString(enc + "\n" + sshsigArmorEnd + "\n")
	return []byte(out.String())
}

// signSSHSig signs msg like ssh-keygen -Y sign -n namespace with the
// Ed25519 key priv.
func signSSHSig(t *testing.T, priv ed25519.PrivateKey, namespace, hashAlg string, msg []byte) []byte {
	t.Helper()
	return signSSHSigRaw(t, priv, namespace, hashAlg, "", nil, msg)
}

// signSSHSigRaw is signSSHSig with the reserved field signed and stored,
// and rest appended to the signature, both of which OpenSSH refuses.
func signSSHSigRaw(t *testing.T, priv ed25519.PrivateKey, namespace, hashAlg, reserved string, rest []byte, msg []byte) []byte {
	t.Helper()
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	var hash []byte
	if hashAlg == "sha256" {
		h := sha256.Sum256(msg)
		hash = h[:]
	} else {
		h := sha512.Sum512(msg)
		hash = h[:]
	}
	signed := append([]byte(sshsigMagic), ssh.Marshal(sshsigSigned{Namespace: namespace, Reserved: reserved, HashAlgorithm: hashAlg, Hash: hash})...)
	sig, err := signer.Sign(rand.Reader, signed)
	if err != nil {
		t.Fatal(err)
	}
	sig.Rest = rest
	return armorSSHSig(append([]byte(sshsigMagic), ssh.Marshal(sshsigBlob{Version: sshsigVersion,
		PublicKey: signer.PublicKey().Marshal(), Namespace: namespace, Reserved: reserved, HashAlgorithm: hashAlg, Signature: ssh.Marshal(sig)})...))
}

// newSigningKey returns an Ed25519 key and its line for allowed_signers
// as the package has it.
func newSigningKey(t *testing.T) (ed25519.PrivateKey, string) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := ssh.NewPublicKey(priv.Public())
	if err != nil {
		t.Fatal(err)
	}
	return priv, `release@vereinos namespaces="vereinos-release,vereinos-catalog" ` + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub))) + " test\n"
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
		{name: "hash md5", signers: good, sig: rewriteSSHSig(t, sha512Sig, func(b *sshsigBlob) { b.HashAlgorithm = "md5" }), problem: "unsupported hash algorithm"},
		{name: "hash changed to sha256", signers: good, sig: rewriteSSHSig(t, sha512Sig, func(b *sshsigBlob) { b.HashAlgorithm = "sha256" }), problem: "signature does not match"},
		{name: "version 2", signers: good, sig: rewriteSSHSig(t, sha512Sig, func(b *sshsigBlob) { b.Version = 2 }), problem: "unsupported signature version"},
		{name: "truncated armor", signers: good, sig: sha512Sig[:len(sha512Sig)-40], problem: "malformed armor"},
		{name: "truncated blob", signers: good, sig: armorSSHSig(mustDearmor(t, sha512Sig)[:100]), problem: "malformed signature"},
		{name: "no armor", signers: good, sig: mustDearmor(t, sha512Sig), problem: "malformed armor"},
		{name: "rsa key", signers: good + `release@vereinos namespaces="vereinos-catalog" ` + rsaPub + "\n", sig: readFixture(t, dir, "rsa.sig"), problem: "key type not ssh-ed25519"},
	}
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(pub))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			signers, _ := parseAllowedSigners([]byte(tc.signers))
			m := msg
			if tc.msg != nil {
				m = tc.msg
			}
			fp, err := verifySSHSig(signers, catalogPrincipal, catalogNamespace, m, tc.sig)
			if tc.problem == "" {
				if err != nil || fp != ssh.FingerprintSHA256(key) {
					t.Fatalf("fingerprint %q, err %v", fp, err)
				}
				return
			}
			if !errors.Is(err, errSignature) || !strings.HasSuffix(err.Error(), ": "+tc.problem) {
				t.Fatalf("err %v, want %q", err, tc.problem)
			}
		})
	}
}

func mustDearmor(t *testing.T, sig []byte) []byte {
	t.Helper()
	raw, err := dearmorSSHSig(sig)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestVerifySSHSig(t *testing.T) {
	checkSSHSigCases(t, sshsigFixtures)
}

// TestVerifySSHSigStrict checks the fields OpenSSH requires empty: a
// signature over a non-empty reserved field and one with bytes after the
// signature are refused although the key made them.
func TestVerifySSHSigStrict(t *testing.T) {
	priv, line := newSigningKey(t)
	signers, _ := parseAllowedSigners([]byte(line))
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
			sig := signSSHSigRaw(t, priv, catalogNamespace, "sha512", tc.reserved, tc.rest, msg)
			_, err := verifySSHSig(signers, catalogPrincipal, catalogNamespace, msg, sig)
			if tc.problem == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if !errors.Is(err, errSignature) || !strings.HasSuffix(err.Error(), ": "+tc.problem) {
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
		dir = sshsigFixtures
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeSSHSigFixtures(t, dir)
	checkSSHSigCases(t, dir)

	priv, line := newSigningKey(t)
	tmp := t.TempDir()
	signers := filepath.Join(tmp, "allowed_signers")
	writeTestFile(t, signers, []byte(line))
	msg := []byte("catalog\n")
	sigFile := filepath.Join(tmp, "msg.sig")
	writeTestFile(t, sigFile, signSSHSig(t, priv, catalogNamespace, "sha512", msg))
	cmd := exec.Command("ssh-keygen", "-Y", "verify", "-f", signers, "-I", catalogPrincipal, "-n", catalogNamespace, "-s", sigFile)
	cmd.Stdin = bytes.NewReader(msg)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen -Y verify of signSSHSig: %v\n%s", err, out)
	}
}

func TestParseAllowedSigners(t *testing.T) {
	_, line := newSigningKey(t)
	key := strings.Fields(line)[2] + " " + strings.Fields(line)[3]
	rsa := "ssh-rsa " + base64.StdEncoding.EncodeToString(ssh.Marshal(struct{ Name string }{"ssh-rsa"}))
	cases := []struct {
		name     string
		data     string
		signers  int
		problems []signerProblem
	}{
		{name: "empty", data: ""},
		{name: "comments and blank lines", data: "# a\n\n   # b\n\t\n"},
		{name: "package line", data: line, signers: 1},
		{name: "comment after the key", data: `release@vereinos namespaces="vereinos-catalog" ` + key + " maintainer key\n", signers: 1},
		{name: "no options", data: "# a\nrelease@vereinos " + key + "\n", problems: []signerProblem{{2, "no namespaces option"}}},
		{name: "cert-authority", data: "release@vereinos cert-authority " + key + "\n", problems: []signerProblem{{1, "option cert-authority not supported"}}},
		{name: "valid-after", data: `release@vereinos valid-after="20260101",namespaces="vereinos-catalog" ` + key + "\n",
			problems: []signerProblem{{1, "option valid-after not supported"}}},
		{name: "unknown option", data: `release@vereinos namespaces="vereinos-catalog",Foo_Bar=1 ` + key + "\n",
			problems: []signerProblem{{1, "option unknown not supported"}}},
		{name: "unquoted namespaces", data: "release@vereinos namespaces=vereinos-catalog " + key + "\n", problems: []signerProblem{{1, "namespaces not quoted"}}},
		{name: "empty namespaces", data: `release@vereinos namespaces="" ` + key + "\n", problems: []signerProblem{{1, "no namespaces option"}}},
		{name: "rsa", data: `release@vereinos namespaces="vereinos-catalog" ` + rsa + "\n", problems: []signerProblem{{1, "key type not ssh-ed25519"}}},
		{name: "not base64", data: `release@vereinos namespaces="vereinos-catalog" ssh-ed25519 AAAA!!` + "\n", problems: []signerProblem{{1, "key not base64"}}},
		{name: "rsa blob as ed25519", data: `release@vereinos namespaces="vereinos-catalog" ssh-ed25519 ` + strings.Fields(rsa)[1] + "\n",
			problems: []signerProblem{{1, "key not an Ed25519 public key"}}},
		{name: "no key", data: `release@vereinos namespaces="vereinos-catalog" ssh-ed25519` + "\n", problems: []signerProblem{{1, "too few fields"}}},
		{name: "good and bad", data: line + "release@vereinos " + key + "\n" + line, signers: 2, problems: []signerProblem{{2, "no namespaces option"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			signers, problems := parseAllowedSigners([]byte(tc.data))
			if len(signers) != tc.signers || !slices.Equal(problems, tc.problems) {
				t.Fatalf("signers %d (want %d), problems %v (want %v)", len(signers), tc.signers, problems, tc.problems)
			}
		})
	}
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
