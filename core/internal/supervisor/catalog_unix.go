//go:build unix

package supervisor

import (
	"os"
	"syscall"
)

// catalogOwnerProblem requires that fi belongs to root or the current
// user and that neither group nor others may write to it.
func catalogOwnerProblem(fi os.FileInfo) string {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && st.Uid != 0 && int(st.Uid) != os.Getuid() {
		return "foreign owner"
	}
	if fi.Mode().Perm()&0o022 != 0 {
		return "writable by group or others"
	}
	return ""
}
