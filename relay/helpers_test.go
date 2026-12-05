package relay

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/binary"
	"testing"
	"time"

	"github.com/popcan-app/contracts/id"
)

var t0 = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

func key(n byte) ed25519.PrivateKey { return ed25519.NewKeyFromSeed(bytes.Repeat([]byte{n}, 32)) }

func pubOf(k ed25519.PrivateKey) ed25519.PublicKey { return k.Public().(ed25519.PublicKey) }

func endpoint(n byte) EndpointID { return EndpointID(pubOf(key(n))) }

var (
	coreKey     = key(1)
	edgeKey     = key(2)
	otherKey    = key(3)
	endpointKey = key(4)
	smallOrder  = EndpointID{0x01}
)

func rawSign(priv ed25519.PrivateKey, context string, body []byte) string {
	sig := ed25519.Sign(priv, id.Framed(context, body))
	return base64.RawURLEncoding.EncodeToString(append(append([]byte(nil), body...), sig...))
}

func decodeRaw(t *testing.T, s string) []byte {
	t.Helper()
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func ticketBodyOf(v byte, e EndpointID, iat, exp uint64, kid KeyID) []byte {
	b := []byte{v}
	b = append(b, e[:]...)
	b = binary.BigEndian.AppendUint64(b, iat)
	b = binary.BigEndian.AppendUint64(b, exp)
	return append(b, kid[:]...)
}

func issuerBodyOf(kid KeyID, pub []byte, nb, na uint64) []byte {
	b := []byte{Version}
	b = append(b, kid[:]...)
	b = append(b, pub...)
	b = binary.BigEndian.AppendUint64(b, nb)
	return binary.BigEndian.AppendUint64(b, na)
}

func edgeIssuer() Issuer {
	return Issuer{PublicKey: pubOf(edgeKey), NotBefore: t0.Add(-24 * time.Hour), NotAfter: t0.Add(365 * 24 * time.Hour)}
}

func mustCert(t testing.TB, core ed25519.PrivateKey, i Issuer) string {
	t.Helper()
	c, err := CertifyIssuer(core, i)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func mustIssuers(t testing.TB, skew time.Duration, certs ...string) *Issuers {
	t.Helper()
	s, err := NewIssuers(pubOf(coreKey), certs, skew)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func claims() Claims {
	return Claims{EndpointID: EndpointID(pubOf(endpointKey)), IssuedAt: t0, ExpiresAt: t0.Add(Lifetime)}
}

func mustIssue(t testing.TB, k ed25519.PrivateKey, c Claims) string {
	t.Helper()
	s, err := Issue(k, c)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func addL(sig []byte) []byte {
	l := [32]byte{0xed, 0xd3, 0xf5, 0x5c, 0x1a, 0x63, 0x12, 0x58, 0xd6, 0x9c, 0xf7, 0xa2, 0xde, 0xf9, 0xde, 0x14, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x10}
	out := append([]byte(nil), sig...)
	carry := 0
	for i := range 32 {
		v := int(out[32+i]) + int(l[i]) + carry
		out[32+i] = byte(v)
		carry = v >> 8
	}
	return out
}
