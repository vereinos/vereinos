package push

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"testing"
)

func unb64(t *testing.T, s string) []byte {
	t.Helper()
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		t.Fatalf("base64 %q: %v", s, err)
	}
	return b
}

// decrypt is what the browser does (RFC 8291 §3.4, RFC 8188): it returns
// the plaintext of a single-record aes128gcm body.
func decrypt(body []byte, uaPriv *ecdh.PrivateKey, authSecret []byte) ([]byte, error) {
	if len(body) < headerLen+tagLen+1 {
		return nil, errors.New("body too short")
	}
	salt := body[:saltLen]
	if rs := binary.BigEndian.Uint32(body[saltLen:]); rs != recordSize {
		return nil, errors.New("unexpected record size")
	}
	if body[saltLen+4] != pointLen {
		return nil, errors.New("unexpected key id length")
	}
	asPublic := body[saltLen+5 : headerLen]
	as, err := ecdh.P256().NewPublicKey(asPublic)
	if err != nil {
		return nil, err
	}
	secret, err := uaPriv.ECDH(as)
	if err != nil {
		return nil, err
	}
	cek, nonce, err := deriveKeys(secret, authSecret, salt, uaPriv.PublicKey().Bytes(), asPublic)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	record, err := gcm.Open(nil, nonce, body[headerLen:], nil)
	if err != nil {
		return nil, err
	}
	record = bytes.TrimRight(record, "\x00")
	if len(record) == 0 || record[len(record)-1] != 0x02 {
		return nil, errors.New("no padding delimiter of a last record")
	}
	return record[:len(record)-1], nil
}

// The example of RFC 8291 appendix A, byte for byte.
func TestEncryptRFC8291AppendixA(t *testing.T) {
	plaintext := unb64(t, "V2hlbiBJIGdyb3cgdXAsIEkgd2FudCB0byBiZSBhIHdhdGVybWVsb24")
	asPriv, err := ecdh.P256().NewPrivateKey(unb64(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	if got := base64.RawURLEncoding.EncodeToString(asPriv.PublicKey().Bytes()); got != "BP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A8" {
		t.Fatalf("as_public = %s", got)
	}
	uaPriv, err := ecdh.P256().NewPrivateKey(unb64(t, "q1dXpw3UpT5VOmu_cf_v6ih07Aems3njxI-JWgLcM94"))
	if err != nil {
		t.Fatal(err)
	}
	uaPublic := unb64(t, "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4")
	if !bytes.Equal(uaPriv.PublicKey().Bytes(), uaPublic) {
		t.Fatal("ua_public does not belong to ua_private")
	}
	salt := unb64(t, "DGv6ra1nlYgDCS1FRnbzlw")
	auth := unb64(t, "BTBZMqHH6r4Tts7J_aSIgg")
	want := "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"

	got, err := encryptWith(plaintext, uaPublic, auth, asPriv, salt)
	if err != nil {
		t.Fatal(err)
	}
	if s := base64.RawURLEncoding.EncodeToString(got); s != want {
		t.Fatalf("encrypted =\n%s\nwant\n%s", s, want)
	}
	back, err := decrypt(unb64(t, want), uaPriv, auth)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(back, plaintext) {
		t.Fatalf("decrypted %q", back)
	}
}

func TestEncryptRoundTrip(t *testing.T) {
	uaPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	for _, n := range []int{0, 1, 100, MaxPlaintext} {
		plaintext := bytes.Repeat([]byte("ä"), n/2)
		if n%2 == 1 {
			plaintext = append(plaintext, 'x')
		}
		body, err := encrypt(plaintext, uaPriv.PublicKey().Bytes(), auth)
		if err != nil {
			t.Fatalf("%d bytes: %v", n, err)
		}
		if len(body) > recordSize {
			t.Fatalf("%d bytes: body has %d bytes, more than %d", n, len(body), recordSize)
		}
		back, err := decrypt(body, uaPriv, auth)
		if err != nil || !bytes.Equal(back, plaintext) {
			t.Fatalf("%d bytes: round trip %q, %v", n, back, err)
		}
	}
	// Every message gets its own sender key and salt.
	a, _ := encrypt([]byte("x"), uaPriv.PublicKey().Bytes(), auth)
	b, _ := encrypt([]byte("x"), uaPriv.PublicKey().Bytes(), auth)
	if bytes.Equal(a[:headerLen], b[:headerLen]) {
		t.Fatal("salt and sender key repeat")
	}
	// Another auth secret does not decrypt.
	other := make([]byte, 16)
	if _, err := decrypt(a, uaPriv, other); err == nil {
		t.Fatal("decrypted with a wrong auth secret")
	}
}

func TestEncryptRefuses(t *testing.T) {
	uaPriv, _ := ecdh.P256().GenerateKey(rand.Reader)
	ua := uaPriv.PublicKey().Bytes()
	auth := make([]byte, 16)
	if MaxPlaintext != 3993 {
		t.Fatalf("MaxPlaintext = %d, want 3993", MaxPlaintext)
	}
	if _, err := encrypt(make([]byte, MaxPlaintext+1), ua, auth); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("too large: %v", err)
	}
	if _, err := encrypt([]byte("x"), ua, auth[:15]); err == nil {
		t.Fatal("short auth secret accepted")
	}
	bad := bytes.Clone(ua)
	bad[64] ^= 1
	if _, err := encrypt([]byte("x"), bad, auth); err == nil {
		t.Fatal("point not on the curve accepted")
	}
}
