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
	"slices"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/sshsig/sshsigtest"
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

// sameFile fails unless path holds exactly want.
func sameFile(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != want {
		t.Fatalf("%s: %q, %v; want %q", path, data, err, want)
	}
}

// onlyFiles fails unless dir holds exactly the files names.
func onlyFiles(t *testing.T, dir string, names ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, e := range entries {
		got = append(got, e.Name())
	}
	if strings.Join(got, " ") != strings.Join(names, " ") {
		t.Fatalf("%s holds %v, want %v", dir, got, names)
	}
}

// commitOf is the commit rev names in this repository; false without git
// or without rev (a shallow clone has no tags).
func commitOf(rev string) (string, bool) {
	out, err := exec.Command("git", "rev-parse", "-q", "--verify", rev+"^{commit}").Output()
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(out)), true
}

// tagRepo is a new git repository whose only ref is the tag tag at commit;
// it borrows the objects of this repository instead of copying history.
func tagRepo(t *testing.T, tag, commit string) string {
	t.Helper()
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
	git("init", "-q")
	writeTestFile(t, filepath.Join(root, ".git/objects/info/alternates"), []byte(filepath.Join(strings.TrimSpace(string(common)), "objects")+"\n"))
	git("update-ref", "refs/tags/"+tag, commit)
	return root
}

// floorLacksContract reports whether output of catalog-sign is the state
// between pinning manifests with "contract" and raising
// packaging/catalog-floor: the floor core leaves out every pin in pins
// exactly once, each only for the unknown field "contract", and signs
// nothing. Any other line of "left out" fails the test.
func floorLacksContract(t *testing.T, output, pins, floor string) bool {
	t.Helper()
	if !strings.Contains(output, "catalog-sign: the core "+floor+" (packaging/catalog-floor) takes none of the pinned manifests; nothing to sign") {
		return false
	}
	want := map[string]bool{}
	for _, line := range strings.Split(pins, "\n") {
		id, rest, ok := strings.Cut(strings.TrimSpace(line), `": {"version": "`)
		if !ok {
			continue
		}
		version, _, _ := strings.Cut(rest, `"`)
		want["catalog-sign: left out "+strings.Trim(id, `"`)+" "+version+": needs a core newer than "+floor+`: manifest: json: unknown field "contract"`] = true
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(output, "\n") {
		if !strings.HasPrefix(line, "catalog-sign: left out ") {
			continue
		}
		if !want[line] || seen[line] {
			t.Fatalf("not left out only for \"contract\", or twice: %s\noutput: %s", line, output)
		}
		seen[line] = true
	}
	if len(want) == 0 || len(seen) != len(want) {
		t.Fatalf("left out %d of %d pins: %s", len(seen), len(want), output)
	}
	return true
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
	floorLine := string(readFixture(t, "../../../packaging", "catalog-floor"))
	floor, floorCommit, _ := strings.Cut(strings.TrimSpace(floorLine), " ")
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
	// refuses one with provides.self_service, or with $REASON.
	validate := writeTmp("validate", `#!/bin/sh
[ "$1 $2" = "module validate" ] || exit 2
shift 2
code=0
for f; do
	case " $REFUSE " in
	*" $(basename "$f" .json) "*)
		printf '\342\234\227 %s\n%s\n' "$f" "${REASON:-manifest: json: unknown field \"self_service\"}" >&2
		code=1 ;;
	*) printf '\342\234\223 %s\n' "$f" ;;
	esac
done
exit $code
`, 0o755)
	// Validators gone wrong: one that checks nothing, and foreign code that
	// changes what is to be signed and then answers as if all were well.
	silent := writeTmp("silent", "#!/bin/sh\nexit 0\n", 0o755)
	changesManifest := writeTmp("changes-manifest", "#!/bin/sh\nprintf ' ' >>\"$VOS_CATALOG_ROOT/modules/imkerei/module.json\"\nexec "+validate+" \"$@\"\n", 0o755)
	changesPins := writeTmp("changes-pins", "#!/bin/sh\nsed 's/0123/4567/' \"$VOS_CATALOG_ROOT/packaging/module-images.json\" >\"$VOS_CATALOG_ROOT/x\"\nmv \"$VOS_CATALOG_ROOT/x\" \"$VOS_CATALOG_ROOT/packaging/module-images.json\"\nexec "+validate+" \"$@\"\n", 0o755)
	importOK := writeTmp("import-ok", "#!/bin/sh\n[ \"$1 $2\" = \"catalog import\" ] && [ -f \"$3\" ] && [ -f \"$3.sig\" ]\n", 0o755)
	importFail := writeTmp("import-fail", "#!/bin/sh\necho 'catalog import: entry 1: unknown core permission; nothing was changed' >&2\nexit 2\n", 0o755)
	// $3 is <work>/probe/in/vereinos-catalog.json; the signed one is in
	// <work>/sign.
	importChanges := writeTmp("import-changes", "#!/bin/sh\nprintf ' ' >>\"${3%/probe/in/*}/sign/vereinos-catalog.json\"\n", 0o755)
	// Ctrl-C or kill between signing and the end of the probe.
	importKilled := writeTmp("import-killed", "#!/bin/sh\nkill -TERM $PPID\n", 0o755)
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
	// A copy of the script in a repository whose allowed_signers lists the
	// throwaway release key in a form the check before signing misses (a
	// list of principals): only the signature itself shows the release key.
	fake := t.TempDir()
	for _, dir := range []string{"scripts", "packaging"} {
		if err := os.MkdirAll(filepath.Join(fake, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeTestFile(t, filepath.Join(fake, "scripts/catalog-sign"), readFixture(t, filepath.Dir(script), "catalog-sign"))
	writeTestFile(t, filepath.Join(fake, "packaging/allowed_signers"), []byte("other@example.org,release@vereinos "+releasePub+"\n"))

	manifests := map[string][]byte{}
	versions := map[string]string{}
	for _, id := range []string{"imkerei", "chat"} {
		manifests[id] = readFixture(t, "../../../modules/"+id, "module.json")
		versions[id] = parseManifest(t, manifests[id]).Version
	}
	type repoFiles struct {
		pins, floor, unreleased string
		noFloor                 bool
		// tagAt makes the root a git repository with the tag v<floor> at
		// this commit.
		tagAt string
	}
	repo := func(f repoFiles) string {
		root := t.TempDir()
		if f.tagAt != "" {
			root = tagRepo(t, "v"+floor, f.tagAt)
		}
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
			writeTestFile(t, filepath.Join(root, "packaging/catalog-floor"), []byte(cmp.Or(f.floor, floorLine)))
		}
		if f.unreleased != "" {
			writeTestFile(t, filepath.Join(root, "packaging/unreleased-modules"), []byte(f.unreleased))
		}
		return root
	}
	// The tag moved to another commit than packaging/catalog-floor names.
	var movedTo string
	if c, ok := commitOf(floorCommit + "^"); ok {
		movedTo = c
	}
	imkerei := pinLine("imkerei", versions["imkerei"], otherDigest)
	chat := pinLine("chat", versions["chat"], testDigest)
	pinned := "{\n" + imkerei + "\n}\n"
	both := "{\n" + chat + ",\n" + imkerei + "\n}\n"
	type signCase struct {
		name      string
		files     repoFiles
		signers   string
		key       string
		refuse    string
		reason    string
		validator string
		importer  string
		script    string
		// noStandIns runs without VOS_CATALOG_FLOOR_*, so with the tag.
		noStandIns bool
		// old puts a catalog at the output before the run; a failed run
		// must leave it as it was.
		old  bool
		code int
		want string
		// signed lists the modules in the signed catalog, by ID.
		signed []string
	}
	cases := []signCase{
		{name: "signed", files: repoFiles{pins: pinned}, code: 0, want: "signed, verified and imported by the supervisor of v" + floor + "; import them", signed: []string{"imkerei"}},
		{name: "all compatible", files: repoFiles{pins: both}, old: true, code: 0, want: "signed, verified", signed: []string{"chat", "imkerei"}},
		{name: "one left out", files: repoFiles{pins: both}, refuse: "chat", code: 0,
			want:   "catalog-sign: left out chat " + versions["chat"] + ": needs a core newer than " + floor + `: manifest: json: unknown field "self_service"`,
			signed: []string{"imkerei"}},
		{name: "left out on stdout", files: repoFiles{pins: both}, refuse: "chat", code: 0,
			want:   "imported by the supervisor of v" + floor + "; left out: chat " + versions["chat"] + " (needs a core newer than " + floor + ")",
			signed: []string{"imkerei"}},
		{name: "contract too new", files: repoFiles{pins: both}, refuse: "chat", reason: "needs a newer VereinOS (contract 2, this core knows 1)", code: 0,
			want:   "catalog-sign: left out chat " + versions["chat"] + ": needs a core newer than " + floor + ": needs a newer VereinOS (contract 2, this core knows 1)",
			signed: []string{"imkerei"}},
		{name: "broken contract", files: repoFiles{pins: both}, refuse: "chat", reason: "manifest: contract: a whole number of at least 1 expected", code: 0,
			want:   "catalog-sign: left out chat " + versions["chat"] + ": refused by the core " + floor + ": manifest: contract: a whole number of at least 1 expected",
			signed: []string{"imkerei"}},
		{name: "refused for another reason", files: repoFiles{pins: both}, refuse: "chat", reason: "manifest: id: must be lower case", code: 0,
			want:   "catalog-sign: left out chat " + versions["chat"] + ": refused by the core " + floor + ": manifest: id: must be lower case",
			signed: []string{"imkerei"}},
		{name: "all left out", files: repoFiles{pins: both}, refuse: "chat imkerei", code: 2, want: "takes none of the pinned manifests; nothing to sign"},
		{name: "checker checks nothing", files: repoFiles{pins: both}, validator: silent, old: true, code: 1, want: "did not check chat; nothing was signed"},
		{name: "checker changes a manifest", files: repoFiles{pins: both}, validator: changesManifest, old: true, code: 1,
			want: "the pins, a manifest or allowed_signers changed during the check by vos module validate of v" + floor + "; nothing was written"},
		{name: "checker changes the pins", files: repoFiles{pins: both}, validator: changesPins, old: true, code: 1,
			want: "changed during the check by vos module validate"},
		{name: "probe fails", files: repoFiles{pins: pinned}, importer: importFail, old: true, code: 1, want: "the supervisor of v" + floor + " refuses the catalog; nothing was written"},
		{name: "probe changes the catalog", files: repoFiles{pins: pinned}, importer: importChanges, old: true, code: 1, want: "the catalog or its signature changed during the probe; nothing was written"},
		{name: "killed during the probe", files: repoFiles{pins: pinned}, importer: importKilled, old: true, code: 1},
		{name: "unreleased pin", files: repoFiles{pins: both, unreleased: "# not yet\nchat\n"}, code: 1, want: "chat is pinned, but packaging/unreleased-modules says it is not released yet"},
		{name: "key without catalog namespace", files: repoFiles{pins: pinned}, signers: releaseOnly, code: 1, want: "not in " + releaseOnly + " for the namespace vereinos-catalog"},
		{name: "no pins", files: repoFiles{pins: "{}\n"}, code: 2, want: "pins no module; nothing to sign"},
		{name: "pinned twice", files: repoFiles{pins: "{\n" + imkerei + ",\n" + chat + ",\n" + imkerei + "\n}\n"}, code: 1, want: "imkerei is pinned twice"},
		{name: "pin for another version", files: repoFiles{pins: strings.Replace(pinned, versions["imkerei"], "2026.1.1", 1)}, code: 1, want: "is pinned for version 2026.1.1"},
		{name: "no floor", files: repoFiles{pins: pinned, noFloor: true}, code: 1, want: "packaging/catalog-floor does not exist"},
		{name: "floor of two lines", files: repoFiles{pins: pinned, floor: floorLine + floorLine}, code: 1, want: `not a single line "YYYY.M.N <commit>"`},
		{name: "floor not a version", files: repoFiles{pins: pinned, floor: "latest " + floorCommit + "\n"}, code: 1, want: `not a single line "YYYY.M.N <commit>"`},
		{name: "floor without commit", files: repoFiles{pins: pinned, floor: floor + "\n"}, code: 1, want: `not a single line "YYYY.M.N <commit>"`},
		{name: "floor tag missing", files: repoFiles{pins: pinned}, noStandIns: true, old: true, code: 1, want: "the tag v" + floor + " of packaging/catalog-floor is missing in"},
		{name: "test variables with a release key", files: repoFiles{pins: pinned}, key: realPub, code: 2, want: "are only for tests; unset them"},
		{name: "signed by a release key", files: repoFiles{pins: pinned}, script: filepath.Join(fake, "scripts/catalog-sign"), old: true, code: 2,
			want: "the catalog was signed with a key of packaging/allowed_signers, but VOS_CATALOG_ROOT"},
	}
	if movedTo != "" {
		cases = append(cases, signCase{name: "floor tag moved", files: repoFiles{pins: pinned, tagAt: movedTo}, noStandIns: true, old: true, code: 1,
			want: "the tag v" + floor + " points to " + movedTo + ", but packaging/catalog-floor names " + floorCommit})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			signers := cmp.Or(tc.signers, good)
			dir := t.TempDir()
			out := filepath.Join(dir, signedCatalogName)
			if tc.old {
				writeTestFile(t, out, []byte("old catalog"))
				writeTestFile(t, out+".sig", []byte("old signature"))
			}
			work := t.TempDir()
			env := []string{"VOS_CATALOG_ROOT=" + repo(tc.files), "VOS_ALLOWED_SIGNERS=" + signers, "REFUSE=" + tc.refuse, "REASON=" + tc.reason, "TMPDIR=" + work}
			if !tc.noStandIns {
				env = append(env, "VOS_CATALOG_FLOOR_VALIDATE="+cmp.Or(tc.validator, validate), "VOS_CATALOG_FLOOR_IMPORT="+cmp.Or(tc.importer, importOK))
			}
			r := runCatalogSign(t, cmp.Or(tc.script, script), out, cmp.Or(tc.key, release), env...)
			if r.code != tc.code || !strings.Contains(r.output, tc.want) {
				t.Fatalf("exit %d (want %d): %s", r.code, tc.code, r.output)
			}
			// The work directory is gone on every exit.
			onlyFiles(t, work)
			if tc.code != 0 {
				if tc.old {
					sameFile(t, out, "old catalog")
					sameFile(t, out+".sig", "old signature")
					onlyFiles(t, dir, signedCatalogName, signedCatalogName+".sig")
				} else {
					onlyFiles(t, dir)
				}
				return
			}
			onlyFiles(t, dir, signedCatalogName, signedCatalogName+".sig")
			raw := readFixture(t, dir, signedCatalogName)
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

	// A repository whose git settings change what git archive gives: a
	// filter by .git/info/attributes (a command on this system) and a
	// replaced blob. The sources must still be those of the commit, and the
	// filter must never run. A stand-in for docker compares go.mod at the
	// build and stops there.
	t.Run("floor sources", func(t *testing.T) {
		commit, ok := commitOf("refs/tags/v" + floor)
		if !ok {
			t.Skip("no tag v" + floor + " in this clone (git fetch --tags)")
		}
		wantMod, err := exec.Command("git", "cat-file", "blob", commit+":go.mod").Output()
		if err != nil {
			t.Fatal(err)
		}
		wantFile := writeTmp("want-go.mod", string(wantMod), 0o644)
		bin := t.TempDir()
		writeTestFile(t, filepath.Join(bin, "docker"), []byte(`#!/bin/sh
for a; do case $a in *:/src:ro) src=${a%:/src:ro} ;; esac; done
if cmp -s "$src/go.mod" "$WANT_GOMOD"; then echo "docker stand-in: go.mod as committed" >&2; else echo "docker stand-in: go.mod differs" >&2; fi
exit 3
`))
		if err := os.Chmod(filepath.Join(bin, "docker"), 0o755); err != nil {
			t.Fatal(err)
		}
		poisons := []struct {
			name   string
			poison func(t *testing.T, git func(...string) string, root, marker string)
		}{
			{"filter", func(t *testing.T, git func(...string) string, root, marker string) {
				writeTestFile(t, filepath.Join(root, ".git/info/attributes"), []byte("* filter=evil\n"))
				git("config", "filter.evil.smudge", "touch '"+marker+"'; sed s/module/EVIL/")
			}},
			{"replace", func(t *testing.T, git func(...string) string, root, marker string) {
				evil := writeTmp("evil-go.mod", "module EVIL\n", 0o644)
				git("replace", git("rev-parse", commit+":go.mod"), git("hash-object", "-w", evil))
			}},
		}
		for _, p := range poisons {
			t.Run(p.name, func(t *testing.T) {
				root := repo(repoFiles{pins: pinned, tagAt: commit})
				git := func(args ...string) string {
					out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput()
					if err != nil {
						t.Fatalf("git %v: %v\n%s", args, err, out)
					}
					return strings.TrimSpace(string(out))
				}
				marker := filepath.Join(t.TempDir(), "filter-ran")
				p.poison(t, git, root, marker)
				// The poison works on plain git archive in the repository.
				if out, err := exec.Command("sh", "-c", `git -C "$1" archive "$2" go.mod | tar -xO`, "sh", root, commit).Output(); err != nil || !strings.Contains(string(out), "EVIL") {
					t.Fatalf("poison has no effect: %q, %v", out, err)
				}
				if err := os.Remove(marker); err != nil && p.name == "filter" {
					t.Fatal(err)
				}
				work := t.TempDir()
				r := runCatalogSign(t, script, filepath.Join(t.TempDir(), signedCatalogName), release,
					"VOS_CATALOG_ROOT="+root, "VOS_ALLOWED_SIGNERS="+good, "VOS_CATALOG_FLOOR_IMPORT="+importOK,
					"TMPDIR="+work, "WANT_GOMOD="+wantFile, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
				if r.code != 1 || !strings.Contains(r.output, "docker stand-in: go.mod as committed") ||
					!strings.Contains(r.output, "building the programs of v"+floor+" failed") {
					t.Fatalf("exit %d: %s", r.code, r.output)
				}
				if _, err := os.Stat(marker); err == nil {
					t.Fatal("the filter of the repository ran")
				}
				onlyFiles(t, work)
			})
		}
	})

	// A floor commit of its own: a repository with one commit tagged
	// v2026.1.0 and the inputs of the script, whose catalog-floor names
	// that commit. Tests of the git and docker calls need no real tag.
	const ownFloor = "2026.1.0"
	plainGit := func(t *testing.T, dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	floorRepo := func(t *testing.T) (root, commit string) {
		t.Helper()
		root = t.TempDir()
		plainGit(t, root, "init", "-q")
		writeTestFile(t, filepath.Join(root, "go.mod"), []byte("module example.org/floor\n"))
		plainGit(t, root, "add", "go.mod")
		plainGit(t, root, "-c", "user.name=test", "-c", "user.email=test@example.org", "commit", "-q", "-m", "floor")
		plainGit(t, root, "tag", "v"+ownFloor)
		return root, plainGit(t, root, "rev-parse", "HEAD")
	}
	floorInputs := func(t *testing.T, root, commit string) {
		t.Helper()
		for rel, data := range map[string]string{
			"modules/imkerei/module.json":  string(manifests["imkerei"]),
			"packaging/module-images.json": pinned,
			"packaging/catalog-floor":      ownFloor + " " + commit + "\n",
		} {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(root, rel)), 0o755); err != nil {
				t.Fatal(err)
			}
			writeTestFile(t, filepath.Join(root, rel), []byte(data))
		}
	}
	// A stand-in for docker that logs its arguments, a line per call, and
	// answers like the programs of the tag: the build does nothing, the
	// check takes every manifest, the probe imports.
	standIns := t.TempDir()
	writeTestFile(t, filepath.Join(standIns, "docker"), []byte(`#!/bin/sh
printf '%s\n' "$*" >>"$DOCKER_LOG"
case " $* " in
*" module validate "*) for a; do case $a in /in/*.json) printf '\342\234\223 %s\n' "$a" ;; esac; done ;;
esac
exit 0
`))
	if err := os.Chmod(filepath.Join(standIns, "docker"), 0o755); err != nil {
		t.Fatal(err)
	}
	pathWith := func(dir string) string { return "PATH=" + dir + string(os.PathListSeparator) + os.Getenv("PATH") }

	// Every git call runs with GIT_NO_LAZY_FETCH=1, even with 0 in the
	// environment, and the fresh repository's calls without GIT_EXEC_PATH
	// and GIT_SSH_COMMAND; the programs of the tag run in the sandbox.
	t.Run("git environment and sandbox", func(t *testing.T) {
		realGit, err := exec.LookPath("git")
		if err != nil {
			t.Skip("no git")
		}
		execPath, err := exec.Command(realGit, "--exec-path").Output()
		if err != nil {
			t.Fatal(err)
		}
		root, commit := floorRepo(t)
		floorInputs(t, root, commit)
		bin := t.TempDir()
		writeTestFile(t, filepath.Join(bin, "git"), []byte(`#!/bin/sh
printf '%s|lazy=%s|exec=%s|ssh=%s|home=%s\n' "$*" "${GIT_NO_LAZY_FETCH-unset}" "${GIT_EXEC_PATH-unset}" "${GIT_SSH_COMMAND-unset}" "$HOME" >>"$GIT_LOG"
exec '`+realGit+`' "$@"
`))
		if err := os.Chmod(filepath.Join(bin, "git"), 0o755); err != nil {
			t.Fatal(err)
		}
		logs := t.TempDir()
		gitLog, dockerLog := filepath.Join(logs, "git"), filepath.Join(logs, "docker")
		work := t.TempDir()
		out := filepath.Join(t.TempDir(), signedCatalogName)
		r := runCatalogSign(t, script, out, release, "VOS_CATALOG_ROOT="+root, "VOS_ALLOWED_SIGNERS="+good,
			"TMPDIR="+work, "VOS_GO_CACHE="+t.TempDir(), pathWith(bin+string(os.PathListSeparator)+standIns),
			"GIT_LOG="+gitLog, "DOCKER_LOG="+dockerLog, "GIT_NO_LAZY_FETCH=0",
			"GIT_EXEC_PATH="+strings.TrimSpace(string(execPath)), "GIT_SSH_COMMAND=false")
		if r.code != 0 || !strings.Contains(r.output, "imported by the supervisor of v"+ownFloor) {
			t.Fatalf("exit %d: %s", r.code, r.output)
		}
		onlyFiles(t, work)
		calls := strings.Split(strings.TrimSpace(string(readFixture(t, logs, "git"))), "\n")
		if len(calls) < 2 || !strings.HasPrefix(calls[0], "--no-pager -C "+root+" config --name-only --get-regexp ") ||
			!strings.HasPrefix(calls[1], "--no-replace-objects -C "+root+" rev-parse ") ||
			!strings.Contains(calls[1], "|exec="+strings.TrimSpace(string(execPath))+"|ssh=false|") {
			t.Fatalf("first git calls %q, want the partial clone check and rev-parse in the root with the test's environment", calls)
		}
		fresh := 0
		for _, c := range calls {
			if !strings.Contains(c, "|lazy=1|") {
				t.Errorf("git without GIT_NO_LAZY_FETCH=1: %s", c)
			}
			if strings.Contains(c, "|home="+work+"/") {
				fresh++
				if !strings.Contains(c, "|exec=unset|ssh=unset|") {
					t.Errorf("fresh git with GIT_EXEC_PATH or GIT_SSH_COMMAND: %s", c)
				}
			}
		}
		// init, fetch, rev-parse and archive in the fresh repository.
		if fresh != 4 || len(calls) != 6 {
			t.Fatalf("%d fresh of %d git calls: %q", fresh, len(calls), calls)
		}
		runs := strings.Split(strings.TrimSpace(string(readFixture(t, logs, "docker"))), "\n")
		probes := 0
		for _, c := range runs {
			if !strings.Contains(c, " /vos/vos module validate ") && !strings.Contains(c, " /vos/vos-supervisor catalog import ") {
				continue
			}
			probes++
			for _, flag := range []string{" --network none ", " --read-only ", " --cap-drop ALL ", " --security-opt no-new-privileges "} {
				if !strings.Contains(c, flag) {
					t.Errorf("docker without %q: %s", strings.TrimSpace(flag), c)
				}
			}
		}
		if probes != 2 {
			t.Fatalf("%d sandboxed docker calls, want check and probe: %q", probes, runs)
		}
	})

	// A partial clone that lacks the tagged commit and whose promisor
	// remote runs a command of the repository: the script refuses it by its
	// settings, before any git call that could fetch the commit, whether or
	// not git honours GIT_NO_LAZY_FETCH (here it does not). So nothing runs
	// and nothing is signed. The settings count wherever git reads them, in
	// any case.
	t.Run("partial clone", func(t *testing.T) {
		realGit, err := exec.LookPath("git")
		if err != nil {
			t.Skip("no git")
		}
		// A git that ignores GIT_NO_LAZY_FETCH, like one without the
		// security fixes of 2024-05-14.
		oldGit := t.TempDir()
		writeTestFile(t, filepath.Join(oldGit, "git"), []byte("#!/bin/sh\nunset GIT_NO_LAZY_FETCH\nexec '"+realGit+"' \"$@\"\n"))
		if err := os.Chmod(filepath.Join(oldGit, "git"), 0o755); err != nil {
			t.Fatal(err)
		}
		appendConfig := func(t *testing.T, file, text string) {
			t.Helper()
			f, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.WriteString(text); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
		}
		promisorRemote := func(t *testing.T, server, uploadPack string) string {
			root := t.TempDir()
			plainGit(t, root, "init", "-q")
			for _, kv := range [][2]string{
				{"core.repositoryformatversion", "1"},
				{"extensions.partialclone", "origin"},
				{"remote.origin.url", server},
				{"remote.origin.promisor", "true"},
				{"remote.origin.uploadpack", uploadPack},
			} {
				plainGit(t, root, "config", kv[0], kv[1])
			}
			return root
		}
		for _, tc := range []struct {
			name string
			// setup returns the root to sign from; server has the tagged commit.
			setup func(t *testing.T, server, uploadPack string) string
			// poison: the setup alone makes git fetch lazily.
			poison bool
			// env of the script's run.
			env []string
		}{
			{"promisor remote", promisorRemote, true, nil},
			// git config would read only this file, not the repository's.
			{"GIT_CONFIG in the environment", promisorRemote, true, []string{"GIT_CONFIG=" + os.DevNull}},
			{"upper case names", func(t *testing.T, server, uploadPack string) string {
				root := t.TempDir()
				plainGit(t, root, "init", "-q")
				appendConfig(t, filepath.Join(root, ".git/config"), "[EXTENSIONS]\n\tPartialClone = origin\n")
				return root
			}, false, nil},
			{"remote name with dots", func(t *testing.T, server, uploadPack string) string {
				root := t.TempDir()
				plainGit(t, root, "init", "-q")
				appendConfig(t, filepath.Join(root, ".git/config"), "[Remote \"a.B\"]\n\tPartialCloneFilter = blob:none\n")
				return root
			}, false, nil},
			{"worktree config", func(t *testing.T, server, uploadPack string) string {
				root := t.TempDir()
				plainGit(t, root, "init", "-q")
				plainGit(t, root, "config", "extensions.worktreeConfig", "true")
				plainGit(t, root, "config", "--worktree", "remote.origin.promisor", "true")
				return root
			}, false, nil},
			{"included file", func(t *testing.T, server, uploadPack string) string {
				root := t.TempDir()
				plainGit(t, root, "init", "-q")
				included := filepath.Join(t.TempDir(), "included")
				appendConfig(t, included, "[remote \"origin\"]\n\tpromisor = true\n")
				plainGit(t, root, "config", "include.path", included)
				return root
			}, false, nil},
			{"linked worktree", func(t *testing.T, server, uploadPack string) string {
				root := filepath.Join(t.TempDir(), "wt")
				plainGit(t, server, "worktree", "add", "-q", "--detach", root)
				plainGit(t, server, "config", "remote.origin.promisor", "true")
				return root
			}, false, nil},
		} {
			t.Run(tc.name, func(t *testing.T) {
				server, commit := floorRepo(t)
				marker := filepath.Join(t.TempDir(), "upload-pack-ran")
				uploadPack := writeTmp("upload-pack-"+strings.ReplaceAll(tc.name, " ", "-"), "#!/bin/sh\ntouch '"+marker+"'\nexit 1\n", 0o755)
				root := tc.setup(t, server, uploadPack)
				if tc.poison {
					// The tag without its commit, which only the promisor remote has.
					writeTestFile(t, filepath.Join(root, ".git/refs/tags/v"+ownFloor), []byte(commit+"\n"))
					lazy := exec.Command("git", "-C", root, "rev-parse", "-q", "--verify", "refs/tags/v"+ownFloor+"^{commit}")
					lazy.Env = append(os.Environ(), "GIT_NO_LAZY_FETCH=0")
					_ = lazy.Run()
					if err := os.Remove(marker); err != nil {
						t.Fatalf("poison has no effect: %v", err)
					}
				}
				floorInputs(t, root, commit)
				logs := t.TempDir()
				work := t.TempDir()
				dir := t.TempDir()
				env := append([]string{"VOS_CATALOG_ROOT=" + root, "VOS_ALLOWED_SIGNERS=" + good, "TMPDIR=" + work, "VOS_GO_CACHE=" + t.TempDir(),
					pathWith(oldGit + string(os.PathListSeparator) + standIns), "DOCKER_LOG=" + filepath.Join(logs, "docker")}, tc.env...)
				r := runCatalogSign(t, script, filepath.Join(dir, signedCatalogName), release, env...)
				if r.code != 1 || !strings.Contains(r.output, root+" is a partial clone") {
					t.Fatalf("exit %d: %s", r.code, r.output)
				}
				if _, err := os.Stat(marker); err == nil {
					t.Fatal("the upload-pack of the repository ran")
				}
				if _, err := os.Stat(filepath.Join(logs, "docker")); err == nil {
					t.Fatal("docker ran")
				}
				onlyFiles(t, work)
				onlyFiles(t, dir)
			})
		}
	})

	// The real core of packaging/catalog-floor: today's pins (or those of
	// the floor tag when there are none) and spenden, whose manifest
	// v2026.11.14 cannot read. Which other pins need a newer core changes
	// with every release, so the test reads it from the output and checks
	// that each pin is either signed or left out, once. Runs where the
	// repository has the tag (not in a shallow clone without tags) and
	// Docker. Between the pins of a release with "contract" and raising the
	// floor, it accepts only floorLacksContract instead.
	t.Run("floor tag", func(t *testing.T) {
		commit, ok := commitOf("refs/tags/v" + floor)
		if !ok {
			t.Skip("no tag v" + floor + " in this clone (git fetch --tags)")
		}
		if _, err := exec.LookPath("docker"); err != nil {
			if os.Getenv("VOS_TEST_RELEASE_SIGN") != "" {
				t.Fatal("no docker")
			}
			t.Skip("no docker")
		}
		root := tagRepo(t, "v"+floor, commit)
		spenden := readFixture(t, "../../../modules/spenden", "module.json")
		spendenVersion := parseManifest(t, spenden).Version
		// Between releases packaging/module-images.json may be "{}"; then the
		// pins and manifests of the floor tag stand in, so the floor core
		// still has something to take.
		manifest := func(id string) []byte { return readFixture(t, "../../../modules/"+id, "module.json") }
		pinsOf := func(raw string) []string {
			var lines []string
			for _, line := range strings.Split(raw, "\n") {
				if strings.HasPrefix(line, `  "`) {
					lines = append(lines, strings.TrimSuffix(line, ","))
				}
			}
			return lines
		}
		pinLines := pinsOf(string(readFixture(t, "../../../packaging", "module-images.json")))
		if len(pinLines) == 0 {
			show := func(path string) []byte {
				out, err := exec.Command("git", "show", commit+":"+path).Output()
				if err != nil {
					t.Fatalf("git show %s:%s: %v", commit, path, err)
				}
				return out
			}
			pinLines = pinsOf(string(show("packaging/module-images.json")))
			manifest = func(id string) []byte { return show("modules/" + id + "/module.json") }
		}
		if !slices.ContainsFunc(pinLines, func(l string) bool { return strings.HasPrefix(l, `  "spenden": `) }) {
			pinLines = append(pinLines, pinLine("spenden", spendenVersion, testDigest))
		}
		pins := "{\n" + strings.Join(pinLines, ",\n") + "\n}\n"
		writeTmpIn := func(rel string, data []byte) {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(root, rel)), 0o755); err != nil {
				t.Fatal(err)
			}
			writeTestFile(t, filepath.Join(root, rel), data)
		}
		writeTmpIn("packaging/module-images.json", []byte(pins))
		writeTmpIn("packaging/catalog-floor", []byte(floorLine))
		writeTmpIn("modules/spenden/module.json", spenden)
		pinned := []string{}
		for _, line := range strings.Split(pins, "\n") {
			if id, _, ok := strings.Cut(strings.TrimSpace(line), `": {`); ok {
				id = strings.Trim(id, `"`)
				pinned = append(pinned, id)
				if id != "spenden" {
					writeTmpIn("modules/"+id+"/module.json", manifest(id))
				}
			}
		}
		out := filepath.Join(t.TempDir(), signedCatalogName)
		work := t.TempDir()
		start := time.Now()
		r := runCatalogSign(t, script, out, release, "VOS_CATALOG_ROOT="+root, "VOS_ALLOWED_SIGNERS="+good, "TMPDIR="+work)
		if r.code == 2 && floorLacksContract(t, r.output, pins, floor) {
			onlyFiles(t, work)
			onlyFiles(t, filepath.Dir(out))
			t.Logf("expected until packaging/catalog-floor is raised after the tag of this release: "+
				"the core %s knows no \"contract\", which every pinned manifest has, so there is nothing to sign; "+
				"the success case is checked again once the floor is a core with \"contract\"", floor)
			return
		}
		if r.code != 0 || !strings.Contains(r.output, "left out spenden "+spendenVersion+": needs a core newer than "+floor+": ") {
			t.Fatalf("exit %d: %s", r.code, r.output)
		}
		// Every refusal of the floor core is a newer manifest, never
		// "refused by the core".
		var leftOut, summary []string
		for _, line := range strings.Split(r.output, "\n") {
			rest, ok := strings.CutPrefix(line, "catalog-sign: left out ")
			if !ok {
				continue
			}
			id, rest, _ := strings.Cut(rest, " ")
			version, why, _ := strings.Cut(rest, ": ")
			if !strings.HasPrefix(why, "needs a core newer than "+floor+": ") {
				t.Fatalf("%s: %s", id, line)
			}
			leftOut = append(leftOut, id)
			summary = append(summary, id+" "+version+" (needs a core newer than "+floor+")")
		}
		if !strings.Contains(r.output, "imported by the supervisor of v"+floor+"; left out: "+strings.Join(summary, ", ")+"; import them") {
			t.Fatalf("summary does not name %v: %s", summary, r.output)
		}
		onlyFiles(t, work)
		entries := importCatalog(t, out, good)
		for _, id := range pinned {
			_, signed := entries[id]
			if n := strings.Count(" "+strings.Join(leftOut, " ")+" ", " "+id+" "); signed == (n > 0) || n > 1 {
				t.Fatalf("%s: signed %v, left out %d times; output: %s", id, signed, n, r.output)
			}
		}
		if len(entries)+len(leftOut) != len(pinned) {
			t.Fatalf("entries %+v, left out %v, pinned %v", entries, leftOut, pinned)
		}
		t.Logf("%s in %v", r.output, time.Since(start).Round(10*time.Millisecond))
	})
}
