//go:build unix

package backup

import (
	"os"
	"syscall"
)

func checkOwner(path string, info os.FileInfo, uid int) error {
	if st, ok := info.Sys().(*syscall.Stat_t); ok && int(st.Uid) != uid {
		return usagef("backup directory %s belongs to user %d, not to the user %d this runs as; run: sudo chown <service user> %s", path, st.Uid, uid, path)
	}
	if perm := info.Mode().Perm(); perm&0o077 != 0 {
		return usagef("backup directory %s has mode %04o, others may read the backups; run: chmod 700 %s", path, perm, path)
	}
	return nil
}

// writableModes reports whether mode bits tell who may change a file.
func writableModes() bool { return true }
