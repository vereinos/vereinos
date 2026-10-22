//go:build !windows

package config

import (
	"errors"
	"io/fs"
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
