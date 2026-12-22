package storetest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.db")
	for name, content := range map[string]string{path: "database", path + "-wal": ""} {
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if data, err := readClosed(path); err != nil || string(data) != "database" {
		t.Fatalf("empty WAL: %q %v", data, err)
	}
	if err := os.WriteFile(path+"-wal", []byte("frame"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readClosed(path); err == nil || !strings.Contains(err.Error(), "WAL") {
		t.Fatalf("WAL with content: %v", err)
	}
}

func TestMigrated(t *testing.T) {
	dir := t.TempDir()
	path := Migrated(t, filepath.Join(dir, "a.db"))
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 || fi.Size() == 0 {
		t.Fatalf("mode %v, %d bytes", fi.Mode().Perm(), fi.Size())
	}
	old := filepath.Join(dir, "old.db")
	if err := os.WriteFile(old, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(Migrated(t, old)); err != nil || string(data) != "old" {
		t.Fatalf("existing file changed: %q %v", data, err)
	}
}
