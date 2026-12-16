package offsite

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/backup"
	"github.com/vereinos/vereinos/core/internal/offsite/offsitetest"
)

var now = time.Date(2026, 11, 20, 5, 30, 0, 0, time.UTC)

func config(f *offsitetest.Server) Config {
	return Config{Type: TypeWebDAV, URL: f.URL(), User: f.User, Password: Secret(f.Password), KeepDays: 30}
}

func client(t *testing.T, f *offsitetest.Server) *Client {
	t.Helper()
	c, err := NewClient(config(f), ClientOptions{RootCAs: f.RootCAs()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return c
}

func discard() *slog.Logger { return slog.New(slog.DiscardHandler) }

// writeBackup puts a backup of kind at t into dir, with its checksum file
// unless noSum.
func writeBackup(t *testing.T, dir, kind string, at time.Time, noSum bool) string {
	t.Helper()
	name := backup.FileName(kind, at)
	if err := os.WriteFile(filepath.Join(dir, name), []byte("age-encrypted "+name), 0o600); err != nil {
		t.Fatal(err)
	}
	if !noSum {
		if err := os.WriteFile(filepath.Join(dir, name+backup.SumSuffix), []byte("abc  "+name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return name
}

func TestCheckURL(t *testing.T) {
	for _, tc := range []struct {
		url, want string
	}{
		{"https://dav.example.org/remote.php/dav/files/v/backups", "https://dav.example.org/remote.php/dav/files/v/backups/"},
		{"https://u123.your-storagebox.de:443/", "https://u123.your-storagebox.de:443/"},
		{"https://nas.local", "https://nas.local/"},
		{"https://dav.example.org/a%20b/", "https://dav.example.org/a%20b/"},
		{"http://dav.example.org/", ""},
		{"ftp://dav.example.org/", ""},
		{"https://user@dav.example.org/", ""},
		{"https://user:pw@dav.example.org/", ""},
		{"https://dav.example.org/?x=1", ""},
		{"https://dav.example.org/?", ""},
		{"https://dav.example.org/#frag", ""},
		{"https://dav.example.org/#", ""},
		{"https:///path", ""},
		{"https://dav.example.org/a b", ""},
		{"", ""},
		{"dav.example.org", ""},
	} {
		u, err := CheckURL(tc.url)
		switch {
		case tc.want == "" && err == nil:
			t.Errorf("%q: accepted as %s", tc.url, u)
		case tc.want != "" && (err != nil || u.String() != tc.want):
			t.Errorf("%q: %v %v, want %s", tc.url, u, err, tc.want)
		case err != nil && !errors.Is(err, ErrConfig):
			t.Errorf("%q: %v is no ErrConfig", tc.url, err)
		}
	}
}

func TestParseConfig(t *testing.T) {
	const pw = "Unique-Pa55word-4711"
	good := `{"type":"webdav","url":"https://dav.example.org/b/","user":"v","password":"` + pw + `","keep_days":30}`
	c, err := ParseConfig([]byte(good))
	if err != nil || c.Password != pw || c.KeepDays != 30 {
		t.Fatalf("%+v %v", c, err)
	}
	if s := fmt.Sprintf("%v %+v %#v %s", c, c, c, c.Password); strings.Contains(s, pw) {
		t.Errorf("printing the config shows the password: %s", s)
	}
	var buf bytes.Buffer
	slog.New(slog.NewTextHandler(&buf, nil)).Info("x", "cfg", c, "pw", c.Password)
	if strings.Contains(buf.String(), pw) {
		t.Errorf("slog shows the password: %s", buf.String())
	}
	for _, bad := range []string{
		``, `[]`, `{"type":"sftp","url":"https://a/","user":"v","password":"` + pw + `","keep_days":30}`,
		`{"type":"webdav","url":"http://a/","user":"v","password":"` + pw + `","keep_days":30}`,
		`{"type":"webdav","url":"https://a/","user":"","password":"` + pw + `","keep_days":30}`,
		`{"type":"webdav","url":"https://a/","user":"a:b","password":"` + pw + `","keep_days":30}`,
		`{"type":"webdav","url":"https://a/","user":"v","password":"","keep_days":30}`,
		`{"type":"webdav","url":"https://a/","user":"v","password":"` + pw + `","keep_days":0}`,
		`{"type":"webdav","url":"https://a/","user":"v","password":"` + pw + `","keep_days":3651}`,
		`{"type":"webdav","url":"https://a/","user":"v","password":"` + pw + `","keep_days":30,"x":1}`,
		good + good,
		`{"type":"webdav","url":"https://a/","user":"v","password":"` + pw + `\n","keep_days":30}`,
	} {
		_, err := ParseConfig([]byte(bad))
		if !errors.Is(err, ErrConfig) || CodeOf(err) != CodeConfigInvalid {
			t.Errorf("%s: %v", bad, err)
		}
		if err != nil && strings.Contains(err.Error(), pw) {
			t.Errorf("error shows the password: %v", err)
		}
	}
}

func TestReadConfigMissing(t *testing.T) {
	_, err := ReadConfig(filepath.Join(t.TempDir(), "missing"))
	if CodeOf(err) != CodeConfigInvalid {
		t.Errorf("%v", err)
	}
}

func TestWriteConfig(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "backup-offsite.json")
	c := Config{Type: TypeWebDAV, URL: "https://dav.example.org/b/", User: "v", Password: "pw-1", KeepDays: 30}
	if err := WriteConfig(p, c, false); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(p)
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(p); info.Mode().Perm() != 0o600 {
			t.Errorf("mode %v", info.Mode())
		}
	}
	c2 := c
	c2.Password = "pw-2"
	if err := WriteConfig(p, c2, false); !errors.Is(err, ErrConfigExists) {
		t.Fatalf("second write without replace: %v", err)
	}
	if after, _ := os.ReadFile(p); !bytes.Equal(before, after) {
		t.Error("the file changed without replace")
	}
	if err := WriteConfig(p, c2, true); err != nil {
		t.Fatal(err)
	}
	got, err := ReadConfig(p)
	if err != nil || got.Password != "pw-2" {
		t.Fatalf("%v %v", got.User, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("temporary files left: %v", entries)
	}
}

// Criterion 2: every complete backup of both folders goes up with its
// checksum file as .vos-upload, size check, MOVE; a second run sends
// nothing.
func TestPush(t *testing.T) {
	f := offsitetest.New(t)
	core, mods := t.TempDir(), t.TempDir()
	want := []string{
		writeBackup(t, core, "core", now.Add(-2*24*time.Hour), false),
		writeBackup(t, core, "core", now.Add(-24*time.Hour), false),
		writeBackup(t, mods, "module-imkerei", now.Add(-36*time.Hour), false),
	}
	c := client(t, f)
	res, err := Push(context.Background(), c, []string{core, mods}, 30, now, discard())
	if err != nil {
		t.Fatal(err)
	}
	if res.Uploaded != 3 || res.Deleted != 0 || res.Bytes == 0 {
		t.Errorf("result %+v", res)
	}
	var names []string
	for _, n := range want {
		names = append(names, n, n+backup.SumSuffix)
	}
	slices.Sort(names)
	if got := f.Names(); !slices.Equal(got, names) {
		t.Fatalf("target %v, want %v", got, names)
	}
	for _, n := range want {
		data, _ := os.ReadFile(filepath.Join(core, n))
		if data == nil {
			data, _ = os.ReadFile(filepath.Join(mods, n))
		}
		if got, _ := f.File(n); !bytes.Equal(got, data) {
			t.Errorf("%s: content differs", n)
		}
	}
	ops := f.TakeOps()
	// Oldest first: core -2d, module -36h, core -1d.
	order := []string{want[0], want[2], want[1]}
	var seq []string
	seq = append(seq, "PROPFIND ")
	for _, n := range order {
		for _, x := range []string{n, n + backup.SumSuffix} {
			seq = append(seq, "PUT "+x+UploadSuffix, "PROPFIND "+x+UploadSuffix, "MOVE "+x+UploadSuffix)
		}
	}
	if !slices.Equal(ops, seq) {
		t.Errorf("operations\n%q\nwant\n%q", ops, seq)
	}

	res, err = Push(context.Background(), c, []string{core, mods}, 30, now, discard())
	if err != nil || res.Uploaded != 0 {
		t.Fatalf("second run %+v %v", res, err)
	}
	// The second run only lists and compares the checksum files.
	seq = []string{"PROPFIND "}
	for _, n := range order {
		seq = append(seq, "GET "+n+backup.SumSuffix)
	}
	if ops := f.TakeOps(); !slices.Equal(ops, seq) {
		t.Errorf("second run did %q, want %q", ops, seq)
	}

	// A checksum file missing on the target goes up alone.
	f.Remove(want[1] + backup.SumSuffix)
	if _, err := Push(context.Background(), c, []string{core, mods}, 30, now, discard()); err != nil {
		t.Fatal(err)
	}
	if ops := f.TakeOps(); len(ops) != 6 || ops[3] != "PUT "+want[1]+backup.SumSuffix+UploadSuffix {
		t.Errorf("missing checksum file: %q", ops)
	}
}

// Criterion 3: never files without checksum file, .part files, symlinks,
// directories or other names.
func TestNeverUploaded(t *testing.T) {
	good := backup.FileName("core", now.Add(-time.Hour))
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, dir string)
	}{
		{"without checksum file", func(t *testing.T, dir string) { writeBackup(t, dir, "core", now.Add(-time.Hour), true) }},
		{"part file", func(t *testing.T, dir string) {
			_ = os.WriteFile(filepath.Join(dir, good+".part"), []byte("x"), 0o600)
			_ = os.WriteFile(filepath.Join(dir, good+".part"+backup.SumSuffix), []byte("x"), 0o600)
		}},
		{"other name", func(t *testing.T, dir string) {
			_ = os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o600)
			_ = os.WriteFile(filepath.Join(dir, "notes.txt"+backup.SumSuffix), []byte("x"), 0o600)
			_ = os.WriteFile(filepath.Join(dir, "vereinos-core-yesterday.tar.age"), []byte("x"), 0o600)
		}},
		{"directory", func(t *testing.T, dir string) {
			_ = os.Mkdir(filepath.Join(dir, good), 0o700)
			_ = os.WriteFile(filepath.Join(dir, good+backup.SumSuffix), []byte("x"), 0o600)
		}},
		{"symlink", func(t *testing.T, dir string) {
			other := t.TempDir()
			n := writeBackup(t, other, "core", now.Add(-time.Hour), false)
			if err := os.Symlink(filepath.Join(other, n), filepath.Join(dir, n)); err != nil {
				t.Skip("no symlinks:", err)
			}
			_ = os.WriteFile(filepath.Join(dir, n+backup.SumSuffix), []byte("x"), 0o600)
		}},
		{"checksum file is a symlink", func(t *testing.T, dir string) {
			n := writeBackup(t, dir, "core", now.Add(-time.Hour), true)
			if err := os.Symlink("/etc/hostname", filepath.Join(dir, n+backup.SumSuffix)); err != nil {
				t.Skip("no symlinks:", err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			tc.setup(t, dir)
			f := offsitetest.New(t)
			res, err := Push(context.Background(), client(t, f), []string{dir}, 30, now, discard())
			if err != nil || res.Uploaded != 0 || len(f.Names()) != 0 {
				t.Errorf("uploaded %v (%+v, %v)", f.Names(), res, err)
			}
		})
	}
}

// Criterion 4: an interrupted PUT leaves no file with the final name; the
// next run removes the .vos-upload and uploads again.
func TestInterruptedUpload(t *testing.T) {
	f := offsitetest.New(t)
	dir := t.TempDir()
	n := writeBackup(t, dir, "core", now.Add(-time.Hour), false)
	f.AbortPut = true
	c := client(t, f)
	_, err := Push(context.Background(), c, []string{dir}, 30, now, discard())
	if err == nil {
		t.Fatal("no error")
	}
	if got := f.Names(); !slices.Equal(got, []string{n + UploadSuffix}) {
		t.Fatalf("target %v", got)
	}
	// A foreign .vos-upload is not ours to remove.
	f.Put("notes.txt"+UploadSuffix, "x")
	f.TakeOps()
	if _, err := Push(context.Background(), c, []string{dir}, 30, now, discard()); err != nil {
		t.Fatal(err)
	}
	ops := f.TakeOps()
	if !slices.Contains(ops, "DELETE "+n+UploadSuffix) {
		t.Errorf("leftover not removed: %q", ops)
	}
	if got := f.Names(); !slices.Equal(got, []string{"notes.txt" + UploadSuffix, n, n + backup.SumSuffix}) {
		t.Errorf("target %v", got)
	}
}

// Criterion 5: the rotation removes per kind only own backups older than
// keep_days, keeps the 3 newest, never touches other files and does not
// run after a failure in the same run.
func TestRotation(t *testing.T) {
	seed := func(f *offsitetest.Server) (old []string, kept []string) {
		for i, age := range []int{40, 35, 31, 29, 2} {
			n := backup.FileName("core", now.Add(-time.Duration(age)*24*time.Hour))
			f.Put(n, "x")
			f.Put(n+backup.SumSuffix, "y")
			if i < 2 {
				old = append(old, n)
			} else {
				kept = append(kept, n)
			}
		}
		// Only 3 module backups, all old: they stay.
		for _, age := range []int{100, 90, 80} {
			n := backup.FileName("module-chat", now.Add(-time.Duration(age)*24*time.Hour))
			f.Put(n, "x")
			kept = append(kept, n)
		}
		f.Put("notes.txt", "x")
		f.Put("vereinos-core-20200101T000000Z.tar.age.bak", "x")
		return old, kept
	}

	t.Run("after success", func(t *testing.T) {
		f := offsitetest.New(t)
		old, kept := seed(f)
		dir := t.TempDir()
		fresh := writeBackup(t, dir, "core", now.Add(-time.Hour), false)
		// Locally older than keep_days and not among the newest: never sent.
		stale := writeBackup(t, dir, "core", now.Add(-50*24*time.Hour), false)
		res, err := Push(context.Background(), client(t, f), []string{dir}, 30, now, discard())
		if err != nil {
			t.Fatal(err)
		}
		// core: 40, 35 and 31 days go; 29, 2 and the new one stay.
		got := f.Names()
		for _, n := range old {
			if slices.Contains(got, n) || slices.Contains(got, n+backup.SumSuffix) {
				t.Errorf("%s not removed", n)
			}
		}
		for _, n := range append(kept[1:], fresh) {
			if !slices.Contains(got, n) {
				t.Errorf("%s removed", n)
			}
		}
		if slices.Contains(got, kept[0]) {
			t.Errorf("%s (31 days, not among the 3 newest) kept", kept[0])
		}
		if slices.Contains(got, stale) {
			t.Error("a backup older than keep_days was uploaded")
		}
		for _, n := range []string{"notes.txt", "vereinos-core-20200101T000000Z.tar.age.bak"} {
			if !slices.Contains(got, n) {
				t.Errorf("foreign %s removed", n)
			}
		}
		if res.Deleted != 3 || res.Uploaded != 1 {
			t.Errorf("result %+v", res)
		}
	})

	t.Run("leftover checksum files", func(t *testing.T) {
		f := offsitetest.New(t)
		gone := backup.FileName("core", now.Add(-40*24*time.Hour))
		young := backup.FileName("core", now.Add(-24*time.Hour))
		f.Put(gone+backup.SumSuffix, "y")
		f.Put(young+backup.SumSuffix, "y")
		f.Put("notes.txt"+backup.SumSuffix, "y")
		var buf bytes.Buffer
		res, err := Push(context.Background(), client(t, f), []string{t.TempDir()}, 30, now, slog.New(slog.NewTextHandler(&buf, nil)))
		if err != nil {
			t.Fatal(err)
		}
		got := f.Names()
		want := []string{"notes.txt" + backup.SumSuffix}
		if !slices.Equal(got, want) {
			t.Errorf("target %v, want %v", got, want)
		}
		if res.Deleted != 2 || !strings.Contains(buf.String(), "count=2") {
			t.Errorf("result %+v, log %s", res, buf.String())
		}
	})

	t.Run("dated in the future", func(t *testing.T) {
		f := offsitetest.New(t)
		var real []string
		for _, age := range []int{40, 35, 31} {
			n := backup.FileName("core", now.Add(-time.Duration(age)*24*time.Hour))
			f.Put(n, "x")
			real = append(real, n)
		}
		// Names far ahead must not count as the 3 newest.
		for _, ahead := range []int{100, 200, 300} {
			f.Put(backup.FileName("core", now.Add(time.Duration(ahead)*24*time.Hour)), "junk")
		}
		dir := t.TempDir()
		local := writeBackup(t, dir, "core", now.Add(48*time.Hour), false)
		if _, err := Push(context.Background(), client(t, f), []string{dir}, 30, now, discard()); err != nil {
			t.Fatal(err)
		}
		got := f.Names()
		for _, n := range real {
			if !slices.Contains(got, n) {
				t.Errorf("%s removed: names in the future counted among the newest", n)
			}
		}
		if slices.Contains(got, local) {
			t.Error("a backup dated in the future was uploaded")
		}
	})

	t.Run("not after a failure", func(t *testing.T) {
		f := offsitetest.New(t)
		seed(f)
		before := f.Names()
		dir := t.TempDir()
		writeBackup(t, dir, "core", now.Add(-time.Hour), false)
		f.Fail[http.MethodPut] = http.StatusInsufficientStorage
		_, err := Push(context.Background(), client(t, f), []string{dir}, 30, now, discard())
		if CodeOf(err) != CodeQuota {
			t.Fatalf("err %v", err)
		}
		for _, op := range f.TakeOps() {
			if strings.HasPrefix(op, "DELETE ") && !strings.HasSuffix(op, UploadSuffix) {
				t.Errorf("rotation ran after a failure: %s", op)
			}
		}
		if got := f.Names(); !slices.Equal(got, before) {
			t.Errorf("target changed: %v", got)
		}
	})
}

// A name on the target is never replaced: a backup put locally under a
// name already sent, with another size, ends the run before any upload,
// and the copy off-site stays as it was.
func TestRemoteConflict(t *testing.T) {
	for _, tc := range []struct {
		name    string
		file    func(n string) string
		content func(old []byte) []byte
		ops     func(n string) []string
	}{
		{"archive", func(n string) string { return n }, func([]byte) []byte { return []byte("garbage of another size") },
			func(string) []string { return []string{"PROPFIND "} }},
		{"checksum file", func(n string) string { return n + backup.SumSuffix }, func([]byte) []byte { return []byte("garbage of another size") },
			func(string) []string { return []string{"PROPFIND "} }},
		// Same size, other content: only the GET of the checksum file.
		{"checksum file of the same size", func(n string) string { return n + backup.SumSuffix }, func(old []byte) []byte { return bytes.Repeat([]byte("f"), len(old)) },
			func(n string) []string { return []string{"PROPFIND ", "GET " + n + backup.SumSuffix} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := offsitetest.New(t)
			dir := t.TempDir()
			sent := writeBackup(t, dir, "core", now.Add(-2*24*time.Hour), false)
			c := client(t, f)
			if _, err := Push(context.Background(), c, []string{dir}, 30, now, discard()); err != nil {
				t.Fatal(err)
			}
			before := map[string][]byte{}
			for _, n := range f.Names() {
				before[n], _ = f.File(n)
			}
			changed := filepath.Join(dir, tc.file(sent))
			orig, err := os.ReadFile(changed)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(changed, tc.content(orig), 0o600); err != nil {
				t.Fatal(err)
			}
			writeBackup(t, dir, "core", now.Add(-time.Hour), false)
			f.TakeOps()
			res, err := Push(context.Background(), c, []string{dir}, 30, now, discard())
			if CodeOf(err) != CodeRemoteConflict || res.Uploaded != 0 {
				t.Fatalf("result %+v, err %v", res, err)
			}
			if ops, want := f.TakeOps(), tc.ops(sent); !slices.Equal(ops, want) {
				t.Errorf("operations %q, want %q", ops, want)
			}
			if got := f.Names(); len(got) != len(before) {
				t.Errorf("target %v", got)
			}
			for n, data := range before {
				if got, _ := f.File(n); !bytes.Equal(got, data) {
					t.Errorf("%s changed on the target", n)
				}
			}
		})
	}

	t.Run("get reads at most max", func(t *testing.T) {
		f := offsitetest.New(t)
		f.Put("small", "1234")
		c := client(t, f)
		if got, err := c.Get(context.Background(), "small", 4); err != nil || string(got) != "1234" {
			t.Fatalf("%q %v", got, err)
		}
		if _, err := c.Get(context.Background(), "small", 3); CodeOf(err) != CodeServer {
			t.Errorf("too long: %v", err)
		}
		if _, err := c.Get(context.Background(), "missing", 3); CodeOf(err) != CodeNotFound {
			t.Errorf("missing: %v", err)
		}
	})

	t.Run("move never replaces", func(t *testing.T) {
		f := offsitetest.New(t)
		f.Put("a", "original")
		f.Put("b", "other")
		if err := client(t, f).Move(context.Background(), "b", "a"); CodeOf(err) != CodeRemoteConflict {
			t.Fatalf("err %v", err)
		}
		if got, _ := f.File("a"); string(got) != "original" {
			t.Errorf("a is %q", got)
		}
	})
}

// Criterion 6: codes per failure; redirects are never followed and the
// password goes only to the configured origin.
func TestErrorCodes(t *testing.T) {
	for _, tc := range []struct {
		status int
		code   string
	}{
		{401, CodeAuth}, {403, CodeAuth}, {404, CodeNotFound}, {409, CodeNotFound}, {507, CodeQuota}, {413, CodeQuota},
		{500, CodeServer}, {502, CodeServer}, {503, CodeServer}, {301, CodeRedirect}, {302, CodeRedirect},
		{307, CodeRedirect}, {308, CodeRedirect}, {412, CodeRemoteConflict}, {400, CodeFailed}, {405, CodeFailed},
	} {
		t.Run(fmt.Sprint(tc.status), func(t *testing.T) {
			f := offsitetest.New(t)
			f.Fail["PROPFIND"] = tc.status
			err := client(t, f).CheckFolder(context.Background())
			if CodeOf(err) != tc.code {
				t.Errorf("code %q (%v), want %s", CodeOf(err), err, tc.code)
			}
		})
	}

	t.Run("redirect not followed", func(t *testing.T) {
		var leaked int
		other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			leaked++
			w.WriteHeader(http.StatusMultiStatus)
		}))
		defer other.Close()
		f := offsitetest.New(t)
		redirect := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, other.URL+"/dav/", http.StatusTemporaryRedirect)
		}))
		defer redirect.Close()
		cfg := config(f)
		cfg.URL = redirect.URL + "/dav/"
		pool := redirect.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
		pool.AddCert(other.Certificate())
		c, err := NewClient(cfg, ClientOptions{RootCAs: pool})
		if err != nil {
			t.Fatal(err)
		}
		if err := c.CheckFolder(context.Background()); CodeOf(err) != CodeRedirect {
			t.Errorf("%v", err)
		}
		if leaked != 0 {
			t.Error("the redirect was followed")
		}
	})

	t.Run("authorization only to the origin", func(t *testing.T) {
		f := offsitetest.New(t)
		c := client(t, f)
		for _, name := range []string{"", "a.tar.age", "../../x"} {
			req, err := c.newRequest(context.Background(), "PROPFIND", name, nil)
			if err != nil {
				t.Fatal(err)
			}
			if req.URL.Host != c.base.Host || req.URL.Scheme != "https" || req.Header.Get("Authorization") == "" {
				t.Errorf("%q: %s with authorization %v", name, req.URL.Redacted(), req.Header.Get("Authorization") != "")
			}
		}
	})

	t.Run("timeout", func(t *testing.T) {
		block := make(chan struct{})
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-block }))
		defer srv.Close()
		defer close(block)
		pool := srv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
		cfg := Config{Type: TypeWebDAV, URL: srv.URL + "/dav/", User: "v", Password: "p", KeepDays: 30}
		c, _ := NewClient(cfg, ClientOptions{RootCAs: pool, OpTimeout: 100 * time.Millisecond})
		if err := c.CheckFolder(context.Background()); CodeOf(err) != CodeTimeout {
			t.Errorf("%v", err)
		}
	})

	t.Run("stalled upload", func(t *testing.T) {
		// The target takes the connection but reads nothing: the send buffers fill up.
		block := make(chan struct{})
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-block }))
		defer srv.Close()
		defer close(block)
		pool := srv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
		cfg := Config{Type: TypeWebDAV, URL: srv.URL + "/dav/", User: "v", Password: "p", KeepDays: 30}
		c, _ := NewClient(cfg, ClientOptions{RootCAs: pool, StallTimeout: 200 * time.Millisecond})
		const size = 64 << 20
		if err := c.Put(context.Background(), "x", bytes.NewReader(make([]byte, size)), size); CodeOf(err) != CodeTimeout {
			t.Errorf("%v", err)
		}
	})

	t.Run("local read", func(t *testing.T) {
		f := offsitetest.New(t)
		c := client(t, f)
		pr, pw := io.Pipe()
		go func() { _, _ = pw.Write([]byte("abc")); pw.CloseWithError(errors.New("disk error")) }()
		if err := c.Put(context.Background(), "x", pr, 10); CodeOf(err) != CodeLocalRead {
			t.Errorf("%v", err)
		}
		if _, err := localBackups([]string{filepath.Join(t.TempDir(), "missing")}); CodeOf(err) != CodeLocalRead {
			t.Errorf("missing folder: %v", err)
		}
	})

	t.Run("tls", func(t *testing.T) {
		f := offsitetest.New(t)
		c, _ := NewClient(config(f), ClientOptions{})
		if err := c.CheckFolder(context.Background()); CodeOf(err) != CodeTLS {
			t.Errorf("%v", err)
		}
	})

	t.Run("unreachable", func(t *testing.T) {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := l.Addr().String()
		l.Close()
		c, _ := NewClient(Config{Type: TypeWebDAV, URL: "https://" + addr + "/", User: "v", Password: "p", KeepDays: 30}, ClientOptions{})
		if err := c.CheckFolder(context.Background()); CodeOf(err) != CodeUnreachable {
			t.Errorf("%v", err)
		}
	})

	t.Run("size mismatch", func(t *testing.T) {
		f := offsitetest.New(t)
		f.WrongSize = true
		dir := t.TempDir()
		n := writeBackup(t, dir, "core", now.Add(-time.Hour), false)
		_, err := Push(context.Background(), client(t, f), []string{dir}, 30, now, discard())
		if CodeOf(err) != CodeSizeMismatch {
			t.Errorf("%v", err)
		}
		if got := f.Names(); len(got) != 0 {
			t.Errorf("target %v after a size mismatch (%s)", got, n)
		}
	})

	t.Run("too large answer", func(t *testing.T) {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = io.WriteString(w, "<d:multistatus xmlns:d=\"DAV:\">")
			chunk := strings.Repeat("<d:response><d:href>/x</d:href></d:response>", 1000)
			for i := 0; i < 300; i++ {
				_, _ = io.WriteString(w, chunk)
			}
		}))
		defer srv.Close()
		pool := srv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
		c, _ := NewClient(Config{Type: TypeWebDAV, URL: srv.URL + "/", User: "v", Password: "p", KeepDays: 30}, ClientOptions{RootCAs: pool})
		if _, err := c.List(context.Background()); CodeOf(err) != CodeServer {
			t.Errorf("%v", err)
		}
	})

	t.Run("entities are not expanded", func(t *testing.T) {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = io.WriteString(w, `<?xml version="1.0"?><!DOCTYPE d [<!ENTITY x SYSTEM "file:///etc/passwd">]><d:multistatus xmlns:d="DAV:"><d:response><d:href>/&x;</d:href></d:response></d:multistatus>`)
		}))
		defer srv.Close()
		pool := srv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
		c, _ := NewClient(Config{Type: TypeWebDAV, URL: srv.URL + "/", User: "v", Password: "p", KeepDays: 30}, ClientOptions{RootCAs: pool})
		if _, err := c.List(context.Background()); CodeOf(err) != CodeServer {
			t.Errorf("%v", err)
		}
	})
}

// The password never appears in an error text, whatever fails.
func TestErrorsWithoutSecrets(t *testing.T) {
	f := offsitetest.New(t)
	for _, st := range []int{401, 404, 500, 301} {
		f.Fail["PROPFIND"] = st
		err := client(t, f).CheckFolder(context.Background())
		if err == nil || strings.Contains(err.Error(), f.Password) || strings.Contains(err.Error(), f.Srv.URL) || strings.Contains(err.Error(), f.User) {
			t.Errorf("%d: %v", st, err)
		}
	}
}

func TestChildName(t *testing.T) {
	c, _ := NewClient(Config{Type: TypeWebDAV, URL: "https://dav.example.org/remote.php/dav/files/v%20w/backups", User: "v", Password: "p", KeepDays: 30}, ClientOptions{})
	for href, want := range map[string]string{
		"/remote.php/dav/files/v%20w/backups/":                                 "",
		"/remote.php/dav/files/v%20w/backups":                                  "",
		"/remote.php/dav/files/v%20w/backups/a.tar.age":                        "a.tar.age",
		"https://dav.example.org/remote.php/dav/files/v%20w/backups/b%20c.txt": "b c.txt",
		"https://evil.example/remote.php/dav/files/v%20w/backups/x":            "",
		"/remote.php/dav/files/v%20w/backups/sub/x":                            "",
		"/remote.php/dav/files/v%20w/other/x":                                  "",
		"/remote.php/dav/files/v%20w/backups/../x":                             "",
	} {
		got, ok := c.childName(href)
		if got != want || ok != (want != "") {
			t.Errorf("%s: %q %v, want %q", href, got, ok, want)
		}
	}
}

// Criterion 7: the status keeps last_ok after a failure and holds no URL,
// user or path.
func TestStatus(t *testing.T) {
	dir := t.TempDir()
	ok := NewStatus(now, nil, 2, nil)
	if err := WriteStatus(dir, ok); err != nil {
		t.Fatal(err)
	}
	failed := NewStatus(now.Add(24*time.Hour), &Error{Op: "put", Code: CodeQuota, Status: 507}, 0, &ok)
	if err := WriteStatus(dir, failed); err != nil {
		t.Fatal(err)
	}
	got, have, err := ReadStatus(filepath.Join(dir, StatusFile))
	if err != nil || !have {
		t.Fatal(have, err)
	}
	if got.Result != ResultFailed || got.Code != CodeQuota || got.LastOK == nil || !got.LastOK.Equal(now) || !got.At.Equal(now.Add(24*time.Hour)) {
		t.Errorf("%+v", got)
	}
	data, _ := os.ReadFile(filepath.Join(dir, StatusFile))
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	keys := slices.Sorted(func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	})
	if !slices.Equal(keys, []string{"at", "code", "last_ok", "result", "uploaded"}) {
		t.Errorf("keys %v", keys)
	}
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(filepath.Join(dir, StatusFile)); info.Mode().Perm() != 0o644 {
			t.Errorf("mode %v", info.Mode())
		}
	}
	if s := NewStatus(now, errors.New("x"), 0, nil); s.Code != CodeFailed || s.LastOK != nil {
		t.Errorf("%+v", s)
	}
	if _, have, err := ReadStatus(filepath.Join(dir, "missing.json")); have || err != nil {
		t.Errorf("missing: %v %v", have, err)
	}
	_ = os.WriteFile(filepath.Join(dir, "bad.json"), []byte(`{"at":"2026-01-01T00:00:00Z","result":"ok"}`), 0o644)
	if _, _, err := ReadStatus(filepath.Join(dir, "bad.json")); err == nil {
		t.Error("an ok status without last_ok was read")
	}
}

func TestConfigured(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "c.json")
	if Configured(p) {
		t.Error("missing file configured")
	}
	_ = os.WriteFile(p, nil, 0o600)
	if !Configured(p) {
		t.Error("file not configured")
	}
	if Configured(dir) {
		t.Error("directory configured")
	}
}
