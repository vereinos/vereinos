// Package crypt keeps the IBANs of mandates secret with the data key the
// core derives for the module (sdk/datenschluessel.md): AES-256-GCM for
// the IBAN, an HMAC to find the same IBAN again, and an HMAC over a fixed
// text to notice a changed key. Each use has its own key, derived with
// HKDF-SHA256 by sdk/vosdatakey; this package names the uses of Beiträge.
package crypt

import (
	"encoding/hex"

	"github.com/vereinos/vereinos/sdk/vosdatakey"
)

// KeySize is the size of the data key in its file, raw bytes.
const KeySize = vosdatakey.KeySize

// The HKDF infos of the keys derived from the data key, one per use.
const (
	infoIBANEnc  = "beitraege iban enc v1"
	infoIBANHMAC = "beitraege iban hmac v1"
	infoKeyCheck = "beitraege key check v1"
	// infoSEPAIDs derives the key of the message and end-to-end IDs of
	// a collection file (package sepa).
	infoSEPAIDs = "beitraege sepa ids v1"
	// checkText is what Check signs.
	checkText = "vereinos beitraege key check v1"
	// ibanAD binds a sealed IBAN to its column; the ID of the mandate
	// follows after a zero byte.
	ibanAD = "mandates.iban"
	// oldIBANSuffix follows the ID of the mandate in the additional data
	// of the old IBAN (mandates.old_iban_enc), after a zero byte.
	oldIBANSuffix = "amended"
	// creditorAD binds the IBAN of the club (settings.creditor_iban_enc).
	creditorAD = "settings.creditor_iban"
)

var (
	// ErrKey means the data key file is missing or not KeySize bytes.
	ErrKey = vosdatakey.ErrKey
	// ErrOpen means a sealed value does not open with this key and ID.
	ErrOpen = vosdatakey.ErrOpen
)

// Keys are the keys derived from one data key.
type Keys struct {
	key     *vosdatakey.Key
	iban    *vosdatakey.Sub
	sepaIDs *vosdatakey.Sub
}

// Load reads the data key from path (VOS_DATA_KEY_FILE). Its content
// never appears in an error.
func Load(path string) (*Keys, error) {
	key, err := vosdatakey.Load(path)
	if err != nil {
		return nil, err
	}
	return newKeys(key), nil
}

// New derives the keys from a data key of KeySize bytes.
func New(key []byte) (*Keys, error) {
	k, err := vosdatakey.New(key)
	if err != nil {
		return nil, err
	}
	return newKeys(k), nil
}

func newKeys(key *vosdatakey.Key) *Keys {
	return &Keys{
		key:     key,
		iban:    key.Derive(infoIBANEnc),
		sepaIDs: key.Derive(infoSEPAIDs),
	}
}

func additionalData(mandateID string) []byte {
	return []byte(ibanAD + "\x00" + mandateID)
}

func oldAdditionalData(mandateID string) []byte {
	return []byte(ibanAD + "\x00" + mandateID + "\x00" + oldIBANSuffix)
}

// Seal encrypts the IBAN of the mandate mandateID with a random nonce and
// returns nonce‖ciphertext. The ID is additional data: the value does not
// open under another mandate.
func (k *Keys) Seal(mandateID, iban string) []byte { return k.seal(additionalData(mandateID), iban) }

// Open decrypts what Seal returned for mandateID; ErrOpen if the value,
// the ID or the key differ.
func (k *Keys) Open(mandateID string, sealed []byte) (string, error) {
	return k.open(additionalData(mandateID), sealed)
}

// SealOld encrypts the IBAN a mandate had before its account changed
// (SMNDA). It opens only with OpenOld, never as the current IBAN.
func (k *Keys) SealOld(mandateID, iban string) []byte {
	return k.seal(oldAdditionalData(mandateID), iban)
}

// OpenOld decrypts what SealOld returned for mandateID.
func (k *Keys) OpenOld(mandateID string, sealed []byte) (string, error) {
	return k.open(oldAdditionalData(mandateID), sealed)
}

// SealCreditor encrypts the IBAN of the club as creditor.
func (k *Keys) SealCreditor(iban string) []byte { return k.seal([]byte(creditorAD), iban) }

// OpenCreditor decrypts what SealCreditor returned.
func (k *Keys) OpenCreditor(sealed []byte) (string, error) { return k.open([]byte(creditorAD), sealed) }

func (k *Keys) seal(ad []byte, plain string) []byte {
	sealed, err := k.iban.Seal([]byte(plain), ad)
	if err != nil {
		// vosdatakey.Sub.Seal has no failing path; the callers keep their
		// signature without an error.
		panic(err)
	}
	return sealed
}

func (k *Keys) open(ad, sealed []byte) (string, error) {
	plain, err := k.iban.Open(sealed, ad)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// IBANHMAC is a pseudonym of the IBAN in hex, the same for the same IBAN
// and key: it finds an IBAN that is already stored.
func (k *Keys) IBANHMAC(iban string) string {
	return hex.EncodeToString(k.key.HMAC(infoIBANHMAC, []byte(iban)))
}

// Check is an HMAC over a fixed text in hex; settings.key_check keeps it
// to notice a changed data key.
func (k *Keys) Check() string { return k.key.Check(infoKeyCheck, checkText) }

// SEPAIDKey is the key of the IDs in a collection file (sepa.MsgID,
// sepa.EndToEndID), a copy.
func (k *Keys) SEPAIDKey() []byte { return k.sepaIDs.Bytes() }
