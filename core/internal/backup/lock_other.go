//go:build !unix

package backup

import (
	"fmt"
	"os"
)

// LockSupported reports whether TryLock really locks on this system.
const LockSupported = false

// TryLock only creates path here: there is no flock. Callers tell the user
// to make sure vos-core is stopped.
func TryLock(path string) (unlock func() error, err error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	return f.Close, nil
}
