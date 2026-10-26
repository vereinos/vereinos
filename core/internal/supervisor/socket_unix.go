//go:build unix

package supervisor

import (
	"net"
	"os"
	"syscall"
)

// checkSocketDir requires a real directory (no symlink) that belongs to the
// current user and that neither group nor others may write to, so nobody
// else can replace the socket in it.
func checkSocketDir(dir string) error {
	fi, err := os.Lstat(dir)
	if err != nil {
		return usagef("socket directory %s: %v; create it, e.g. install -d -m 0750 -g <group of vos-core> %s", dir, err, dir)
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return usagef("socket directory %s must be a directory, not a symlink or file", dir)
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && int(st.Uid) != os.Getuid() {
		return usagef("socket directory %s belongs to user %d, not to the current user %d", dir, st.Uid, os.Getuid())
	}
	if perm := fi.Mode().Perm(); perm&0o022 != 0 {
		return usagef("socket directory %s has mode %04o, others may replace the socket; run: chmod go-w %s", dir, perm, dir)
	}
	return nil
}

// listenPrivate listens on path with a umask that leaves the new socket
// unreachable for others until secureSocket has set its mode.
func listenPrivate(path string) (net.Listener, error) {
	old := syscall.Umask(0o177)
	defer syscall.Umask(old)
	return net.Listen("unix", path)
}

// secureSocket gives the socket mode 0660 and, with gid ≥ 0, that group.
func secureSocket(path string, gid int) error {
	if gid >= 0 {
		if err := os.Lchown(path, -1, gid); err != nil {
			return usagef("socket %s: cannot give it group %d: %v (is the supervisor user a member of it?)", path, gid, err)
		}
	}
	if err := os.Chmod(path, 0o660); err != nil {
		return usagef("socket %s: %v", path, err)
	}
	return nil
}
