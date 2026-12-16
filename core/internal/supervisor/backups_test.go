package supervisor

import (
	"encoding/json"
	"fmt"
	"log/slog"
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
)

// backupsAPI returns serve's router with only the backups of dir, and the
// log it writes.
func backupsAPI(dir string) (*serveAPI, *lockedBuffer) {
	var logs lockedBuffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	return &serveAPI{backups: &backupsHandler{dir: dir, log: log}, log: log}, &logs
}

func getBackups(t *testing.T, api *serveAPI, method, host string) (int, []byte) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, "http://supervisor"+BackupsPath, nil)
	req.Host = host
	api.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func writeFile(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestServeBackups(t *testing.T) {
	t1 := time.Date(2026, 11, 8, 3, 15, 0, 0, time.UTC)
	t2 := t1.Add(24 * time.Hour)
	t3 := t2.Add(24 * time.Hour)
	imkerei := func(at time.Time) string { return backup.FileName(backup.ModuleKind("imkerei"), at) }
	chat := backup.FileName(backup.ModuleKind("chat"), t2)

	cases := []struct {
		name  string
		setup func(t *testing.T, dir string)
		want  []BackupInfo
	}{
		{"two modules, newest first", func(t *testing.T, dir string) {
			writeFile(t, filepath.Join(dir, imkerei(t1)), 10)
			writeFile(t, filepath.Join(dir, chat), 20)
			writeFile(t, filepath.Join(dir, imkerei(t3)), 30)
		}, []BackupInfo{
			{"imkerei", imkerei(t3), 30, t3, false},
			{"chat", chat, 20, t2, false},
			{"imkerei", imkerei(t1), 10, t1, false},
		}},
		{"only valid names of regular files", func(t *testing.T, dir string) {
			writeFile(t, filepath.Join(dir, imkerei(t1)), 1)
			writeFile(t, filepath.Join(dir, imkerei(t2)+".part"), 1)
			writeFile(t, filepath.Join(dir, imkerei(t1)+backup.SumSuffix), 1)
			writeFile(t, filepath.Join(dir, "notes.txt"), 1)
			writeFile(t, filepath.Join(dir, backup.FileName(backup.KindCore, t3)), 1)
			writeFile(t, filepath.Join(dir, "vereinos-module-Bad_ID-20261110T031500Z.tar.age"), 1)
			writeFile(t, filepath.Join(dir, "vereinos-module--20261110T031500Z.tar.age"), 1)
			if err := os.Mkdir(filepath.Join(dir, backup.FileName(backup.ModuleKind("ordner"), t3)), 0o700); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(t.TempDir(), "elsewhere")
			writeFile(t, target, 5)
			if err := os.Symlink(target, filepath.Join(dir, backup.FileName(backup.ModuleKind("link"), t3))); err != nil {
				t.Skipf("no symlinks here: %v", err)
			}
		}, []BackupInfo{{"imkerei", imkerei(t1), 1, t1, true}}},
		{"empty directory", func(*testing.T, string) {}, []BackupInfo{}},
		{"no directory", func(t *testing.T, dir string) {
			if err := os.Remove(dir); err != nil {
				t.Fatal(err)
			}
		}, []BackupInfo{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "modules")
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			c.setup(t, dir)
			api, _ := backupsAPI(dir)
			code, body := getBackups(t, api, http.MethodGet, Host)
			if code != http.StatusOK {
				t.Fatalf("%d %s", code, body)
			}
			if strings.Contains(string(body), dir) || strings.Contains(string(body), "path") {
				t.Errorf("the answer names a path: %s", body)
			}
			var out struct {
				Backups []BackupInfo `json:"backups"`
			}
			if err := json.Unmarshal(body, &out); err != nil || out.Backups == nil {
				t.Fatalf("%s: %v", body, err)
			}
			if !slices.Equal(out.Backups, c.want) {
				t.Errorf("got %+v\nwant %+v", out.Backups, c.want)
			}
		})
	}
}

// The run markers come with the backups: valid ones of modules only,
// sorted, without path or message.
func TestServeBackupsLastRuns(t *testing.T) {
	dir := t.TempDir()
	at := time.Date(2026, 11, 19, 3, 15, 0, 0, time.UTC)
	for kind, r := range map[string]backup.Run{
		backup.ModuleKind("imkerei"): backup.FailedRun(at, CodeNoRecipients),
		backup.ModuleKind("chat"):    backup.OKRun(at),
		backup.KindCore:              backup.OKRun(at),
	} {
		if err := backup.WriteRun(dir, kind, r); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(dir, backup.StatusDir, "module-bad.json"), 3)
	api, _ := backupsAPI(dir)
	code, body := getBackups(t, api, http.MethodGet, Host)
	if code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	var out struct {
		LastRuns []RunInfo `json:"last_runs"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	want := []RunInfo{{"chat", at, backup.RunOK, ""}, {"imkerei", at, backup.RunFailed, CodeNoRecipients}}
	if !slices.Equal(out.LastRuns, want) {
		t.Errorf("got %+v, want %+v", out.LastRuns, want)
	}
	if strings.Contains(string(body), dir) {
		t.Errorf("the answer names a path: %s", body)
	}
}

func TestServeBackupsAtMost200(t *testing.T) {
	dir := t.TempDir()
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range 250 {
		writeFile(t, filepath.Join(dir, backup.FileName(backup.ModuleKind(fmt.Sprintf("m%d", i%3)), start.Add(time.Duration(i)*time.Hour))), 0)
	}
	api, _ := backupsAPI(dir)
	code, body := getBackups(t, api, http.MethodGet, Host)
	var out struct{ Backups []BackupInfo }
	if err := json.Unmarshal(body, &out); code != http.StatusOK || err != nil {
		t.Fatalf("%d %s", code, body)
	}
	if len(out.Backups) != MaxBackups {
		t.Fatalf("%d entries, want %d", len(out.Backups), MaxBackups)
	}
	// The newest 200: hours 249 down to 50.
	if !out.Backups[0].CreatedAt.Equal(start.Add(249*time.Hour)) || !out.Backups[MaxBackups-1].CreatedAt.Equal(start.Add(50*time.Hour)) {
		t.Errorf("first %v, last %v", out.Backups[0].CreatedAt, out.Backups[MaxBackups-1].CreatedAt)
	}
}

func TestServeBackupsUnavailable(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T) string
	}{
		{"not readable", func(t *testing.T) string {
			if runtime.GOOS == "windows" || os.Geteuid() == 0 {
				t.Skip("needs file modes that bind the user")
			}
			dir := filepath.Join(t.TempDir(), "modules")
			if err := os.Mkdir(dir, 0o000); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
			return dir
		}},
		{"a file", func(t *testing.T) string {
			p := filepath.Join(t.TempDir(), "modules")
			writeFile(t, p, 1)
			return p
		}},
		{"a symlink", func(t *testing.T) string {
			p := filepath.Join(t.TempDir(), "modules")
			if err := os.Symlink(t.TempDir(), p); err != nil {
				t.Skipf("no symlinks here: %v", err)
			}
			return p
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := c.setup(t)
			api, logs := backupsAPI(dir)
			code, body := getBackups(t, api, http.MethodGet, Host)
			if code != http.StatusServiceUnavailable || errorCode(body) != "backups_unavailable" {
				t.Fatalf("%d %s", code, body)
			}
			if !strings.Contains(logs.String(), "reading the backup directory failed") || strings.Contains(logs.String(), dir) {
				t.Errorf("log: %s", logs.String())
			}
		})
	}
}

func TestServeBackupsRefuses(t *testing.T) {
	api, _ := backupsAPI(t.TempDir())
	cases := []struct {
		name, method, host string
		status             int
		code               string
	}{
		{"POST", http.MethodPost, Host, http.StatusMethodNotAllowed, "method_not_allowed"},
		{"DELETE", http.MethodDelete, Host, http.StatusMethodNotAllowed, "method_not_allowed"},
		{"wrong host", http.MethodGet, "localhost", http.StatusForbidden, "not_for_supervisor"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, body := getBackups(t, api, c.method, c.host)
			if code != c.status || errorCode(body) != c.code {
				t.Fatalf("%d %s", code, body)
			}
		})
	}
}

// serve reads the directory backup create uses without --out-dir.
func TestServeBackupsDirectory(t *testing.T) {
	dir, d := installed(t)
	out := t.TempDir()
	at := time.Date(2026, 11, 10, 3, 15, 0, 0, time.UTC)
	writeFile(t, filepath.Join(out, backup.FileName(backup.ModuleKind("imkerei"), at)), 42)
	s := startServeEnv(t, d, dir, Env{Now: time.Now, Getenv: func(k string) string {
		if k == "VOS_BACKUP_DIR" {
			return out
		}
		return ""
	}})
	code, _, body := s.do(t, http.MethodGet, BackupsPath)
	var got struct{ Backups []BackupInfo }
	if err := json.Unmarshal(body, &got); code != http.StatusOK || err != nil {
		t.Fatalf("%d %s", code, body)
	}
	if len(got.Backups) != 1 || got.Backups[0].Module != "imkerei" || got.Backups[0].Size != 42 || !got.Backups[0].CreatedAt.Equal(at) {
		t.Fatalf("%+v", got.Backups)
	}
}

// errorCode is the code of an error answer; here, not in the unix-only
// terminal tests, because the backup tests also run on Windows.
func errorCode(body []byte) string {
	var e struct{ Error string }
	_ = json.Unmarshal(body, &e)
	return e.Error
}
