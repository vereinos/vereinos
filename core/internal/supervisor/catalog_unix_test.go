//go:build unix

package supervisor

import (
	"os"
	"syscall"
	"testing"
)

// ownedBy is the FileInfo of a file as if it belonged to uid.
type ownedBy struct {
	os.FileInfo
	uid uint32
}

func (o ownedBy) Sys() any {
	st := *o.FileInfo.Sys().(*syscall.Stat_t)
	st.Uid = o.uid
	return &st
}

func TestCatalogOwnerProblem(t *testing.T) {
	dir := catalogDir(t, imkerei(t))
	path := addPin(t, dir, "imkerei", pinJSON("2026.10.0", testDigest))
	fi, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		uid  uint32
		want string
	}{
		{"root", 0, ""},
		{"own user", uint32(os.Getuid()), ""},
		{"foreign owner", uint32(os.Getuid()) + 4711, "foreign owner"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := catalogProblem(ownedBy{fi, tc.uid}, false); got != tc.want {
				t.Fatalf("problem %q, want %q", got, tc.want)
			}
		})
	}
	if got := catalogProblem(ownedBy{fi, 0}, true); got != "not a directory" {
		t.Fatalf("file as directory: %q", got)
	}
}
