package backup

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestRunMarkers(t *testing.T) {
	dir := t.TempDir()
	at := time.Date(2026, 11, 19, 3, 15, 7, 900, time.UTC)
	if err := WriteRun(dir, KindCore, OKRun(at)); err != nil {
		t.Fatal(err)
	}
	if err := WriteRun(dir, ModuleKind("imkerei"), FailedRun(at, "no_recipients")); err != nil {
		t.Fatal(err)
	}
	// A second run replaces the first.
	if err := WriteRun(dir, KindCore, FailedRun(at.Add(time.Hour), "Not A Code")); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []struct{ kind, content string }{
		{"module-chat", `{"at":"2026-11-19T03:15:00Z","result":"ok","code":"x"}`},
		{"module-chat2", `{"at":"2026-11-19T03:15:00Z","result":"maybe","code":""}`},
		{"module-chat3", `{"at":"0001-01-01T00:00:00Z","result":"ok","code":""}`},
		{"module-chat4", `{"at":"2026-11-19T03:15:00Z","result":"ok","code":"","path":"/x"}`},
		{"module-Bad", `{"at":"2026-11-19T03:15:00Z","result":"ok","code":""}`},
	} {
		if err := os.WriteFile(filepath.Join(dir, StatusDir, bad.kind+".json"), []byte(bad.content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	runs, err := ReadRuns(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Run{
		KindCore:              {At: at.Add(time.Hour).Truncate(time.Second), Result: RunFailed, Code: CodeFailed},
		ModuleKind("imkerei"): {At: at.Truncate(time.Second), Result: RunFailed, Code: "no_recipients"},
	}
	if len(runs) != len(want) {
		t.Fatalf("runs %+v", runs)
	}
	for k, w := range want {
		if runs[k] != w {
			t.Errorf("%s: %+v, want %+v", k, runs[k], w)
		}
	}
	if runtime.GOOS != "windows" {
		for _, p := range []string{filepath.Join(dir, StatusDir), filepath.Join(dir, StatusDir, KindCore+".json")} {
			fi, err := os.Stat(p)
			if err != nil || fi.Mode().Perm()&0o077 != 0 {
				t.Errorf("%s: %v %v", p, fi, err)
			}
		}
	}
	if err := WriteRun(dir, "nonsense", OKRun(at)); err == nil {
		t.Error("invalid kind accepted")
	}
	if runs, err := ReadRuns(t.TempDir()); err != nil || len(runs) != 0 {
		t.Errorf("empty directory: %v %v", runs, err)
	}
}

func TestNewestComplete(t *testing.T) {
	dir := t.TempDir()
	t1 := time.Date(2026, 11, 17, 3, 0, 0, 0, time.UTC)
	t2 := t1.Add(24 * time.Hour)
	t3 := t2.Add(24 * time.Hour)
	touch := func(name string) {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	touch(FileName(KindCore, t1))
	touch(FileName(KindCore, t1) + SumSuffix)
	touch(FileName(KindCore, t2))
	touch(FileName(KindCore, t2) + SumSuffix)
	// Newest, but without checksum file: not complete.
	touch(FileName(KindCore, t3))
	touch(FileName(ModuleKind("chat"), t3))
	touch(FileName(ModuleKind("chat"), t3) + SumSuffix)
	at, ok, err := NewestComplete(dir, KindCore)
	if err != nil || !ok || !at.Equal(t2) {
		t.Fatalf("%v %v %v", at, ok, err)
	}
	if _, ok, err := NewestComplete(filepath.Join(dir, "missing"), KindCore); ok || err != nil {
		t.Fatalf("missing directory: %v %v", ok, err)
	}
}
