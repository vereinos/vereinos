//go:build unix

package supervisor

import (
	"os"
	"os/user"
	"strconv"
	"syscall"
	"testing"
	"time"
)

func TestServeSocketGroup(t *testing.T) {
	// By number always; by name where the own group has one.
	groups := []string{strconv.Itoa(os.Getgid())}
	if g, err := user.LookupGroupId(groups[0]); err == nil {
		groups = append(groups, g.Name)
	}
	for _, group := range groups {
		t.Run(group, func(t *testing.T) { serveWithGroup(t, group) })
	}
}

func serveWithGroup(t *testing.T, group string) {
	dir, d := installed(t)
	s := startServe(t, d, dir, time.Now, "--socket-group", group)
	fi, err := os.Lstat(s.socket)
	if err != nil {
		t.Fatal(err)
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); !ok || int(st.Gid) != os.Getgid() || fi.Mode().Perm() != 0o660 {
		t.Fatalf("socket %v, gid %v", fi.Mode(), fi.Sys())
	}
	if len(s.modules(t)) != 1 {
		t.Fatal("no module")
	}
}
