package dns

import (
	"errors"
	"net/netip"
	"strings"
	"testing"
)

func TestRangesTable(t *testing.T) {
	ranges := SpecialRanges()
	if len(ranges) == 0 {
		t.Fatal("the embedded table did not parse")
	}
	for _, r := range ranges {
		if r.Global {
			parent := false
			for _, o := range ranges {
				if !o.Global && o.Prefix.Bits() < r.Prefix.Bits() && o.Prefix.Overlaps(r.Prefix) {
					parent = true
				}
			}
			if !parent {
				t.Fatalf("%s is listed as global without a non-global parent; such entries change nothing", r.Prefix)
			}
		}
	}
	for _, bad := range []string{
		"10.0.0.0/8\tno\tiana\n",
		"10.0.0.1/8\tno\tiana\tPrivate\n",
		"10.0.0.0/8\tmaybe\tiana\tPrivate\n",
		"10.0.0.0/8\tno\tother\tPrivate\n",
		"10.0.0.0/8 no iana Private\n",
		"10.0.0.0/8\tno\tiana\tPrivate\n10.0.0.0/8\tno\tiana\tPrivate\n",
		"2001:DB8::/32\tno\tiana\tDocumentation\n",
	} {
		if _, err := parseRanges(bad); !errors.Is(err, ErrMalformed) {
			t.Fatalf("%q parsed", bad)
		}
	}
}

func TestPublic(t *testing.T) {
	tests := []struct {
		addr string
		want bool
	}{
		{"1.2.3.4", true},
		{"8.8.4.4", true},
		{"100.63.255.255", true},
		{"100.64.0.1", false},
		{"100.127.255.255", false},
		{"100.128.0.0", true},
		{"0.1.2.3", false},
		{"10.1.2.3", false},
		{"127.0.0.1", false},
		{"169.254.1.1", false},
		{"172.16.0.1", false},
		{"172.31.255.255", false},
		{"172.32.0.0", true},
		{"192.0.0.1", false},
		{"192.0.0.9", false},
		{"192.0.0.10", false},
		{"192.0.0.11", false},
		{"192.0.0.170", false},
		{"192.0.2.1", false},
		{"192.88.99.1", false},
		{"192.88.99.2", false},
		{"192.168.1.1", false},
		{"198.18.0.1", false},
		{"198.19.255.255", false},
		{"198.51.100.7", false},
		{"203.0.113.9", false},
		{"224.0.0.1", false},
		{"239.255.255.255", false},
		{"240.0.0.1", false},
		{"255.255.255.255", false},
		{"2a00::1", true},
		{"2600::1", true},
		{"::", false},
		{"::1", false},
		{"::ffff:1.2.3.4", false},
		{"::1.2.3.4", false},
		{"64:ff9b::102:304", false},
		{"64:ff9b:1::1", false},
		{"100::1", false},
		{"2001::1", false},
		{"2001:0:4136:e378:8000:63bf:3fff:fdd2", false},
		{"2001:1::1", false},
		{"2001:1::2", false},
		{"2001:1::3", false},
		{"2001:1::4", false},
		{"2001:2::1", false},
		{"2001:3::1", false},
		{"2001:4:112::1", false},
		{"2001:4:113::1", false},
		{"2001:10::1", false},
		{"2001:20::1", false},
		{"2001:30::1", false},
		{"2001:db8::1", false},
		{"2001:200::1", true},
		{"2002:102:304::1", false},
		{"2002:a00:1::1", false},
		{"3fff::1", false},
		{"3ffe::1", true},
		{"4000::1", false},
		{"5f00::1", false},
		{"fc00::1", false},
		{"fd12:3456::1", false},
		{"fe80::1", false},
		{"ff02::1", false},
		{"fe80::1%eth0", false},
	}
	for _, tt := range tests {
		t.Run(tt.addr, func(t *testing.T) {
			if got := Public(netip.MustParseAddr(tt.addr)); got != tt.want {
				r, _ := Special(netip.MustParseAddr(tt.addr))
				t.Fatalf("Public = %v (%s)", got, r.Name)
			}
		})
	}
	if Public(netip.Addr{}) {
		t.Fatal("zero address is public")
	}
}

func TestSixToFourRefusedWhateverItEmbeds(t *testing.T) {
	for _, s := range []string{"2002:102:304::1", "2002:a00:1::1", "2002:c0a8:101::1", "2002:7f00:1::1"} {
		a := netip.MustParseAddr(s)
		r, found := Special(a)
		if Public(a) || !found || !strings.Contains(r.Name, "6to4") {
			t.Fatalf("%s accepted or not classified as 6to4", s)
		}
	}
}

func TestCheckAddressOwnRanges(t *testing.T) {
	own := []netip.Prefix{netip.MustParsePrefix("5.6.7.0/24"), netip.MustParsePrefix("2a00::/64")}
	if err := CheckAddress(v4a, own); err != nil {
		t.Fatal(err)
	}
	for _, a := range []netip.Addr{v4b, v6a, netip.MustParseAddr("10.0.0.1")} {
		if err := CheckAddress(a, own); !errors.Is(err, ErrAddress) {
			t.Fatalf("%s: %v", a, err)
		}
	}
}
