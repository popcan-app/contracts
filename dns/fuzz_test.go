package dns

import (
	"bytes"
	"net/netip"
	"testing"
)

func FuzzVerifyClaim(f *testing.F) {
	f.Add(mustClaim(f, dnsKey, claim()))
	f.Add([]byte(`{}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		c, err := VerifyClaim(b)
		if err != nil {
			return
		}
		if c.DNSKey != keyText(t, dnsKey) {
			return
		}
		if again, err := SignClaim(dnsKey, c); err != nil || !bytes.Equal(again, b) {
			t.Fatal("accepted claim is not the canonical form of its fields")
		}
	})
}

func FuzzDecodeUpdate(f *testing.F) {
	f.Add(mustUpdate(f, dnsKey, update()))
	f.Add(mustUpdate(f, dnsKey, Update{Name: "kitchen", Seq: 1, Time: t0, Mode: ModeCert, AAAA: Addrs()}))
	f.Add([]byte(`{"v":1}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		u, err := DecodeUpdate(b)
		if err != nil {
			return
		}
		if again, err := encode(u); err != nil || !bytes.Equal(again, b) {
			t.Fatal("accepted update does not round-trip")
		}
		if _, err := VerifyUpdate(b, pubOf(dnsKey)); err != nil {
			return
		}
		if again, err := SignUpdate(dnsKey, u); err != nil || !bytes.Equal(again, b) {
			t.Fatal("accepted signed update is not canonical")
		}
	})
}

func FuzzDecodeClaimAnswer(f *testing.F) {
	f.Add([]byte(`{"name":"k7f3q7abcd","state":"active"}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		a, err := DecodeClaimAnswer(b)
		if err != nil {
			return
		}
		if again, err := EncodeClaimAnswer(a); err != nil || !bytes.Equal(again, b) {
			t.Fatal("accepted answer does not round-trip")
		}
	})
}

func FuzzDecodeProbeReply(f *testing.F) {
	f.Add(mustProbe(f, dnsKey, probe()))
	f.Add([]byte(`{"sig":"","v":1}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		sig, err := DecodeProbeReply(b)
		if err != nil {
			return
		}
		if len(sig) != 64 {
			t.Fatal("signature length")
		}
		_ = VerifyProbe(b, pubOf(dnsKey), probe())
	})
}

func FuzzParseProbeMessage(f *testing.F) {
	msg, _ := ProbeMessage(probe())
	f.Add(msg)
	f.Add(mustUpdate(f, dnsKey, update()))
	f.Fuzz(func(t *testing.T, b []byte) {
		p, err := ParseProbeMessage(b)
		if err != nil {
			return
		}
		if again, err := ProbeMessage(p); err != nil || !bytes.Equal(again, b) {
			t.Fatal("accepted probe message does not round-trip")
		}
	})
}

func FuzzParseProbeQuery(f *testing.F) {
	q, _ := EncodeProbeQuery(probe())
	f.Add("k7f3q7abcd", q)
	f.Add("kitchen", "addr=1.2.3.4")
	f.Fuzz(func(t *testing.T, name, q string) {
		p, err := ParseProbeQuery(name, q)
		if err != nil {
			return
		}
		if again, err := EncodeProbeQuery(p); err != nil || again != q {
			t.Fatal("accepted query does not round-trip")
		}
	})
}

func FuzzDecodeStatus(f *testing.F) {
	raw, _ := EncodeStatus(status())
	f.Add(raw)
	f.Fuzz(func(t *testing.T, b []byte) {
		s, err := DecodeStatus(b)
		if err != nil {
			return
		}
		if again, err := EncodeStatus(s); err != nil || !bytes.Equal(again, b) {
			t.Fatal("accepted status does not round-trip")
		}
	})
}

func FuzzNames(f *testing.F) {
	f.Add("kitchen")
	f.Add("XN--abc")
	f.Fuzz(func(t *testing.T, s string) {
		n, err := NormalizeName(s)
		if err != nil {
			return
		}
		if CheckName(n) != nil || IsGenerated(n) {
			t.Fatal("normalized name is not a valid chosen name")
		}
	})
}

func FuzzNameFromHost(f *testing.F) {
	f.Add("kitchen.cans.page")
	f.Add("K7F3Q7ABCD.cans.page.")
	f.Add("a.b.cans.page")
	f.Fuzz(func(t *testing.T, host string) {
		n, err := NameFromHost(host)
		if err != nil {
			return
		}
		if CheckName(n) != nil {
			t.Fatal("name from host is not a valid name")
		}
		if again, err := NameFromHost(n + "." + Domain); err != nil || again != n {
			t.Fatal("name does not round-trip through its host")
		}
	})
}

func FuzzParseKeyAndNonce(f *testing.F) {
	f.Add(keyText(f, dnsKey))
	f.Fuzz(func(t *testing.T, s string) {
		if pub, err := ParseKey(s); err == nil {
			if again, _ := EncodeKey(pub); again != s {
				t.Fatal("key does not round-trip")
			}
		}
		if n, err := ParseNonce(s); err == nil && EncodeNonce(n) != s {
			t.Fatal("nonce does not round-trip")
		}
	})
}

func FuzzPublic(f *testing.F) {
	f.Add([]byte{1, 2, 3, 4})
	f.Add(make([]byte, 16))
	f.Fuzz(func(t *testing.T, b []byte) {
		a, ok := netip.AddrFromSlice(b)
		if !ok {
			return
		}
		if Public(a) && (a.IsPrivate() || a.IsLoopback() || a.IsMulticast() || a.IsLinkLocalUnicast() || a.IsUnspecified()) {
			t.Fatal("a non-public address passed")
		}
	})
}
