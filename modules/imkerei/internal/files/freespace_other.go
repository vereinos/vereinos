//go:build !(linux || darwin || freebsd)

package files

// FreeBytes cannot tell the free space here (development on Windows);
// the module image runs on Linux.
func (d *Dir) FreeBytes() (free uint64, ok bool, err error) { return 0, false, nil }
