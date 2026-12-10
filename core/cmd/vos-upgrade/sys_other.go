//go:build !linux

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// vos-upgrade runs on Linux only. These stand-ins check for symbolic links
// in two steps, so its tests build and run elsewhere.

func openBelow(base string, parts ...string) (*os.File, error) {
	path := base
	for _, p := range parts {
		path = filepath.Join(path, p)
		fi, err := os.Lstat(path)
		if err != nil {
			return nil, err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("open %s: symbolic link", path)
		}
	}
	return os.Open(path)
}

func dirBelow(base string, parts ...string) error {
	path := base
	for _, p := range parts {
		path = filepath.Join(path, p)
		fi, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if !fi.IsDir() {
			return fmt.Errorf("open %s: no directory", path)
		}
	}
	return nil
}

func removeBelow(base string, parts ...string) error {
	err := os.RemoveAll(filepath.Join(append([]string{base}, parts...)...))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

var errLocked = errors.New("another vos-upgrade is running")

func lockFile(string) (func(), error) { return func() {}, nil }

func freeSpace(string) (uint64, uint64, error) {
	return 0, 0, errors.New("vos-upgrade runs on Linux only")
}
