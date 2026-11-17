package supervisor

import (
	"errors"
	"slices"
	"testing"
)

func TestPullCode(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{errors.New("Error response from daemon: manifest for x:1 not found: manifest unknown: manifest unknown"), CodeImageNotFound},
		{errors.New("Error response from daemon: pull access denied for x, repository does not exist or may require 'docker login'"), CodeImageNotFound},
		{errors.New("name unknown"), CodeImageNotFound},
		{errors.New("MANIFEST UNKNOWN"), CodeImageNotFound},
		{errors.New("docker pull x:1: not found: manifest for x:1"), CodeImageNotFound},
		{errors.New("dial tcp: lookup ghcr.io: no such host"), CodePullFailed},
		{errors.New("net/http: TLS handshake timeout"), CodePullFailed},
		{errors.New("context deadline exceeded"), CodePullFailed},
		{errors.New("docker pull: open /run/docker.sock: not found"), CodePullFailed},
		{errors.New(""), CodePullFailed},
		{nil, CodePullFailed},
	} {
		if got := pullCode(tc.err); got != tc.want {
			t.Errorf("pullCode(%v) = %s, want %s", tc.err, got, tc.want)
		}
	}
}

func TestJobCodesList(t *testing.T) {
	for _, c := range []string{CodeImageNotFound, CodeNoRecipients, CodeRecipientsUnreadable} {
		if !slices.Contains(JobCodes, c) {
			t.Fatalf("JobCodes %v lack %s", JobCodes, c)
		}
	}
}
