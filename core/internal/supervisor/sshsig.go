package supervisor

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/crypto/ssh"
)

// SSH signatures as ssh-keygen -Y sign writes them (OpenSSH
// PROTOCOL.sshsig): an armored blob with magic, version, public key,
// namespace, hash algorithm and the signature over a second blob that
// holds the hash of the message.
const (
	sshsigMagic      = "SSHSIG"
	sshsigVersion    = 1
	sshsigArmorBegin = "-----BEGIN SSH SIGNATURE-----"
	sshsigArmorEnd   = "-----END SSH SIGNATURE-----"
	// maxSignatureFile and maxSignersFile bound the .sig file and
	// allowed_signers.
	maxSignatureFile = 16 << 10
	maxSignersFile   = 64 << 10
)

// errSignature marks a signature that does not verify; the text after it
// is a fixed reason, never content of the files.
var errSignature = errors.New("invalid signature")

func signatureError(reason string) error { return fmt.Errorf("%w: %s", errSignature, reason) }

// allowedSigner is a usable line of allowed_signers: principals,
// namespaces from namespaces="…" and an Ed25519 key.
type allowedSigner struct {
	line       int
	principals []string
	namespaces []string
	key        ssh.PublicKey
}

// signerProblem is a line of allowed_signers that was left out, with a
// fixed reason.
type signerProblem struct {
	line   int
	reason string
}

// optionName is what a problem may name of an option it does not take.
var optionName = regexp.MustCompile(`^[a-z][a-z-]{0,31}$`)

// parseAllowedSigners reads an allowed_signers file (ssh-keygen(1),
// ALLOWED SIGNERS) in the narrow form VereinOS uses:
//
//	<principal>[,…] namespaces="<ns>[,…]" ssh-ed25519 <base64> [comment]
//
// Comments and blank lines are skipped. A line without namespaces=, with
// another option (cert-authority, valid-after, valid-before, …) or with a
// key type other than ssh-ed25519 is left out and reported, so a key never
// counts for more than its line says.
func parseAllowedSigners(data []byte) ([]allowedSigner, []signerProblem) {
	var signers []allowedSigner
	var problems []signerProblem
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 4096), maxSignersFile)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		s, reason := parseSignerLine(line)
		if reason != "" {
			problems = append(problems, signerProblem{line: n, reason: reason})
			continue
		}
		s.line = n
		signers = append(signers, s)
	}
	if sc.Err() != nil {
		problems = append(problems, signerProblem{reason: "unreadable"})
	}
	return signers, problems
}

func parseSignerLine(line string) (allowedSigner, string) {
	f := splitUnquoted(line, func(r rune) bool { return r == ' ' || r == '\t' })
	if len(f) < 3 {
		return allowedSigner{}, "too few fields"
	}
	s := allowedSigner{principals: strings.Split(f[0], ",")}
	if !strings.Contains(f[1], "=") && !strings.HasPrefix(f[1], "cert-authority") {
		// The second field is already the key type: no options.
		return allowedSigner{}, "no namespaces option"
	}
	for _, opt := range splitUnquoted(f[1], func(r rune) bool { return r == ',' }) {
		name, value, _ := strings.Cut(opt, "=")
		name = strings.ToLower(name)
		if name != "namespaces" {
			if !optionName.MatchString(name) {
				name = "unknown"
			}
			return allowedSigner{}, "option " + name + " not supported"
		}
		if len(value) < 2 || value[0] != '"' || value[len(value)-1] != '"' {
			return allowedSigner{}, "namespaces not quoted"
		}
		for _, ns := range strings.Split(value[1:len(value)-1], ",") {
			if ns = strings.TrimSpace(ns); ns != "" {
				s.namespaces = append(s.namespaces, ns)
			}
		}
	}
	if len(s.namespaces) == 0 {
		return allowedSigner{}, "no namespaces option"
	}
	if len(f) < 4 {
		return allowedSigner{}, "too few fields"
	}
	if f[2] != ssh.KeyAlgoED25519 {
		return allowedSigner{}, "key type not ssh-ed25519"
	}
	blob, err := base64.StdEncoding.DecodeString(f[3])
	if err != nil {
		return allowedSigner{}, "key not base64"
	}
	key, err := ssh.ParsePublicKey(blob)
	if err != nil || key.Type() != ssh.KeyAlgoED25519 {
		return allowedSigner{}, "key not an Ed25519 public key"
	}
	s.key = key
	return s, ""
}

// publisherPattern is the form of the name of a publisher other than
// vereinos (validPublisher). The core and the surface keep copies; keep
// them the same (TestPublisherPatternCopies).
var publisherPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}[a-z0-9]$`)

// validPublisher reports whether p may name a publisher other than
// vereinos: the form of publisherPattern, and nothing that starts like
// vereinos, so no line of /etc can speak for it.
func validPublisher(p string) bool {
	return publisherPattern.MatchString(p) && !strings.HasPrefix(p, catalogPublisher)
}

// publisherNamespace is the namespace the catalogs of publisher p are
// signed for.
func publisherNamespace(p string) string { return catalogNamespace + "-" + p }

// parsePublisherSigners reads the allowed_signers of the administration
// (/etc/vereinos/allowed_signers): like parseAllowedSigners, but a line
// counts only with exactly one principal that is a publisher name and
// exactly its namespace vereinos-catalog-<principal>. So a key there never
// signs for vereinos or for another publisher.
func parsePublisherSigners(data []byte) ([]allowedSigner, []signerProblem) {
	parsed, problems := parseAllowedSigners(data)
	var signers []allowedSigner
	for _, s := range parsed {
		if reason := publisherSignerProblem(s); reason != "" {
			problems = append(problems, signerProblem{line: s.line, reason: reason})
			continue
		}
		signers = append(signers, s)
	}
	slices.SortStableFunc(problems, func(a, b signerProblem) int { return a.line - b.line })
	return signers, problems
}

func publisherSignerProblem(s allowedSigner) string {
	switch {
	case len(s.principals) != 1:
		return "more than one principal"
	case !validPublisher(s.principals[0]):
		return "principal is not a publisher name"
	case len(s.namespaces) != 1:
		return "more than one namespace"
	case s.namespaces[0] != publisherNamespace(s.principals[0]):
		return "namespace is not vereinos-catalog-<principal>"
	}
	return ""
}

// splitUnquoted splits s at the runes sep says, but not inside double
// quotes, and drops empty parts.
func splitUnquoted(s string, sep func(rune) bool) []string {
	var out []string
	quoted := false
	start := 0
	for i, r := range s {
		switch {
		case r == '"':
			quoted = !quoted
		case !quoted && sep(r):
			if i > start {
				out = append(out, s[start:i])
			}
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

// sshsigBlob is the signature blob after the magic.
type sshsigBlob struct {
	Version       uint32
	PublicKey     []byte
	Namespace     string
	Reserved      string
	HashAlgorithm string
	Signature     []byte
}

// sshsigSigned is what the key signs, after the magic.
type sshsigSigned struct {
	Namespace     string
	Reserved      string
	HashAlgorithm string
	Hash          []byte
}

// verifySSHSig checks the armored signature sig over message like
// ssh-keygen -Y verify -I principal -n namespace -f allowed_signers, but
// stricter: only Ed25519 keys, only sha512 or sha256, and the principal
// must be named exactly (no patterns). It returns the SHA256 fingerprint
// of the key. Errors wrap errSignature.
func verifySSHSig(signers []allowedSigner, principal, namespace string, message, sig []byte) (string, error) {
	blob, err := dearmorSSHSig(sig)
	if err != nil {
		return "", err
	}
	if !bytes.HasPrefix(blob, []byte(sshsigMagic)) {
		return "", signatureError("not an SSH signature")
	}
	var b sshsigBlob
	if err := ssh.Unmarshal(blob[len(sshsigMagic):], &b); err != nil {
		return "", signatureError("malformed signature")
	}
	if b.Version != sshsigVersion {
		return "", signatureError("unsupported signature version")
	}
	if b.Namespace != namespace {
		return "", signatureError("wrong namespace")
	}
	// OpenSSH verifies against an empty reserved field.
	if b.Reserved != "" {
		return "", signatureError("malformed signature")
	}
	var hash []byte
	switch b.HashAlgorithm {
	case "sha512":
		h := sha512.Sum512(message)
		hash = h[:]
	case "sha256":
		h := sha256.Sum256(message)
		hash = h[:]
	default:
		return "", signatureError("unsupported hash algorithm")
	}
	key, err := ssh.ParsePublicKey(b.PublicKey)
	if err != nil {
		return "", signatureError("malformed public key")
	}
	if key.Type() != ssh.KeyAlgoED25519 {
		return "", signatureError("key type not ssh-ed25519")
	}
	if !signerAllowed(signers, principal, namespace, key) {
		return "", signatureError("key not allowed")
	}
	var s ssh.Signature
	if err := ssh.Unmarshal(b.Signature, &s); err != nil || len(s.Rest) != 0 {
		return "", signatureError("malformed signature")
	}
	if s.Format != key.Type() {
		return "", signatureError("signature does not match the key type")
	}
	signed := append([]byte(sshsigMagic), ssh.Marshal(sshsigSigned{
		Namespace: b.Namespace, HashAlgorithm: b.HashAlgorithm, Hash: hash})...)
	if err := key.Verify(signed, &s); err != nil {
		return "", signatureError("signature does not match")
	}
	return ssh.FingerprintSHA256(key), nil
}

// signerAllowed reports whether a line names principal, namespace and
// exactly key.
func signerAllowed(signers []allowedSigner, principal, namespace string, key ssh.PublicKey) bool {
	want := key.Marshal()
	for _, s := range signers {
		if slices.Contains(s.principals, principal) && slices.Contains(s.namespaces, namespace) &&
			bytes.Equal(s.key.Marshal(), want) {
			return true
		}
	}
	return false
}

// dearmorSSHSig returns the blob between the armor lines.
func dearmorSSHSig(sig []byte) ([]byte, error) {
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(string(sig), "\r\n", "\n")), "\n")
	if len(lines) < 3 || lines[0] != sshsigArmorBegin || lines[len(lines)-1] != sshsigArmorEnd {
		return nil, signatureError("malformed armor")
	}
	blob, err := base64.StdEncoding.DecodeString(strings.Join(lines[1:len(lines)-1], ""))
	if err != nil {
		return nil, signatureError("malformed armor")
	}
	return blob, nil
}
