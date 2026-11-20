package broadcast

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
)

// maxTokenLen bounds what is decoded: a member ID of 36 characters and the
// MAC give 91; anything much longer is not a token.
const maxTokenLen = 256

// Token returns the unsubscribe token of memberID:
// base64url(member_id ‖ HMAC-SHA256(key, member_id)). It does not expire,
// so the link of an old mail keeps working; it can only set an objection.
func (s *Service) Token(memberID string) string {
	raw := append([]byte(memberID), s.mac(memberID)...)
	return base64.RawURLEncoding.EncodeToString(raw)
}

func (s *Service) mac(memberID string) []byte {
	h := hmac.New(sha256.New, s.tokenKey)
	h.Write([]byte(memberID))
	return h.Sum(nil)
}

// memberOf returns the member ID of a valid token; ok is false for any
// other string. The MAC is compared in constant time.
func (s *Service) memberOf(token string) (string, bool) {
	if len(token) > maxTokenLen {
		return "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) <= sha256.Size {
		return "", false
	}
	id, sum := string(raw[:len(raw)-sha256.Size]), raw[len(raw)-sha256.Size:]
	if !hmac.Equal(sum, s.mac(id)) {
		return "", false
	}
	return id, true
}
