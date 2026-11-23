package sepa

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
)

// MsgID is the message ID of a collection: an HMAC under key over the day
// of collection and the sorted IDs of its charges, MaxIDLen hex digits.
// The same charges on the same day give the same ID, so the bank can
// notice a file sent twice; another day gives another one.
func MsgID(key []byte, collectionDate string, chargeIDs []string) string {
	ids := slices.Clone(chargeIDs)
	slices.Sort(ids)
	return idMAC(key, "msg", collectionDate, strings.Join(ids, "\x00"))
}

// EndToEndID is the ID of the transaction of a mandate in a collection.
func EndToEndID(key []byte, collectionID, mandateID string) string {
	return idMAC(key, "e2e", collectionID, mandateID)
}

func idMAC(key []byte, kind string, parts ...string) string {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(kind))
	for _, p := range parts {
		h.Write([]byte{0})
		h.Write([]byte(p))
	}
	return hex.EncodeToString(h.Sum(nil))[:MaxIDLen]
}
