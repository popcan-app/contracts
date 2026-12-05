package dns

import (
	"crypto/ed25519"
	"encoding/base64"

	"github.com/popcan-app/contracts/id"
)

const (
	KeyInfo    = "popcan-dns/ed25519/v1"
	KeyTextLen = 43
)

var b64 = base64.RawURLEncoding.Strict()

func DeriveKey(phrase string) (ed25519.PrivateKey, error) {
	return id.DeriveKey(phrase, KeyInfo)
}

func EncodeKey(pub ed25519.PublicKey) (string, error) {
	if id.WeakKey(pub) {
		return "", ErrKey
	}
	return b64.EncodeToString(pub), nil
}

func ParseKey(s string) (ed25519.PublicKey, error) {
	raw, err := decodeB64(s, ed25519.PublicKeySize)
	if err != nil {
		return nil, ErrKey
	}
	if id.WeakKey(raw) {
		return nil, ErrKey
	}
	return ed25519.PublicKey(raw), nil
}

func decodeB64(s string, size int) ([]byte, error) {
	if len(s) != base64.RawURLEncoding.EncodedLen(size) || !urlSafe(s) {
		return nil, ErrMalformed
	}
	raw, err := b64.DecodeString(s)
	if err != nil || len(raw) != size {
		return nil, ErrMalformed
	}
	return raw, nil
}

func urlSafe(s string) bool {
	for i := range len(s) {
		c := s[i]
		if (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' && c != '_' {
			return false
		}
	}
	return true
}

func publicOf(priv ed25519.PrivateKey) (ed25519.PublicKey, error) {
	if len(priv) != ed25519.PrivateKeySize {
		return nil, ErrKey
	}
	pub, _ := ed25519.NewKeyFromSeed(priv.Seed()).Public().(ed25519.PublicKey)
	if !pub.Equal(priv.Public()) || id.WeakKey(pub) {
		return nil, ErrKey
	}
	return pub, nil
}
