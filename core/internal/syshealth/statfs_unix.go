//go:build linux || darwin

package syshealth

import (
	"fmt"
	"syscall"
)

// Statfs reads the size of the file system that holds path. It needs no
// rights on path itself, only to reach it.
func Statfs(path string) (Usage, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return Usage{}, fmt.Errorf("syshealth: statfs: %w", err)
	}
	bs := uint64(st.Bsize)
	return Usage{Total: uint64(st.Blocks) * bs, Free: uint64(st.Bfree) * bs, Avail: uint64(st.Bavail) * bs}, nil
}
