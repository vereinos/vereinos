//go:build !windows

package config

import (
	"errors"
	"fmt"
	"io"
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
// the directory dir of the file must belong to root and must not be
// writable by group or others. Otherwise someone else could swap the file
// for a link and let root write elsewhere. The sticky bit is no exception.
func checkDirOwner(dir string, info fs.FileInfo, euid int) error {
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
		problems = append(problems, fmt.Sprintf("writable by group or others (mode %04o)", perm))
	}
	if len(problems) == 0 {
		return nil
	}
	q := shellQuote(dir)
	return fmt.Errorf("%s; as root, vos-core config only writes into a directory "+
		"that belongs to root and that nobody else may write to, fix: sudo chown root %s && sudo chmod go-w %s",
		strings.Join(problems, " and "), q, q)
}

// ownFreshDir reports whether the directory root holds open looks like the
// one makeDir just created: empty and owned by the effective user.
func ownFreshDir(root *os.Root) bool {
	d, err := root.Open(".")
	if err != nil {
		return false
	}
	defer d.Close()
	if _, err := d.ReadDir(1); err != io.EOF {
		return false
	}
	info, err := d.Stat()
	if err != nil {
		return false
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(st.Uid) == os.Geteuid()
}

// shellQuote returns s as one word for a POSIX shell: unchanged when it
// has only safe characters, else in single quotes.
func shellQuote(s string) string {
	const safe = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789/._-+=:,@%"
	if s != "" && strings.Trim(s, safe) == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// syncDir makes the rename durable; a failure only costs durability.
func syncDir(root *os.Root) {
	if d, err := root.Open("."); err == nil {
		_ = d.Sync()
		d.Close()
	}
}
