//go:build windows

package config

import "io/fs"

// checkFileOwner does nothing on Windows: files have no Unix owner, access is
// controlled by ACLs instead.
func checkFileOwner(fs.FileInfo) error { return nil }
