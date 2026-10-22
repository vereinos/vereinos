package auth

import (
	"crypto/rand"
	"encoding/base64"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
)

const (
	ceremonyTTL   = 5 * time.Minute
	maxCeremonies = 1000
	ceremonyBytes = 16 // 128 bits
)

type ceremonyKind int

const (
	kindSetup ceremonyKind = iota + 1
	kindLogin
)

// ceremony is the server state between begin and finish of a WebAuthn
// registration or sign-in. It holds the challenge and never leaves memory.
type ceremony struct {
	kind        ceremonyKind
	session     webauthn.SessionData
	accountID   string // setup only
	displayName string // setup only
	expires     time.Time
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
	c.expires = now.Add(ceremonyTTL)
	cs.m[id] = c
	return id, nil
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
