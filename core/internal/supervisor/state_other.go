//go:build !unix

package supervisor

import "os"

// checkOwner checks nothing more outside Unix: Windows has no mode bits
// and ownership lives in ACLs; the directory and symlink check still applies.
func checkOwner(string, os.FileInfo, int) error { return nil }
