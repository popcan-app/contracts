package relay

import (
	"crypto/ed25519"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestCertifyParseIssuer(t *testing.T) {
	edge := edgeIssuer()
	cert := mustCert(t, coreKey, edge)
	got, err := VerifyIssuer(cert, pubOf(coreKey), t0)
	if err != nil {
		t.Fatal(err)
	}
	if got.KeyID != KeyIDOf(edge.PublicKey) || !got.PublicKey.Equal(edge.PublicKey) || !got.NotBefore.Equal(edge.NotBefore) || !got.NotAfter.Equal(edge.NotAfter) {
		t.Fatalf("issuer differs: %+v", got)
	}
	if again := mustCert(t, coreKey, got); again != cert {
		t.Fatal("certifying the parsed issuer again gives another certificate")
	}
}

func TestIssuerAttacks(t *testing.T) {
	edge := edgeIssuer()
	pub := []byte(edge.PublicKey)
	kid := KeyIDOf(edge.PublicKey)
	nb, na := uint64(edge.NotBefore.Unix()), uint64(edge.NotAfter.Unix())
	good := mustCert(t, coreKey, edge)
	small := make([]byte, 32)
	small[0] = 1

	tests := []struct {
		name string
		cert string
		core ed25519.PublicKey
		now  time.Time
		want error
	}{
		{"valid", good, pubOf(coreKey), t0, nil},
		{"wrong core key", good, pubOf(otherKey), t0, ErrSignature},
		{"small-order core key", good, ed25519.PublicKey(small), t0, ErrKey},
		{"short core key", good, pubOf(coreKey)[:8], t0, ErrKey},
		{"forged by edge itself", rawSign(edgeKey, ContextIssuer, issuerBodyOf(kid, pub, nb, na)), pubOf(coreKey), t0, ErrSignature},
		{"wrong context", rawSign(coreKey, ContextTicket, issuerBodyOf(kid, pub, nb, na)), pubOf(coreKey), t0, ErrSignature},
		{"key id of another key", rawSign(coreKey, ContextIssuer, issuerBodyOf(KeyIDOf(pubOf(otherKey)), pub, nb, na)), pubOf(coreKey), t0, ErrMalformed},
		{"small-order issuer key", rawSign(coreKey, ContextIssuer, issuerBodyOf(KeyIDOf(small), small, nb, na)), pubOf(coreKey), t0, ErrKey},
		{"empty validity", rawSign(coreKey, ContextIssuer, issuerBodyOf(kid, pub, nb, nb)), pubOf(coreKey), t0, ErrLifetime},
		{"time out of range", rawSign(coreKey, ContextIssuer, issuerBodyOf(kid, pub, nb, 1<<63)), pubOf(coreKey), t0, ErrMalformed},
		{"expired", good, pubOf(coreKey), edge.NotAfter.Add(DefaultSkew), ErrIssuer},
		{"expired within skew", good, pubOf(coreKey), edge.NotAfter.Add(DefaultSkew - time.Second), nil},
		{"not yet valid", good, pubOf(coreKey), edge.NotBefore.Add(-DefaultSkew - time.Second), ErrIssuer},
		{"trailing byte", good + "AA", pubOf(coreKey), t0, ErrMalformed},
		{"oversized", strings.Repeat("A", MaxText+1), pubOf(coreKey), t0, ErrTooLarge},
		{"newline", good[:4] + "\r\n" + good[4:], pubOf(coreKey), t0, ErrMalformed},
		{"ticket as certificate", mustIssue(t, coreKey, claims()), pubOf(coreKey), t0, ErrSignature},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := VerifyIssuer(tt.cert, tt.core, tt.now); !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
}

func TestCertifyRefuses(t *testing.T) {
	small := make([]byte, 32)
	small[0] = 1
	tests := []struct {
		name string
		core ed25519.PrivateKey
		mod  func(*Issuer)
		want error
	}{
		{"short core key", coreKey[:5], nil, ErrKey},
		{"short issuer key", coreKey, func(i *Issuer) { i.PublicKey = i.PublicKey[:5] }, ErrKey},
		{"small-order issuer key", coreKey, func(i *Issuer) { i.PublicKey = small }, ErrKey},
		{"foreign key id", coreKey, func(i *Issuer) { i.KeyID = KeyIDOf(pubOf(otherKey)) }, ErrInvalid},
		{"zero time", coreKey, func(i *Issuer) { i.NotBefore = time.Time{} }, ErrInvalid},
		{"sub-second", coreKey, func(i *Issuer) { i.NotAfter = i.NotAfter.Add(time.Nanosecond) }, ErrInvalid},
		{"inverted", coreKey, func(i *Issuer) { i.NotAfter = i.NotBefore.Add(-time.Second) }, ErrLifetime},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := edgeIssuer()
			if tt.mod != nil {
				tt.mod(&i)
			}
			if _, err := CertifyIssuer(tt.core, i); !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
}

func TestNewIssuers(t *testing.T) {
	a := mustCert(t, coreKey, edgeIssuer())
	b := mustCert(t, coreKey, Issuer{PublicKey: pubOf(otherKey), NotBefore: t0, NotAfter: t0.Add(time.Hour)})
	again := mustCert(t, coreKey, Issuer{PublicKey: pubOf(edgeKey), NotBefore: t0, NotAfter: t0.Add(time.Hour)})
	foreign := mustCert(t, otherKey, edgeIssuer())
	many := make([]string, MaxIssuers+1)
	for i := range many {
		many[i] = a
	}
	small := make([]byte, 32)
	small[0] = 1

	tests := []struct {
		name  string
		core  ed25519.PublicKey
		certs []string
		skew  time.Duration
		want  error
		n     int
	}{
		{"empty", pubOf(coreKey), nil, DefaultSkew, nil, 0},
		{"two", pubOf(coreKey), []string{a, b}, DefaultSkew, nil, 2},
		{"expired certificates are kept", pubOf(coreKey), []string{b}, 0, nil, 1},
		{"duplicate key", pubOf(coreKey), []string{a, again}, DefaultSkew, ErrDuplicate, 0},
		{"one bad certificate fails all", pubOf(coreKey), []string{a, foreign}, DefaultSkew, ErrSignature, 0},
		{"too many", pubOf(coreKey), many, DefaultSkew, ErrTooLarge, 0},
		{"negative skew", pubOf(coreKey), nil, -time.Second, ErrInvalid, 0},
		{"skew too large", pubOf(coreKey), nil, MaxSkew + time.Second, ErrInvalid, 0},
		{"small-order core key", small, nil, DefaultSkew, ErrKey, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := NewIssuers(tt.core, tt.certs, tt.skew)
			if !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
			if err == nil && (s.Len() != tt.n || s.Skew() != tt.skew) {
				t.Fatalf("len %d skew %v", s.Len(), s.Skew())
			}
		})
	}
	var none *Issuers
	if _, ok := none.Lookup(KeyID{}); ok || none.Len() != 0 {
		t.Fatal("nil set finds an issuer")
	}
}
