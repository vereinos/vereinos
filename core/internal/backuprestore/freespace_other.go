//go:build !unix

package backuprestore

import "math"

// freeSpace is unknown off Unix (development on Windows): no limit.
func freeSpace(string) (uint64, error) { return math.MaxUint64, nil }
