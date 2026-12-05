package dns

import (
	"crypto/ed25519"
	"errors"
	"net/netip"
	"strings"
	"testing"
)

func TestUpdate(t *testing.T) {
	raw := mustUpdate(t, dnsKey, update())
	if !strings.HasPrefix(string(raw), `{"a":["1.2.3.4"],"aaaa":["2a00::1","2a00::2"],"mode":"ddns","name":"k7f3q7abcd","seq":7,"sig":"`) ||
		!strings.HasSuffix(string(raw), `","time":"2026-12-05T10:00:00Z","txt":["`+digestA+`"],"v":1}`) {
		t.Fatalf("update %s", raw)
	}
	u, err := VerifyUpdate(raw, pubOf(dnsKey))
	if err != nil {
		t.Fatal(err)
	}
	if u.Keepalive() || len(*u.A) != 1 || len(*u.AAAA) != 2 || (*u.A)[0] != v4a {
		t.Fatalf("update %+v", u)
	}
	if again := mustUpdate(t, dnsKey, u); string(again) != string(raw) {
		t.Fatal("re-signing the verified update gives other bytes")
	}
}

func TestUpdateFamilies(t *testing.T) {
	keep := Update{Name: "k7f3q7abcd", Seq: 1, Time: t0, Mode: ModeDDNS}
	raw := mustUpdate(t, dnsKey, keep)
	if strings.Contains(string(raw), `"a"`) || strings.Contains(string(raw), `"txt"`) {
		t.Fatalf("absent families written: %s", raw)
	}
	u, err := VerifyUpdate(raw, pubOf(dnsKey))
	if err != nil || !u.Keepalive() {
		t.Fatalf("keepalive: %v", err)
	}
	remove := keep
	remove.AAAA = Addrs()
	raw = mustUpdate(t, dnsKey, remove)
	if !strings.Contains(string(raw), `"aaaa":[]`) {
		t.Fatalf("empty family not written: %s", raw)
	}
	u, err = VerifyUpdate(raw, pubOf(dnsKey))
	if err != nil || u.Keepalive() || u.A != nil || u.AAAA == nil || len(*u.AAAA) != 0 {
		t.Fatalf("remove: %+v %v", u, err)
	}
}

func TestUpdateRules(t *testing.T) {
	tests := []struct {
		name string
		mod  func(*Update)
		want error
	}{
		{"valid", func(*Update) {}, nil},
		{"chosen name", func(u *Update) { u.Name = "kitchen" }, nil},
		{"reserved name", func(u *Update) { u.Name = "www" }, ErrReserved},
		{"bad name", func(u *Update) { u.Name = "Kitchen" }, ErrName},
		{"zero seq", func(u *Update) { u.Seq = 0 }, ErrMalformed},
		{"seq too large", func(u *Update) { u.Seq = MaxSeq + 1 }, ErrMalformed},
		{"unknown mode", func(u *Update) { u.Mode = "on" }, ErrMalformed},
		{"zero time", func(u *Update) { u.Time = t0.AddDate(-30, 0, 0) }, ErrMalformed},
		{"off with records", func(u *Update) { u.Mode = ModeOff }, ErrMode},
		{"off with an empty list", func(u *Update) { *u = Update{Name: u.Name, Seq: 1, Time: t0, Mode: ModeOff, A: Addrs()} }, ErrMode},
		{"off keepalive", func(u *Update) { *u = Update{Name: u.Name, Seq: 1, Time: t0, Mode: ModeOff} }, nil},
		{"cert with addresses", func(u *Update) { u.Mode = ModeCert }, ErrMode},
		{"cert with txt", func(u *Update) { u.Mode, u.A, u.AAAA = ModeCert, nil, Addrs() }, nil},
		{"three addresses", func(u *Update) { u.A = Addrs(v4a, v4b, netip.MustParseAddr("9.9.9.9")) }, ErrAddress},
		{"private address", func(u *Update) { u.A = Addrs(netip.MustParseAddr("192.168.1.10")) }, ErrAddress},
		{"carrier NAT", func(u *Update) { u.A = Addrs(netip.MustParseAddr("100.100.1.1")) }, ErrAddress},
		{"loopback", func(u *Update) { u.AAAA = Addrs(netip.MustParseAddr("::1")) }, ErrAddress},
		{"unique local", func(u *Update) { u.AAAA = Addrs(netip.MustParseAddr("fd00::1")) }, ErrAddress},
		{"teredo", func(u *Update) { u.AAAA = Addrs(netip.MustParseAddr("2001:0:4136:e378:8000:63bf:3fff:fdd2")) }, ErrAddress},
		{"6to4 of a public address", func(u *Update) { u.AAAA = Addrs(netip.MustParseAddr("2002:102:304::1")) }, ErrAddress},
		{"IPv6 in a", func(u *Update) { u.A = Addrs(v6a) }, ErrAddress},
		{"IPv4 in aaaa", func(u *Update) { u.AAAA = Addrs(v4a) }, ErrAddress},
		{"mapped IPv4 in aaaa", func(u *Update) { u.AAAA = Addrs(netip.MustParseAddr("::ffff:1.2.3.4")) }, ErrAddress},
		{"zone", func(u *Update) { u.AAAA = Addrs(v6a.WithZone("eth0")) }, ErrAddress},
		{"zero address", func(u *Update) { u.A = Addrs(netip.Addr{}) }, ErrAddress},
		{"unsorted", func(u *Update) { u.AAAA = Addrs(v6b, v6a) }, ErrMalformed},
		{"duplicate", func(u *Update) { u.A = Addrs(v4a, v4a) }, ErrMalformed},
		{"two digests", func(u *Update) { u.TXT = Values(digestA, digestB) }, nil},
		{"three digests", func(u *Update) { u.TXT = Values(digestA, digestB, "CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCA") }, ErrTXT},
		{"short digest", func(u *Update) { u.TXT = Values(digestA[:42]) }, ErrTXT},
		{"padded digest", func(u *Update) { u.TXT = Values(digestA[:42] + "=") }, ErrTXT},
		{"free text", func(u *Update) { u.TXT = Values("v=spf1 include:example.com ~all") }, ErrTXT},
		{"non-canonical digest bits", func(u *Update) { u.TXT = Values(digestA[:42] + "B") }, ErrTXT},
		{"unsorted digests", func(u *Update) { u.TXT = Values(digestB, digestA) }, ErrMalformed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := update()
			tt.mod(&u)
			if _, err := SignUpdate(dnsKey, u); !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
}

func TestUpdateAttacks(t *testing.T) {
	good := string(mustUpdate(t, dnsKey, update()))
	pub := pubOf(dnsKey)
	asKind := func(kind string) string {
		u := update()
		u.V = Version
		sig, err := signDoc(dnsKey, kind, u)
		if err != nil {
			t.Fatal(err)
		}
		u.Sig = sig
		b, _ := encode(u)
		return string(b)
	}
	small := make(ed25519.PublicKey, 32)
	small[0] = 1
	tests := []struct {
		name string
		raw  string
		key  ed25519.PublicKey
		want error
	}{
		{"valid", good, pub, nil},
		{"another name's key", good, pubOf(otherKey), ErrSignature},
		{"small-order registry key", good, small, ErrKey},
		{"signed as a claim", asKind(kindClaim), pub, ErrSignature},
		{"raised seq", strings.Replace(good, `"seq":7`, `"seq":8`, 1), pub, ErrSignature},
		{"swapped address", strings.Replace(good, `1.2.3.4`, `1.2.3.5`, 1), pub, ErrSignature},
		{"dropped family", strings.Replace(good, `"a":["1.2.3.4"],`, ``, 1), pub, ErrSignature},
		{"null family", strings.Replace(good, `"a":["1.2.3.4"]`, `"a":null`, 1), pub, ErrMalformed},
		{"non-canonical IPv6", strings.Replace(good, `2a00::1`, `2a00:0::1`, 1), pub, ErrMalformed},
		{"upper-case IPv6", strings.Replace(good, `2a00::1`, `2A00::1`, 1), pub, ErrMalformed},
		{"seq as float", strings.Replace(good, `"seq":7`, `"seq":7.0`, 1), pub, ErrMalformed},
		{"negative seq", strings.Replace(good, `"seq":7`, `"seq":-7`, 1), pub, ErrMalformed},
		{"unknown field", strings.Replace(good, `"mode"`, `"mx":[],"mode"`, 1), pub, ErrMalformed},
		{"unknown version", strings.Replace(good, `"v":1`, `"v":2`, 1), pub, ErrVersion},
		{"oversized", good + strings.Repeat(" ", MaxBody), pub, ErrTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := VerifyUpdate([]byte(tt.raw), tt.key); !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
}

func TestAccept(t *testing.T) {
	for _, tt := range []struct {
		prev, next uint64
		want       error
	}{{0, 1, nil}, {6, 7, nil}, {7, 7, ErrReplay}, {8, 7, ErrReplay}, {0, 0, ErrReplay}} {
		if err := Accept(tt.prev, tt.next); !errors.Is(err, tt.want) {
			t.Fatalf("Accept(%d, %d) = %v", tt.prev, tt.next, err)
		}
	}
}
