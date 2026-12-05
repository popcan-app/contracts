package relay

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/popcan-app/contracts/sign"
)

func TestContextsAreRegistered(t *testing.T) {
	for _, c := range []string{ContextTicket, ContextIssuer, ContextRequest} {
		if !sign.Known(c) {
			t.Fatalf("context %q is not in sign.Contexts", c)
		}
	}
}

func TestSizes(t *testing.T) {
	tok := mustIssue(t, edgeKey, claims())
	cert := mustCert(t, coreKey, edgeIssuer())
	req, err := SignRequest(endpointKey, t0)
	if err != nil {
		t.Fatal(err)
	}
	for name, s := range map[string]string{"ticket": tok, "cert": cert, "request": req} {
		if len(s) > MaxText {
			t.Fatalf("%s is %d bytes", name, len(s))
		}
	}
}

func TestIssueVerify(t *testing.T) {
	iss := mustIssuers(t, DefaultSkew, mustCert(t, coreKey, edgeIssuer()))
	c := claims()
	tok := mustIssue(t, edgeKey, c)
	got, err := Verify(tok, iss, t0.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	c.Issuer = KeyIDOf(pubOf(edgeKey))
	if got != c {
		t.Fatalf("claims differ: %+v", got)
	}
	if tok2 := mustIssue(t, edgeKey, got); tok2 != tok {
		t.Fatal("issuing the verified claims again gives another token")
	}
}

func TestVerifyAttacks(t *testing.T) {
	edge := edgeIssuer()
	iss := mustIssuers(t, DefaultSkew, mustCert(t, coreKey, edge))
	kid := KeyIDOf(pubOf(edgeKey))
	good := mustIssue(t, edgeKey, claims())
	raw := decodeRaw(t, good)
	now := t0.Add(time.Hour)
	iat, exp := uint64(t0.Unix()), uint64(t0.Add(Lifetime).Unix())
	ep := EndpointID(pubOf(endpointKey))

	flip := func(i int) string {
		b := append([]byte(nil), raw...)
		b[i] ^= 1
		return base64.RawURLEncoding.EncodeToString(b)
	}
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	lastBits := good[:len(good)-1] + string(alphabet[strings.IndexByte(alphabet, good[len(good)-1])|1])

	tests := []struct {
		name  string
		token string
		iss   *Issuers
		now   time.Time
		want  error
	}{
		{"valid", good, iss, now, nil},
		{"valid at issue time minus skew", good, iss, t0.Add(-DefaultSkew), nil},
		{"not yet valid", good, iss, t0.Add(-DefaultSkew - time.Second), ErrNotYetValid},
		{"valid within skew after expiry", good, iss, t0.Add(Lifetime + DefaultSkew - time.Second), nil},
		{"expired", good, iss, t0.Add(Lifetime + DefaultSkew), ErrExpired},
		{"no issuers", good, nil, now, ErrUnknownIssuer},
		{"unknown issuer", good, mustIssuers(t, DefaultSkew), now, ErrUnknownIssuer},
		{"issuer expired", good, mustIssuers(t, 0, mustCert(t, coreKey, Issuer{PublicKey: edge.PublicKey, NotBefore: t0.Add(-time.Hour), NotAfter: t0.Add(30 * time.Minute)})), now, ErrIssuer},
		{"issuer not yet valid", good, mustIssuers(t, 0, mustCert(t, coreKey, Issuer{PublicKey: edge.PublicKey, NotBefore: t0.Add(2 * time.Hour), NotAfter: t0.Add(48 * time.Hour)})), now, ErrIssuer},
		{"backdated before issuer certificate", good, mustIssuers(t, 0, mustCert(t, coreKey, Issuer{PublicKey: edge.PublicKey, NotBefore: t0.Add(30 * time.Minute), NotAfter: t0.Add(48 * time.Hour)})), now, ErrIssuer},
		{"forged by another key under the issuer id", rawSign(otherKey, ContextTicket, ticketBodyOf(Version, ep, iat, exp, kid)), iss, now, ErrSignature},
		{"wrong context", rawSign(edgeKey, ContextIssuer, ticketBodyOf(Version, ep, iat, exp, kid)), iss, now, ErrSignature},
		{"request context", rawSign(edgeKey, ContextRequest, ticketBodyOf(Version, ep, iat, exp, kid)), iss, now, ErrSignature},
		{"tampered endpoint", flip(5), iss, now, ErrSignature},
		{"tampered expiry", flip(45), iss, now, ErrSignature},
		{"tampered signature", flip(len(raw) - 1), iss, now, ErrSignature},
		{"malleated signature", base64.RawURLEncoding.EncodeToString(append(raw[:ticketBody:ticketBody], addL(raw[ticketBody:])...)), iss, now, ErrSignature},
		{"certificate as ticket", mustCert(t, coreKey, edge), iss, now, ErrUnknownIssuer},
		{"small-order endpoint", rawSign(edgeKey, ContextTicket, ticketBodyOf(Version, smallOrder, iat, exp, kid)), iss, now, ErrKey},
		{"lifetime too long", rawSign(edgeKey, ContextTicket, ticketBodyOf(Version, ep, iat, iat+uint64(MaxLifetime/time.Second)+1, kid)), iss, now, ErrLifetime},
		{"expiry before issue", rawSign(edgeKey, ContextTicket, ticketBodyOf(Version, ep, iat, iat, kid)), iss, now, ErrLifetime},
		{"time out of range", rawSign(edgeKey, ContextTicket, ticketBodyOf(Version, ep, iat, 1<<63, kid)), iss, now, ErrMalformed},
		{"unknown version", rawSign(edgeKey, ContextTicket, ticketBodyOf(2, ep, iat, exp, kid)), iss, now, ErrVersion},
		{"trailing byte", base64.RawURLEncoding.EncodeToString(append(append([]byte(nil), raw...), 0)), iss, now, ErrMalformed},
		{"truncated", base64.RawURLEncoding.EncodeToString(raw[:len(raw)-1]), iss, now, ErrMalformed},
		{"empty", "", iss, now, ErrMalformed},
		{"oversized", strings.Repeat("A", MaxText+1), iss, now, ErrTooLarge},
		{"newline inside", good[:10] + "\n" + good[10:], iss, now, ErrMalformed},
		{"padding", good + "==", iss, now, ErrMalformed},
		{"standard alphabet", strings.NewReplacer("-", "+", "_", "/").Replace(good) + "+", iss, now, ErrMalformed},
		{"non-canonical trailing bits", lastBits, iss, now, ErrMalformed},
		{"space", " " + good, iss, now, ErrMalformed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Verify(tt.token, tt.iss, tt.now)
			if !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
}

func TestStolenTicketKeepsSubject(t *testing.T) {
	iss := mustIssuers(t, DefaultSkew, mustCert(t, coreKey, edgeIssuer()))
	got, err := Verify(mustIssue(t, edgeKey, claims()), iss, t0)
	if err != nil {
		t.Fatal(err)
	}
	if got.EndpointID != EndpointID(pubOf(endpointKey)) || got.EndpointID == endpoint(9) {
		t.Fatal("the subject is not the endpoint the ticket was issued for")
	}
}

func TestIssueRefuses(t *testing.T) {
	mismatched := append(append([]byte(nil), edgeKey[:32]...), pubOf(otherKey)...)
	tests := []struct {
		name string
		key  []byte
		mod  func(*Claims)
		want error
	}{
		{"short key", edgeKey[:10], nil, ErrKey},
		{"mismatched private key", mismatched, nil, ErrKey},
		{"wrong issuer id", edgeKey, func(c *Claims) { c.Issuer = KeyIDOf(pubOf(otherKey)) }, ErrInvalid},
		{"small-order endpoint", edgeKey, func(c *Claims) { c.EndpointID = smallOrder }, ErrKey},
		{"zero endpoint", edgeKey, func(c *Claims) { c.EndpointID = EndpointID{} }, ErrKey},
		{"zero issue time", edgeKey, func(c *Claims) { c.IssuedAt = time.Time{} }, ErrInvalid},
		{"sub-second", edgeKey, func(c *Claims) { c.ExpiresAt = c.ExpiresAt.Add(time.Millisecond) }, ErrInvalid},
		{"before epoch", edgeKey, func(c *Claims) { c.IssuedAt = time.Unix(-10, 0) }, ErrInvalid},
		{"lifetime too long", edgeKey, func(c *Claims) { c.ExpiresAt = c.IssuedAt.Add(MaxLifetime + time.Second) }, ErrLifetime},
		{"expiry equals issue", edgeKey, func(c *Claims) { c.ExpiresAt = c.IssuedAt }, ErrLifetime},
		{"own issuer id", edgeKey, func(c *Claims) { c.Issuer = KeyIDOf(pubOf(edgeKey)) }, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := claims()
			if tt.mod != nil {
				tt.mod(&c)
			}
			if _, err := Issue(tt.key, c); !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
}

func TestRenewAt(t *testing.T) {
	c := claims()
	if got, want := c.RenewAt(), t0.Add(20*24*time.Hour); !got.Equal(want) {
		t.Fatalf("renew at %v, want %v", got, want)
	}
}

func TestErrorsCarryNoContent(t *testing.T) {
	iss := mustIssuers(t, DefaultSkew, mustCert(t, coreKey, edgeIssuer()))
	tok := mustIssue(t, edgeKey, claims())
	for _, now := range []time.Time{t0.Add(-time.Hour), t0.Add(2 * Lifetime)} {
		_, err := Verify(tok, iss, now)
		if err == nil || strings.Contains(err.Error(), tok[:16]) || strings.Contains(err.Error(), EndpointID(pubOf(endpointKey)).String()[:16]) {
			t.Fatalf("error %v", err)
		}
	}
}

func TestRenewAtWholeSecond(t *testing.T) {
	for _, life := range []time.Duration{24*time.Hour + time.Second, time.Second, 2 * time.Second, MaxLifetime - time.Second} {
		c := claims()
		c.ExpiresAt = c.IssuedAt.Add(life)
		secs := int64(life / time.Second)
		if got, want := c.RenewAt(), t0.Add(time.Duration(secs*2/3)*time.Second); !got.Equal(want) {
			t.Fatalf("%v: renew at %v, want %v", life, got, want)
		}
		r, err := NewTicketResponse(mustIssue(t, edgeKey, c))
		if err != nil {
			t.Fatal(err)
		}
		body, err := EncodeTicketResponse(r)
		if err != nil {
			t.Fatalf("%v: %v", life, err)
		}
		if got, err := DecodeTicketResponse(body, c.EndpointID); err != nil || got != r {
			t.Fatalf("%v: %v", life, err)
		}
	}
}
