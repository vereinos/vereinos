//go:build !windows

package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"syscall"
)

// checkFileOwner rejects files owned by anyone but root or the effective user.
func checkFileOwner(info fs.FileInfo) error {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return errors.New("cannot determine the file owner")
	}
	return checkOwner(int(st.Uid), geteuid())
}

// keepOwner gives the new file f the owner and group of the old file.
func keepOwner(f *os.File, old fs.FileInfo) error {
	st, ok := old.Sys().(*syscall.Stat_t)
	if !ok {
		return errors.New("cannot determine the file owner")
	}
	if cur, err := f.Stat(); err == nil {
		if c, ok := cur.Sys().(*syscall.Stat_t); ok && c.Uid == st.Uid && c.Gid == st.Gid {
			return nil
		}
	}
	if err := f.Chown(int(st.Uid), int(st.Gid)); err != nil {
		return fmt.Errorf("cannot keep the owner (uid %d, gid %d): %w", st.Uid, st.Gid, unwrapPath(err))
	}
	return nil
}

// checkDirOwner applies only when vos-core config runs as root (euid 0):
// the directory of the file must belong to root and must not be writable by
// group or others. Otherwise someone else could swap the file for a link
// and let root write elsewhere. The sticky bit is no exception.
func checkDirOwner(info fs.FileInfo, euid int) error {
	if euid != 0 {
		return nil
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return errors.New("cannot determine the directory owner")
	}
	perm := info.Mode().Perm()
	var problems []string
	if st.Uid != 0 {
		problems = append(problems, fmt.Sprintf("owned by uid %d, not root", st.Uid))
	}
	if perm&0o022 != 0 {
		problems = append(problems, "writable by group or others")
	}
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("%s (uid %d, mode %04o); as root, vos-core config only writes into a directory "+
		"that belongs to root and that nobody else may write to, fix with chown root and chmod go-w on the directory",
		strings.Join(problems, " and "), st.Uid, perm)
}

// syncDir makes the rename durable; a failure only costs durability.
func syncDir(root *os.Root) {
	if d, err := root.Open("."); err == nil {
		_ = d.Sync()
		d.Close()
	}
}
