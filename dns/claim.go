package dns

import (
	"crypto/ed25519"
	"slices"
	"time"
)

const (
	PathClaims = "/v2/dns/claims"

	MinVoucher = 16
	MaxVoucher = 512
)

type NameState string

const (
	NameActive  NameState = "active"
	NamePending NameState = "pending"
	NameHeld    NameState = "held"
	NameParked  NameState = "parked"
)

func NameStates() []NameState { return []NameState{NameActive, NamePending, NameHeld, NameParked} }

type Claim struct {
	V       int       `json:"v"`
	DNSKey  string    `json:"dnsKey"`
	Name    string    `json:"name,omitempty"`
	Voucher string    `json:"voucher,omitempty"`
	Time    time.Time `json:"time"`
	Sig     string    `json:"sig,omitempty"`
}

type ClaimAnswer struct {
	Name  string    `json:"name"`
	State NameState `json:"state"`
}

func SignClaim(priv ed25519.PrivateKey, c Claim) ([]byte, error) {
	pub, err := publicOf(priv)
	if err != nil {
		return nil, err
	}
	key, err := EncodeKey(pub)
	if err != nil {
		return nil, err
	}
	if c.DNSKey != "" && c.DNSKey != key {
		return nil, ErrInvalid
	}
	c.V, c.DNSKey, c.Sig = Version, key, ""
	if err := c.validate(); err != nil {
		return nil, err
	}
	if c.Sig, err = signDoc(priv, kindClaim, c); err != nil {
		return nil, err
	}
	return encode(c)
}

func VerifyClaim(raw []byte) (Claim, error) {
	var c Claim
	if err := decodeCanonical(raw, MaxBody, &c); err != nil {
		return Claim{}, err
	}
	if c.V != Version {
		return Claim{}, ErrVersion
	}
	if err := c.validate(); err != nil {
		return Claim{}, err
	}
	if err := sameEncoding(raw, c); err != nil {
		return Claim{}, err
	}
	pub, err := ParseKey(c.DNSKey)
	if err != nil {
		return Claim{}, err
	}
	unsigned := c
	unsigned.Sig = ""
	if err := verifyDoc(pub, kindClaim, unsigned, c.Sig); err != nil {
		return Claim{}, err
	}
	return c, nil
}

func (c Claim) Key() (ed25519.PublicKey, error) { return ParseKey(c.DNSKey) }

func (c Claim) validate() error {
	if _, err := ParseKey(c.DNSKey); err != nil {
		return err
	}
	if !timeOK(c.Time) {
		return ErrMalformed
	}
	if (c.Name == "") != (c.Voucher == "") {
		return ErrInvalid
	}
	if c.Name != "" {
		if err := CheckChosen(c.Name); err != nil {
			return err
		}
		if len(c.Voucher) < MinVoucher || len(c.Voucher) > MaxVoucher || !urlSafe(c.Voucher) {
			return ErrMalformed
		}
	}
	return nil
}

func EncodeClaimAnswer(a ClaimAnswer) ([]byte, error) {
	if err := a.validate(); err != nil {
		return nil, err
	}
	return encode(a)
}

func DecodeClaimAnswer(raw []byte) (ClaimAnswer, error) {
	var a ClaimAnswer
	if err := decodeCanonical(raw, MaxBody, &a); err != nil {
		return ClaimAnswer{}, err
	}
	if err := a.validate(); err != nil {
		return ClaimAnswer{}, err
	}
	if err := sameEncoding(raw, a); err != nil {
		return ClaimAnswer{}, err
	}
	return a, nil
}

func (a ClaimAnswer) validate() error {
	if err := CheckName(a.Name); err != nil {
		return err
	}
	if !nameStateOK(a.State) {
		return ErrMalformed
	}
	return nil
}

func nameStateOK(s NameState) bool { return slices.Contains(NameStates(), s) }
