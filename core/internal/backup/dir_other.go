//go:build !unix

package backup

import "os"

// checkOwner checks nothing more outside Unix: Windows has no mode bits and
// keeps ownership in ACLs; the directory and symlink check still applies.
func checkOwner(string, os.FileInfo, int) error { return nil }

func checkFileOwner(string, os.FileInfo, int) error { return nil }

func writableModes() bool { return false }
