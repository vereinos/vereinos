//go:build !unix

package supervisor

import (
	"net"
	"os"
)

// checkSocketDir checks less outside Unix: Windows has no mode bits and
// ownership lives in ACLs; the directory and symlink check still applies.
func checkSocketDir(dir string) error {
	fi, err := os.Lstat(dir)
	if err != nil {
		return usagef("socket directory %s: %v", dir, err)
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return usagef("socket directory %s must be a directory, not a symlink or file", dir)
	}
	return nil
}

func listenPrivate(path string) (net.Listener, error) { return net.Listen("unix", path) }

// secureSocket cannot set a group outside Unix.
func secureSocket(path string, gid int) error {
	if gid >= 0 {
		return usagef("--socket-group is not supported on this system")
	}
	return nil
}

// checkIngressDir checks less outside Unix, like checkSocketDir.
func checkIngressDir(path string, fi os.FileInfo) error {
	if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return usagef("ingress directory %s must be a directory, not a symlink or file", path)
	}
	return nil
}

func checkOwnerOnly(string, os.FileInfo) error { return nil }

func listenRelay(path string) (net.Listener, error) { return net.Listen("unix", path) }

// pathGroup returns -1: outside Unix there is no group to compare.
func pathGroup(string) (int, error) { return -1, nil }
