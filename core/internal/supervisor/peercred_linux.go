//go:build linux

package supervisor

import (
	"net"
	"syscall"
)

// peerCheck says whether this system tells the credentials of a socket peer.
const peerCheck = true

// peerOf returns the credentials of the process at the other end of c,
// taken by the kernel when it connected (SO_PEERCRED).
func peerOf(c net.Conn) (peerCred, bool) {
	uc, ok := c.(*net.UnixConn)
	if !ok {
		return peerCred{}, false
	}
	raw, err := uc.SyscallConn()
	if err != nil {
		return peerCred{}, false
	}
	var cred *syscall.Ucred
	var cerr error
	if err := raw.Control(func(fd uintptr) {
		cred, cerr = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	}); err != nil || cerr != nil || cred == nil {
		return peerCred{}, false
	}
	return peerCred{UID: int(cred.Uid), GID: int(cred.Gid), PID: int(cred.Pid)}, true
}
