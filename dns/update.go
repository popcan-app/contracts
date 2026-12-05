package dns

import (
	"crypto/ed25519"
	"net/netip"
	"slices"
	"time"
)

const (
	PathRecords = "/v2/dns/records"

	MaxPerFamily = 2
	MaxTXT       = 2
	MaxSeq       = 1<<53 - 1
	ACMELabel    = "_acme-challenge"
)

type Mode string

const (
	ModeOff  Mode = "off"
	ModeCert Mode = "cert"
	ModeDDNS Mode = "ddns"
)

func Modes() []Mode { return []Mode{ModeOff, ModeCert, ModeDDNS} }

type Update struct {
	V    int           `json:"v"`
	Name string        `json:"name"`
	Seq  uint64        `json:"seq"`
	Time time.Time     `json:"time"`
	Mode Mode          `json:"mode"`
	A    *[]netip.Addr `json:"a,omitempty"`
	AAAA *[]netip.Addr `json:"aaaa,omitempty"`
	TXT  *[]string     `json:"txt,omitempty"`
	Sig  string        `json:"sig,omitempty"`
}

func Addrs(a ...netip.Addr) *[]netip.Addr {
	out := append([]netip.Addr{}, a...)
	return &out
}

func Values(v ...string) *[]string {
	out := append([]string{}, v...)
	return &out
}

func (u Update) Keepalive() bool { return u.A == nil && u.AAAA == nil && u.TXT == nil }

func SignUpdate(priv ed25519.PrivateKey, u Update) ([]byte, error) {
	if _, err := publicOf(priv); err != nil {
		return nil, err
	}
	u.V, u.Sig = Version, ""
	if err := u.validate(); err != nil {
		return nil, err
	}
	sig, err := signDoc(priv, kindRecords, u)
	if err != nil {
		return nil, err
	}
	u.Sig = sig
	return encode(u)
}

func DecodeUpdate(raw []byte) (Update, error) {
	var u Update
	if err := decodeCanonical(raw, MaxBody, &u); err != nil {
		return Update{}, err
	}
	if u.V != Version {
		return Update{}, ErrVersion
	}
	if err := u.validate(); err != nil {
		return Update{}, err
	}
	if err := sameEncoding(raw, u); err != nil {
		return Update{}, err
	}
	return u, nil
}

func VerifyUpdate(raw []byte, key ed25519.PublicKey) (Update, error) {
	u, err := DecodeUpdate(raw)
	if err != nil {
		return Update{}, err
	}
	unsigned := u
	unsigned.Sig = ""
	if err := verifyDoc(key, kindRecords, unsigned, u.Sig); err != nil {
		return Update{}, err
	}
	return u, nil
}

func Accept(prev, next uint64) error {
	if next <= prev {
		return ErrReplay
	}
	return nil
}

func (u Update) validate() error {
	if err := CheckName(u.Name); err != nil {
		return err
	}
	if u.Seq < 1 || u.Seq > MaxSeq || !timeOK(u.Time) || !slices.Contains(Modes(), u.Mode) {
		return ErrMalformed
	}
	switch u.Mode {
	case ModeOff:
		if !u.Keepalive() {
			return ErrMode
		}
	case ModeCert:
		if (u.A != nil && len(*u.A) > 0) || (u.AAAA != nil && len(*u.AAAA) > 0) {
			return ErrMode
		}
	}
	if u.A != nil {
		if err := checkFamily(*u.A, true); err != nil {
			return err
		}
	}
	if u.AAAA != nil {
		if err := checkFamily(*u.AAAA, false); err != nil {
			return err
		}
	}
	if u.TXT != nil {
		if err := checkTXT(*u.TXT); err != nil {
			return err
		}
	}
	return nil
}

func checkFamily(list []netip.Addr, v4 bool) error {
	if len(list) > MaxPerFamily {
		return ErrAddress
	}
	for i, a := range list {
		if !a.IsValid() || a.Is4() != v4 || !Public(a) {
			return ErrAddress
		}
		if i > 0 && list[i-1].Compare(a) >= 0 {
			return ErrMalformed
		}
	}
	return nil
}

func checkTXT(values []string) error {
	if len(values) > MaxTXT {
		return ErrTXT
	}
	for i, v := range values {
		if _, err := decodeB64(v, 32); err != nil {
			return ErrTXT
		}
		if i > 0 && values[i-1] >= v {
			return ErrMalformed
		}
	}
	return nil
}
