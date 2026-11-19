//go:build linux || darwin || freebsd

package files

import "syscall"

// FreeBytes returns the bytes left for the module in the volume; ok is
// false where the system cannot tell.
func (d *Dir) FreeBytes() (free uint64, ok bool, err error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(d.root, &st); err != nil {
		return 0, false, pathless("statfs", err)
	}
	return uint64(st.Bavail) * uint64(st.Bsize), true, nil
}
