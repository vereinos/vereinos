package auth

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
)

const (
	ceremonyTTL = 5 * time.Minute
	// totpCeremonyTTL leaves time to install an authenticator app.
	totpCeremonyTTL = 10 * time.Minute
	// externalCeremonyTTL leaves time for the sign-in at the external
	// provider.
	externalCeremonyTTL = 10 * time.Minute
	maxCeremonies       = 1000
	ceremonyBytes       = 16 // 128 bits
)

type ceremonyKind int

const (
	kindSetup ceremonyKind = iota + 1
	kindLogin
	kindReauth
	kindAddPasskey
	kindTOTP
	kindRecover
	kindInvite
	kindCLI
	// kindExternal is a sign-in at an external provider between begin and
	// callback; its ID is the OAuth state.
	kindExternal
	// kindSecond is the second step after an external sign-in of an
	// account with a factor of its own.
	kindSecond
)

// ceremony is the server state between begin and finish of a WebAuthn
// registration or sign-in, or of a TOTP setup. It holds the challenge (or
// the new TOTP secret) and never leaves memory.
type ceremony struct {
	kind        ceremonyKind
	session     webauthn.SessionData
	accountID   string   // all but login; for setup and invite the new account's ID
	displayName string   // setup and invite only
	secret      []byte   // TOTP only
	tokenHash   [32]byte // recover, invite and CLI code only
	// sessionID and verifiedAt are the session that issued a CLI code and
	// its last confirmation: the code dies with that session, and the CLI
	// session takes the confirmation over.
	sessionID  string
	verifiedAt time.Time
	// External sign-in: provider (external and second step), purpose,
	// nonce, PKCE verifier and the hash of the binding cookie (external
	// only). A link also sets accountID and sessionID, an invitation
	// accountID, displayName and tokenHash.
	provider string
	purpose  string
	nonce    string
	verifier string
	bindHash [32]byte
	expires  time.Time
}

// ceremonies keeps open ceremonies in memory. Each can be taken once.
type ceremonies struct {
	mu sync.Mutex
	m  map[string]ceremony
}

func newCeremonies() *ceremonies { return &ceremonies{m: map[string]ceremony{}} }

// add stores c for ceremonyTTL and returns its ID. It returns ErrBusy when
// maxCeremonies are open.
func (cs *ceremonies) add(c ceremony, now time.Time) (string, error) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if len(cs.m) >= maxCeremonies {
		for id, old := range cs.m {
			if !now.Before(old.expires) {
				delete(cs.m, id)
			}
		}
		if len(cs.m) >= maxCeremonies {
			return "", ErrBusy
		}
	}
	var raw [ceremonyBytes]byte
	_, _ = rand.Read(raw[:]) // never fails; crashes the program if the OS has no randomness
	id := base64.RawURLEncoding.EncodeToString(raw[:])
	ttl := ceremonyTTL
	switch c.kind {
	case kindTOTP:
		ttl = totpCeremonyTTL
	case kindExternal:
		ttl = externalCeremonyTTL
	}
	c.expires = now.Add(ttl)
	cs.m[id] = c
	return id, nil
}

// replace stores c for ceremonyTTL under id, which the caller derives from
// a secret, after removing every other ceremony of the same kind and
// account and every expired one. It returns ErrBusy when maxCeremonies are
// open.
func (cs *ceremonies) replace(id string, c ceremony, now time.Time) error {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	for old, oc := range cs.m {
		if oc.kind == c.kind && oc.accountID == c.accountID || !now.Before(oc.expires) {
			delete(cs.m, old)
		}
	}
	if len(cs.m) >= maxCeremonies {
		return ErrBusy
	}
	c.expires = now.Add(ceremonyTTL)
	cs.m[id] = c
	return nil
}

// take removes the ceremony id and returns it if it is of kind and has not
// expired. Any attempt uses the ceremony up.
func (cs *ceremonies) take(id string, kind ceremonyKind, now time.Time) (ceremony, bool) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	c, ok := cs.m[id]
	if !ok {
		return ceremony{}, false
	}
	delete(cs.m, id)
	if c.kind != kind || !now.Before(c.expires) {
		return ceremony{}, false
	}
	return c, true
}

// get returns the ceremony id without using it up, for a TOTP setup that
// may be retried after a mistyped code.
func (cs *ceremonies) get(id string, kind ceremonyKind, now time.Time) (ceremony, bool) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	c, ok := cs.m[id]
	if !ok || c.kind != kind || !now.Before(c.expires) {
		return ceremony{}, false
	}
	return c, true
}

// update changes the open ceremony id of kind with f, keeping its expiry,
// and returns the changed ceremony.
func (cs *ceremonies) update(id string, kind ceremonyKind, now time.Time, f func(*ceremony)) (ceremony, bool) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	c, ok := cs.m[id]
	if !ok || c.kind != kind || !now.Before(c.expires) {
		return ceremony{}, false
	}
	f(&c)
	cs.m[id] = c
	return c, true
}

// remove deletes the ceremony id.
func (cs *ceremonies) remove(id string) {
	cs.mu.Lock()
	delete(cs.m, id)
	cs.mu.Unlock()
}
