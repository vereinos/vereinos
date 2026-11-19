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

// checkFileOwner requires that the recipients file belongs to root or to
// euid: its owner could add a key and read every later backup.
func checkFileOwner(path string, info os.FileInfo, euid int) error {
	if st, ok := info.Sys().(*syscall.Stat_t); ok && st.Uid != 0 && int(st.Uid) != euid {
		return usagef("recipients file %s belongs to user %d, neither root nor the user %d this runs as: that user could add their own key and read every backup; run: sudo chown root %s", path, st.Uid, euid, path)
	}
	return nil
}

// writableModes reports whether mode bits tell who may change a file.
func writableModes() bool { return true }

// fileUID returns the owner's uid of a file.
func fileUID(info os.FileInfo) (int, bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return int(st.Uid), true
}
