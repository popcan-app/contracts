package id

import (
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/sha256"
	"io"
	"strings"
)

const (
	HRP        = "pop"
	LegacyHRP  = "molo"
	KeySalt    = "popcan"
	KeyInfo    = "popcan-id/ed25519/v1"
	IDLength   = len(HRP) + 1 + 52 + checksumChars
	ShortChars = 4
)

type Identity struct {
	mnemonic string
	key      ed25519.PrivateKey
	id       string
}

func FromMnemonic(phrase string) (*Identity, error) {
	m, err := ParseMnemonic(phrase)
	if err != nil {
		return nil, err
	}
	seed, err := Seed(m, "")
	if err != nil {
		return nil, ErrDerive
	}
	keySeed, err := hkdf.Key(sha256.New, seed, []byte(KeySalt), KeyInfo, ed25519.SeedSize)
	if err != nil {
		return nil, ErrDerive
	}
	key := ed25519.NewKeyFromSeed(keySeed)
	pub, _ := key.Public().(ed25519.PublicKey)
	id, err := EncodeID(pub)
	if err != nil {
		return nil, err
	}
	return &Identity{mnemonic: m, key: key, id: id}, nil
}

func Generate(r io.Reader) (*Identity, error) {
	m, err := NewMnemonic(r)
	if err != nil {
		return nil, err
	}
	return FromMnemonic(m)
}

func (i *Identity) ID() string       { return i.id }
func (i Identity) String() string    { return i.id }
func (i Identity) GoString() string  { return "id.Identity(" + i.id + ")" }
func (i *Identity) Mnemonic() string { return i.mnemonic }

func (i *Identity) PublicKey() ed25519.PublicKey {
	pub, _ := i.key.Public().(ed25519.PublicKey)
	return pub
}

func (i *Identity) Sign(context string, msg []byte) []byte {
	return ed25519.Sign(i.key, Framed(context, msg))
}

func Framed(context string, msg []byte) []byte {
	out := make([]byte, 0, len(context)+1+len(msg))
	out = append(out, context...)
	out = append(out, '\n')
	return append(out, msg...)
}

func EncodeID(pub ed25519.PublicKey) (string, error) {
	if weakKey(pub) {
		return "", ErrInvalidID
	}
	return EncodeBech32m(HRP, pub)
}

func DecodeID(id string) (ed25519.PublicKey, error) {
	hrp, data, err := DecodeBech32mBytes(id)
	if err != nil {
		return nil, ErrInvalidID
	}
	if (hrp != HRP && hrp != LegacyHRP) || weakKey(data) {
		return nil, ErrInvalidID
	}
	return ed25519.PublicKey(data), nil
}

func Canonical(id string) (string, error) {
	pub, err := DecodeID(id)
	if err != nil {
		return "", err
	}
	return EncodeID(pub)
}

func Short(id string) string {
	sep := strings.LastIndexByte(id, '1')
	if sep < 1 {
		return id
	}
	head := sep + 1 + ShortChars
	if len(id) <= head+ShortChars+1 {
		return id
	}
	return id[:head] + "…" + id[len(id)-ShortChars:]
}
