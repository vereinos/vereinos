//go:build !unix

package supervisor

import "os"

// catalogOwnerProblem checks nothing outside Unix: Windows has no mode
// bits and ownership lives in ACLs; the symlink check still applies.
func catalogOwnerProblem(os.FileInfo) string { return "" }
