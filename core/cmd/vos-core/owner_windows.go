//go:build windows

package main

import "io/fs"

// fileOwner reports no owner on Windows: files have no Unix owner there.
func fileOwner(fs.FileInfo) (int, bool) { return 0, false }
