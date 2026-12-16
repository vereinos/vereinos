package supervisor

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh"

	"vereinos.org/vereinos/core/internal/sshsig"
)

// The replacement key of a publisher entered in the browser
// (docs/supervisor-schnittstelle.md, "Ersatzschlüssel"): the first valid
// catalog that names replacement_key leaves it in <p>.replacement, and a
// catalog signed with it makes it the key of <p>.json. The file has its
// own name without .json: the supervisor of 2026.12.5 reads <p>.json
// strictly and overlooks other names, so going back to it stays possible.

// storedReplacementPath is the replacement key file of publisher p in the
// publishers directory stored.
func storedReplacementPath(stored, p string) string {
	return filepath.Join(stored, p+".replacement")
}

// publisherKeyState is what importSignedCatalog needs to know about the
// keys of a publisher before it takes a catalog.
type publisherKeyState struct {
	// browser: the publisher has a key entered in the browser and no line
	// in /etc/vereinos/allowed_signers; only then a replacement counts.
	browser bool
	// key is the key of <p>.json.
	key sshsig.Signer
	// replacement is the line of <p>.replacement, "" without one or when
	// it is the key itself (a rotation cut short after <p>.json).
	replacement       string
	replacementSigner sshsig.Signer
}

// errReplacementFile marks a <p>.replacement that is not of the expected
// form: no catalog of p is taken until the publisher is entered anew.
var errReplacementFile = errors.New("replacement key file unusable")

// readKeyState reads the keys of publisher p.
func readKeyState(files signerFiles, p string) (publisherKeyState, error) {
	var ks publisherKeyState
	if p == catalogPublisher || files.stored == "" {
		return ks, nil
	}
	if _, ok := serverPublishers(files.publishers)[p]; ok {
		return ks, nil
	}
	key, ok, err := readStoredPublisher(files.stored, p)
	if err != nil || !ok {
		// The signature check reports a broken key file.
		return ks, nil
	}
	ks.browser, ks.key = true, key
	line, s, ok, err := readReplacement(files.stored, p)
	switch {
	case err != nil:
		return ks, err
	case ok && ssh.FingerprintSHA256(s.Key) != ssh.FingerprintSHA256(key.Key):
		ks.replacement, ks.replacementSigner = line, s
	}
	return ks, nil
}

// readReplacement reads <p>.replacement in the publishers directory stored
// like a key file: one line "ssh-ed25519 <base64>"; ok is false without
// one.
func readReplacement(stored, p string) (line string, s sshsig.Signer, ok bool, err error) {
	path := storedReplacementPath(stored, p)
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return "", sshsig.Signer{}, false, nil
	}
	raw, problem := readCatalogFile(path, maxPublisherBody)
	if problem != "" {
		return "", sshsig.Signer{}, false, fmt.Errorf("%w: publishers: %s", errReplacementFile, problem)
	}
	line, _ = strings.CutSuffix(string(raw), "\n")
	s, ok = publisherKeySigner(p, line)
	if !ok {
		return "", sshsig.Signer{}, false, fmt.Errorf("%w: publishers: %s.replacement is not of the expected form", errReplacementFile, p)
	}
	return line, s, true, nil
}

// keyPlan is what importing a catalog changes in the key files of its
// publisher.
type keyPlan struct {
	// rotate: the catalog was signed with the replacement key, which
	// becomes the key of <p>.json.
	rotate bool
	newKey string
	// remember is the replacement key <p>.replacement gets; forget removes
	// that file.
	remember string
	forget   bool
}

// checkCatalogKeys checks the signature and content of a catalog like
// verifySignedCatalog and decides what it changes in the key files of a
// publisher entered in the browser: a catalog signed with the current key
// may announce a replacement key once, and must name the same one after
// that or none; a catalog signed with the announced replacement key makes
// it the key. Publishers of /etc/vereinos/allowed_signers and vereinos
// remember nothing. It only reads.
func checkCatalogKeys(files signerFiles, raw, sig []byte, log *slog.Logger) (*signedCatalog, keyPlan, error) {
	c, err := verifySignedCatalog(files, raw, sig, log)
	if err != nil && !errors.Is(err, sshsig.ErrSignature) {
		return nil, keyPlan{}, err
	}
	p, perr := peekPublisher(raw)
	if perr != nil {
		return nil, keyPlan{}, perr
	}
	ks, kerr := readKeyState(files, p)
	if kerr != nil {
		return nil, keyPlan{}, kerr
	}
	if err != nil {
		if !ks.browser || ks.replacement == "" {
			return nil, keyPlan{}, err
		}
		rc, rerr := verifyCatalogBy([]sshsig.Signer{ks.replacementSigner}, p, raw, sig)
		if rerr != nil {
			if errors.Is(rerr, sshsig.ErrSignature) {
				return nil, keyPlan{}, err
			}
			return nil, keyPlan{}, rerr
		}
		rc.rotated, rc.oldFingerprint = true, ssh.FingerprintSHA256(ks.key.Key)
		plan := keyPlan{rotate: true, newKey: ks.replacement, remember: rc.replacement, forget: rc.replacement == ""}
		return rc, plan, nil
	}
	var plan keyPlan
	switch {
	case !ks.browser || c.replacement == "" || c.replacement == ks.replacement:
	case ks.replacement == "":
		plan.remember = c.replacement
	default:
		return nil, keyPlan{}, catalogContentError("replacement_key differs")
	}
	return c, plan, nil
}

// applyKeyPlan changes the key files of publisher p as plan says. A
// rotation writes <p>.json first, then <p>.replacement: a crash in
// between leaves the replacement equal to the key, which counts as none,
// so exactly one key is valid at any time.
func applyKeyPlan(stored, p string, plan keyPlan) error {
	if plan.rotate {
		if err := writeStoredPublisher(stored, p, plan.newKey); err != nil {
			return err
		}
	}
	switch {
	case plan.remember != "":
		return writeFileAtomic(storedReplacementPath(stored, p), []byte(plan.remember+"\n"))
	case plan.forget:
		return removeReplacement(stored, p)
	}
	return nil
}

// removeReplacement deletes <p>.replacement; a missing one is no error.
func removeReplacement(stored, p string) error {
	if err := os.Remove(storedReplacementPath(stored, p)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
