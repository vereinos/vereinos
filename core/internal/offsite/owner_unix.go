//go:build unix

package offsite

import (
	"io/fs"
	"syscall"
)

// fileUID returns the owner's uid of a file.
func fileUID(info fs.FileInfo) (int, bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return int(st.Uid), true
}
