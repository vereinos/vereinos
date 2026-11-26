package supervisor

import (
	"bytes"
	"cmp"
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

// catalogSignRun is one run of scripts/catalog-sign.
type catalogSignRun struct {
	code   int
	output string
}

// runCatalogSign runs scripts/catalog-sign <out> <key> with env added.
func runCatalogSign(t *testing.T, script, out, key string, env ...string) catalogSignRun {
	t.Helper()
	cmd := exec.Command("sh", script, out, key)
	cmd.Env = append(os.Environ(), env...)
	output, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return catalogSignRun{exit.ExitCode(), string(output)}
	} else if err != nil {
		t.Fatal(err)
	}
	return catalogSignRun{0, string(output)}
}

// importCatalog imports the signed catalog out with the supervisor of this
// tree and returns its entries by module ID.
func importCatalog(t *testing.T, out, signers string) map[string]catalogEntry {
	t.Helper()
	dir := privateDir(t)
	// The script sets issued to the time of now, after the clock of runMain.
	var outBuf, errBuf bytes.Buffer
	code := Main(context.Background(), []string{"catalog", "import", out, "--signers", signers, "--dir", dir},
		Env{Docker: newFake(), Stdout: &outBuf, Stderr: &errBuf, Getenv: func(string) string { return "" }, Now: time.Now})
	if code != 0 {
		t.Fatalf("import: %d %s %s", code, outBuf.String(), errBuf.String())
	}
	entries := map[string]catalogEntry{}
	for _, e := range readCatalog(newCatalogSource(filepath.Join(t.TempDir(), "none"), dir, signers, noPublisherSigners), slog.New(slog.NewTextHandler(io.Discard, nil))) {
		entries[e.m.ID] = e
	}
	return entries
}

func pinLine(id, version, digest string) string {
	return `  "` + id + `": {"version": "` + version + `", "digest": "` + digest + `"}`
}

func noFile(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("%s exists: %v", path, err)
	}
}

// TestCatalogSign runs scripts/catalog-sign with throwaway keys and checks
// that catalog import takes what it signs; never with a key from ~/.ssh.
// VOS_CATALOG_FLOOR_VALIDATE and VOS_CATALOG_FLOOR_IMPORT stand in for the
// core of packaging/catalog-floor; the subtest "floor tag" runs the real one.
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
	writeTmp := func(name, content string, mode os.FileMode) string {
		p := filepath.Join(tmp, name)
		writeTestFile(t, p, []byte(content))
		if err := os.Chmod(p, mode); err != nil {
			t.Fatal(err)
		}
		return p
	}
	good := writeTmp("good", "# test\nrelease@vereinos namespaces=\"vereinos-release,vereinos-catalog\" "+releasePub+"\n", 0o644)
	releaseOnly := writeTmp("release-only", "release@vereinos namespaces=\"vereinos-release\" "+releasePub+"\n", 0o644)
	// Stand-ins for the commands of the tag: the validator refuses the
	// manifests named in $REFUSE like vos module validate of v2026.11.14
	// refuses one with provides.self_service.
	validate := writeTmp("validate", `#!/bin/sh
[ "$1 $2" = "module validate" ] || exit 2
shift 2
code=0
for f; do
	case " $REFUSE " in
	*" $(basename "$f" .json) "*)
		printf '\342\234\227 %s\nmanifest: json: unknown field "self_service"\n' "$f" >&2
		code=1 ;;
	*) printf '\342\234\223 %s\n' "$f" ;;
	esac
done
exit $code
`, 0o755)
	importOK := writeTmp("import-ok", "#!/bin/sh\n[ \"$1 $2\" = \"catalog import\" ] && [ -f \"$3\" ] && [ -f \"$3.sig\" ]\n", 0o755)
	importFail := writeTmp("import-fail", "#!/bin/sh\necho 'catalog import: entry 1: unknown core permission; nothing was changed' >&2\nexit 2\n", 0o755)
	// The key of the repository's allowed_signers: only its public half,
	// enough for the refusal of the test variables before any signing.
	var realPub string
	for _, line := range strings.Split(string(readFixture(t, "../../../packaging", "allowed_signers")), "\n") {
		if f := strings.Fields(line); len(f) >= 4 && f[0] == "release@vereinos" {
			realPub = writeTmp("real.pub", f[2]+" "+f[3]+"\n", 0o644)
		}
	}
	if realPub == "" {
		t.Fatal("no key in packaging/allowed_signers")
	}

	manifests := map[string][]byte{}
	versions := map[string]string{}
	for _, id := range []string{"imkerei", "chat"} {
		manifests[id] = readFixture(t, "../../../modules/"+id, "module.json")
		versions[id] = parseManifest(t, manifests[id]).Version
	}
	type repoFiles struct {
		pins, floor, unreleased string
		noFloor                 bool
	}
	repo := func(f repoFiles) string {
		root := t.TempDir()
		for id, m := range manifests {
			if err := os.MkdirAll(filepath.Join(root, "modules", id), 0o755); err != nil {
				t.Fatal(err)
			}
			writeTestFile(t, filepath.Join(root, "modules", id, "module.json"), m)
		}
		if err := os.MkdirAll(filepath.Join(root, "packaging"), 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(root, "packaging/module-images.json"), []byte(f.pins))
		if !f.noFloor {
			floor := f.floor
			if floor == "" {
				floor = "2026.11.14\n"
			}
			writeTestFile(t, filepath.Join(root, "packaging/catalog-floor"), []byte(floor))
		}
		if f.unreleased != "" {
			writeTestFile(t, filepath.Join(root, "packaging/unreleased-modules"), []byte(f.unreleased))
		}
		return root
	}
	imkerei := pinLine("imkerei", versions["imkerei"], otherDigest)
	chat := pinLine("chat", versions["chat"], testDigest)
	pinned := "{\n" + imkerei + "\n}\n"
	both := "{\n" + chat + ",\n" + imkerei + "\n}\n"
	cases := []struct {
		name     string
		files    repoFiles
		signers  string
		key      string
		refuse   string
		importer string
		// noStandIns runs without VOS_CATALOG_FLOOR_*, so with the tag.
		noStandIns bool
		code       int
		want       string
		// signed lists the modules in the signed catalog, by ID.
		signed []string
	}{
		{name: "signed", files: repoFiles{pins: pinned}, code: 0, want: "signed, verified and imported by the supervisor of v2026.11.14", signed: []string{"imkerei"}},
		{name: "all compatible", files: repoFiles{pins: both}, code: 0, want: "signed, verified", signed: []string{"chat", "imkerei"}},
		{name: "one left out", files: repoFiles{pins: both}, refuse: "chat", code: 0,
			want: "catalog-sign: left out chat " + versions["chat"] + `: needs a core newer than 2026.11.14: manifest: json: unknown field "self_service"`, signed: []string{"imkerei"}},
		{name: "all left out", files: repoFiles{pins: both}, refuse: "chat imkerei", code: 2, want: "takes none of the pinned manifests; nothing to sign"},
		{name: "probe fails", files: repoFiles{pins: pinned}, importer: importFail, code: 1, want: "the supervisor of v2026.11.14 refuses the catalog; removed"},
		{name: "unreleased pin", files: repoFiles{pins: both, unreleased: "# not yet\nchat\n"}, code: 1, want: "chat is pinned, but packaging/unreleased-modules says it is not released yet"},
		{name: "key without catalog namespace", files: repoFiles{pins: pinned}, signers: releaseOnly, code: 1, want: "not in " + releaseOnly + " for the namespace vereinos-catalog"},
		{name: "no pins", files: repoFiles{pins: "{}\n"}, code: 2, want: "nothing to sign"},
		{name: "pin for another version", files: repoFiles{pins: strings.Replace(pinned, versions["imkerei"], "2026.1.1", 1)}, code: 1, want: "is pinned for version 2026.1.1"},
		{name: "no floor", files: repoFiles{pins: pinned, noFloor: true}, code: 1, want: "packaging/catalog-floor does not exist"},
		{name: "floor of two lines", files: repoFiles{pins: pinned, floor: "2026.11.14\n2026.11.20\n"}, code: 1, want: "not a single line YYYY.M.N"},
		{name: "floor not a version", files: repoFiles{pins: pinned, floor: "latest\n"}, code: 1, want: "not a single line YYYY.M.N"},
		{name: "floor tag missing", files: repoFiles{pins: pinned}, noStandIns: true, code: 1, want: "the tag v2026.11.14 of packaging/catalog-floor is missing in"},
		{name: "test variables with a release key", files: repoFiles{pins: pinned}, key: realPub, code: 2, want: "are only for tests; unset them"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			signers := cmp.Or(tc.signers, good)
			out := filepath.Join(t.TempDir(), signedCatalogName)
			env := []string{"VOS_CATALOG_ROOT=" + repo(tc.files), "VOS_ALLOWED_SIGNERS=" + signers, "REFUSE=" + tc.refuse}
			if !tc.noStandIns {
				env = append(env, "VOS_CATALOG_FLOOR_VALIDATE="+validate, "VOS_CATALOG_FLOOR_IMPORT="+cmp.Or(tc.importer, importOK))
			}
			r := runCatalogSign(t, script, out, cmp.Or(tc.key, release), env...)
			if r.code != tc.code || !strings.Contains(r.output, tc.want) {
				t.Fatalf("exit %d (want %d): %s", r.code, tc.code, r.output)
			}
			if tc.code != 0 {
				noFile(t, out)
				noFile(t, out+".sig")
				return
			}
			raw := readFixture(t, filepath.Dir(out), signedCatalogName)
			entries := importCatalog(t, out, signers)
			if len(entries) != len(tc.signed) {
				t.Fatalf("entries %+v, want %v", entries, tc.signed)
			}
			for _, id := range tc.signed {
				e, ok := entries[id]
				if !ok || !sameManifest(e.raw, manifests[id]) {
					t.Fatalf("%s: entry %+v", id, e)
				}
				// Entries are written byte for byte as before the floor.
				want := `{"id":"` + id + `","version":"` + versions[id] + `","digest":"` + e.pin.Digest + `","manifest":` + string(manifests[id]) + "}"
				if !bytes.Contains(raw, []byte(want)) {
					t.Fatalf("%s: not byte for byte in %s", id, raw)
				}
			}
		})
	}

	// The real core of packaging/catalog-floor: today's pins plus spenden,
	// whose manifest v2026.11.14 cannot read. Runs where the repository has
	// the tag (not in a shallow clone without tags).
	t.Run("floor tag", func(t *testing.T) {
		floor := strings.TrimSpace(string(readFixture(t, "../../../packaging", "catalog-floor")))
		commit, err := exec.Command("git", "rev-parse", "-q", "--verify", "refs/tags/v"+floor+"^{commit}").Output()
		if err != nil {
			t.Skip("no tag v" + floor + " in this clone (git fetch --tags)")
		}
		common, err := exec.Command("git", "rev-parse", "--path-format=absolute", "--git-common-dir").Output()
		if err != nil {
			t.Fatal(err)
		}
		root := t.TempDir()
		git := func(args ...string) {
			if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
		// The tag without copying the history: borrow the objects.
		git("init", "-q")
		writeTestFile(t, filepath.Join(root, ".git/objects/info/alternates"), []byte(filepath.Join(strings.TrimSpace(string(common)), "objects")+"\n"))
		git("update-ref", "refs/tags/v"+floor, strings.TrimSpace(string(commit)))
		spenden := readFixture(t, "../../../modules/spenden", "module.json")
		spendenVersion := parseManifest(t, spenden).Version
		pins := strings.TrimSuffix(string(readFixture(t, "../../../packaging", "module-images.json")), "\n}\n") +
			",\n" + pinLine("spenden", spendenVersion, testDigest) + "\n}\n"
		writeTmpIn := func(rel string, data []byte) {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(root, rel)), 0o755); err != nil {
				t.Fatal(err)
			}
			writeTestFile(t, filepath.Join(root, rel), data)
		}
		writeTmpIn("packaging/module-images.json", []byte(pins))
		writeTmpIn("packaging/catalog-floor", []byte(floor+"\n"))
		writeTmpIn("modules/spenden/module.json", spenden)
		pinned := []string{}
		for _, line := range strings.Split(pins, "\n") {
			if id, _, ok := strings.Cut(strings.TrimSpace(line), `": {`); ok {
				id = strings.Trim(id, `"`)
				pinned = append(pinned, id)
				if id != "spenden" {
					writeTmpIn("modules/"+id+"/module.json", readFixture(t, "../../../modules/"+id, "module.json"))
				}
			}
		}
		out := filepath.Join(t.TempDir(), signedCatalogName)
		r := runCatalogSign(t, script, out, release, "VOS_CATALOG_ROOT="+root, "VOS_ALLOWED_SIGNERS="+good)
		if r.code != 0 || !strings.Contains(r.output, "left out spenden "+spendenVersion+": needs a core newer than "+floor+": ") ||
			!strings.Contains(r.output, "imported by the supervisor of v"+floor) {
			t.Fatalf("exit %d: %s", r.code, r.output)
		}
		entries := importCatalog(t, out, good)
		if _, ok := entries["spenden"]; ok || len(entries) != len(pinned)-1 {
			t.Fatalf("entries %+v, pinned %v", entries, pinned)
		}
		t.Log(r.output)
	})
}
