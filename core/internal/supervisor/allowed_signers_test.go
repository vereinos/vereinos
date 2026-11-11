package supervisor

import (
	"bytes"
	"slices"
	"testing"

	"golang.org/x/crypto/ssh"
)

// The package's allowed_signers has exactly one key, for releases and
// catalogs.
func TestPackageAllowedSigners(t *testing.T) {
	data := readFixture(t, "../../../packaging", "allowed_signers")
	signers, problems := parseAllowedSigners(data)
	if len(signers) != 1 || len(problems) != 0 {
		t.Fatalf("signers %d, problems %v", len(signers), problems)
	}
	s := signers[0]
	if !slices.Equal(s.principals, []string{catalogPrincipal}) || !slices.Equal(s.namespaces, []string{"vereinos-release", catalogNamespace}) {
		t.Fatalf("signer %+v", s)
	}
	// The fingerprint the header of the file names.
	if fp := ssh.FingerprintSHA256(s.key); !bytes.Contains(data, []byte("#   "+fp+"\n")) {
		t.Fatalf("fingerprint %s is not in the header", fp)
	}
}
