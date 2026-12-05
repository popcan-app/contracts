package relay

import (
	"crypto/ed25519"
	"time"

	"github.com/popcan-app/contracts/id"
)

const (
	MaxIssuers = 1024

	issuerBody = 1 + keyIDSize + ed25519.PublicKeySize + 2*timeSize
	issuerSize = issuerBody + sigSize
)

type Issuer struct {
	KeyID     KeyID
	PublicKey ed25519.PublicKey
	NotBefore time.Time
	NotAfter  time.Time
}

func (i Issuer) ValidAt(now time.Time, skew time.Duration) error {
	if err := checkSkew(skew); err != nil {
		return err
	}
	if now.Add(skew).Before(i.NotBefore) || !now.Add(-skew).Before(i.NotAfter) {
		return ErrIssuer
	}
	return nil
}

func CertifyIssuer(core ed25519.PrivateKey, i Issuer) (string, error) {
	if _, err := checkPrivate(core); err != nil {
		return "", err
	}
	if len(i.PublicKey) != ed25519.PublicKeySize || id.WeakKey(i.PublicKey) {
		return "", ErrKey
	}
	want := KeyIDOf(i.PublicKey)
	if i.KeyID != (KeyID{}) && i.KeyID != want {
		return "", ErrInvalid
	}
	nb, ok1 := wholeSecond(i.NotBefore)
	na, ok2 := wholeSecond(i.NotAfter)
	if !ok1 || !ok2 {
		return "", ErrInvalid
	}
	if !na.After(nb) {
		return "", ErrLifetime
	}
	body := make([]byte, 0, issuerSize)
	body = append(body, Version)
	body = append(body, want[:]...)
	body = append(body, i.PublicKey...)
	body = putTime(body, nb)
	body = putTime(body, na)
	return seal(core, ContextIssuer, body), nil
}

func ParseIssuer(cert string, core ed25519.PublicKey) (Issuer, error) {
	raw, err := decodeText(cert, issuerSize)
	if err != nil {
		return Issuer{}, err
	}
	if err := verifySig(core, ContextIssuer, raw); err != nil {
		return Issuer{}, err
	}
	p := raw[1:]
	kid := KeyID(p[:keyIDSize])
	p = p[keyIDSize:]
	pub := ed25519.PublicKey(append([]byte(nil), p[:ed25519.PublicKeySize]...))
	p = p[ed25519.PublicKeySize:]
	nb, ok1 := getTime(p)
	na, ok2 := getTime(p[timeSize:])
	switch {
	case id.WeakKey(pub):
		return Issuer{}, ErrKey
	case kid != KeyIDOf(pub), !ok1, !ok2:
		return Issuer{}, ErrMalformed
	case !na.After(nb):
		return Issuer{}, ErrLifetime
	}
	return Issuer{KeyID: kid, PublicKey: pub, NotBefore: nb, NotAfter: na}, nil
}

func VerifyIssuer(cert string, core ed25519.PublicKey, now time.Time) (Issuer, error) {
	i, err := ParseIssuer(cert, core)
	if err != nil {
		return Issuer{}, err
	}
	if err := i.ValidAt(now, DefaultSkew); err != nil {
		return Issuer{}, err
	}
	return i, nil
}

type Issuers struct {
	byID map[KeyID]Issuer
	skew time.Duration
}

func NewIssuers(core ed25519.PublicKey, certs []string, skew time.Duration) (*Issuers, error) {
	if err := checkSkew(skew); err != nil {
		return nil, err
	}
	if len(core) != ed25519.PublicKeySize || id.WeakKey(core) {
		return nil, ErrKey
	}
	if len(certs) > MaxIssuers {
		return nil, ErrTooLarge
	}
	s := &Issuers{byID: make(map[KeyID]Issuer, len(certs)), skew: skew}
	for _, c := range certs {
		i, err := ParseIssuer(c, core)
		if err != nil {
			return nil, err
		}
		if _, dup := s.byID[i.KeyID]; dup {
			return nil, ErrDuplicate
		}
		s.byID[i.KeyID] = i
	}
	return s, nil
}

func (s *Issuers) Len() int {
	if s == nil {
		return 0
	}
	return len(s.byID)
}

func (s *Issuers) Skew() time.Duration {
	if s == nil {
		return 0
	}
	return s.skew
}

func (s *Issuers) Lookup(k KeyID) (Issuer, bool) {
	if s == nil {
		return Issuer{}, false
	}
	i, ok := s.byID[k]
	return i, ok
}
