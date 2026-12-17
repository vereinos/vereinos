package supervisor

import (
	"bytes"
	"slices"
	"testing"

	"golang.org/x/crypto/ssh"

	"vereinos.org/vereinos/core/internal/sshsig"
)

// The package's allowed_signers has exactly two keys for releases and
// catalogs: the release key and the offline replacement key.
func TestPackageAllowedSigners(t *testing.T) {
	data := readFixture(t, "../../../packaging", "allowed_signers")
	signers, problems := sshsig.ParseAllowedSigners(data)
	if len(signers) != 2 || len(problems) != 0 {
		t.Fatalf("signers %d, problems %v", len(signers), problems)
	}
	labels := []string{"release key", "replacement key"}
	seen := map[string]bool{}
	for i, s := range signers {
		if !slices.Equal(s.Principals, []string{catalogPrincipal}) || !slices.Equal(s.Namespaces, []string{"vereinos-release", catalogNamespace}) {
			t.Fatalf("signer %d %+v", i, s)
		}
		fp := ssh.FingerprintSHA256(s.Key)
		if seen[fp] {
			t.Fatalf("signer %d repeats fingerprint %s", i, fp)
		}
		seen[fp] = true
		// The header names each fingerprint with its role, in file order.
		if line := "#   " + fp + "  " + labels[i] + "\n"; !bytes.Contains(data, []byte(line)) {
			t.Fatalf("header lacks %q", line)
		}
	}
}
