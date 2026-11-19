package backup

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"

	"filippo.io/age"
)

// DefaultRecipients is the recipients file unless --recipients says otherwise.
const DefaultRecipients = "/etc/vereinos/backup-recipients.txt"

// maxKeyFile limits recipients and identity files; real ones have a few KiB.
const maxKeyFile = 1 << 20

// ReadRecipients reads the public keys from the recipients file at path:
// one per line, empty lines and lines starting with "#" are ignored. Both
// post-quantum (age1pq1…) and X25519 (age1…) keys are accepted, but not
// mixed: age refuses to encrypt to both. A missing or empty file, a file
// others may change, a file of another user than root or this one and an
// invalid line give an error wrapping ErrUsage; a missing file and one
// without a key line also wrap ErrNoRecipients.
func ReadRecipients(path string) ([]age.Recipient, error) {
	return readRecipients(path, os.Geteuid())
}

func readRecipients(path string, euid int) ([]age.Recipient, error) {
	hint := fmt.Sprintf("create it with: sudo vos-core backup keygen --recipients %s (see docs/backup.md)", path)
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, noRecipientsf("there is no recipients file %s; %s", path, hint)
	}
	if err != nil {
		return nil, fileErrf(err, "recipients file: %v", err)
	}
	if !info.Mode().IsRegular() {
		return nil, usagef("recipients file %s is not a regular file", path)
	}
	if perm := info.Mode().Perm(); perm&0o022 != 0 && writableModes() {
		return nil, usagef("recipients file %s has mode %04o: others could add their own key and read every backup; run: sudo chmod 644 %s", path, perm, path)
	}
	if err := checkFileOwner(path, info, euid); err != nil {
		return nil, err
	}
	data, err := readLimited(path)
	if err != nil {
		return nil, fileErrf(err, "recipients file: %v", err)
	}
	if !hasKeyLine(data) {
		return nil, noRecipientsf("the recipients file %s holds no key; %s", path, hint)
	}
	rs, err := age.ParseRecipients(bytes.NewReader(data))
	if err != nil {
		return nil, usagef("recipients file %s: %v", path, err)
	}
	var pq, classic int
	for _, r := range rs {
		switch r.(type) {
		case *age.HybridRecipient:
			pq++
		default:
			classic++
		}
	}
	if pq > 0 && classic > 0 {
		return nil, usagef("recipients file %s mixes post-quantum keys (age1pq1…) with X25519 keys (age1…); age cannot encrypt to both, so use one kind only", path)
	}
	return rs, nil
}

// States of the recipients file (RecipientsState).
const (
	RecipientsOK         = "ok"
	RecipientsMissing    = "missing"
	RecipientsUnreadable = "unreadable"
	RecipientsInvalid    = "invalid"
)

// RecipientsState tells whether a backup could read the recipients file
// at path, as the user this runs as: RecipientsOK, RecipientsMissing (no
// such file), RecipientsUnreadable (no permission) or RecipientsInvalid
// (anything else ReadRecipients refuses, an empty file among it).
func RecipientsState(path string) string {
	_, err := ReadRecipients(path)
	switch {
	case err == nil:
		return RecipientsOK
	case errors.Is(err, fs.ErrPermission):
		return RecipientsUnreadable
	}
	if _, serr := os.Stat(path); errors.Is(serr, fs.ErrNotExist) {
		return RecipientsMissing
	}
	return RecipientsInvalid
}

// ReadIdentities reads the private keys from r, one per line as written by
// Keygen or age-keygen. The keys never appear in an error.
func ReadIdentities(r io.Reader) ([]age.Identity, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxKeyFile+1))
	if err != nil {
		return nil, usagef("read identity: %v", err)
	}
	if len(data) > maxKeyFile {
		return nil, usagef("the identity file is too large")
	}
	if !hasKeyLine(data) {
		return nil, usagef("no identity given (expected a line AGE-SECRET-KEY-…)")
	}
	ids, err := age.ParseIdentities(bytes.NewReader(data))
	if err != nil {
		// age leaves key material out of its errors.
		return nil, usagef("identity: %v", err)
	}
	return ids, nil
}

// ReadIdentityFile reads identities from the file at path, or from stdin
// for "-".
func ReadIdentityFile(path string, stdin io.Reader) ([]age.Identity, error) {
	if path == "-" {
		if stdin == nil {
			return nil, usagef("--identity -: no stdin")
		}
		return ReadIdentities(stdin)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, usagef("identity: %v", err)
	}
	defer f.Close()
	return ReadIdentities(f)
}

// KeyPair is a new post-quantum key pair (ML-KEM-768 + X25519), held in
// memory only: Identity is the private key (AGE-SECRET-KEY-PQ-1…),
// Recipient the public key (age1pq1…).
type KeyPair struct {
	Identity  string
	Recipient string
	Created   time.Time
}

// GenerateKeyPair creates a key pair and stores nothing. Created is now,
// in UTC to the second.
func GenerateKeyPair(now time.Time) (KeyPair, error) {
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		return KeyPair{}, fmt.Errorf("backup: generate key: %w", err)
	}
	return KeyPair{Identity: id.String(), Recipient: id.Recipient().String(), Created: now.UTC().Truncate(time.Second)}, nil
}

// IdentityFile returns the content of the identity file: a comment line
// and the private key. Without the public key as comment (age-keygen adds
// it): a post-quantum one has about 2000 characters, the line that matters
// on paper only 77.
func (k KeyPair) IdentityFile() string {
	return "# VereinOS backup identity, created: " + k.Created.Format(time.RFC3339) + "\n" + k.Identity + "\n"
}

// RecipientsFile returns the content of a new recipients file with the
// single key recipient, created at created.
func RecipientsFile(recipient string, created time.Time) string {
	return "# VereinOS backup recipients: one public key per line.\n" +
		"# The matching identities (private keys) are kept off this server.\n" +
		"# created: " + created.UTC().Format(time.RFC3339) + "\n" + recipient + "\n"
}

// Kinds of a recipient (ParseRecipient).
const (
	RecipientPQ     = "pq"
	RecipientX25519 = "x25519"
)

// ParseRecipient checks that s is exactly one public key age accepts,
// post-quantum (age1pq1…) or X25519 (age1…), with nothing else but a
// final line break, and returns the key and its kind. The error never
// repeats s.
func ParseRecipient(s string) (recipient, kind string, err error) {
	line := strings.TrimSuffix(s, "\n")
	if line == "" || strings.ContainsAny(line, "\r\n\t #") || len(line) > maxRecipientLine {
		return "", "", usagef("expected exactly one public key (age1pq1… or age1…) on one line")
	}
	r, err := age.ParseHybridRecipient(line)
	if err == nil {
		return r.String(), RecipientPQ, nil
	}
	x, err := age.ParseX25519Recipient(line)
	if err == nil {
		return x.String(), RecipientX25519, nil
	}
	return "", "", usagef("not a public key of age (age1pq1… or age1…)")
}

// maxRecipientLine is longer than any age1pq1 key (about 1950 characters).
const maxRecipientLine = 4096

// Keygen creates a post-quantum key pair (GenerateKeyPair). It writes the
// public key to the recipients file at path, which must not exist yet
// (O_EXCL), with mode 0644 whatever the umask, and returns the identity
// file content (KeyPair.IdentityFile), for stdout only.
func Keygen(path string, now time.Time) (identity, recipient string, err error) {
	k, err := GenerateKeyPair(now)
	if err != nil {
		return "", "", err
	}
	if err := writeRecipients(path, RecipientsFile(k.Recipient, k.Created)); err != nil {
		return "", "", err
	}
	return k.IdentityFile(), k.Recipient, nil
}

// writeRecipients creates the recipients file at path with content; it
// must not exist yet (O_EXCL). Mode 0644 whatever the umask.
func writeRecipients(path, content string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return &usageError{msg: fmt.Sprintf("%s exists already and is left unchanged. To add a key, append its public key (age1pq1…) as a new line; to start over, move the file away first", path), kind: ErrRecipientsExist}
	}
	if err != nil {
		return usagef("create %s: %v", path, err)
	}
	// The core and the supervisor run as their own users and read the
	// file for their backups; a umask such as 077 would lock them out.
	if err := f.Chmod(0o644); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return fmt.Errorf("backup: chmod %s: %w", path, err)
	}
	_, werr := f.WriteString(content)
	if werr == nil {
		werr = f.Sync()
	}
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		_ = os.Remove(path)
		return fmt.Errorf("backup: write %s: %w", path, werr)
	}
	return nil
}

func readLimited(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxKeyFile+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxKeyFile {
		return nil, errors.New("file too large")
	}
	return data, nil
}

// hasKeyLine reports whether data has a line that is neither empty nor a comment.
func hasKeyLine(data []byte) bool {
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			return true
		}
	}
	return false
}
