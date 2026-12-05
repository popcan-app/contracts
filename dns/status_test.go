package dns

import (
	"errors"
	"net/netip"
	"strings"
	"testing"
)

func status() Status {
	return Status{
		V: Version, Name: "k7f3q7abcd", State: NameActive, Mode: ModeDDNS, Seq: 7,
		Addresses: []Address{
			{Address: v4a, State: AddressPublished},
			{Address: v6a, State: AddressPending, Reason: ReasonUnreachable},
			{Address: v6b, State: AddressWithdrawn, Reason: ReasonWrongAnswer},
		},
	}
}

func TestStatus(t *testing.T) {
	raw, err := EncodeStatus(status())
	if err != nil {
		t.Fatal(err)
	}
	want := `{"addresses":[{"address":"1.2.3.4","state":"published"},{"address":"2a00::1","reason":"unreachable","state":"pending"},{"address":"2a00::2","reason":"wrong-answer","state":"withdrawn"}],"mode":"ddns","name":"k7f3q7abcd","seq":7,"state":"active","v":1}`
	if string(raw) != want {
		t.Fatalf("status %s", raw)
	}
	got, err := DecodeStatus(raw)
	if err != nil || len(got.Addresses) != 3 || got.Addresses[2].Reason != ReasonWrongAnswer {
		t.Fatalf("decode: %+v %v", got, err)
	}
	tests := []struct {
		name string
		mod  func(*Status)
		want error
	}{
		{"valid", func(*Status) {}, nil},
		{"no addresses", func(s *Status) { s.Addresses = []Address{} }, nil},
		{"nil addresses", func(s *Status) { s.Addresses = nil }, ErrMalformed},
		{"published with reason", func(s *Status) { s.Addresses[0].Reason = ReasonHold }, ErrMalformed},
		{"withdrawn without reason", func(s *Status) { s.Addresses[2].Reason = "" }, ErrMalformed},
		{"pending on hold", func(s *Status) { s.Addresses[1].Reason = ReasonHold }, ErrMalformed},
		{"unknown state", func(s *Status) { s.Addresses[0].State = "live" }, ErrMalformed},
		{"private address", func(s *Status) { s.Addresses[0].Address = netip.MustParseAddr("10.0.0.1") }, ErrAddress},
		{"unsorted", func(s *Status) { s.Addresses[1], s.Addresses[2] = s.Addresses[2], s.Addresses[1] }, ErrMalformed},
		{"published in cert mode", func(s *Status) { s.Mode = ModeCert }, ErrMode},
		{"withdrawn in cert mode", func(s *Status) { s.Mode, s.Addresses = ModeCert, s.Addresses[2:] }, nil},
		{"too many", func(s *Status) {
			s.Addresses = append(s.Addresses, Address{Address: netip.MustParseAddr("2a00::3"), State: AddressPending}, Address{Address: netip.MustParseAddr("2a00::4"), State: AddressPending})
		}, ErrMalformed},
		{"three published IPv4", func(s *Status) {
			s.Addresses = []Address{
				{Address: v4a, State: AddressPublished},
				{Address: v4b, State: AddressPublished},
				{Address: netip.MustParseAddr("9.9.9.9"), State: AddressPublished},
			}
		}, ErrMalformed},
		{"four IPv4", func(s *Status) {
			s.Addresses = []Address{
				{Address: v4a, State: AddressPublished},
				{Address: v4b, State: AddressPending},
				{Address: netip.MustParseAddr("8.8.8.8"), State: AddressWithdrawn, Reason: ReasonReplaced},
				{Address: netip.MustParseAddr("9.9.9.9"), State: AddressWithdrawn, Reason: ReasonReplaced},
			}
		}, ErrMalformed},
		{"published while held", func(s *Status) { s.State = NameHeld }, ErrMalformed},
		{"published while parked", func(s *Status) { s.State = NameParked }, ErrMalformed},
		{"published while pending", func(s *Status) { s.State = NamePending }, ErrMalformed},
		{"held without published", func(s *Status) { s.State, s.Addresses = NameHeld, s.Addresses[1:] }, nil},
		{"unknown name state", func(s *Status) { s.State = "gone" }, ErrMalformed},
		{"version", func(s *Status) { s.V = 2 }, ErrVersion},
		{"reserved name", func(s *Status) { s.Name = "api" }, ErrName},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := status()
			tt.mod(&s)
			if _, err := EncodeStatus(s); !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
	if _, err := DecodeStatus([]byte(strings.Replace(want, `"v":1`, `"v":1,"x":0`, 1))); !errors.Is(err, ErrMalformed) {
		t.Fatal(err)
	}
}
