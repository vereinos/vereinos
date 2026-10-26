//go:build unix

package backup

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// LockSupported reports whether TryLock really locks on this system.
const LockSupported = true

// TryLock takes an exclusive lock (flock) on path, created with mode 0600
// if needed, without waiting. If another process holds it, the error wraps
// ErrLocked. The lock ends with unlock or with the process; the file stays.
func TryLock(path string) (unlock func() error, err error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, fmt.Errorf("%s: %w", path, ErrLocked)
		}
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	return f.Close, nil
}
