//go:build windows

package config

import (
	"io/fs"
	"os"
)

// checkFileOwner does nothing on Windows: files have no Unix owner, access is
// controlled by ACLs instead.
func checkFileOwner(fs.FileInfo) error { return nil }

// keepOwner does nothing on Windows: the new file inherits the ACLs of the directory.
func keepOwner(*os.File, fs.FileInfo) error { return nil }

// syncDir does nothing on Windows: directories cannot be synced there.
func syncDir(*os.Root) {}

// checkDirOwner does nothing on Windows, like checkFileOwner.
func checkDirOwner(string, fs.FileInfo, int) error { return nil }

// ownFreshDir always allows the mode change on Windows, as before: there is
// no Unix owner to compare.
func ownFreshDir(*os.Root) bool { return true }
