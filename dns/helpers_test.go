package dns

import (
	"bytes"
	"crypto/ed25519"
	"net/netip"
	"testing"
	"time"
)

const phrase = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"

var t0 = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

func key(n byte) ed25519.PrivateKey { return ed25519.NewKeyFromSeed(bytes.Repeat([]byte{n}, 32)) }

func pubOf(k ed25519.PrivateKey) ed25519.PublicKey { return k.Public().(ed25519.PublicKey) }

var (
	dnsKey   = key(5)
	otherKey = key(6)
	v4a      = netip.MustParseAddr("1.2.3.4")
	v4b      = netip.MustParseAddr("5.6.7.8")
	v6a      = netip.MustParseAddr("2a00::1")
	v6b      = netip.MustParseAddr("2a00::2")
	digestA  = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	digestB  = "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBA"
)

func keyText(t testing.TB, k ed25519.PrivateKey) string {
	t.Helper()
	s, err := EncodeKey(pubOf(k))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func update() Update {
	return Update{Name: "k7f3q7abcd", Seq: 7, Time: t0, Mode: ModeDDNS, A: Addrs(v4a), AAAA: Addrs(v6a, v6b), TXT: Values(digestA)}
}

func mustUpdate(t testing.TB, k ed25519.PrivateKey, u Update) []byte {
	t.Helper()
	b, err := SignUpdate(k, u)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func claim() Claim { return Claim{Time: t0} }

func mustClaim(t testing.TB, k ed25519.PrivateKey, c Claim) []byte {
	t.Helper()
	b, err := SignClaim(k, c)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func probe() Probe {
	p := Probe{Name: "k7f3q7abcd", Addr: v4a, Port: ProbePort}
	for i := range p.Nonce {
		p.Nonce[i] = byte(i)
		p.Edge[i] = byte(0xe0 + i%16)
	}
	return p
}

func mustProbe(t testing.TB, k ed25519.PrivateKey, p Probe) []byte {
	t.Helper()
	b, err := SignProbe(k, p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
