package inbox

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
)

// A rename refused as on Windows while a delivery of the same content
// stores the file at the same time: commit looks again a few times and
// only then reports the error.
func TestCommitRenameRefused(t *testing.T) {
	locked := errors.New("the file is being used by another process")
	content := pdf("Einladung")
	tests := []struct {
		name string
		// rename answers the n-th call (from 1); real moves the upload.
		rename    func(n int, final string, real func() error) error
		wantErr   bool
		wantCalls int
	}{
		{"moves at once", func(_ int, _ string, real func() error) error { return real() }, false, 1},
		{"refused twice, then the other delivery has stored the file", func(n int, final string, _ func() error) error {
			if n == 3 {
				if err := os.WriteFile(final, content, 0o400); err != nil {
					return err
				}
			}
			return locked
		}, false, 3},
		{"refused twice, then moves", func(n int, _ string, real func() error) error {
			if n < 3 {
				return locked
			}
			return real()
		}, false, 3},
		{"refused every time", func(int, string, func() error) error { return locked }, true, len(renameWaits) + 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			u, err := e.s.receive(bytes.NewReader(content))
			if err != nil {
				t.Fatal(err)
			}
			tmp := u.tmp
			calls := 0
			e.s.rename = func(oldpath, newpath string) error {
				calls++
				return tt.rename(calls, newpath, func() error { return os.Rename(oldpath, newpath) })
			}
			err = e.s.commit(&u)
			if calls != tt.wantCalls {
				t.Errorf("rename called %d times, want %d", calls, tt.wantCalls)
			}
			if tt.wantErr {
				if !errors.Is(err, locked) {
					t.Fatalf("commit = %v, want the rename error wrapped", err)
				}
				if !strings.Contains(e.logs.String(), "sha256="+u.sha) || strings.Contains(e.logs.String(), tmp) {
					t.Fatalf("log names more than the hash: %s", e.logs)
				}
				e.s.discard(u)
				return
			}
			if err != nil {
				t.Fatalf("commit: %v", err)
			}
			if u.tmp != "" {
				t.Fatalf("upload left: %s", u.tmp)
			}
			if _, err := os.Stat(tmp); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("temporary file still there: %v", err)
			}
			if files := e.files(); len(files) != 1 || files[0] != u.sha+".pdf" {
				t.Fatalf("files = %v", files)
			}
			f, err := e.s.openChecked(u.sha, u.size)
			if err != nil {
				t.Fatalf("stored file: %v", err)
			}
			_ = f.Close()
		})
	}
}
