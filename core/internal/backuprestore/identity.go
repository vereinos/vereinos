package backuprestore

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"filippo.io/age"

	"github.com/vereinos/vereinos/core/internal/backup"
)

// redacted is what an Identity shows of itself anywhere.
const redacted = "[redacted]"

// maxIdentity bounds the identity a person pastes (a post-quantum key is
// about 2 KiB).
const maxIdentity = 8 << 10

// Identity is the private key that decrypts a backup, as the person
// pasted it. It lives only in the memory of one check and shows itself as
// [redacted] in strings, logs and JSON (docs/architektur.md, exception
// "Identität im Arbeitsspeicher").
type Identity struct{ text string }

// String, GoString, LogValue and MarshalJSON hide the key.
func (Identity) String() string               { return redacted }
func (Identity) GoString() string             { return redacted }
func (Identity) LogValue() slog.Value         { return slog.StringValue(redacted) }
func (Identity) MarshalJSON() ([]byte, error) { return json.Marshal(redacted) }

// Format hides the key from every verb of fmt.
func (Identity) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(redacted)) }

// UnmarshalJSON takes the key from a JSON string.
func (i *Identity) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("identity is not a string")
	}
	i.text = s
	return nil
}

// Empty reports whether no key was given.
func (i Identity) Empty() bool { return strings.TrimSpace(i.text) == "" }

// Parse returns the age identities; an error wraps backup.ErrUsage and
// holds no key material.
func (i Identity) Parse() ([]age.Identity, error) {
	if len(i.text) > maxIdentity {
		return nil, fmt.Errorf("%w: the identity is too large", backup.ErrUsage)
	}
	return backup.ReadIdentities(strings.NewReader(i.text))
}

// Forget drops the key; the identities parsed from it stay until the
// garbage collector takes them.
func (i *Identity) Forget() { i.text = "" }
