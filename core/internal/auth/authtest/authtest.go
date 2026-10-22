// Package authtest is a virtual WebAuthn authenticator for tests: ES256
// keys, attestation "none", discoverable credentials with user
// verification. It answers the JSON options of the sign-in API with the
// JSON a browser's PublicKeyCredential.toJSON() would send.
package authtest

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/fxamacker/cbor/v2"
)

// Authenticator flags (WebAuthn §6.1).
const (
	flagUP = 0x01
	flagUV = 0x04
	flagBE = 0x08
	flagBS = 0x10
	flagAT = 0x40
)

const coseAlgES256 = -7

var b64 = base64.RawURLEncoding

// Credential is a passkey held by the Authenticator.
type Credential struct {
	ID         []byte
	UserHandle []byte
	RPID       string
	Key        *ecdsa.PrivateKey
	// SignCount is the counter of the last use; with Counting it grows by
	// one per use.
	SignCount uint32
}

// Authenticator is a virtual platform authenticator. The zero value is not
// usable; call New.
type Authenticator struct {
	// Origin goes into clientDataJSON.
	Origin string
	// RPID, if set, replaces the RP ID of the options in the rpIdHash, to
	// test a response for another site.
	RPID string
	// UV sets the user verified flag.
	UV bool
	// BackupEligible marks credentials as synced passkeys (BE and BS set).
	BackupEligible bool
	// Counting makes the signature counter grow; otherwise it stays 0 like
	// synced passkeys.
	Counting bool
	// BadSignature corrupts the next assertion signatures.
	BadSignature bool
	// FixedID, if set, is the credential ID of new credentials, to test a
	// credential that is registered twice.
	FixedID []byte

	creds []*Credential
}

// New returns an authenticator that verifies the user and answers for
// origin.
func New(origin string) *Authenticator {
	return &Authenticator{Origin: origin, UV: true}
}

// Credentials returns the stored credentials, newest last.
func (a *Authenticator) Credentials() []*Credential { return a.creds }

type creationOptions struct {
	Challenge string `json:"challenge"`
	RP        struct {
		ID string `json:"id"`
	} `json:"rp"`
	User struct {
		ID string `json:"id"`
	} `json:"user"`
	PubKeyCredParams []struct {
		Alg int `json:"alg"`
	} `json:"pubKeyCredParams"`
}

// Create answers PublicKeyCredentialCreationOptions (JSON form) with a new
// credential (RegistrationResponseJSON) and keeps the credential.
func (a *Authenticator) Create(options []byte) ([]byte, error) {
	var o creationOptions
	if err := json.Unmarshal(options, &o); err != nil {
		return nil, fmt.Errorf("authtest: creation options: %w", err)
	}
	es256 := false
	for _, p := range o.PubKeyCredParams {
		es256 = es256 || p.Alg == coseAlgES256
	}
	if !es256 || o.RP.ID == "" || o.Challenge == "" {
		return nil, errors.New("authtest: creation options lack ES256, rp.id or challenge")
	}
	handle, err := b64.DecodeString(o.User.ID)
	if err != nil {
		return nil, fmt.Errorf("authtest: user.id: %w", err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	cred := &Credential{ID: make([]byte, 32), UserHandle: handle, RPID: o.RP.ID, Key: key}
	_, _ = rand.Read(cred.ID)
	if a.FixedID != nil {
		cred.ID = append([]byte{}, a.FixedID...)
	}

	point, err := key.PublicKey.Bytes() // 0x04 || X || Y
	if err != nil {
		return nil, err
	}
	enc, err := cbor.CTAP2EncOptions().EncMode()
	if err != nil {
		return nil, err
	}
	coseKey, err := enc.Marshal(map[int]any{1: 2, 3: coseAlgES256, -1: 1, -2: point[1:33], -3: point[33:65]})
	if err != nil {
		return nil, err
	}
	var attested bytes.Buffer
	attested.Write(make([]byte, 16)) // AAGUID: none
	_ = binary.Write(&attested, binary.BigEndian, uint16(len(cred.ID)))
	attested.Write(cred.ID)
	attested.Write(coseKey)
	authData := a.authData(o.RP.ID, flagAT, 0, attested.Bytes())

	attObj, err := enc.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": authData})
	if err != nil {
		return nil, err
	}
	clientData, err := a.clientData("webauthn.create", o.Challenge)
	if err != nil {
		return nil, err
	}
	a.creds = append(a.creds, cred)
	return json.Marshal(map[string]any{
		"id":                      b64.EncodeToString(cred.ID),
		"rawId":                   b64.EncodeToString(cred.ID),
		"type":                    "public-key",
		"authenticatorAttachment": "platform",
		"clientExtensionResults":  map[string]any{},
		"response": map[string]any{
			"clientDataJSON":    b64.EncodeToString(clientData),
			"attestationObject": b64.EncodeToString(attObj),
			"transports":        []string{"internal"},
		},
	})
}

type requestOptions struct {
	Challenge        string `json:"challenge"`
	RPID             string `json:"rpId"`
	AllowCredentials []struct {
		ID string `json:"id"`
	} `json:"allowCredentials"`
}

// Get answers PublicKeyCredentialRequestOptions (JSON form) with an
// assertion (AuthenticationResponseJSON) of the newest matching credential.
func (a *Authenticator) Get(options []byte) ([]byte, error) {
	var o requestOptions
	if err := json.Unmarshal(options, &o); err != nil {
		return nil, fmt.Errorf("authtest: request options: %w", err)
	}
	var cred *Credential
	for _, c := range a.creds {
		if c.RPID != o.RPID {
			continue
		}
		allowed := len(o.AllowCredentials) == 0
		for _, ac := range o.AllowCredentials {
			allowed = allowed || ac.ID == b64.EncodeToString(c.ID)
		}
		if allowed {
			cred = c
		}
	}
	if cred == nil {
		return nil, errors.New("authtest: no credential for this relying party")
	}
	return a.Assert(cred, o.Challenge)
}

// Assert signs challenge with cred, whatever the relying party.
func (a *Authenticator) Assert(cred *Credential, challenge string) ([]byte, error) {
	if a.Counting {
		cred.SignCount++
	}
	authData := a.authData(cred.RPID, 0, cred.SignCount, nil)
	clientData, err := a.clientData("webauthn.get", challenge)
	if err != nil {
		return nil, err
	}
	cdHash := sha256.Sum256(clientData)
	digest := sha256.Sum256(append(append([]byte{}, authData...), cdHash[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, cred.Key, digest[:])
	if err != nil {
		return nil, err
	}
	if a.BadSignature {
		sig[len(sig)-1] ^= 0xff
	}
	return json.Marshal(map[string]any{
		"id":                      b64.EncodeToString(cred.ID),
		"rawId":                   b64.EncodeToString(cred.ID),
		"type":                    "public-key",
		"authenticatorAttachment": "platform",
		"clientExtensionResults":  map[string]any{},
		"response": map[string]any{
			"clientDataJSON":    b64.EncodeToString(clientData),
			"authenticatorData": b64.EncodeToString(authData),
			"signature":         b64.EncodeToString(sig),
			"userHandle":        b64.EncodeToString(cred.UserHandle),
		},
	})
}

func (a *Authenticator) authData(rpID string, extraFlags byte, count uint32, attested []byte) []byte {
	if a.RPID != "" {
		rpID = a.RPID
	}
	rpHash := sha256.Sum256([]byte(rpID))
	flags := flagUP | extraFlags
	if a.UV {
		flags |= flagUV
	}
	if a.BackupEligible {
		flags |= flagBE | flagBS
	}
	var b bytes.Buffer
	b.Write(rpHash[:])
	b.WriteByte(flags)
	_ = binary.Write(&b, binary.BigEndian, count)
	b.Write(attested)
	return b.Bytes()
}

func (a *Authenticator) clientData(typ, challenge string) ([]byte, error) {
	return json.Marshal(map[string]any{
		"type":        typ,
		"challenge":   challenge,
		"origin":      a.Origin,
		"crossOrigin": false,
	})
}
