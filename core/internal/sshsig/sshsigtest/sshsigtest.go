// Package sshsigtest makes SSH signatures for tests, as ssh-keygen -Y sign
// writes them, with throwaway Ed25519 keys. Only tests import it.
package sshsigtest

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

// The armor and magic of package sshsig, which tests of that package
// cannot import from here.
const (
	magic      = "SSHSIG"
	armorBegin = "-----BEGIN SSH SIGNATURE-----"
	armorEnd   = "-----END SSH SIGNATURE-----"
)

// Blob is the signature blob after the magic, as in package sshsig.
type Blob struct {
	Version       uint32
	PublicKey     []byte
	Namespace     string
	Reserved      string
	HashAlgorithm string
	Signature     []byte
}

type signed struct {
	Namespace     string
	Reserved      string
	HashAlgorithm string
	Hash          []byte
}

// NewKey returns a new Ed25519 key and its line for allowed_signers with
// principal release@vereinos and the namespaces of the package
// (vereinos-release and vereinos-catalog).
func NewKey(t testing.TB) (ed25519.PrivateKey, string) {
	t.Helper()
	return NewKeyFor(t, "release@vereinos", "vereinos-release,vereinos-catalog")
}

// NewKeyFor is NewKey with another principal and namespaces (comma
// separated).
func NewKeyFor(t testing.TB, principal, namespaces string) (ed25519.PrivateKey, string) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return priv, SignerLine(t, priv, principal, namespaces)
}

// SignerLine is the line of allowed_signers for the public part of priv.
func SignerLine(t testing.TB, priv ed25519.PrivateKey, principal, namespaces string) string {
	t.Helper()
	pub, err := ssh.NewPublicKey(priv.Public())
	if err != nil {
		t.Fatal(err)
	}
	return principal + ` namespaces="` + namespaces + `" ` + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub))) + " test\n"
}

// Sign signs msg like ssh-keygen -Y sign -n namespace -O hashalg=hashAlg.
func Sign(t testing.TB, priv ed25519.PrivateKey, namespace, hashAlg string, msg []byte) []byte {
	t.Helper()
	return SignRaw(t, priv, namespace, hashAlg, "", nil, msg)
}

// SignRaw is Sign with the reserved field signed and stored, and rest
// appended to the inner signature: OpenSSH requires both empty.
func SignRaw(t testing.TB, priv ed25519.PrivateKey, namespace, hashAlg, reserved string, rest []byte, msg []byte) []byte {
	t.Helper()
	var hash []byte
	if hashAlg == "sha256" {
		h := sha256.Sum256(msg)
		hash = h[:]
	} else {
		h := sha512.Sum512(msg)
		hash = h[:]
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	data := append([]byte(magic), ssh.Marshal(signed{Namespace: namespace, Reserved: reserved, HashAlgorithm: hashAlg, Hash: hash})...)
	sig, err := signer.Sign(rand.Reader, data)
	if err != nil {
		t.Fatal(err)
	}
	sig.Rest = rest
	return Armor(append([]byte(magic), ssh.Marshal(Blob{Version: 1,
		PublicKey: signer.PublicKey().Marshal(), Namespace: namespace, Reserved: reserved, HashAlgorithm: hashAlg, Signature: ssh.Marshal(sig)})...))
}

// Armor wraps a signature blob (with magic) in the armor lines.
func Armor(blob []byte) []byte {
	var out strings.Builder
	out.WriteString(armorBegin + "\n")
	enc := base64.StdEncoding.EncodeToString(blob)
	for len(enc) > 70 {
		out.WriteString(enc[:70] + "\n")
		enc = enc[70:]
	}
	out.WriteString(enc + "\n" + armorEnd + "\n")
	return []byte(out.String())
}

// Dearmor returns the blob (with magic) of an armored signature.
func Dearmor(t testing.TB, armored []byte) []byte {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(string(armored)), "\n")
	if len(lines) < 3 {
		t.Fatal("not an armored signature")
	}
	b, err := base64.StdEncoding.DecodeString(strings.Join(lines[1:len(lines)-1], ""))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Rewrite changes the blob of an armored signature.
func Rewrite(t testing.TB, armored []byte, change func(*Blob)) []byte {
	t.Helper()
	raw := Dearmor(t, armored)
	var b Blob
	if err := ssh.Unmarshal(raw[len(magic):], &b); err != nil {
		t.Fatal(err)
	}
	change(&b)
	return Armor(append([]byte(magic), ssh.Marshal(b)...))
}
