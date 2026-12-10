package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// The data directory of the core belongs to vereinos: below it, every
// directory is opened with O_NOFOLLOW relative to the one before
// (openat), so a symbolic link the core put there never leads root
// elsewhere.

// openDirBelow opens base and then each of parts as a directory, none of
// them a symbolic link.
func openDirBelow(base string, parts ...string) (int, error) {
	fd, err := syscall.Open(base, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return -1, &os.PathError{Op: "open", Path: base, Err: err}
	}
	path := base
	for _, p := range parts {
		path = filepath.Join(path, p)
		next, err := syscall.Openat(fd, p, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
		_ = syscall.Close(fd)
		if err != nil {
			return -1, &os.PathError{Op: "open", Path: path, Err: err}
		}
		fd = next
	}
	return fd, nil
}

// dirBelow reports whether base/parts… is a directory, neither it nor a
// directory on the way a symbolic link.
func dirBelow(base string, parts ...string) error {
	fd, err := openDirBelow(base, parts...)
	if err != nil {
		return err
	}
	return syscall.Close(fd)
}

// openBelow opens the file base/parts… for reading; neither it nor a
// directory below base may be a symbolic link. O_NONBLOCK keeps a FIFO
// from blocking until the caller sees that it is no regular file.
func openBelow(base string, parts ...string) (*os.File, error) {
	if len(parts) == 0 {
		return nil, errors.New("openBelow: no file")
	}
	dir, err := openDirBelow(base, parts[:len(parts)-1]...)
	if err != nil {
		return nil, err
	}
	defer syscall.Close(dir)
	name := parts[len(parts)-1]
	path := filepath.Join(append([]string{base}, parts...)...)
	fd, err := syscall.Openat(dir, name, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(fd), path), nil
}

// removeBelow removes the file base/parts…; a missing one is no error.
// A directory the core put there instead goes with all it holds: else
// the path unit would start the service again and again.
func removeBelow(base string, parts ...string) error {
	dir, err := openDirBelow(base, parts[:len(parts)-1]...)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer syscall.Close(dir)
	path := filepath.Join(append([]string{base}, parts...)...)
	err = syscall.Unlinkat(dir, parts[len(parts)-1])
	if errors.Is(err, syscall.EISDIR) {
		// os.Root never leaves base, whatever links lie below it.
		root, rerr := os.OpenRoot(base)
		if rerr != nil {
			return rerr
		}
		defer root.Close()
		err = root.RemoveAll(filepath.Join(parts...))
	}
	if err != nil && !errors.Is(err, syscall.ENOENT) {
		return &os.PathError{Op: "remove", Path: path, Err: err}
	}
	return nil
}

// errLocked means another vos-upgrade holds the lock.
var errLocked = errors.New("another vos-upgrade is running")

// lockFile takes an exclusive lock (flock) on path without waiting.
func lockFile(path string) (func(), error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errLocked
		}
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	return func() { _ = f.Close() }, nil
}

// freeSpace returns the bytes an unprivileged user may still write on the
// file system of dir (root keeps the reserved blocks for itself) and the
// device of dir, to tell whether two directories share a file system.
func freeSpace(dir string) (uint64, uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, 0, fmt.Errorf("free space of %s: %w", dir, err)
	}
	var fi syscall.Stat_t
	if err := syscall.Stat(dir, &fi); err != nil {
		return 0, 0, fmt.Errorf("free space of %s: %w", dir, err)
	}
	return st.Bavail * uint64(st.Bsize), uint64(fi.Dev), nil
}
