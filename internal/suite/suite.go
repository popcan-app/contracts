package suite

import "crypto/hpke"

const (
	Name            = "mlkem768x25519-hkdfsha256-chacha20poly1305"
	EncapsulatedKey = 1120
	Overhead        = EncapsulatedKey + 16
)

func KEM() hpke.KEM   { return hpke.MLKEM768X25519() }
func KDF() hpke.KDF   { return hpke.HKDFSHA256() }
func AEAD() hpke.AEAD { return hpke.ChaCha20Poly1305() }

func Seal(to hpke.PublicKey, info, plaintext []byte) ([]byte, error) {
	return hpke.Seal(to, KDF(), AEAD(), info, plaintext)
}

func Open(key hpke.PrivateKey, info, sealed []byte) ([]byte, error) {
	return hpke.Open(key, KDF(), AEAD(), info, sealed)
}
