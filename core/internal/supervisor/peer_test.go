package supervisor

import (
	"testing"
)

func TestPeerAllowed(t *testing.T) {
	const own, group = 1001, 990
	for _, tc := range []struct {
		name      string
		peer      peerCred
		socketGID int
		want      bool
	}{
		{"own user", peerCred{UID: own, GID: 1001}, group, true},
		{"own user, no socket group", peerCred{UID: own, GID: 1001}, -1, true},
		{"core in the socket group", peerCred{UID: 2000, GID: group}, group, true},
		{"other user and group", peerCred{UID: 2000, GID: 2000}, group, false},
		{"other user, own group but not the socket group", peerCred{UID: 2000, GID: 1001}, group, false},
		{"other user, no socket group", peerCred{UID: 2000, GID: group}, -1, false},
		{"root is no exception", peerCred{UID: 0, GID: 0}, group, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := peerAllowed(tc.peer, own, tc.socketGID); got != tc.want {
				t.Fatalf("peerAllowed(%+v, %d, %d) = %v", tc.peer, own, tc.socketGID, got)
			}
		})
	}
}
