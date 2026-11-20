//go:build !unix

package offsite

import "io/fs"

// fileUID knows no owner outside Unix.
func fileUID(fs.FileInfo) (int, bool) { return 0, false }
