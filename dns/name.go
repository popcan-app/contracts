package dns

import (
	"io"
	"slices"
	"strings"
)

const (
	Domain        = "cans.page"
	GeneratedLen  = 10
	MinChosenLen  = 3
	MaxChosenLen  = 63
	nameAlphabet  = "abcdefghijklmnopqrstuvwxyz234567"
	acePrefix     = "xn--"
	reservedHyphs = "--"
)

const maxDraws = 8

func Reserved() []string {
	return []string{
		"www", "api", "admin", "login", "status", "pay", "popcan", "portal", "cannery", "relay", "edge", "acme",
		"ip4", "ip6", "ipv4", "ipv6", "ns1", "ns2", "dns", "mail", "smtp", "imap", "pop",
		"mta-sts", "autodiscover", "autoconfig", "openpgpkey", "wpad", "isatap", "localhost",
		"postmaster", "hostmaster",
	}
}

func InfraPrefixes() []string {
	return []string{"ns", "dns", "mx", "ip", "ipv", "smtp", "imap", "pop", "relay", "edge"}
}

func IsReserved(name string) bool {
	if slices.Contains(Reserved(), name) {
		return true
	}
	for _, p := range InfraPrefixes() {
		if rest, ok := strings.CutPrefix(name, p); ok && rest != "" && strings.Trim(rest, "0123456789-") == "" {
			return true
		}
	}
	return false
}

func GenerateName(r io.Reader) (string, error) {
	if r == nil {
		return "", ErrInvalid
	}
	for range maxDraws {
		var b [GeneratedLen]byte
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return "", ErrInvalid
		}
		out := make([]byte, GeneratedLen)
		for i, v := range b {
			out[i] = nameAlphabet[v&31]
		}
		if name := string(out); !IsReserved(name) {
			return name, nil
		}
	}
	return "", ErrReserved
}

func IsGenerated(name string) bool {
	if len(name) != GeneratedLen {
		return false
	}
	for i := range len(name) {
		if strings.IndexByte(nameAlphabet, name[i]) < 0 {
			return false
		}
	}
	return true
}

func NormalizeName(s string) (string, error) {
	if len(s) > MaxChosenLen {
		return "", ErrName
	}
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	name := string(b)
	if err := CheckChosen(name); err != nil {
		return "", err
	}
	return name, nil
}

func CheckChosen(name string) error {
	if len(name) < MinChosenLen || len(name) > MaxChosenLen {
		return ErrName
	}
	for i := range len(name) {
		c := name[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return ErrName
		}
	}
	switch {
	case name[0] == '-' || name[len(name)-1] == '-':
		return ErrName
	case strings.HasPrefix(name, acePrefix), len(name) >= 4 && name[2:4] == reservedHyphs:
		return ErrName
	case IsGenerated(name):
		return ErrName
	case IsReserved(name):
		return ErrReserved
	}
	return nil
}

func CheckName(name string) error {
	if IsGenerated(name) {
		if IsReserved(name) {
			return ErrReserved
		}
		return nil
	}
	return CheckChosen(name)
}

func NameFromHost(host string) (string, error) {
	if len(host) > MaxChosenLen+len(Domain)+2 {
		return "", ErrName
	}
	b := []byte(host)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	h := strings.TrimSuffix(string(b), ".")
	label, ok := strings.CutSuffix(h, "."+Domain)
	if !ok || label == "" || strings.Contains(label, ".") {
		return "", ErrName
	}
	if err := CheckName(label); err != nil {
		return "", err
	}
	return label, nil
}
