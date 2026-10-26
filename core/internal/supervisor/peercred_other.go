//go:build !linux

package supervisor

import "net"

// peerCheck says whether this system tells the credentials of a socket
// peer. Elsewhere it would need LOCAL_PEERCRED (macOS) through
// golang.org/x/sys; until then GET stays open and POST needs
// --allow-unverified-peer.
const peerCheck = false

func peerOf(net.Conn) (peerCred, bool) { return peerCred{}, false }
