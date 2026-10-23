//go:build unix

package supervisor

import (
	"os"
	"syscall"
)

// checkOwner requires that the directory belongs to uid and grants nothing
// to group or others.
func checkOwner(path string, fi os.FileInfo, uid int) error {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && int(st.Uid) != uid {
		return usagef("state directory %s belongs to user %d, not to the current user %d", path, st.Uid, uid)
	}
	if perm := fi.Mode().Perm(); perm&0o077 != 0 {
		return usagef("state directory %s has mode %04o, others may change it; run: chmod 700 %s", path, perm, path)
	}
	return nil
}
