package dns

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestGenerateName(t *testing.T) {
	got, err := GenerateName(bytes.NewReader([]byte{0, 1, 2, 31, 32, 255, 26, 27, 30, 7}))
	if err != nil || got != "abc7a7236h" {
		t.Fatalf("got %q, %v", got, err)
	}
	if !IsGenerated(got) || CheckName(got) != nil {
		t.Fatal("generated name is not valid")
	}
	if _, err := GenerateName(bytes.NewReader([]byte{1, 2})); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
	if _, err := GenerateName(nil); !errors.Is(err, ErrInvalid) {
		t.Fatal(err)
	}
}

func TestCheckChosen(t *testing.T) {
	tests := []struct {
		name string
		want error
	}{
		{"kitchen", nil},
		{"my-can-2", nil},
		{"abc", nil},
		{strings.Repeat("a", 63), nil},
		{"ab", ErrName},
		{strings.Repeat("a", 64), ErrName},
		{"-abc", ErrName},
		{"abc-", ErrName},
		{"xn--80ak6aa92e", ErrName},
		{"ab--c", ErrName},
		{"Kitchen", ErrName},
		{"kit_chen", ErrName},
		{"kit.chen", ErrName},
		{"kitchén", ErrName},
		{"k7f3q7abcd", ErrName},
		{"www", ErrReserved},
		{"_psl", ErrName},
		{"mta-sts", ErrReserved},
		{"autodiscover", ErrReserved},
		{"wpad", ErrReserved},
		{"localhost", ErrReserved},
		{"smtp", ErrReserved},
		{"ns3", ErrReserved},
		{"ns42", ErrReserved},
		{"login", ErrReserved},
		{"ipv4", ErrReserved},
		{"relay1", ErrReserved},
		{"relay-12", ErrReserved},
		{"edge7", ErrReserved},
		{"pop3", ErrReserved},
		{"relaying", nil},
		{"edgewood", nil},
		{"nsfw-cans", nil},
		{"popcan", ErrReserved},
		{"status", ErrReserved},
		{"", ErrName},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := CheckChosen(tt.name); !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
	for _, r := range Reserved() {
		if CheckName(r) == nil {
			t.Fatalf("reserved %q accepted", r)
		}
	}
}

func TestNormalizeName(t *testing.T) {
	if got, err := NormalizeName("My-Can"); err != nil || got != "my-can" {
		t.Fatalf("got %q, %v", got, err)
	}
	for _, bad := range []string{"WWW", "K7F3Q7ABCD", "my can", strings.Repeat("A", 64)} {
		if _, err := NormalizeName(bad); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
}

func TestReservedGeneratedShape(t *testing.T) {
	for _, n := range []string{"openpgpkey", "autoconfig", "postmaster", "hostmaster", "relay23456"} {
		if !IsGenerated(n) {
			t.Fatalf("%q is not of the generated shape", n)
		}
		if err := CheckName(n); !errors.Is(err, ErrReserved) {
			t.Fatalf("%q: got %v, want ErrReserved", n, err)
		}
	}
	entropy := []byte("openpgpkey")
	for i, c := range entropy {
		entropy[i] = byte(strings.IndexByte(nameAlphabet, c))
	}
	next := []byte{0, 1, 2, 31, 32, 255, 26, 27, 30, 7}
	got, err := GenerateName(bytes.NewReader(append(append([]byte(nil), entropy...), next...)))
	if err != nil || got != "abc7a7236h" {
		t.Fatalf("got %q, %v; want the next draw after a reserved one", got, err)
	}
	if _, err := GenerateName(bytes.NewReader(bytes.Repeat(entropy, 64))); !errors.Is(err, ErrReserved) {
		t.Fatalf("a reader that only yields reserved names: %v", err)
	}
}

func TestReservedListIsSyntacticallyValid(t *testing.T) {
	for _, r := range Reserved() {
		if !IsGenerated(r) {
			if err := CheckChosen(r); !errors.Is(err, ErrReserved) {
				t.Fatalf("%q: %v; an entry the syntax already refuses protects nothing", r, err)
			}
		}
	}
}

func TestNameFromHost(t *testing.T) {
	tests := []struct {
		host string
		want string
		err  error
	}{
		{"kitchen.cans.page", "kitchen", nil},
		{"Kitchen.CANS.page.", "kitchen", nil},
		{"k7f3q7abcd.cans.page", "k7f3q7abcd", nil},
		{"ABCDEFGHIJ.cans.page", "abcdefghij", nil},
		{"kitchen", "", ErrName},
		{"cans.page", "", ErrName},
		{".cans.page", "", ErrName},
		{"a.kitchen.cans.page", "", ErrName},
		{"kitchen.cans.page..", "", ErrName},
		{"kitchen.cans.pages", "", ErrName},
		{"kitchenxcans.page", "", ErrName},
		{"www.cans.page", "", ErrReserved},
		{"kitchen.example.com", "", ErrName},
		{"", "", ErrName},
		{strings.Repeat("a", 300) + ".cans.page", "", ErrName},
	}
	for _, tt := range tests {
		t.Run(tt.host, func(t *testing.T) {
			got, err := NameFromHost(tt.host)
			if got != tt.want || !errors.Is(err, tt.err) {
				t.Fatalf("got %q, %v; want %q, %v", got, err, tt.want, tt.err)
			}
		})
	}
}
