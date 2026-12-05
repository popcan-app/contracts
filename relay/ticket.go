package relay

import (
	"crypto/ed25519"
	"time"

	"github.com/popcan-app/contracts/id"
)

const (
	Lifetime    = 30 * 24 * time.Hour
	MaxLifetime = 31 * 24 * time.Hour

	ticketBody = 1 + 32 + 2*timeSize + keyIDSize
	ticketSize = ticketBody + sigSize
)

type Claims struct {
	EndpointID EndpointID
	IssuedAt   time.Time
	ExpiresAt  time.Time
	Issuer     KeyID
}

func (c Claims) RenewAt() time.Time {
	secs := int64(c.ExpiresAt.Sub(c.IssuedAt) / time.Second)
	return c.IssuedAt.Add(time.Duration(secs*2/3) * time.Second)
}

func Issue(key ed25519.PrivateKey, c Claims) (string, error) {
	pub, err := checkPrivate(key)
	if err != nil {
		return "", err
	}
	kid := KeyIDOf(pub)
	if c.Issuer != (KeyID{}) && c.Issuer != kid {
		return "", ErrInvalid
	}
	if id.WeakKey(c.EndpointID[:]) {
		return "", ErrKey
	}
	iat, ok1 := wholeSecond(c.IssuedAt)
	exp, ok2 := wholeSecond(c.ExpiresAt)
	if !ok1 || !ok2 {
		return "", ErrInvalid
	}
	if !validLifetime(iat, exp) {
		return "", ErrLifetime
	}
	body := make([]byte, 0, ticketSize)
	body = append(body, Version)
	body = append(body, c.EndpointID[:]...)
	body = putTime(body, iat)
	body = putTime(body, exp)
	body = append(body, kid[:]...)
	return seal(key, ContextTicket, body), nil
}

func Verify(token string, issuers *Issuers, now time.Time) (Claims, error) {
	raw, err := decodeText(token, ticketSize)
	if err != nil {
		return Claims{}, err
	}
	p := raw[1:]
	var c Claims
	copy(c.EndpointID[:], p[:32])
	p = p[32:]
	iat, ok1 := getTime(p)
	exp, ok2 := getTime(p[timeSize:])
	c.Issuer = KeyID(p[2*timeSize:])
	iss, found := issuers.Lookup(c.Issuer)
	if !found {
		return Claims{}, ErrUnknownIssuer
	}
	if err := verifySig(iss.PublicKey, ContextTicket, raw); err != nil {
		return Claims{}, err
	}
	switch {
	case !ok1 || !ok2:
		return Claims{}, ErrMalformed
	case id.WeakKey(c.EndpointID[:]):
		return Claims{}, ErrKey
	case !validLifetime(iat, exp):
		return Claims{}, ErrLifetime
	}
	c.IssuedAt, c.ExpiresAt = iat, exp
	skew := issuers.Skew()
	if err := iss.ValidAt(now, skew); err != nil {
		return Claims{}, err
	}
	if iat.Add(skew).Before(iss.NotBefore) || !iat.Add(-skew).Before(iss.NotAfter) {
		return Claims{}, ErrIssuer
	}
	if now.Add(skew).Before(iat) {
		return Claims{}, ErrNotYetValid
	}
	if !now.Add(-skew).Before(exp) {
		return Claims{}, ErrExpired
	}
	return c, nil
}

func validLifetime(iat, exp time.Time) bool {
	d := exp.Sub(iat)
	return d > 0 && d <= MaxLifetime
}
