package supervisor

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// withoutHardening returns the Compose file raw as an older supervisor
// wrote it: without pids_limit and security_opt.
func withoutHardening(t *testing.T, raw []byte) []byte {
	t.Helper()
	return editCompose(t, raw, func(f map[string]any) {
		for _, svc := range f["services"].(map[string]any) {
			delete(svc.(map[string]any), "pids_limit")
			delete(svc.(map[string]any), "security_opt")
		}
	})
}

// editCompose returns the Compose file raw changed by edit.
func editCompose(t *testing.T, raw []byte, edit func(f map[string]any)) []byte {
	t.Helper()
	var f map[string]any
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	edit(f)
	out, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(out, '\n')
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func writeCompose(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// logLines returns the lines of slog in out.
func logLines(out string) []string {
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "time=") {
			lines = append(lines, l)
		}
	}
	return lines
}

func TestComposeRefresh(t *testing.T) {
	const olderPG = postgresRepo + ":18-alpine@" + otherDigest
	cases := []struct {
		name string
		pg   bool
		// old turns the file install wrote into the installed one; nil
		// leaves it.
		old func(t *testing.T, raw []byte) []byte
		// prepare changes the fake before the run.
		prepare func(d *fakeDocker)
		code    int
		stdout  string
		// want is the file after the run: "new" as install writes it now,
		// "old" unchanged.
		want string
		seq  []string
		// check looks at the file after the run.
		check func(t *testing.T, f composeFile)
	}{
		{name: "older hardening, running", old: withoutHardening, stdout: "Module imkerei refreshed; it is running.",
			want: "new", seq: []string{"up"}},
		{name: "older hardening, stopped", old: withoutHardening, prepare: func(d *fakeDocker) { d.psState = "exited" },
			stdout: "Module imkerei refreshed; applies at its next start.", want: "new"},
		{name: "older hardening, not created", old: withoutHardening, prepare: func(d *fakeDocker) { d.psState = "" },
			stdout: "Module imkerei refreshed; applies at its next start.", want: "new"},
		{name: "up to date, running", stdout: "Module imkerei is up to date.", want: "old", seq: []string{"up"}},
		{name: "up to date, stopped", prepare: func(d *fakeDocker) { d.psState = "exited" },
			stdout: "Module imkerei is up to date.", want: "old"},
		{name: "network changed", old: func(t *testing.T, raw []byte) []byte {
			return editCompose(t, withoutHardening(t, raw), func(f map[string]any) {
				f["networks"].(map[string]any)[Network("imkerei")].(map[string]any)["internal"] = false
			})
		}, stdout: "Module imkerei refreshed; it is running.", want: "new", seq: []string{"down", "up"}},
		{name: "postgres keeps its db image", pg: true, old: func(t *testing.T, raw []byte) []byte {
			return withoutHardening(t, bytes.Replace(raw, []byte(PostgresImage), []byte(olderPG), 1))
		}, stdout: "Module imkerei refreshed; it is running.", seq: []string{"up"}, check: func(t *testing.T, f composeFile) {
			if f.Services[dbService].Image != olderPG || f.Services["imkerei"].PidsLimit != 256 || len(f.Services[dbService].SecurityOpt) == 0 {
				t.Errorf("db %+v, module pids_limit %d", f.Services[dbService], f.Services["imkerei"].PidsLimit)
			}
		}},
		{name: "inputs unreadable", pg: true, old: func(t *testing.T, raw []byte) []byte {
			return editCompose(t, withoutHardening(t, raw), func(f map[string]any) { delete(f, "configs") })
		}, code: 1, want: "old"},
		{name: "docker unavailable", old: withoutHardening, prepare: func(d *fakeDocker) { d.psErr = errors.New("docker: cannot connect") }, code: 1, want: "old"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir, d := installed(t)
			if tc.pg {
				dir, d = installedPG(t)
			}
			file := composePath(dir, "imkerei")
			installedFile := readFile(t, file)
			if !tc.pg {
				st, err := readState(moduleDir(dir, "imkerei"))
				if err != nil {
					t.Fatal(err)
				}
				// What install writes is what Compose returns for these inputs.
				want, err := Compose(parseManifest(t, imkerei(t)), st.Image, DBFiles{}, nil, nil)
				if err != nil || !bytes.Equal(want, installedFile) {
					t.Fatalf("install wrote another file than Compose: %v", err)
				}
			}
			old := installedFile
			if tc.old != nil {
				old = tc.old(t, installedFile)
				writeCompose(t, file, old)
			}
			d.seq = nil
			if tc.prepare != nil {
				tc.prepare(d)
			}
			r := runMain(t, d, "compose", "refresh", "imkerei", "--dir", dir)
			if r.code != tc.code || !strings.Contains(r.stdout, tc.stdout) {
				t.Fatalf("exit %d, want %d\nstdout: %s\nstderr: %s", r.code, tc.code, r.stdout, r.stderr)
			}
			got := readFile(t, file)
			switch tc.want {
			case "new":
				if !bytes.Equal(got, installedFile) {
					t.Errorf("compose.json is not the one install writes:\n%s", got)
				}
			case "old":
				if !bytes.Equal(got, old) {
					t.Errorf("compose.json changed:\n%s", got)
				}
			}
			if !slices.Equal(d.seq, tc.seq) {
				t.Errorf("docker calls %q, want %q", d.seq, tc.seq)
			}
			if tc.check != nil {
				var f composeFile
				if err := json.Unmarshal(got, &f); err != nil {
					t.Fatal(err)
				}
				tc.check(t, f)
			}
			if tc.name == "inputs unreadable" && !strings.Contains(r.stderr, "code="+codeHardeningNotRefreshed) {
				t.Errorf("no log with code %s:\n%s", codeHardeningNotRefreshed, r.stderr)
			}
			for _, l := range logLines(r.stderr) {
				if strings.Contains(l, dir) || strings.Contains(l, "err=") {
					t.Errorf("log line with a path or an error text: %s", l)
				}
			}
			assertNoLock(t, dir)
		})
	}
}

// A refreshed module that does not start gets its previous file back and
// starts with it again.
func TestComposeRefreshRollsBack(t *testing.T) {
	dir, d := installed(t)
	file := composePath(dir, "imkerei")
	old := withoutHardening(t, readFile(t, file))
	writeCompose(t, file, old)
	d.seq = nil
	var upWith [][]byte
	d.afterUp = func() {
		data, _ := os.ReadFile(file)
		upWith = append(upWith, data)
		// The refreshed file does not start, the previous one does.
		if len(upWith) == 1 {
			d.psState = "restarting"
		} else {
			d.psState = "running"
		}
	}
	r := runMain(t, d, "compose", "refresh", "imkerei", "--dir", dir)
	if r.code != 1 || !strings.Contains(r.stdout, "Module imkerei kept the previous settings; it is running.") ||
		!strings.Contains(r.stderr, "did not start with the refreshed settings") {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", r.code, r.stdout, r.stderr)
	}
	if got := readFile(t, file); !bytes.Equal(got, old) {
		t.Fatalf("previous compose.json not back:\n%s", got)
	}
	if len(upWith) != 2 || bytes.Equal(upWith[0], old) || !bytes.Equal(upWith[1], old) {
		t.Fatalf("compose up with %d files, the second the previous one: %v", len(upWith), len(upWith) == 2 && bytes.Equal(upWith[1], old))
	}
	if !slices.Equal(d.seq, []string{"up", "up"}) {
		t.Fatalf("docker calls %q", d.seq)
	}
	assertNoLock(t, dir)
}

func TestComposeRefreshUpdating(t *testing.T) {
	for _, tc := range []struct {
		name, phase, hint string
	}{
		{"interrupted update", "", "vos-supervisor update imkerei --rollback"},
		{"restore pending", phaseRestorePending, "vos-supervisor backup restore"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, d := installed(t)
			file := composePath(dir, "imkerei")
			old := withoutHardening(t, readFile(t, file))
			writeCompose(t, file, old)
			if err := writeUpdateMarker(dir, updateMarker{ID: "imkerei", From: "2026.10.0", To: newVersion, Phase: tc.phase, StartedAt: time.Now()}); err != nil {
				t.Fatal(err)
			}
			d.seq = nil
			r := runMain(t, d, "compose", "refresh", "imkerei", "--dir", dir)
			if r.code != 2 || !strings.Contains(r.stderr, tc.hint) {
				t.Fatalf("exit %d\n%s", r.code, r.stderr)
			}
			if !bytes.Equal(readFile(t, file), old) || len(d.seq) > 0 {
				t.Fatalf("changed: %q", d.seq)
			}
			assertNoLock(t, dir)
		})
	}
}

// --all goes on after a module it refuses or fails and ends with exit 1.
func TestComposeRefreshAll(t *testing.T) {
	dir, d := installed(t)
	d.image.RepoDigests = append(d.image.RepoDigests, "codeberg.org/oerm/vereinos-kasse@"+testDigest)
	if r := runMain(t, d, "install", "--manifest", writeManifest(t, withID(t, "kasse")), "--dir", dir); r.code != 0 {
		t.Fatalf("install kasse: %d %s", r.code, r.stderr)
	}
	// A directory without state.json is not an installed module.
	if err := os.Mkdir(moduleDir(dir, "leftover"), 0o700); err != nil {
		t.Fatal(err)
	}
	kasse := composePath(dir, "kasse")
	want := readFile(t, kasse)
	writeCompose(t, kasse, withoutHardening(t, want))
	imkereiFile := composePath(dir, "imkerei")
	imkereiOld := withoutHardening(t, readFile(t, imkereiFile))
	writeCompose(t, imkereiFile, imkereiOld)

	t.Run("all refreshed", func(t *testing.T) {
		d.seq = nil
		r := runMain(t, d, "compose", "refresh", "--all", "--dir", dir)
		if r.code != 0 || !strings.Contains(r.stdout, "Module imkerei refreshed; it is running.") || !strings.Contains(r.stdout, "Module kasse refreshed; it is running.") {
			t.Fatalf("exit %d\nstdout: %s\nstderr: %s", r.code, r.stdout, r.stderr)
		}
		if !bytes.Equal(readFile(t, kasse), want) || !slices.Equal(d.seq, []string{"up", "up"}) {
			t.Fatalf("kasse not refreshed, calls %q", d.seq)
		}
	})
	t.Run("one amid an update", func(t *testing.T) {
		writeCompose(t, imkereiFile, imkereiOld)
		writeCompose(t, kasse, withoutHardening(t, want))
		if err := writeUpdateMarker(dir, updateMarker{ID: "imkerei", From: "2026.10.0", To: newVersion, StartedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
		d.seq = nil
		r := runMain(t, d, "compose", "refresh", "--all", "--dir", dir)
		if r.code != 1 || !strings.Contains(r.stdout, "Module kasse refreshed; it is running.") ||
			!strings.Contains(r.stderr, "update imkerei --rollback") || !strings.Contains(r.stderr, "not refreshed: imkerei") {
			t.Fatalf("exit %d\nstdout: %s\nstderr: %s", r.code, r.stdout, r.stderr)
		}
		if !bytes.Equal(readFile(t, imkereiFile), imkereiOld) || !bytes.Equal(readFile(t, kasse), want) {
			t.Fatal("wrong module refreshed")
		}
		assertNoLock(t, dir)
	})
	t.Run("nothing installed", func(t *testing.T) {
		r := runMain(t, newFake(), "compose", "refresh", "--all", "--dir", privateDir(t))
		if r.code != 0 || !strings.Contains(r.stdout, "No modules installed") {
			t.Fatalf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
		}
	})
}

func TestComposeRefreshUsage(t *testing.T) {
	dir, d := installed(t)
	for _, args := range [][]string{
		{"compose"},
		{"compose", "up"},
		{"compose", "refresh"},
		{"compose", "refresh", "imkerei", "--all"},
		{"compose", "refresh", "imkerei", "kasse"},
		{"compose", "refresh", "Imkerei"},
		{"compose", "refresh", "kasse"},
	} {
		if r := runMain(t, d, append(args, "--dir", dir)...); r.code != 2 {
			t.Errorf("%q: exit %d\n%s", args, r.code, r.stderr)
		}
	}
	if r := runMain(t, d, "compose", "--help"); r.code != 0 || !strings.Contains(r.stderr, "vos-supervisor compose refresh <id>|--all") {
		t.Errorf("help: %d %s", r.code, r.stderr)
	}
}
