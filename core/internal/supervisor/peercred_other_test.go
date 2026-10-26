//go:build !linux

package supervisor

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// Without SO_PEERCRED GET stays open, POST needs --allow-unverified-peer.
func TestServeUnverifiedPeer(t *testing.T) {
	dir, d := installed(t)
	s := startServe(t, d, dir, time.Now, "--catalog", catalogDir(t, imkerei(t)))
	if code, body := s.post(t, JobsPath, `{"action":"remove","module":"imkerei","purge":false}`); code != http.StatusForbidden || !strings.Contains(string(body), "peer_unverified") {
		t.Fatalf("POST: %d %s", code, body)
	}
	if code, _, _ := s.do(t, http.MethodGet, JobsPath); code != http.StatusOK {
		t.Fatalf("GET: %d", code)
	}
	s = startServe(t, d, dir, time.Now, "--catalog", catalogDir(t, imkerei(t)), "--allow-unverified-peer")
	j := s.startJob(t, `{"action":"remove","module":"imkerei","purge":false}`)
	if j, _ = s.waitJob(t, j.ID); j.State != JobSucceeded {
		t.Fatalf("job: %+v", j)
	}
}
